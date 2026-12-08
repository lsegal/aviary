package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// Every running job's watch reads its issue's state on each tick: the issue,
// its timeline, and every pull request that closes it, three or more REST
// requests per job. The state feed batches those reads (issue #1699): a
// repository's watches share one REST listing of its recently updated issues
// and pull requests, read through `gh api` with an ETag so an unchanged
// repository costs a free 304, and only the watched issues that listing shows
// changed, or that a changed pull request now closes, are read again.

const (
	// stateFeedRefresh is how long a repository's batched state read answers
	// the watches that ask for it before it is read again.
	stateFeedRefresh = 10 * time.Second
	// stateFeedFullRefresh rereads a watched issue in full at least this
	// often, which catches what the repository's listing cannot show, such
	// as a pull request in another repository that closes it.
	stateFeedFullRefresh = 5 * time.Minute
	// stateFeedIdle forgets an issue no watch has asked about for this long.
	stateFeedIdle = 30 * time.Minute
	// stateFeedPage is how many recently updated issues and pull requests
	// one listing reads.
	stateFeedPage = 100
)

// workStateRead is how an OriginatingWorkState call may be answered.
type workStateRead int

const (
	// workStateShared accepts the repository's batched read when it is
	// younger than stateFeedRefresh.
	workStateShared workStateRead = iota + 1
	// workStateSharedFresh rereads the issue now, as a watch nudged by a
	// webhook delivery needs the change that delivery reports.
	workStateSharedFresh
)

type workStateReadKey struct{}

// withSharedWorkState marks ctx's OriginatingWorkState reads as an issue
// watch's, which the repository's batched state read answers. fresh asks for
// the issue to be reread instead of reused.
func withSharedWorkState(ctx context.Context, fresh bool) context.Context {
	mode := workStateShared
	if fresh {
		mode = workStateSharedFresh
	}
	return context.WithValue(ctx, workStateReadKey{}, mode)
}

func sharedWorkStateRead(ctx context.Context) workStateRead {
	mode, _ := ctx.Value(workStateReadKey{}).(workStateRead)
	return mode
}

// stateFeed holds the batched state of the issues a repository's watches ask
// about. Its lock is held for the listing every watch shares, never while an
// issue is read, so the watches read their own issues at the same time
// (issue #2569).
type stateFeed struct {
	mu     sync.Mutex
	issues map[int]*feedState
	// since is the newest updated_at the repository's listing has shown;
	// zero until its first listing.
	since time.Time
	// listed is when the listing was last read.
	listed time.Time
}

// feedState is one issue of a stateFeed. The feed's lock guards its fields.
type feedState struct {
	// reading is held while the issue is read, so callers asking for it at
	// the same time share one read. It is taken before the feed's lock.
	reading sync.Mutex
	state   OriginatingWorkState
	err     error
	// stale is set when the issue must be read again whatever its age.
	stale bool
	// read is when the issue was last read in full; zero until then.
	read time.Time
	// checked is when the issue was last confirmed current, by a full read
	// or by a listing that showed nothing changed for it.
	checked time.Time
	used    time.Time
}

// due reports whether the issue must be read in full.
func (s *feedState) due(now time.Time) bool {
	return s.stale || s.read.IsZero() || now.Sub(s.read) >= stateFeedFullRefresh
}

func (r *ghREST) stateFeed(repo string) *stateFeed {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := strings.ToLower(repo)
	feed := r.states[key]
	if feed == nil {
		feed = &stateFeed{issues: map[int]*feedState{}}
		r.states[key] = feed
	}
	return feed
}

// stateRequest asks for the state of repo#number, which feed holds.
type stateRequest struct {
	repo   string
	number int
	feed   *stateFeed
}

// sharedWorkState answers repo#number's state from the repository's batched
// read. Once the last check is older than stateFeedRefresh, one listing of
// the repository's recently updated issues and pull requests decides which
// watched issues changed, and each of those is read again when its own watch
// asks for it; fresh rereads number at once.
func (r *ghREST) sharedWorkState(ctx context.Context, g GHCLI, repo string, number int, fresh bool) (OriginatingWorkState, error) {
	feed := r.stateFeed(repo)
	request := stateRequest{repo: repo, number: number, feed: feed}
	issue, due, err := r.checkWorkState(ctx, g, request, fresh)
	if err != nil {
		return OriginatingWorkState{}, err
	}
	if due {
		return r.readWorkState(ctx, g, request, issue)
	}
	feed.mu.Lock()
	defer feed.mu.Unlock()
	return issue.state, issue.err
}

// checkWorkState finds the requested issue in its feed, rereading the
// repository's listing when it is old, and reports whether the issue must be read in full.
func (r *ghREST) checkWorkState(ctx context.Context, g GHCLI, request stateRequest, fresh bool) (issue *feedState, due bool, err error) {
	feed := request.feed
	feed.mu.Lock()
	defer feed.mu.Unlock()
	now := r.now()
	issue = feed.issues[request.number]
	if issue == nil {
		issue = &feedState{}
		feed.issues[request.number] = issue
	}
	issue.used = now
	issue.stale = issue.stale || fresh
	if !issue.stale && !issue.checked.IsZero() && now.Sub(issue.checked) < stateFeedRefresh {
		return issue, false, nil
	}
	for key, other := range feed.issues {
		if now.Sub(other.used) > stateFeedIdle {
			delete(feed.issues, key)
		}
	}
	if now.Sub(feed.listed) >= stateFeedRefresh {
		changed, err := g.changedWorkStates(ctx, request.repo, feed)
		switch {
		case restRateLimited(err):
			return nil, false, err
		case err != nil:
			// Without a listing, only the issue asked about is read.
			issue.stale = true
		default:
			feed.listed = now
			for key, other := range feed.issues {
				if changed[key] {
					other.stale = true
				} else if !other.due(now) {
					// The listing showed nothing that changes this issue.
					other.checked = now
				}
			}
		}
	}
	return issue, issue.due(now), nil
}

// readWorkState reads issue in full, unless another caller did while this one
// waited for it.
func (r *ghREST) readWorkState(ctx context.Context, g GHCLI, request stateRequest, issue *feedState) (OriginatingWorkState, error) {
	feed := request.feed
	issue.reading.Lock()
	defer issue.reading.Unlock()
	feed.mu.Lock()
	now := r.now()
	if !issue.due(now) {
		defer feed.mu.Unlock()
		return issue.state, issue.err
	}
	// Cleared before the read, so a change listed while it runs asks for
	// another.
	issue.stale = false
	feed.mu.Unlock()

	state, err := g.restWorkState(ctx, request.repo, request.number)

	feed.mu.Lock()
	defer feed.mu.Unlock()
	if restRateLimited(err) || ctx.Err() != nil {
		// Not an answer about the issue, so the next caller reads it.
		issue.stale = true
		return state, err
	}
	issue.state, issue.err, issue.read, issue.checked = state, err, now, now
	return state, err
}

// changedWorkStates reads repo's most recently updated issues and pull
// requests in one `gh api` listing, which the shared REST state serves with
// an ETag, and returns the watched issues in feed whose state may have
// changed since the last listing: the issue itself was updated, or an updated
// pull request closes it or was already its work. A listing that cannot
// reach back to the last one marks every watched issue changed.
func (g GHCLI) changedWorkStates(ctx context.Context, repo string, feed *stateFeed) (map[int]bool, error) {
	path := fmt.Sprintf("repos/%s/issues?state=all&sort=updated&direction=desc&per_page=%d", repo, stateFeedPage)
	output, err := g.run(ctx, "api", path)
	if err != nil {
		return nil, fmt.Errorf("list updated issues in %s: %w: %s", repo, err, strings.TrimSpace(string(output)))
	}
	var items []struct {
		Number      int       `json:"number"`
		Body        string    `json:"body"`
		UpdatedAt   time.Time `json:"updated_at"`
		PullRequest *struct{} `json:"pull_request"`
	}
	if err := json.Unmarshal(output, &items); err != nil {
		return nil, fmt.Errorf("decode updated issues in %s: %w", repo, err)
	}
	changed := map[int]bool{}
	since := feed.since
	if since.IsZero() || (len(items) >= stateFeedPage && items[len(items)-1].UpdatedAt.After(since)) {
		// The first listing has nothing to compare with, and a full page
		// newer than the last listing may have skipped updates past it.
		for number := range feed.issues {
			changed[number] = true
		}
	}
	for _, item := range items {
		if item.UpdatedAt.After(feed.since) {
			feed.since = item.UpdatedAt
		}
		if !item.UpdatedAt.After(since) {
			continue
		}
		if feed.issues[item.Number] != nil {
			changed[item.Number] = true
		}
		if item.PullRequest == nil {
			continue
		}
		for number, watched := range feed.issues {
			if closesIssue(item.Body, repo, repo, number) || workIncludes(watched.state, repo, item.Number) {
				changed[number] = true
			}
		}
	}
	return changed, nil
}

// workIncludes reports whether state already counts pull request repo#number
// as the issue's work.
func workIncludes(state OriginatingWorkState, repo string, number int) bool {
	for _, pullRequest := range state.PullRequests {
		if pullRequest.Number == number && strings.EqualFold(pullRequest.Repository, repo) {
			return true
		}
	}
	return false
}
