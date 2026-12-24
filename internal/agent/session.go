package agent

import (
	"cmp"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/store"
)

var idCounter atomic.Uint64

// sessionRecord is the JSON shape written as the first line of a session JSONL
// file. It intentionally omits AgentID because the agent is already encoded in
// the file path (agents/<agentID>/sessions/<sessionID>.jsonl).
type sessionRecord struct {
	ID        string             `json:"id,omitempty"`
	Name      string             `json:"name,omitempty"`
	TaskID    string             `json:"task_id,omitempty"`
	Type      domain.SessionType `json:"type,omitempty"`
	CreatedAt time.Time          `json:"created_at"`
	UpdatedAt time.Time          `json:"updated_at"`
}

func toSessionRecord(s *domain.Session) sessionRecord {
	return sessionRecord{
		ID:        s.ID,
		Name:      s.Name,
		TaskID:    s.TaskID,
		Type:      s.Type,
		CreatedAt: s.CreatedAt,
		UpdatedAt: s.UpdatedAt,
	}
}

// SessionManager creates and persists agent sessions.
type SessionManager struct{}

// NewSessionManager creates a SessionManager.
func NewSessionManager() *SessionManager { return &SessionManager{} }

// Create creates a new session for the given agent and persists it.
func (m *SessionManager) Create(agentID string) (*domain.Session, error) {
	id := newID("sess")
	sess := &domain.Session{
		ID:        id,
		AgentID:   agentID,
		Name:      id,
		Type:      domain.SessionTypeUser,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	path := store.SessionPath(agentID, id)
	if err := store.AppendJSONL(path, toSessionRecord(sess)); err != nil {
		return nil, fmt.Errorf("creating session: %w", err)
	}
	return sess, nil
}

// CreateWithName creates a new unique session with the given display name.
// Unlike GetOrCreateNamed, this always creates a fresh session (no dedup).
func (m *SessionManager) CreateWithName(agentID, name string) (*domain.Session, error) {
	id := newID("sess")
	sess := &domain.Session{
		ID:        id,
		AgentID:   agentID,
		Name:      name,
		Type:      domain.SessionTypeUser,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := store.AppendJSONL(store.SessionPath(agentID, id), toSessionRecord(sess)); err != nil {
		return nil, fmt.Errorf("creating session %q: %w", name, err)
	}
	return sess, nil
}

// GetOrCreate returns the agent's main session, creating it if it doesn't exist.
func (m *SessionManager) GetOrCreate(agentID string) (*domain.Session, error) {
	return m.GetOrCreateNamed(agentID, "main")
}

// GetOrCreateNamed returns the named session for an agent, creating it if needed.
// The session type is inferred from the name: "main" → main, names containing
// ":" → channel, anything else → user.
func (m *SessionManager) GetOrCreateNamed(agentID, name string) (*domain.Session, error) {
	return m.GetOrCreateNamedTyped(agentID, name, sessionTypeFor(agentID, name))
}

// GetOrCreateNamedTyped is like GetOrCreateNamed but uses the provided session
// type when creating a new session instead of inferring it from the name.
func (m *SessionManager) GetOrCreateNamedTyped(agentID, name string, typ domain.SessionType) (*domain.Session, error) {
	if name == "" {
		name = "main"
	}
	id := name

	if store.FindSessionPath(agentID, id) != "" {
		return m.Load(agentID, id)
	}

	path := store.SessionPath(agentID, id)
	sess := &domain.Session{
		ID:        id,
		AgentID:   agentID,
		Name:      name,
		Type:      typ,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	if err := store.AppendJSONL(path, toSessionRecord(sess)); err != nil {
		return nil, fmt.Errorf("creating session %q: %w", name, err)
	}
	return sess, nil
}

// Load reads agentID's session sessionID from disk. A session file that
// starts with a message instead of its header, as happens when messages land
// after the session file was removed, is repaired by writing the header back,
// so the session keeps resolving to its agent.
func (m *SessionManager) Load(agentID, sessionID string) (*domain.Session, error) {
	p := store.FindSessionPath(agentID, sessionID)
	if p == "" {
		return nil, fmt.Errorf("session %q not found for agent %q", sessionID, agentID)
	}
	lines, err := store.ReadJSONL[map[string]any](p)
	if err != nil {
		return nil, fmt.Errorf("reading session %q: %w", sessionID, err)
	}
	header := sessionHeader(lines)
	if header == nil {
		header = newSessionHeader(agentID, sessionID, firstRecordAt(lines))
		if err := store.RewriteJSONL(p, append([]map[string]any{header}, lines...)); err != nil {
			return nil, fmt.Errorf("session %q is missing its header and repairing it failed (%w); clear the session to start it fresh", sessionID, err)
		}
		slog.Warn("agent: repaired session missing its header", "agent", agentID, "session", sessionID)
	}
	return sessionFromHeader(agentID, sessionID, header), nil
}

// newSessionHeader is the header record for agentID's session sessionID,
// created at created or now when created is zero.
func newSessionHeader(agentID, sessionID string, created time.Time) map[string]any {
	if created.IsZero() {
		created = time.Now()
	}
	at := created.Format(time.RFC3339Nano)
	return map[string]any{
		"id":         sessionID,
		"name":       sessionID,
		"type":       string(sessionTypeFor(agentID, sessionID)),
		"created_at": at,
		"updated_at": at,
	}
}

// sessionFromHeader builds agentID's session sessionID from its header record.
func sessionFromHeader(agentID, sessionID string, header map[string]any) *domain.Session {
	sess := &domain.Session{ID: sessionID, AgentID: agentID, Name: sessionID}
	if s, _ := header["id"].(string); strings.TrimSpace(s) != "" {
		sess.ID = strings.TrimSpace(s)
	}
	if s, _ := header["name"].(string); strings.TrimSpace(s) != "" {
		sess.Name = strings.TrimSpace(s)
	}
	if s, _ := header["type"].(string); s != "" {
		sess.Type = domain.SessionType(s)
	}
	if sess.Type == "" {
		sess.Type = sessionTypeFor(agentID, sess.Name)
	}
	if s, _ := header["created_at"].(string); s != "" {
		sess.CreatedAt, _ = time.Parse(time.RFC3339Nano, s)
	}
	if s, _ := header["updated_at"].(string); s != "" {
		sess.UpdatedAt, _ = time.Parse(time.RFC3339Nano, s)
	}
	if sess.CreatedAt.IsZero() {
		sess.CreatedAt = time.Now()
	}
	if sess.UpdatedAt.IsZero() {
		sess.UpdatedAt = sess.CreatedAt
	}
	return sess
}

// sessionTypeFor is the type of agentID's session named name: the Code Loop
// prompt chat is hidden, and every other name is inferred.
func sessionTypeFor(agentID, name string) domain.SessionType {
	if agentID == config.ProjectsAgentName && name == config.ProjectsChatSession {
		return domain.SessionTypeHidden
	}
	return inferSessionType(name)
}

// inferSessionType guesses the session type from the session name.
func inferSessionType(name string) domain.SessionType {
	if name == "main" {
		return domain.SessionTypeMain
	}
	if strings.Contains(name, ":") {
		return domain.SessionTypeChannel
	}
	return domain.SessionTypeUser
}

// List returns all sessions for agentID with "main" first, then by creation
// time, breaking ties by name.
func (m *SessionManager) List(agentID string) ([]*domain.Session, error) {
	sessDir := filepath.Join(store.AgentDir(agentID), "sessions")
	entries, err := os.ReadDir(sessDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("listing sessions: %w", err)
	}
	var sessions []*domain.Session
	seen := make(map[string]bool, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".jsonl") {
			continue
		}
		path := filepath.Join(sessDir, e.Name())
		seen[path] = true
		if s := cachedListedSession(agentID, path, e); s != nil {
			sessions = append(sessions, s)
		}
	}
	sessionListCache.prune(sessDir, seen)

	sort.Slice(sessions, func(i, j int) bool {
		if sessions[i].Name == "main" {
			return true
		}
		if sessions[j].Name == "main" {
			return false
		}
		if !sessions[i].CreatedAt.Equal(sessions[j].CreatedAt) {
			return sessions[i].CreatedAt.Before(sessions[j].CreatedAt)
		}
		return sessions[i].Name < sessions[j].Name
	})
	return sessions, nil
}

// sessionListCache holds the sessions List parsed, keyed by file path and
// checked against the file's size and modification time, so listing an
// agent's chats does not reread and parse every message of every session
// file on each call. Session files only grow by appends or are rewritten,
// both of which change the size or modification time.
var sessionListCache = &listedSessionCache{entries: map[string]listedSessionEntry{}}

type listedSessionCache struct {
	mu      sync.Mutex
	entries map[string]listedSessionEntry
}

type listedSessionEntry struct {
	size    int64
	modTime time.Time
	session *domain.Session // nil when the file lists no session
	// lastMessageAt is the time of the file's last message, which the
	// session's metadata file can override with a later one.
	lastMessageAt *time.Time
}

func (c *listedSessionCache) get(path string, size int64, modTime time.Time) (listedSessionEntry, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[path]
	if !ok || e.size != size || !e.modTime.Equal(modTime) {
		return listedSessionEntry{}, false
	}
	return e, true
}

func (c *listedSessionCache) put(path string, e listedSessionEntry) {
	c.mu.Lock()
	c.entries[path] = e
	c.mu.Unlock()
}

// prune drops the cached sessions of dir whose files are no longer listed.
func (c *listedSessionCache) prune(dir string, seen map[string]bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for path := range c.entries {
		if filepath.Dir(path) == dir && !seen[path] {
			delete(c.entries, path)
		}
	}
}

// cachedListedSession returns the session stored at path for List, parsing
// the file only when it changed since List last read it. The session's
// title and last message time from its metadata file are read on every call.
func cachedListedSession(agentID, path string, e os.DirEntry) *domain.Session {
	info, err := e.Info()
	if err != nil {
		return nil
	}
	entry, ok := sessionListCache.get(path, info.Size(), info.ModTime())
	if !ok {
		entry = listedSessionEntry{size: info.Size(), modTime: info.ModTime()}
		entry.session, entry.lastMessageAt = parseListedSession(agentID, path)
		sessionListCache.put(path, entry)
	}
	if entry.session == nil {
		return nil
	}
	sess := *entry.session
	meta, _ := store.ReadSessionMeta(store.SessionMetaPath(agentID, sess.ID))
	sess.Title = meta.Title
	sess.LastMessageAt = latest(meta.LastMessageAt, entry.lastMessageAt)
	return &sess
}

// parseListedSession parses the session file at path for List, returning the
// session without its metadata fields and the time of its last message.
func parseListedSession(agentID, path string) (*domain.Session, *time.Time) {
	lines, err := store.ReadJSONL[map[string]any](path)
	if err != nil || len(lines) == 0 {
		return nil, nil
	}
	// A file whose first record is not a header (no created_at) still
	// holds messages, for example when a message was appended before the
	// header was written. List it with its ID from the file name and its
	// first message time as created_at.
	header, records := lines[0], lines[1:]
	if _, ok := header["created_at"]; !ok {
		header, records = map[string]any{}, lines
	}
	created := headerTime(header, "created_at")
	if created.IsZero() {
		created = firstRecordAt(records)
	}
	if created.IsZero() {
		return nil, nil
	}
	fname := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	name := cmp.Or(headerTrimmed(header, "name"), fname)
	id := cmp.Or(headerTrimmed(header, "id"), fname)
	sessType, _ := header["type"].(string)
	if sessType == "" {
		sessType = string(sessionTypeFor(agentID, name))
	}
	return &domain.Session{
		ID:        id,
		AgentID:   agentID,
		Name:      name,
		Type:      domain.SessionType(sessType),
		CreatedAt: created,
		UpdatedAt: headerTime(header, "updated_at"),
	}, lastMessageAt(records)
}

// headerTime parses the RFC 3339 time at key in a session header, or returns
// the zero time when it is missing or malformed.
func headerTime(header map[string]any, key string) time.Time {
	s, _ := header[key].(string)
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}
	}
	return t
}

// headerTrimmed returns the trimmed string at key in a session header, or ""
// when it is missing or not a string.
func headerTrimmed(header map[string]any, key string) string {
	s, _ := header[key].(string)
	return strings.TrimSpace(s)
}

// sessionHeader returns the session's header record, or nil when its file
// starts with a message instead.
func sessionHeader(lines []map[string]any) map[string]any {
	if len(lines) == 0 {
		return nil
	}
	if _, ok := lines[0]["created_at"]; !ok {
		return nil
	}
	return lines[0]
}

// sessionAt reads the identity of the session stored at path.
func sessionAt(agentID, sessionID, path string) (*domain.Session, []map[string]any, error) {
	lines, err := store.ReadJSONL[map[string]any](path)
	if err != nil {
		return nil, nil, fmt.Errorf("reading session %q: %w", sessionID, err)
	}
	sess := &domain.Session{ID: sessionID, AgentID: agentID, Name: strings.TrimSuffix(filepath.Base(path), ".jsonl")}
	if header := sessionHeader(lines); header != nil {
		if s, _ := header["name"].(string); strings.TrimSpace(s) != "" {
			sess.Name = strings.TrimSpace(s)
		}
		if s, _ := header["type"].(string); s != "" {
			sess.Type = domain.SessionType(s)
		}
	}
	if sess.Type == "" {
		sess.Type = sessionTypeFor(agentID, sess.Name)
	}
	return sess, lines, nil
}

// Delete stops the session's active runs and removes its files.
// It returns an error if the session cannot be found or deleted, or is a
// permanent session such as Main Chat, which can only be cleared.
func (m *SessionManager) Delete(agentID, sessionID string) error {
	return m.remove(agentID, sessionID, true)
}

// remove deletes the session's files. tombstone records the deletion for
// Usage; a session moved to a new ID is not deleted, so it records none.
func (m *SessionManager) remove(agentID, sessionID string, tombstone bool) error {
	p := store.FindSessionPath(agentID, sessionID)
	if p == "" {
		return fmt.Errorf("session %q not found", sessionID)
	}
	sess, _, err := sessionAt(agentID, sessionID, p)
	if err != nil {
		return err
	}
	if !sess.Deletable() {
		return fmt.Errorf("session %q cannot be deleted; clear it instead", sessionID)
	}
	if tombstone {
		StopSession(agentID, sessionID)
	}
	if err := removeSessionFiles(agentID, sess, p, tombstone); err != nil {
		return err
	}
	notifySessionRemoved(agentID, sessionID)
	return nil
}

// removeSessionFiles deletes the session file at p and its sidecars, holding
// off writes by runs that are still ending.
func removeSessionFiles(agentID string, sess *domain.Session, p string, tombstone bool) error {
	sessionFilesMu.Lock()
	defer sessionFilesMu.Unlock()
	sessionID := sess.ID
	name := SessionDisplayName(sess, SessionTitle(agentID, sessionID))
	if err := os.Remove(p); err != nil {
		return fmt.Errorf("deleting session %q: %w", sessionID, err)
	}
	if tombstone {
		deletedSessions[p] = struct{}{}
		recordSessionDeleted(agentID, sessionID, name)
	}
	for _, sidecar := range []string{store.SessionMetaPath(agentID, sessionID), store.SessionChannelsPath(agentID, sessionID)} {
		if err := os.Remove(sidecar); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("deleting session %q: %w", sessionID, err)
		}
	}
	return nil
}

// Clear removes every message from the session and keeps the session itself:
// its ID, name, type, display title, and channel bindings stay, so anything
// that points at it keeps working. The model's stored conversation and CLI
// session are dropped too, so the next prompt starts fresh.
func (m *SessionManager) Clear(agentID, sessionID string) error {
	p := store.FindSessionPath(agentID, sessionID)
	if p == "" {
		return fmt.Errorf("session %q not found", sessionID)
	}
	sess, lines, err := sessionAt(agentID, sessionID, p)
	if err != nil {
		return err
	}
	header := sessionHeader(lines)
	if header == nil {
		created := firstRecordAt(lines)
		if created.IsZero() {
			created = time.Now()
		}
		header = map[string]any{"id": sessionID, "name": sess.Name, "type": sess.Type, "created_at": created}
	}
	header["updated_at"] = time.Now()
	if err := store.RewriteJSONL(p, []map[string]any{header}); err != nil {
		return fmt.Errorf("clearing session %q: %w", sessionID, err)
	}
	err = store.UpdateSessionMeta(store.SessionMetaPath(agentID, sessionID), func(meta *store.SessionMeta) {
		meta.Conversation = nil
		meta.CLI = nil
		meta.LastMessageAt = nil
	})
	if err != nil {
		return fmt.Errorf("clearing session %q: %w", sessionID, err)
	}
	notifySessionMessage(agentID, sessionID, "")
	return nil
}

// Archive keeps a session and its messages as a regular chat under a new ID,
// detached from the channel it came from: it loses its channel delivery, and
// a later message on that channel starts a fresh session. title becomes its
// display title.
func (m *SessionManager) Archive(agentID, sessionID, title string) (*domain.Session, error) {
	id := newID("sess")
	return m.relocate(agentID, sessionID, id, id, domain.SessionTypeUser, title, false)
}

// Rekey moves a named session, its messages and its channel delivery to the
// new name, which is also its new ID, keeping its type and title. A channel
// whose ID changes moves its own session this way.
func (m *SessionManager) Rekey(agentID, sessionID, name string) (*domain.Session, error) {
	if store.FindSessionPath(agentID, name) != "" {
		return nil, fmt.Errorf("session %q already exists", name)
	}
	return m.relocate(agentID, sessionID, name, name, "", "", true)
}

// relocate rewrites a session under a new ID and name, optionally with a new
// type and title, and removes the old one. keepChannels carries its channel
// delivery sidecar over; otherwise the moved session has none.
func (m *SessionManager) relocate(agentID, sessionID, id, name string, typ domain.SessionType, title string, keepChannels bool) (*domain.Session, error) {
	p := store.FindSessionPath(agentID, sessionID)
	if p == "" {
		return nil, fmt.Errorf("session %q not found", sessionID)
	}
	lines, err := store.ReadJSONL[map[string]any](p)
	if err != nil {
		return nil, fmt.Errorf("moving session %q: %w", sessionID, err)
	}
	if err := store.RewriteJSONL(store.SessionPath(agentID, id), relocatedLines(lines, id, name, typ, time.Now())); err != nil {
		return nil, fmt.Errorf("moving session %q: %w", sessionID, err)
	}
	meta, _ := store.ReadSessionMeta(store.SessionMetaPath(agentID, sessionID))
	if title = strings.TrimSpace(title); title != "" {
		meta.Title = title
	}
	if err := store.UpdateSessionMeta(store.SessionMetaPath(agentID, id), func(next *store.SessionMeta) {
		*next = meta
	}); err != nil {
		return nil, fmt.Errorf("moving session %q: %w", sessionID, err)
	}
	if keepChannels {
		if err := moveSessionChannels(agentID, sessionID, id); err != nil {
			return nil, fmt.Errorf("moving session %q: %w", sessionID, err)
		}
	}
	if err := m.remove(agentID, sessionID, false); err != nil {
		return nil, err
	}
	ClearSessionDelivery(agentID, sessionID)
	notifySessionMessage(agentID, id, "")
	return m.find(agentID, id)
}

// relocatedLines returns a session's records under a header carrying the new
// id, name and, when set, type. A session without a header gets one created
// now.
func relocatedLines(lines []map[string]any, id, name string, typ domain.SessionType, now time.Time) []map[string]any {
	header := map[string]any{"created_at": now.Format(time.RFC3339Nano)}
	if h := sessionHeader(lines); h != nil {
		header, lines = h, lines[1:]
	}
	header["id"] = id
	header["name"] = name
	if typ != "" {
		header["type"] = string(typ)
	}
	header["updated_at"] = now.Format(time.RFC3339Nano)
	return append([]map[string]any{header}, lines...)
}

// moveSessionChannels carries a session's channel delivery sidecar over to
// the session id. A session without channels has nothing to move.
func moveSessionChannels(agentID, sessionID, id string) error {
	cfg, err := store.ReadSessionChannels(agentID, sessionID)
	if err != nil || len(cfg.Channels) == 0 {
		return nil
	}
	cfg.SessionID = id
	return store.WriteSessionChannels(cfg)
}

// find returns the agent's listed session with the given id.
func (m *SessionManager) find(agentID, id string) (*domain.Session, error) {
	sessions, err := m.List(agentID)
	if err != nil {
		return nil, err
	}
	for _, sess := range sessions {
		if sess.ID == id {
			return sess, nil
		}
	}
	return nil, fmt.Errorf("moved session %q not found", id)
}

// Rename sets the session's display title. The session keeps its name, which
// channels and the default "main" session look it up by.
func (m *SessionManager) Rename(agentID, sessionID, title string) error {
	title = strings.TrimSpace(title)
	if title == "" {
		return fmt.Errorf("session name is required")
	}
	if store.FindSessionPath(agentID, sessionID) == "" {
		return fmt.Errorf("session %q not found", sessionID)
	}
	err := updateSessionMeta(agentID, sessionID, func(meta *store.SessionMeta) {
		meta.Title = title
	})
	if err != nil {
		return fmt.Errorf("renaming session %q: %w", sessionID, err)
	}
	notifySessionMessage(agentID, sessionID, "")
	return nil
}

// SessionTitle returns the session's display title, or "" when it has none.
func SessionTitle(agentID, sessionID string) string {
	meta, err := store.ReadSessionMeta(store.SessionMetaPath(agentID, sessionID))
	if err != nil {
		return ""
	}
	return meta.Title
}

// lastMessageAt returns the newest user or assistant message time among a
// session's records, or nil when it has no such message.
func lastMessageAt(records []map[string]any) *time.Time {
	var last time.Time
	for _, rec := range records {
		role, _ := rec["role"].(string)
		if role != string(domain.MessageRoleUser) && role != string(domain.MessageRoleAssistant) {
			continue
		}
		s, _ := rec["timestamp"].(string)
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil && t.After(last) {
			last = t
		}
	}
	if last.IsZero() {
		return nil
	}
	return &last
}

// firstRecordAt returns the earliest non-zero timestamp among records, or the
// zero time when none carries one. Response markers carry a zero timestamp.
func firstRecordAt(records []map[string]any) time.Time {
	var first time.Time
	for _, rec := range records {
		s, _ := rec["timestamp"].(string)
		if t, err := time.Parse(time.RFC3339Nano, s); err == nil && !t.IsZero() && (first.IsZero() || t.Before(first)) {
			first = t
		}
	}
	return first
}

// latest returns the later of two optional times.
func latest(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.After(*a)) {
		return b
	}
	return a
}

// AppendMessageToSession appends a message to an existing session and fires
// the session-message observer so WebSocket clients are notified.
func AppendMessageToSession(agentID, sessionID string, role domain.MessageRole, content string) error {
	return AppendMessageToSessionWithSender(agentID, sessionID, role, content, nil)
}

// AppendMessageToSessionWithSender appends a message with structured sender
// metadata to an existing session and fires the session-message observer so
// WebSocket clients are notified.
func AppendMessageToSessionWithSender(agentID, sessionID string, role domain.MessageRole, content string, sender *domain.MessageSender) error {
	return appendSessionMessage(agentID, sessionID, domain.Message{
		ID:        newID("msg"),
		Role:      role,
		Sender:    sender,
		Content:   content,
		Timestamp: time.Now(),
	})
}

// appendSessionMessage persists msg to the session, records it as the
// session's last message when it is a user or assistant message, and fires the
// session-message observer.
func appendSessionMessage(agentID, sessionID string, msg domain.Message) error {
	if err := appendSessionRecord(agentID, sessionID, msg); err != nil {
		return err
	}
	if msg.Role == domain.MessageRoleUser || msg.Role == domain.MessageRoleAssistant {
		ts := msg.Timestamp
		err := updateSessionMeta(agentID, sessionID, func(meta *store.SessionMeta) {
			if meta.LastMessageAt == nil || ts.After(*meta.LastMessageAt) {
				meta.LastMessageAt = &ts
			}
		})
		if err != nil {
			slog.Warn("agent: failed to record last message time", "agent", agentID, "session", sessionID, "err", err)
		}
	}
	notifySessionMessage(agentID, sessionID, string(msg.Role))
	return nil
}

// AppendReplyToSession appends an assistant reply to a session and forwards it
// to any registered delivery targets for that session.
func AppendReplyToSession(agentID, sessionID, content string) error {
	if err := AppendMessageToSessionWithSender(agentID, sessionID, domain.MessageRoleAssistant, content, nil); err != nil {
		return err
	}
	deliverToSession(agentID, sessionID, content)
	return nil
}

// AppendMediaMessageToSession appends a message with optional text and media to
// an existing session and fires the session-message observer.
func AppendMediaMessageToSession(agentID, sessionID string, role domain.MessageRole, content string, mediaURLs []string) error {
	return AppendMediaMessageToSessionWithSender(agentID, sessionID, role, content, mediaURLs, nil)
}

// AppendMediaMessageToSessionWithSender appends a message with optional text,
// media, and structured sender metadata to an existing session.
func AppendMediaMessageToSessionWithSender(agentID, sessionID string, role domain.MessageRole, content string, mediaURLs []string, sender *domain.MessageSender) error {
	return appendSessionMessage(agentID, sessionID, domain.Message{
		ID:        newID("msg"),
		Role:      role,
		Sender:    sender,
		Content:   content,
		MediaURLs: mediaURLs,
		Timestamp: time.Now(),
	})
}

// AppendWorkflowMessageToSession records a channel message that workflows
// handled in place of the agent's chat reply, naming those workflows and
// their runs, at time at.
func AppendWorkflowMessageToSession(agentID, sessionID, content string, mediaURLs []string, sender *domain.MessageSender, workflows []domain.MessageWorkflow, at time.Time) error {
	return appendSessionMessage(agentID, sessionID, domain.Message{
		ID:        newID("msg"),
		Role:      domain.MessageRoleUser,
		Sender:    sender,
		Content:   content,
		MediaURLs: mediaURLs,
		Workflows: workflows,
		Timestamp: at,
	})
}

// newID generates a simple timestamped ID with a prefix.
func newID(prefix string) string {
	return fmt.Sprintf("%s_%d_%d", prefix, time.Now().UnixNano(), idCounter.Add(1))
}

// MarkMessageResponded appends a response marker to the session JSONL indicating
// that promptMsgID was successfully answered by responseMsgID. The marker has an
// empty Role so it is filtered from normal message listings, but the response_id
// is merged into the original message when listing or looking up by ID.
func MarkMessageResponded(agentID, sessionID, promptMsgID, responseMsgID string) error {
	marker := domain.Message{
		ID:         promptMsgID,
		ResponseID: responseMsgID,
	}
	return appendSessionRecord(agentID, sessionID, marker)
}

// sessionFilesMu keeps a session from being deleted between a write's check
// that it was not deleted and the write itself, which would recreate it. It
// also guards deletedSessions, the file paths of the sessions deleted since
// the process started.
var (
	sessionFilesMu  sync.RWMutex
	deletedSessions = map[string]struct{}{}
)

// withSessionFiles runs write while the session cannot be deleted. It fails
// when the session was deleted and not created again since, so a run that
// outlives its session does not bring it back.
func withSessionFiles(agentID, sessionID string, write func() error) error {
	sessionFilesMu.RLock()
	defer sessionFilesMu.RUnlock()
	if _, deleted := deletedSessions[store.SessionPath(agentID, sessionID)]; deleted && store.FindSessionPath(agentID, sessionID) == "" {
		return fmt.Errorf("session %q was deleted", sessionID)
	}
	return write()
}

// appendSessionRecord appends rec to the session file, writing the session's
// header first when the file does not exist, so a session file always starts
// with its header. It fails for a deleted session.
func appendSessionRecord(agentID, sessionID string, rec any) error {
	return withSessionFiles(agentID, sessionID, func() error {
		path := store.SessionPath(agentID, sessionID)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			if err := store.AppendJSONL(path, newSessionHeader(agentID, sessionID, time.Time{})); err != nil {
				return err
			}
		}
		return store.AppendJSONL(path, rec)
	})
}

// updateSessionMeta applies update to the session's metadata. It fails for a
// deleted session.
func updateSessionMeta(agentID, sessionID string, update func(*store.SessionMeta)) error {
	return withSessionFiles(agentID, sessionID, func() error {
		return store.UpdateSessionMeta(store.SessionMetaPath(agentID, sessionID), update)
	})
}

// UnansweredUserMessageID returns the ID of the session's latest user
// message when it carries this content and media and has no response yet,
// so a failed turn can be run again without storing its message twice.
// Tool records from the failed turn may follow it; any other later message
// means the turn has moved on, and it returns "".
func UnansweredUserMessageID(agentID, sessionID, content string, mediaURLs []string) string {
	if sessionID == "" {
		return ""
	}
	p := store.FindSessionPath(agentID, sessionID)
	if p == "" {
		p = store.SessionPath(agentID, sessionID)
	}
	lines, err := store.ReadJSONL[domain.Message](p)
	if err != nil {
		return ""
	}
	for i := len(lines) - 1; i >= 0; i-- {
		msg := lines[i]
		switch msg.Role {
		case "", domain.MessageRoleTool:
			continue
		case domain.MessageRoleUser:
			if msg.Content != content || !slices.Equal(msg.MediaURLs, mediaURLs) ||
				HasMessageResponse(agentID, sessionID, msg.ID) {
				return ""
			}
			return msg.ID
		default:
			return ""
		}
	}
	return ""
}

// HasMessageResponse reports whether promptMsgID already has a response_id
// recorded in the session JSONL (last-write-wins across all records with that ID).
func HasMessageResponse(agentID, sessionID, promptMsgID string) bool {
	p := store.FindSessionPath(agentID, sessionID)
	if p == "" {
		p = store.SessionPath(agentID, sessionID)
	}
	lines, err := store.ReadJSONL[domain.Message](p)
	if err != nil {
		return false
	}
	var responseID string
	for _, msg := range lines {
		if msg.ID == promptMsgID && msg.ResponseID != "" {
			responseID = msg.ResponseID
		}
	}
	return responseID != ""
}
