package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/testenv/fakemodel"
)

// End-to-end tests for `aviary agent`, run as separate processes against a
// real `aviary serve` (see auth_token_e2e_test.go). Agents run on the vllm
// provider pointed at a fakemodel.Model replying "pong: <prompt>", whose
// behavior each test controls.

const modelFailure = "model quota exhausted"

// agentEnv is a cliEnv whose agents run on a fake model.
type agentEnv struct {
	*cliEnv
	model *fakemodel.Model
}

// newAgentEnv configures agents on a fake model and starts the server.
func newAgentEnv(t *testing.T, agents ...string) *agentEnv {
	t.Helper()
	model := fakemodel.New(fakemodel.Echo("pong: "))
	modelURL := model.Serve(t)

	e := newCLIEnv(t)
	cfgPath := filepath.Join(e.dataDir(), "aviary.yaml")
	cfg, err := os.ReadFile(cfgPath)
	require.NoError(t, err)
	var b strings.Builder
	b.Write(cfg)
	fmt.Fprintf(&b, "models:\n  providers:\n    vllm:\n      base_uri: %s/v1\n", modelURL)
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
	assert.Equal(t, msg, fakemodel.UserWords(e.model.LastPrompt()))
}

func TestAgentE2E_RunAfterIdleStop(t *testing.T) {
	e := newAgentEnv(t, "bot")

	e.requireReply(t, e.mustRun(t, "agent", "run", "bot", "first"), "first")
	e.mustRun(t, "agent", "stop", "bot")

	before := len(e.model.Requests())
	res := e.run(t, "agent", "run", "bot", "second")
	assert.Greater(t, len(e.model.Requests()), before, "the run after stop never reached the model")
	e.requireReply(t, res, "second")

	e.model.Fail(http.StatusBadRequest, modelFailure)
	res = e.run(t, "agent", "run", "bot", "third")
	assert.Equal(t, 1, res.code, res.String())
	assert.Contains(t, res.stderr, modelFailure)
}

func TestAgentE2E_RunAfterStopInFlight(t *testing.T) {
	e := newAgentEnv(t, "bot")

	e.model.Block()
	blocked := e.start(t, "agent", "run", "bot", "slow")
	e.model.WaitStarted(t, 30*time.Second)
	e.mustRun(t, "agent", "stop", "bot")
	blocked.wait(t)

	e.model.Respond()
	before := len(e.model.Requests())
	res := e.run(t, "agent", "run", "bot", "again")
	assert.Greater(t, len(e.model.Requests()), before, "the run after stop never reached the model")
	e.requireReply(t, res, "again")

	e.model.Fail(http.StatusBadRequest, modelFailure)
	res = e.run(t, "agent", "run", "bot", "broken")
	assert.Equal(t, 1, res.code, res.String())
	assert.Contains(t, res.stderr, modelFailure)
}

func TestAgentE2E_StoppedRunIsReported(t *testing.T) {
	e := newAgentEnv(t, "bot")

	e.model.Block()
	blocked := e.start(t, "agent", "run", "bot", "slow")
	e.model.WaitStarted(t, 30*time.Second)
	e.mustRun(t, "agent", "stop", "bot")
	res := blocked.wait(t)
	assert.False(t, res.code == 0 && strings.TrimSpace(res.stdout) == "",
		"a stopped run looks like an empty success:\n%s", res)
}

func TestAgentE2E_ListShowsRunningState(t *testing.T) {
	e := newAgentEnv(t, "bot")
	assert.Equal(t, "idle", e.agentStates(t)["bot"])

	e.model.Block()
	blocked := e.start(t, "agent", "run", "bot", "slow")
	e.model.WaitStarted(t, 30*time.Second)
	assert.Equal(t, "running", e.agentStates(t)["bot"], "state while a prompt is in flight")

	e.model.Release()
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
	e := newAgentEnv(t, "bot")
	e.model.Fail(http.StatusBadRequest, modelFailure)

	res := e.run(t, "agent", "run", "bot", "hello", "--output-format", "json")
	assert.Equal(t, 1, res.code, res.String())
	events := jsonEvents(t, res)
	require.Len(t, events, 1, res.String())
	assert.Equal(t, "error", events[0]["type"])
	assert.Contains(t, events[0]["text"], modelFailure)
}

func TestAgentE2E_TemplateSyncUnknownAgent(t *testing.T) {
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
	assert.Zero(t, len(e.model.Requests()), "an ambiguous run reached the model")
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
	assert.Zero(t, len(e.model.Requests()), "rejected input reached the model")
}
