package projects

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/store"
)

// skipWithoutPermissions skips tests that rely on POSIX directory
// permissions, which Windows and the root user do not enforce.
func skipWithoutPermissions(t *testing.T) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions are not enforced on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
}

// makeReadOnly removes write permission from dir until the test ends.
func makeReadOnly(t *testing.T, dir string) {
	t.Helper()
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
}

func TestPickCloneRootSkipsRootWhoseFreeSpaceIsUnknown(t *testing.T) {
	broken, good := t.TempDir(), t.TempDir()
	previous := diskFree
	diskFree = func(dir string) (uint64, error) {
		if dir == broken {
			return 0, errors.New("statfs failed")
		}
		return cloneMinFreeBytes, nil
	}
	t.Cleanup(func() { diskFree = previous })
	if root, err := pickCloneRoot([]string{broken, good}); err != nil || root != good {
		t.Fatalf("pick = %q, %v; want %q", root, err, good)
	}
	if _, err := pickCloneRoot([]string{broken}); !errors.Is(err, errNoCloneSpace) || !strings.Contains(err.Error(), "statfs failed") {
		t.Fatalf("pick with only a failing root = %v, want errNoCloneSpace naming the failure", err)
	}
}

// Loading drops records without a path and keeps the newest record of a
// directory listed twice, saving the cleaned list.
func TestLoadCloneRegistryDropsBlankAndOlderDuplicates(t *testing.T) {
	dir := resolvePath(t.TempDir())
	path := filepath.Join(dir, "state.clones.json")
	clone := filepath.Join(dir, "r-gh-fix-1")
	now := time.Now().UTC()
	records := []cloneRecord{
		{Path: ""},
		{Path: clone, Job: "o/r#2", Created: now},
		{Path: clone, Job: "o/r#1", Created: now.Add(-time.Hour)},
	}
	if err := store.WriteJSON(path, records); err != nil {
		t.Fatal(err)
	}
	reg, err := loadCloneRegistry(path)
	if err != nil {
		t.Fatal(err)
	}
	list := reg.list()
	if len(list) != 1 || list[0].Job != "o/r#2" {
		t.Fatalf("records = %+v, want only the newest o/r#2 record", list)
	}
	saved, err := store.ReadJSON[[]cloneRecord](path)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved) != 1 || saved[0].Job != "o/r#2" {
		t.Fatalf("saved = %+v, want the deduplicated list", saved)
	}
}

func TestLoadCloneRegistryFailsWhenDeduplicatedListCannotBeSaved(t *testing.T) {
	skipWithoutPermissions(t)
	dir := resolvePath(t.TempDir())
	path := filepath.Join(dir, "state.clones.json")
	clone := filepath.Join(dir, "r-gh-fix-1")
	if err := store.WriteJSON(path, []cloneRecord{{Path: clone}, {Path: clone}}); err != nil {
		t.Fatal(err)
	}
	makeReadOnly(t, dir)
	if reg, err := loadCloneRegistry(path); err == nil {
		t.Fatalf("load = %+v, want the save error", reg.list())
	}
}

func TestAdoptSkipsWhatItCannotRead(t *testing.T) {
	var none *cloneRegistry
	none.adopt([]string{t.TempDir()}, nil) // must not panic

	root := t.TempDir()
	// A file named like a clone, and a clone directory without .git config.
	if err := os.WriteFile(filepath.Join(root, "r-gh-fix-3"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	bare := filepath.Join(root, "r-gh-fix-4")
	if err := os.MkdirAll(filepath.Join(bare, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	reg, err := loadCloneRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	reg.adopt([]string{filepath.Join(root, "missing"), root}, nil)
	list := reg.list()
	if len(list) != 1 || list[0].Path != resolvePath(bare) || list[0].Repository != "" || list[0].Job != "" || list[0].Issue != 4 {
		t.Fatalf("adopted = %+v, want only the bare clone without a repository or job", list)
	}
}

func TestGitOriginRepositoryIgnoresMalformedURLLines(t *testing.T) {
	dir := t.TempDir()
	if got := gitOriginRepository(dir); got != "" {
		t.Fatalf("origin without a config = %q", got)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	config := "[remote \"origin\"]\n\turl\n\turl = git@github.com:o/r.git\n"
	if err := os.WriteFile(filepath.Join(dir, ".git", "config"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := gitOriginRepository(dir); got != "o/r" {
		t.Fatalf("origin = %q, want o/r", got)
	}
}

// A clone whose path cannot be checked is kept, with the reason why.
func TestClassifyCloneKeepsUncheckablePath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a path below a file is simply missing on Windows")
	}
	root := t.TempDir()
	file := filepath.Join(root, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	verdict, reason := classifyClone(cloneRecord{Path: filepath.Join(file, "r-gh-fix-1")}, cloneUsage{roots: []string{root}})
	if verdict != cloneKept || !strings.Contains(reason, "not a directory") {
		t.Fatalf("classify = %d, %q; want kept with the stat error", verdict, reason)
	}
}

// Listing fills in pull requests the board knows, forgets clones removed
// outside aviary, and still lists a path that became a file.
func TestListClonesPullRequestsAndVanishedClones(t *testing.T) {
	root := t.TempDir()
	live := makeClone(t, root, "r-gh-fix-1", "o/r")
	gone := makeClone(t, root, "r-gh-fix-2", "o/r")
	file := resolvePath(filepath.Join(root, "r-gh-fix-3"))
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	reg, err := loadCloneRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	for i, path := range []string{live, gone, file} {
		if err := reg.record(cloneRecord{Path: path, Job: "o/r#" + strconv.Itoa(i+1), Issue: i + 1}); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}
	usage := cloneUsage{
		roots: []string{root},
		work:  map[string]workState{},
		jobs:  map[string]JobSnapshot{"o/r#1": {Status: "completed", PullRequest: 9, PullRequestRepository: "f/r"}},
	}
	snapshot, err := listClones(reg, usage)
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Clones) != 2 {
		t.Fatalf("clones = %+v, want the live clone and the file", snapshot.Clones)
	}
	byPath := map[string]int{}
	for i, entry := range snapshot.Clones {
		byPath[entry.Path] = i
	}
	first, ok := byPath[live]
	if !ok || snapshot.Clones[first].PullRequest != 9 || snapshot.Clones[first].PullRequestRepository != "f/r" {
		t.Fatalf("live clone = %+v, want pull request f/r#9", snapshot.Clones)
	}
	if _, ok := byPath[file]; !ok {
		t.Fatalf("clones = %+v, want the file still listed", snapshot.Clones)
	}
	if rec, ok := reg.get(live); !ok || rec.PullRequest != 9 {
		t.Fatalf("recorded = %+v, want the pull request saved", rec)
	}
	if _, ok := reg.get(gone); ok {
		t.Fatal("a clone removed outside aviary is still recorded")
	}
}

// A clone that cannot be removed is kept and its error reported.
func TestClearClonesReportsRemovalFailure(t *testing.T) {
	skipWithoutPermissions(t)
	root := t.TempDir()
	dir := makeClone(t, root, "r-gh-fix-1", "o/r")
	reg, err := loadCloneRegistry("")
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.record(cloneRecord{Path: dir, Job: "o/r#1", Issue: 1}); err != nil {
		t.Fatal(err)
	}
	makeReadOnly(t, root)
	result, err := clearClones(reg, func() cloneUsage {
		return cloneUsage{roots: []string{root}, work: map[string]workState{"o/r#1": {Status: "completed"}}}
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Kept != 1 || len(result.Removed) != 0 || len(result.Errors) != 1 || !strings.HasPrefix(result.Errors[0], dir+": ") {
		t.Fatalf("clear = %+v, want the clone kept with its removal error", result)
	}
	if _, ok := reg.get(dir); !ok || !isDir(dir) {
		t.Fatal("a clone that could not be removed was forgotten")
	}
}

func TestDirSizeOfMissingPathIsZero(t *testing.T) {
	size, err := dirSize(context.Background(), filepath.Join(t.TempDir(), "missing"))
	if err != nil || size != 0 {
		t.Fatalf("dirSize = %d, %v; want 0, nil", size, err)
	}
}

// removeTree clears read-only directories, as git leaves them, when the
// first removal fails.
func TestRemoveTreeClearsReadOnlyDirectories(t *testing.T) {
	skipWithoutPermissions(t)
	dir := filepath.Join(t.TempDir(), "clone")
	objects := filepath.Join(dir, ".git", "objects")
	if err := os.MkdirAll(objects, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(objects, "pack"), []byte("x"), 0o400); err != nil {
		t.Fatal(err)
	}
	makeReadOnly(t, objects)
	if err := os.RemoveAll(dir); err == nil {
		t.Fatal("plain removal of a read-only tree succeeded; the test needs it to fail")
	}
	if err := removeTree(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("stat after removeTree = %v, want not exist", err)
	}
}
