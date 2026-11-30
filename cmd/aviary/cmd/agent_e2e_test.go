package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// End-to-end tests for `aviary agent`, run as separate processes against a
// real `aviary serve` (see auth_token_e2e_test.go). Agents run on the vllm
// provider pointed at scriptedModel, an in-process OpenAI-compatible server
// whose replies each test controls.

// Modes for scriptedModel.
const (
	modelReply = "reply" // stream "pong: <prompt>"
	modelFail  = "fail"  // answer 400 with modelFailure
	modelBlock = "block" // answer nothing until released or canceled
)

const modelFailure = "model quota exhausted"

// scriptedModel is an OpenAI-compatible chat endpoint that replies, fails, or
// blocks, and records the prompts it receives.
type scriptedModel struct {
	mu       sync.Mutex
	mode     string
	prompts  []string
	release  chan struct{}
	released bool
	started  chan struct{}
}

func (m *scriptedModel) setMode(mode string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.mode = mode
}

// requests is how many chat requests reached the model.
func (m *scriptedModel) requests() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.prompts)
}

// lastPrompt is the last user message the model received.
func (m *scriptedModel) lastPrompt() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.prompts) == 0 {
		return ""
	}
	return m.prompts[len(m.prompts)-1]
}

// unblock answers every blocked request and starts blocking new ones afresh.
func (m *scriptedModel) unblock() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.released {
		close(m.release)
	}
	m.release, m.released = make(chan struct{}), false
}

// close answers every blocked request and stops blocking for good.
func (m *scriptedModel) close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.released {
		close(m.release)
		m.released = true
	}
}

// waitStarted waits for a blocking request to reach the model.
func (m *scriptedModel) waitStarted(t *testing.T) {
	t.Helper()
	select {
	case <-m.started:
	case <-time.After(30 * time.Second):
		t.Fatal("the run never reached the model")
	}
}

func (m *scriptedModel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	var req struct {
		Messages []struct {
			Role    string `json:"role"`
			Content any    `json:"content"`
		} `json:"messages"`
	}
	_ = json.Unmarshal(body, &req)
	prompt := ""
	for _, msg := range req.Messages {
		if msg.Role == "user" {
			prompt = contentText(msg.Content)
		}
	}
	m.mu.Lock()
	m.prompts = append(m.prompts, prompt)
	mode, release := m.mode, m.release
	m.mu.Unlock()

	switch mode {
	case modelFail:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_, _ = fmt.Fprintf(w, `{"error":{"message":%q,"type":"invalid_request_error"}}`, modelFailure)
		return
	case modelBlock:
		select {
		case m.started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
			return
		case <-release:
		}
	}
	w.Header().Set("Content-Type", "text/event-stream")
	chunk := func(delta map[string]any, finish any) {
		data, _ := json.Marshal(map[string]any{
			"id": "c", "object": "chat.completion.chunk", "created": 0, "model": "test",
			"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}},
		})
		_, _ = fmt.Fprintf(w, "data: %s\n\n", data)
	}
	chunk(map[string]any{"role": "assistant", "content": "pong: " + userWords(prompt)}, nil)
	chunk(map[string]any{}, "stop")
	_, _ = fmt.Fprint(w, "data: [DONE]\n\n")
}

// contentText is a chat message's text, whether a string or content parts.
func contentText(content any) string {
	switch c := content.(type) {
	case string:
		return c
	case []any:
		var b strings.Builder
		for _, part := range c {
			if p, ok := part.(map[string]any); ok {
				if s, ok := p["text"].(string); ok {
					b.WriteString(s)
				}
			}
		}
		return b.String()
	}
	return ""
}

// userWords is the user's own words in a prompt the server decorated with a
// timestamp and source, as in "[...] (private, source=web) <user> hello".
func userWords(s string) string {
	if _, after, ok := strings.Cut(s, "<user> "); ok {
		s = after
	}
	return strings.TrimSpace(s)
}

// agentEnv is a cliEnv whose agents run on a scriptedModel.
type agentEnv struct {
	*cliEnv
	model *scriptedModel
}

// newAgentEnv configures agents on a scriptedModel and starts the server.
func newAgentEnv(t *testing.T, agents ...string) *agentEnv {
	t.Helper()
	model := &scriptedModel{mode: modelReply, release: make(chan struct{}), started: make(chan struct{}, 1)}
	srv := httptest.NewServer(model)
	t.Cleanup(srv.Close)
	// Runs before srv.Close, so a blocked handler cannot hang it.
	t.Cleanup(model.close)

	e := newCLIEnv(t)
	cfgPath := filepath.Join(e.dataDir(), "aviary.yaml")
	cfg, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	var b strings.Builder
	b.Write(cfg)
	fmt.Fprintf(&b, "models:\n  providers:\n    vllm:\n      base_uri: %s/v1\n", srv.URL)
	b.WriteString("agents:\n")
	for _, name := range agents {
		fmt.Fprintf(&b, "  - name: %s\n    model: vllm/test\n", name)
	}
	require.NoError(t, os.WriteFile(cfgPath, []byte(b.String()), 0o600))
	e.startServer(t)
	return &agentEnv{cliEnv: e, model: model}
}

// pendingRun is a CLI process still running.
type pendingRun struct {
	done chan cliResult
}

// start runs the aviary CLI in the background.
func (e *cliEnv) start(t *testing.T, args ...string) *pendingRun {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	c := e.command(ctx, args...)
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	require.NoError(t, c.Start())
	p := &pendingRun{done: make(chan cliResult, 1)}
	go func() {
		defer cancel()
		err := c.Wait()
		res := cliResult{stdout: stdout.String(), stderr: stderr.String(), code: -1}
		if err == nil {
			res.code = 0
		} else if exitErr, ok := err.(*exec.ExitError); ok {
			res.code = exitErr.ExitCode()
		}
		p.done <- res
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-p.done:
		case <-time.After(10 * time.Second):
		}
	})
	return p
}

// wait waits for the process to exit.
func (p *pendingRun) wait(t *testing.T) cliResult {
	t.Helper()
	select {
	case res := <-p.done:
		p.done <- res
		return res
	case <-time.After(60 * time.Second):
		t.Fatal("aviary did not exit")
		return cliResult{}
	}
}

// agentStates is `aviary agent list` as name → state.
func (e *agentEnv) agentStates(t *testing.T) map[string]string {
	t.Helper()
	res := e.mustRun(t, "agent", "list")
	var agents []struct {
		Name  string `json:"name"`
		State string `json:"state"`
	}
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &agents), res.String())
	states := map[string]string{}
	for _, a := range agents {
		states[a.Name] = a.State
	}
	return states
}

// requireReply requires a run to have reached the model with msg and printed
// its reply.
func (e *agentEnv) requireReply(t *testing.T, res cliResult, msg string) {
	t.Helper()
	require.Zero(t, res.code, res.String())
	assert.Contains(t, res.stdout, "pong: "+msg)
	assert.Equal(t, msg, userWords(e.model.lastPrompt()))
}

func TestAgentE2E_RunAfterIdleStop(t *testing.T) {
	skipUntilFixed(t, 1940)
	e := newAgentEnv(t, "bot")

	e.requireReply(t, e.mustRun(t, "agent", "run", "bot", "first"), "first")
	e.mustRun(t, "agent", "stop", "bot")

	before := e.model.requests()
	res := e.run(t, "agent", "run", "bot", "second")
	assert.Greater(t, e.model.requests(), before, "the run after stop never reached the model")
	e.requireReply(t, res, "second")

	e.model.setMode(modelFail)
	res = e.run(t, "agent", "run", "bot", "third")
	assert.Equal(t, 1, res.code, res.String())
	assert.Contains(t, res.stderr, modelFailure)
}

func TestAgentE2E_RunAfterStopInFlight(t *testing.T) {
	skipUntilFixed(t, 1940)
	e := newAgentEnv(t, "bot")

	e.model.setMode(modelBlock)
	blocked := e.start(t, "agent", "run", "bot", "slow")
	e.model.waitStarted(t)
	e.mustRun(t, "agent", "stop", "bot")
	blocked.wait(t)

	e.model.setMode(modelReply)
	before := e.model.requests()
	res := e.run(t, "agent", "run", "bot", "again")
	assert.Greater(t, e.model.requests(), before, "the run after stop never reached the model")
	e.requireReply(t, res, "again")

	e.model.setMode(modelFail)
	res = e.run(t, "agent", "run", "bot", "broken")
	assert.Equal(t, 1, res.code, res.String())
	assert.Contains(t, res.stderr, modelFailure)
}

func TestAgentE2E_StoppedRunIsReported(t *testing.T) {
	skipUntilFixed(t, 1940)
	e := newAgentEnv(t, "bot")

	e.model.setMode(modelBlock)
	blocked := e.start(t, "agent", "run", "bot", "slow")
	e.model.waitStarted(t)
	e.mustRun(t, "agent", "stop", "bot")
	res := blocked.wait(t)
	assert.False(t, res.code == 0 && strings.TrimSpace(res.stdout) == "",
		"a stopped run looks like an empty success:\n%s", res)
}

func TestAgentE2E_ListShowsRunningState(t *testing.T) {
	skipUntilFixed(t, 1941)
	e := newAgentEnv(t, "bot")
	assert.Equal(t, "idle", e.agentStates(t)["bot"])

	e.model.setMode(modelBlock)
	blocked := e.start(t, "agent", "run", "bot", "slow")
	e.model.waitStarted(t)
	assert.Equal(t, "running", e.agentStates(t)["bot"], "state while a prompt is in flight")

	e.model.unblock()
	e.requireReply(t, blocked.wait(t), "slow")
	assert.Eventually(t, func() bool { return e.agentStates(t)["bot"] == "idle" },
		10*time.Second, 100*time.Millisecond, "state after the prompt finished")
}

// jsonEvents decodes one JSON event per stdout line.
func jsonEvents(t *testing.T, res cliResult) []map[string]any {
	t.Helper()
	var events []map[string]any
	for line := range strings.SplitSeq(strings.TrimSpace(res.stdout), "\n") {
		if line == "" {
			continue
		}
		var ev map[string]any
		require.NoError(t, json.Unmarshal([]byte(line), &ev), "line %q\n%s", line, res)
		events = append(events, ev)
	}
	return events
}

func TestAgentE2E_JSONOutputSuccess(t *testing.T) {
	e := newAgentEnv(t, "bot")

	res := e.run(t, "agent", "run", "bot", "hello", "--output-format", "json")
	require.Zero(t, res.code, res.String())
	events := jsonEvents(t, res)
	require.NotEmpty(t, events, res.String())
	for _, ev := range events {
		assert.Equal(t, "message", ev["type"], res.String())
	}
	assert.Contains(t, events[len(events)-1]["text"], "pong: hello")
}

func TestAgentE2E_JSONOutputFailureExitsOne(t *testing.T) {
	skipUntilFixed(t, 1942)
	e := newAgentEnv(t, "bot")
	e.model.setMode(modelFail)

	res := e.run(t, "agent", "run", "bot", "hello", "--output-format", "json")
	assert.Equal(t, 1, res.code, res.String())
	events := jsonEvents(t, res)
	require.Len(t, events, 1, res.String())
	assert.Equal(t, "error", events[0]["type"])
	assert.Contains(t, events[0]["text"], modelFailure)
}

func TestAgentE2E_TemplateSyncUnknownAgent(t *testing.T) {
	skipUntilFixed(t, 1943)
	e := newAgentEnv(t, "bot")

	res := e.run(t, "agent", "template-sync", "nosuch")
	assert.Equal(t, 1, res.code, res.String())
	assert.Contains(t, res.stderr, "not found")
	assert.NoDirExists(t, filepath.Join(e.dataDir(), "agents", "nosuch"))
}

func TestAgentE2E_TemplateSyncAddsMissingAndKeepsEdits(t *testing.T) {
	e := newAgentEnv(t, "bot")
	dir := filepath.Join(e.dataDir(), "agents", "bot")

	e.mustRun(t, "agent", "template-sync", "bot")
	rules, err := os.ReadFile(filepath.Join(dir, "RULES.md"))
	require.NoError(t, err)
	require.NotEmpty(t, rules)

	edited := "# My memory\n\nRemember the milk.\n"
	require.NoError(t, os.WriteFile(filepath.Join(dir, "MEMORY.md"), []byte(edited), 0o600))
	require.NoError(t, os.Remove(filepath.Join(dir, "RULES.md")))

	res := e.mustRun(t, "agent", "template-sync", "bot")
	assert.Contains(t, res.stdout, `templates synced for agent "bot"`)
	restored, err := os.ReadFile(filepath.Join(dir, "RULES.md"))
	require.NoError(t, err)
	assert.Equal(t, string(rules), string(restored), "the missing file is added back")
	memory, err := os.ReadFile(filepath.Join(dir, "MEMORY.md"))
	require.NoError(t, err)
	assert.Equal(t, edited, string(memory), "the edited file is left alone")
}

func TestAgentE2E_OmittedNameWithSeveralAgents(t *testing.T) {
	e := newAgentEnv(t, "alpha", "beta")

	res := e.run(t, "agent", "run", "hello")
	assert.Equal(t, 1, res.code, res.String())
	assert.Contains(t, res.stderr, "name one of: alpha, beta")
	assert.NotContains(t, res.stderr, "projects")
	assert.Zero(t, e.model.requests(), "an ambiguous run reached the model")
}

func TestAgentE2E_OmittedNameWithOneAgent(t *testing.T) {
	e := newAgentEnv(t, "solo")

	e.requireReply(t, e.run(t, "agent", "run", "hello"), "hello")

	prompt := filepath.Join(t.TempDir(), "prompt.txt")
	require.NoError(t, os.WriteFile(prompt, []byte("from a file\n"), 0o600))
	e.requireReply(t, e.run(t, "agent", "run", "--file", prompt), "from a file")
}

func TestAgentE2E_RejectsBadInputWithoutCallingModel(t *testing.T) {
	e := newAgentEnv(t, "bot")
	empty := filepath.Join(t.TempDir(), "empty.txt")
	require.NoError(t, os.WriteFile(empty, nil, 0o600))
	missing := filepath.Join(t.TempDir(), "missing.txt")
	noDir := filepath.Join(t.TempDir(), "no-such-dir")

	cases := []struct {
		name string
		args []string
		want string
	}{
		{"empty file", []string{"--file", empty}, "message required"},
		{"missing file", []string{"--file", missing}, "reading file"},
		{"empty message", []string{"bot", ""}, "message required"},
		{"missing workdir", []string{"bot", "hi", "--workdir", noDir}, "no-such-dir\" does not exist"},
		{"unknown output format", []string{"bot", "hi", "--output-format", "xml"}, `--output-format must be text or json, not "xml"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := e.run(t, append([]string{"agent", "run"}, tc.args...)...)
			assert.Equal(t, 1, res.code, res.String())
			assert.Contains(t, res.stderr, tc.want)
		})
	}
	assert.Zero(t, e.model.requests(), "rejected input reached the model")
}
