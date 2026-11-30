package server

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lsegal/aviary/internal/config"
)

func toolCallBody(name string, args any) string {
	data, _ := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  "tools/call",
		"params":  map[string]any{"name": name, "arguments": args},
	})
	return string(data)
}

func TestCheckMinimalToolCalls(t *testing.T) {
	for _, tool := range []string{"project_status", "project_job_retry", "project_job_pause", "task_list", "task_run", "job_logs"} {
		if err := checkMinimalToolCalls([]byte(toolCallBody(tool, map[string]any{}))); err != nil {
			t.Errorf("%s refused: %v", tool, err)
		}
	}
	for _, tool := range []string{"agent_add", "agent_update", "session_send", "channel_create", "auth_set", "server_restart", "server_upgrade", "file_write", "exec", "browser_open", "project_add"} {
		err := checkMinimalToolCalls([]byte(toolCallBody(tool, map[string]any{})))
		if !errors.Is(err, errMinimalBlocked) {
			t.Errorf("%s = %v, want refused", tool, err)
		}
	}
	batch := "[" + toolCallBody("task_list", map[string]any{}) + "," + toolCallBody("agent_delete", map[string]any{}) + "]"
	if err := checkMinimalToolCalls([]byte(batch)); !errors.Is(err, errMinimalBlocked) {
		t.Errorf("a batch hiding agent_delete = %v, want refused", err)
	}
	if err := checkMinimalToolCalls([]byte(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`)); err != nil {
		t.Errorf("tools/list refused: %v", err)
	}
}

func TestCheckMinimalAgentRun(t *testing.T) {
	chat := func(args map[string]any) error {
		return checkMinimalToolCalls([]byte(toolCallBody("agent_run", args)))
	}
	// The board's prompt chat names the session; the watch TUI's chat too.
	for _, args := range []map[string]any{
		{"name": config.ProjectsAgentName, "session": config.ProjectsChatSession, "message": "hi"},
		{"name": config.ProjectsAgentName, "session": config.ProjectsChatSession, "session_id": config.ProjectsChatSession, "message": "hi"},
	} {
		if err := chat(args); err != nil {
			t.Errorf("prompt chat %v refused: %v", args, err)
		}
	}
	for _, args := range []map[string]any{
		{"name": "watch", "session": config.ProjectsChatSession, "message": "hi"},
		{"name": config.ProjectsAgentName, "message": "hi"},
		{"name": config.ProjectsAgentName, "session": "main", "message": "hi"},
		{"name": config.ProjectsAgentName, "session": config.ProjectsChatSession, "session_id": "other", "message": "hi"},
	} {
		if err := chat(args); !errors.Is(err, errMinimalBlocked) {
			t.Errorf("agent_run %v = %v, want refused", args, err)
		}
	}
}

func TestCheckMinimalConfigSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	config.SetDefaultPath(path)
	t.Cleanup(func() { config.SetDefaultPath("") })
	saved := &config.Config{
		Server: config.ServerConfig{Port: 17000, DisableTokenAuth: true, NoTLS: true},
		Agents: []config.AgentConfig{{Name: "watch", Projects: config.AgentProjectsConfig{{Target: "o/r"}}}},
	}
	if err := config.Save(path, saved); err != nil {
		t.Fatal(err)
	}
	save := func(cfg config.Config) error {
		data, _ := json.Marshal(cfg)
		args, _ := json.Marshal(map[string]string{"config": string(data)})
		return checkMinimalConfigSave(args)
	}

	allowed := *saved
	allowed.Projects = config.ProjectsConfig{Concurrency: 4}
	allowed.Agents = []config.AgentConfig{{
		Name:     "watch",
		Projects: config.AgentProjectsConfig{{Target: "o/r"}},
		Tasks:    []config.TaskConfig{{Name: "nightly", Schedule: "0 3 * * *", Prompt: "check"}},
	}}
	if err := save(allowed); err != nil {
		t.Errorf("saving Code Loop settings and a task refused: %v", err)
	}

	added := *saved
	added.Agents = append([]config.AgentConfig{saved.Agents[0]}, config.AgentConfig{Name: "new"})
	if err := save(added); !errors.Is(err, errMinimalBlocked) {
		t.Errorf("adding an agent = %v, want refused", err)
	}
	channel := *saved
	channel.Agents = []config.AgentConfig{{Name: "watch", Projects: saved.Agents[0].Projects, Channels: []config.ChannelConfig{{Type: "slack"}}}}
	if err := save(channel); !errors.Is(err, errMinimalBlocked) {
		t.Errorf("adding a channel = %v, want refused", err)
	}
	server := *saved
	server.Server.DisableTokenAuth = false
	if err := save(server); !errors.Is(err, errMinimalBlocked) {
		t.Errorf("changing server settings = %v, want refused", err)
	}
}

func TestMinimalModeRoutes(t *testing.T) {
	SetMinimalMode(true)
	SetWebUIEnabled(false)
	t.Cleanup(func() {
		SetMinimalMode(false)
		SetWebUIEnabled(true)
	})
	s := &Server{cfg: &config.Config{}, token: &liveToken{tok: "tok"}, mux: http.NewServeMux()}
	s.authDisabled.Store(true)
	s.registerRoutes()

	get := func(path string) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		s.mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, path, nil))
		return rr
	}
	for _, path := range []string{"/api/daemons", "/api/daemons/logs", "/api/transcription"} {
		if code := get(path).Code; code != http.StatusForbidden {
			t.Errorf("GET %s = %d, want 403", path, code)
		}
	}
	if code := get("/").Code; code != http.StatusNotFound {
		t.Errorf("GET / with the web UI off = %d, want 404", code)
	}
	health := get("/api/health").Body.String()
	if !strings.Contains(health, `"minimal":true`) {
		t.Errorf("health = %s, want minimal", health)
	}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(toolCallBody("agent_add", map[string]any{"name": "x"})))
	req.Header.Set("Content-Type", "application/json")
	s.mux.ServeHTTP(rr, req)
	if rr.Code != http.StatusForbidden {
		t.Errorf("POST /mcp agent_add = %d, want 403", rr.Code)
	}
}

func TestMinimalToolCallsParsing(t *testing.T) {
	for _, body := range []string{"", "  \n\t "} {
		calls, err := minimalToolCalls([]byte(body))
		if err != nil || calls != nil {
			t.Errorf("minimalToolCalls(%q) = %v, %v; want nil, nil", body, calls, err)
		}
	}
	calls, err := minimalToolCalls([]byte(" " + toolCallBody("task_list", map[string]any{"a": 1}) + "\n"))
	if err != nil || len(calls) != 1 || calls[0].Method != "tools/call" || calls[0].Params.Name != "task_list" ||
		string(calls[0].Params.Arguments) != `{"a":1}` {
		t.Errorf("single call = %+v, %v", calls, err)
	}
	batch := "[" + toolCallBody("task_list", nil) + "," + `{"method":"tools/list"}` + "]"
	calls, err = minimalToolCalls([]byte(batch))
	if err != nil || len(calls) != 2 || calls[0].Params.Name != "task_list" || calls[1].Method != "tools/list" {
		t.Errorf("batch = %+v, %v", calls, err)
	}
	for _, body := range []string{`[{"method":"tools/call"},`, `{"method":`, `[1, 2]`, `"text"`} {
		if calls, err := minimalToolCalls([]byte(body)); err == nil {
			t.Errorf("minimalToolCalls(%q) = %+v, want an error", body, calls)
		}
	}
}

func TestCheckMinimalToolCallsPassesUnparseableBodies(t *testing.T) {
	// The MCP handler reports what it cannot parse itself.
	for _, body := range []string{`{"method":"tools/call","params":{"name":"agent_delete"`, `[{`, `not json`} {
		if err := checkMinimalToolCalls([]byte(body)); err != nil {
			t.Errorf("checkMinimalToolCalls(%q) = %v, want passed through", body, err)
		}
	}
	if err := checkMinimalToolCalls(nil); err != nil {
		t.Errorf("empty body = %v, want allowed", err)
	}
}

func TestCheckMinimalToolCallsRejectsConfigSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	config.SetDefaultPath(path)
	t.Cleanup(func() { config.SetDefaultPath("") })
	if err := config.Save(path, &config.Config{Agents: []config.AgentConfig{{Name: "watch"}}}); err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(config.Config{Agents: []config.AgentConfig{{Name: "watch"}, {Name: "added"}}})
	err := checkMinimalToolCalls([]byte(toolCallBody("config_save", map[string]string{"config": string(data)})))
	if !errors.Is(err, errMinimalBlocked) {
		t.Errorf("config_save adding an agent = %v, want refused", err)
	}
	data, _ = json.Marshal(config.Config{
		Agents:   []config.AgentConfig{{Name: "watch"}},
		Projects: config.ProjectsConfig{Concurrency: 2},
	})
	if err := checkMinimalToolCalls([]byte(toolCallBody("config_save", map[string]string{"config": string(data)}))); err != nil {
		t.Errorf("config_save changing Code Loop settings = %v, want allowed", err)
	}
}

func TestCheckMinimalArgumentErrors(t *testing.T) {
	for _, raw := range []string{`"text"`, `[1]`, `{"name":1}`, `{`} {
		err := checkMinimalAgentRun(json.RawMessage(raw))
		if err == nil || !strings.Contains(err.Error(), "agent_run arguments") || errors.Is(err, errMinimalBlocked) {
			t.Errorf("checkMinimalAgentRun(%s) = %v, want an argument error", raw, err)
		}
	}
	for _, raw := range []string{`"text"`, `[1]`, `{"config":1}`, `{`} {
		err := checkMinimalConfigSave(json.RawMessage(raw))
		if err == nil || !strings.Contains(err.Error(), "config_save arguments") || errors.Is(err, errMinimalBlocked) {
			t.Errorf("checkMinimalConfigSave(%s) = %v, want an argument error", raw, err)
		}
	}
	// Through the body check, a malformed argument object refuses the call.
	if err := checkMinimalToolCalls([]byte(toolCallBody("agent_run", "text"))); err == nil {
		t.Error("agent_run with string arguments allowed")
	}
	if err := checkMinimalToolCalls([]byte(toolCallBody("config_save", []int{1}))); err == nil {
		t.Error("config_save with array arguments allowed")
	}
}

func TestCheckMinimalConfigSaveInvalidConfigJSON(t *testing.T) {
	// A config that is not JSON is left for config_save to report, before
	// the saved config is read at all.
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	if err := os.WriteFile(path, []byte("agents: [unterminated\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config.SetDefaultPath(path)
	t.Cleanup(func() { config.SetDefaultPath("") })
	for _, cfg := range []string{"", "not json", `{"agents":`} {
		args, _ := json.Marshal(map[string]string{"config": cfg})
		if err := checkMinimalConfigSave(args); err != nil {
			t.Errorf("config %q = %v, want passed through", cfg, err)
		}
	}
}

func TestCheckMinimalConfigSaveLoadFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	if err := os.WriteFile(path, []byte("agents: [unterminated\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config.SetDefaultPath(path)
	t.Cleanup(func() { config.SetDefaultPath("") })
	args, _ := json.Marshal(map[string]string{"config": `{}`})
	err := checkMinimalConfigSave(args)
	if err == nil || !strings.HasPrefix(err.Error(), "loading config:") || errors.Is(err, errMinimalBlocked) {
		t.Errorf("checkMinimalConfigSave with an unreadable config = %v, want a load error", err)
	}
}

type errReader struct{}

func (errReader) Read([]byte) (int, error) { return 0, errors.New("read failed") }

func TestMinimalMCPHandler(t *testing.T) {
	var gotBody string
	var calls int
	h := minimalMCPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		gotBody = ""
		if r.Body != nil {
			data, _ := io.ReadAll(r.Body)
			gotBody = string(data)
		}
		w.WriteHeader(http.StatusTeapot)
	}))
	serve := func(r *http.Request) *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, r)
		return rr
	}

	rr := serve(httptest.NewRequest(http.MethodPost, "/mcp", errReader{}))
	if rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), "reading request") || calls != 0 {
		t.Errorf("unreadable body = %d %q (next called %d times), want 400", rr.Code, rr.Body.String(), calls)
	}

	rr = serve(httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(toolCallBody("agent_delete", map[string]any{}))))
	if rr.Code != http.StatusForbidden || !strings.Contains(rr.Body.String(), errMinimalBlocked.Error()) || calls != 0 {
		t.Errorf("blocked tool = %d %q (next called %d times), want 403", rr.Code, rr.Body.String(), calls)
	}

	allowed := toolCallBody("task_list", map[string]any{})
	rr = serve(httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(allowed)))
	if rr.Code != http.StatusTeapot || calls != 1 || gotBody != allowed {
		t.Errorf("allowed tool = %d, next called %d times with %q; want forwarded with the body intact", rr.Code, calls, gotBody)
	}

	req := httptest.NewRequest(http.MethodGet, "/mcp", nil)
	req.Body = nil
	rr = serve(req)
	if rr.Code != http.StatusTeapot || calls != 2 {
		t.Errorf("GET = %d, next called %d times; want forwarded", rr.Code, calls)
	}
}
