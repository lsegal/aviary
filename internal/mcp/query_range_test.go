package mcp

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

// #2331: job_query and task_compile_query read bare dates as local days and
// take RFC 3339 bounds, so the web UI can ask for the viewer's days.
func TestParseQueryRangeLocalDays(t *testing.T) {
	la, err := time.LoadLocation("America/Los_Angeles")
	require.NoError(t, err)
	orig := time.Local
	time.Local = la
	t.Cleanup(func() { time.Local = orig })

	start, end, err := parseQueryRange("2026-12-04", "2026-12-04")
	require.NoError(t, err)
	assert.True(t, start.Equal(time.Date(2026, 12, 4, 0, 0, 0, 0, la)), start)
	assert.True(t, end.Equal(time.Date(2026, 12, 5, 0, 0, 0, 0, la)), end)

	tokyo := time.FixedZone("JST", 9*3600)
	start, end, err = parseQueryRange("2026-12-05T00:00:00+09:00", "2026-12-06T00:00:00+09:00")
	require.NoError(t, err)
	assert.True(t, start.Equal(time.Date(2026, 12, 5, 0, 0, 0, 0, tokyo)), start)
	assert.True(t, end.Equal(time.Date(2026, 12, 6, 0, 0, 0, 0, tokyo)), end)

	// The range is [start, end): local midnight after the day is out.
	assert.True(t, inQueryRange(time.Date(2026, 12, 5, 0, 0, 0, 0, tokyo), start, end))
	assert.True(t, inQueryRange(time.Date(2026, 12, 5, 23, 59, 59, 0, tokyo), start, end))
	assert.False(t, inQueryRange(time.Date(2026, 12, 6, 0, 0, 0, 0, tokyo), start, end))
	assert.False(t, inQueryRange(time.Date(2026, 12, 4, 23, 59, 59, 0, tokyo), start, end))
	assert.True(t, inQueryRange(time.Now(), time.Time{}, time.Time{}), "zero bounds are open")

	_, _, err = parseQueryRange("yesterday", "")
	assert.ErrorContains(t, err, `start "yesterday" is neither a date`)
	_, _, err = parseQueryRange("", "soon")
	assert.ErrorContains(t, err, `end "soon" is neither a date`)
}

func TestJobQueryRFC3339Bounds(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("test/x")}}}
	s := setupSchedulerDeps(t, cfg)
	job, err := s.Queue().Enqueue("bot/daily", "bot", "run", "", 1, "", "")
	require.NoError(t, err)
	d := NewDispatcher("https://localhost:16677", "")

	tokyo := time.FixedZone("JST", 9*3600)
	at := job.CreatedAt.In(tokyo)
	query := func(start, end time.Time) string {
		t.Helper()
		out, err := d.CallTool(context.Background(), "job_query", map[string]any{
			"start": start.Format(time.RFC3339),
			"end":   end.Format(time.RFC3339),
		})
		require.NoError(t, err)
		return out
	}
	assert.True(t, strings.Contains(query(at.Add(-time.Hour), at.Add(time.Hour)), job.ID))
	assert.False(t, strings.Contains(query(at.Add(-time.Hour), at.Add(-time.Minute)), job.ID))
	assert.False(t, strings.Contains(query(at.Add(time.Minute), at.Add(time.Hour)), job.ID))

	out, err := d.CallTool(context.Background(), "job_query", map[string]any{"start": "yesterday"})
	if err == nil {
		assert.Contains(t, out, `start "yesterday" is neither a date`)
	} else {
		assert.ErrorContains(t, err, `start "yesterday" is neither a date`)
	}
}
