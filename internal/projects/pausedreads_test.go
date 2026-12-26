package projects

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/testenv"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/projects/core"
)

// meetingSource holds each issue state read until as many as together expects
// are under way, and counts them.
type meetingSource struct {
	*fakePausingSource
	t        *testing.T
	together *meeting
	reads    atomic.Int32
}

func (s *meetingSource) OriginatingWorkState(ctx context.Context, repo string, number int) (OriginatingWorkState, error) {
	s.reads.Add(1)
	s.together.wait(s.t)
	return s.fakePausingSource.OriginatingWorkState(ctx, repo, number)
}

// meetingHydrator does the same for reading whole issues back.
type meetingHydrator struct {
	*fakePausingSource
	t        *testing.T
	together *meeting
	reads    atomic.Int32
}

func (s *meetingHydrator) HydrateIssue(_ context.Context, _ string, issue *Issue) error {
	s.reads.Add(1)
	s.together.wait(s.t)
	if issue.Number == 404 {
		return errors.New("not found")
	}
	issue.State = "closed"
	return nil
}

// TestEngineReadsPausedAndFailedWorkTogether: a poll reads its paused and
// failed issues at the same time, once each, and applies what it read in
// order (issue #2571).
func TestEngineReadsPausedAndFailedWorkTogether(t *testing.T) {
	paused := workState{Status: "paused", Paused: &core.PausedWork{Kind: core.PausedPullRequest, PullRequests: []int{15}}}
	failed := workState{Status: "failed"}
	finished := regexp.MustCompile(`issue #(\d+) (?:unpaused: .*; its paused work is finished|failed run reconciled)`)
	for _, tc := range []struct {
		name     string
		work     workState
		listed   []Issue
		hydrates bool
		order    []string
	}{
		{name: "listed paused", work: paused, listed: []Issue{{Number: 9, Repository: "o/r"}, {Number: 7, Repository: "o/r"}, {Number: 8, Repository: "o/r"}}, order: []string{"9", "7", "8"}},
		{name: "unlisted paused", work: paused, order: []string{"7", "8", "9"}},
		{name: "unlisted paused read back", work: paused, hydrates: true, order: []string{"7", "8", "9"}},
		{name: "unlisted failed", work: failed, order: []string{"7", "8", "9"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			statePath := filepath.Join(t.TempDir(), "state.json")
			work := map[string]workState{"o/r#7": tc.work, "o/r#8": tc.work, "o/r#9": tc.work}
			require.NoError(t, saveScopedWorkState(statePath, work, []string{"o/r"}))
			src := pausingSource(tc.listed)
			for number := 7; number <= 9; number++ {
				src.states[number] = mergedState()
			}
			states := &meetingSource{fakePausingSource: src, t: t, together: newMeeting(3)}
			reads := &states.reads
			var source IssueSource = states
			if tc.hydrates {
				// The read back issue is closed. Its state is read as well,
				// because it is paused on its pull request.
				hydrator := &meetingHydrator{fakePausingSource: src, t: t, together: newMeeting(3)}
				reads, source = &hydrator.reads, hydrator
			}
			logs := &testenv.LogBuffer{}
			runEngine(t, &Engine{
				Repo: "o/r", Interval: time.Hour, Concurrency: 1, StatePath: statePath,
				Issues: source, Runner: teardownFailingRunner{runs: make(chan int, 4)}, Out: logs, closureInterval: time.Millisecond,
			})
			var order []string
			require.Eventually(t, func() bool {
				order = nil
				for _, match := range finished.FindAllStringSubmatch(logs.String(), -1) {
					order = append(order, match[1])
				}
				return len(order) == 3
			}, 30*time.Second, time.Millisecond, "the work was not finished")
			assert.Equal(t, tc.order, order)
			assert.Equal(t, int32(3), reads.Load(), "each issue is read once")
		})
	}
}

// probeCounter counts reads of a repository's stacked pull request setting.
type probeCounter struct {
	*meetingSource
	probes atomic.Int32
}

func (s *probeCounter) StacksEnabled(context.Context, string) (bool, error) {
	s.probes.Add(1)
	return true, nil
}

// TestDecidePausedIssuesSharesTheStacksProbe: issues waiting on their blockers
// read those blockers together, after one read of the repository's setting.
func TestDecidePausedIssuesSharesTheStacksProbe(t *testing.T) {
	src := pausingSource()
	paused := map[string]core.PausedWork{}
	var issues []Issue
	for number := 1; number <= 4; number++ {
		blocker := 100 + number
		src.states[blocker] = OriginatingWorkState{IssueState: "open", PullRequests: []PullRequestWorkState{{Number: 200 + number, State: "open"}}}
		paused[fmt.Sprintf("o/r#%d", number)] = core.PausedWork{Kind: core.PausedBlocked}
		issues = append(issues, Issue{Number: number, Target: "o/r", Repository: "o/r", DependsOn: []IssueDependency{{Number: blocker, State: "open"}}})
	}
	// An issue that is not paused is not read.
	issues = append(issues, Issue{Number: 5, Target: "o/r", Repository: "o/r"})
	source := &probeCounter{meetingSource: &meetingSource{fakePausingSource: src, t: t, together: newMeeting(4)}}
	w := &Engine{Issues: source}
	decisions := w.decidePausedIssues(context.Background(), source, paused, issues)
	require.Len(t, decisions, 4)
	for number := 1; number <= 4; number++ {
		assert.Equal(t, 200+number, decisions[fmt.Sprintf("o/r#%d", number)].stackOn)
	}
	assert.Equal(t, int32(1), source.probes.Load())
	assert.Equal(t, int32(4), source.reads.Load())
}

// TestHydrateIssuesReadsTogetherPastAnError: issues read back for the paused
// watch and for manual projects are read together, and one that fails leaves
// the others read.
func TestHydrateIssuesReadsTogetherPastAnError(t *testing.T) {
	hydrator := &meetingHydrator{t: t, together: newMeeting(3)}
	issues := []Issue{{Number: 404}, {Number: 1}, {Number: 2}}
	errs := hydrateIssues(context.Background(), hydrator, issues)
	require.Len(t, errs, 3)
	require.EqualError(t, errs[0], "not found")
	assert.NoError(t, errs[1])
	assert.NoError(t, errs[2])
	assert.Equal(t, "closed", issues[1].State)
	assert.Equal(t, "closed", issues[2].State)
}
