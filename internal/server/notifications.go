package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/mcp"
	"github.com/lsegal/aviary/internal/notify"
	"github.com/lsegal/aviary/internal/projects/core"
	"github.com/lsegal/aviary/internal/store"
)

// The live channel's notification events: a new notification to show, a
// change to the history (read, cleared, or a repeat merged) for the bell
// to reload, and a change to the notification settings for open pages to
// reload (#2908).
const (
	wsNotification         = "notification"
	wsNotificationsChange  = "notifications_changed"
	wsNotificationSettings = "notification_settings_changed"
)

// newNotifier creates the server's notification service (#1215), pushing to
// the web UI over /api/ws and, on macOS, through Notification Center when
// no browser is connected.
func (s *Server) newNotifier() *notify.Service {
	n := notify.New()
	n.Publish = func(note notify.Notification) {
		wsBroadcast(wsEvent{Type: wsNotification, Notification: &note})
	}
	n.Changed = func() { wsBroadcast(wsEvent{Type: wsNotificationsChange}) }
	notify.OnSettingsChanged(func() { wsBroadcast(wsEvent{Type: wsNotificationSettings}) })
	n.Connected = func() bool { return wsClientCount() > 0 }
	n.System = notify.SystemNotifier(func() string {
		if s.cfg == nil {
			return ""
		}
		return config.ServerURL(s.cfg.Server)
	})
	return n
}

// emit sends e through the notification service, when there is one.
func (s *Server) emit(e notify.Event) (notify.Notification, notify.Outcome) {
	if s.notifier == nil {
		return notify.Notification{}, notify.Suppressed
	}
	return s.notifier.Emit(e)
}

// Notifier returns the server's notification service.
func (s *Server) Notifier() *notify.Service { return s.notifier }

// notifyTaskRun is the Notify target's delivery of a successful run's
// output: a notification with the run's summary.
func (s *Server) notifyTaskRun(source domain.OutputSource, target config.TaskTarget, text string, delivery *domain.JobDelivery) {
	if target.FailuresOnly {
		delivery.Status = domain.DeliverySkipped
		delivery.Message = "the run succeeded; this target notifies only on failure"
		return
	}
	title := "Aviary"
	if source.Task != "" {
		title = capitalize(source.Label()) + " finished"
	}
	_, outcome := s.emit(notify.Event{
		Type:     notify.TypeTaskRun,
		Severity: notify.SeveritySuccess,
		Title:    title,
		Body:     notify.Clip(text, notify.MaxBodyBytes),
		Link:     taskRunPath(source),
	})
	delivery.Message = notifyOutcomeMessage(outcome)
}

func notifyOutcomeMessage(outcome notify.Outcome) string {
	switch outcome {
	case notify.Suppressed:
		return "notification turned off in Settings → Notifications"
	case notify.Grouped:
		return "notification grouped with others sent at the same time"
	case notify.Merged:
		return "notification merged with an earlier identical one"
	}
	return "sent as a notification"
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// observeRun notifies about a failed run: through its Notify target when it
// has one, otherwise as a failed workflow when it is a workflow run.
// Successful Notify runs are notified as their output is delivered. Repeats
// of the same failure are merged and a success ends the task's run of
// failures (#1419).
func (s *Server) observeRun(job domain.Job, status domain.TaskRunStatus, summary string) {
	source := domain.OutputSource{Task: job.TaskID, JobID: job.ID, Workflow: job.TriggerContext != nil}
	label := capitalize(source.Label())
	if status == domain.TaskRunCompleted {
		if s.notifier != nil {
			s.notifier.Recover(label)
		}
		return
	}
	if status != domain.TaskRunFailed {
		return
	}
	target, err := config.ParseTaskTarget(job.OutputChannel)
	event := notify.Event{
		Severity:  notify.SeverityError,
		Title:     label + " failed",
		Body:      notify.Clip(summary, notify.MaxBodyBytes),
		Link:      taskRunPath(source),
		Source:    label,
		PauseTask: job.TaskID,
	}
	switch {
	case err == nil && target.Kind == config.TargetNotify:
		event.Type = notify.TypeTaskRun
	case source.Workflow:
		event.Type = notify.TypeWorkflowFailed
	default:
		return
	}
	s.emit(event)
}

// recordTaskScriptResult records how a precompiled script run ended and,
// when the failure starts a run of failures, notifies once (#1568). Later
// failures in the run stay quiet until a completed script run ends it.
func (s *Server) recordTaskScriptResult(agentName, taskName string, runErr error) error {
	result, err := mcp.RecordTaskScriptOutcome(agentName, taskName, runErr)
	if err != nil || !result.StreakStarted {
		return err
	}
	source := domain.OutputSource{Task: agentName + "/" + taskName, Workflow: result.Workflow}
	section := notify.SectionTasks
	if result.Workflow {
		section = notify.SectionWorkflows
	}
	s.emit(notify.Event{
		Type:     notify.TypeScriptFailing,
		Severity: notify.SeverityWarning,
		Title:    capitalize(source.Label()) + "'s compiled script is failing",
		Body:     "Runs fall back to the model until it works again (last error: " + result.Cause + "). Use Recompile on the task page to compile a fresh script.",
		Link:     taskPath(agentName, taskName),
		Section:  section,
	})
	return nil
}

// observeCodeLoopJob notifies about a Code Loop job that failed, is waiting
// on the owner, or is done. A job or scheduled prompt that keeps failing,
// across retries or scheduled runs, is one source whose repeats are merged,
// until it is done (#1419).
func (s *Server) observeCodeLoopJob(job core.JobSnapshot, event, text string) {
	e := notify.Event{Body: text, Link: s.codeLoopJobPath(job)}
	subject := fmt.Sprintf("%s#%d", firstNonEmpty(job.Repository, job.Target), job.Number)
	title := subject
	if job.Kind == core.JobKindSchedule {
		// A scheduled run's Number is its fire time; the schedule is what
		// keeps failing.
		subject = "Scheduled prompt " + strconv.Quote(job.ScheduleID)
		title = subject
		e.PauseTask = job.ScheduleID
	} else if job.Title != "" {
		title += " " + job.Title
	}
	switch event {
	case config.ProjectReportFailed:
		e.Type, e.Severity, e.Title, e.Source = notify.TypeCodeLoopFailed, notify.SeverityError, "Failed: "+title, subject
	case config.ProjectReportWaiting:
		e.Type, e.Severity, e.Title = notify.TypeCodeLoopBlocked, notify.SeverityWarning, "Waiting: "+title
	case config.ProjectReportMerged:
		if s.notifier != nil {
			s.notifier.Recover(subject)
		}
		e.Type, e.Severity, e.Title = notify.TypeCodeLoopDone, notify.SeveritySuccess, "Done: "+title
		if job.Kind == core.JobKindSchedule {
			e.Type = notify.TypeCodeLoopScheduledDone
			if summary := strings.TrimSpace(job.Summary); summary != "" {
				e.Body = text + "\n" + summary
			}
			switch s.taskNotifyOnFinish(job.ScheduleID) {
			case config.TaskNotifyNever:
				return
			case config.TaskNotifyAlways:
				e.Force = true
			default:
				if scheduledRunNoOp(job) {
					return
				}
			}
		}
	default:
		return
	}
	s.emit(e)
}

// taskNotifyOnFinish is the NotifyOnFinish setting of the "<agent>/<task>"
// task id names, TaskNotifyInherit when no such task is configured.
func (s *Server) taskNotifyOnFinish(id string) string {
	agentName, taskName, ok := strings.Cut(id, "/")
	if !ok || s.cfg == nil {
		return config.TaskNotifyInherit
	}
	for _, a := range s.cfg.Agents {
		if a.Name != agentName {
			continue
		}
		for _, t := range a.Tasks {
			if t.Name == taskName {
				return t.NotifyOnFinish
			}
		}
	}
	return config.TaskNotifyInherit
}

// noOpPhrases are what a scheduled run's summary says when the run found
// nothing to do, and didPhrases what it says when it acted (#1720).
var (
	noOpPhrases = []string{"unchanged", "no change", "nothing changed", "nothing to do", "nothing new", "nothing to report", "nothing to release", "no new", "no release", "no action", "no-op", "noop", "up to date", "up-to-date"}
	didPhrases  = []string{"published", "released", "opened", "merged", "filed", "created", "pull request #", "pr #", "issue #"}
)

// scheduledRunNoOp reports whether a finished scheduled run did nothing
// worth a notification: it has no pull request and its summary says nothing
// changed without saying it acted, such as "main sha unchanged, no release".
func scheduledRunNoOp(job core.JobSnapshot) bool {
	if job.PullRequest > 0 {
		return false
	}
	summary := strings.ToLower(job.Summary)
	containsAny := func(phrases []string) bool {
		for _, p := range phrases {
			if strings.Contains(summary, p) {
				return true
			}
		}
		return false
	}
	return containsAny(noOpPhrases) && !containsAny(didPhrases)
}

// gitHubRateLimitSource is the notification source of GitHub rate-limit
// episodes, so a repeat merges and a reset clears its streak.
const gitHubRateLimitSource = "GitHub rate limit"

// observeGitHubRateLimit notifies once when Code Loop's GitHub REST budget
// runs out, and ends that episode when it resets (issue #1693).
func (s *Server) observeGitHubRateLimit(status core.GitHubRateLimit) {
	if !status.Limited {
		if s.notifier != nil {
			s.notifier.Recover(gitHubRateLimitSource)
		}
		return
	}
	title := "GitHub rate-limited"
	if !status.Reset.IsZero() {
		title += " until " + status.Reset.Local().Format("15:04")
	}
	s.emit(notify.Event{
		Type:     notify.TypeCodeLoopBlocked,
		Severity: notify.SeverityWarning,
		Title:    title,
		Body:     "Code Loop spent its GitHub REST budget. REST reads wait for the reset, so comments may be delayed unless browser delivery reads them.",
		Source:   gitHubRateLimitSource,
	})
}

// codeLoopJobPath is the web UI path of job's card.
func (s *Server) codeLoopJobPath(job core.JobSnapshot) string {
	board := "/system/watches/" + url.PathEscape(job.Target)
	if owner := s.projectOwner(job.Target); owner != "" {
		board = "/agents/" + url.PathEscape(owner) + "/projects/" + url.PathEscape(job.Target)
	}
	if job.Kind == core.JobKindSchedule {
		return board
	}
	return board + "/jobs/" + strconv.Itoa(job.Number)
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

// chatReplies notifies when an agent replies in one of the user's chats:
// once its turn ends, or at once for a reply that arrives outside a turn,
// such as a task's output. The web UI skips it while the chat is in view.
type chatReplies struct {
	mu      sync.Mutex
	pending map[string]bool
	emit    func(notify.Event)
	// session loads a session's metadata; tests replace it.
	session func(agentID, sessionID string) (*domain.Session, error)
	// processing reports whether a session's turn is running.
	processing func(agentID, sessionID string) bool
}

func newChatReplies(emit func(notify.Event)) *chatReplies {
	return &chatReplies{
		pending:    map[string]bool{},
		emit:       emit,
		session:    agent.NewSessionManager().Load,
		processing: agent.IsSessionProcessing,
	}
}

// message observes a session message.
func (c *chatReplies) message(agentID, sessionID, role string) {
	if role != string(domain.MessageRoleAssistant) {
		return
	}
	if c.processing(agentID, sessionID) {
		c.mu.Lock()
		c.pending[agentID+"\x00"+sessionID] = true
		c.mu.Unlock()
		return
	}
	c.notify(agentID, sessionID)
}

// turnState observes a session's turn starting or ending.
func (c *chatReplies) turnState(agentID, sessionID string, processing bool) {
	if processing {
		return
	}
	key := agentID + "\x00" + sessionID
	c.mu.Lock()
	replied := c.pending[key]
	delete(c.pending, key)
	c.mu.Unlock()
	if replied {
		c.notify(agentID, sessionID)
	}
}

func (c *chatReplies) notify(agentID, sessionID string) {
	sess, err := c.session(agentID, sessionID)
	if err != nil || sess == nil {
		return
	}
	// Only the user's own chats: channel conversations are read where they
	// happen, and task and hidden sessions are no one's chat.
	if sess.Type != domain.SessionTypeMain && sess.Type != domain.SessionTypeUser {
		return
	}
	name := firstNonEmpty(sess.Title, sess.Name)
	if sess.Type == domain.SessionTypeMain {
		name = "Main Chat"
	}
	c.emit(notify.Event{
		Type:     notify.TypeChatReply,
		Severity: notify.SeverityInfo,
		Title:    agentID + " replied",
		Body:     "in " + name,
		Link:     "/agents/" + url.PathEscape(agentID) + "/chat/" + url.PathEscape(sess.ID),
	})
}

// notificationsHandler lists the history (GET), sends a notification
// (POST, the notify endpoint), or clears the history (DELETE).
func (s *Server) notificationsHandler(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		s.writeNotifications(w)
	case http.MethodPost:
		var e notify.Event
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPreferencesBytes)).Decode(&e); err != nil || strings.TrimSpace(e.Title) == "" {
			http.Error(w, "a notification needs a title", http.StatusBadRequest)
			return
		}
		n, outcome := s.emit(notify.Sanitize(e))
		writeJSON(w, map[string]any{"outcome": outcome, "notification": n})
	case http.MethodDelete:
		s.notifier.Clear()
		s.writeNotifications(w)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

// notificationsReadHandler marks the listed notifications read, or every
// one when none are listed.
func (s *Server) notificationsReadHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	var body struct {
		IDs []string `json:"ids"`
	}
	if r.ContentLength != 0 {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPreferencesBytes)).Decode(&body); err != nil {
			http.Error(w, "invalid request", http.StatusBadRequest)
			return
		}
	}
	s.notifier.MarkRead(body.IDs)
	s.writeNotifications(w)
}

// notificationsTestHandler sends the settings page's Test notification.
func (s *Server) notificationsTestHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	n, outcome := s.emit(notify.Event{
		Type:  notify.TypeTest,
		Title: "Test notification",
		Body:  "Notifications from Aviary will look like this.",
		Link:  "/system/notifications",
	})
	writeJSON(w, map[string]any{"outcome": outcome, "notification": n})
}

func (s *Server) writeNotifications(w http.ResponseWriter) {
	list, unread := s.notifier.History()
	writeJSON(w, map[string]any{"notifications": list, "unread": unread})
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// notificationPreferencesHandler reads (GET), changes (PUT) or resets
// (DELETE) the notification settings, with the event types and sounds the
// settings page offers. A PUT changes only the fields its body names and
// keeps the rest as stored, so a page with an older copy does not undo a
// change made elsewhere (#2908).
func notificationPreferencesHandler(w http.ResponseWriter, r *http.Request) {
	var (
		prefs store.NotificationPreferences
		err   error
	)
	switch r.Method {
	case http.MethodGet:
		prefs, err = notify.ReadSettings()
	case http.MethodPut:
		var change map[string]any
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPreferencesBytes)).Decode(&change); err != nil {
			http.Error(w, "invalid notification preferences", http.StatusBadRequest)
			return
		}
		prefs, err = notify.PatchSettings(change)
		if errors.Is(err, notify.ErrInvalidSettings) {
			http.Error(w, "invalid notification preferences", http.StatusBadRequest)
			return
		}
	case http.MethodDelete:
		prefs, err = notify.WriteSettings(nil)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err != nil {
		slog.Warn("server: notification preferences", "err", err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, prefs)
}
