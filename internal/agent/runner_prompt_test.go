package agent

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/llm"
	"github.com/lsegal/aviary/internal/store"
)

// newPromptRunForTest builds a promptRun on a fresh runner for agentID,
// with an empty usage record and its events collected into events.
func newPromptRunForTest(t *testing.T, agentID, sessionID string, events *[]StreamEvent) *promptRun {
	t.Helper()
	runner := NewAgentRunner(&domain.Agent{ID: agentID, Name: agentID, Model: "test/model"}, &config.AgentConfig{Name: agentID}, nil, nil)
	p := &promptRun{r: runner, ctx: context.Background(), sessionID: sessionID, model: "test/model", usage: &domain.UsageRecord{}}
	if events != nil {
		p.consumers = []StreamConsumer{func(e StreamEvent) { *events = append(*events, e) }}
	}
	return p
}

// modelFactory returns a provider per model name.
type modelFactory map[string]llm.Provider

func (f modelFactory) ForModel(model string) (llm.Provider, error) {
	if prov, ok := f[model]; ok {
		return prov, nil
	}
	return nil, errors.New("unknown model " + model)
}

func (f modelFactory) ForModelForceRefresh(model string) (llm.Provider, error) {
	return f.ForModel(model)
}

func TestPromptRun_ResolveModelBalancesMultiplePrimaries(t *testing.T) {
	setTestDataDir(t)
	p := newPromptRunForTest(t, "agent_primaries", "s", nil)
	primaries, err := config.ParseModelList("test/a,test/b")
	require.NoError(t, err)
	p.r.setPrimaries(primaries, "")
	p.r.agent.Fallbacks = []string{"test/fallback"}

	p.resolveModel()

	assert.Contains(t, []string{"test/a", "test/b"}, p.model, "the prompt runs on one of the primaries")
	other := "test/a"
	if p.model == "test/a" {
		other = "test/b"
	}
	assert.Equal(t, []string{other, "test/fallback"}, p.remainingFallbacks, "the other primary runs ahead of the agent's fallbacks")
	assert.False(t, p.isCLI)
}

func TestPromptRun_ResolveModelOverrideSkipsBalancing(t *testing.T) {
	setTestDataDir(t)
	p := newPromptRunForTest(t, "agent_override", "s", nil)
	primaries, err := config.ParseModelList("test/a,test/b")
	require.NoError(t, err)
	p.r.setPrimaries(primaries, "")
	p.overrides.Model = "test/override"

	p.resolveModel()

	assert.Equal(t, "test/override", p.model)
	assert.Empty(t, p.remainingFallbacks)
}

func TestPromptRun_RecordUsageWriteFailureIsNotFatal(t *testing.T) {
	setTestDataDir(t)
	// A directory where the usage log belongs makes the append fail.
	require.NoError(t, os.MkdirAll(store.UsagePath(), 0o700))
	p := newPromptRunForTest(t, "agent_usage_fail", "s", nil)
	p.usage.InputTokens = 3

	p.recordUsage()

	assert.False(t, p.usage.Timestamp.IsZero(), "the record is stamped before it is written")
	info, err := os.Stat(store.UsagePath())
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestPromptRun_PersistPromptMessageKeepsSender(t *testing.T) {
	setTestDataDir(t)
	p := newPromptRunForTest(t, "agent_sender", "sender-sess", nil)
	p.persistUserMessage = true
	p.message = "hello"
	p.ctx = WithSessionSender(p.ctx, &domain.MessageSender{ID: "+15550001", Name: "Ada"})

	p.persistPromptMessage()

	require.NotEmpty(t, p.promptMsgID)
	msgs := sessionMessages(t, "agent_sender", "sender-sess")
	require.Len(t, msgs, 1)
	assert.Equal(t, p.promptMsgID, msgs[0].ID)
	require.NotNil(t, msgs[0].Sender)
	assert.Equal(t, "Ada", msgs[0].Sender.Name)
	assert.Equal(t, "+15550001", msgs[0].Sender.ID)
}

func TestPromptRun_LoadChatMedia(t *testing.T) {
	const agentID = "agent_chat_media"

	t.Run("no session", func(t *testing.T) {
		setTestDataDir(t)
		p := newPromptRunForTest(t, agentID, "", nil)
		assert.Nil(t, p.loadChatMedia())
	})

	t.Run("task session", func(t *testing.T) {
		setTestDataDir(t)
		require.NoError(t, store.AppendJSONL(store.SessionPath(agentID, "task-sess"), map[string]any{"type": string(domain.SessionTypeTask)}))
		require.NoError(t, store.AppendJSONL(store.SessionPath(agentID, "task-sess"), domain.Message{ID: "m1", Role: domain.MessageRoleUser, MediaURLs: []string{"data:image/png;base64,AAAA"}}))
		p := newPromptRunForTest(t, agentID, "task-sess", nil)
		assert.Nil(t, p.loadChatMedia(), "task sessions never replay chat images")
	})

	t.Run("unreadable session", func(t *testing.T) {
		setTestDataDir(t)
		// A line longer than the reader's 16 MiB limit fails the read.
		path := store.SessionPath(agentID, "huge-sess")
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
		require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("x", 17<<20)), 0o600))
		p := newPromptRunForTest(t, agentID, "huge-sess", nil)
		assert.Nil(t, p.loadChatMedia())
	})

	t.Run("unpersisted prompt sees every image", func(t *testing.T) {
		setTestDataDir(t)
		p := newPromptRunForTest(t, agentID, "chat-sess", nil)
		p.r.appendSessionMessage(context.Background(), "chat-sess", sessionMessage{role: domain.MessageRoleUser, content: "one", mediaURLs: []string{"data:image/png;base64,AAAA"}})
		p.r.appendSessionMessage(context.Background(), "chat-sess", sessionMessage{role: domain.MessageRoleAssistant, content: "ok", mediaURLs: []string{"data:image/png;base64,ZZZZ"}})
		p.r.appendSessionMessage(context.Background(), "chat-sess", sessionMessage{role: domain.MessageRoleUser, content: "two", mediaURLs: []string{"data:image/png;base64,BBBB"}})
		assert.Equal(t, []string{"data:image/png;base64,AAAA", "data:image/png;base64,BBBB"}, p.loadChatMedia())
	})

	t.Run("prompt missing from the session", func(t *testing.T) {
		setTestDataDir(t)
		p := newPromptRunForTest(t, agentID, "gone-sess", nil)
		p.r.appendSessionMessage(context.Background(), "gone-sess", sessionMessage{role: domain.MessageRoleUser, content: "one", mediaURLs: []string{"data:image/png;base64,AAAA"}})
		p.promptMsgID = "msg_not_here"
		assert.Nil(t, p.loadChatMedia())
	})
}

func TestPromptRun_SetupCheckpointWriteFailureReleasesClaim(t *testing.T) {
	setTestDataDir(t)
	const agentID = "agent_cp_fail"
	// A file where the checkpoint directory belongs makes the write fail.
	dir := store.CheckpointDir(agentID)
	require.NoError(t, os.MkdirAll(filepath.Dir(dir), 0o700))
	require.NoError(t, os.WriteFile(dir, []byte("not a dir"), 0o600))
	p := newPromptRunForTest(t, agentID, "cp-sess", nil)
	p.promptMsgID = "msg_cp"

	p.setupCheckpoint()

	assert.Empty(t, p.checkpointPath)
	assert.False(t, p.r.ownsCheckpoint(store.CheckpointPath(agentID, "msg_cp")), "a checkpoint that was not written is not left claimed")
}

func TestPromptRun_FinishCheckpointDeleteFailureIsNotFatal(t *testing.T) {
	setTestDataDir(t)
	p := newPromptRunForTest(t, "agent_cp_delete", "s", nil)
	// A non-empty directory cannot be removed as a checkpoint file.
	p.checkpointPath = filepath.Join(t.TempDir(), "cp.json")
	require.NoError(t, os.MkdirAll(filepath.Join(p.checkpointPath, "child"), 0o700))
	p.serverStopped = make(chan struct{})

	p.finishCheckpoint()

	_, err := os.Stat(p.checkpointPath)
	assert.NoError(t, err)
}

func TestPromptRun_EmitReportsStopOnce(t *testing.T) {
	var events []StreamEvent
	p := newPromptRunForTest(t, "agent_stop_once", "s", &events)
	p.serverStopped = make(chan struct{})
	close(p.serverStopped)

	p.emitCanceled()
	p.emitCanceled()
	p.emit(StreamEvent{Type: StreamEventStop})

	require.Len(t, events, 1)
	assert.Equal(t, StreamEventStop, events[0].Type)
	assert.True(t, events[0].Interrupted, "a stop caused by the server is marked interrupted")
	assert.Equal(t, "agent_stop_once", events[0].AgentID)
}

func TestPromptRun_ChannelReplyTargetWithoutIDs(t *testing.T) {
	setTestDataDir(t)
	p := newPromptRunForTest(t, "agent_reply_target", "", nil)
	assert.Nil(t, p.channelReplyTarget(), "no session, no target")

	p.sessionID = "reply-sess"
	assert.Nil(t, p.channelReplyTarget(), "no reply_to and no prompt message, no target")
}

func TestPromptRun_DeliverAssistantErrorIgnoresNil(t *testing.T) {
	setTestDataDir(t)
	var delivered []string
	RegisterSessionDelivery("agent_nil_err", "nil-sess", "signal", "+1", func(text string, _ *domain.Message) { delivered = append(delivered, text) })
	t.Cleanup(func() { ClearSessionDelivery("agent_nil_err", "nil-sess") })
	p := newPromptRunForTest(t, "agent_nil_err", "nil-sess", nil)

	p.deliverAssistantError(nil)
	assert.Empty(t, delivered)

	p.deliverAssistantError(errors.New("boom"))
	assert.Equal(t, []string{"Error: boom"}, delivered)
}

func TestPromptRun_ToolLoopStopsWhenCanceledBeforeARound(t *testing.T) {
	setTestDataDir(t)
	var events []StreamEvent
	p := newPromptRunForTest(t, "agent_loop_cancel", "loop-sess", &events)
	prov := &captureProvider{}
	p.provider = prov
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	p.ctx = ctx

	p.runToolLoop("hi", nil, false)

	assert.Empty(t, prov.requests, "a canceled turn asks the model nothing")
	require.Len(t, events, 1)
	assert.Equal(t, StreamEventStop, events[0].Type)
}

func TestResumableConversationID(t *testing.T) {
	setTestDataDir(t)
	const agentID = "agent_conv_id"
	write := func(sessionID string, lastUsed time.Time) string {
		t.Helper()
		require.NoError(t, updateSessionMeta(agentID, sessionID, func(meta *store.SessionMeta) {
			meta.Conversation = &store.ConversationMeta{ID: "resp-" + sessionID, LastUsedAt: lastUsed}
		}))
		return store.SessionMetaPath(agentID, sessionID)
	}

	assert.Equal(t, "resp-fresh", resumableConversationID(write("fresh", time.Now().Add(-time.Hour))))
	assert.Empty(t, resumableConversationID(write("stale", time.Now().Add(-7*time.Hour))), "a conversation idle six hours is not resumed")
	assert.Empty(t, resumableConversationID(store.SessionMetaPath(agentID, "missing")))
}

func TestAgentRunner_RetryableStreamErrorFallsBackAndDrainsStream(t *testing.T) {
	setTestDataDir(t)
	primary := &sequenceProvider{responses: [][]llm.Event{{
		{Type: llm.EventTypeText, Text: "partial "},
		{Type: llm.EventTypeError, Error: errors.New("429 too many requests")},
		{Type: llm.EventTypeText, Text: "after the error"},
	}}}
	fallback := &sequenceProvider{responses: [][]llm.Event{{
		{Type: llm.EventTypeUsage, Usage: nil},
		{Type: llm.EventTypeUsage, Usage: &llm.Usage{InputTokens: 10, OutputTokens: 4, CacheReadTokens: 2, CacheWriteTokens: 1}},
		{Type: llm.EventTypeText, Text: "fallback answer"},
	}}}
	runner := NewAgentRunner(&domain.Agent{ID: "agent_fb_drain", Name: "fbdrain", Model: "test/primary", Fallbacks: []string{"test/fallback"}}, &config.AgentConfig{Name: "fbdrain"}, nil, nil)
	runner.factory = modelFactory{"test/primary": primary, "test/fallback": fallback}

	got := runTurn(WithSessionID(context.Background(), "fb-sess"), t, runner, "hi", nil, noHistory(), nil)

	assert.Equal(t, StreamEventDone, got.terminal)
	assert.Equal(t, "partial fallback answer", got.text, "events after the retryable error are drained, not shown")
	assert.Equal(t, 1, primary.callCount())
	assert.Equal(t, 1, fallback.callCount())

	records, err := store.ReadJSONL[domain.UsageRecord](store.UsagePath())
	require.NoError(t, err)
	require.Len(t, records, 1)
	assert.Equal(t, 10, records[0].InputTokens)
	assert.Equal(t, 4, records[0].OutputTokens)
	assert.Equal(t, 2, records[0].CacheReadTokens)
	assert.Equal(t, 1, records[0].CacheWriteTokens)
	assert.True(t, records[0].HasThrottle, "the throttled first attempt is recorded")
}

func TestPromptRun_HandleProviderErrorCanceled(t *testing.T) {
	var events []StreamEvent
	p := newPromptRunForTest(t, "agent_err_cancel", "s", &events)

	assert.Equal(t, roundStop, p.handleProviderError(context.Canceled, true))

	require.Len(t, events, 1)
	assert.Equal(t, StreamEventStop, events[0].Type)
	assert.False(t, p.usage.HasError, "a cancellation is not a provider failure")
}

func TestPromptRun_MarkResponded(t *testing.T) {
	setTestDataDir(t)
	const agentID = "agent_mark"

	p := newPromptRunForTest(t, agentID, "no-prompt", nil)
	p.markResponded("msg_reply")
	_, err := os.Stat(store.SessionPath(agentID, "no-prompt"))
	assert.True(t, os.IsNotExist(err), "nothing is marked without a prompt message")

	// A directory where the session file belongs makes the marker write fail.
	require.NoError(t, os.MkdirAll(store.SessionPath(agentID, "broken"), 0o700))
	p = newPromptRunForTest(t, agentID, "broken", nil)
	p.promptMsgID = "msg_prompt"
	p.markResponded("")
	assert.False(t, HasMessageResponse(agentID, "broken", "msg_prompt"))
}
