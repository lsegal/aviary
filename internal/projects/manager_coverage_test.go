package projects

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/projects/browser"
	"github.com/lsegal/aviary/internal/projects/core"
)

// hasLog reports whether any logged line contains want.
func hasLog(m *Manager, want string) bool {
	logs, _ := m.logsSince(0, 0)
	return slices.ContainsFunc(logs, func(line string) bool { return strings.Contains(line, want) })
}

// TestManagerSavedProjectAndResolveTarget checks a saved project is told
// apart from a runtime watch, and a target spelled another way resolves to
// the spelling it is watched under.
func TestManagerSavedProjectAndResolveTarget(t *testing.T) {
	m := newTestManager(t)
	m.Reconcile(ownedBy(config.ProjectsConfig{Delivery: DeliveryPoll}, "o/saved"))
	if err := m.AddWatch(Watch{Targets: []string{"o/watched"}, Agent: "coder", Settings: config.ProjectsConfig{Delivery: DeliveryPoll}}); err != nil {
		t.Fatal(err)
	}
	if !m.IsSavedProject(" o/saved ") {
		t.Error("a saved project was not reported as saved")
	}
	if m.IsSavedProject("o/watched") || m.IsSavedProject("o/other") {
		t.Error("a runtime watch or an unknown target was reported as saved")
	}
	for input, want := range map[string]string{
		" o/saved ":                       "o/saved",
		"https://github.com/o/saved":      "o/saved",
		"https://github.com/o/watched":    "o/watched",
		" https://github.com/x/unwatched": "https://github.com/x/unwatched",
	} {
		if got := m.ResolveTarget(input); got != want {
			t.Errorf("ResolveTarget(%q) = %q, want %q", input, got, want)
		}
	}
}

// TestManagerSettingsRejectionsEmptyTheModelViews checks settings that do
// not resolve leave the model views empty and the not-running reason naming
// the rejection, rather than a stale or partial answer.
func TestManagerSettingsRejectionsEmptyTheModelViews(t *testing.T) {
	m := newTestManager(t)
	m.Reconcile(ownedBy(config.ProjectsConfig{UnblockInterval: "soon"}, "o/r"))
	if got := m.ProjectModels(); len(got) != 0 {
		t.Errorf("project models with rejected settings = %v", got)
	}
	if got := m.ProjectKindModels(); len(got) != 0 {
		t.Errorf("project kind models with rejected settings = %v", got)
	}
	err := m.notRunning()
	if !errors.Is(err, ErrEngineNotRunning) || !strings.Contains(err.Error(), "projects.unblock_interval") {
		t.Fatalf("notRunning with rejected settings = %v", err)
	}
}

// TestManagerNotRunningWhileHeldOrStarting checks the reasons given for a
// missing engine that is neither turned off nor failed.
func TestManagerNotRunningWhileHeldOrStarting(t *testing.T) {
	m := newTestManager(t)
	m.Reconcile(ownedBy(config.ProjectsConfig{Delivery: DeliveryPoll}, "o/r"))
	m.mu.Lock()
	m.engineOff = false
	m.mu.Unlock()
	m.held.Store(true)
	if err := m.notRunning(); !errors.Is(err, ErrEngineNotRunning) || !strings.Contains(err.Error(), "safe restart is holding it") {
		t.Fatalf("held engine = %v", err)
	}
	m.held.Store(false)
	if err := m.notRunning(); !errors.Is(err, ErrEngineNotRunning) || !strings.Contains(err.Error(), "still starting") {
		t.Fatalf("starting engine = %v", err)
	}
}

// TestManagerSettingsResolveWebhookAndBrowserOptions checks the webhook
// settings are carried into the engine's, and browser delivery that cannot
// open a visible browser is rejected with the reason.
func TestManagerSettingsResolveWebhookAndBrowserOptions(t *testing.T) {
	m := newTestManager(t)
	m.Reconcile(ownedBy(config.ProjectsConfig{Delivery: DeliveryWebhook, Webhook: &config.ProjectsWebhookConfig{Path: "/hooks/x", Listen: "127.0.0.1:9"}}, "o/r"))
	m.mu.Lock()
	s, err := m.settingsLocked()
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	if s.Webhook.Path != "/hooks/x" || s.Webhook.Listen != "127.0.0.1:9" || s.Webhook.NgrokBinary == "" {
		t.Fatalf("webhook settings = %+v", s.Webhook)
	}

	previous := headedEnvironmentCheck
	t.Cleanup(func() { headedEnvironmentCheck = previous })
	headedEnvironmentCheck = func() error { return errors.New("no display server") }
	m.Reconcile(ownedBy(config.ProjectsConfig{Delivery: DeliveryBrowser, BrowserVisible: true}, "o/r"))
	m.mu.Lock()
	_, err = m.settingsLocked()
	m.mu.Unlock()
	if err == nil || !strings.Contains(err.Error(), "no display server") {
		t.Fatalf("visible browser without a display = %v", err)
	}
}

// TestManagerKindModelPoolsAndUnresolvedKindModels checks a project's merge
// model naming several models becomes a balanced pool, and one naming no
// CLI model leaves the kind inheriting the job model.
func TestManagerKindModelPoolsAndUnresolvedKindModels(t *testing.T) {
	m := newTestManager(t)
	m.Reconcile(&config.Config{
		Agents: []config.AgentConfig{{Name: "coder", Model: config.Models("cli/codex"), Projects: config.AgentProjectsConfig{
			{Target: "o/pool", MergeModel: config.Models("claude/haiku", "codex/gpt-5")},
			{Target: "o/none", MergeModel: config.Models("anthropic/claude-opus")},
		}}},
		Projects: config.ProjectsConfig{Delivery: DeliveryPoll},
	})
	m.mu.Lock()
	s, err := m.settingsLocked()
	m.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	merge := config.ProjectJobKindMerge
	if got := s.KindAgents[merge]["o/pool"]; !reflect.DeepEqual(got, []string{"claude/haiku", "codex/gpt-5"}) {
		t.Fatalf("pooled merge specs = %v", got)
	}
	if pool, ok := s.KindPools[merge]["o/pool"]; !ok || !pool.Balanced() {
		t.Fatalf("merge pool = %+v, %v; want a balanced pool", pool, ok)
	}
	if _, ok := s.KindAgents[merge]["o/none"]; ok {
		t.Fatalf("a merge model with no CLI spec still got specs: %v", s.KindAgents[merge]["o/none"])
	}
	kinds := m.ProjectKindModels()
	if got := kinds["o/pool"][merge]; !slices.Equal(got.Primaries, []string{"claude/haiku", "codex/gpt-5"}) {
		t.Fatalf("pooled merge model = %+v", got)
	}
}

// TestManagerSetWatchModeRejectsAnUnknownMode checks a bad mode is refused
// and a target without a runtime watch is reported as not found.
func TestManagerSetWatchModeRejectsAnUnknownMode(t *testing.T) {
	m := newTestManager(t)
	if found, err := m.SetWatchMode("o/r", "sideways"); err == nil || found {
		t.Fatalf("SetWatchMode with an unknown mode = %v, %v", found, err)
	}
	if found, err := m.SetWatchMode("o/unwatched", "manual"); err != nil || found {
		t.Fatalf("SetWatchMode on a target with no runtime watch = %v, %v", found, err)
	}
}

// TestProjectModelWithoutSpecs checks the model views of a project with no
// job specs and of shared unblock settings without any agent to run on.
func TestProjectModelWithoutSpecs(t *testing.T) {
	if got := newProjectModel(nil, config.ModelChoice{}, "agent coder"); got.Model != "" || got.Fallbacks == nil || got.Source != "agent coder" {
		t.Fatalf("model without specs = %+v", got)
	}
	got := sharedUnblockModel(engineSettings{UnblockModel: "gpt-5"})
	if got.Model != "" || got.Source != unblockSourceShared {
		t.Fatalf("shared unblock model without an agent = %+v", got)
	}
	if got := sharedUnblockModel(engineSettings{UnblockAgent: "codex/"}); got.Model != "codex/" || got.Source != unblockSourceShared {
		t.Fatalf("shared unblock model naming an unparsable agent = %+v", got)
	}
	pooled := sharedUnblockModel(engineSettings{UnblockAgent: "codex", UnblockModel: "gpt-5, gpt-5.5"})
	if pooled.Model != "codex/gpt-5" || !slices.Equal(pooled.Primaries, []string{"codex/gpt-5", "codex/gpt-5.5"}) || pooled.Balance == "" {
		t.Fatalf("shared unblock model over several models = %+v", pooled)
	}
}

// TestStatusCLIsSkipBlankSpecs checks a blank agent spec lists no provider.
func TestStatusCLIsSkipBlankSpecs(t *testing.T) {
	got := statusCLIs([]string{"", "codex/gpt-5"}, nil)
	if len(got) != 1 || got[0].Name != "codex" || !slices.Equal(got[0].Models, []string{"gpt-5"}) {
		t.Fatalf("statusCLIs = %+v", got)
	}
}

// TestManagerSetJobObserver checks the job observer reaches the reporter
// that notifies it.
func TestManagerSetJobObserver(t *testing.T) {
	m := newTestManager(t)
	m.SetJobObserver(func(core.JobSnapshot, string, string) {
		// The test only checks that the observer is wired to the reporter.
	})
	m.reports.mu.Lock()
	defer m.reports.mu.Unlock()
	if m.reports.observer == nil {
		t.Fatal("the job observer was not handed to the reporter")
	}
}

// TestManagerStartRunWiresObserversAndTools checks a started engine hands
// rate limit notices to the observer, its runner the job tool server and a
// clone root, and that an engine whose Run fails reports why.
func TestManagerStartRunWiresObserversAndTools(t *testing.T) {
	m := newTestManager(t)
	stubEngineIO(t, m)
	recordLogs(t, m)
	var notice atomic.Pointer[core.GitHubRateLimit]
	m.SetRateLimitObserver(func(status core.GitHubRateLimit) { notice.Store(&status) })
	m.SetJobToolServer(func(JobScope) (JobMCP, error) { return JobMCP{}, nil })
	settings := engineSettings{Targets: []string{"o/r"}, Agents: []string{"codex"}, AllowedCommenters: []string{"octo"}, Delivery: DeliveryPoll, Interval: time.Hour, Concurrency: 1, TempDirs: []string{t.TempDir()}}
	run, err := m.startRun(settings)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.stopRun(run, exitFinal) })
	status := core.GitHubRateLimit{Limited: true}
	run.engine.RateLimitNotice(status)
	if got := notice.Load(); got == nil || !got.Limited {
		t.Fatalf("rate limit notice = %v, want it passed to the observer", got)
	}
	runner := run.engine.Runner.(CommandRunner)
	if runner.JobTools == nil {
		t.Fatal("the runner was not handed the job tool server")
	}
	// The runner picks clone roots through the engine, whatever room the
	// host's temp directories have.
	root, err := runner.CloneRoot()
	wantRoot, wantErr := run.engine.CloneRoot()
	if root != wantRoot || fmt.Sprint(err) != fmt.Sprint(wantErr) {
		t.Fatalf("runner clone root = %q, %v; engine's = %q, %v", root, err, wantRoot, wantErr)
	}

	settings.Concurrency = 0
	broken, err := m.startRun(settings)
	if err != nil {
		t.Fatal(err)
	}
	<-broken.done
	m.stopRun(broken, exitFinal)
	m.mu.Lock()
	startErr := m.startErr
	m.mu.Unlock()
	if !strings.Contains(startErr, "concurrency must be positive") || !hasLog(m, "projects engine stopped") {
		t.Fatalf("start error = %q, want the engine's Run failure", startErr)
	}
}

// TestManagerBrowserDeliveryStart checks browser delivery that cannot launch
// a browser fails the start, and one that can wires the engine to it and
// registers its close with the engine's cleanup.
func TestManagerBrowserDeliveryStart(t *testing.T) {
	m := newTestManager(t)
	stubEngineIO(t, m)
	recordLogs(t, m)
	startBrowserDriver = func(context.Context, browser.Config) (*browser.Browser, error) {
		return nil, errors.New("chrome is missing")
	}
	settings := engineSettings{Targets: []string{"o/r"}, Agents: []string{"codex"}, AllowedCommenters: []string{"octo"}, Delivery: DeliveryBrowser, Interval: time.Hour, Concurrency: 1}
	if run, err := m.startRun(settings); err == nil || !strings.Contains(err.Error(), "chrome is missing") || !strings.Contains(err.Error(), "delivery: poll") {
		t.Fatalf("startRun without a browser = %v, %v", run, err)
	}

	driver := &browser.Browser{}
	var launched browser.Config
	startBrowserDriver = func(_ context.Context, cfg browser.Config) (*browser.Browser, error) {
		launched = cfg
		return driver, nil
	}
	profile := t.TempDir()
	run := &engineRun{engine: &Engine{Interval: BrowserInterval, Comments: GHCLI{}}, settings: engineSettings{Browser: BrowserOptions{Profile: profile}}}
	if err := m.startBrowser(t.Context(), run, GHCLI{}); err != nil {
		t.Fatal(err)
	}
	if launched.Profile != profile || run.driver != driver || run.signIn == nil {
		t.Fatalf("launched %+v, driver %v, sign-in %v", launched, run.driver, run.signIn)
	}
	if len(run.cleanup) != 1 || !hasLog(m, "browser delivery reading GitHub through Aviary's browser") {
		t.Fatalf("cleanups = %d; want the browser closed with the engine", len(run.cleanup))
	}
}

// TestManagerApplyLiveReportsARefusedUpdate checks a live settings update an
// engine never accepts is reported rather than dropped.
func TestManagerApplyLiveReportsARefusedUpdate(t *testing.T) {
	m := newTestManager(t)
	recordLogs(t, m)
	run := &engineRun{engine: &Engine{notReadyWait: time.Millisecond}, filters: core.NewFilterOverrides(nil), manual: core.NewManualTargets(nil)}
	if err := m.applyLive(run, engineSettings{Concurrency: 1}); !errors.Is(err, core.ErrNotReady) {
		t.Fatalf("applyLive to an engine that is not ready = %v", err)
	}
	if !hasLog(m, "projects settings not applied") {
		t.Fatal("the refused update was not logged")
	}
}

// TestManagerStopBudgetsDoNotHangShutdown checks a stuck engine or stuck
// background work is given up on once its budget runs out.
func TestManagerStopBudgetsDoNotHangShutdown(t *testing.T) {
	drain, background := shutdownDrainBudget, backgroundStopBudget
	t.Cleanup(func() { shutdownDrainBudget, backgroundStopBudget = drain, background })
	shutdownDrainBudget, backgroundStopBudget = 10*time.Millisecond, 10*time.Millisecond
	m := newTestManager(t)
	recordLogs(t, m)

	var cancelled, cleaned bool
	run := &engineRun{
		checkpointer: newShutdownCheckpointer(&activeAgents{}, m.logf),
		cancel:       func() { cancelled = true },
		done:         make(chan struct{}),
		cleanup:      []func(){func() { cleaned = true }},
	}
	m.stopRun(run, exitFinal)
	if !cancelled || !cleaned || !hasLog(m, "projects engine was still stopping") {
		t.Fatalf("stuck engine: cancelled %v, cleaned %v", cancelled, cleaned)
	}

	m.background.Add(1)
	defer m.background.Done()
	m.waitBackground()
	if !hasLog(m, "projects background work was still running") {
		t.Fatal("stuck background work was not given up on")
	}
}

// TestManagerWebhookStartSkipsUnavailableHooksAndRestartsTheTunnel runs
// webhook delivery against a stand-in ngrok: a project GitHub sends no push
// events for is skipped, a repository whose hook cannot be configured fails
// the start, an unusable tunnel URL fails it too, and a tunnel that does not
// reach the listener is restarted.
func TestManagerWebhookStartSkipsUnavailableHooksAndRestartsTheTunnel(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stand-in ngrok is a shell script")
	}
	bin := t.TempDir()
	m := newTestManager(t)
	stubEngineIO(t, m)
	recordLogs(t, m)
	// Webhook calls go through the gh executable; a stand-in keeps them off
	// GitHub and refuses o/fail's hooks.
	writeScript(t, filepath.Join(bin, "gh"), `cat > /dev/null
case "$*" in
*repos/o/fail/hooks*) echo 'hooks are forbidden' >&2; exit 1 ;;
esac
echo '[]'
`)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	m.ghRunCommand = func(context.Context, ...string) ([]byte, error) {
		return projectItemsResponse(), nil
	}
	start := func(targets []string, ngrokBinary string) (*engineRun, error) {
		return m.startRun(engineSettings{
			Targets: targets, Agents: []string{"codex"}, AllowedCommenters: []string{"octo"},
			Delivery: DeliveryWebhook, Interval: time.Hour, Concurrency: 1,
			Webhook: config.ProjectsWebhookConfig{Listen: "127.0.0.1:0", Path: "/hooks/github", NgrokBinary: ngrokBinary},
		})
	}

	badURL := filepath.Join(bin, "bad-url-ngrok")
	writeScript(t, badURL, `echo '{"lvl":"info","msg":"started tunnel","url":"not a url"}'
exec sleep 60
`)
	if run, err := start([]string{"o/r"}, badURL); err == nil || !strings.Contains(err.Error(), "invalid ngrok public URL") {
		t.Fatalf("startRun with an unusable tunnel URL = %v, %v", run, err)
	}

	// The first tunnel points at a dead port; its replacement reaches the
	// listener.
	count := filepath.Join(bin, "count")
	flaky := filepath.Join(bin, "flaky-ngrok")
	writeScript(t, flaky, `for a; do addr=$a; done
n=$(($(cat `+count+` 2>/dev/null || echo 0) + 1))
echo $n > `+count+`
case $n in
1) echo '{"lvl":"info","msg":"started tunnel","url":"http://127.0.0.1:1"}' ;;
*) echo '{"lvl":"info","msg":"started tunnel","url":"http://'"$addr"'"}' ;;
esac
exec sleep 60
`)
	if run, err := start([]string{"https://github.com/users/octocat/projects/3", "o/fail"}, flaky); err == nil || !strings.Contains(err.Error(), "hooks are forbidden") {
		t.Fatalf("startRun with a hook that cannot be configured = %v, %v", run, err)
	}
	if !hasLog(m, "periodic synchronization") {
		t.Fatal("the project without push events was not reported and skipped")
	}
	if err := os.Remove(count); err != nil {
		t.Fatal(err)
	}

	run, err := start([]string{"https://github.com/users/octocat/projects/3", "o/r"}, flaky)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.stopRun(run, exitFinal) })
	run.engine.Webhooks(t.Context())
	if !hasLog(m, "is not reachable") || !run.engine.WebhookOnline() {
		t.Fatal("the unreachable tunnel was not restarted onto the listener")
	}
}
