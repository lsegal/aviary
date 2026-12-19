package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/lsegal/aviary/internal/config"
)

// openChatOn opens the prompt chat on history, with its transcript focused.
func openChatOn(t *testing.T, tools *fakeWatchTools, history []map[string]any) watchModel {
	t.Helper()
	tools.responses["session_messages"] = history
	m := loadedWatchModel(t, tools)
	m, cmd := watchSpecialKey(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	m = watchUpdate(t, m, cmd())
	return watchUpdate(t, m, tea.KeyMsg{Type: tea.KeyTab})
}

func TestWatchChatFetchCmdErrors(t *testing.T) {
	tools := newFakeWatchTools()
	m := loadedWatchModel(t, tools)

	tools.errs = map[string]error{"session_messages": errors.New("offline")}
	msg := m.chatFetchCmd()().(watchChatDataMsg)
	if msg.err == nil || msg.err.Error() != "offline" || msg.entries != nil {
		t.Errorf("session_messages error: %+v", msg)
	}
	m = m.applyChatData(msg)
	if m.chat.errText != "offline" || m.chat.loaded {
		t.Errorf("applied error: errText %q loaded %v", m.chat.errText, m.chat.loaded)
	}

	tools.errs = nil
	tools.responses["session_messages"] = map[string]any{"not": "a list"}
	msg = m.chatFetchCmd()().(watchChatDataMsg)
	if msg.err == nil || !strings.HasPrefix(msg.err.Error(), "decode: ") {
		t.Errorf("bad history: %+v", msg)
	}
	if n := len(tools.callsTo("session_turn")); n != 0 {
		t.Errorf("session_turn read after a failed history read: %d calls", n)
	}
}

func TestWatchChatSettings(t *testing.T) {
	if got := watchChatSettings("", nil); got != nil {
		t.Errorf("empty = %+v", got)
	}
	if got := watchChatSettings(`{"chat":1}`, nil); got != nil {
		t.Errorf("bad JSON = %+v", got)
	}
	if got := watchChatSettings(`{}`, errors.New("x")); got != nil {
		t.Errorf("error = %+v", got)
	}
	got := watchChatSettings(`{"chat":{"show_reactions":false}}`, nil)
	if got == nil || got.ShowReactionsEnabled() || !got.ShowReplyQuotesEnabled() {
		t.Errorf("settings = %+v", got)
	}
}

func TestWatchChatHistoryEntriesTools(t *testing.T) {
	raw := `[
		{"id":"a2","role":"assistant","content":"done"},
		{"role":"assistant","content":"[tool] {\"id\":\"t1\",\"name\":\"job_list\",\"result\":\"3 jobs\"}"},
		{"role":"tool","content":"{\"id\":\"t1\",\"name\":\"job_list\",\"args\":{\"state\":\"running\"}}"},
		{"role":"system","content":"ignored"},
		{"id":"u1","role":"user","content":"list jobs"}
	]`
	entries, err := watchChatHistoryEntries(raw)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 3 || entries[0].text != "list jobs" || entries[2].text != "done" {
		t.Fatalf("entries = %+v", entries)
	}
	tool := entries[1].tool
	if tool == nil || tool.Name != "job_list" || tool.Result != "3 jobs" || tool.Args["state"] != "running" || !tool.Done {
		t.Errorf("merged tool = %+v", tool)
	}

	if _, err := watchChatHistoryEntries("{"); err == nil || !strings.HasPrefix(err.Error(), "decode: ") {
		t.Errorf("bad JSON err = %v", err)
	}
	if entries, err := watchChatHistoryEntries("  "); err != nil || entries != nil {
		t.Errorf("empty = %+v, %v", entries, err)
	}
}

func TestWatchChatTurnEntries(t *testing.T) {
	prior := []watchChatEntry{{role: "user", text: "status?"}}
	for _, raw := range []string{"", "{", `{"processing":false,"items":[{"text":"x"}]}`} {
		got, running := watchChatTurnEntries(prior, raw)
		if running || len(got) != 1 {
			t.Errorf("%q: running %v entries %+v", raw, running, got)
		}
	}

	raw := `{"processing":true,"items":[
		{"tool":{"id":"t1","name":"job_list"}},
		{"tool":{"id":"t1","name":"job_list","result":"ok","done":true}},
		{"text":"Two "},
		{"text":"jobs."},
		{"media_url":"https://example.test/chart.png"},
		{}
	]}`
	got, running := watchChatTurnEntries(prior, raw)
	if !running {
		t.Fatal("turn not running")
	}
	if len(got) != 4 {
		t.Fatalf("entries = %+v", got)
	}
	if got[1].tool == nil || got[1].tool.Result != "ok" || !got[1].tool.Done {
		t.Errorf("tool = %+v", got[1].tool)
	}
	if got[2].role != "assistant" || got[2].text != "Two jobs." {
		t.Errorf("text = %+v", got[2])
	}
	if got[3].role != "assistant" || got[3].text != "https://example.test/chart.png" {
		t.Errorf("media = %+v", got[3])
	}
}

func TestWatchChatApplyDataDropsStaleReads(t *testing.T) {
	m := loadedWatchModel(t, newFakeWatchTools())
	m.chat.gen = 2
	m.chat.fetching = true
	m.chat.entries = []watchChatEntry{{role: "user", text: "kept"}}
	m = m.applyChatData(watchChatDataMsg{gen: 1, entries: []watchChatEntry{{role: "user", text: "stale"}}})
	if m.chat.fetching || len(m.chat.entries) != 1 || m.chat.entries[0].text != "kept" || m.chat.loaded {
		t.Errorf("stale read applied: %+v", m.chat)
	}

	// A read landing while a turn streams is stale too.
	m.chat.turns = []watchChatTurn{{ch: make(chan tea.Msg), entries: []watchChatEntry{{role: "user", text: "q"}}}}
	m = m.applyChatData(watchChatDataMsg{gen: 2, entries: []watchChatEntry{{role: "user", text: "stale"}}})
	if m.chat.entries[0].text != "kept" {
		t.Errorf("read applied mid-stream: %+v", m.chat.entries)
	}
}

func TestWatchParseAndAddTool(t *testing.T) {
	got := watchParseTool("plain output", false)
	if got.Name != "tool" || got.Result != "plain output" || got.Done {
		t.Errorf("unparsable = %+v", got)
	}
	if got := watchParseTool(`{"args":{"a":1}}`, true); got.Name != "tool" || !got.Done {
		t.Errorf("nameless = %+v", got)
	}

	entries := watchAddTool(nil, watchChatTool{ID: "t1", Name: "run", Args: map[string]any{"a": "1"}})
	entries = watchAddTool(entries, watchChatTool{ID: "t2", Name: "other"})
	entries = watchAddTool(entries, watchChatTool{ID: "t1", Name: "run", Args: map[string]any{"a": "2"}, Error: "boom"})
	if len(entries) != 2 {
		t.Fatalf("entries = %+v", entries)
	}
	if tool := entries[0].tool; tool.Args["a"] != "2" || tool.Error != "boom" || tool.Done {
		t.Errorf("merged = %+v", tool)
	}
	// A call without arguments keeps the earlier ones.
	entries = watchAddTool(entries, watchChatTool{ID: "t1", Done: true})
	if tool := entries[0].tool; tool.Args["a"] != "2" || tool.Error != "boom" || !tool.Done {
		t.Errorf("merged again = %+v", tool)
	}
}

func TestWatchChatSendWithoutAStreamCallsAgentRun(t *testing.T) {
	tools := newFakeWatchTools()
	tools.responses["agent_run"] = "All quiet."
	m := openChatOn(t, tools, nil)
	m.stream = nil
	m = watchUpdate(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = watchType(t, m, "anything new?")
	m, cmd := watchSpecialKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	// The reply comes back whole, with no streamed text before it.
	done, ok := cmd().(watchChatDoneMsg)
	if !ok || done.reply != `"All quiet."` || done.err != nil {
		t.Fatalf("done = %+v", done)
	}
	m, _ = m.finishChat(done)
	if got := watchChatTranscript(m); !strings.Contains(got, "All quiet.") || !strings.Contains(got, "anything new?") {
		t.Errorf("transcript:\n%s", got)
	}
	calls := tools.callsTo("agent_run")
	if len(calls) != 1 || calls[0].args["message"] != "anything new?" || calls[0].args["project"] != "o/r" {
		t.Errorf("agent_run calls = %+v", calls)
	}
}

func TestWatchChatSendStopsWhenTheContextEnds(t *testing.T) {
	tools := newFakeWatchTools()
	m := openChatOn(t, tools, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m.ctx = ctx
	streamed := make(chan struct{})
	m.stream = func(_ context.Context, _ string, _ map[string]any, onProgress func(string)) (string, error) {
		// More chunks than the turn's buffer holds: once it is full, the
		// ended context drops the rest instead of blocking.
		for range 300 {
			onProgress("x")
		}
		close(streamed)
		return "", nil
	}
	m = watchUpdate(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = watchType(t, m, "hello")
	m, _ = watchSpecialKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	<-streamed
	if !m.chat.streaming() {
		t.Error("turn not running")
	}
}

func TestWatchChatChunksAndDoneForUnknownTurns(t *testing.T) {
	tools := newFakeWatchTools()
	m := openChatOn(t, tools, nil)
	m.chat.turns = []watchChatTurn{{ch: make(chan tea.Msg), entries: []watchChatEntry{{role: "user", text: "q"}}}}

	before := len(m.chat.turns[0].entries)
	m = m.applyChatChunk(watchChatChunkMsg{ch: make(chan tea.Msg), chunk: "lost"})
	if len(m.chat.turns[0].entries) != before {
		t.Errorf("chunk of an unknown turn applied: %+v", m.chat.turns)
	}
	m = m.applyChatChunk(watchChatChunkMsg{ch: m.chat.turns[0].ch, chunk: "[media]https://example.test/a.png"})
	if e := m.chat.turns[0].entries; len(e) != 2 || e[1].role != "assistant" || e[1].text != "https://example.test/a.png" {
		t.Errorf("media chunk = %+v", e)
	}

	// The end of a turn this TUI no longer tracks reads the session back
	// once no turn runs.
	m.chat.turns = nil
	reads := len(tools.callsTo("session_messages"))
	m, cmd := m.finishChat(watchChatDoneMsg{ch: make(chan tea.Msg)})
	if cmd == nil || !m.chat.fetching {
		t.Fatal("unknown turn's end did not read the session")
	}
	cmd()
	if got := len(tools.callsTo("session_messages")); got != reads+1 {
		t.Errorf("session_messages reads = %d, want %d", got, reads+1)
	}
}

func TestWatchChatReactionSuccessReadsBack(t *testing.T) {
	tools := newFakeWatchTools()
	m := openReplyChat(t, tools)
	m, cmd := m.finishChatReaction(watchChatReactedMsg{})
	if cmd == nil || !m.chat.fetching || m.chat.errText != "" {
		t.Fatalf("reaction did not read back: fetching %v err %q", m.chat.fetching, m.chat.errText)
	}
	if _, ok := cmd().(watchChatDataMsg); !ok {
		t.Error("read back returned no chat data")
	}
}

func TestWatchChatBareReplyCommand(t *testing.T) {
	m := openReplyChat(t, newFakeWatchTools())
	m = watchType(t, m, "/reply")
	m, _ = watchSpecialKey(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	// The agent's latest message is m2; m5's NO_REPLY is not shown.
	if m.chat.replyTo == nil || m.chat.replyTo.ID != "m2" || m.chat.focus != watchFocusInput {
		t.Errorf("/reply = %+v focus %q", m.chat.replyTo, m.chat.focus)
	}
}

func TestWatchChatTranscriptNavigationKeys(t *testing.T) {
	tools := newFakeWatchTools()
	m := openChatOn(t, tools, chatHistoryResponse(longChatHistory(30)...))
	if m.chat.focus != watchFocusTranscript {
		t.Fatalf("focus = %q", m.chat.focus)
	}
	if got := watchStrip(strings.Join(m.chatPane(m.chatPaneHeight()), "\n")); !strings.Contains(got, "· [transcript]") {
		t.Errorf("title does not mark the transcript:\n%s", got)
	}

	steps := []struct {
		key    string
		follow bool
	}{
		{"up", false}, {"down", true}, {"pgup", false}, {"pgdown", true},
		{"ctrl+u", false}, {"ctrl+d", true}, {"g", false}, {"end", true},
		{"home", false}, {"j", false}, {"G", true},
	}
	for _, s := range steps {
		var msg tea.KeyMsg
		switch s.key {
		case "ctrl+u":
			msg = tea.KeyMsg{Type: tea.KeyCtrlU}
		case "ctrl+d":
			msg = tea.KeyMsg{Type: tea.KeyCtrlD}
		default:
			m, _ = watchKey(t, m, s.key)
			if m.chat.follow != s.follow {
				t.Errorf("%s: follow = %v, want %v", s.key, m.chat.follow, s.follow)
			}
			continue
		}
		m = watchUpdate(t, m, msg)
		if m.chat.follow != s.follow {
			t.Errorf("%s: follow = %v, want %v", s.key, m.chat.follow, s.follow)
		}
	}
	m, _ = watchKey(t, m, "home")
	if m.chat.top != 0 {
		t.Errorf("home top = %d", m.chat.top)
	}

	// e expands tool calls; an unbound key is left to the board.
	m, _ = watchKey(t, m, "e")
	if !m.chat.expandTools {
		t.Error("e did not expand tools")
	}
	if _, _, ok := m.updateChatTranscript("x"); ok {
		t.Error("x was used by the transcript")
	}

	// i returns to the input, then tab and esc back to the transcript and
	// the board.
	m, _ = watchKey(t, m, "i")
	if m.chat.focus != watchFocusInput {
		t.Errorf("i focus = %q", m.chat.focus)
	}
	m = watchUpdate(t, m, tea.KeyMsg{Type: tea.KeyTab})
	m = watchUpdate(t, m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.chat.focus != watchFocusBoard || !m.chat.open {
		t.Errorf("esc focus = %q open %v", m.chat.focus, m.chat.open)
	}
}

func TestWatchChatSelectionWithNothingToSelect(t *testing.T) {
	m := openChatOn(t, newFakeWatchTools(), chatHistoryResponse(map[string]any{"role": "user", "content": "no ids here"}))
	m.chat.selID = "gone"
	m, _ = watchKey(t, m, "[")
	if m.chat.selID != "" || m.chat.errText != "no messages to select yet" {
		t.Errorf("[ with no messages: sel %q err %q", m.chat.selID, m.chat.errText)
	}
	// The error replaces the pane's last transcript line.
	if got := watchStrip(strings.Join(m.chatPane(m.chatPaneHeight()), "\n")); !strings.Contains(got, "! no messages to select yet") {
		t.Errorf("pane does not show the error:\n%s", got)
	}

	m, _ = watchKey(t, m, "n")
	if m.chat.ref != -1 || m.chat.errText != "no #123 references in the chat" {
		t.Errorf("n with no refs: ref %d err %q", m.chat.ref, m.chat.errText)
	}
	m, _ = watchKey(t, m, "enter")
	if m.chat.errText != "select a #123 reference with n first" || m.chat.focus != watchFocusTranscript {
		t.Errorf("enter with no ref: err %q focus %q", m.chat.errText, m.chat.focus)
	}
}

// idChatHistory is n exchanges whose messages have IDs, each answer naming
// issue #i.
func idChatHistory(n int) []map[string]any {
	var messages []map[string]any
	for i := range n {
		messages = append(messages,
			map[string]any{"id": fmt.Sprintf("u%d", i), "role": "user", "content": fmt.Sprintf("question %d", i)},
			map[string]any{"id": fmt.Sprintf("a%d", i), "role": "assistant", "content": fmt.Sprintf("see #%d", i+1)},
		)
	}
	return chatHistoryResponse(messages...)
}

func TestWatchChatSelectionScrollsIntoView(t *testing.T) {
	m := openChatOn(t, newFakeWatchTools(), idChatHistory(30))
	h := m.chatTranscriptHeight()
	inView := func(line int) bool {
		total := len(m.chatLines(m.width).lines)
		top := m.chat.top
		if m.chat.follow {
			top = max(0, total-h)
		}
		return line >= top && line < top+h
	}

	// [ walks back from the newest message, scrolling each one into view.
	for range 60 {
		m, _ = watchKey(t, m, "[")
		line := m.chatLines(m.width).messages[m.chat.selID]
		if !inView(line) {
			t.Fatalf("selected %s at line %d is out of view (top %d)", m.chat.selID, line, m.chat.top)
		}
	}
	if m.chat.selID != "u0" || m.chat.follow {
		t.Fatalf("selected %q follow %v, want u0 scrolled up", m.chat.selID, m.chat.follow)
	}
	m, _ = watchKey(t, m, "]")
	if m.chat.selID != "a0" {
		t.Errorf("] selected %q", m.chat.selID)
	}

	// N from nothing selects the newest reference; n wraps around to the
	// oldest, scrolling it into view.
	m, _ = watchKey(t, m, "G")
	m, _ = watchKey(t, m, "N")
	view := m.chatLines(m.width)
	if m.chat.ref != len(view.refs)-1 || view.refs[m.chat.ref].text != "#30" {
		t.Fatalf("N selected ref %d", m.chat.ref)
	}
	m, _ = watchKey(t, m, "n")
	view = m.chatLines(m.width)
	if m.chat.ref != 0 || view.refs[0].text != "#1" || !inView(view.refs[0].line) {
		t.Errorf("n wrapped to ref %d at line %d, top %d", m.chat.ref, view.refs[0].line, m.chat.top)
	}
}

func TestWatchChatRefOnAWrappedLine(t *testing.T) {
	r := &watchChatRenderer{width: 20, selected: -1, messages: map[string]int{}}
	r.markdown("this sentence runs long before naming #42 at last", "  ")
	if len(r.refs) != 1 {
		t.Fatalf("refs = %+v", r.refs)
	}
	line := r.refs[0].line
	if line == 0 || !strings.Contains(watchStrip(r.lines[line]), "#42") {
		t.Errorf("ref placed on line %d of %q", line, r.lines)
	}
}

func TestWatchReplySenderAndFirstLine(t *testing.T) {
	for _, c := range []struct {
		reply watchChatReply
		want  string
	}{
		{watchChatReply{Role: "assistant"}, config.ProjectsAgentName},
		{watchChatReply{Role: "user"}, "you"},
		{watchChatReply{Role: "user", Sender: "user"}, "you"},
		{watchChatReply{Role: "user", Sender: "Ann"}, "Ann"},
		{watchChatReply{Sender: "bot"}, "bot"},
		{watchChatReply{}, "message"},
	} {
		if got := watchReplySender(&c.reply); got != c.want {
			t.Errorf("watchReplySender(%+v) = %q, want %q", c.reply, got, c.want)
		}
	}
	if got := watchFirstLine("\n  \n second\nthird"); got != "second" {
		t.Errorf("first line = %q", got)
	}
	if got := watchFirstLine(" \n\t"); got != "" {
		t.Errorf("blank first line = %q", got)
	}
}

func TestWatchChatToolRendering(t *testing.T) {
	var result []string
	for i := range 15 {
		result = append(result, fmt.Sprintf("row %d", i))
	}
	r := &watchChatRenderer{width: 80, expand: true, messages: map[string]int{}}
	r.tool(watchChatTool{Name: "job_list", Args: map[string]any{"query": strings.Repeat("a", 50)}, Result: strings.Join(result, "\n"), Error: "partial"})
	got := watchStrip(strings.Join(r.lines, "\n"))
	for _, want := range []string{
		"▾ job_list query=" + strings.Repeat("a", 37) + "... ✗",
		"args {\"query\"",
		"result row 0",
		"row 11",
		"… 3 more lines",
		"error partial",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("tool render is missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "row 12") {
		t.Errorf("tool render shows lines past the limit:\n%s", got)
	}
}

func TestWatchChatReplyBannerTruncates(t *testing.T) {
	m := openReplyChat(t, newFakeWatchTools())
	m.chat.replyTo = &watchChatReply{ID: "m2", Role: "assistant", Content: strings.Repeat("long ", 40)}
	m.width = 40
	got := m.chatReplyBanner()
	if w := lipgloss.Width(got); w > 40 {
		t.Errorf("banner width %d > 40: %q", w, watchStrip(got))
	}
	if s := watchStrip(got); !strings.HasPrefix(s, "↳ Replying to "+config.ProjectsAgentName) || !strings.HasSuffix(s, " · esc cancels") {
		t.Errorf("banner = %q", s)
	}
}
