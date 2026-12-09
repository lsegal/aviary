package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/lsegal/aviary/internal/domain"
)

func TestHasSessionMediaDeliveryTracksRegistration(t *testing.T) {
	const agentID, sessionID = "delivery-media-agent", "delivery-media-sess"
	t.Cleanup(func() { ClearSessionDelivery(agentID, sessionID) })

	assert.False(t, HasSessionMediaDelivery(agentID, sessionID), "no media delivery before registration")

	RegisterSessionDelivery(agentID, sessionID, "signal", "+1", func(string, *domain.Message) { /* text only */ })
	assert.False(t, HasSessionMediaDelivery(agentID, sessionID), "text delivery does not count as media delivery")

	RegisterSessionMediaDelivery(agentID, sessionID, "signal", "+1", func(string, string) { /* registered only */ })
	assert.True(t, HasSessionMediaDelivery(agentID, sessionID))
	assert.False(t, HasSessionMediaDelivery(agentID, "other-sess"), "registration is scoped to the session")
	assert.False(t, HasSessionMediaDelivery("other-agent", sessionID), "registration is scoped to the agent")

	ClearSessionDelivery(agentID, sessionID)
	assert.False(t, HasSessionMediaDelivery(agentID, sessionID), "clearing removes media delivery")
}

func TestSkipReplyRoundTrip(t *testing.T) {
	SkipReply("delivery-job-1", "  nothing new to report \n")

	reason, skipped := TakeSkippedReply("delivery-job-1")
	assert.True(t, skipped)
	assert.Equal(t, "nothing new to report", reason, "reason is trimmed")

	reason, skipped = TakeSkippedReply("delivery-job-1")
	assert.False(t, skipped, "a second take reports not skipped")
	assert.Empty(t, reason)

	reason, skipped = TakeSkippedReply("delivery-job-unknown")
	assert.False(t, skipped, "an unknown job reports not skipped")
	assert.Empty(t, reason)
}

func TestSkipReplyKeepsJobsSeparateAndAllowsEmptyReason(t *testing.T) {
	SkipReply("delivery-job-a", "reason a")
	SkipReply("delivery-job-b", "   ")

	reason, skipped := TakeSkippedReply("delivery-job-b")
	assert.True(t, skipped, "an empty reason still records the skip")
	assert.Empty(t, reason)

	reason, skipped = TakeSkippedReply("delivery-job-a")
	assert.True(t, skipped)
	assert.Equal(t, "reason a", reason)
}
