package projects

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/projects/core"
)

// rateLimitTestEngine is an engine whose gh client reads the budget at a
// fixed clock the test moves, collecting its log lines and notices.
func rateLimitTestEngine(now *time.Time) (*Engine, *ghREST, *[]string, *[]core.GitHubRateLimit) {
	rest := newGHREST()
	rest.now = func() time.Time { return *now }
	var logs []string
	var notices []core.GitHubRateLimit
	w := &Engine{
		githubAPI:       rest,
		Interval:        20 * time.Second,
		closureInterval: time.Minute,
		Out:             writerFunc(func(line string) { logs = append(logs, line) }),
		RateLimitNotice: func(status core.GitHubRateLimit) { notices = append(notices, status) },
	}
	return w, rest, &logs, &notices
}

func TestSkipPollTickLogsBackoffAndRecoveryOnce(t *testing.T) {
	now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.UTC)
	w, rest, logs, _ := rateLimitTestEngine(&now)

	assert.False(t, w.skipPollTick(1), "a normal budget never skips")
	assert.Empty(t, *logs, "no backoff was logged, so no recovery is either")

	rest.record(map[string]string{"x-ratelimit-remaining": "100", "x-ratelimit-limit": "5000", "x-ratelimit-reset": fmt.Sprint(now.Add(time.Hour).Unix())})
	assert.True(t, w.skipPollTick(1))
	assert.True(t, w.skipPollTick(2))
	assert.False(t, w.skipPollTick(4), "with a backoff of 4 every fourth tick polls")
	require.Len(t, *logs, 1, "the backoff is logged once while it holds")
	assert.Contains(t, (*logs)[0], "GitHub REST budget is low (100/5000 left, resets ")
	assert.Contains(t, (*logs)[0], "polling every")

	now = now.Add(time.Hour + time.Second)
	assert.False(t, w.skipPollTick(5), "polling resumes once the window resets")
	assert.False(t, w.skipPollTick(6))
	require.Len(t, *logs, 2, "the recovery is logged once")
	assert.Contains(t, (*logs)[1], "GitHub REST budget recovered; polling every ")
}

func TestReportAPIBudgetSummarizesEveryCount(t *testing.T) {
	tests := []struct {
		name                       string
		rest, notModified, skipped int64
		want                       string
	}{
		{"rest only", 2, 0, 0, "poll #1 GitHub API: 2 REST; REST budget unknown"},
		{"not modified", 3, 4, 0, "poll #1 GitHub API: 3 REST, 4 not modified; REST budget unknown"},
		{"skipped", 0, 0, 5, "poll #1 GitHub API: 0 REST, 5 skipped while rate-limited; REST budget unknown"},
		{"all", 1, 2, 3, "poll #1 GitHub API: 1 REST, 2 not modified, 3 skipped while rate-limited; REST budget unknown"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			now := time.Date(2026, 12, 16, 18, 0, 0, 0, time.UTC)
			w, rest, logs, notices := rateLimitTestEngine(&now)
			rest.rest.Add(tt.rest)
			rest.notModified.Add(tt.notModified)
			rest.skipped.Add(tt.skipped)

			assert.False(t, w.reportAPIBudget(1), "an unknown budget starts no episode")
			require.Len(t, *logs, 1)
			assert.True(t, strings.HasSuffix((*logs)[0], " "+tt.want), "got %q", (*logs)[0])
			assert.Empty(t, *notices)
			assert.Equal(t, apiCounts{}, rest.takeCounts(), "the counts were taken")
		})
	}
}

func TestReportAPIBudgetWithoutGitHubClient(t *testing.T) {
	var logs []string
	w := &Engine{Out: writerFunc(func(line string) { logs = append(logs, line) })}
	assert.False(t, w.reportAPIBudget(1))
	assert.Empty(t, logs)
}

func TestReportRateLimitEpisode(t *testing.T) {
	reset := time.Date(2026, 12, 16, 18, 30, 0, 0, time.UTC)
	limited := core.GitHubRateLimit{Limit: 5000, Limited: true, Reset: reset}

	t.Run("an unlimited budget with no episode reports nothing", func(t *testing.T) {
		now := reset
		w, _, logs, notices := rateLimitTestEngine(&now)
		assert.False(t, w.reportRateLimitEpisode(core.GitHubRateLimit{Limit: 5000, Remaining: 4000}))
		assert.Empty(t, *logs)
		assert.Empty(t, *notices)
	})

	t.Run("each reset time is its own episode", func(t *testing.T) {
		now := reset
		w, _, logs, notices := rateLimitTestEngine(&now)
		assert.True(t, w.reportRateLimitEpisode(limited))
		assert.False(t, w.reportRateLimitEpisode(limited), "the same episode is reported once")
		later := limited
		later.Reset = reset.Add(time.Hour)
		assert.True(t, w.reportRateLimitEpisode(later), "a later exhaustion is a new episode")
		require.Len(t, *notices, 2)
		assert.Equal(t, later, (*notices)[1])
		require.Len(t, *logs, 2)
		assert.Contains(t, (*logs)[0], "GitHub rate-limited until "+reset.Local().Format("15:04")+"; REST reads wait for the reset")

		assert.True(t, w.reportRateLimitEpisode(core.GitHubRateLimit{Limit: 5000, Remaining: 5000}), "the episode ends")
		assert.False(t, w.reportRateLimitEpisode(core.GitHubRateLimit{Limit: 5000, Remaining: 5000}), "and ends once")
		require.Len(t, *notices, 3)
		assert.False(t, (*notices)[2].Limited)
		assert.Contains(t, (*logs)[2], "GitHub REST rate limit reset; reading comments through REST again")
	})

	t.Run("without a notice callback it still logs", func(t *testing.T) {
		var logs []string
		w := &Engine{Out: writerFunc(func(line string) { logs = append(logs, line) })}
		assert.True(t, w.reportRateLimitEpisode(limited))
		assert.True(t, w.reportRateLimitEpisode(core.GitHubRateLimit{}))
		assert.Len(t, logs, 2)
	})
}

func TestRateLimitMessage(t *testing.T) {
	reset := time.Date(2026, 12, 16, 18, 30, 0, 0, time.UTC)
	assert.Equal(t, "GitHub rate-limited", rateLimitMessage(core.GitHubRateLimit{Limited: true}), "a refusal with no reset names no time")
	assert.Equal(t, "GitHub rate-limited until "+reset.Local().Format("15:04"), rateLimitMessage(core.GitHubRateLimit{Limited: true, Reset: reset}))
}

func TestDescribeRateLimit(t *testing.T) {
	reset := time.Date(2026, 12, 16, 18, 30, 0, 0, time.UTC)
	tests := []struct {
		name   string
		status core.GitHubRateLimit
		want   string
	}{
		{"unknown", core.GitHubRateLimit{}, "budget unknown"},
		{"known without reset", core.GitHubRateLimit{Limit: 5000, Remaining: 12}, "12/5000 left"},
		{"known with reset", core.GitHubRateLimit{Limit: 5000, Remaining: 12, Reset: reset}, "12/5000 left, resets " + reset.Local().Format("15:04")},
		{"refused without headers", core.GitHubRateLimit{Limited: true}, "0 left"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, describeRateLimit(tt.status))
		})
	}
}
