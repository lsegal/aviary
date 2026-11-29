package projects

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The read and wait tools a job is handed (#1700): project_issue_read,
// project_pr_read, project_pr_checks and project_wait_for. Each reads one
// thread, an issue or pull request, through `gh api` REST, and its comments
// through the project's delivery source, which reads them in Aviary's browser
// under browser delivery. Reads are cached briefly and shared, so jobs
// waiting on the same thread pay for one read between them.

var (
	// threadCacheTTL is how long a thread read answers later reads.
	threadCacheTTL = 15 * time.Second
	// unsettledCacheTTL is how long an unsettled read answers later reads:
	// an open pull request whose mergeability GitHub is still computing or
	// whose head has no checks yet, as just after a push (#1742).
	unsettledCacheTTL = 3 * time.Second
	// checksRegisterGrace is how long project_pr_checks with wait waits for
	// a pull request's head to get its first check, since CI registers its
	// checks some seconds after a push.
	checksRegisterGrace = 3 * time.Minute
	// threadNow is the cache's clock, replaced in tests.
	threadNow = time.Now
	// jobWaitInterval is how often a wait reads its thread again.
	jobWaitInterval = 30 * time.Second
)

const (
	// defaultJobWait and maxJobWait bound a wait. The maximum stays under the
	// 30 minutes a CLI waits on one MCP call.
	defaultJobWait = 10 * time.Minute
	maxJobWait     = 25 * time.Minute
)

// Wait events project_wait_for accepts.
const (
	WaitComment = "comment"
	WaitReview  = "review"
	WaitChecks  = "checks"
	WaitPush    = "push"
	WaitMerge   = "merge"
)

var waitEvents = []string{WaitComment, WaitReview, WaitChecks, WaitPush, WaitMerge}

// ThreadComment is one comment or review on a thread.
type ThreadComment struct {
	ID        int64     `json:"id,omitempty"`
	URL       string    `json:"url,omitempty"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	State     string    `json:"state,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// ThreadCheck is one check run or commit status on a pull request's head.
type ThreadCheck struct {
	Name       string `json:"name"`
	Status     string `json:"status"`
	Conclusion string `json:"conclusion,omitempty"`
	URL        string `json:"url,omitempty"`
}

// thread is one read of an issue or pull request.
type thread struct {
	Kind           string
	Number         int
	Title, Body    string
	State          string
	StateReason    string
	URL, Author    string
	Labels         []string
	Draft, Merged  bool
	Mergeable      string
	MergeState     string
	ReviewDecision string
	HeadRef        string
	HeadSHA        string
	BaseRef        string
	Comments       []ThreadComment
	Reviews        []ThreadComment
	Checks         []ThreadCheck
}

func (t thread) pullRequest() bool { return t.Kind == "pull_request" }

// openPullRequest reports whether t is a pull request still open.
func (t thread) openPullRequest() bool {
	return t.pullRequest() && strings.EqualFold(t.State, "OPEN")
}

// mergeableUnknown reports whether GitHub has not yet computed an open pull
// request's mergeability.
func (t thread) mergeableUnknown() bool {
	return t.openPullRequest() && (t.Mergeable == "" || strings.EqualFold(t.Mergeable, "UNKNOWN"))
}

// settled reports whether t can answer reads for the whole threadCacheTTL.
// An open pull request with unknown mergeability or no checks is likely
// mid-push, so it is read again sooner rather than cached as final.
func (t thread) settled() bool {
	return !t.openPullRequest() || (!t.mergeableUnknown() && len(t.Checks) > 0)
}

// checksState sums up the head's checks: none, pending, failure or success.
func (t thread) checksState() string {
	if len(t.Checks) == 0 {
		return "none"
	}
	pending, failed := false, false
	for _, check := range t.Checks {
		switch strings.ToUpper(check.Status) {
		case "COMPLETED", "SUCCESS", "FAILURE", "ERROR":
		default:
			pending = true
		}
		switch strings.ToUpper(check.Conclusion) {
		case "FAILURE", "TIMED_OUT", "CANCELLED", "ACTION_REQUIRED", "STARTUP_FAILURE", "ERROR":
			failed = true
		}
	}
	switch {
	case pending:
		return "pending"
	case failed:
		return "failure"
	}
	return "success"
}

// latest is the time of the thread's newest comment or review.
func (t thread) latest() time.Time {
	var latest time.Time
	for _, list := range [][]ThreadComment{t.Comments, t.Reviews} {
		for _, c := range list {
			if c.CreatedAt.After(latest) {
				latest = c.CreatedAt
			}
		}
	}
	return latest
}

// view is what a tool returns for t: comments and reviews after since only,
// and the cursor to pass as since next time.
func (t thread) view(since time.Time) map[string]any {
	after := func(list []ThreadComment) []ThreadComment {
		out := []ThreadComment{}
		for _, c := range list {
			if c.CreatedAt.After(since) {
				out = append(out, c)
			}
		}
		return out
	}
	cursor := t.latest()
	if cursor.Before(since) {
		cursor = since
	}
	view := map[string]any{
		"kind": t.Kind, "number": t.Number, "title": t.Title, "body": t.Body,
		"state": t.State, "url": t.URL, "author": t.Author, "labels": nonNil(t.Labels),
		"comments": after(t.Comments),
	}
	if t.StateReason != "" {
		view["state_reason"] = t.StateReason
	}
	if !cursor.IsZero() {
		view["cursor"] = cursor.UTC().Format(time.RFC3339Nano)
	}
	if t.pullRequest() {
		view["draft"] = t.Draft
		view["merged"] = t.Merged
		view["mergeable"] = t.Mergeable
		view["merge_state"] = t.MergeState
		view["review_decision"] = t.ReviewDecision
		view["head_ref"] = t.HeadRef
		view["head_sha"] = t.HeadSHA
		view["base_ref"] = t.BaseRef
		view["reviews"] = after(t.Reviews)
		view["checks_state"] = t.checksState()
	}
	return view
}

// threadCache shares thread reads between the jobs and calls asking for the
// same thread within threadCacheTTL.
type threadCache struct {
	mu      sync.Mutex
	entries map[string]*threadEntry
}

type threadEntry struct {
	mu     sync.Mutex
	thread thread
	at     time.Time
}

func (c *threadCache) entry(key string) *threadEntry {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries == nil {
		c.entries = map[string]*threadEntry{}
	}
	e := c.entries[key]
	if e == nil {
		e = &threadEntry{}
		c.entries[key] = e
	}
	return e
}

// jobStatsKey carries a job's JobToolStats in a tool call's context.
type jobStatsKey struct{}

// WithJobToolStats makes the reads under ctx count toward stats.
func WithJobToolStats(ctx context.Context, stats *JobToolStats) context.Context {
	if stats == nil {
		return ctx
	}
	return context.WithValue(ctx, jobStatsKey{}, stats)
}

func jobStats(ctx context.Context) *JobToolStats {
	stats, _ := ctx.Value(jobStatsKey{}).(*JobToolStats)
	return stats
}

// readThread reads repo#number, from the cache when a read is fresh enough.
func (m *Manager) readThread(ctx context.Context, repo string, number int) (thread, error) {
	e := m.threads.entry(strings.ToLower(repo) + "#" + strconv.Itoa(number))
	e.mu.Lock()
	defer e.mu.Unlock()
	stats := jobStats(ctx)
	ttl := threadCacheTTL
	if !e.thread.settled() {
		ttl = min(ttl, unsettledCacheTTL)
	}
	if !e.at.IsZero() && threadNow().Sub(e.at) < ttl {
		if stats != nil {
			stats.Cached.Add(1)
		}
		return e.thread, nil
	}
	t, err := m.fetchThread(ctx, repo, number)
	if err != nil {
		return thread{}, err
	}
	e.thread, e.at = t, threadNow()
	return t, nil
}

// restThreadIssue is the part of GitHub's issue object a thread reports.
type restThreadIssue struct {
	Number      int     `json:"number"`
	Title       string  `json:"title"`
	Body        string  `json:"body"`
	State       string  `json:"state"`
	StateReason string  `json:"state_reason"`
	HTMLURL     string  `json:"html_url"`
	User        *ghUser `json:"user"`
	Labels      []struct {
		Name string `json:"name"`
	} `json:"labels"`
	PullRequest *struct{} `json:"pull_request"`
}

type ghUser struct {
	Login string `json:"login"`
}

func (u *ghUser) login() string {
	if u == nil {
		return ""
	}
	return u.Login
}

// restThreadPull is the part of GitHub's pull request object a thread
// reports.
type restThreadPull struct {
	Draft          bool   `json:"draft"`
	Merged         bool   `json:"merged"`
	Mergeable      *bool  `json:"mergeable"`
	MergeableState string `json:"mergeable_state"`
	Head           struct {
		Ref string `json:"ref"`
		SHA string `json:"sha"`
	} `json:"head"`
	Base struct {
		Ref string `json:"ref"`
	} `json:"base"`
}

type restThreadReview struct {
	ID          int64     `json:"id"`
	HTMLURL     string    `json:"html_url"`
	User        *ghUser   `json:"user"`
	Body        string    `json:"body"`
	State       string    `json:"state"`
	SubmittedAt time.Time `json:"submitted_at"`
}

type restThreadComment struct {
	ID        int64     `json:"id"`
	HTMLURL   string    `json:"html_url"`
	User      *ghUser   `json:"user"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"created_at"`
}

// mergeableText names REST's tri-state mergeable the way the tools report
// it: null while GitHub is still computing it.
func mergeableText(mergeable *bool) string {
	switch {
	case mergeable == nil:
		return "UNKNOWN"
	case *mergeable:
		return "MERGEABLE"
	}
	return "CONFLICTING"
}

// reviewDecision sums up reviews the way GitHub's review decision does from
// each reviewer's latest approving or change-requesting review: changes
// requested wins, then approved, else none.
func reviewDecision(reviews []ThreadComment) string {
	latest := map[string]string{}
	for _, review := range reviews {
		switch state := strings.ToUpper(review.State); state {
		case "APPROVED", "CHANGES_REQUESTED", "DISMISSED":
			latest[review.Author] = state
		}
	}
	decision := ""
	for _, state := range latest {
		switch state {
		case "CHANGES_REQUESTED":
			return "CHANGES_REQUESTED"
		case "APPROVED":
			decision = "APPROVED"
		}
	}
	return decision
}

// threadGET reads one `gh api` REST path under repo into v, counting it
// toward the job's stats. A paginated read decodes every page gh prints.
func (m *Manager) threadGET(ctx context.Context, repo, path string, paginate bool, v any) error {
	if stats := jobStats(ctx); stats != nil {
		stats.REST.Add(1)
	}
	args := []string{"api", "repos/" + repo + "/" + path}
	if paginate {
		args = append(args, "--paginate")
	}
	output, err := m.readGH().Run(ctx, args...)
	if err != nil {
		return err
	}
	if !paginate {
		return json.Unmarshal(output, v)
	}
	// gh prints each page as its own JSON array.
	out := reflect.ValueOf(v).Elem()
	decoder := json.NewDecoder(bytes.NewReader(output))
	for decoder.More() {
		page := reflect.New(out.Type())
		if err := decoder.Decode(page.Interface()); err != nil {
			return err
		}
		out.Set(reflect.AppendSlice(out, page.Elem()))
	}
	return nil
}

// fetchThread reads repo#number from GitHub through `gh api` REST: the
// issue, and for a pull request its mergeability, reviews and its head's
// check runs and commit statuses. Comments come through the engine's comment
// source, which follows the project's delivery mode, when one is running,
// and through REST otherwise.
func (m *Manager) fetchThread(ctx context.Context, repo string, number int) (thread, error) {
	if !validRepo(repo) {
		return thread{}, fmt.Errorf("invalid repository %q", repo)
	}
	fail := func(err error) (thread, error) { return thread{}, fmt.Errorf("read %s#%d: %w", repo, number, err) }
	n := strconv.Itoa(number)
	var issue restThreadIssue
	if err := m.threadGET(ctx, repo, "issues/"+n, false, &issue); err != nil {
		return fail(err)
	}
	t := thread{
		Kind: "issue", Number: issue.Number, Title: issue.Title, Body: issue.Body,
		State: strings.ToUpper(issue.State), StateReason: strings.ToUpper(issue.StateReason),
		URL: issue.HTMLURL, Author: issue.User.login(),
	}
	for _, label := range issue.Labels {
		t.Labels = append(t.Labels, label.Name)
	}
	if issue.PullRequest != nil {
		t.Kind = "pull_request"
		var pull restThreadPull
		if err := m.threadGET(ctx, repo, "pulls/"+n, false, &pull); err != nil {
			return fail(err)
		}
		t.Draft, t.Merged = pull.Draft, pull.Merged
		t.Mergeable, t.MergeState = mergeableText(pull.Mergeable), strings.ToUpper(pull.MergeableState)
		t.HeadRef, t.HeadSHA, t.BaseRef = pull.Head.Ref, pull.Head.SHA, pull.Base.Ref
		if t.Merged {
			t.State = "MERGED"
		}
		var reviews []restThreadReview
		if err := m.threadGET(ctx, repo, "pulls/"+n+"/reviews?per_page=100", true, &reviews); err != nil {
			return fail(err)
		}
		for _, r := range reviews {
			if strings.EqualFold(r.State, "PENDING") {
				continue
			}
			t.Reviews = append(t.Reviews, ThreadComment{ID: r.ID, URL: r.HTMLURL, Author: r.User.login(), Body: r.Body, State: r.State, CreatedAt: r.SubmittedAt})
		}
		t.ReviewDecision = reviewDecision(t.Reviews)
		if t.HeadSHA != "" {
			var runs struct {
				CheckRuns []struct {
					Name       string `json:"name"`
					Status     string `json:"status"`
					Conclusion string `json:"conclusion"`
					DetailsURL string `json:"details_url"`
					HTMLURL    string `json:"html_url"`
				} `json:"check_runs"`
			}
			if err := m.threadGET(ctx, repo, "commits/"+t.HeadSHA+"/check-runs?per_page=100", false, &runs); err != nil {
				return fail(err)
			}
			for _, run := range runs.CheckRuns {
				t.Checks = append(t.Checks, ThreadCheck{Name: run.Name, Status: strings.ToUpper(run.Status), Conclusion: strings.ToUpper(run.Conclusion), URL: cmp.Or(run.DetailsURL, run.HTMLURL)})
			}
			var status struct {
				Statuses []struct {
					Context   string `json:"context"`
					State     string `json:"state"`
					TargetURL string `json:"target_url"`
				} `json:"statuses"`
			}
			if err := m.threadGET(ctx, repo, "commits/"+t.HeadSHA+"/status", false, &status); err != nil {
				return fail(err)
			}
			for _, s := range status.Statuses {
				state := strings.ToUpper(s.State)
				t.Checks = append(t.Checks, ThreadCheck{Name: s.Context, Status: state, Conclusion: state, URL: s.TargetURL})
			}
		}
	}
	comments, err := m.threadComments(ctx, repo, number)
	if err != nil {
		return fail(err)
	}
	t.Comments = comments
	return t, nil
}

// threadComments reads repo#number's conversation comments through the
// engine's comment source when one is running, and through `gh api` REST
// otherwise or when that source fails.
func (m *Manager) threadComments(ctx context.Context, repo string, number int) ([]ThreadComment, error) {
	var out []ThreadComment
	if engine := m.engine(); engine != nil && engine.Comments != nil {
		if stats := jobStats(ctx); stats != nil {
			stats.Comments.Add(1)
		}
		if comments, err := engine.Comments.ListComments(ctx, repo, number); err == nil {
			for _, c := range comments {
				out = append(out, ThreadComment{ID: c.ID, URL: c.URL, Author: c.Author, Body: c.Body, CreatedAt: c.CreatedAt})
			}
			return out, nil
		}
	}
	var comments []restThreadComment
	if err := m.threadGET(ctx, repo, "issues/"+strconv.Itoa(number)+"/comments?per_page=100", true, &comments); err != nil {
		return nil, err
	}
	for _, c := range comments {
		out = append(out, ThreadComment{ID: c.ID, URL: c.HTMLURL, Author: c.User.login(), Body: c.Body, CreatedAt: c.CreatedAt})
	}
	return out, nil
}

// parseSince reads a cursor a tool returned; empty means the beginning.
func parseSince(since string) (time.Time, error) {
	since = strings.TrimSpace(since)
	if since == "" {
		return time.Time{}, nil
	}
	at, err := time.Parse(time.RFC3339Nano, since)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid since %q: pass the cursor an earlier read returned", since)
	}
	return at, nil
}

// waitDuration bounds a requested wait in seconds.
func waitDuration(seconds int) time.Duration {
	if seconds <= 0 {
		return defaultJobWait
	}
	return min(time.Duration(seconds)*time.Second, maxJobWait)
}

// ThreadRead is project_issue_read and project_pr_read: the state, body,
// labels and comments of an issue or pull request, with reviews,
// mergeability and checks for a pull request. Only comments and reviews after
// since are returned. pullRequest refuses an issue.
func (m *Manager) ThreadRead(ctx context.Context, repository string, number int, since string, pullRequest bool) (map[string]any, error) {
	repo, after, err := m.threadArgs(repository, number, since)
	if err != nil {
		return nil, err
	}
	t, err := m.readThread(ctx, repo, number)
	if err != nil {
		return nil, err
	}
	if pullRequest && !t.pullRequest() {
		return nil, fmt.Errorf("%s#%d is an issue, not a pull request; read it with project_issue_read", repo, number)
	}
	view := t.view(after)
	view["repository"] = repo
	return view, nil
}

func (m *Manager) threadArgs(repository string, number int, since string) (string, time.Time, error) {
	if number <= 0 {
		return "", time.Time{}, errors.New("an issue or pull request number is required")
	}
	repo, err := m.watchedRepository(repository)
	if err != nil {
		return "", time.Time{}, err
	}
	after, err := parseSince(since)
	return repo, after, err
}

// PRChecks is project_pr_checks: the checks on a pull request's head. With
// wait it blocks, on the server, until no check is pending, the head moves,
// or timeout passes.
func (m *Manager) PRChecks(ctx context.Context, repository string, number int, wait bool, timeoutSeconds int) (map[string]any, error) {
	repo, _, err := m.threadArgs(repository, number, "")
	if err != nil {
		return nil, err
	}
	t, err := m.readThread(ctx, repo, number)
	if err != nil {
		return nil, err
	}
	if !t.pullRequest() {
		return nil, fmt.Errorf("%s#%d is an issue, not a pull request", repo, number)
	}
	head, timedOut := t.HeadSHA, false
	start := time.Now()
	// waiting reports whether checks are still to finish: pending, or none
	// yet on an open pull request within checksRegisterGrace of the call,
	// since CI registers its checks some seconds after a push (#1742).
	waiting := func(t thread) bool {
		switch t.checksState() {
		case "pending":
			return true
		case "none":
			return t.openPullRequest() && time.Since(start) < checksRegisterGrace
		}
		return false
	}
	if wait && waiting(t) {
		deadline := time.Now().Add(waitDuration(timeoutSeconds))
		for {
			if !sleepUntilNext(ctx, deadline) {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				timedOut = true
				break
			}
			next, err := m.readThread(ctx, repo, number)
			if err != nil {
				continue
			}
			t = next
			if !waiting(t) || t.HeadSHA != head {
				break
			}
		}
	}
	checks := t.Checks
	if checks == nil {
		checks = []ThreadCheck{}
	}
	return map[string]any{
		"repository": repo, "number": number, "head_sha": t.HeadSHA, "head_moved": t.HeadSHA != head,
		"state": t.checksState(), "checks": checks, "timed_out": timedOut,
		"mergeable": t.Mergeable, "merge_state": t.MergeState,
	}, nil
}

// sleepUntilNext waits one jobWaitInterval, or until deadline when that is
// sooner, and reports false once the deadline has passed or ctx ended.
func sleepUntilNext(ctx context.Context, deadline time.Time) bool {
	remaining := time.Until(deadline)
	if remaining <= 0 {
		return false
	}
	timer := time.NewTimer(min(jobWaitInterval, remaining))
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}

// WaitOptions are what WaitFor waits for: Events (all of waitEvents when
// empty), comments and reviews newer than Since, and at most TimeoutSeconds.
type WaitOptions struct {
	Events         []string
	Since          string
	TimeoutSeconds int
}

// WaitFor is project_wait_for: block, on the server, until one of the
// options' events happens on an issue or pull request or the timeout passes.
// A comment or review counts when it is newer than Since, or than the
// thread's newest one when Since is empty; checks when their summary
// changes; push when the head moves; merge when the state changes, as by a
// merge or close. It returns the events that happened and the thread as of
// then.
func (m *Manager) WaitFor(ctx context.Context, repository string, number int, opts WaitOptions) (map[string]any, error) {
	events, since, timeoutSeconds := opts.Events, opts.Since, opts.TimeoutSeconds
	repo, after, err := m.threadArgs(repository, number, since)
	if err != nil {
		return nil, err
	}
	if len(events) == 0 {
		events = waitEvents
	}
	for _, event := range events {
		if !slices.Contains(waitEvents, event) {
			return nil, fmt.Errorf("unknown event %q: use %s", event, strings.Join(waitEvents, ", "))
		}
	}
	base, err := m.readThread(ctx, repo, number)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(since) == "" {
		after = base.latest()
	}
	deadline := time.Now().Add(waitDuration(timeoutSeconds))
	current := base
	for {
		if fired := waitFired(base, current, after, events); len(fired) > 0 {
			view := current.view(after)
			view["repository"] = repo
			return map[string]any{"events": fired, "timed_out": false, "thread": view}, nil
		}
		if !sleepUntilNext(ctx, deadline) {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			view := current.view(after)
			view["repository"] = repo
			return map[string]any{"events": []string{}, "timed_out": true, "thread": view}, nil
		}
		if next, err := m.readThread(ctx, repo, number); err == nil {
			current = next
		}
	}
}

// waitFired lists the events among want that current shows since base.
func waitFired(base, current thread, after time.Time, want []string) []string {
	newer := func(list []ThreadComment) bool {
		for _, c := range list {
			if c.CreatedAt.After(after) {
				return true
			}
		}
		return false
	}
	fired := []string{}
	for _, event := range want {
		happened := false
		switch event {
		case WaitComment:
			happened = newer(current.Comments)
		case WaitReview:
			happened = newer(current.Reviews)
		case WaitChecks:
			happened = current.checksState() != base.checksState()
		case WaitPush:
			happened = current.HeadSHA != base.HeadSHA
		case WaitMerge:
			happened = current.State != base.State || current.Merged != base.Merged
		}
		if happened {
			fired = append(fired, event)
		}
	}
	return fired
}
