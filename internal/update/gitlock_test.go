package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofrs/flock"
)

func fastLockRetries(t *testing.T, delays ...time.Duration) {
	t.Helper()
	orig := lockRetryDelays
	lockRetryDelays = delays
	t.Cleanup(func() { lockRetryDelays = orig })
}

func TestGitPull_ConcurrentTriggersPullOnce(t *testing.T) {
	checkout, _ := setupCheckout(t)
	const n = 5
	results := make([]GitPullResult, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], errs[i] = GitPull(WithCaller(context.Background(), "test"), checkout)
		}()
	}
	wg.Wait()
	pulls := 0
	for i := range n {
		if errs[i] != nil {
			t.Fatalf("GitPull %d: %v", i, errs[i])
		}
		pulls += results[i].Commits
	}
	if pulls != 1 {
		t.Fatalf("pulled %d commit(s) across %d triggers, want exactly one pull: %+v", pulls, n, results)
	}
}

func TestGitPull_WaitsForAnotherProcessesUpdaterLock(t *testing.T) {
	checkout, _ := setupCheckout(t)
	other := flock.New(filepath.Join(checkout, ".git", updaterLockName))
	if ok, err := other.TryLock(); err != nil || !ok {
		t.Fatalf("taking the updater lock: %v %v", ok, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	before := gitT(t, checkout, "rev-parse", "HEAD")
	if _, err := GitPull(ctx, checkout); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("GitPull while another process holds the lock: err = %v, want a deadline", err)
	}
	if after := gitT(t, checkout, "rev-parse", "HEAD"); after != before {
		t.Fatal("pulled while another process held the updater lock")
	}

	go func() {
		time.Sleep(200 * time.Millisecond)
		_ = other.Unlock()
	}()
	res, err := GitPull(context.Background(), checkout)
	if err != nil || res.Commits != 1 {
		t.Fatalf("GitPull after the lock was released = %+v, %v", res, err)
	}
}

func TestReadGitState_PollingLeavesTheIndexAlone(t *testing.T) {
	checkout, _ := setupCheckout(t)
	index := filepath.Join(checkout, ".git", "index")
	// A changed mtime on a tracked file makes git status refresh the
	// index, taking index.lock, unless optional locks are off.
	future := time.Now().Add(time.Hour)
	if err := os.Chtimes(filepath.Join(checkout, "go.mod"), future, future); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(index)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	if _, err := ReadGitState(context.Background(), checkout); err != nil {
		t.Fatalf("ReadGitState: %v", err)
	}
	if _, err := gitCheckResult(context.Background(), checkout); err != nil {
		t.Fatalf("gitCheckResult: %v", err)
	}
	after, err := os.Stat(index)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("polling rewrote the index (mtime %v → %v), so it took index.lock", before.ModTime(), after.ModTime())
	}

	// Control: plain git status does refresh this index.
	gitT(t, checkout, "status", "--porcelain")
	if again, _ := os.Stat(index); again.ModTime().Equal(before.ModTime()) {
		t.Skip("this git does not refresh the index on status; the check above proves nothing here")
	}
}

func TestGitPull_RetriesWhileAnotherGitHoldsIndexLock(t *testing.T) {
	checkout, _ := setupCheckout(t)
	fastLockRetries(t, 50*time.Millisecond, 100*time.Millisecond, 200*time.Millisecond, 400*time.Millisecond, 800*time.Millisecond)
	lock := filepath.Join(checkout, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(250 * time.Millisecond)
		_ = os.Remove(lock)
	}()
	res, err := GitPull(context.Background(), checkout)
	if err != nil || res.Commits != 1 {
		t.Fatalf("GitPull = %+v, %v, want the pull to succeed once the lock is gone", res, err)
	}
}

func TestGitPull_ReportsBusyAndStaleIndexLocks(t *testing.T) {
	checkout, _ := setupCheckout(t)
	fastLockRetries(t, time.Millisecond, time.Millisecond)
	lock := filepath.Join(checkout, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := GitPull(context.Background(), checkout)
	if !errors.Is(err, ErrGitBusy) || ErrorCode(err) != ErrCodeGitBusy {
		t.Fatalf("GitPull with a fresh index.lock: err = %v, want ErrGitBusy", err)
	}
	if strings.Contains(err.Error(), "exit status") {
		t.Fatalf("busy error %q carries raw git output", err)
	}
	if err := RemoveStaleIndexLock(context.Background(), checkout); !errors.Is(err, ErrGitBusy) {
		t.Fatalf("RemoveStaleIndexLock on a fresh lock: err = %v, want it left alone", err)
	}
	if _, err := os.Stat(lock); err != nil {
		t.Fatalf("a fresh lock was removed: %v", err)
	}

	old := time.Now().Add(-2 * staleIndexLockAge)
	if err := os.Chtimes(lock, old, old); err != nil {
		t.Fatal(err)
	}
	_, err = GitPull(context.Background(), checkout)
	var stale *StaleLockError
	if !errors.As(err, &stale) || ErrorCode(err) != ErrCodeGitStaleLock {
		t.Fatalf("GitPull with an old index.lock: err = %v, want a StaleLockError", err)
	}
	if err := RemoveStaleIndexLock(context.Background(), checkout); err != nil {
		t.Fatalf("RemoveStaleIndexLock: %v", err)
	}
	if res, err := GitPull(context.Background(), checkout); err != nil || res.Commits != 1 {
		t.Fatalf("GitPull after removing the stale lock = %+v, %v", res, err)
	}
}

func TestRunGit_InterruptsInsteadOfKilling(t *testing.T) {
	checkout, _ := setupCheckout(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// A cancelled read-only command still fails; the write path ignores the
	// cancellation and runs to completion.
	if _, err := runGit(ctx, checkout, "status"); err == nil {
		t.Fatal("runGit with a cancelled context succeeded")
	}
	if _, err := runGitWrite(ctx, checkout, "fetch", "--quiet"); err != nil {
		t.Fatalf("runGitWrite with a cancelled caller: %v", err)
	}
}

func TestStaleLockError_MessageAndErrorCodes(t *testing.T) {
	stale := &StaleLockError{Path: "/repo/.git/index.lock", Age: 25*time.Minute + 40*time.Second}
	if got, want := stale.Error(), "a stale git lock (/repo/.git/index.lock, 26m0s old) is blocking updates"; got != want {
		t.Fatalf("Error() = %q, want %q", got, want)
	}
	for _, tc := range []struct {
		name string
		err  error
		want string
	}{
		{"nil", nil, ""},
		{"other", errors.New("network down"), ""},
		{"stale", stale, ErrCodeGitStaleLock},
		{"wrapped stale", fmt.Errorf("pull: %w", stale), ErrCodeGitStaleLock},
		{"busy", ErrGitBusy, ErrCodeGitBusy},
		{"wrapped busy", fmt.Errorf("%w (index.lock)", ErrGitBusy), ErrCodeGitBusy},
	} {
		if got := ErrorCode(tc.err); got != tc.want {
			t.Errorf("ErrorCode(%s) = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// notGitDir returns an empty directory git will not resolve to any
// enclosing repository.
func notGitDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
	return dir
}

func sameDir(t *testing.T, got, want string) bool {
	t.Helper()
	a, err := os.Stat(got)
	if err != nil {
		t.Fatalf("stat %s: %v", got, err)
	}
	b, err := os.Stat(want)
	if err != nil {
		t.Fatalf("stat %s: %v", want, err)
	}
	return os.SameFile(a, b)
}

func TestGitDir_DirectoryWorktreeAndMissing(t *testing.T) {
	checkout, _ := setupCheckout(t)
	ctx := context.Background()
	common := filepath.Join(checkout, ".git")
	if got := gitDir(ctx, checkout); !filepath.IsAbs(got) || !sameDir(t, got, common) {
		t.Fatalf("gitDir(checkout) = %q, want %q", got, common)
	}

	// A linked worktree has a .git file; its updater lock must still live in
	// the shared git directory so every worktree serializes on one lock.
	wt := filepath.Join(t.TempDir(), "wt")
	gitT(t, checkout, "worktree", "add", "-q", wt)
	if info, err := os.Stat(filepath.Join(wt, ".git")); err != nil || info.IsDir() {
		t.Fatalf("worktree .git should be a file: %v %v", info, err)
	}
	if got := gitDir(ctx, wt); !sameDir(t, got, common) {
		t.Fatalf("gitDir(worktree) = %q, want the common dir %q", got, common)
	}

	plain := notGitDir(t)
	if got, want := gitDir(ctx, plain), filepath.Join(plain, ".git"); got != want {
		t.Fatalf("gitDir(non-repo) = %q, want the fallback %q", got, want)
	}
}

func TestWithUpdaterLock_CancelledWhileAnotherUpdaterRuns(t *testing.T) {
	checkout, _ := setupCheckout(t)
	updaterSem <- struct{}{}
	released := false
	release := func() {
		if !released {
			released = true
			<-updaterSem
		}
	}
	defer release()

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	ran := false
	err := withUpdaterLock(ctx, checkout, func() error { ran = true; return nil })
	if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "waiting for another update check") {
		t.Fatalf("withUpdaterLock while busy: err = %v, want a deadline waiting for the other check", err)
	}
	if ran {
		t.Fatal("fn ran without the updater lock")
	}

	release()
	if err := withUpdaterLock(context.Background(), checkout, func() error { ran = true; return nil }); err != nil || !ran {
		t.Fatalf("withUpdaterLock after release: ran=%v err=%v", ran, err)
	}
}

func TestWithUpdaterLock_RecordsHolderAndReturnsFnError(t *testing.T) {
	checkout, _ := setupCheckout(t)
	want := errors.New("boom")
	lockPath := filepath.Join(checkout, ".git", updaterLockName)
	err := withUpdaterLock(WithCaller(context.Background(), "watch"), checkout, func() error {
		// On Windows flock holds a byte-range lock that blocks every other
		// handle, so the holder record cannot be written or read there.
		if runtime.GOOS == "windows" {
			return want
		}
		holder, err := os.ReadFile(lockPath)
		if err != nil {
			t.Errorf("reading the updater lock: %v", err)
		}
		if got := fmt.Sprintf("pid %d (watch)\n", os.Getpid()); string(holder) != got {
			t.Errorf("lock holder = %q, want %q", holder, got)
		}
		return want
	})
	if !errors.Is(err, want) {
		t.Fatalf("withUpdaterLock = %v, want fn's error", err)
	}
	// The lock is released afterwards, so another process can take it.
	other := flock.New(lockPath)
	if ok, err := other.TryLock(); err != nil || !ok {
		t.Fatalf("updater lock still held after fn returned: %v %v", ok, err)
	}
	_ = other.Unlock()
}

func TestWithUpdaterLock_ReportsUnopenableLock(t *testing.T) {
	// Outside a repository the lock falls back to <dir>/.git, which does not
	// exist, so the lock file cannot be created.
	dir := notGitDir(t)
	ran := false
	err := withUpdaterLock(context.Background(), dir, func() error { ran = true; return nil })
	if err == nil || !strings.Contains(err.Error(), "taking the updater lock") {
		t.Fatalf("withUpdaterLock outside a repository: err = %v, want a lock error", err)
	}
	if ran {
		t.Fatal("fn ran without the updater lock")
	}
}

func TestRemoveStaleIndexLock_NoLockIsANoOp(t *testing.T) {
	checkout, _ := setupCheckout(t)
	if err := RemoveStaleIndexLock(context.Background(), checkout); err != nil {
		t.Fatalf("RemoveStaleIndexLock without an index.lock: %v", err)
	}
	if _, err := os.Stat(filepath.Join(checkout, ".git", "index.lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("index.lock after a no-op removal: %v", err)
	}
	if res, err := GitPull(context.Background(), checkout); err != nil || res.Commits != 1 {
		t.Fatalf("GitPull after the no-op = %+v, %v", res, err)
	}
}

func TestRemoveStaleIndexLock_ReportsUnreadableLock(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need extra privileges on Windows")
	}
	checkout, _ := setupCheckout(t)
	// An index.lock symlink through a regular file makes Stat fail with
	// ENOTDIR rather than not-exist, so the lock's age is unknowable.
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	lockPath := filepath.Join(checkout, ".git", "index.lock")
	if err := os.Symlink(filepath.Join(file, "index.lock"), lockPath); err != nil {
		t.Fatal(err)
	}
	err := RemoveStaleIndexLock(context.Background(), checkout)
	if err == nil || errors.Is(err, os.ErrNotExist) || errors.Is(err, ErrGitBusy) {
		t.Fatalf("RemoveStaleIndexLock with an unreadable index.lock: err = %v, want the Stat error", err)
	}
	if _, statErr := os.Lstat(lockPath); statErr != nil {
		t.Fatalf("index.lock removed despite the Stat error: %v", statErr)
	}
}

func TestRunGitRetrying_GivesUpWhenCancelledDuringBackoff(t *testing.T) {
	checkout, _ := setupCheckout(t)
	fastLockRetries(t, time.Hour)
	lock := filepath.Join(checkout, ".git", "index.lock")
	if err := os.WriteFile(lock, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	start := time.Now()
	_, err := runGitRetrying(ctx, checkout, "add", "go.mod")
	if !errors.Is(err, ErrGitBusy) || !strings.Contains(err.Error(), "index.lock") {
		t.Fatalf("runGitRetrying cancelled mid-backoff: err = %v, want ErrGitBusy naming the lock", err)
	}
	if elapsed := time.Since(start); elapsed > time.Minute {
		t.Fatalf("runGitRetrying waited %v instead of stopping at the deadline", elapsed)
	}
}
