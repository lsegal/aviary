package projects

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

// Every running job's watch reads its issue's state on each tick: the issue,
// its timeline, and every pull request that closes it, three or more REST
// requests per job. The state feed batches those reads (issue #1699): a
// watch's read is answered from one GraphQL query per repository covering
// every issue the repository's watches ask about, and watches that ask within
// stateFeedRefresh of each other share it. GraphQL's budget is separate from
// REST's, so the closure check keeps working while REST is exhausted.

const (
	// stateFeedRefresh is how long a repository's batched state read answers
	// the watches that ask for it before it is read again.
	stateFeedRefresh = 10 * time.Second
	// stateFeedIdle forgets an issue no watch has asked about for this long.
	stateFeedIdle = 30 * time.Minute
	// stateBatchSize bounds how many issues one GraphQL query reads, so a
	// repository with many jobs stays within GitHub's query limits.
	stateBatchSize = 50
)

// workStateRead is how an OriginatingWorkState call may be answered.
type workStateRead int

const (
	// workStateShared accepts the repository's batched read when it is
	// younger than stateFeedRefresh.
	workStateShared workStateRead = iota + 1
	// workStateSharedFresh rereads the repository's batch now, as a watch
	// nudged by a webhook delivery needs the change that delivery reports.
	workStateSharedFresh
)

type workStateReadKey struct{}

// withSharedWorkState marks ctx's OriginatingWorkState reads as an issue
// watch's, which the repository's batched state read answers. fresh asks for
// the batch to be reread instead of reused.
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
}

type feedState struct {
	state OriginatingWorkState
	err   error
	// read is when the batch that produced state ran; zero until the issue's
	// first batch.
	read time.Time
	used time.Time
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
// read, rereading every watched issue in one query when the last read is
// older than stateFeedRefresh or fresh is set.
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
	if !fresh && !issue.read.IsZero() && now.Sub(issue.read) < stateFeedRefresh {
		return issue.state, issue.err
	}
	numbers := make([]int, 0, len(feed.issues))
	for key, other := range feed.issues {
		if now.Sub(other.used) > stateFeedIdle {
			delete(feed.issues, key)
			continue
		}
		numbers = append(numbers, key)
	}
	slices.Sort(numbers)
	results, err := g.graphQLWorkStates(ctx, repo, numbers)
	if err != nil {
		return OriginatingWorkState{}, err
	}
	for key, result := range results {
		if other := feed.issues[key]; other != nil {
			other.state, other.err, other.read = result.state, result.err, now
		}
	}
	return issue.state, issue.err
}

// workStateResult is one issue's share of a batched state read.
type workStateResult struct {
	state OriginatingWorkState
	err   error
}

// graphQLPullRequest is the part of a pull request OriginatingWorkState
// reports, as GraphQL returns it.
type graphQLPullRequest struct {
	Number             int        `json:"number"`
	State              string     `json:"state"`
	Body               string     `json:"body"`
	IsDraft            bool       `json:"isDraft"`
	MergedAt           *time.Time `json:"mergedAt"`
	Additions          int        `json:"additions"`
	Deletions          int        `json:"deletions"`
	HeadRefOid         string     `json:"headRefOid"`
	BaseRefName        string     `json:"baseRefName"`
	TotalCommentsCount int        `json:"totalCommentsCount"`
	MergeCommit        *struct {
		Oid string `json:"oid"`
	} `json:"mergeCommit"`
	Repository struct {
		NameWithOwner string `json:"nameWithOwner"`
	} `json:"repository"`
	BaseRepository *struct {
		DefaultBranchRef *struct {
			Name string `json:"name"`
		} `json:"defaultBranchRef"`
	} `json:"baseRepository"`
}

func (p graphQLPullRequest) workState(repo string) PullRequestWorkState {
	state := PullRequestWorkState{Repository: repo, Number: p.Number, State: strings.ToLower(p.State), Merged: p.MergedAt != nil, Additions: p.Additions, Deletions: p.Deletions, IsDraft: p.IsDraft, HeadSHA: p.HeadRefOid, Comments: p.TotalCommentsCount}
	if state.State == "merged" {
		// GraphQL reports a merged pull request as MERGED; REST, whose
		// states the rest of Projects compares, as closed.
		state.State = "closed"
	}
	if p.MergedAt != nil {
		state.MergedAt = *p.MergedAt
		if p.MergeCommit != nil {
			state.MergeCommitSHA = p.MergeCommit.Oid
		}
	}
	if p.BaseRepository != nil && p.BaseRepository.DefaultBranchRef != nil {
		defaultBranch := p.BaseRepository.DefaultBranchRef.Name
		state.Stacked = p.BaseRefName != "" && defaultBranch != "" && p.BaseRefName != defaultBranch
	}
	state.TasksDone, state.TasksTotal = core.ChecklistProgress(p.Body)
	return state
}

type graphQLWorkItem struct {
	State    string `json:"state"`
	Body     string `json:"body"`
	Comments struct {
		TotalCount int `json:"totalCount"`
	} `json:"comments"`
	TimelineItems struct {
		Nodes []struct {
			Source *graphQLPullRequest `json:"source"`
		} `json:"nodes"`
		PageInfo struct {
			HasNextPage bool   `json:"hasNextPage"`
			EndCursor   string `json:"endCursor"`
		} `json:"pageInfo"`
	} `json:"timelineItems"`
}

const graphQLPullRequestFragment = `fragment WorkPull on PullRequest{number state body isDraft mergedAt additions deletions headRefOid baseRefName totalCommentsCount mergeCommit{oid} repository{nameWithOwner} baseRepository{defaultBranchRef{name}}}`

// graphQLWorkStatesQuery reads the state and the cross-referencing pull
// requests of each issue in cursors, aliased by number, continuing each
// timeline after its cursor when one is set.
func graphQLWorkStatesQuery(cursors map[int]string) string {
	numbers := make([]int, 0, len(cursors))
	for number := range cursors {
		numbers = append(numbers, number)
	}
	slices.Sort(numbers)
	var b strings.Builder
	b.WriteString(`query($owner:String!,$name:String!){repository(owner:$owner,name:$name){`)
	for _, number := range numbers {
		after := ""
		if cursor := cursors[number]; cursor != "" {
			quoted, _ := json.Marshal(cursor)
			after = ",after:" + string(quoted)
		}
		fields := `state body comments{totalCount} timelineItems(itemTypes:[CROSS_REFERENCED_EVENT],first:100` + after + `){nodes{... on CrossReferencedEvent{source{... on PullRequest{...WorkPull}}}} pageInfo{hasNextPage endCursor}}`
		fmt.Fprintf(&b, `i%d:issueOrPullRequest(number:%d){... on Issue{%s} ... on PullRequest{%s}}`, number, number, fields, fields)
	}
	b.WriteString(`}}` + graphQLPullRequestFragment)
	return b.String()
}

// graphQLWorkStates reads the OriginatingWorkState of each of numbers in repo
// in one GraphQL query per stateBatchSize issues, following any timeline
// with more than a page of cross-references in further rounds that read only
// those issues. An issue GitHub could not resolve is answered with an error of
// its own; the error returned is for a read that failed as a whole.
func (g GHCLI) graphQLWorkStates(ctx context.Context, repo string, numbers []int) (map[int]workStateResult, error) {
	results := make(map[int]workStateResult, len(numbers))
	for start := 0; start < len(numbers); start += stateBatchSize {
		batch := numbers[start:min(start+stateBatchSize, len(numbers))]
		if err := g.graphQLWorkStateBatch(ctx, repo, batch, results); err != nil {
			return nil, err
		}
	}
	return results, nil
}

func (g GHCLI) graphQLWorkStateBatch(ctx context.Context, repo string, numbers []int, results map[int]workStateResult) error {
	owner, name, _ := strings.Cut(repo, "/")
	cursors := make(map[int]string, len(numbers))
	for _, number := range numbers {
		cursors[number] = ""
	}
	states := map[int]*OriginatingWorkState{}
	seen := map[string]bool{}
	for len(cursors) > 0 {
		output, runErr := g.run(ctx, "api", "graphql", "-f", "query="+graphQLWorkStatesQuery(cursors), "-f", "owner="+owner, "-f", "name="+name)
		// gh exits nonzero when any alias failed, such as an issue number
		// that does not exist, and still prints the other aliases' data
		// first; only that leading JSON document is decoded.
		var data struct {
			Data struct {
				Repository map[string]*graphQLWorkItem `json:"repository"`
			} `json:"data"`
			Errors []struct {
				Path    []any  `json:"path"`
				Message string `json:"message"`
			} `json:"errors"`
		}
		decodeErr := json.NewDecoder(bytes.NewReader(output)).Decode(&data)
		if decodeErr != nil || data.Data.Repository == nil {
			if runErr != nil {
				return fmt.Errorf("read issue state in %s through GraphQL: %w: %s", repo, runErr, strings.TrimSpace(string(output)))
			}
			return fmt.Errorf("decode GraphQL issue state in %s: %v", repo, decodeErr)
		}
		failures := map[string]string{}
		for _, failure := range data.Errors {
			if len(failure.Path) > 1 {
				if alias, ok := failure.Path[1].(string); ok {
					failures[alias] = failure.Message
				}
			}
		}
		next := map[int]string{}
		for number := range cursors {
			alias := "i" + strconv.Itoa(number)
			item := data.Data.Repository[alias]
			if item == nil {
				reason := cmp.Or(failures[alias], "no such issue or pull request")
				results[number] = workStateResult{err: fmt.Errorf("read issue #%d state through GraphQL: %s", number, reason)}
				delete(states, number)
				continue
			}
			state := states[number]
			if state == nil {
				state = &OriginatingWorkState{IssueState: strings.ToLower(item.State), IssueBody: item.Body, IssueComments: item.Comments.TotalCount}
				if state.IssueState == "merged" {
					state.IssueState = "closed"
				}
				states[number] = state
			}
			for _, node := range item.TimelineItems.Nodes {
				pullRequest := node.Source
				if pullRequest == nil || pullRequest.Number <= 0 {
					continue
				}
				pullRepo := pullRequest.Repository.NameWithOwner
				if !validRepo(pullRepo) {
					pullRepo = repo
				}
				key := fmt.Sprintf("%d %s#%d", number, strings.ToLower(pullRepo), pullRequest.Number)
				if seen[key] || !closesIssue(pullRequest.Body, pullRepo, repo, number) {
					continue
				}
				seen[key] = true
				state.PullRequests = append(state.PullRequests, pullRequest.workState(pullRepo))
			}
			if page := item.TimelineItems.PageInfo; page.HasNextPage && page.EndCursor != "" {
				next[number] = page.EndCursor
			}
		}
		cursors = next
	}
	for number, state := range states {
		results[number] = workStateResult{state: *state}
	}
	return nil
}
