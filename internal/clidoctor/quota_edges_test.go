package clidoctor

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/clidefs"
)

// A reply line longer than the scanner's buffer is a read error, reported as
// such rather than as a missing response.
func TestScanCodexQuotaReportsAnOverlongLine(t *testing.T) {
	_, err := scanCodexQuota(strings.NewReader(strings.Repeat("x", 128*1024) + "\n"))
	if err == nil || !strings.Contains(err.Error(), "too long") {
		t.Fatalf("err = %v, want a token-too-long error", err)
	}
}

// claudeUsageText skips JSON values with an empty result, and falls back to
// the raw output when no value carries one.
func TestClaudeUsageTextPicksTheFirstNonEmptyResult(t *testing.T) {
	out := []byte(`{"result":"  "}` + "\n" + `{"result":"Current session: 5% used"}`)
	if got := claudeUsageText(out); got != "Current session: 5% used" {
		t.Fatalf("usage text = %q, want the second value's result", got)
	}
	raw := []byte(`{"result":""}` + "\nwarning: MCP server failed\nCurrent week (all models): 7% used\n")
	if got := claudeUsageText(raw); got != string(raw) {
		t.Fatalf("usage text = %q, want the raw output", got)
	}
}

// An out-of-range clock time or an unknown month is no reset rather than a
// wrong one.
func TestParseClaudeResetRejectsUnreadableTimes(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	for _, text := range []string{
		" · resets 13pm (UTC)",
		" · resets 0am (UTC)",
		" · resets 6:75am (UTC)",
		" · resets Foo 2 at 6am (UTC)",
	} {
		if got, ok := parseClaudeReset(text, now); ok {
			t.Errorf("parseClaudeReset(%q) = %v, want none", text, got)
		}
	}
	got, ok := parseClaudeReset(" · resets 9am (UTC)", now)
	if want := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC); !ok || !got.Equal(want) {
		t.Fatalf("past time-only reset = %v (ok %v), want %v", got, ok, want)
	}
}

// A usage figure too large to be a number drops that window, leaving the
// other one as the reading.
func TestFormatClaudeQuotaSkipsAnUnreadablePercent(t *testing.T) {
	report := "Current session: 99999999999999999999999% used\nCurrent week (all models): 30% used\n"
	if got := formatClaudeQuota(report); got != "week 70% left" {
		t.Fatalf("quota = %q, want only the week window", got)
	}
}

// A command quota with no argv is an error, not a process spawned from
// nothing.
func TestReadCommandQuotaRejectsAnEmptyCommand(t *testing.T) {
	_, err := readCommandQuota(context.Background(), "agent", clidefs.Quota{Reader: clidefs.QuotaCommand})
	if err == nil || !strings.Contains(err.Error(), "quota command is empty") {
		t.Fatalf("err = %v, want an empty-command error", err)
	}
}

// An agent the registry does not know has no quota and no error.
func TestReadQuotaForAnUnknownAgentIsUntracked(t *testing.T) {
	quota, err := ReadQuota(context.Background(), registryWith(t), "nobody", "nobody")
	if quota != "" || err != nil {
		t.Fatalf("ReadQuota = %q, %v; want empty, nil", quota, err)
	}
}
