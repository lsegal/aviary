package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/mattn/go-isatty"
	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/logging"
	internalmcp "github.com/lsegal/aviary/internal/mcp"
	"github.com/lsegal/aviary/internal/projects"
	"github.com/lsegal/aviary/internal/server"
)

// watchOptions holds the watch command flags.
type watchOptions struct {
	agent             string
	concurrency       int
	interval          string
	delivery          string
	readyState        string
	filter            []string
	allIssues         bool
	allowedCommenters []string
	yolo              bool
	noMerge           bool
	noChangelog       bool
	browserVision     bool
	browserVisible    bool
	noWebUI           bool
	noTUI             bool
	manual            bool
}

var watchOpts watchOptions

var watchCmd = &cobra.Command{
	Use:   "watch [TARGET ...]",
	Short: "Watch GitHub projects and fix ready issues with a CLI provider",
	Long: `Watch repositories, GitHub Project boards and Discussions boards, and run
gh-fix (or gh-discuss for new Discussion threads) in a CLI provider on every
issue matching the issue filter, up to a concurrency limit.

With no TARGET the current checkout's origin repository is watched. TARGET is
OWNER/REPO, a repository URL, a Project board URL, a Discussions URL, or the
projects: and discussions: shorthands.

A watch is a one-off session that never changes your Aviary config. It runs
its own Aviary server against a temporary config and data directory
(aviary-watch-<PID>-* in the system temp directory), holding the session's
config, state, sessions, jobs and clone bookkeeping. Only two things are
shared with your own Aviary, both read in place and never copied:

  - the browser profile, so your GitHub sign-in is reused;
  - provider credentials: CLI provider sign-ins, auth: references and tokens.

The session copies your providers, browser, approval and Code Loop settings;
flags override the Code Loop settings. The targets run under --agent, else the
agent of yours that owns them, else models.defaults. Use 'aviary project add'
to watch a project permanently.

Jobs run on that agent's model and fallbacks unless a job model override is
set, the Code Loop settings' model and fallbacks: repeatable --model and
--fallback (in the order given), else the AVIARY_WATCH_MODEL and
AVIARY_WATCH_FALLBACKS (comma-separated) environment variables, else
projects.model and projects.fallbacks in your aviary.yaml. Each is a model of
a provider reached through a CLI, as claude/opus or claude:opus, whose CLI
must be installed:

  aviary watch --model claude:opus --fallback codex:gpt-6.1-terra

Repeating --model lists interchangeable primary models: each new job is
assigned one of them with quota, by --model-balance (round_robin, the
default, or random), and keeps it until it is restarted or its quota runs
out. Fallbacks are tried only once every primary is out of quota:

  aviary watch --model claude:opus --model codex:gpt-6.1-terra --model-balance random

The session's server listens on localhost only, on the first free port from
your server port (default 16677) up, and serves a minimal web UI with no token
prompt: Code Loop and Scheduled Tasks only. Chat, agent and channel settings,
System pages and their API are unavailable. A full-screen TUI shows the same
board in the terminal: status filters, scheduled tasks, board mode, job
actions, live logs and stats. Its prompt chat (c to open or close, / to
type) talks to the Code Loop agent in the same session as the web board's
prompt chat: enter sends, shift+enter (or alt+enter) adds a line, up/down recall inputs, tab
switches to the transcript, where n/N and enter jump from a #123 reference
to its job, and esc returns to the board. ? lists every key. --no-webui serves no web UI, and --no-tui prints
the Code Loop log instead of the TUI (the default when output is not a
terminal).

Ctrl+C, SIGTERM, SIGHUP, quitting the TUI or a fatal error ends the session:
running jobs are stopped and checkpointed, then the temporary directory is
removed. A directory left behind by a killed session is removed by the next
watch once its PID is gone.

--manual starts the targets in manual mode: the session never searches them
for issues or reads their boards, so nothing is picked up on its own. Jobs
start only when you queue them (the board's Queue menu, or gh-fix,
gh-safe-merge and gh-discuss through project_job_queue), from scheduled
project tasks, or from the Code Loop agent's tools, and those jobs are still
followed through comments, CI and merge. The board's project menu switches a
target between manual and watch while the session runs.`,
	RunE: runWatch,
}

func init() {
	f := watchCmd.Flags()
	f.StringVar(&watchOpts.agent, "agent", "", "Aviary agent the targets run under; its model and fallbacks pick the jobs' CLI providers (default: the agent that owns the target, else models.defaults)")
	f.StringArray("model", nil, "CLI provider model the jobs run with in place of the agent's, such as claude/opus or claude:opus; repeat it to balance new jobs across several (env AVIARY_WATCH_MODEL, comma-separated; config projects.model)")
	f.String("model-balance", "", "how jobs are balanced across several --model values: round_robin (default) or random (config projects.model_balance)")
	f.StringArray("fallback", nil, "CLI provider model jobs fall back to, repeatable, tried in the order given (env AVIARY_WATCH_FALLBACKS, comma-separated; config projects.fallbacks)")
	// --provider is the deprecated name of --model, kept out of help and
	// completions until it is removed.
	f.String("provider", "", "deprecated: use --model")
	_ = f.MarkHidden("provider")
	f.IntVar(&watchOpts.concurrency, "concurrency", 0, "jobs that run at once (default 3)")
	f.StringVar(&watchOpts.interval, "interval", "", "time between GitHub polls (default 20s for browser delivery, 30s otherwise)")
	f.StringVar(&watchOpts.delivery, "delivery", "", "browser, poll or webhook (default browser: read GitHub through Aviary's browser, signed in as you)")
	f.StringVar(&watchOpts.readyState, "ready-state", "", "project board status that marks an item ready (default Todo or Ready)")
	f.StringArrayVar(&watchOpts.filter, "filter", nil, `issue search filter, repeatable (default "assignee:@me")`)
	f.BoolVar(&watchOpts.allIssues, "all-issues", false, "drop the issue filter and pick up every open issue")
	f.BoolVar(&watchOpts.manual, "manual", false, "manual mode: never search for issues; only work you queue, scheduled project tasks and agent tools start jobs")
	f.StringSliceVar(&watchOpts.allowedCommenters, "allowed-commenters", nil, "GitHub logins whose comments steer jobs (default the authenticated gh user)")
	f.BoolVar(&watchOpts.yolo, "yolo", false, "run jobs in the full approval mode: no CLI sandboxes or permission checks")
	f.BoolVar(&watchOpts.noMerge, "no-merge", false, "leave finished pull requests ready for a human to merge")
	f.BoolVar(&watchOpts.noChangelog, "no-changelog", false, "skip changelog entries in gh-fix pull requests")
	f.BoolVar(&watchOpts.browserVision, "browser-vision", false, "browser delivery: read pages it no longer recognizes from capped screenshots")
	f.BoolVar(&watchOpts.browserVisible, "browser-visible", false, "browser delivery: show the browser it reads with, for debugging")
	f.BoolVar(&watchOpts.noWebUI, "no-webui", false, "don't serve the session's web UI")
	f.BoolVar(&watchOpts.noTUI, "no-tui", false, "print the Code Loop log instead of showing the TUI")
	rootCmd.AddCommand(watchCmd)
}

// watchTargets resolves the command's targets, defaulting to the current
// checkout's origin repository.
func watchTargets(args []string) ([]string, error) {
	if len(args) == 0 {
		repo, ok := projects.OriginTarget()
		if !ok {
			return nil, errors.New("no TARGET given and the current directory has no GitHub origin remote")
		}
		args = []string{repo}
	}
	targets := make([]string, 0, len(args))
	for _, arg := range args {
		target, err := projects.ExpandTarget(arg)
		if err != nil {
			return nil, err
		}
		targets = append(targets, target)
	}
	return targets, nil
}

// watchAgent turns --agent, --model, --fallback and the deprecated
// --provider into the agent the session runs under. --provider works as
// --model with a warning on warn; passing both is an error.
func watchAgent(flags *pflag.FlagSet, warn io.Writer) (watchAgentChoice, error) {
	agent, _ := flags.GetString("agent")
	choice := watchAgentChoice{Name: agent}
	// GetStringArray drops an empty --model "", which must still be refused.
	var models []string
	if flag := flags.Lookup("model"); flag != nil {
		slice, ok := flag.Value.(pflag.SliceValue)
		if !ok {
			return choice, errors.New("--model is not a repeatable flag")
		}
		models = slice.GetSlice()
	}
	fallbacks, _ := flags.GetStringArray("fallback")
	balance, _ := flags.GetString("model-balance")
	modelFlag := "--model"
	if flags.Changed("provider") {
		if flags.Changed("model") {
			return choice, errors.New("--provider is the deprecated name of --model; pass only --model")
		}
		_, _ = fmt.Fprintln(warn, "--provider is deprecated; use --model")
		provider, _ := flags.GetString("provider")
		models = []string{provider}
		modelFlag = "--provider"
	}
	if flags.Changed("model") || flags.Changed("provider") {
		for _, model := range models {
			spec, err := watchModelSpec(modelFlag, model)
			if err != nil {
				return choice, err
			}
			choice.Model = append(choice.Model, config.ModelEntry{Model: spec})
		}
	}
	if flags.Changed("model-balance") {
		normalized, err := config.NormalizeModelBalance(balance)
		if err != nil {
			return choice, fmt.Errorf("--model-balance: %w", err)
		}
		choice.ModelBalance = normalized
	}
	for _, fallback := range fallbacks {
		spec, err := watchModelSpec("--fallback", fallback)
		if err != nil {
			return choice, err
		}
		choice.Fallbacks = append(choice.Fallbacks, spec)
	}
	return choice, nil
}

// watchModelSpec checks that a model flag's value is <provider>/<model>
// or the <provider>:<model> shorthand; config.ValidateProjectModel checks
// the provider and its CLI once the session's config is known.
func watchModelSpec(flag, value string) (string, error) {
	spec := strings.TrimSpace(value)
	sep := "/"
	if !strings.Contains(spec, "/") {
		sep = ":"
	}
	provider, name, ok := strings.Cut(spec, sep)
	if !ok || provider == "" || strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("%s %q is not a model: expected <provider>/<model>, such as claude/opus", flag, value)
	}
	return spec, nil
}

// watchMode is the mode --manual starts the targets in.
func watchMode() string {
	if watchOpts.manual {
		return config.ProjectModeManual
	}
	return ""
}

// watchSettings turns the flags into the settings the watch overrides.
func watchSettings() (config.ProjectsConfig, error) {
	settings := config.ProjectsConfig{
		Concurrency:       watchOpts.concurrency,
		Interval:          watchOpts.interval,
		ReadyState:        watchOpts.readyState,
		Filter:            watchOpts.filter,
		AllIssues:         watchOpts.allIssues,
		AllowedCommenters: watchOpts.allowedCommenters,
		Yolo:              watchOpts.yolo,
		NoMerge:           watchOpts.noMerge,
		NoChangelog:       watchOpts.noChangelog,
		BrowserVision:     watchOpts.browserVision,
		BrowserVisible:    watchOpts.browserVisible,
	}
	if watchOpts.concurrency < 0 {
		return settings, errors.New("--concurrency cannot be negative")
	}
	if watchOpts.interval != "" {
		if d, err := time.ParseDuration(watchOpts.interval); err != nil || d <= 0 {
			return settings, fmt.Errorf("--interval %q is not a positive duration", watchOpts.interval)
		}
	}
	switch delivery := strings.ToLower(watchOpts.delivery); delivery {
	case "", projects.DeliveryBrowser:
		settings.Delivery = delivery
	case projects.DeliveryPoll, projects.DeliveryWebhook:
		if watchOpts.browserVision || watchOpts.browserVisible {
			return settings, fmt.Errorf("--browser-vision and --browser-visible apply only to browser delivery, not %s", delivery)
		}
		settings.Delivery = delivery
	default:
		return settings, fmt.Errorf("--delivery must be browser, poll or webhook, not %q", watchOpts.delivery)
	}
	return settings, nil
}

// Environment variables that set the watch's job model when the flags don't.
const (
	watchModelEnv     = "AVIARY_WATCH_MODEL"
	watchFallbacksEnv = "AVIARY_WATCH_FALLBACKS"
)

// withWatchModelEnv fills the choice's model from AVIARY_WATCH_MODEL and its
// fallbacks from the comma-separated AVIARY_WATCH_FALLBACKS when --model and
// --fallback leave them unset.
func withWatchModelEnv(choice watchAgentChoice, getenv func(string) string) watchAgentChoice {
	if choice.Model.Empty() {
		choice.Model, _ = config.ParseModelList(getenv(watchModelEnv))
	}
	if len(choice.Fallbacks) == 0 {
		for _, fallback := range strings.Split(getenv(watchFallbacksEnv), ",") {
			if fallback = strings.TrimSpace(fallback); fallback != "" {
				choice.Fallbacks = append(choice.Fallbacks, fallback)
			}
		}
	}
	return choice
}

func runWatch(cmd *cobra.Command, args []string) error {
	targets, err := watchTargets(args)
	if err != nil {
		return usageError{err}
	}
	settings, err := watchSettings()
	if err != nil {
		return usageError{err}
	}
	agent, err := watchAgent(cmd.Flags(), cmd.ErrOrStderr())
	if err != nil {
		return usageError{err}
	}
	agent = withWatchModelEnv(agent, os.Getenv)
	out := cmd.OutOrStdout()
	sources, global, err := resolveGlobalWatchSources(cfgFile)
	if err != nil {
		return err
	}
	for _, dir := range sweepStaleWatchDirs(os.TempDir()) {
		_, _ = fmt.Fprintf(out, "Removed %s, left behind by an earlier watch.\n", dir)
	}
	session, err := startWatchSession(os.TempDir(), watchSessionParams{
		global:   global,
		sources:  sources,
		choice:   agent,
		targets:  targets,
		mode:     watchMode(),
		settings: settings,
	})
	// The session directory goes on every way out, a panic included.
	defer endWatchSession(session, cmd.ErrOrStderr())
	if err != nil {
		return err
	}
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	tui := !watchOpts.noTUI && isatty.IsTerminal(os.Stdout.Fd())
	return runWatchSession(ctx, out, session, targets, tui, !watchOpts.noWebUI)
}

// interruptSignals stop a long-running command such as a watch session or
// a model download, so its cleanup runs before the process exits.
var interruptSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

// runWatchSession serves the session until a signal arrives, the TUI quits
// or the server fails, then stops it: Code Loop checkpoints running jobs and
// agents stop before this returns.
func runWatchSession(ctx context.Context, out io.Writer, session *watchSession, targets []string, tui, webUI bool) error {
	// The session keeps its logs in memory: a log file would hold its
	// directory open, and Windows cannot remove an open file.
	if err := watchInitLogging(); err != nil {
		_, _ = fmt.Fprintf(out, "warning: failed to initialize logging: %v\n", err)
	}
	cfg, err := config.Load(session.ConfigPath)
	if err != nil {
		return fmt.Errorf("loading the watch session config: %w", err)
	}
	tok, _, err := server.LoadOrGenerateToken()
	if err != nil {
		return fmt.Errorf("creating the session token: %w", err)
	}
	if err := server.WritePID(); err != nil {
		return fmt.Errorf("writing PID: %w", err)
	}
	defer server.RemovePID() //nolint:errcheck

	defer enterWatchServerMode(out, tui, webUI)()

	removePortFile, err := writeWatchPortFile(session.Port)
	if err != nil {
		return err
	}
	defer removePortFile()

	ctx, stop := signal.NotifyContext(ctx, interruptSignals...)
	defer stop()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	srv := server.New(cfg, tok)
	served := make(chan error, 1)
	go func() { served <- serveWatch(ctx, srv, tok, session.ConfigPath) }()

	webURL := ""
	if webUI {
		webURL = fmt.Sprintf("%s/agents/%s/projects", watchWebBase(session.Port), url.PathEscape(session.Agent))
	}
	title := strings.Join(targets, ", ")
	if !tui {
		_, _ = fmt.Fprintf(out, "Watching %s in an isolated session (Ctrl+C stops it).\n", title)
		if webURL != "" {
			_, _ = fmt.Fprintf(out, "Code Loop: %s\n", webURL)
		}
	}
	call, stream, closeCalls, err := watchToolCalls(ctx)
	if err != nil {
		cancel()
		serveErr := <-served
		if ctx.Err() != nil && errors.Is(err, context.Canceled) {
			// A signal arrived while the session was starting.
			err = serveErr
		}
		return err
	}
	defer closeCalls()

	if tui {
		err = waitWatchTUI(cancel, served, func() error { return runWatchTUI(ctx, call, stream, title, webURL) })
	} else {
		err = waitWatchLogs(ctx, cancel, served, out, call)
	}
	_, _ = fmt.Fprintln(out, "Watch session ended.")
	return err
}

// enterWatchServerMode puts the server in the watch session's minimal mode,
// warning when the web UI it serves without the TUI has no assets. The
// returned func restores the default modes.
func enterWatchServerMode(out io.Writer, tui, webUI bool) func() {
	server.SetMinimalMode(true)
	server.SetWebUIEnabled(webUI)
	if webUI && !tui {
		if problem := server.WebAssetsProblem(); problem != "" {
			_, _ = fmt.Fprintf(out, "warning: %s\n", problem)
		}
	}
	return func() {
		server.SetWebUIEnabled(true)
		server.SetMinimalMode(false)
	}
}

// waitWatchTUI runs the TUI until it quits or the server stops, then stops
// the other and returns the first error.
func waitWatchTUI(cancel context.CancelFunc, served <-chan error, runTUI func() error) error {
	tuiDone := make(chan error, 1)
	go func() { tuiDone <- runTUI() }()
	select {
	case err := <-tuiDone:
		cancel()
		if serveErr := <-served; err == nil {
			err = serveErr
		}
		return err
	case err := <-served:
		cancel()
		<-tuiDone //nolint:errcheck // the server stopped first, so its error is the one returned
		return err
	}
}

// waitWatchLogs prints the server's logs until it stops.
func waitWatchLogs(ctx context.Context, cancel context.CancelFunc, served <-chan error, out io.Writer, call watchToolCaller) error {
	logsDone := make(chan struct{})
	go func() {
		printWatchLogs(ctx, out, call)
		close(logsDone)
	}()
	err := <-served
	cancel()
	<-logsDone
	return err
}

// Environment variables scripts/dev-watch.mjs (pnpm dev:watch) sets to put
// the Vite dev server in front of a watch session.
const (
	// watchPortFileEnv names a file the session writes its server's port
	// to once it is chosen, and removes when the session ends, so the dev
	// server can proxy to whichever free port the session took.
	watchPortFileEnv = "AVIARY_WATCH_PORT_FILE"
	// watchWebURLEnv is the base URL the session's web UI is opened at in
	// place of the session's own server.
	watchWebURLEnv = "AVIARY_WATCH_WEB_URL"
)

// writeWatchPortFile writes port to the file watchPortFileEnv names, if any,
// and returns a func removing it.
func writeWatchPortFile(port int) (func(), error) {
	path := os.Getenv(watchPortFileEnv)
	if path == "" {
		return func() { /* no port file was written, so none to remove */ }, nil
	}
	if err := os.WriteFile(path, []byte(strconv.Itoa(port)+"\n"), 0o600); err != nil {
		return nil, fmt.Errorf("writing %s: %w", watchPortFileEnv, err)
	}
	return func() { _ = os.Remove(path) }, nil
}

// watchWebBase is the base URL the session's web UI is opened at.
func watchWebBase(port int) string {
	if base := strings.TrimRight(os.Getenv(watchWebURLEnv), "/"); base != "" {
		return base
	}
	return fmt.Sprintf("http://127.0.0.1:%d", port)
}

// watchInitLogging sets up the session's in-memory logs; tests replace it
// to simulate a failure.
var watchInitLogging = logging.InitMemory

// watchServer is the part of *server.Server that serveWatch runs.
type watchServer interface {
	ListenAndServe(ctx context.Context) error
}

// newWatchServer builds the server serveWatch starts again after a
// restart; tests replace it to watch the restart loop.
var newWatchServer = func(cfg *config.Config, tok string) watchServer { return server.New(cfg, tok) }

// serveWatch runs the session's server until ctx ends, starting it again
// when a config change needs a restart.
func serveWatch(ctx context.Context, srv watchServer, tok, configPath string) error {
	for {
		err := srv.ListenAndServe(ctx)
		if err == nil || ctx.Err() != nil {
			return shutdownErr(err)
		}
		if !errors.Is(err, server.ErrRestartRequired) {
			return err
		}
		cfg, loadErr := config.Load(configPath)
		if loadErr != nil {
			return fmt.Errorf("reloading the watch session config: %w", loadErr)
		}
		if current, err := server.LoadToken(); err == nil {
			tok = current // follow a token rotated since the last start
		}
		srv = newWatchServer(cfg, tok)
	}
}

// watchToolCalls connects an in-process MCP client to the session's server,
// for the TUI and the log printer: a plain tool call, and one streaming the
// tool's progress, as the prompt chat's turns need.
func watchToolCalls(ctx context.Context) (watchToolCaller, watchStreamCaller, func(), error) {
	client, err := internalmcp.NewInProcessClient(ctx, internalmcp.NewServer())
	if err != nil {
		return nil, nil, nil, fmt.Errorf("connecting to the watch session: %w", err)
	}
	call := func(ctx context.Context, name string, args map[string]any) (string, error) {
		return client.CallToolText(ctx, name, args)
	}
	return call, watchStreamCalls(client), func() { _ = client.Close() }, nil
}

// watchStreamCalls calls tools on client with their progress handed to
// onProgress; a tool's error result is an error.
func watchStreamCalls(client *internalmcp.InProcessClient) watchStreamCaller {
	return func(ctx context.Context, name string, args map[string]any, onProgress func(string)) (string, error) {
		result, err := client.CallToolWithProgress(ctx, name, args, func(message string) bool {
			onProgress(message)
			return false
		})
		if err != nil {
			return "", err
		}
		var text strings.Builder
		for _, content := range result.Content {
			if t, ok := content.(*sdkmcp.TextContent); ok {
				text.WriteString(t.Text)
			}
		}
		if result.IsError {
			return "", errors.New(strings.TrimSpace(text.String()))
		}
		return text.String(), nil
	}
}

// printWatchLogs prints the Code Loop log until ctx ends.
func printWatchLogs(ctx context.Context, out io.Writer, call watchToolCaller) {
	offset := 0
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()
	for {
		raw, err := call(ctx, "project_status", map[string]any{"log_offset": offset})
		if err == nil {
			var status struct {
				Logs   []string `json:"recent_logs"`
				Offset float64  `json:"log_offset"`
			}
			if json.Unmarshal([]byte(raw), &status) == nil {
				for _, line := range status.Logs {
					_, _ = fmt.Fprintln(out, line)
				}
				offset = int(status.Offset)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
