package mcp

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/browser"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/llm"
	"github.com/lsegal/aviary/internal/store"
)

// Dispatcher selects the right MCP client — in-process or remote —
// based on whether the Aviary server is currently running.
type Dispatcher struct {
	serverURL string
	token     string
	remote    bool
}

// NewDispatcher creates a Dispatcher targeting the given server URL. It uses
// the server when the local one is running and an in-process server otherwise.
func NewDispatcher(serverURL, token string) *Dispatcher {
	return &Dispatcher{
		serverURL: serverURL,
		token:     token,
	}
}

// NewRemoteDispatcher creates a Dispatcher that always uses the server at
// serverURL, as for an explicit --server. It never falls back to an
// in-process server, so an unreachable server is an error.
func NewRemoteDispatcher(serverURL, token string) *Dispatcher {
	d := NewDispatcher(serverURL, token)
	d.remote = true
	return d
}

// Resolve returns a connected Client.
// For a remote dispatcher, or when the local server is running (PID file
// present and process alive), it returns a RemoteClient. Otherwise it returns
// an InProcessClient connected to a fresh local server.
func (d *Dispatcher) Resolve(ctx context.Context) (Client, error) {
	c, err := d.resolve(ctx)
	if err != nil {
		return nil, err
	}
	return c, nil
}

// progressCallClient is a Client that also hands progress messages back. Both
// clients Resolve returns are one.
type progressCallClient interface {
	Client
	progressClient
}

func (d *Dispatcher) resolve(ctx context.Context) (progressCallClient, error) {
	if d.ServerRunning() {
		tok := d.token
		if tok == "" {
			// Try to load token from disk.
			var err error
			tok, err = loadStoredToken()
			if err != nil {
				return nil, fmt.Errorf("loading token for %s: %w", d.serverURL, err)
			}
		}
		return NewRemoteClient(ctx, d.serverURL, tok)
	}

	// Server not running — create a local in-process client.
	if err := ensureInProcessDeps(); err != nil {
		return nil, err
	}
	srv := NewServer()
	return NewInProcessClient(ctx, srv)
}

// BrowserOverrides are browser settings that take precedence over the
// config's browser section when the dispatcher starts an in-process server.
// Empty or zero fields keep the config's value.
type BrowserOverrides struct {
	Binary     string
	CDPPort    int
	ProfileDir string
}

var browserOverrides BrowserOverrides

// SetBrowserOverrides sets the browser settings an in-process server uses in
// place of the config's. They have no effect on a running server, which uses
// its own browser manager.
func SetBrowserOverrides(o BrowserOverrides) { browserOverrides = o }

// apply returns c with o's non-empty fields in place of c's.
func (o BrowserOverrides) apply(c config.BrowserConfig) config.BrowserConfig {
	if o.Binary != "" {
		c.Binary = o.Binary
	}
	if o.CDPPort != 0 {
		c.CDPPort = o.CDPPort
	}
	if o.ProfileDir != "" {
		c.ProfileDir = o.ProfileDir
	}
	return c
}

func ensureInProcessDeps() error {
	// If deps were explicitly set (by the server or tests), use them as-is.
	if depsSet {
		return nil
	}

	if err := store.EnsureDirs(); err != nil {
		return fmt.Errorf("ensuring data directories: %w", err)
	}

	cfg, err := config.Load("")
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}

	authPath := filepath.Join(store.SubDir(store.DirAuth), "credentials.json")
	authStore, _ := auth.NewFileStore(authPath)

	factory := llm.NewFactory(fileAuthResolver(authStore), cfg.ProviderOptions)
	if authStore != nil {
		factory.WithTokenSetter(authStore.Set)
	}
	agents := agent.NewManager(factory)
	agents.Reconcile(cfg)

	browserCfg := browserOverrides.apply(cfg.Browser)
	SetDeps(&Deps{
		Agents: agents,
		Browser: browser.NewManager(
			browserCfg.Binary,
			cdpPortOrDefault(browserCfg.CDPPort),
			browserCfg.ProfileDir,
			browserCfg.Headless,
			config.EffectiveBrowserReuseTabs(browserCfg),
		),
		Auth: authStore,
	})

	agent.SetToolClientFactory(NewAgentToolClient)
	return nil
}

// fileAuthResolver resolves "auth:" references against s. A nil s, from an
// unreadable credentials file, fails every lookup.
func fileAuthResolver(s *auth.FileStore) func(ref string) (string, error) {
	return func(ref string) (string, error) {
		if s == nil {
			return "", fmt.Errorf("auth store unavailable")
		}
		return auth.Resolve(s, ref)
	}
}

// CallTool is a convenience wrapper: resolves client, calls tool, closes client.
// A result the tool marked as an error comes back as a *ToolError.
func (d *Dispatcher) CallTool(ctx context.Context, name string, args any) (string, error) {
	c, err := d.Resolve(ctx)
	if err != nil {
		return "", err
	}
	defer c.Close() //nolint:errcheck

	result, err := c.CallTool(ctx, name, args)
	if err != nil {
		return "", fmt.Errorf("calling tool %q: %w", name, err)
	}

	text := extractText(result)
	if result != nil && result.IsError {
		return "", &ToolError{Tool: name, Text: text}
	}
	return text, nil
}

// ToolError is the error CallTool returns when a tool reports a failure: the
// call itself went through, but the tool marked its result as an error.
// Text is the tool's message, unchanged.
type ToolError struct {
	Tool string
	Text string
}

func (e *ToolError) Error() string {
	return e.Text
}

// CallToolChecked is CallTool that returns a result the tool marked as an
// error as an error, so CLI commands can exit non-zero on it.
func (d *Dispatcher) CallToolChecked(ctx context.Context, name string, args any) (string, error) {
	c, err := d.Resolve(ctx)
	if err != nil {
		return "", err
	}
	defer c.Close() //nolint:errcheck

	result, err := c.CallTool(ctx, name, args)
	if err != nil {
		return "", fmt.Errorf("calling tool %q: %w", name, err)
	}
	text := extractText(result)
	if result != nil && result.IsError {
		return "", errors.New(strings.TrimSpace(text))
	}
	return text, nil
}

// progressClient is a Client that can hand a call's progress messages back.
type progressClient interface {
	CallToolWithProgress(ctx context.Context, name string, args any, onProgress func(string) bool) (*sdkmcp.CallToolResult, error)
}

// CallToolWithProgress is CallTool for a tool that reports progress: every
// progress message the call sends is handed to onProgress before it returns;
// onProgress reports whether a message is the call's last.
// isError reports a result the tool marked as an error.
func (d *Dispatcher) CallToolWithProgress(ctx context.Context, name string, args any, onProgress func(string) bool) (text string, isError bool, err error) {
	c, err := d.resolve(ctx)
	if err != nil {
		return "", false, err
	}
	defer c.Close() //nolint:errcheck

	result, err := c.CallToolWithProgress(ctx, name, args, onProgress)
	if err != nil {
		return "", false, fmt.Errorf("calling tool %q: %w", name, err)
	}
	return extractText(result), result != nil && result.IsError, nil
}

// ListTools is a convenience wrapper: resolves client, lists tools, closes client.
func (d *Dispatcher) ListTools(ctx context.Context) ([]ToolInfo, error) {
	c, err := d.Resolve(ctx)
	if err != nil {
		return nil, err
	}
	defer c.Close() //nolint:errcheck

	tools, err := c.ListTools(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing tools: %w", err)
	}

	return tools, nil
}

// ServerRunning reports whether calls go to a running Aviary server rather
// than an in-process one.
func (d *Dispatcher) ServerRunning() bool {
	return d.remote || d.isServerRunning()
}

// isServerRunning returns true if the Aviary server PID file exists and the process is alive.
// It imports the check from the server package without creating a circular dependency via interface.
func (d *Dispatcher) isServerRunning() bool {
	// Delegated to package-level function to allow easy testing.
	return checkServerRunning()
}

// checkServerRunning checks the PID file.
// Populated in dispatch_unix.go / dispatch_windows.go or via the server package.
var checkServerRunning = func() bool { return false }

// SetServerChecker allows the server package to inject its IsRunning check.
func SetServerChecker(fn func() bool) {
	checkServerRunning = fn
}

// loadStoredToken is satisfied by the server package — set at startup.
var loadStoredToken = func() (string, error) {
	return "", fmt.Errorf("no token configured; use --token or run 'aviary serve' first")
}

// SetTokenLoader allows the server package to inject its LoadToken function.
func SetTokenLoader(fn func() (string, error)) {
	loadStoredToken = fn
}

func cdpPortOrDefault(port int) int {
	if port == 0 {
		return config.DefaultCDPPort
	}
	return port
}
