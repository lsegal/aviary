package projects

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

// GitHub's REST core limit is 5000 requests an hour per user, and every job a
// watch runs reads its issue, its pull requests and their comments on each
// tick. ghREST is what keeps that within budget (issue #1693): it sends every
// authenticated read as a conditional request, so an unchanged resource costs
// nothing, reads the rate-limit headers off every response, stops calling
// REST once the budget is spent until it resets, and serves comment lists from
// one repository-wide listing per repository instead of one per issue.

// errGitHubRateLimited reports a GitHub read refused, or not made at all,
// because the token's rate limit is spent.
var errGitHubRateLimited = errors.New("GitHub rate limit exhausted")

// rateLimitError is errGitHubRateLimited for one resource with its reset.
type rateLimitError struct {
	resource string
	reset    time.Time
}

func (e *rateLimitError) Error() string {
	if e.reset.IsZero() {
		return fmt.Sprintf("GitHub %s rate limit exhausted", restResourceName(e.resource))
	}
	return fmt.Sprintf("GitHub %s rate limit exhausted until %s", restResourceName(e.resource), e.reset.Local().Format("15:04"))
}

func (e *rateLimitError) Is(target error) bool { return target == errGitHubRateLimited }

func restResourceName(resource string) string {
	if resource == "core" || resource == "" {
		return "REST"
	}
	return resource
}

// restRateLimited reports whether err is a refusal ghREST recorded.
func restRateLimited(err error) bool { return errors.Is(err, errGitHubRateLimited) }

const (
	// restCacheEntries bounds how many responses are kept for conditional
	// requests. Each watched issue needs a handful.
	restCacheEntries = 4000
	// commentFeedRefresh is how often a repository's comment listing is
	// reread. Every job's watch asks on its own tick; those that ask within
	// this window share one read.
	commentFeedRefresh = 10 * time.Second
	// commentFeedSkew starts a repository's listing this long before the
	// first issue was read from it, so a comment posted while that read was
	// in flight, or stamped by a clock slightly behind ours, is not missed.
	commentFeedSkew = time.Minute
	// commentFeedIdle forgets an issue nobody has asked about for this long.
	commentFeedIdle = 30 * time.Minute
	// secondaryRateLimitBackoff is how long REST rests after a secondary
	// rate limit, which reports no reset of its own.
	secondaryRateLimitBackoff = time.Minute
)

// restBudget is one rate-limit resource as GitHub last reported it.
type restBudget struct {
	limit, remaining int
	reset            time.Time
	known            bool
}

type restCacheEntry struct {
	etag, link string
	body       []byte
	used       time.Time
}

// apiCounts tallies the GitHub requests made since the last poll summary.
type apiCounts struct {
	REST, NotModified, GraphQL, Skipped int64
}

// ghREST is the state shared by every copy of a GHCLI (it is passed by
// value) for its authenticated `gh api` reads. Its zero value is not used;
// newGHREST builds one, and a GHCLI without one behaves as before.
type ghREST struct {
	mu      sync.Mutex
	cache   map[string]*restCacheEntry
	budgets map[string]restBudget
	feeds   map[string]*commentFeed
	states  map[string]*stateFeed

	rest, notModified, graphql, skipped atomic.Int64

	now func() time.Time
}

func newGHREST() *ghREST {
	return &ghREST{cache: map[string]*restCacheEntry{}, budgets: map[string]restBudget{}, feeds: map[string]*commentFeed{}, states: map[string]*stateFeed{}, now: time.Now}
}

// takeCounts returns the requests counted since the last call and resets them.
func (r *ghREST) takeCounts() apiCounts {
	if r == nil {
		return apiCounts{}
	}
	return apiCounts{REST: r.rest.Swap(0), NotModified: r.notModified.Swap(0), GraphQL: r.graphql.Swap(0), Skipped: r.skipped.Swap(0)}
}

// restResource names the rate-limit resource a REST path spends.
func restResource(path string) string {
	if strings.HasPrefix(strings.TrimPrefix(path, "/"), "search/") {
		return "search"
	}
	return "core"
}

// exhausted returns the refusal for resource while its budget is spent and
// not reset yet, or nil.
func (r *ghREST) exhausted(resource string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	budget := r.budgets[resource]
	if !budget.known || budget.remaining > 0 || !r.now().Before(budget.reset) {
		return nil
	}
	return &rateLimitError{resource: resource, reset: budget.reset}
}

// record stores the budget a response's headers report.
func (r *ghREST) record(header map[string]string) {
	remaining, err := strconv.Atoi(header["x-ratelimit-remaining"])
	if err != nil {
		return
	}
	limit, _ := strconv.Atoi(header["x-ratelimit-limit"])
	resetUnix, _ := strconv.ParseInt(header["x-ratelimit-reset"], 10, 64)
	resource := header["x-ratelimit-resource"]
	if resource == "" {
		resource = "core"
	}
	budget := restBudget{limit: limit, remaining: remaining, known: true}
	if resetUnix > 0 {
		budget.reset = time.Unix(resetUnix, 0)
	}
	r.mu.Lock()
	r.budgets[resource] = budget
	r.mu.Unlock()
}

// markExhausted records a rate-limit refusal whose headers were not read.
func (r *ghREST) markExhausted(resource string, reset time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	budget := r.budgets[resource]
	budget.known, budget.remaining = true, 0
	if reset.After(budget.reset) || !r.now().Before(budget.reset) {
		budget.reset = reset
	}
	r.budgets[resource] = budget
}

// status is the core budget as the boards show it.
func (r *ghREST) status() core.GitHubRateLimit {
	if r == nil {
		return core.GitHubRateLimit{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	budget := r.budgets["core"]
	if !budget.known {
		return core.GitHubRateLimit{}
	}
	status := core.GitHubRateLimit{Limit: budget.limit, Remaining: budget.remaining, Reset: budget.reset}
	if !r.now().Before(budget.reset) {
		// The window reset since GitHub last reported it.
		status.Remaining, status.Reset = budget.limit, time.Time{}
		return status
	}
	status.Limited = budget.remaining <= 0
	return status
}

// backoffFactor is how many times slower than configured polling runs for
// the core budget left: 1 normally, 2 under a quarter left, 4 under a tenth
// or while exhausted.
func (r *ghREST) backoffFactor() int {
	status := r.status()
	if status.Limited {
		return 4
	}
	if status.Limit <= 0 || status.Reset.IsZero() {
		return 1
	}
	switch left := float64(status.Remaining) / float64(status.Limit); {
	case left < 0.1:
		return 4
	case left < 0.25:
		return 2
	}
	return 1
}

// conditionalGET reports whether args are a plain `gh api PATH` read, with
// or without --paginate, that conditional requests can serve.
func conditionalGET(args []string) (path string, paginate, ok bool) {
	if len(args) < 2 || args[0] != "api" || strings.HasPrefix(args[1], "-") || args[1] == "graphql" {
		return "", false, false
	}
	for _, arg := range args[2:] {
		if arg != "--paginate" {
			return "", false, false
		}
		paginate = true
	}
	return args[1], paginate, true
}

// restPath is the `gh api` path argument of args, when args call a REST
// endpoint.
func restPath(args []string) (string, bool) {
	if len(args) < 2 || args[0] != "api" {
		return "", false
	}
	for _, arg := range args[1:] {
		if !strings.HasPrefix(arg, "-") {
			if arg == "graphql" {
				return "", false
			}
			return arg, true
		}
	}
	return "", false
}

// do runs a `gh api` call through the shared REST state. handled is false
// for calls it leaves to the plain runner, such as anything that is not
// `gh api`.
func (r *ghREST) do(ctx context.Context, g GHCLI, args []string) (output []byte, handled bool, err error) {
	if len(args) > 1 && args[0] == "api" && args[1] == "graphql" {
		r.graphql.Add(1)
		return nil, false, nil
	}
	path, isREST := restPath(args)
	if !isREST || path == "rate_limit" {
		// The rate_limit endpoint is free.
		return nil, false, nil
	}
	resource := restResource(path)
	if err := r.exhausted(resource); err != nil {
		r.skipped.Add(1)
		return nil, true, err
	}
	if path, paginate, ok := conditionalGET(args); ok {
		output, err = r.get(ctx, g, path, paginate)
		return output, true, err
	}
	r.rest.Add(1)
	output, err = g.rawRun(ctx, args...)
	if err != nil {
		err = r.refusal(ctx, g, resource, output, err)
	}
	return output, true, err
}

// refusal turns a failed call's error into a rateLimitError when GitHub
// refused it for the rate limit, recording the budget as spent, and returns
// any other error unchanged.
func (r *ghREST) refusal(ctx context.Context, g GHCLI, resource string, output []byte, err error) error {
	text := strings.ToLower(string(output))
	switch {
	case strings.Contains(text, "secondary rate limit"):
		reset := r.now().Add(secondaryRateLimitBackoff)
		r.markExhausted(resource, reset)
		return fmt.Errorf("%w: %s", &rateLimitError{resource: resource, reset: reset}, strings.TrimSpace(string(output)))
	case strings.Contains(text, "rate limit exceeded"):
		reset := r.readReset(ctx, g, resource)
		r.markExhausted(resource, reset)
		return &rateLimitError{resource: resource, reset: reset}
	}
	return err
}

// readReset asks the free rate_limit endpoint when resource resets, falling
// back to a minute from now.
func (r *ghREST) readReset(ctx context.Context, g GHCLI, resource string) time.Time {
	r.mu.Lock()
	known := r.budgets[resource]
	r.mu.Unlock()
	if known.known && known.remaining <= 0 && known.reset.After(r.now()) {
		return known.reset
	}
	output, err := g.rawRun(ctx, "api", "rate_limit")
	if err == nil {
		var limits struct {
			Resources map[string]struct {
				Limit     int   `json:"limit"`
				Remaining int   `json:"remaining"`
				Reset     int64 `json:"reset"`
			} `json:"resources"`
		}
		if json.Unmarshal(output, &limits) == nil {
			if budget, ok := limits.Resources[resource]; ok && budget.Reset > 0 {
				return time.Unix(budget.Reset, 0)
			}
		}
	}
	return r.now().Add(secondaryRateLimitBackoff)
}

// get reads path, following its pages when paginate is set, with each page
// sent as a conditional request against the copy cached from the last read.
// A 304 Not Modified does not count against the rate limit and is answered
// from that copy.
func (r *ghREST) get(ctx context.Context, g GHCLI, path string, paginate bool) ([]byte, error) {
	var pages []json.RawMessage
	page := path
	for {
		body, link, err := r.getPage(ctx, g, page)
		if err != nil {
			return body, err
		}
		if !paginate {
			return body, nil
		}
		next := nextPageURL(link)
		trimmed := bytes.TrimSpace(body)
		if len(trimmed) == 0 || trimmed[0] != '[' {
			if next == "" && pages == nil {
				return body, nil
			}
			// An object listing, such as search results, is merged the way
			// gh merges it.
			return g.rawRun(ctx, "api", path, "--paginate")
		}
		var items []json.RawMessage
		if err := json.Unmarshal(trimmed, &items); err != nil {
			return body, err
		}
		pages = append(pages, items...)
		if next == "" {
			break
		}
		page = strings.TrimPrefix(next, "https://api.github.com/")
	}
	if pages == nil {
		pages = []json.RawMessage{}
	}
	return json.Marshal(pages)
}

// getPage reads one page, returning its body and Link header.
func (r *ghREST) getPage(ctx context.Context, g GHCLI, path string) ([]byte, string, error) {
	r.mu.Lock()
	cached := r.cache[path]
	var etag string
	if cached != nil {
		etag = cached.etag
	}
	r.mu.Unlock()
	args := []string{"api", "-i", path}
	if etag != "" {
		args = append(args, "-H", "If-None-Match: "+etag)
	}
	output, runErr := g.rawRun(ctx, args...)
	status, header, body := parseIncludedResponse(output)
	r.record(header)
	if status == 304 && cached != nil {
		r.notModified.Add(1)
		r.mu.Lock()
		cached.used = r.now()
		body, link := cached.body, cached.link
		r.mu.Unlock()
		return body, link, nil
	}
	r.rest.Add(1)
	if runErr != nil {
		if status == 403 || status == 429 {
			if err := r.refusal(ctx, g, restResource(path), output, runErr); restRateLimited(err) {
				return nil, "", err
			}
		}
		if status == 0 {
			// Not an HTTP answer at all, such as a timeout; the raw output is
			// all there is to describe it.
			return output, "", runErr
		}
		return body, "", runErr
	}
	if status == 0 {
		// gh printed no status line; the output is the body.
		return output, "", nil
	}
	if etag := header["etag"]; etag != "" {
		r.store(path, &restCacheEntry{etag: etag, link: header["link"], body: body, used: r.now()})
	}
	return body, header["link"], nil
}

// store caches entry under path, evicting the least recently used entries
// beyond restCacheEntries.
func (r *ghREST) store(path string, entry *restCacheEntry) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cache[path] = entry
	if len(r.cache) <= restCacheEntries {
		return
	}
	type aged struct {
		path string
		used time.Time
	}
	all := make([]aged, 0, len(r.cache))
	for key, value := range r.cache {
		all = append(all, aged{key, value.used})
	}
	slices.SortFunc(all, func(a, b aged) int { return a.used.Compare(b.used) })
	for _, old := range all[:len(all)-restCacheEntries] {
		delete(r.cache, old.path)
	}
}

// parseIncludedResponse splits `gh api -i` output into its status code,
// lower-cased headers and body. A status of 0 means the output had no
// status line.
func parseIncludedResponse(output []byte) (int, map[string]string, []byte) {
	header := map[string]string{}
	if !bytes.HasPrefix(output, []byte("HTTP/")) {
		return 0, header, output
	}
	head, body := output, []byte(nil)
	if i := bytes.Index(output, []byte("\r\n\r\n")); i >= 0 {
		head, body = output[:i], output[i+4:]
	} else if i := bytes.Index(output, []byte("\n\n")); i >= 0 {
		head, body = output[:i], output[i+2:]
	}
	lines := strings.Split(strings.ReplaceAll(string(head), "\r\n", "\n"), "\n")
	status := 0
	if fields := strings.Fields(lines[0]); len(fields) >= 2 {
		status, _ = strconv.Atoi(fields[1])
	}
	for _, line := range lines[1:] {
		name, value, ok := strings.Cut(line, ":")
		if ok {
			header[strings.ToLower(strings.TrimSpace(name))] = strings.TrimSpace(value)
		}
	}
	return status, header, body
}

// commentFeed serves the comments of the issues and pull requests a
// repository's jobs watch from one repository-wide listing of the comments
// updated since its cursor, so a poll costs one request per repository
// rather than one per job. Each issue is read in full once, the first time
// it is asked about; later changes reach it through the listing.
type commentFeed struct {
	mu      sync.Mutex
	since   time.Time
	fetched time.Time
	issues  map[int]*feedIssue
}

type feedIssue struct {
	comments map[int64]Comment
	used     time.Time
}

// commentFeedKind is one of the two repository-wide comment listings.
type commentFeedKind struct {
	// list is the repository-wide listing, and item the per-issue one,
	// under repos/OWNER/REPO/.
	list, item string
	// numberField is the JSON field naming the issue or pull request a
	// comment belongs to.
	numberField string
}

var (
	conversationFeed = commentFeedKind{list: "issues/comments", item: "issues/%d/comments", numberField: "issue_url"}
	reviewFeed       = commentFeedKind{list: "pulls/comments", item: "pulls/%d/comments", numberField: "pull_request_url"}
)

type feedComment struct {
	ID             int64     `json:"id"`
	HTMLURL        string    `json:"html_url"`
	Body           string    `json:"body"`
	IssueURL       string    `json:"issue_url"`
	PullRequestURL string    `json:"pull_request_url"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	User           struct {
		Login string `json:"login"`
	} `json:"user"`
}

func (c feedComment) comment() Comment {
	return Comment{Body: c.Body, Author: c.User.Login, CreatedAt: c.CreatedAt, ID: c.ID, URL: c.HTMLURL}
}

func (c feedComment) number(kind commentFeedKind) int {
	source := c.IssueURL
	if kind.numberField == "pull_request_url" {
		source = c.PullRequestURL
	}
	number, err := strconv.Atoi(source[strings.LastIndex(source, "/")+1:])
	if err != nil {
		return 0
	}
	return number
}

func (r *ghREST) feed(repo string, kind commentFeedKind) *commentFeed {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := kind.list + "\x00" + strings.ToLower(repo)
	feed := r.feeds[key]
	if feed == nil {
		feed = &commentFeed{issues: map[int]*feedIssue{}}
		r.feeds[key] = feed
	}
	return feed
}

// feedComments lists repo#number's comments of kind, oldest first, from the
// repository's shared feed.
func (r *ghREST) feedComments(ctx context.Context, g GHCLI, repo string, number int, kind commentFeedKind) ([]Comment, error) {
	feed := r.feed(repo, kind)
	feed.mu.Lock()
	defer feed.mu.Unlock()
	now := r.now()
	issue := feed.issues[number]
	if issue == nil {
		if feed.since.IsZero() {
			// The cursor is set before the first full read, so nothing
			// posted while it runs falls between the two.
			feed.since, feed.fetched = now.Add(-commentFeedSkew), now
		}
		var raw []feedComment
		output, err := g.run(ctx, "api", fmt.Sprintf("repos/%s/"+kind.item, repo, number), "--paginate")
		if err != nil {
			return nil, fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
		}
		if err := json.Unmarshal(output, &raw); err != nil {
			return nil, fmt.Errorf("decode: %w", err)
		}
		issue = &feedIssue{comments: map[int64]Comment{}}
		for _, comment := range raw {
			issue.comments[comment.ID] = comment.comment()
		}
		feed.issues[number] = issue
	} else if now.Sub(feed.fetched) >= commentFeedRefresh {
		if err := r.refreshFeed(ctx, g, repo, kind, feed); err != nil {
			return nil, err
		}
		feed.fetched = now
	}
	issue.used = now
	for key, other := range feed.issues {
		if now.Sub(other.used) > commentFeedIdle {
			delete(feed.issues, key)
		}
	}
	comments := make([]Comment, 0, len(issue.comments))
	for _, comment := range issue.comments {
		comments = append(comments, comment)
	}
	slices.SortStableFunc(comments, func(a, b Comment) int {
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return int(a.ID - b.ID)
	})
	return comments, nil
}

// refreshFeed reads the comments updated since the feed's cursor into the
// issues it holds and moves the cursor to the newest one. A read that fails
// leaves the cursor where it was, so the next one picks up everything
// posted meanwhile.
func (r *ghREST) refreshFeed(ctx context.Context, g GHCLI, repo string, kind commentFeedKind, feed *commentFeed) error {
	query := url.Values{}
	query.Set("since", feed.since.UTC().Format(time.RFC3339))
	query.Set("sort", "updated")
	query.Set("direction", "asc")
	query.Set("per_page", "100")
	output, err := g.run(ctx, "api", "repos/"+repo+"/"+kind.list+"?"+query.Encode(), "--paginate")
	if err != nil {
		return fmt.Errorf("list recent comments in %s: %w: %s", repo, err, strings.TrimSpace(string(output)))
	}
	var raw []feedComment
	if err := json.Unmarshal(output, &raw); err != nil {
		return fmt.Errorf("decode recent comments in %s: %w", repo, err)
	}
	for _, comment := range raw {
		if issue := feed.issues[comment.number(kind)]; issue != nil {
			issue.comments[comment.ID] = comment.comment()
		}
		if comment.UpdatedAt.After(feed.since) {
			// GitHub's since is inclusive, so the newest comment is read
			// again next time and simply replaces itself.
			feed.since = comment.UpdatedAt
		}
	}
	return nil
}

// graphQLComments reads repo#number's conversation comments through GraphQL,
// whose budget is separate from REST's, for when REST is exhausted.
func (g GHCLI) graphQLComments(ctx context.Context, repo string, number int) ([]Comment, error) {
	owner, name, _ := strings.Cut(repo, "/")
	const query = `query($owner:String!,$name:String!,$number:Int!,$endCursor:String){repository(owner:$owner,name:$name){issueOrPullRequest(number:$number){... on Issue{comments(first:100,after:$endCursor){nodes{databaseId url body createdAt author{login}} pageInfo{hasNextPage endCursor}}} ... on PullRequest{comments(first:100,after:$endCursor){nodes{databaseId url body createdAt author{login}} pageInfo{hasNextPage endCursor}}}}}}`
	var comments []Comment
	cursor := ""
	for {
		args := []string{"api", "graphql", "-f", "query=" + query, "-f", "owner=" + owner, "-f", "name=" + name, "-F", "number=" + strconv.Itoa(number)}
		if cursor != "" {
			args = append(args, "-f", "endCursor="+cursor)
		}
		output, err := g.run(ctx, args...)
		if err != nil {
			return nil, fmt.Errorf("list comments on #%d through GraphQL: %w: %s", number, err, strings.TrimSpace(string(output)))
		}
		var data struct {
			Data struct {
				Repository struct {
					IssueOrPullRequest struct {
						Comments graphQLCommentPage `json:"comments"`
					} `json:"issueOrPullRequest"`
				} `json:"repository"`
			} `json:"data"`
		}
		if err := json.Unmarshal(output, &data); err != nil {
			return nil, fmt.Errorf("decode GraphQL comments on #%d: %w", number, err)
		}
		page := data.Data.Repository.IssueOrPullRequest.Comments
		comments = append(comments, page.comments()...)
		if !page.PageInfo.HasNextPage || page.PageInfo.EndCursor == "" {
			return comments, nil
		}
		cursor = page.PageInfo.EndCursor
	}
}

type graphQLComment struct {
	DatabaseID  int64     `json:"databaseId"`
	URL         string    `json:"url"`
	Body        string    `json:"body"`
	CreatedAt   time.Time `json:"createdAt"`
	SubmittedAt time.Time `json:"submittedAt"`
	State       string    `json:"state"`
	Author      struct {
		Login string `json:"login"`
	} `json:"author"`
}

func (c graphQLComment) comment(at time.Time) Comment {
	return Comment{Body: c.Body, Author: c.Author.Login, CreatedAt: at, ID: c.DatabaseID, URL: c.URL}
}

type graphQLCommentPage struct {
	Nodes    []graphQLComment `json:"nodes"`
	PageInfo struct {
		HasNextPage bool   `json:"hasNextPage"`
		EndCursor   string `json:"endCursor"`
	} `json:"pageInfo"`
}

func (p graphQLCommentPage) comments() []Comment {
	comments := make([]Comment, 0, len(p.Nodes))
	for _, node := range p.Nodes {
		comments = append(comments, node.comment(node.CreatedAt))
	}
	return comments
}

// graphQLReviewComments reads pull request repo#number's submitted review
// bodies and inline review comments through GraphQL, oldest first, for when
// REST is exhausted. It reads the first hundred reviews and the first hundred
// comments of each, which a fallback covering a rate-limit window can afford.
func (g GHCLI) graphQLReviewComments(ctx context.Context, repo string, number int) ([]Comment, error) {
	owner, name, _ := strings.Cut(repo, "/")
	const query = `query($owner:String!,$name:String!,$number:Int!){repository(owner:$owner,name:$name){pullRequest(number:$number){reviews(first:100){nodes{databaseId url body state submittedAt author{login} comments(first:100){nodes{databaseId url body createdAt author{login}}}}}}}}`
	output, err := g.run(ctx, "api", "graphql", "-f", "query="+query, "-f", "owner="+owner, "-f", "name="+name, "-F", "number="+strconv.Itoa(number))
	if err != nil {
		return nil, fmt.Errorf("list review comments on #%d through GraphQL: %w: %s", number, err, strings.TrimSpace(string(output)))
	}
	var data struct {
		Data struct {
			Repository struct {
				PullRequest struct {
					Reviews struct {
						Nodes []struct {
							graphQLComment
							Comments graphQLCommentPage `json:"comments"`
						} `json:"nodes"`
					} `json:"reviews"`
				} `json:"pullRequest"`
			} `json:"repository"`
		} `json:"data"`
	}
	if err := json.Unmarshal(output, &data); err != nil {
		return nil, fmt.Errorf("decode GraphQL review comments on #%d: %w", number, err)
	}
	var comments []Comment
	for _, review := range data.Data.Repository.PullRequest.Reviews.Nodes {
		comments = append(comments, review.Comments.comments()...)
		if strings.EqualFold(review.State, "PENDING") || review.SubmittedAt.IsZero() || strings.TrimSpace(review.Body) == "" {
			continue
		}
		comments = append(comments, review.comment(review.SubmittedAt))
	}
	slices.SortStableFunc(comments, func(a, b Comment) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return comments, nil
}
