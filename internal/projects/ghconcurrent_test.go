package projects

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// meeting holds everyone who arrives until want have, so a test passes only
// when that many reads are under way at once.
type meeting struct {
	want    int32
	arrived atomic.Int32
	met     chan struct{}
}

func newMeeting(want int32) *meeting { return &meeting{want: want, met: make(chan struct{})} }

func (m *meeting) wait(t *testing.T) {
	if m.arrived.Add(1) == m.want {
		close(m.met)
	}
	select {
	case <-m.met:
	case <-time.After(10 * time.Second):
		t.Error("reads were made one at a time")
	}
}

// TestJobsOfARepositoryReadTheirIssuesTogether: each running job's watch reads
// its own issue's state and comments without waiting for the others' (issue
// #2569).
func TestJobsOfARepositoryReadTheirIssuesTogether(t *testing.T) {
	const jobs = 5
	now := time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)
	repo := &stateRepo{issues: map[int]*stateIssue{}, pulls: map[int]*statePull{}}
	for number := 1; number <= jobs; number++ {
		repo.issues[number] = &stateIssue{state: "open", body: fmt.Sprintf("issue %d", number), updated: now.Add(-time.Hour)}
	}
	states, comments := newMeeting(jobs), newMeeting(jobs)
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour)}
	fake.respond = func(path, etag string) (int, map[string]string, string) {
		if strings.HasSuffix(path, "/comments") {
			comments.wait(t)
			return 200, nil, "[]"
		}
		if strings.HasPrefix(path, "repos/o/r/issues/") && !strings.Contains(path, "/timeline") {
			states.wait(t)
		}
		return repo.respond(path, etag)
	}
	g := newRESTClient(fake, &now)
	var wg sync.WaitGroup
	for number := 1; number <= jobs; number++ {
		wg.Go(func() {
			state, err := g.OriginatingWorkState(withSharedWorkState(context.Background(), false), "o/r", number)
			assert.NoError(t, err)
			assert.Equal(t, fmt.Sprintf("issue %d", number), state.IssueBody)
			_, err = g.ListComments(context.Background(), "o/r", number)
			assert.NoError(t, err)
		})
	}
	wg.Wait()
	listings, _ := readPaths(fake)
	assert.Equal(t, 1, listings, "the jobs still share one listing")
}

// TestSharedWorkStateKeepsAChangeListedDuringARead: an issue that a listing
// shows changed while it is being read is read again.
func TestSharedWorkStateKeepsAChangeListedDuringARead(t *testing.T) {
	now := time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)
	repo := &stateRepo{issues: map[int]*stateIssue{
		1: {state: "open", updated: now.Add(-time.Hour)},
		2: {state: "open", updated: now.Add(-time.Hour)},
	}, pulls: map[int]*statePull{}}
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour)}
	shared := withSharedWorkState(context.Background(), false)
	var g GHCLI
	during := func() {
		// Nothing happens during a read until the test sets a change below.
	}
	fake.respond = func(path, etag string) (int, map[string]string, string) {
		status, header, body := repo.respond(path, etag)
		if path == "repos/o/r/issues/1" {
			// The answer was read before the change below.
			during()
		}
		return status, header, body
	}
	g = newRESTClient(fake, &now)
	_, err := g.OriginatingWorkState(shared, "o/r", 2)
	require.NoError(t, err)
	during = func() {
		during = func() {
			// The change happens once, so later reads see nothing new.
		}
		now = now.Add(30 * time.Second)
		repo.issues[1].state, repo.issues[1].updated = "closed", now
		_, err := g.OriginatingWorkState(shared, "o/r", 2)
		assert.NoError(t, err)
	}
	state, err := g.OriginatingWorkState(shared, "o/r", 1)
	require.NoError(t, err)
	assert.Equal(t, "open", state.IssueState)
	state, err = g.OriginatingWorkState(shared, "o/r", 1)
	require.NoError(t, err)
	assert.Equal(t, "closed", state.IssueState)
}

// TestListCommentsKeepsACommentListedDuringTheFirstRead: a comment posted
// while an issue's comments are first read, and listed by another job's
// refresh meanwhile, is not lost.
func TestListCommentsKeepsACommentListedDuringTheFirstRead(t *testing.T) {
	now := time.Date(2026, 12, 7, 18, 0, 0, 0, time.UTC)
	fake := &fakeGitHub{remaining: 4000, reset: now.Add(time.Hour)}
	var g GHCLI
	fake.respond = func(path, _ string) (int, map[string]string, string) {
		switch {
		case strings.HasPrefix(path, "repos/o/r/issues/comments?"):
			return 200, nil, "[" + commentJSON(9, 1, "posted meanwhile", now) + "]"
		case path == "repos/o/r/issues/1/comments":
			now = now.Add(30 * time.Second)
			_, err := g.ListComments(context.Background(), "o/r", 2)
			assert.NoError(t, err)
			return 200, nil, "[" + commentJSON(8, 1, "already there", now.Add(-time.Hour)) + "]"
		}
		return 200, nil, "[]"
	}
	g = newRESTClient(fake, &now)
	_, err := g.ListComments(context.Background(), "o/r", 2)
	require.NoError(t, err)
	comments, err := g.ListComments(context.Background(), "o/r", 1)
	require.NoError(t, err)
	require.Len(t, comments, 2)
	assert.Equal(t, "already there", comments[0].Body)
	assert.Equal(t, "posted meanwhile", comments[1].Body)
}

// TestListIssuesReadsDependenciesTogether: listed issues' dependencies are
// read at the same time, with one probe of the repository's visibility.
func TestListIssuesReadsDependenciesTogether(t *testing.T) {
	together := newMeeting(3)
	var probes atomic.Int32
	g := GHCLI{AllIssues: true, publicRepoCache: &sync.Map{}, selfLoginCache: &sync.Map{}}
	g.publicAPI = func(_ context.Context, requestURL string) ([]byte, http.Header, int, error) {
		switch {
		case strings.HasSuffix(requestURL, "/repos/o/r"):
			probes.Add(1)
			return []byte(`{"private":false}`), http.Header{}, 200, nil
		case strings.Contains(requestURL, "/search/issues"):
			return []byte(`{"items":[{"number":1},{"number":2},{"number":3}]}`), http.Header{}, 200, nil
		case strings.HasSuffix(requestURL, "/blocked_by"):
			together.wait(t)
			return []byte(`[{"number":50,"state":"open"}]`), http.Header{}, 200, nil
		}
		return []byte(`[]`), http.Header{}, 200, nil
	}
	issues, err := g.ListIssues(context.Background(), "o/r")
	require.NoError(t, err)
	require.Len(t, issues, 3)
	for i, issue := range issues {
		assert.Equal(t, i+1, issue.Number)
		assert.Equal(t, []IssueDependency{{Number: 50, State: "open", Repository: "o/r"}}, issue.DependsOn)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { assert.True(t, g.isPublicRepo(context.Background(), "o/r")) })
	}
	wg.Wait()
	assert.Equal(t, int32(1), probes.Load())
}
