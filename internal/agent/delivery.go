package agent

import (
	"strings"
	"sync"

	"github.com/lsegal/aviary/internal/domain"
)

// deliveryRegistry maps agent-scoped session runtime keys → (channelKey → send fn) for per-session
// outbound channel delivery. It is keyed by both session ID and channel
// identity so that repeated messages from the same channel update the fn
// in place rather than accumulating duplicates.
var deliveryRegistry = struct {
	mu   sync.RWMutex
	fns  map[string]map[string]SessionDelivery            // sessionRuntimeKey → (chType:chID → text fn)
	mfns map[string]map[string]func(caption, path string) // sessionRuntimeKey → (chType:chID → media fn)
}{
	fns:  make(map[string]map[string]SessionDelivery),
	mfns: make(map[string]map[string]func(string, string)),
}

// SessionDelivery sends text to a session's channel. replyTo is the session
// message the text answers, which the channel shows as a native reply when
// it has a channel message ID and the channel supports replies; it is nil
// for text that answers no message.
type SessionDelivery func(text string, replyTo *domain.Message)

// RegisterSessionDelivery registers fn as the delivery function for
// channelType/channelID on the given session. A second call with the same
// session+channel overwrites the previous entry (idempotent).
func RegisterSessionDelivery(agentID, sessionID, channelType, channelID string, fn SessionDelivery) {
	key := channelType + ":" + channelID
	sessionKey := SessionRuntimeKey(agentID, sessionID)
	deliveryRegistry.mu.Lock()
	defer deliveryRegistry.mu.Unlock()
	if deliveryRegistry.fns[sessionKey] == nil {
		deliveryRegistry.fns[sessionKey] = make(map[string]SessionDelivery)
	}
	deliveryRegistry.fns[sessionKey][key] = fn
}

// RegisterSessionMediaDelivery registers a media delivery function for
// channelType/channelID on the given session. fn receives (caption, filePath).
func RegisterSessionMediaDelivery(agentID, sessionID, channelType, channelID string, fn func(caption, path string)) {
	key := channelType + ":" + channelID
	sessionKey := SessionRuntimeKey(agentID, sessionID)
	deliveryRegistry.mu.Lock()
	defer deliveryRegistry.mu.Unlock()
	if deliveryRegistry.mfns[sessionKey] == nil {
		deliveryRegistry.mfns[sessionKey] = make(map[string]func(string, string))
	}
	deliveryRegistry.mfns[sessionKey][key] = fn
}

// HasSessionMediaDelivery reports whether the session has any registered media
// delivery functions.
func HasSessionMediaDelivery(agentID, sessionID string) bool {
	deliveryRegistry.mu.RLock()
	defer deliveryRegistry.mu.RUnlock()
	return len(deliveryRegistry.mfns[SessionRuntimeKey(agentID, sessionID)]) > 0
}

// ShouldDeliverReply reports whether text should be forwarded to any external
// delivery target. Empty replies and the explicit NO_REPLY sentinel are
// suppressed.
func ShouldDeliverReply(text string) bool {
	trimmed := strings.TrimSpace(text)
	return trimmed != "" && trimmed != "NO_REPLY"
}

// deliverToSession calls all registered delivery functions for the session,
// forwarding text to each associated channel. It is called by the runner
// before emitting StreamEventDone so every code path (web UI, MCP, scheduled
// tasks) routes completed responses back to any configured channels.
func deliverToSession(agentID, sessionID, text string) {
	deliverReplyToSession(agentID, sessionID, text, nil)
}

// deliverReplyToSession is deliverToSession for text that answers replyTo,
// so channels can send it as a native reply to that message.
func deliverReplyToSession(agentID, sessionID, text string, replyTo *domain.Message) {
	if !ShouldDeliverReply(text) {
		return
	}
	deliveryRegistry.mu.RLock()
	registered := deliveryRegistry.fns[SessionRuntimeKey(agentID, sessionID)]
	fns := make([]SessionDelivery, 0, len(registered))
	for _, fn := range registered {
		fns = append(fns, fn)
	}
	deliveryRegistry.mu.RUnlock()
	for _, fn := range fns {
		fn(text, replyTo)
	}
}

// DeliverMediaToSession calls all registered media delivery functions for
// the session, forwarding the file to each associated channel.
func DeliverMediaToSession(agentID, sessionID, caption, filePath string) {
	if filePath == "" {
		return
	}
	deliveryRegistry.mu.RLock()
	registered := deliveryRegistry.mfns[SessionRuntimeKey(agentID, sessionID)]
	fns := make([]func(string, string), 0, len(registered))
	for _, fn := range registered {
		fns = append(fns, fn)
	}
	deliveryRegistry.mu.RUnlock()
	for _, fn := range fns {
		fn(caption, filePath)
	}
}

// ClearSessionDelivery drops every text and media delivery function
// registered for the session, so its replies stay in Aviary until a new one
// is registered.
func ClearSessionDelivery(agentID, sessionID string) {
	sessionKey := SessionRuntimeKey(agentID, sessionID)
	deliveryRegistry.mu.Lock()
	defer deliveryRegistry.mu.Unlock()
	delete(deliveryRegistry.fns, sessionKey)
	delete(deliveryRegistry.mfns, sessionKey)
}

// skippedReplies maps a running job's ID to the reason it chose not to reply.
var skippedReplies = struct {
	mu      sync.Mutex
	reasons map[string]string
}{reasons: make(map[string]string)}

// SkipReply records that the task or workflow run jobID chose not to reply,
// so its output is not delivered anywhere; reason is shown in its run log.
func SkipReply(jobID, reason string) {
	skippedReplies.mu.Lock()
	defer skippedReplies.mu.Unlock()
	skippedReplies.reasons[jobID] = strings.TrimSpace(reason)
}

// TakeSkippedReply reports whether jobID chose not to reply, with its reason,
// and forgets the choice.
func TakeSkippedReply(jobID string) (reason string, skipped bool) {
	skippedReplies.mu.Lock()
	defer skippedReplies.mu.Unlock()
	reason, skipped = skippedReplies.reasons[jobID]
	delete(skippedReplies.reasons, jobID)
	return reason, skipped
}
