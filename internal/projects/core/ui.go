package core

import (
	"errors"
	"fmt"
	"time"
)

// ErrNotReady is returned by the settings and job-action handlers when the
// run loop has not yet reached its dispatch select statement. Before that
// point the handlers would otherwise block indefinitely on an unbuffered
// channel nothing is reading from yet, leaving the dashboard's "loading
// settings..." spinner stuck with no error and no timeout. The
// dashboard treats this as a signal to retry rather than a hard failure.
var ErrNotReady = errors.New("run is still starting")

// JobSnapshot is one agent run as the dashboards draw it.
type JobSnapshot struct {
	Number int
	Target string
	// Repository is the OWNER/REPO hosting the job's issue, which differs
	// from Target when Target is a project, so the dashboards can link the
	// issue number to its page.
	Repository        string
	Title             string
	Status            string
	CheckoutDirectory string
	SessionID         string
	Agent             string
	Model             string
	Effort            string
	Started           time.Time
	Log               string
	// LogTruncated marks a Log the job store cut down to its tail, so the
	// views say earlier output was dropped (issue #1646).
	LogTruncated bool
	// WaitReason and WakeAt describe a job whose agent scheduled a wakeup and
	// is waiting for it, with Status "waiting". WaitReason also
	// says what a job with Status "paused" waits on.
	WaitReason string
	WakeAt     time.Time
	// PullRequest is the number of the job's current pull request, or 0 while
	// it has none. PullRequestRepository is the OWNER/REPO hosting it, set
	// only when that differs from the issue's repository, such as a pull
	// request opened from a fork.
	PullRequest           int
	PullRequestRepository string
	// PullRequestState is the current pull request's PullRequestDraft,
	// PullRequestOpen, or PullRequestMerged, so the board can color its icon.
	PullRequestState string
	// TasksDone and TasksTotal count the checked and all items in the plan
	// checklist of the job's current pull request, and Progress is the
	// percentage done the dashboards draw as a progress bar. A
	// job whose pull request has no checklist, or that has no pull request,
	// has a TasksTotal of zero and shows no bar. Progress is computed here
	// only, so the two dashboards can never disagree about it.
	TasksDone  int
	TasksTotal int
	Progress   int
	// Kind is JobKindIssue, JobKindDiscussion, JobKindSchedule, JobKindMerge,
	// or JobKindDiscuss, and ScheduleID names the schedule a scheduled run
	// fired from. RunID is the scheduler job a scheduled run runs as, which
	// the task's run pages look its output up by (issue #1646).
	Kind       string
	ScheduleID string
	RunID      string
	// QueuePosition is a merge job's priority among its repository's merges
	// still waiting for a slot, from 1 for the next to start, and 0 for
	// running merges and every other job. Merges run concurrently, so it
	// orders their starts, not their finishes.
	QueuePosition int
	// Finished is when a scheduled run ended, Summary its one-line result,
	// and Fallback whether its precompiled script failed so the model ran
	// it. Dismissed hides a failed scheduled run from the board's Failed
	// state until the schedule's next run.
	Finished  time.Time
	Summary   string
	Fallback  bool
	Dismissed bool
	// Retrying marks an issue's job whose run ended with an error while
	// Code Loop still dispatches its work again, so Status "failed" is not
	// terminal yet: the board shows it waiting, with WaitReason saying why,
	// until a run picks it up or a poll finds nothing left to retry
	// (issue #1424).
	Retrying bool
	// GHCalls is the gh calls the job's CLI made directly rather than
	// through its MCP tools, across its runs since dispatch (#1712), so a job
	// that polls GitHub with gh stands out.
	GHCalls int
	// GHFallbacks is how many of GHCalls were reads the job's MCP read
	// tools answer, made while it had them: fallbacks from those tools to gh
	// (#1742).
	GHFallbacks int
	// AgentActive marks a job whose agent has produced output in this
	// dispatch, which ends its Starting phase on the board (issue #2128).
	AgentActive bool
	// QuotaSwitch says the job moved off a model that ran out of quota, as
	// "switched codex/gpt-6.1 → claude/opus (codex 5h quota 0%)", and is
	// empty for a job on the model it was dispatched with (#2132).
	QuotaSwitch string
	// Assignment says which of several primary models the job was assigned
	// and why, as "assigned claude/opus (round_robin 1/2)", and is empty for
	// a job whose models list a single primary (issue #2718).
	Assignment string
}

// Job kinds.
const (
	JobKindIssue      = "issue"
	JobKindDiscussion = "discussion"
	JobKindSchedule   = "schedule"
	// JobKindMerge is a pull request queued on demand for gh-safe-merge, and
	// JobKindDiscuss a Discussion thread queued on demand for gh-discuss
	// (issue #1095). Unlike a Discussions board's JobKindDiscussion, both
	// wait in the persisted job queue and accept every job action.
	JobKindMerge   = "merge"
	JobKindDiscuss = "discuss"
)

// InferJobKind returns job's kind, inferring an empty one from the rest of
// the job: a run with a schedule ID is a scheduled run, and anything else
// is an issue's job. Work paused or restored without its kind keeps a kind,
// so a board filtering by kind never drops it while still counting it
// (issue #1722).
func InferJobKind(job JobSnapshot) string {
	switch {
	case job.Kind != "":
		return job.Kind
	case job.ScheduleID != "":
		return JobKindSchedule
	default:
		return JobKindIssue
	}
}

// Queued returns whether kind is one of the job kinds queued on demand.
func Queued(kind string) bool {
	return kind == JobKindMerge || kind == JobKindDiscuss
}

// The states of a job's pull request the board draws.
const (
	PullRequestDraft  = "draft"
	PullRequestOpen   = "open"
	PullRequestMerged = "merged"
)

// The five states the board shows a job in. Every engine status maps onto
// exactly one of them.
const (
	BoardStarting = "starting"
	BoardPaused   = "paused"
	BoardRunning  = "running"
	BoardDone     = "done"
	BoardFailed   = "failed"
)

// BoardScheduled is the state of a schedule's board entry between runs: its
// runs collapse into one entry per schedule (see boardEntries), which is
// starting or running while a run is in flight, failed while its last run
// failed and was not dismissed, and scheduled otherwise. It is never done.
const BoardScheduled = "scheduled"

// BoardStates lists the board states in the order the board shows them.
var BoardStates = []string{BoardStarting, BoardPaused, BoardRunning, BoardDone, BoardFailed}

// BoardState is the state the board shows the job in. A queued job, and an
// issue's run still before its agent (claiming, cloning, launching the CLI),
// are starting; a job
// waiting out a wakeup is paused alongside paused work, with WaitReason saying
// why.
//
// Failed means terminal and unrecoverable only: the job cannot continue on
// its own (issue #1424). A failed run Code Loop is about to dispatch again
// waits in the paused state instead, and failing CI never fails a job,
// because the engine never derives a job's status from its checks.
func (j JobSnapshot) BoardState() string {
	switch j.Status {
	case "queued":
		return BoardStarting
	case "active":
		if j.Kind == JobKindIssue && !j.agentStarted() {
			return BoardStarting
		}
		return BoardRunning
	case "waiting", "paused":
		return BoardPaused
	case "complete":
		return BoardDone
	case "failed":
		if j.Retrying {
			return BoardPaused
		}
		return BoardFailed
	}
	return BoardRunning
}

// agentStarted reports whether an issue's run is past its pre-agent phase:
// its agent has produced output or reported its clone, or the job already has
// a pull request or a plan checklist. A job with a pull request is never
// Starting (issue #2128).
func (j JobSnapshot) agentStarted() bool {
	return j.AgentActive || j.CheckoutDirectory != "" || j.PullRequest > 0 || j.TasksTotal > 0
}

// Failed reports whether the job is Failed under the board's definition:
// terminal, with nothing left that continues it (issue #1424).
func (j JobSnapshot) Failed() bool {
	return j.BoardState() == BoardFailed
}

// HasProgress reports whether the job has a plan checklist to measure its
// progress against.
func (j JobSnapshot) HasProgress() bool {
	return j.TasksTotal > 0
}

// setProgress records a plan checklist's counts and the percentage they make.
// A finished job reads 100% whatever its checklist still says.
func (j *JobSnapshot) setProgress(done, total int, finished bool) bool {
	percent, ok := ProgressPercent(done, total)
	if !ok {
		done, total = 0, 0
	} else if finished {
		percent = 100
	}
	if j.TasksDone == done && j.TasksTotal == total && j.Progress == percent {
		return false
	}
	j.TasksDone, j.TasksTotal, j.Progress = done, total, percent
	return true
}

// Finish marks the job's plan done, so a completed job reads 100% (issue
// #755). A job with no checklist still shows no bar.
func (j *JobSnapshot) Finish() {
	j.setProgress(j.TasksDone, j.TasksTotal, true)
}

// PullRequestLabel is how the dashboards name a job's pull request next to its
// issue number: "PR #750", or "PR fork/repo#750" when it lives in another
// repository. A job without a pull request has no label.
func (j JobSnapshot) PullRequestLabel() string {
	if j.PullRequest <= 0 {
		return ""
	}
	return fmt.Sprintf("PR %s#%d", j.PullRequestRepository, j.PullRequest)
}

// issueRepository is the OWNER/REPO hosting the job's issue: its Repository,
// or its Target when that is a bare repository.
func (j JobSnapshot) issueRepository() string {
	if j.Repository != "" {
		return j.Repository
	}
	if ValidRepo(j.Target) {
		return j.Target
	}
	return ""
}

// IssueURL is the GitHub page of the job's issue, or "" when its repository
// is unknown.
func (j JobSnapshot) IssueURL() string {
	repository := j.issueRepository()
	// A scheduled run's Number is its fire time, not an issue.
	if repository == "" || j.Number <= 0 || j.Kind == JobKindSchedule {
		return ""
	}
	switch j.Kind {
	case JobKindMerge:
		return fmt.Sprintf("https://github.com/%s/pull/%d", repository, j.Number)
	case JobKindDiscuss:
		return fmt.Sprintf("https://github.com/%s/discussions/%d", repository, j.Number)
	}
	return fmt.Sprintf("https://github.com/%s/issues/%d", repository, j.Number)
}

// PullRequestURL is the GitHub page of the job's pull request, in its own
// repository when that differs from the issue's, or "" when the job has no
// pull request.
func (j JobSnapshot) PullRequestURL() string {
	repository := j.PullRequestRepository
	if repository == "" {
		repository = j.issueRepository()
	}
	if repository == "" || j.PullRequest <= 0 {
		return ""
	}
	return fmt.Sprintf("https://github.com/%s/pull/%d", repository, j.PullRequest)
}

// SetPullRequest records the current pull request in state as the job's, and
// reports whether that changed what the dashboards show, along
// with the progress its plan checklist makes.
func (j *JobSnapshot) SetPullRequest(state OriginatingWorkState, issueRepository string) bool {
	number, repository, prState := 0, "", ""
	pullRequest, ok := CurrentPullRequest(state)
	if ok {
		number = pullRequest.Number
		if !pullRequest.InRepo(issueRepository) {
			repository = pullRequest.Repository
		}
		switch {
		case pullRequest.Merged:
			prState = PullRequestMerged
		case pullRequest.IsDraft:
			prState = PullRequestDraft
		default:
			prState = PullRequestOpen
		}
	}
	// A merged pull request reads 100%.
	changed := j.setProgress(pullRequest.TasksDone, pullRequest.TasksTotal, pullRequest.Merged)
	if j.PullRequest == number && j.PullRequestRepository == repository && j.PullRequestState == prState {
		return changed
	}
	j.PullRequest, j.PullRequestRepository, j.PullRequestState = number, repository, prState
	return true
}

// Snapshot is the whole run as the dashboards draw it. The terminal dashboard
// in the root package and the browser dashboard in package webui both render
// it, so it lives here rather than in either of them.
type Snapshot struct {
	// Identity is this dispatcher instance's own handoff ID. The
	// dashboards show it as the leftmost status segment so an operator
	// watching several running instances can tell which one they are looking
	// at without cross-referencing a terminal title or log line.
	Identity    string
	Targets     []string
	IssueCounts map[string]int
	Running     int
	Queued      int
	Completed   int
	// Merged24h counts the pull requests of this run's jobs that merged in
	// the last 24 hours.
	Merged24h int
	Failed    int
	// Paused counts work out of the queue waiting on a GitHub merge or close,
	// holding no agent slot.
	Paused      int
	Concurrency int
	// ProjectSlots is each watched project's slot use: its running jobs and
	// its effective limit, its own or the global Concurrency (issue #2696).
	ProjectSlots map[string]ProjectSlots
	// AllowedCommenters are the GitHub logins whose comments steer jobs, as
	// the run applies them: the authenticated gh user when none are
	// configured.
	AllowedCommenters []string
	NextPoll          time.Time
	// LastPoll is when the most recent poll of GitHub finished. The poll loop
	// only logs what it found when that changes, so this is the
	// run's standing evidence that it is still checking.
	LastPoll      time.Time
	Interval      time.Duration
	UseWebhooks   bool
	WebhookURL    string
	WebhookOnline bool
	// WebUIURL is the local browser dashboard address when it is enabled.
	// The terminal dashboard shows it as a persistent bottom line so operators
	// can open the companion interface without searching the startup logs.
	WebUIURL   string
	TokensUsed int
	TokenLimit int
	Quota      string
	Quotas     map[string]string
	// Jobs holds every in-flight job. The terminal dashboard draws just the
	// first VisibleJobs; the web dashboard pages through all of
	// them VisibleJobs at a time, and /api/state publishes the Log only for
	// the jobs on the requested page.
	Jobs        []JobSnapshot
	VisibleJobs int
	// GitHub is the browser-delivery GitHub session, which the board shows as
	// a signed-out banner. It is zero outside browser delivery.
	GitHub GitHubSession
	// RateLimit is the GitHub REST budget as the token's last response
	// reported it, which the boards show as a banner while it is spent
	// (issue #1693).
	RateLimit GitHubRateLimit
}

// ProjectSlots is one project's agent slot use.
type ProjectSlots struct {
	// Running is how many of the project's jobs hold a slot.
	Running int `json:"running"`
	// Limit is the most the project may run at once: its own limit, capped
	// at the global one, or the global limit when it has none.
	Limit int `json:"limit"`
	// Own reports that Limit is the project's own rather than the global
	// fallback.
	Own bool `json:"own"`
	// Reserved is how many of the global slots are kept for the project
	// alone (issue #2698), zero when it reserves none.
	Reserved int `json:"reserved,omitempty"`
}

// String renders the use the way the board shows it: "3/4 running", or
// "3/20 (global)" for a project on the global limit, followed by
// ", 1 reserved" when the project reserves slots.
func (p ProjectSlots) String() string {
	text := fmt.Sprintf("%d/%d (global)", p.Running, p.Limit)
	if p.Own {
		text = fmt.Sprintf("%d/%d running", p.Running, p.Limit)
	}
	if p.Reserved > 0 {
		text += fmt.Sprintf(", %d reserved", p.Reserved)
	}
	return text
}

// GitHubRateLimit is the GitHub REST core rate-limit budget.
type GitHubRateLimit struct {
	// Limited reports the budget spent and not reset yet. REST reads
	// wait until Reset; browser delivery keeps reading comments meanwhile.
	Limited          bool
	Limit, Remaining int
	// Reset is when the current window ends; zero once it has.
	Reset time.Time
}

// GitHubSession is what browser delivery knows about its GitHub sign-in.
type GitHubSession struct {
	// SignedOut reports that the most recent read was served to a signed-out
	// session, so it found nothing and was reported as an error rather than
	// as "no issues".
	SignedOut bool `json:"signed_out"`
	// URL and Status are the page that showed the signed-out session, and
	// its HTTP status when a 404 or 403 is what gave it away.
	URL    string `json:"url,omitempty"`
	Status int    `json:"status,omitempty"`
	// Since is when the signed-out spell began.
	Since time.Time `json:"since,omitzero"`
	// SigningIn reports a sign-in window that is open now.
	SigningIn bool `json:"signing_in"`
	// WindowUnavailable names why no sign-in window can appear on this
	// machine, such as a container with no display. The banner then offers
	// gh polling or importing a profile instead.
	WindowUnavailable string `json:"window_unavailable,omitempty"`
	// LastError is why the last sign-in attempt did not work.
	LastError string `json:"last_error,omitempty"`
}

// UIReporter receives the published state of a run.
type UIReporter interface {
	Snapshot(Snapshot)
	Log(string)
}

// JobAction is a retry, stop, or pause a dashboard asks the run to perform on
// one job.
type JobAction struct {
	Action string `json:"action"`
	Target string `json:"target"`
	Number int    `json:"number"`
}

// JobActions says which job actions the run accepts for a job in one state,
// so a dashboard never enables a button whose request is guaranteed to fail
// . RetryReason says why retry is refused, when it is.
type JobActions struct {
	Retry       bool
	RetryReason string
	Stop        bool
	Pause       bool
}

// JobActionAvailability reports the job actions the run accepts for a job in
// status. The web dashboard's jobActionAvailability mirrors it.
func JobActionAvailability(status string) JobActions {
	actions := JobActions{Retry: true}
	switch status {
	case "queued":
		actions.Retry, actions.RetryReason = false, "Already queued for a gh-fix run"
	case "stopping":
		actions.Retry, actions.RetryReason = false, "Waiting for the stopped run to exit"
	}
	// A job waiting on a scheduled wakeup still holds its agent session, so
	// it can be stopped just like a running one. A queued job
	// has nothing to stop yet, but it can be held back.
	running := status == "active" || status == "waiting"
	actions.Pause = running || status == "queued"
	// Stopping a paused job clears it, so a manual pause Retry cannot
	// requeue still has a way out.
	actions.Stop = running || status == "paused"
	return actions
}

// JobActionsFor reports the job actions the run accepts for job. A scheduled
// run has no issue to resume, so it is never paused, and Retry fires its
// schedule again once the run has finished. A discussion is only stopped: the
// next poll answers a thread that still has no reply.
func JobActionsFor(job JobSnapshot) JobActions {
	running := job.Status == "queued" || job.Status == "active" || job.Status == "waiting"
	if job.Kind == JobKindDiscussion {
		return JobActions{Stop: running, RetryReason: "The next poll answers the discussion again while it has no reply"}
	}
	if Queued(job.Kind) {
		return queuedJobActions(job.Status)
	}
	if job.Kind != JobKindSchedule {
		return JobActionAvailability(job.Status)
	}
	actions := JobActions{Stop: running, Retry: job.Status == "complete" || job.Status == "failed"}
	if !actions.Retry {
		actions.RetryReason = "The scheduled run has not finished"
	}
	return actions
}

// queuedJobActions reports the job actions a job queued on demand accepts in
// status. Pause holds it in the queue, Retry on a paused job resumes it in its
// place, and Retry on a finished job queues it again at the end.
func queuedJobActions(status string) JobActions {
	actions := JobActions{
		Retry: status == "paused" || status == "complete" || status == "failed",
		Pause: status == "queued" || status == "active" || status == "waiting",
		Stop:  status == "queued" || status == "active" || status == "waiting" || status == "paused",
	}
	switch status {
	case "queued":
		actions.RetryReason = "Already queued"
	case "active", "waiting":
		actions.RetryReason = "Already running"
	case "stopping":
		actions.RetryReason = "Waiting for the stopped run to exit"
	}
	return actions
}

// SettingsUpdate carries a partial update to aviary's live-editable runtime
// settings. Nil fields are left unchanged.
type SettingsUpdate struct {
	Concurrency       *int      `json:"concurrency,omitempty"`
	ReadyState        *string   `json:"readyState,omitempty"`
	AllowedCommenters *[]string `json:"allowedCommenters,omitempty"`
	NoMerge           *bool     `json:"noMerge,omitempty"`
	NoChangelog       *bool     `json:"noChangelog,omitempty"`
	// AutoUpdate chooses whether the updater restarts onto a new release
	// while agents are busy; off waits until none are active.
	AutoUpdate *bool `json:"autoUpdate,omitempty"`
	// TempDirs replaces the ordered temp directories new clones are placed in
	//. An empty list means the system temp directory.
	TempDirs *[]string `json:"tempDirs,omitempty"`
	// UnblockInterval is how often the stuck-job watchdog runs, as a
	// duration such as "5m", or "0" to turn it off.
	UnblockInterval *string `json:"unblockInterval,omitempty"`
	// UnblockAgent and UnblockModel override the agent and model of the
	// watchdog's unblock call. Empty means the coding agent and its model.
	UnblockAgent *string `json:"unblockAgent,omitempty"`
	UnblockModel *string `json:"unblockModel,omitempty"`
}

// AgentOption describes one agent the registry knows, so the dashboard's
// agent selector can offer it -- and the models and levels it accepts -- from
// what the run actually registered rather than from a hardcoded pair.
type AgentOption struct {
	Name string `json:"name"`
	// Models and Levels are the agent's allow-lists. Empty means the agent
	// accepts any value, so the UI offers no closed list for it.
	Models []string `json:"models,omitempty"`
	Levels []string `json:"levels,omitempty"`
}

// SettingsSnapshot reports the settings a running aviary instance can change
// on the fly, and their current values.
type SettingsSnapshot struct {
	Concurrency       int      `json:"concurrency"`
	ReadyState        string   `json:"readyState"`
	ReadyStateDefault string   `json:"readyStateDefault"`
	AllowedCommenters []string `json:"allowedCommenters"`
	NoMerge           bool     `json:"noMerge"`
	NoChangelog       bool     `json:"noChangelog"`
	// AutoUpdate reports whether updates restart aviary even while agents
	// are busy.
	AutoUpdate bool `json:"autoUpdate"`
	// TempDirs is the configured, ordered temp directories, empty for the
	// system temp directory, and TempDirDefault is that system directory
	//.
	TempDirs       []string `json:"tempDirs"`
	TempDirDefault string   `json:"tempDirDefault"`
	// Agents lists every CLI provider the run's registry defines, built-in
	// and config-defined alike; the in-process aviary backend is not one.
	Agents []string `json:"agents"`
	// AgentOptions carries the same agents with their model and level
	// allow-lists, for a selector that offers more than a bare name.
	AgentOptions []AgentOption `json:"agentOptions,omitempty"`
	// ConfiguredAgents lists the agent specs this run dispatches with, as
	// the Aviary agents its projects are attached to resolve them.
	ConfiguredAgents []string `json:"configuredAgents"`
	// UnblockInterval, UnblockAgent, and UnblockModel are the stuck-job
	// watchdog's settings, and UnblockDefault is the agent spec
	// its unblock call uses when no agent or model override is set.
	UnblockInterval string `json:"unblockInterval"`
	UnblockAgent    string `json:"unblockAgent"`
	UnblockModel    string `json:"unblockModel"`
	UnblockDefault  string `json:"unblockDefault"`
}

// CheckpointResult is one active run's outcome in the shutdown checkpoint
// aviary takes before it restarts or exits: Outcome is "pushed",
// "nothing to push", "failed", or "timed out", and Detail says why.
type CheckpointResult struct {
	Target  string
	Number  int
	Branch  string `json:",omitempty"`
	Outcome string
	Detail  string `json:",omitempty"`
}

// IssueUpdate is an update to post as a comment on Repository's issue or pull
// request Number, mentioning its author so the owning job hears it through
// aviary's mention path.
type IssueUpdate struct {
	Repository string `json:"repository"`
	Number     int    `json:"number"`
	Text       string `json:"text"`
	// Attachments are local image or video files uploaded and embedded in
	// the comment.
	Attachments []string `json:"attachments,omitempty"`
}

// IssueUpdateResult is the comment an IssueUpdate posted.
type IssueUpdateResult struct {
	URL         string   `json:"url"`
	Author      string   `json:"author"`
	Attachments []string `json:"attachments,omitempty"`
}

// IssueCreate asks for an issue to be filed on Repository through the
// gh-create skill, described by Text. Model, when set, overrides
// the configured prompt-agent model for this request.
type IssueCreate struct {
	Repository string `json:"repository"`
	Text       string `json:"text"`
	Model      string `json:"model,omitempty"`
	// Attachments are local image or video files gh-create uploads and
	// embeds in the issue.
	Attachments []string `json:"attachments,omitempty"`
	// Session is the chat session asking, when there is one. A second,
	// different request from it on the same repository while one is filing
	// or shortly after one filed is refused unless Distinct is set.
	Session  string `json:"session,omitempty"`
	Distinct bool   `json:"distinct,omitempty"`
}

// IssueCreateResult is the issue an IssueCreate filed and the agent that
// filed it.
type IssueCreateResult struct {
	URL         string   `json:"url"`
	Agent       string   `json:"agent"`
	Attachments []string `json:"attachments,omitempty"`
}
