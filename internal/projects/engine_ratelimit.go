package projects

import (
	"fmt"
	"strings"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

// rateLimit is the GitHub REST budget the engine's gh client last saw.
func (w *Engine) rateLimit() core.GitHubRateLimit {
	return w.githubAPI.status()
}

// pollBackoff is how many times slower than configured the engine polls for
// the GitHub budget left (issue #1693).
func (w *Engine) pollBackoff() int {
	if w.githubAPI == nil {
		return 1
	}
	return w.githubAPI.backoffFactor()
}

// skipPollTick reports whether the periodic poll on tick should be skipped
// to slow polling while the GitHub budget is low: with a backoff of k only
// every k-th tick polls. It logs each change of backoff once.
func (w *Engine) skipPollTick(tick int) bool {
	factor := w.pollBackoff()
	if factor > 1 {
		w.logChanged("github-backoff", fmt.Sprint(factor), "GitHub REST budget is low (%s); polling every %s instead of every %s until it recovers", describeRateLimit(w.rateLimit()), formatInterval(w.periodicPollInterval()*time.Duration(factor)), formatInterval(w.periodicPollInterval()))
	} else if w.forgetLogged("github-backoff") {
		w.logf("GitHub REST budget recovered; polling every %s again", formatInterval(w.periodicPollInterval()))
	}
	return factor > 1 && tick%factor != 0
}

// describeRateLimit is a budget as the log reports it.
func describeRateLimit(status core.GitHubRateLimit) string {
	var text string
	switch {
	case status.Limit > 0:
		text = fmt.Sprintf("%d/%d left", status.Remaining, status.Limit)
	case status.Limited:
		// A refusal whose headers were not read says nothing of the limit.
		text = "0 left"
	default:
		return "budget unknown"
	}
	if !status.Reset.IsZero() {
		text += ", resets " + status.Reset.Local().Format("15:04")
	}
	return text
}

// reportAPIBudget logs one line per poll with the GitHub requests made since
// the last one and the budget left, and reports each rate-limit episode once:
// a log line and a notification when the budget runs out, and a log line
// when it is back. It reports whether the episode started or ended, so the
// boards can be refreshed.
func (w *Engine) reportAPIBudget(pollNumber int) bool {
	if w.githubAPI == nil {
		return false
	}
	counts := w.githubAPI.takeCounts()
	status := w.rateLimit()
	var parts []string
	parts = append(parts, fmt.Sprintf("%d REST", counts.REST))
	if counts.NotModified > 0 {
		parts = append(parts, fmt.Sprintf("%d not modified", counts.NotModified))
	}
	if counts.GraphQL > 0 {
		parts = append(parts, fmt.Sprintf("%d GraphQL", counts.GraphQL))
	}
	if counts.Skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped while rate-limited", counts.Skipped))
	}
	w.logf("poll #%d GitHub API: %s; REST %s", pollNumber, strings.Join(parts, ", "), describeRateLimit(status))
	return w.reportRateLimitEpisode(status)
}

// reportRateLimitEpisode logs and notifies once when the REST budget runs
// out and logs once when it is back, and reports whether either happened.
func (w *Engine) reportRateLimitEpisode(status core.GitHubRateLimit) bool {
	if !status.Limited {
		if !w.forgetLogged("github-rate-limited") {
			return false
		}
		w.logf("GitHub REST rate limit reset; reading comments through REST again")
		if w.RateLimitNotice != nil {
			w.RateLimitNotice(status)
		}
		return true
	}
	// One episode is one reset time; a later exhaustion is a new episode.
	episode := status.Reset.UTC().Format(time.RFC3339)
	if !w.logChanged("github-rate-limited", episode, "%s; comments are read through GraphQL and may be delayed, and REST calls wait for the reset", rateLimitMessage(status)) {
		return false
	}
	if w.RateLimitNotice != nil {
		w.RateLimitNotice(status)
	}
	return true
}

// rateLimitMessage is the one-line summary of a spent budget the log, the
// notification and the boards share.
func rateLimitMessage(status core.GitHubRateLimit) string {
	if status.Reset.IsZero() {
		return "GitHub rate-limited"
	}
	return "GitHub rate-limited until " + status.Reset.Local().Format("15:04")
}

// logCheckFailure logs a failed per-job GitHub check, except one refused for
// the rate limit: the poll's own budget line and the board's banner report
// that once per episode rather than once per job per tick.
func (w *Engine) logCheckFailure(format string, args ...any) {
	for _, arg := range args {
		if err, ok := arg.(error); ok && restRateLimited(err) {
			return
		}
	}
	w.logf(format, args...)
}
