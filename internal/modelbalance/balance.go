// Package modelbalance picks one of several interchangeable primary models
// for a request, a run or a job (issue #2718): in turn (round_robin) or at
// random, weighted, skipping models whose provider has no quota left. The
// round-robin cursors are kept in Aviary's state file, so the rotation
// carries on across restarts.
package modelbalance

import (
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

// Pick is the model a balancer chose and why.
type Pick struct {
	// Index is the chosen model's position in the list.
	Index int
	// Model is the chosen model.
	Model string
	// Reason says how it was chosen, such as "round_robin 1/2".
	Reason string
}

// Cursors stores the round-robin position of each list.
type Cursors interface {
	// Next returns key's cursor and advances it by step.
	Next(key string, step func(cursor uint64) uint64) uint64
}

// Balancer picks models from lists.
type Balancer struct {
	cursors Cursors
	// intn returns a random number in [0, n); nil uses math/rand.
	intn func(n int) int
}

// New returns a balancer keeping its cursors in cursors.
func New(cursors Cursors) *Balancer { return &Balancer{cursors: cursors} }

// WithRandom returns b drawing random picks from intn, for tests.
func (b *Balancer) WithRandom(intn func(n int) int) *Balancer {
	return &Balancer{cursors: b.cursors, intn: intn}
}

var (
	defaultOnce sync.Once
	defaultB    *Balancer
)

// Default is the process's balancer, its cursors in Aviary's state file.
func Default() *Balancer {
	defaultOnce.Do(func() { defaultB = New(&StateCursors{}) })
	return defaultB
}

// Pick chooses one model of list with strategy (config.ModelBalance*),
// among those eligible reports true for; a nil eligible counts every model.
// key names the list so its round-robin cursor is shared by every pick from
// it. ok is false when the list is empty or no model is eligible.
func (b *Balancer) Pick(key, strategy string, list config.ModelList, eligible func(model string) bool) (Pick, bool) {
	names, weights := list.Names(), list.Weights()
	if len(names) == 0 {
		return Pick{}, false
	}
	if eligible == nil {
		eligible = func(string) bool { return true }
	}
	strategy = config.EffectiveModelBalance(strategy)
	var index int
	if strategy == config.ModelBalanceRandom {
		index = b.random(names, weights, eligible)
	} else {
		index = b.roundRobin(key, names, weights, eligible)
	}
	if index < 0 {
		return Pick{}, false
	}
	return Pick{Index: index, Model: names[index], Reason: fmt.Sprintf("%s %d/%d", strategy, index+1, len(names))}, true
}

// roundRobin visits the models in order, each as many times in a row of the
// rotation as its weight, starting at key's cursor.
func (b *Balancer) roundRobin(key string, names []string, weights []int, eligible func(string) bool) int {
	var slots []int
	for i, w := range weights {
		for range w {
			slots = append(slots, i)
		}
	}
	ok := make([]bool, len(names))
	someEligible := false
	for i, name := range names {
		ok[i] = eligible(name)
		someEligible = someEligible || ok[i]
	}
	if !someEligible {
		return -1
	}
	picked := -1
	step := func(cursor uint64) uint64 {
		for offset := range uint64(len(slots)) {
			slot := slots[(cursor+offset)%uint64(len(slots))]
			if ok[slot] {
				picked = slot
				return cursor + offset + 1
			}
		}
		return cursor
	}
	if b.cursors == nil {
		step(0)
	} else {
		b.cursors.Next(key, step)
	}
	return picked
}

// random draws one eligible model, weighted.
func (b *Balancer) random(names []string, weights []int, eligible func(string) bool) int {
	total := 0
	for i, name := range names {
		if eligible(name) {
			total += weights[i]
		}
	}
	if total == 0 {
		return -1
	}
	intn := b.intn
	if intn == nil {
		intn = rand.IntN
	}
	draw := intn(total)
	for i, name := range names {
		if !eligible(name) {
			continue
		}
		if draw < weights[i] {
			return i
		}
		draw -= weights[i]
	}
	return -1
}

// Rotate returns list's models starting at index and wrapping around, so the
// picked model comes first and the other primaries follow as its fallbacks.
func Rotate(names []string, index int) []string {
	if index <= 0 || index >= len(names) {
		return append([]string(nil), names...)
	}
	return append(append([]string(nil), names[index:]...), names[:index]...)
}

// MemoryCursors keeps cursors in memory only.
type MemoryCursors struct {
	mu      sync.Mutex
	cursors map[string]uint64
}

// Next implements Cursors.
func (c *MemoryCursors) Next(key string, step func(uint64) uint64) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cursors == nil {
		c.cursors = map[string]uint64{}
	}
	cursor := c.cursors[key]
	c.cursors[key] = step(cursor)
	return cursor
}

// StateCursors keeps cursors in Aviary's state file, store.AppState's
// ModelCursors, so they survive a restart.
type StateCursors struct {
	mu sync.Mutex
}

// Next implements Cursors. A state file that cannot be read or written
// still advances the rotation, from zero, and logs the failure.
func (c *StateCursors) Next(key string, step func(uint64) uint64) uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	next, err := store.AdvanceModelCursor(key, step)
	if err != nil {
		slog.Warn("model balance: cursor not persisted", "key", key, "err", err)
	}
	return next
}

// Choose picks a primary of choice for one request, run or job, keyed by
// key, and returns it with the models to fall back on in order: the other
// primaries, starting after the pick and wrapping around, then the choice's
// fallbacks. With no eligible primary it returns the first fallback that is
// eligible, else the first primary, with the rest of the chain after it, and
// an empty reason. With a single primary the reason is empty too, since
// nothing was balanced.
func (b *Balancer) Choose(key string, choice config.ModelChoice, eligible func(model string) bool) (model string, fallbacks []string, reason string) {
	names := choice.Model.Names()
	if len(names) == 0 {
		return "", nil, ""
	}
	if len(names) == 1 {
		return names[0], append([]string(nil), choice.Fallbacks...), ""
	}
	if pick, ok := b.Pick(key, choice.Balance, choice.Model, eligible); ok {
		rotated := Rotate(names, pick.Index)
		return pick.Model, append(rotated[1:], choice.Fallbacks...), pick.Reason
	}
	chain := choice.Chain()
	start := 0
	if eligible != nil {
		for i, model := range choice.Fallbacks {
			if eligible(model) {
				start = len(names) + i
				break
			}
		}
	}
	rest := append(append([]string(nil), chain[:start]...), chain[start+1:]...)
	return chain[start], rest, ""
}
