package modelbalance

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

var twoModels = config.Models("claude/opus", "codex/gpt-5")

// Round robin visits the primaries in order, one list's picks sharing a
// cursor, and skips those that are not eligible.
func TestRoundRobinVisitsEligiblePrimariesInOrder(t *testing.T) {
	b := New(&MemoryCursors{})
	var got []string
	for range 4 {
		pick, ok := b.Pick("k", config.ModelBalanceRoundRobin, twoModels, nil)
		require.True(t, ok)
		got = append(got, pick.Model+" "+pick.Reason)
	}
	assert.Equal(t, []string{
		"claude/opus round_robin 1/2", "codex/gpt-5 round_robin 2/2",
		"claude/opus round_robin 1/2", "codex/gpt-5 round_robin 2/2",
	}, got)

	exhausted := func(model string) bool { return model != "claude/opus" }
	for range 3 {
		pick, ok := b.Pick("k", "", twoModels, exhausted)
		require.True(t, ok)
		assert.Equal(t, "codex/gpt-5", pick.Model, "an exhausted primary is skipped")
	}
	_, ok := b.Pick("k", "", twoModels, func(string) bool { return false })
	assert.False(t, ok, "no eligible primary")

	other, _ := b.Pick("other", "", twoModels, nil)
	assert.Equal(t, "claude/opus", other.Model, "each list has its own cursor")
}

// Weights repeat a primary in the rotation.
func TestRoundRobinHonorsWeights(t *testing.T) {
	b := New(&MemoryCursors{})
	list := config.ModelList{{Model: "a/x"}, {Model: "b/y", Weight: 2}}
	var got []string
	for range 6 {
		pick, _ := b.Pick("w", "", list, nil)
		got = append(got, pick.Model)
	}
	assert.Equal(t, []string{"a/x", "b/y", "b/y", "a/x", "b/y", "b/y"}, got)
}

// Random draws among eligible primaries in proportion to their weights.
func TestRandomDistributesByWeightAmongEligible(t *testing.T) {
	list := config.ModelList{{Model: "a/x"}, {Model: "b/y", Weight: 3}, {Model: "c/z"}}
	counts := map[string]int{}
	draw := 0
	b := New(nil).WithRandom(func(n int) int { draw++; return (draw - 1) % n })
	for range 40 {
		pick, ok := b.Pick("r", config.ModelBalanceRandom, list, nil)
		require.True(t, ok)
		assert.Contains(t, pick.Reason, "random ")
		counts[pick.Model]++
	}
	assert.Equal(t, map[string]int{"a/x": 8, "b/y": 24, "c/z": 8}, counts)

	counts = map[string]int{}
	for range 20 {
		pick, _ := New(nil).Pick("r", config.ModelBalanceRandom, list, func(m string) bool { return m != "b/y" })
		counts[pick.Model]++
	}
	assert.Zero(t, counts["b/y"], "an exhausted primary is never drawn")
	assert.Equal(t, 20, counts["a/x"]+counts["c/z"])
}

// Choose puts the other primaries ahead of the fallbacks, and falls back
// only when no primary is eligible.
func TestChooseFallsBackOnlyWhenEveryPrimaryIsOut(t *testing.T) {
	b := New(&MemoryCursors{})
	choice := config.NewModelChoice(config.Models("a/x", "b/y", "c/z"), "", []string{"f/1", "f/2"})
	b.Pick("c", "", choice.Model, nil) // advance to b/y
	model, rest, reason := b.Choose("c", choice, nil)
	assert.Equal(t, "b/y", model)
	assert.Equal(t, []string{"c/z", "a/x", "f/1", "f/2"}, rest)
	assert.Equal(t, "round_robin 2/3", reason)

	out := func(m string) bool { return m == "f/2" }
	model, rest, reason = b.Choose("c", choice, out)
	assert.Equal(t, "f/2", model, "the first eligible fallback once every primary is out")
	assert.Equal(t, []string{"a/x", "b/y", "c/z", "f/1"}, rest)
	assert.Empty(t, reason)

	model, rest, reason = b.Choose("c", config.NewModelChoice(config.Models("a/x"), "", []string{"f/1"}), nil)
	assert.Equal(t, "a/x", model)
	assert.Equal(t, []string{"f/1"}, rest)
	assert.Empty(t, reason, "a single model is not balanced")
}

// The round-robin cursor is kept in the state file, so a new process
// carries on where the last left off.
func TestStateCursorsPersistAcrossRestarts(t *testing.T) {
	store.SetDataDir(filepath.Join(t.TempDir(), "aviary"))
	t.Cleanup(func() { store.SetDataDir("") })
	first, _ := New(&StateCursors{}).Pick("p", "", twoModels, nil)
	assert.Equal(t, "claude/opus", first.Model)
	second, _ := New(&StateCursors{}).Pick("p", "", twoModels, nil)
	assert.Equal(t, "codex/gpt-5", second.Model, "a fresh balancer reads the saved cursor")
	state, err := store.ReadAppState()
	require.NoError(t, err)
	assert.Equal(t, uint64(2), state.ModelCursors["p"])
}

// Rotate puts the model at index first and wraps the rest after it; an
// index outside the list returns an unchanged copy.
func TestRotate(t *testing.T) {
	names := []string{"a/x", "b/y", "c/z"}
	for _, tc := range []struct {
		index int
		want  []string
	}{
		{-1, []string{"a/x", "b/y", "c/z"}},
		{0, []string{"a/x", "b/y", "c/z"}},
		{1, []string{"b/y", "c/z", "a/x"}},
		{2, []string{"c/z", "a/x", "b/y"}},
		{3, []string{"a/x", "b/y", "c/z"}},
		{4, []string{"a/x", "b/y", "c/z"}},
	} {
		got := Rotate(names, tc.index)
		assert.Equal(t, tc.want, got, "index %d", tc.index)
		got[0] = "changed"
		assert.Equal(t, "a/x", names[0], "index %d: the input is not aliased", tc.index)
	}
	assert.Empty(t, Rotate(nil, 0))
}

// Choose with no primaries picks nothing.
func TestChooseEmptyList(t *testing.T) {
	model, rest, reason := New(&MemoryCursors{}).Choose("e", config.ModelChoice{Fallbacks: []string{"f/1"}}, nil)
	assert.Empty(t, model)
	assert.Nil(t, rest)
	assert.Empty(t, reason)
}

// Pick with an empty list reports nothing picked.
func TestPickEmptyList(t *testing.T) {
	_, ok := New(&MemoryCursors{}).Pick("e", "", nil, nil)
	assert.False(t, ok)
}

// Default is one balancer for the whole process, its cursors in the state
// file.
func TestDefaultIsSharedAndUsesStateCursors(t *testing.T) {
	store.SetDataDir(filepath.Join(t.TempDir(), "aviary"))
	t.Cleanup(func() { store.SetDataDir("") })
	b := Default()
	require.NotNil(t, b)
	assert.Same(t, b, Default())
	assert.IsType(t, &StateCursors{}, b.cursors)
}

// Without cursors, round robin always starts from the first eligible model.
func TestRoundRobinWithoutCursorsStartsAtFirstEligible(t *testing.T) {
	b := New(nil)
	for range 3 {
		pick, ok := b.Pick("n", config.ModelBalanceRoundRobin, twoModels, nil)
		require.True(t, ok)
		assert.Equal(t, Pick{Index: 0, Model: "claude/opus", Reason: "round_robin 1/2"}, pick)
	}
	pick, ok := b.Pick("n", "", twoModels, func(m string) bool { return m == "codex/gpt-5" })
	require.True(t, ok)
	assert.Equal(t, "codex/gpt-5", pick.Model)
}

// Random with no random source of its own draws from math/rand, always
// among eligible models, and reports nothing when none is eligible.
func TestRandomDefaultSource(t *testing.T) {
	b := New(nil)
	for range 20 {
		pick, ok := b.Pick("r", config.ModelBalanceRandom, twoModels, func(m string) bool { return m == "codex/gpt-5" })
		require.True(t, ok)
		assert.Equal(t, "codex/gpt-5", pick.Model)
	}
	_, ok := b.Pick("r", config.ModelBalanceRandom, twoModels, func(string) bool { return false })
	assert.False(t, ok)
}

// A random source returning a number out of range picks nothing.
func TestRandomOutOfRangeDrawPicksNothing(t *testing.T) {
	b := New(nil).WithRandom(func(n int) int { return n })
	_, ok := b.Pick("r", config.ModelBalanceRandom, twoModels, nil)
	assert.False(t, ok)
}

// An unreadable state file still lets the rotation pick, from the start,
// and leaves the file alone.
func TestStateCursorsUnreadableStateStillPicks(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "aviary")
	store.SetDataDir(dir)
	t.Cleanup(func() { store.SetDataDir("") })
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(store.StatePath(), []byte("{not json"), 0o600))

	c := &StateCursors{}
	stepped := false
	cursor := c.Next("u", func(cur uint64) uint64 { stepped = true; return cur + 1 })
	assert.Zero(t, cursor)
	assert.True(t, stepped, "the rotation still steps")

	for range 2 {
		pick, ok := New(c).Pick("u", "", twoModels, nil)
		require.True(t, ok)
		assert.Equal(t, "claude/opus", pick.Model, "the cursor is not persisted")
	}
	data, err := os.ReadFile(store.StatePath())
	require.NoError(t, err)
	assert.Equal(t, "{not json", string(data))
}
