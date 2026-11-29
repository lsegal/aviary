package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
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
// about.
type stateFeed struct {
	mu     sync.Mutex
	issues map[int]*feedState
	// since is the newest updated_at the repository's listing has shown;
	// zero until its first listing.
	since time.Time
	// listed is when the listing was last read.
	listed time.Time
}

type feedState struct {
	state OriginatingWorkState
	err   error
	// read is when the issue was last read in full; zero until then.
	read time.Time
	// checked is when the issue was last confirmed current, by a full read
	// or by a listing that showed nothing changed for it.
	checked time.Time
	used    time.Time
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

// sharedWorkState answers repo#number's state from the repository's batched
// read. Once the last check is older than stateFeedRefresh, one listing of
// the repository's recently updated issues and pull requests decides which
// watched issues changed, and only those are read again; fresh rereads
// number at once.
func (r *ghREST) sharedWorkState(ctx context.Context, g GHCLI, repo string, number int, fresh bool) (OriginatingWorkState, error) {
	feed := r.stateFeed(repo)
	feed.mu.Lock()
	defer feed.mu.Unlock()
	now := r.now()
	issue := feed.issues[number]
	if issue == nil {
		issue = &feedState{}
		feed.issues[number] = issue
	}
	issue.used = now
	if !fresh && !issue.checked.IsZero() && now.Sub(issue.checked) < stateFeedRefresh {
		return issue.state, issue.err
	}
	for key, other := range feed.issues {
		if now.Sub(other.used) > stateFeedIdle {
			delete(feed.issues, key)
		}
	}
	stale := map[int]bool{}
	if fresh || issue.read.IsZero() {
		stale[number] = true
	}
	listed := false
	if now.Sub(feed.listed) >= stateFeedRefresh {
		changed, err := g.changedWorkStates(ctx, repo, feed)
		switch {
		case restRateLimited(err):
			return OriginatingWorkState{}, err
		case err != nil:
			// Without a listing, only the issue asked about is read.
			stale[number] = true
		default:
			feed.listed, listed = now, true
			for key := range changed {
				stale[key] = true
			}
		}
	}
	numbers := make([]int, 0, len(feed.issues))
	for key, other := range feed.issues {
		if stale[key] || other.read.IsZero() || now.Sub(other.read) >= stateFeedFullRefresh {
			numbers = append(numbers, key)
		} else if listed {
			// The listing showed nothing that changes this issue.
			other.checked = now
		}
	}
	slices.Sort(numbers)
	for _, key := range numbers {
		state, err := g.restWorkState(ctx, repo, key)
		if restRateLimited(err) {
			if key == number {
				return OriginatingWorkState{}, err
			}
			continue
		}
		other := feed.issues[key]
		other.state, other.err, other.read, other.checked = state, err, now, now
	}
	return issue.state, issue.err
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
