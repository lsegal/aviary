package skills

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/testenv"
)

func TestWatcherTriggersOnSkillFileChanges(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skills")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "demo"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(root, "demo", "SKILL.md"), []byte("first"), 0o600))

	w := NewWatcher(root)
	defer w.Stop()

	changed := make(chan struct{}, 8)
	w.OnChange(func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})

	go func() {
		_ = w.Start()
	}()
	time.Sleep(50 * time.Millisecond)

	require.Eventually(t, func() bool {
		return os.WriteFile(filepath.Join(root, "demo", "SKILL.md"), []byte("second"), 0o600) == nil
	}, 2*time.Second, 50*time.Millisecond)

	assert.Eventually(t, func() bool {
		return len(changed) > 0
	}, 3*time.Second, 50*time.Millisecond)
}

func TestWatcherTriggersWhenNewSkillDirectoryIsCreated(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skills")
	require.NoError(t, os.MkdirAll(root, 0o700))

	w := NewWatcher(root)
	defer w.Stop()

	changed := make(chan struct{}, 8)
	w.OnChange(func() {
		select {
		case changed <- struct{}{}:
		default:
		}
	})

	go func() {
		_ = w.Start()
	}()
	time.Sleep(50 * time.Millisecond)

	require.NoError(t, os.MkdirAll(filepath.Join(root, "new-skill"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(root, "new-skill", "SKILL.md"), []byte("content"), 0o600))

	assert.Eventually(t, func() bool {
		return len(changed) > 0
	}, 3*time.Second, 50*time.Millisecond)
}

func newTestFSWatcher(t *testing.T) *fsnotify.Watcher {
	t.Helper()
	fw, err := fsnotify.NewWatcher()
	require.NoError(t, err)
	t.Cleanup(func() { _ = fw.Close() })
	return fw
}

func startWatcher(t *testing.T, w *Watcher) <-chan error {
	t.Helper()
	errc := make(chan error, 1)
	go func() { errc <- w.Start() }()
	return errc
}

func TestNewWatcherDefaultsToInstalledDirs(t *testing.T) {
	base := filepath.Join(t.TempDir(), "aviary-config")
	home := t.TempDir()
	t.Setenv("AVIARY_CONFIG_BASE_DIR", base)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	w := NewWatcher()

	assert.Equal(t, []string{
		filepath.Join(base, "skills"),
		filepath.Join(home, ".agents", "skills"),
	}, w.dirs)
}

func TestNewWatcherNormalizesAndDedupesDirs(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skills")
	other := filepath.Join(t.TempDir(), "other")

	w := NewWatcher(root, "  "+root+"  ", root+string(os.PathSeparator), other, filepath.Join(other, "x", ".."))

	assert.Equal(t, []string{root, other}, w.dirs)
}

func TestWatcherMatches(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "skills")
	w := NewWatcher(root)

	assert.True(t, w.matches(root), "watched root itself")
	assert.True(t, w.matches(root+string(os.PathSeparator)), "root with trailing separator")
	assert.True(t, w.matches(filepath.Join(root, "demo", "SKILL.md")), "file inside root")
	assert.True(t, w.matches(parent), "parent of root, for root create/remove")
	assert.False(t, w.matches(filepath.Join(parent, "skills-other")), "sibling sharing a prefix")
	assert.False(t, w.matches(filepath.Join(parent, "notes.txt")), "unrelated file in parent")
	assert.False(t, w.matches(filepath.Join(t.TempDir(), "SKILL.md")), "unrelated directory")
}

func TestWatcherStartReturnsAfterStop(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skills")
	w := NewWatcher(root)
	errc := startWatcher(t, w)

	w.Stop()

	select {
	case err := <-errc:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Start did not return after Stop")
	}
}

func TestDropStaleWatchesKeepsDirsUntilTheyAreReplaced(t *testing.T) {
	fw := newTestFSWatcher(t)
	base := t.TempDir()
	missing := filepath.Join(base, "missing")
	file := filepath.Join(base, "file")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))
	dir := filepath.Join(base, "dir")
	require.NoError(t, os.Mkdir(dir, 0o700))
	renamed := map[string]struct{}{missing: {}, file: {}, dir: {}}

	dropStaleWatches(fw, renamed)

	assert.Equal(t, map[string]struct{}{missing: {}}, renamed)
	assert.Empty(t, fw.WatchList(), "the refresh adds the replacement, not this")
}

func TestAddWatchTreeSkipsMissingAndFiles(t *testing.T) {
	fw := newTestFSWatcher(t)
	watched := map[string]struct{}{}
	dir := t.TempDir()

	require.NoError(t, addWatchTree(fw, watched, filepath.Join(dir, "missing")))
	file := filepath.Join(dir, "file")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))
	require.NoError(t, addWatchTree(fw, watched, file))

	assert.Empty(t, watched)
	assert.Empty(t, fw.WatchList())
}

func TestAddWatchTreeReportsStatErrors(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports a path below a file as not existing")
	}
	fw := newTestFSWatcher(t)
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))

	err := addWatchTree(fw, map[string]struct{}{}, filepath.Join(file, "child"))

	require.Error(t, err)
}

func TestAddWatchTreeSkipsUnreadableSubtree(t *testing.T) {
	testenv.SkipUnlessPermissionsEnforced(t)
	fw := newTestFSWatcher(t)
	watched := map[string]struct{}{}
	root := t.TempDir()
	readable := filepath.Join(root, "readable")
	locked := filepath.Join(root, "locked")
	require.NoError(t, os.MkdirAll(readable, 0o700))
	require.NoError(t, os.MkdirAll(filepath.Join(locked, "hidden"), 0o700))
	testenv.Chmod(t, 0o000, locked)

	require.NoError(t, addWatchTree(fw, watched, root))

	assert.Contains(t, watched, root)
	assert.Contains(t, watched, readable)
	assert.NotContains(t, watched, filepath.Join(locked, "hidden"))
}

func TestAddWatchTreeFollowsSymlinkedRootAndSkillDirs(t *testing.T) {
	fw := newTestFSWatcher(t)
	watched := map[string]struct{}{}
	realRoot := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(realRoot, "demo"), 0o700))
	linkedSkill := t.TempDir()
	parent := t.TempDir()
	root := filepath.Join(parent, "skills")
	if err := os.Symlink(realRoot, root); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	require.NoError(t, os.Symlink(linkedSkill, filepath.Join(realRoot, "linked")))

	require.NoError(t, addWatchTree(fw, watched, root))

	assert.Contains(t, watched, root)
	assert.Contains(t, watched, filepath.Join(root, "demo"))
	assert.Contains(t, watched, filepath.Join(root, "linked"))
}

func TestAddWatchRootsWatchesParentAndTree(t *testing.T) {
	fw := newTestFSWatcher(t)
	watched := map[string]struct{}{}
	parent := t.TempDir()
	root := filepath.Join(parent, "skills")
	require.NoError(t, os.MkdirAll(filepath.Join(root, "demo"), 0o700))

	require.NoError(t, addWatchRoots(fw, watched, root))
	// A second pass over the same root is a no-op.
	require.NoError(t, addWatchRoots(fw, watched, root))

	assert.ElementsMatch(t, []string{parent, root, filepath.Join(root, "demo")}, fw.WatchList())
	assert.Len(t, watched, 3)
}

func TestAddWatchRootsMissingRootWatchesParentOnly(t *testing.T) {
	fw := newTestFSWatcher(t)
	watched := map[string]struct{}{}
	parent := t.TempDir()

	require.NoError(t, addWatchRoots(fw, watched, filepath.Join(parent, "skills")))

	assert.Equal(t, []string{parent}, fw.WatchList())
}

func TestAddWatchRootsSkipsMissingParent(t *testing.T) {
	fw := newTestFSWatcher(t)
	watched := map[string]struct{}{}

	require.NoError(t, addWatchRoots(fw, watched, filepath.Join(t.TempDir(), "missing", "skills")))

	assert.Empty(t, watched)
	assert.Empty(t, fw.WatchList())
}

// countingWatcher runs a Watcher over dirs and counts its notifications.
type countingWatcher struct {
	*Watcher
	mu    sync.Mutex
	calls int
}

func startCountingWatcher(t *testing.T, dirs ...string) *countingWatcher {
	t.Helper()
	cw := &countingWatcher{Watcher: NewWatcher(dirs...)}
	cw.OnChange(func() {
		cw.mu.Lock()
		cw.calls++
		cw.mu.Unlock()
	})
	errc := startWatcher(t, cw.Watcher)
	// Wait for the watcher to close before the temp dir is deleted. On kqueue,
	// fsnotify can close a descriptor twice when files vanish while it closes,
	// and the second close can hit one the deletion just opened.
	t.Cleanup(func() {
		cw.Stop()
		select {
		case err := <-errc:
			assert.NoError(t, err)
		case <-time.After(10 * time.Second):
			t.Error("Start did not return after Stop")
		}
	})
	return cw
}

func (cw *countingWatcher) count() int {
	cw.mu.Lock()
	defer cw.mu.Unlock()
	return cw.calls
}

// waitForChange writes to file until a notification beyond the current count
// arrives, polling slower than the debounce so each write's notification can
// fire. It returns the settled count afterwards.
func (cw *countingWatcher) waitForChange(t *testing.T, file string) int {
	t.Helper()
	before := cw.count()
	require.Eventually(t, func() bool {
		if cw.count() > before {
			return true
		}
		_ = os.WriteFile(file, []byte(time.Now().String()), 0o600)
		return false
	}, 10*time.Second, watchDebounce*2)
	return cw.count()
}

// settle waits until no notification has arrived for longer than the debounce,
// so a later one can only come from a later change. It returns the count.
func (cw *countingWatcher) settle(t *testing.T) int {
	t.Helper()
	last := cw.count()
	require.Eventually(t, func() bool {
		previous := last
		last = cw.count()
		return last == previous
	}, 10*time.Second, watchDebounce*2)
	return cw.count()
}

func newSkillFile(t *testing.T, root string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "demo"), 0o700))
	skill := filepath.Join(root, "demo", "SKILL.md")
	require.NoError(t, os.WriteFile(skill, []byte("initial"), 0o600))
	return skill
}

func TestWatcherWatchesRootCreatedAfterStart(t *testing.T) {
	parent := t.TempDir()
	ready := filepath.Join(parent, "ready")
	probe := newSkillFile(t, ready)
	root := filepath.Join(parent, "skills")
	cw := startCountingWatcher(t, ready, root)
	cw.waitForChange(t, probe)

	// Only root's parent is watched until root appears; creating it must
	// notify and start watching the new tree.
	late := filepath.Join(root, "late")
	require.NoError(t, os.MkdirAll(late, 0o700))
	skill := filepath.Join(late, "SKILL.md")
	require.NoError(t, os.WriteFile(skill, []byte("created"), 0o600))
	cw.waitForChange(t, skill)

	// The tree is now watched, so a later edit inside it notifies too.
	settled := cw.count()
	require.NoError(t, os.WriteFile(skill, []byte("edited"), 0o600))
	assert.Eventually(t, func() bool { return cw.count() > settled }, 5*time.Second, 10*time.Millisecond)
}

func TestWatcherWatchesOtherRootsWhenAParentIsMissing(t *testing.T) {
	base := t.TempDir()
	missing := filepath.Join(base, "missing", "skills")
	present := filepath.Join(base, "present", "skills")
	skill := newSkillFile(t, present)

	// The missing root comes first, so it must not stop the one after it.
	cw := startCountingWatcher(t, missing, present)

	cw.waitForChange(t, skill)
}

func TestWatcherNoticesSkillsWhenAMissingParentIsCreated(t *testing.T) {
	base := t.TempDir()
	present := filepath.Join(base, "present", "skills")
	probe := newSkillFile(t, present)
	late := filepath.Join(base, "late", "skills")
	cw := startCountingWatcher(t, present, late)
	settled := cw.waitForChange(t, probe)

	// The whole tree appears before anything watches it, so the notification
	// must come from finding it, not from a file event.
	skill := newSkillFile(t, late)
	require.Eventually(t, func() bool { return cw.count() > settled }, 10*time.Second, 10*time.Millisecond)

	// The tree is now watched, so a later edit inside it notifies too.
	settled = cw.count()
	require.NoError(t, os.WriteFile(skill, []byte("edited"), 0o600))
	assert.Eventually(t, func() bool { return cw.count() > settled }, 5*time.Second, 10*time.Millisecond)
}

func TestWatcherNoticesRootCreatedAfterItsMissingParent(t *testing.T) {
	fw := newTestFSWatcher(t)
	watched := map[string]struct{}{}
	parent := filepath.Join(t.TempDir(), "late")
	root := filepath.Join(parent, "skills")
	w := NewWatcher(root)

	assert.False(t, w.watchAppeared(fw, watched), "parent still missing")
	assert.Empty(t, watched)

	require.NoError(t, os.Mkdir(parent, 0o700))
	assert.False(t, w.watchAppeared(fw, watched), "no skills to report yet")
	assert.Equal(t, []string{parent}, fw.WatchList())

	// The parent's watch reports the root from here on.
	require.NoError(t, os.Mkdir(root, 0o700))
	select {
	case event := <-fw.Events:
		assert.Equal(t, root, event.Name)
	case <-time.After(5 * time.Second):
		t.Fatal("no event for the created root")
	}
}

func TestWatcherNoticesRecreatedDirs(t *testing.T) {
	for _, tc := range []struct {
		name string
		gone string // relative to the test's base dir
		take func(t *testing.T, path string)
	}{
		{"parent deleted", "second", removeTree},
		{"root deleted", filepath.Join("second", "skills"), removeTree},
		{"skill deleted", filepath.Join("second", "skills", "demo"), removeTree},
		{"parent renamed", "second", renameAway},
		{"root renamed", filepath.Join("second", "skills"), renameAway},
		{"skill renamed", filepath.Join("second", "skills", "demo"), renameAway},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			first := filepath.Join(base, "first", "skills")
			newSkillFile(t, first)
			second := filepath.Join(base, "second", "skills")
			probe := newSkillFile(t, second)
			cw := startCountingWatcher(t, first, second)
			cw.waitForChange(t, probe)

			settled := cw.settle(t)
			tc.take(t, filepath.Join(base, tc.gone))
			require.Eventually(t, func() bool { return cw.count() > settled }, 10*time.Second, 10*time.Millisecond, "removal")

			settled = cw.settle(t)
			skill := newSkillFile(t, second)
			require.Eventually(t, func() bool { return cw.count() > settled }, 10*time.Second, 10*time.Millisecond, "recreation")

			// A single edit, so only a live watch on the new tree can report it.
			settled = cw.settle(t)
			require.NoError(t, os.WriteFile(skill, []byte("edited"), 0o600))
			assert.Eventually(t, func() bool { return cw.count() > settled }, 5*time.Second, 10*time.Millisecond, "edit")
		})
	}
}

// The events of a large copy outnumber fsnotify's event buffer while the
// watcher is adding the new directories, which must not block either side.
func TestWatcherNoticesManySkillsCreatedAtOnce(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skills")
	probe := newSkillFile(t, root)
	cw := startCountingWatcher(t, root)
	cw.waitForChange(t, probe)

	settled := cw.settle(t)
	var skill string
	for i := range 100 {
		dir := filepath.Join(root, "skill-"+strconv.Itoa(i))
		require.NoError(t, os.Mkdir(dir, 0o700))
		for _, name := range []string{"SKILL.md", "a.md", "b.md"} {
			skill = filepath.Join(dir, name)
			require.NoError(t, os.WriteFile(skill, []byte("created"), 0o600))
		}
	}
	require.Eventually(t, func() bool { return cw.count() > settled }, 10*time.Second, 10*time.Millisecond, "creation")

	// A single edit, so only a live watch on the last directory can report it.
	settled = cw.settle(t)
	require.NoError(t, os.WriteFile(skill, []byte("edited"), 0o600))
	assert.Eventually(t, func() bool { return cw.count() > settled }, 5*time.Second, 10*time.Millisecond, "edit")
}

// fsnotify sends errors on an unbuffered channel, so one sent while the event
// loop is busy must still be taken.
func TestDrainEventsNeverBlocksTheSender(t *testing.T) {
	fw := &fsnotify.Watcher{Events: make(chan fsnotify.Event), Errors: make(chan error)}
	events := drainEvents(fw)

	// Nothing reads events yet.
	for i := range 100 {
		select {
		case fw.Events <- fsnotify.Event{Name: strconv.Itoa(i)}:
		case <-time.After(5 * time.Second):
			t.Fatal("event send blocked")
		}
		select {
		case fw.Errors <- errors.New("failed"):
		case <-time.After(5 * time.Second):
			t.Fatal("error send blocked")
		}
	}
	close(fw.Errors)

	for i := range 100 {
		assert.Equal(t, strconv.Itoa(i), (<-events).Name)
	}
	close(fw.Events)
	_, ok := <-events
	assert.False(t, ok, "closes with the watcher")
}

func removeTree(t *testing.T, path string) {
	t.Helper()
	require.NoError(t, os.RemoveAll(path))
}

func renameAway(t *testing.T, path string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not rename a directory with open handles below it")
	}
	require.NoError(t, os.Rename(path, filepath.Join(t.TempDir(), "moved")))
}

func TestWatcherIgnoresUnrelatedFiles(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "skills")
	skill := newSkillFile(t, root)
	cw := startCountingWatcher(t, root)
	settled := cw.waitForChange(t, skill)

	// Changes to unrelated files in the watched parent never notify.
	unrelated := filepath.Join(parent, "notes.txt")
	for range 5 {
		require.NoError(t, os.WriteFile(unrelated, []byte(time.Now().String()), 0o600))
	}
	require.NoError(t, os.Remove(unrelated))
	assert.Never(t, func() bool { return cw.count() > settled }, watchDebounce*3, 20*time.Millisecond)

	// The watcher is still running and reports the next skill edit.
	assert.Equal(t, settled+1, cw.waitForChange(t, skill))
}

func TestWatcherDebouncesBurstOfChanges(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skills")
	skill := newSkillFile(t, root)
	cw := startCountingWatcher(t, root)
	settled := cw.waitForChange(t, skill)

	// A burst of writes well inside one debounce window notifies once.
	for i := range 10 {
		require.NoError(t, os.WriteFile(skill, []byte{byte('a' + i)}, 0o600))
	}
	require.Eventually(t, func() bool { return cw.count() > settled }, 5*time.Second, 10*time.Millisecond)
	assert.Never(t, func() bool { return cw.count() > settled+1 }, watchDebounce*2, 20*time.Millisecond)
}

// closedFSWatcher returns an fsnotify watcher that is already closed, so every
// Add fails and its event channel is closed.
func closedFSWatcher() (*fsnotify.Watcher, error) {
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	return fw, fw.Close()
}

func TestNewWatcherSkipsBlankDirs(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skills")

	w := NewWatcher("", "   ", root, "\t")

	assert.Equal(t, []string{root}, w.dirs)
}

func TestWatcherStartReportsWatcherCreationError(t *testing.T) {
	failure := errors.New("too many open files")
	w := NewWatcher(filepath.Join(t.TempDir(), "skills"))
	w.newFS = func() (*fsnotify.Watcher, error) { return nil, failure }

	require.ErrorIs(t, w.Start(), failure)
}

func TestWatcherStartReportsInitialWatchError(t *testing.T) {
	w := NewWatcher(filepath.Join(t.TempDir(), "skills"))
	w.newFS = closedFSWatcher

	require.ErrorIs(t, w.Start(), fsnotify.ErrClosed)
}

func TestWatcherStartReturnsWhenEventsClose(t *testing.T) {
	w := &Watcher{done: make(chan struct{}), newFS: closedFSWatcher}

	select {
	case err := <-startWatcher(t, w):
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("Start did not return after its events closed")
	}
}

func TestWatcherRefreshSkipsDirsThatCannotBeWatched(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skills")
	newSkillFile(t, root)
	w := NewWatcher(root)
	fw, err := closedFSWatcher()
	require.NoError(t, err)
	watched := map[string]struct{}{}
	renamed := map[string]struct{}{root: {}}

	w.refresh(fw, watched, renamed)

	assert.Empty(t, watched, "nothing can be watched on a closed watcher")
	assert.Empty(t, renamed, "the existing renamed dir is still dropped")
}

func TestWatchAppearedSkipsDirsThatCannotBeWatched(t *testing.T) {
	root := filepath.Join(t.TempDir(), "skills")
	newSkillFile(t, root)
	w := NewWatcher(root)
	fw, err := closedFSWatcher()
	require.NoError(t, err)
	watched := map[string]struct{}{}

	assert.False(t, w.watchAppeared(fw, watched))
	assert.Empty(t, watched)
}

func TestAddWatchRootsReportsParentWatchError(t *testing.T) {
	fw, err := closedFSWatcher()
	require.NoError(t, err)
	watched := map[string]struct{}{}

	err = addWatchRoots(fw, watched, filepath.Join(t.TempDir(), "skills"))

	require.ErrorIs(t, err, fsnotify.ErrClosed)
	assert.Empty(t, watched)
}
