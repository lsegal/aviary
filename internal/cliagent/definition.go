package cliagent

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log/slog"
	"regexp"
	"strings"
	"sync"

	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/process"
	"github.com/lsegal/aviary/internal/transcript"
)

// renderDefinition renders the argv for one mode of backend's CLI provider
// definition, or nothing when the registry in force has no such definition.
func renderDefinition(backend Backend, mode clidefs.Mode, values clidefs.Values) []string {
	definition, ok := backend.Definition()
	if !ok {
		return nil
	}
	return definition.Render(mode, values)
}

// definitionSession runs each turn as one process rendered from a CLI
// provider definition: its run template for the first turn and its resume
// template, with the stored session ID, after that, so later turns send only
// the new message. The session ID is assigned by Aviary or captured from the
// CLI's output, as the definition's session.assign says. Its output is read
// with the definition's transcript mapper, the one Code Loop jobs use.
//
// The definition's mcp block, when declared, says how each turn hands the CLI
// Aviary's MCP server, and its systemPrompt block how it hands the CLI the
// system prompt. Without an mcp block Aviary's own tools are not offered, and
// without a systemPrompt block the prompt opens the session's first turn.
type definitionSession struct {
	opts       Options
	definition clidefs.Definition

	mu        sync.Mutex
	sessionID string
}

func newDefinitionSession(opts Options, definition clidefs.Definition) *definitionSession {
	opts.Env = append(definition.EnvList(), opts.Env...)
	return &definitionSession{opts: opts, definition: definition, sessionID: opts.ResumeID}
}

// definitionArgs renders the command line for one turn. The chat's approval,
// extra-directory and permission arguments, followed by extra (its MCP and
// system prompt arguments), take the place of the template's approval
// arguments.
func definitionArgs(opts Options, definition clidefs.Definition, mode clidefs.Mode, session, prompt string, extra ...string) []string {
	approval := []string{}
	if opts.BuiltinTools {
		approval = append(approval, opts.Approval...)
		approval = append(approval, opts.ExtraDir...)
		approval = append(approval, opts.Permissions...)
	} else {
		// The CLI's own tools cannot be switched off through a definition;
		// its read-only mode is the closest it comes.
		approval = append(approval, definition.ApprovalArgs(clidefs.ApprovalReadOnly)...)
	}
	approval = append(approval, extra...)
	return definition.Render(mode, clidefs.Values{
		Prompt:       prompt,
		Session:      session,
		Model:        opts.Model,
		ApprovalArgs: approval,
		PromptStdin:  definition.ReadsPromptFromStdinIn(mode),
		NoCheckout:   true, // a chat's working directory need not be a checkout
	})
}

func (s *definitionSession) Send(ctx context.Context, turn Turn, onEvent func(Event)) (Result, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if onEvent == nil {
		onEvent = discardEvent
	}
	name := string(s.opts.Backend)
	mode, session, assigned := s.turnSession()

	text, removeImages, err := s.turnText(ctx, turn, mode)
	if err != nil {
		return Result{}, err
	}
	defer removeImages()

	extra, env, cleanup, err := s.wiring()
	if err != nil {
		return Result{}, err
	}
	defer cleanup()
	args := definitionArgs(s.opts, s.definition, mode, session, text, extra...)
	if len(args) == 0 {
		return Result{}, fmt.Errorf("the %s CLI definition renders no %s arguments", name, mode)
	}
	cmd := process.Command(ctx, s.opts.binary(), args...)
	cmd.Dir = s.opts.WorkDir
	cmd.Env = append(cliEnv(s.opts), env...)
	if s.definition.ReadsPromptFromStdinIn(mode) {
		cmd.Stdin = strings.NewReader(text)
	}
	capture := &sessionCapture{pattern: s.definition.SessionPattern()}
	stderr := &tailBuffer{max: 4096}
	cmd.Stderr = io.MultiWriter(stderr, capture)
	stdout, wait, err := startTurn(cmd)
	if err != nil {
		return Result{}, fmt.Errorf("starting %s: %w", name, err)
	}

	m := newDefinitionMapper(s.definition, s.aviaryToolPrefix(), onEvent)
	output := &tailBuffer{max: 4096}
	finished := s.readTurn(stdout, m, capture, output)
	waitErr := wait()
	if ctx.Err() != nil {
		return Result{}, ctx.Err()
	}
	if process.CleanupTimedOut(waitErr) && finished {
		// The turn ended with its final result and the CLI exited
		// successfully; only something it started kept the output open.
		slog.Warn("cliagent: turn finished but its process cleanup timed out", "cli", name)
		waitErr = nil
	}
	if err := s.turnError(name, mode, waitErr, m.messages, stderr.String(), output.String()); err != nil {
		return Result{}, err
	}
	s.recordSession(capture, assigned, onEvent)
	return Result{Text: m.lastMessage}, nil
}

// turnSession picks the mode and session ID for the next turn: a resume of
// the stored session, or a run that assigns a fresh ID when the definition
// has Aviary assign them. assigned is the ID this turn assigned, if any.
func (s *definitionSession) turnSession() (mode clidefs.Mode, session, assigned string) {
	if s.sessionID != "" {
		return clidefs.ModeResume, s.sessionID, ""
	}
	if s.definition.AssignsSessionID() && !s.opts.Ephemeral {
		assigned = s.opts.NewSessionID
		if assigned == "" {
			assigned = randomUUID()
		}
	}
	return clidefs.ModeRun, assigned, assigned
}

// turnText is the prompt one turn sends: the turn's text naming its images,
// which are written to temp files the returned cleanup removes, and the
// system prompt opening a first turn when the definition has no other way to
// take it.
func (s *definitionSession) turnText(ctx context.Context, turn Turn, mode clidefs.Mode) (string, func(), error) {
	images, cleanup, err := writeTempImages(ctx, turn.MediaURLs)
	if err != nil {
		return "", nil, err
	}
	text := turn.Text
	if len(images) > 0 {
		text = strings.TrimSpace(text + "\n\nAttached images: " + strings.Join(images, ", "))
	}
	if mode == clidefs.ModeRun && s.opts.SystemPrompt != "" && !s.definition.TakesSystemPrompt() {
		text = "<system_instructions>\n" + s.opts.SystemPrompt + "\n</system_instructions>\n\n" + text
	}
	if strings.TrimSpace(text) == "" {
		text = " "
	}
	return text, cleanup, nil
}

// readTurn feeds each stdout line to the mapper and session capture, keeping
// the tail of the output, and reports whether the turn ended in success.
func (s *definitionSession) readTurn(stdout io.Reader, m *definitionMapper, capture *sessionCapture, output *tailBuffer) bool {
	finished := false
	sc := bufio.NewScanner(stdout)
	sc.Buffer(make([]byte, 0, 64*1024), 64*1024*1024)
	for sc.Scan() {
		line := sc.Bytes()
		capture.line(line)
		output.Write(line)         //nolint:errcheck
		output.Write([]byte{'\n'}) //nolint:errcheck
		m.handle(line)
		if outcome := s.definition.Output.TurnResult(line); outcome != transcript.TurnUnfinished {
			finished = outcome == transcript.TurnSucceeded
		}
	}
	_, _ = io.Copy(io.Discard, stdout)
	m.flush()
	return finished
}

// turnError reports why a turn failed: the CLI exited with an error, or a
// resume produced no messages and said its session is gone.
func (s *definitionSession) turnError(name string, mode clidefs.Mode, waitErr error, messages int, stderr, output string) error {
	resumeLost := mode == clidefs.ModeResume && messages == 0 && s.missingSession(stderr+output)
	if waitErr == nil && !resumeLost {
		return nil
	}
	msg := strings.TrimSpace(stderr)
	if msg == "" && messages == 0 {
		msg = strings.TrimSpace(output)
	}
	if msg == "" {
		// A lost resume names its session in stderr or the output, so only
		// a failed exit can leave nothing to quote.
		return fmt.Errorf("%s exited: %w", name, waitErr)
	}
	return fmt.Errorf("%s exited: %s", name, msg)
}

// recordSession stores the session ID the CLI reported, or the one this turn
// assigned, announcing it when it changed.
func (s *definitionSession) recordSession(capture *sessionCapture, assigned string, onEvent func(Event)) {
	id := capture.captured()
	if id == "" {
		id = assigned
	}
	if id != "" && id != s.sessionID {
		s.sessionID = id
		onEvent(Event{Type: EventSession, SessionID: id})
	}
}

// servesMCP reports whether this session hands the CLI Aviary's MCP server.
func (s *definitionSession) servesMCP() bool {
	return s.opts.MCPURL != "" && s.definition.TakesMCP()
}

// aviaryToolPrefix is how the CLI's output names Aviary's MCP tools, or empty
// when the session does not serve them.
func (s *definitionSession) aviaryToolPrefix() string {
	if !s.servesMCP() {
		return ""
	}
	return s.definition.MCPToolPrefix(MCPServerName)
}

// wiring renders one turn's MCP and system prompt arguments and environment
// from the definition, writing the files they name. cleanup removes them.
func (s *definitionSession) wiring() (args, env []string, cleanup func(), err error) {
	var cleanups []func()
	removeAll := func() {
		for _, c := range cleanups {
			c()
		}
	}
	// A failed return sets cleanup to nil, so remove what was written
	// through removeAll.
	defer func() {
		if err != nil {
			removeAll()
		}
	}()
	if s.servesMCP() {
		mcpArgs, mcpEnv, err := s.mcpWiring(&cleanups)
		if err != nil {
			return nil, nil, nil, err
		}
		args = append(args, mcpArgs...)
		env = append(env, mcpEnv...)
	}
	if s.opts.SystemPrompt != "" && s.definition.TakesSystemPrompt() {
		promptArgs, promptEnv, err := s.systemPromptWiring(&cleanups)
		if err != nil {
			return nil, nil, nil, err
		}
		args = append(args, promptArgs...)
		env = append(env, promptEnv...)
	}
	return args, env, removeAll, nil
}

// mcpWiring renders the MCP arguments and environment, writing the allow and
// settings files the definition names and adding their removal to cleanups.
func (s *definitionSession) mcpWiring(cleanups *[]func()) (args, env []string, err error) {
	return definitionMCPWiring(s.definition, s.opts.MCPURL, cleanups)
}

// definitionMCPWiring renders definition's mcp block for url, writing the
// files it names and adding their removal to cleanups.
func definitionMCPWiring(definition clidefs.Definition, url string, cleanups *[]func()) (args, env []string, err error) {
	values := clidefs.MCPValues{
		Name:     MCPServerName,
		URL:      url,
		TokenEnv: mcpTokenEnv,
		AuthEnv:  mcpAuthEnv,
		Timeout:  MCPToolTimeout,
	}
	if ext, ok := definition.MCPAllowFileExtension(); ok {
		path, remove, err := writeTempFile("aviary-mcp-allow-*"+ext, definition.MCPAllowFile(values))
		if err != nil {
			return nil, nil, fmt.Errorf("writing the MCP allow file: %w", err)
		}
		*cleanups = append(*cleanups, remove)
		values.AllowFile = path
	}
	if definition.MCPWritesFile() {
		data, err := definition.MCPFile(values)
		if err != nil {
			return nil, nil, fmt.Errorf("rendering the MCP settings file: %w", err)
		}
		path, remove, err := writeTempFile("aviary-mcp-*.json", data)
		if err != nil {
			return nil, nil, fmt.Errorf("writing the MCP settings file: %w", err)
		}
		*cleanups = append(*cleanups, remove)
		values.File = path
	}
	return definition.MCPArgs(values), definition.MCPEnv(values), nil
}

// systemPromptWiring renders the system prompt arguments and environment,
// writing the prompt file when the definition names one and adding its
// removal to cleanups.
func (s *definitionSession) systemPromptWiring(cleanups *[]func()) (args, env []string, err error) {
	values := clidefs.SystemPromptValues{Prompt: s.opts.SystemPrompt}
	if s.definition.SystemPromptWritesFile() {
		path, remove, err := writeSystemPromptFile(s.opts.SystemPrompt)
		if err != nil {
			return nil, nil, err
		}
		*cleanups = append(*cleanups, remove)
		values.File = path
	}
	return s.definition.SystemPromptArgs(values), s.definition.SystemPromptEnv(values), nil
}

// missingSession reports whether output says the CLI no longer holds the
// session it was asked to resume.
func (s *definitionSession) missingSession(output string) bool {
	lower := strings.ToLower(output)
	for _, phrase := range s.definition.MissingSessionPatterns() {
		if strings.TrimSpace(phrase) != "" && strings.Contains(lower, strings.ToLower(phrase)) {
			return true
		}
	}
	return false
}

func (s *definitionSession) Close() error { return nil }

// sessionCapture reads a CLI-reported session ID out of its output with the
// definition's session.capture expression, from stdout lines and stderr
// alike. stderr is written from its own goroutine, so the ID is guarded and
// read once the process ends.
type sessionCapture struct {
	pattern *regexp.Regexp

	mu      sync.Mutex
	id      string
	partial []byte
}

func (c *sessionCapture) line(line []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.match(line)
}

// match records the ID line reports. Called with c.mu held.
func (c *sessionCapture) match(line []byte) {
	if c.pattern == nil {
		return
	}
	if match := c.pattern.FindSubmatch(line); len(match) >= 2 && len(match[1]) > 0 {
		c.id = string(match[1])
	}
}

// Write splits stderr into lines for match.
func (c *sessionCapture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.partial = append(c.partial, p...)
	for {
		i := bytes.IndexByte(c.partial, '\n')
		if i < 0 {
			break
		}
		c.match(c.partial[:i])
		c.partial = c.partial[i+1:]
	}
	if len(c.partial) > 64*1024 {
		c.partial = c.partial[len(c.partial)-64*1024:]
	}
	return len(p), nil
}

// captured returns the last ID the output reported.
func (c *sessionCapture) captured() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.id
}

// definitionMapper turns a CLI's output into Events with the transcript
// mapper its definition names. Output in a format without one is read as
// plain text.
type definitionMapper struct {
	emit        func(Event)
	stream      transcript.Mapper
	tools       *toolTranslator
	messages    int
	lastMessage string
	text        strings.Builder
}

// newDefinitionMapper builds the mapper for one turn. Tools whose names
// start with aviaryPrefix are served by Aviary's MCP boundary, which reports
// them itself, so they are left out; an empty prefix leaves out none.
func newDefinitionMapper(definition clidefs.Definition, aviaryPrefix string, emit func(Event)) *definitionMapper {
	return &definitionMapper{
		emit:   emit,
		stream: transcript.NewMapper(definition.Output.TranscriptFormat()),
		tools: newToolTranslator(emit, func(name string) bool {
			return aviaryPrefix != "" && strings.HasPrefix(name, aviaryPrefix)
		}),
	}
}

func (m *definitionMapper) handle(line []byte) {
	if m.stream == nil {
		if m.text.Len() > 0 {
			m.text.WriteByte('\n')
			m.emit(Event{Type: EventText, Text: "\n"})
		}
		m.text.Write(line)
		m.emit(Event{Type: EventText, Text: string(line)})
		m.messages = 1
		m.lastMessage = m.text.String()
		return
	}
	m.events(m.stream.Map(line))
}

// flush reports what a mapper still held back when the output ended, such as
// a message streamed as deltas.
func (m *definitionMapper) flush() {
	if flusher, ok := m.stream.(transcript.Flusher); ok {
		m.events(flusher.Flush())
	}
}

func (m *definitionMapper) events(events []transcript.Event) {
	for _, event := range events {
		if event.Kind != transcript.KindMessage || strings.TrimSpace(event.Text) == "" {
			continue
		}
		if m.messages > 0 {
			m.emit(Event{Type: EventText, Text: "\n\n"})
		}
		m.messages++
		m.lastMessage = event.Text
		m.emit(Event{Type: EventText, Text: event.Text})
	}
	m.tools.translate(events)
}

// randomUUID returns a random RFC 4122 version 4 UUID.
func randomUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}
