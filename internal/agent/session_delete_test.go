package agent

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/cliagent"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

func TestDelete_LateWritesDoNotRecreateTheSession(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	sess, err := sm.GetOrCreateNamed("bot", "notes")
	require.NoError(t, err)
	runner := newTestRunner(newTestManager(t), "bot", "bot", nil)
	require.NoError(t, sm.Delete("bot", sess.ID))

	// What a run that finishes after the deletion writes.
	assert.ErrorContains(t, AppendMessageToSession("bot", sess.ID, domain.MessageRoleAssistant, "done"), "was deleted")
	assert.ErrorContains(t, MarkMessageResponded("bot", sess.ID, "msg_1", "msg_2"), "was deleted")
	runner.saveCLISessionID(sess.ID, cliagent.Backend("claude"), "cli-1")
	(&promptRun{r: runner, sessionID: sess.ID, lastResponseID: "resp-1"}).saveResponseID()
	assert.NoFileExists(t, store.SessionPath("bot", sess.ID))
	assert.NoFileExists(t, store.SessionMetaPath("bot", sess.ID))

	// Creating the session again makes it writable.
	_, err = sm.GetOrCreateNamed("bot", "notes")
	require.NoError(t, err)
	require.NoError(t, AppendMessageToSession("bot", sess.ID, domain.MessageRoleUser, "hello again"))
	assert.FileExists(t, store.SessionMetaPath("bot", sess.ID))
}

func TestDelete_RefusedForMainLeavesItsRunAlone(t *testing.T) {
	setTestDataDir(t)
	sm := NewSessionManager()
	_, err := sm.GetOrCreate("bot")
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer trackSessionRun("bot", "main", cancel)()

	assert.ErrorContains(t, sm.Delete("bot", "main"), "cannot be deleted")
	assert.True(t, IsSessionProcessing("bot", "main"))
	assert.NoError(t, ctx.Err())
}
