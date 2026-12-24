package cliagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/llm"
	"github.com/lsegal/aviary/internal/transcript"
)

// fakeGeneric stands in for a CLI driven only through its definition. It
// answers in gemini's stream-json with the session it was started under, how,
// and the prompt it received. Started without a session it prints a captured
// one on stderr.
func fakeGeneric() {
	args := os.Args[1:]
	value := func(flag string) string {
		if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	how, session := "new", value("--session-id")
	if id := value("--resume"); id != "" {
		how, session = "resume", id
	}
	if session == "gone" {
		fmt.Fprintln(os.Stderr, "Error: no previous sessions found")
		os.Exit(1)
	}
	prompt := value("-p")
	if prompt == "-" {
		data, _ := io.ReadAll(os.Stdin)
		prompt = "stdin:" + string(data)
	}
	if prompt == "hang" {
		time.Sleep(30 * time.Second)
		return
	}
	if session == "" {
		session = "captured-1"
		fmt.Fprintln(os.Stderr, "session id: "+session)
	}
	out := json.NewEncoder(os.Stdout)
	reply := fmt.Sprintf("%s session=%s model=%s mode=%s prompt=%s", how, session, value("--model"), value("--mode"), prompt)
	_ = out.Encode(map[string]any{"type": "message", "role": "assistant", "content": reply[:4], "delta": true})
	_ = out.Encode(map[string]any{"type": "message", "role": "assistant", "content": reply[4:], "delta": true})
	_ = out.Encode(map[string]any{"type": "result", "stats": map[string]any{"input_tokens": 7, "output_tokens": 2}})
}

// useGenericDefinition installs a registry holding a definition for the fake
// CLI, assigning or capturing its session as assign says.
func useGenericDefinition(t *testing.T, assign string) Options {
	t.Helper()
	return useGenericDefinitionWith(t, assign, nil)
}

// useGenericDefinitionWith is useGenericDefinition with the definition
// adjusted by edit before it is registered. A nil edit leaves it unchanged.
func useGenericDefinitionWith(t *testing.T, assign string, edit func(*clidefs.Definition)) Options {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	session := clidefs.Session{Assign: assign}
	if assign == clidefs.AssignCapture {
		session.Capture = `session id: (\S+)`
	}
	definition := clidefs.Definition{
		Name:     "fakecli",
		Binary:   exe,
		Session:  session,
		Output:   clidefs.Output{Format: clidefs.FormatGeminiJSON},
		Approval: map[clidefs.ApprovalMode][]string{clidefs.ApprovalReadOnly: {"--mode", "ro"}, clidefs.ApprovalAuto: {"--mode", "auto"}},
		Args: clidefs.Args{
			Run: []clidefs.Fragment{
				{When: "session", Args: []string{"--session-id", "{session}"}},
				{Args: []string{"{approval}"}},
				{When: "model", Args: []string{"--model", "{model}"}},
				{Args: []string{"-p", "{prompt}"}},
			},
			Resume: []clidefs.Fragment{
				{Args: []string{"--resume", "{session}"}},
				{Args: []string{"{approval}"}},
				{Args: []string{"-p", "{prompt}"}},
			},
		},
	}
	if edit != nil {
		edit(&definition)
	}
	registry, err := clidefs.NewRegistry(definition)
	require.NoError(t, err)
	llm.SetCLIProviderRegistry(registry)
	t.Cleanup(func() { llm.SetCLIProviderRegistry(nil) })
	return Options{Backend: "fakecli", Model: "m1", WorkDir: t.TempDir(), Env: []string{"CLIAGENT_FAKE=generic"}}
}

func TestDefinitionSession_AssignedSessionResumes(t *testing.T) {
	opts := useGenericDefinition(t, clidefs.AssignEngine)
	b, model, err := ParseModel("fakecli/m1")
	require.NoError(t, err)
	assert.Equal(t, opts.Backend, b)
	assert.Equal(t, "m1", model)

	opts.NewSessionID = "sess-1"
	opts.SystemPrompt = "be brief"
	opts.BuiltinTools = true
	opts.Approval = []string{"--mode", "auto"}
	s, err := NewSession(opts)
	require.NoError(t, err)

	var events []Event
	r1, err := s.Send(context.Background(), Turn{Text: "hello"}, collect(&events))
	require.NoError(t, err)
	assert.Equal(t, "new session=sess-1 model=m1 mode=auto prompt=<system_instructions>\nbe brief\n</system_instructions>\n\nhello", r1.Text,
		"the first turn runs the run template under the assigned ID, opening with the system prompt")
	assert.Contains(t, events, Event{Type: EventSession, SessionID: "sess-1"})
	assert.Contains(t, events, Event{Type: EventUsage, Usage: &Usage{InputTokens: 7, OutputTokens: 2}})

	r2, err := s.Send(context.Background(), Turn{Text: "again"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "resume session=sess-1 model= mode=auto prompt=again", r2.Text, "a follow-up resumes the session with only the new message")

	// A new session for a stored ID resumes it from the first turn, as a chat
	// does after its process was dropped.
	opts.ResumeID = "sess-1"
	s, err = NewSession(opts)
	require.NoError(t, err)
	r3, err := s.Send(context.Background(), Turn{Text: "later"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "resume session=sess-1 model= mode=auto prompt=later", r3.Text)
}

func TestDefinitionSession_CapturedSessionResumes(t *testing.T) {
	opts := useGenericDefinition(t, clidefs.AssignCapture)
	s, err := NewSession(opts)
	require.NoError(t, err)

	var events []Event
	r1, err := s.Send(context.Background(), Turn{Text: "hello"}, collect(&events))
	require.NoError(t, err)
	assert.Equal(t, "new session=captured-1 model=m1 mode=ro prompt=hello", r1.Text, "without its own tools the CLI runs read-only")
	assert.Contains(t, events, Event{Type: EventSession, SessionID: "captured-1"})

	r2, err := s.Send(context.Background(), Turn{Text: "again"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "resume session=captured-1 model= mode=ro prompt=again", r2.Text)
}

func TestDefinitionSession_MissingSession(t *testing.T) {
	opts := useGenericDefinition(t, clidefs.AssignEngine)
	opts.ResumeID = "gone"
	s, err := NewSession(opts)
	require.NoError(t, err)
	_, err = s.Send(context.Background(), Turn{Text: "hi"}, nil)
	require.Error(t, err, "the runner starts a fresh session on a failed resume")
	assert.True(t, strings.Contains(err.Error(), "no previous sessions found"), err.Error())
}

func TestNewSession_RejectsDefinitionWithoutResume(t *testing.T) {
	_, err := NewSession(Options{Backend: "cline", Model: "m"})
	assert.ErrorContains(t, err, `unknown CLI backend "cline"`)
}

// fakeWired stands in for a definition-driven CLI whose definition declares
// how to take Aviary's MCP server and a system prompt. It calls one tool from
// the registered server and one of its own, then answers with what it was
// handed: its argv, the settings file FAKE_SETTINGS names and the allow file
// its policyPaths names, the system prompt file --sys names, and the token
// from the variable --token-env names.
func fakeWired() {
	args := os.Args[1:]
	value := func(flag string) string {
		if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	read := func(path string) string {
		if path == "" {
			return ""
		}
		data, _ := os.ReadFile(path)
		return string(data)
	}
	var settings map[string]any
	_ = json.Unmarshal([]byte(read(os.Getenv("FAKE_SETTINGS"))), &settings)
	allowPath := ""
	if paths, ok := settings["policyPaths"].([]any); ok && len(paths) == 1 {
		allowPath, _ = paths[0].(string)
	}
	reply, _ := json.Marshal(map[string]any{
		"argv":      args,
		"settings":  settings,
		"allowPath": allowPath,
		"allow":     read(allowPath),
		"system":    read(value("--sys")),
		"url":       value("--mcp-url"),
		"token":     os.Getenv(value("--token-env")),
		"prompt":    value("-p"),
	})
	out := json.NewEncoder(os.Stdout)
	_ = out.Encode(map[string]any{"type": "tool_use", "tool_name": "mcp_aviary_echo", "tool_id": "t1", "parameters": map[string]any{"text": "hi"}})
	_ = out.Encode(map[string]any{"type": "tool_result", "tool_id": "t1", "status": "success", "output": "hi"})
	_ = out.Encode(map[string]any{"type": "tool_use", "tool_name": "read_file", "tool_id": "t2", "parameters": map[string]any{"file_path": "a.txt"}})
	_ = out.Encode(map[string]any{"type": "tool_result", "tool_id": "t2", "status": "success", "output": "a"})
	_ = out.Encode(map[string]any{"type": "message", "role": "assistant", "content": string(reply)})
}

// useWiredDefinition installs a registry holding a definition for fakeWired
// that declares an mcp block, with a settings file and arguments, and a
// systemPrompt block.
func useWiredDefinition(t *testing.T) Options {
	t.Helper()
	exe, err := os.Executable()
	require.NoError(t, err)
	registry, err := clidefs.NewRegistry(clidefs.Definition{
		Name:    "wiredcli",
		Binary:  exe,
		Session: clidefs.Session{Assign: clidefs.AssignEngine},
		Output:  clidefs.Output{Format: clidefs.FormatGeminiJSON},
		MCP: &clidefs.MCP{
			Args: []string{"--mcp-url", "{mcpUrl}", "--token-env", "{mcpTokenEnv}"},
			Env:  map[string]string{"FAKE_SETTINGS": "{mcpFile}"},
			File: map[string]any{"mcpServers": map[string]any{"{mcpName}": map[string]any{
				"httpUrl": "{mcpUrl}",
				"headers": map[string]any{"Authorization": "Bearer ${{mcpTokenEnv}}"},
				"timeout": "{mcpTimeoutMs}",
			}}, "policyPaths": []any{"{mcpAllowFile}"}},
			AllowFile:  &clidefs.MCPAllowFile{Extension: ".toml", Lines: []string{"[[rule]]", `mcpName = "{mcpName}"`}},
			ToolPrefix: "mcp_{mcpName}_",
		},
		SystemPrompt: &clidefs.SystemPrompt{Args: []string{"--sys", "{systemPromptFile}"}},
		Args: clidefs.Args{
			Run: []clidefs.Fragment{
				{Args: []string{"--session-id", "{session}"}},
				{Args: []string{"{approval}"}},
				{Args: []string{"-p", "{prompt}"}},
			},
			Resume: []clidefs.Fragment{
				{Args: []string{"--resume", "{session}"}},
				{Args: []string{"{approval}"}},
				{Args: []string{"-p", "{prompt}"}},
			},
		},
	})
	require.NoError(t, err)
	llm.SetCLIProviderRegistry(registry)
	t.Cleanup(func() { llm.SetCLIProviderRegistry(nil) })
	return Options{Backend: "wiredcli", WorkDir: t.TempDir(), NewSessionID: "s1", Env: []string{"CLIAGENT_FAKE=wired"}}
}

type wiredReply struct {
	Argv      []string       `json:"argv"`
	Settings  map[string]any `json:"settings"`
	AllowPath string         `json:"allowPath"`
	Allow     string         `json:"allow"`
	System    string         `json:"system"`
	URL       string         `json:"url"`
	Token     string         `json:"token"`
	Prompt    string         `json:"prompt"`
}

func TestDefinitionSession_PassesMCPAndSystemPrompt(t *testing.T) {
	opts := useWiredDefinition(t)
	assert.True(t, opts.Backend.ServesAviaryTools(), "a definition with an mcp block is offered Aviary's tools")
	opts.SystemPrompt = "be brief"
	opts.MCPURL = "http://127.0.0.1:1/mcp/scoped"
	opts.MCPToken = "secret-token"
	s, err := NewSession(opts)
	require.NoError(t, err)

	for _, text := range []string{"hello", "again"} {
		var events []Event
		r, err := s.Send(context.Background(), Turn{Text: text}, collect(&events))
		require.NoError(t, err)
		var reply wiredReply
		require.NoError(t, json.Unmarshal([]byte(r.Text), &reply), r.Text)

		assert.Equal(t, text, reply.Prompt, "the system prompt is not prepended to the turn")
		assert.Equal(t, "be brief", reply.System, "the system prompt arrives through the declared file")
		assert.Equal(t, opts.MCPURL, reply.URL)
		assert.Equal(t, "secret-token", reply.Token, "the token reaches the CLI through the variable the definition names")
		assert.NotContains(t, strings.Join(reply.Argv, " "), "secret-token", "the token stays off the command line")
		assert.Equal(t, map[string]any{"mcpServers": map[string]any{"aviary": map[string]any{
			"httpUrl": opts.MCPURL,
			"headers": map[string]any{"Authorization": "Bearer ${AVIARY_MCP_TOKEN}"},
			"timeout": float64(MCPToolTimeout.Milliseconds()),
		}}, "policyPaths": []any{reply.AllowPath}}, reply.Settings)
		assert.True(t, strings.HasSuffix(reply.AllowPath, ".toml"), "the allow file's path ends in its extension: %q", reply.AllowPath)
		assert.Equal(t, "[[rule]]\nmcpName = \"aviary\"\n", reply.Allow, "the allow file is written from its lines")
		assert.NoFileExists(t, reply.AllowPath, "the allow file is removed after the turn")

		var tools []string
		for _, event := range events {
			if event.Type == EventToolStart {
				tools = append(tools, event.Tool.Name)
			}
		}
		assert.Equal(t, []string{"read_file"}, tools, "Aviary's own tools are reported by its MCP boundary, not again from the CLI's output")
	}
}

func TestDefinitionSession_WithoutMCPURLPassesNoServer(t *testing.T) {
	opts := useWiredDefinition(t)
	s, err := NewSession(opts)
	require.NoError(t, err)
	var events []Event
	r, err := s.Send(context.Background(), Turn{Text: "hello"}, collect(&events))
	require.NoError(t, err)
	var reply wiredReply
	require.NoError(t, json.Unmarshal([]byte(r.Text), &reply), r.Text)
	assert.Empty(t, reply.URL, "a chat without tools registers no server")
	assert.Nil(t, reply.Settings)
	assert.Empty(t, reply.System, "an empty system prompt writes no file")
	var tools []string
	for _, event := range events {
		if event.Type == EventToolStart {
			tools = append(tools, event.Tool.Name)
		}
	}
	assert.Equal(t, []string{"mcp_aviary_echo", "read_file"}, tools, "without Aviary's server every tool is the CLI's own")
}

func TestRenderDefinition_UnknownBackendRendersNothing(t *testing.T) {
	opts := useGenericDefinition(t, clidefs.AssignEngine)
	assert.Equal(t, []string{"--session-id", "s1", "--mode", "ro", "-p", "hi"},
		renderDefinition(opts.Backend, clidefs.ModeRun, clidefs.Values{Prompt: "hi", Session: "s1", ApprovalArgs: []string{"--mode", "ro"}}))
	assert.Nil(t, renderDefinition("nosuchcli", clidefs.ModeRun, clidefs.Values{Prompt: "hi"}),
		"a backend without a definition renders no arguments")
}

func TestDefinitionSession_AssignsRandomUUIDWithoutNewSessionID(t *testing.T) {
	s := &definitionSession{definition: clidefs.Definition{Session: clidefs.Session{Assign: clidefs.AssignEngine}}}
	mode, session, assigned := s.turnSession()
	assert.Equal(t, clidefs.ModeRun, mode)
	assert.Equal(t, session, assigned)
	assert.Regexp(t, `^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`, assigned,
		"an assigned ID is a version 4 UUID")
	_, other, _ := s.turnSession()
	assert.NotEqual(t, assigned, other, "each fresh session gets its own ID")

	s.opts.Ephemeral = true
	_, session, assigned = s.turnSession()
	assert.Empty(t, session, "an ephemeral session assigns no ID")
	assert.Empty(t, assigned)
	assert.NoError(t, s.Close())
}

func TestDefinitionSession_TurnText(t *testing.T) {
	s := &definitionSession{}
	text, cleanup, err := s.turnText(context.Background(), Turn{}, clidefs.ModeRun)
	require.NoError(t, err)
	cleanup()
	assert.Equal(t, " ", text, "an empty turn still sends a non-empty prompt")

	text, cleanup, err = s.turnText(context.Background(), Turn{Text: "look", MediaURLs: []string{redPixel}}, clidefs.ModeRun)
	require.NoError(t, err)
	_, path, ok := strings.Cut(text, "look\n\nAttached images: ")
	require.True(t, ok, text)
	assert.FileExists(t, path, "the image is written to the path the prompt names")
	cleanup()
	assert.NoFileExists(t, path, "cleanup removes the image")

	_, _, err = s.turnText(context.Background(), Turn{Text: "x", MediaURLs: []string{"data:image/png,notbase64"}}, clidefs.ModeRun)
	assert.Error(t, err, "an unreadable image fails the turn")
}

func TestDefinitionSession_TurnError(t *testing.T) {
	s := &definitionSession{}
	failed := fmt.Errorf("exit status 3")

	assert.NoError(t, s.turnError("cli", clidefs.ModeRun, nil, 0, "", ""))
	assert.NoError(t, s.turnError("cli", clidefs.ModeResume, nil, 1, "session not found", ""),
		"a resume that produced messages succeeded")
	assert.EqualError(t, s.turnError("cli", clidefs.ModeRun, failed, 0, "  boom \n", "out"), "cli exited: boom")
	assert.EqualError(t, s.turnError("cli", clidefs.ModeRun, failed, 0, "", " stdout says why \n"), "cli exited: stdout says why",
		"without stderr or messages the output explains the failure")
	err := s.turnError("cli", clidefs.ModeRun, failed, 2, "", "partial answer")
	assert.EqualError(t, err, "cli exited: exit status 3", "output that held messages is not an error message")
	assert.ErrorIs(t, err, failed)
	assert.NoError(t, s.turnError("cli", clidefs.ModeResume, nil, 0, "", ""),
		"a silent resume that names no lost session is not an error")
	assert.EqualError(t, s.turnError("cli", clidefs.ModeResume, nil, 0, "", "Error: Session not found\n"), "cli exited: Error: Session not found",
		"a resume whose output says the session is gone fails even when the CLI exits cleanly")
}

func TestDefinitionSession_MissingSessionPatterns(t *testing.T) {
	s := &definitionSession{definition: clidefs.Definition{MissingSession: []string{"", " \n", "Thread Expired"}}}
	assert.True(t, s.missingSession("error: THREAD EXPIRED"), "custom phrases match case-insensitively")
	assert.True(t, s.missingSession("no session found"), "default phrases still apply")
	assert.False(t, s.missingSession("all good"), "an empty phrase matches nothing")
	assert.False(t, s.missingSession(" \n"), "a blank phrase matches nothing")
	assert.NoError(t, s.turnError("cli", clidefs.ModeResume, nil, 0, " \n", ""),
		"a resume that printed only blank stderr did not lose its session")
}

func TestDefinitionSession_SendErrors(t *testing.T) {
	ctx := context.Background()

	s := &definitionSession{opts: Options{Backend: "emptycli"}}
	_, err := s.Send(ctx, Turn{Text: "hi", MediaURLs: []string{"data:image/png,notbase64"}}, nil)
	assert.Error(t, err, "an unreadable image fails before the CLI starts")

	_, err = s.Send(ctx, Turn{Text: "hi"}, nil)
	assert.EqualError(t, err, "the emptycli CLI definition renders no run arguments")

	opts := useGenericDefinition(t, clidefs.AssignEngine)
	opts.Binary = filepath.Join(t.TempDir(), "no-such-binary")
	sess, err := NewSession(opts)
	require.NoError(t, err)
	_, err = sess.Send(ctx, Turn{Text: "hi"}, nil)
	assert.ErrorContains(t, err, "starting fakecli")
}

func TestSessionCapture_WriteKeepsBoundedPartialLine(t *testing.T) {
	c := &sessionCapture{pattern: regexp.MustCompile(`session id: (\S+)`)}
	n, err := c.Write([]byte(strings.Repeat("x", 70*1024)))
	require.NoError(t, err)
	assert.Equal(t, 70*1024, n)
	assert.Len(t, c.partial, 64*1024, "an unterminated line is trimmed to its tail")
	_, _ = c.Write([]byte(" session id: abc\n"))
	assert.Equal(t, "abc", c.captured(), "an ID at the end of a long line is still found")
}

func TestDefinitionMapper_SkipsBlankAndNonMessageEvents(t *testing.T) {
	var events []Event
	m := newDefinitionMapper(clidefs.Definition{Output: clidefs.Output{Format: clidefs.FormatGeminiJSON}}, "", collect(&events))
	m.events([]transcript.Event{
		{Kind: transcript.KindMessage, Text: "  "},
		{Kind: transcript.KindMessage, Text: "first"},
		{Kind: transcript.KindMessage, Text: "second"},
	})
	assert.Equal(t, 2, m.messages, "a blank message is not counted")
	assert.Equal(t, "second", m.lastMessage)
	assert.Equal(t, []Event{{Type: EventText, Text: "first"}, {Type: EventText, Text: "\n\n"}, {Type: EventText, Text: "second"}}, events)
}

func TestDefinitionSession_WiringFailuresFailTheTurn(t *testing.T) {
	for _, tc := range []struct {
		name, prefix, want string
		mcp, system        bool
	}{
		{"mcp allow file", "aviary-mcp-allow-", "writing the MCP allow file: ", true, true},
		{"mcp settings file", "aviary-mcp-*.json", "writing the MCP settings file: ", true, true},
		{"system prompt file", "aviary-system-prompt-", "writing the system prompt file: ", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := useWiredDefinition(t)
			if tc.mcp {
				opts.MCPURL = "http://127.0.0.1:1/mcp/scoped"
			}
			if tc.system {
				opts.SystemPrompt = "be brief"
			}
			tmp := t.TempDir()
			orig := createTemp
			t.Cleanup(func() { createTemp = orig })
			// Every temp file the turn writes lands in tmp, so the test can
			// see that a failed turn leaves none behind.
			createTemp = func(_, pattern string) (*os.File, error) {
				if strings.HasPrefix(pattern, tc.prefix) {
					return nil, os.ErrPermission
				}
				return orig(tmp, pattern)
			}
			s, err := NewSession(opts)
			require.NoError(t, err)

			_, err = s.Send(context.Background(), Turn{Text: "hello"}, nil)
			require.ErrorIs(t, err, os.ErrPermission)
			assert.ErrorContains(t, err, tc.want)
			left, err := os.ReadDir(tmp)
			require.NoError(t, err)
			assert.Empty(t, left, "files written before the failure are removed")
		})
	}
}

func TestDefinitionSession_PromptOnStdin(t *testing.T) {
	opts := useGenericDefinitionWith(t, clidefs.AssignEngine, func(d *clidefs.Definition) {
		d.PromptStdin = &[]string{"-"}
	})
	opts.NewSessionID = "s1"
	s, err := NewSession(opts)
	require.NoError(t, err)
	r, err := s.Send(context.Background(), Turn{Text: "from stdin"}, nil)
	require.NoError(t, err)
	assert.Equal(t, "new session=s1 model=m1 mode=ro prompt=stdin:from stdin", r.Text,
		"the prompt is written to the CLI's stdin in place of its argument")
}

func TestDefinitionSession_CanceledTurn(t *testing.T) {
	opts := useGenericDefinition(t, clidefs.AssignEngine)
	s, err := NewSession(opts)
	require.NoError(t, err)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = s.Send(ctx, Turn{Text: "hang"}, nil)
	assert.True(t, errors.Is(err, context.DeadlineExceeded), "a canceled turn reports the context's error: %v", err)
	assert.Less(t, time.Since(start), 20*time.Second, "the turn stops when its context ends")

	var events []Event
	r, err := s.Send(context.Background(), Turn{Text: "again"}, collect(&events))
	require.NoError(t, err)
	assert.Contains(t, r.Text, "prompt=again", "the session stays usable after a canceled turn")
}
