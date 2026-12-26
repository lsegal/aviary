package update

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceCheckout_PrefersGitModeCheckoutThenWorkingDirectory(t *testing.T) {
	checkout := initCheckout(t, "module github.com/lsegal/aviary\n")
	withGitMode(t, "dev", "/src/aviary", false)
	t.Chdir(filepath.Join(checkout, "internal"))
	if got := SourceCheckout(); got != "/src/aviary" {
		t.Fatalf("SourceCheckout() = %q, want the git-mode checkout", got)
	}

	checkoutDir = func() string { return "" }
	if got := SourceCheckout(); got != checkout {
		t.Fatalf("SourceCheckout() = %q, want the working directory's checkout %q", got, checkout)
	}
	t.Chdir(t.TempDir())
	if got := SourceCheckout(); got != "" {
		t.Fatalf("SourceCheckout() = %q outside a checkout, want none", got)
	}
	other := initCheckout(t, "module example.com/other\n")
	t.Chdir(other)
	if got := SourceCheckout(); got != "" {
		t.Fatalf("SourceCheckout() = %q in another module, want none", got)
	}
}

func TestFindCheckout_ExecutableLookupFailure(t *testing.T) {
	t.Setenv(CheckoutEnv, "")
	orig := executablePath
	executablePath = func() (string, error) { return "", errors.New("no executable") }
	t.Cleanup(func() { executablePath = orig })
	if got := findCheckout(); got != "" {
		t.Fatalf("findCheckout() = %q without an executable path, want none", got)
	}
}

func TestShortSHA(t *testing.T) {
	if got := shortSHA("0123456789abcdef"); got != "0123456789ab" {
		t.Fatalf("shortSHA(long) = %q", got)
	}
	for _, in := range []string{"", "abc", "0123456789ab"} {
		if got := shortSHA(in); got != in {
			t.Fatalf("shortSHA(%q) = %q, want it unchanged", in, got)
		}
	}
}

func TestModulePath_NoModuleLine(t *testing.T) {
	for _, mod := range []string{"", "go 1.25\n", "// module github.com/lsegal/aviary\n", "module a b\n"} {
		if got := modulePath([]byte(mod)); got != "" {
			t.Fatalf("modulePath(%q) = %q, want none", mod, got)
		}
	}
}

func TestRunGit_ReportsFailureWithOutput(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
	dir := t.TempDir()
	out, err := runGit(context.Background(), dir, "rev-parse", "HEAD")
	if err == nil || out != "" {
		t.Fatalf("runGit outside a repository = %q, %v; want an error", out, err)
	}
	if msg := err.Error(); !strings.HasPrefix(msg, "git rev-parse HEAD: ") || !strings.Contains(strings.ToLower(msg), "not a git repository") {
		t.Fatalf("err = %q, want the command and git's output", msg)
	}
}

func TestGitCount_CountsAndReportsErrors(t *testing.T) {
	checkout, _ := setupCheckout(t)
	ctx := context.Background()
	gitT(t, checkout, "fetch", "-q")
	if n, err := gitCount(ctx, checkout, "HEAD..@{upstream}"); err != nil || n != 1 {
		t.Fatalf("gitCount behind = %d, %v; want 1", n, err)
	}
	if n, err := gitCount(ctx, checkout, "no-such-ref..HEAD"); err == nil || n != 0 {
		t.Fatalf("gitCount bad range = %d, %v; want an error", n, err)
	}
}

// withHeadCache saves and restores checkoutHead's cache around a test.
func withHeadCache(t *testing.T) {
	t.Helper()
	headMu.Lock()
	dir, sha, at := headDir, headSHA, headReadAt
	headDir, headSHA = "", ""
	headMu.Unlock()
	t.Cleanup(func() {
		headMu.Lock()
		headDir, headSHA, headReadAt = dir, sha, at
		headMu.Unlock()
	})
}

func TestRefreshHead_TracksChangesAndKeepsLastKnownOnFailure(t *testing.T) {
	withHeadCache(t)
	checkout, _ := setupCheckout(t)
	ctx := context.Background()
	first := gitT(t, checkout, "rev-parse", "HEAD")
	if got := refreshHead(ctx, checkout); got != first {
		t.Fatalf("refreshHead = %q, want %q", got, first)
	}
	commitFile(t, checkout, "b.txt", "b")
	second := gitT(t, checkout, "rev-parse", "HEAD")
	if got := refreshHead(ctx, checkout); got != second {
		t.Fatalf("refreshHead after a commit = %q, want %q", got, second)
	}
	if err := os.Rename(filepath.Join(checkout, ".git"), filepath.Join(checkout, "git.moved")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(checkout))
	if got := refreshHead(ctx, checkout); got != second {
		t.Fatalf("refreshHead on a failed read = %q, want the last known %q", got, second)
	}
	if got := refreshHead(ctx, t.TempDir()); got != "" {
		t.Fatalf("refreshHead in another directory = %q, want none", got)
	}
}

func TestGitBlocker(t *testing.T) {
	cases := []struct {
		name string
		st   GitState
		want string
	}{
		{"no upstream", GitState{Branch: "feature"}, "branch feature has no upstream"},
		{"dirty", GitState{Dir: "/src", Upstream: "origin/main", Dirty: true}, "the checkout at /src has uncommitted changes"},
		{"diverged", GitState{Branch: "main", Upstream: "origin/main", Ahead: 2, Behind: 3}, "(2 local, 3 upstream commits)"},
		{"ahead only", GitState{Branch: "main", Upstream: "origin/main", Ahead: 2}, ""},
		{"behind only", GitState{Branch: "main", Upstream: "origin/main", Behind: 3}, ""},
	}
	for _, c := range cases {
		got := gitBlocker(c.st)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: gitBlocker = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestReadGitState_DetachedHeadHasNoUpstream(t *testing.T) {
	withHeadCache(t)
	checkout, _ := setupCheckout(t)
	gitT(t, checkout, "checkout", "-q", "--detach")
	st, err := ReadGitState(context.Background(), checkout)
	if err != nil {
		t.Fatalf("ReadGitState: %v", err)
	}
	if st.Branch != "HEAD" || st.Upstream != "" || st.Fetched || st.Behind != 0 {
		t.Fatalf("detached state = %+v, want no upstream and no fetch", st)
	}
	res, err := gitCheckResult(context.Background(), checkout)
	if err != nil {
		t.Fatalf("gitCheckResult: %v", err)
	}
	if res.UpgradeSupported || res.UpgradeAvailable || res.LatestVersion != "" || !strings.Contains(res.Message, "has no upstream") {
		t.Fatalf("detached check = %+v, want updating blocked for lack of an upstream", res)
	}
}

func TestReadGitState_NotARepository(t *testing.T) {
	withHeadCache(t)
	t.Setenv("GIT_CEILING_DIRECTORIES", os.TempDir())
	dir := t.TempDir()
	if _, err := readGitState(context.Background(), dir); err == nil {
		t.Fatal("readGitState outside a repository succeeded")
	}
	res, err := readGitCheckResult(context.Background(), dir)
	if err == nil || res.Message != err.Error() || res.Git == nil {
		t.Fatalf("readGitCheckResult = %+v, %v; want the error as the message", res, err)
	}
	if _, err := gitPull(context.Background(), dir); err == nil {
		t.Fatal("gitPull outside a repository succeeded")
	}
}

func TestGitCheckResult_FetchFailure(t *testing.T) {
	withHeadCache(t)
	checkout, _ := setupCheckout(t)
	gitT(t, checkout, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "missing.git"))
	res, err := gitCheckResult(context.Background(), checkout)
	if err == nil || !strings.Contains(err.Error(), "git fetch") {
		t.Fatalf("err = %v, want the fetch failure", err)
	}
	if res.Message != err.Error() || res.Git == nil || res.Git.Fetched || res.Git.Upstream != "origin/main" {
		t.Fatalf("result = %+v, want the failed fetch reported with the git state", res)
	}
}

func TestGitCheckResult_ReportsBehindAndDiverged(t *testing.T) {
	withHeadCache(t)
	checkout, other := setupCheckout(t)
	ctx := context.Background()
	res, err := gitCheckResult(ctx, checkout)
	if err != nil {
		t.Fatalf("gitCheckResult: %v", err)
	}
	if !res.UpgradeAvailable || !res.UpgradeSupported || res.Message != "origin/main is 1 commit(s) ahead of this checkout." {
		t.Fatalf("behind check = %+v", res)
	}
	if want := gitT(t, other, "rev-parse", "HEAD"); res.LatestVersion != want {
		t.Fatalf("LatestVersion = %q, want %q", res.LatestVersion, want)
	}

	commitFile(t, checkout, "local.txt", "local")
	res, err = gitCheckResult(ctx, checkout)
	if err != nil {
		t.Fatalf("gitCheckResult: %v", err)
	}
	if !res.UpgradeAvailable || res.UpgradeSupported || !strings.Contains(res.Message, "has diverged from origin/main (1 local, 1 upstream commits)") {
		t.Fatalf("diverged check = %+v", res)
	}
}

func TestGitCheckResult_UpToDate(t *testing.T) {
	withHeadCache(t)
	checkout, _ := setupCheckout(t)
	gitT(t, checkout, "pull", "-q", "--ff-only")
	res, err := gitCheckResult(context.Background(), checkout)
	if err != nil {
		t.Fatalf("gitCheckResult: %v", err)
	}
	if res.UpgradeAvailable || !res.UpgradeSupported || res.Message != "" {
		t.Fatalf("up-to-date check = %+v, want nothing to report", res)
	}
	pull, err := GitPull(context.Background(), checkout)
	if err != nil {
		t.Fatalf("GitPull: %v", err)
	}
	if pull.Commits != 0 || pull.From != pull.To || pull.Head == "" {
		t.Fatalf("up-to-date pull = %+v, want no commits pulled", pull)
	}
}

func TestGitCheckResult_ReportsLockWaitCancellation(t *testing.T) {
	withHeadCache(t)
	checkout, _ := setupCheckout(t)
	updaterSem <- struct{}{}
	t.Cleanup(func() { <-updaterSem })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := gitCheckResult(ctx, checkout)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the cancelled lock wait", err)
	}
	if res.Message != err.Error() || res.Git != nil || res.CheckedAt.IsZero() {
		t.Fatalf("result = %+v, want the lock error as the message", res)
	}
}

func TestExecutablePath_ReportsLookupFailureAndResolvesSymlinks(t *testing.T) {
	orig := osExecutable
	t.Cleanup(func() { osExecutable = orig })
	osExecutable = func() (string, error) { return "", errors.New("no executable") }
	if got, err := executablePath(); err == nil || got != "" {
		t.Fatalf("executablePath() = %q, %v; want the lookup error", got, err)
	}

	dir := t.TempDir()
	target := filepath.Join(dir, "aviary-real")
	if err := os.WriteFile(target, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	osExecutable = func() (string, error) { return target, nil }
	want, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := executablePath(); err != nil || got != want {
		t.Fatalf("executablePath() = %q, %v; want %q", got, err, want)
	}
}

func TestSourceCheckout_WorkingDirectoryLookupFailure(t *testing.T) {
	withGitMode(t, "dev", "", false)
	checkoutDir = func() string { return "" }
	orig := getwd
	getwd = func() (string, error) { return "", errors.New("no working directory") }
	t.Cleanup(func() { getwd = orig })
	if got := SourceCheckout(); got != "" {
		t.Fatalf("SourceCheckout() = %q without a working directory, want none", got)
	}
}

func TestReadGitState_StatusFailure(t *testing.T) {
	withHeadCache(t)
	checkout, _ := setupCheckout(t)
	// A corrupt index fails git status while HEAD still resolves.
	if err := os.WriteFile(filepath.Join(checkout, ".git", "index"), []byte("not an index"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := readGitState(context.Background(), checkout)
	if err == nil || !strings.Contains(err.Error(), "git status") {
		t.Fatalf("readGitState = %+v, %v; want the status failure", st, err)
	}
	if st.Branch != "main" || st.Dirty || st.Upstream != "" || st.Fetched {
		t.Fatalf("state = %+v, want only the branch read", st)
	}
}

func TestReadGitState_UpstreamGoneAfterFetch(t *testing.T) {
	withHeadCache(t)
	checkout, _ := setupCheckout(t)
	// The upstream branch is deleted on the remote, so a pruning fetch
	// removes the tracking ref the behind count needs.
	remote := gitT(t, checkout, "remote", "get-url", "origin")
	gitT(t, remote, "update-ref", "-d", "refs/heads/main")
	gitT(t, checkout, "config", "fetch.prune", "true")
	st, err := readGitState(context.Background(), checkout)
	if err == nil || !strings.Contains(err.Error(), "git rev-list --count HEAD..@{upstream}") {
		t.Fatalf("readGitState = %+v, %v; want the behind count failure", st, err)
	}
	if st.Upstream != "origin/main" || !st.Fetched || st.Behind != 0 {
		t.Fatalf("state = %+v, want the fetched upstream with no count", st)
	}
}
