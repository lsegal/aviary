package projects

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/projects/core"
	"github.com/lsegal/aviary/internal/scheduler"
	"github.com/lsegal/aviary/internal/store"
)

// A run balancing several models with no engine running counts every model
// eligible, since there is no runner to report quota, and still refuses the
// run for the missing engine.
func TestManagerRunProjectTaskBalancesModelsWithoutAnEngine(t *testing.T) {
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
	m := newTestManager(t)
	m.Reconcile(&config.Config{
		Models: config.ModelsConfig{Defaults: &config.ModelDefaults{Model: config.Models("cli/codex")}},
		Agents: []config.AgentConfig{{Name: "coder", Model: config.Models("cli/codex"), Projects: config.AgentProjectsConfig{{Target: "o/r"}}}},
	})
	run := scheduler.ProjectRun{TaskID: "bot/balance", Project: "o/r", Prompt: "x", Model: config.Models("cli/codex/gpt-5", "cli/claude/opus")}
	if _, err := m.RunProjectTask(context.Background(), run); !errors.Is(err, ErrEngineNotRunning) {
		t.Fatalf("err = %v, want ErrEngineNotRunning", err)
	}
}

// A Retry of a job the board does not have is refused with findJob's error.
func TestManagerScheduledRetryUnknownJob(t *testing.T) {
	m := newTestManager(t)
	m.running = &engineRun{engine: &Engine{}}
	m.snapshot.Store(&core.Snapshot{Jobs: []core.JobSnapshot{
		{Number: 1, Target: "o/r", Kind: core.JobKindSchedule, ScheduleID: "bot/digest", Status: "complete"},
	}})
	id, err := m.ScheduledRetry("o/r", 9)
	if err == nil || !strings.Contains(err.Error(), "no job o/r#9") || id != "" {
		t.Fatalf("ScheduledRetry(o/r#9) = %q, %v; want the missing job reported", id, err)
	}
}

// The default clone runs `gh repo clone REPOSITORY DIR` and reports gh's
// output when it fails.
func TestCloneProjectRepositoryRunsGH(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in gh is a shell script")
	}
	t.Run("clones", func(t *testing.T) {
		bin := t.TempDir()
		writeScript(t, filepath.Join(bin, "gh"), `[ "$1 $2" = "repo clone" ] || exit 2
mkdir -p "$4" && printf '%s' "$3" > "$4/CLONED"
`)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		dir := filepath.Join(t.TempDir(), "checkout")
		if err := cloneProjectRepository(t.Context(), "o/r", dir); err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(filepath.Join(dir, "CLONED")); err != nil || string(got) != "o/r" {
			t.Fatalf("clone wrote %q (%v), want o/r cloned into the directory", got, err)
		}
	})
	t.Run("fails", func(t *testing.T) {
		bin := t.TempDir()
		writeScript(t, filepath.Join(bin, "gh"), `echo "  GraphQL: Could not resolve to a Repository  " >&2
exit 1
`)
		t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
		err := cloneProjectRepository(t.Context(), "o/missing", filepath.Join(t.TempDir(), "checkout"))
		if err == nil || !strings.HasPrefix(err.Error(), "gh repo clone: exit status 1: GraphQL: Could not resolve to a Repository") {
			t.Fatalf("err = %v, want gh's trimmed output", err)
		}
	})
}

// compiledRunThatClones is a precompiled run whose script clones its
// repository and returns the clone's error, or "done".
func compiledRunThatClones() scheduler.ProjectRun {
	return scheduler.ProjectRun{TaskID: "bot/c", Project: "o/r", Prompt: "x",
		RunCompiled: func(ctx context.Context, clone func(context.Context) (string, error), _ func(string, ...any)) (string, error) {
			if _, err := clone(ctx); err != nil {
				return "", err
			}
			return "done", nil
		}}
}

// failCloneRepository fails the test if a run clones a repository.
func failCloneRepository(t *testing.T) {
	t.Helper()
	prev := cloneProjectRepository
	cloneProjectRepository = func(context.Context, string, string) error {
		t.Error("cloned a repository with no checkout to clone into")
		return nil
	}
	t.Cleanup(func() { cloneProjectRepository = prev })
}

// A precompiled run with no usable clone root falls back to the model
// without cloning, logging why.
func TestEngineCompiledProjectTaskWithoutACloneRoot(t *testing.T) {
	file := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	w := &Engine{}
	w.clones.tempDirs = []string{file}
	failCloneRepository(t)
	var output bytes.Buffer
	compiled, fellBack := w.runCompiledProjectTask(t.Context(), compiledProjectRun{key: "o/r#1", run: compiledRunThatClones(), output: &output})
	if compiled || !fellBack {
		t.Fatalf("compiled, fellBack = %v, %v; want a fallback", compiled, fellBack)
	}
	if !strings.Contains(output.String(), "precompiled script failed") || !strings.Contains(output.String(), file) {
		t.Fatalf("log = %q, want the unusable clone root reported", output.String())
	}
}

// A precompiled run that cannot create its checkout under the clone root
// falls back to the model without cloning.
func TestEngineCompiledProjectTaskCannotCreateItsCheckout(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions do not stop file creation on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	root := t.TempDir()
	if err := os.Chmod(root, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(root, 0o700) })
	w := &Engine{}
	w.clones.tempDirs = []string{root}
	failCloneRepository(t)
	var output bytes.Buffer
	compiled, fellBack := w.runCompiledProjectTask(t.Context(), compiledProjectRun{key: "o/r#1", run: compiledRunThatClones(), output: &output})
	if compiled || !fellBack {
		t.Fatalf("compiled, fellBack = %v, %v; want a fallback", compiled, fellBack)
	}
	if !strings.Contains(output.String(), "aviary-schedule-") {
		t.Fatalf("log = %q, want the failed checkout reported", output.String())
	}
}

// A clone that cannot be removed after the run is reported in the Code Loop
// log; the run itself still completes.
func TestEngineCompiledProjectTaskLogsAFailedCloneRemoval(t *testing.T) {
	w := &Engine{}
	root, cloned := stubProjectClone(t, w)
	var removed []string
	prev := removeProjectCheckout
	removeProjectCheckout = func(dir string) error {
		removed = append(removed, dir)
		return errors.New("device busy")
	}
	t.Cleanup(func() { removeProjectCheckout = prev })
	var log, output bytes.Buffer
	w.Out = &log
	var checkout string
	compiled, fellBack := w.runCompiledProjectTask(t.Context(), compiledProjectRun{
		key: "o/r#7", run: compiledRunThatClones(), repository: "o/other", output: &output,
		updateSession: func(session AgentSession) { checkout = session.CheckoutDirectory },
	})
	if !compiled || fellBack {
		t.Fatalf("compiled, fellBack = %v, %v; want the script completed", compiled, fellBack)
	}
	if len(*cloned) != 1 || (*cloned)[0] != "o/other" {
		t.Fatalf("cloned %v, want the run's repository", *cloned)
	}
	if filepath.Dir(checkout) != root || len(removed) != 1 || removed[0] != checkout {
		t.Fatalf("removed %v, want the checkout %s under %s", removed, checkout, root)
	}
	want := "scheduled run o/r#7: removing its clone " + checkout + ": device busy"
	if !strings.Contains(log.String(), want) {
		t.Fatalf("Code Loop log = %q, want %q", log.String(), want)
	}
	if !strings.Contains(output.String(), "done") {
		t.Fatalf("job log = %q, want the script's result", output.String())
	}
}

// A run stopped while its script runs neither completes nor falls back.
func TestEngineCompiledProjectTaskStoppedDoesNotFallBack(t *testing.T) {
	w := &Engine{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	run := scheduler.ProjectRun{TaskID: "bot/c", Project: "o/r", Prompt: "x",
		RunCompiled: func(ctx context.Context, _ func(context.Context) (string, error), _ func(string, ...any)) (string, error) {
			return "", ctx.Err()
		}}
	var output bytes.Buffer
	compiled, fellBack := w.runCompiledProjectTask(ctx, compiledProjectRun{key: "o/r#1", run: run, output: &output})
	if compiled || fellBack {
		t.Fatalf("compiled, fellBack = %v, %v; want neither for a stopped run", compiled, fellBack)
	}
	if output.Len() != 0 {
		t.Fatalf("log = %q, want nothing logged for a stop", output.String())
	}
}
