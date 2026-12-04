package cronutil

import (
	"testing"
	"time"

	"github.com/robfig/cron/v3"
)

func TestParserAcceptsSupportedSyntax(t *testing.T) {
	from := time.Date(2026, time.January, 1, 0, 0, 30, 0, time.UTC)
	tests := []struct {
		name string
		spec string
		want time.Time
	}{
		{"five fields", "5 * * * *", time.Date(2026, time.January, 1, 0, 5, 0, 0, time.UTC)},
		{"six fields with seconds", "45 * * * * *", time.Date(2026, time.January, 1, 0, 0, 45, 0, time.UTC)},
		{"daily descriptor", "@daily", time.Date(2026, time.January, 2, 0, 0, 0, 0, time.UTC)},
		{"every descriptor", "@every 1m", from.Add(time.Minute)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			sched, err := Parser().Parse(tt.spec)
			if err != nil {
				t.Fatalf("Parse(%q) error = %v", tt.spec, err)
			}
			if got := sched.Next(from); !got.Equal(tt.want) {
				t.Fatalf("Parse(%q).Next(%v) = %v, want %v", tt.spec, from, got, tt.want)
			}
		})
	}
}

func TestParserRejectsInvalidSyntax(t *testing.T) {
	for _, spec := range []string{
		"",
		"not a cron",
		"60 * * * *",
		"* * * *",
		"0 0 0 1 1 * 2026",
		"@sometimes",
	} {
		if _, err := Parser().Parse(spec); err == nil {
			t.Errorf("Parse(%q) error = nil, want error", spec)
		}
	}
}

func TestNewUsesParserAndAppliesOptions(t *testing.T) {
	loc := time.FixedZone("UTC+5", 5*60*60)
	c := New(cron.WithLocation(loc))

	if got := c.Location(); got != loc {
		t.Fatalf("Location() = %v, want %v", got, loc)
	}
	if _, err := c.AddFunc("*/10 * * * * *", noopJob); err != nil {
		t.Fatalf("AddFunc with seconds field error = %v", err)
	}
	if _, err := c.AddFunc("0 9 * * *", noopJob); err != nil {
		t.Fatalf("AddFunc with five fields error = %v", err)
	}
	if _, err := c.AddFunc("0 0 0 1 1 * 2026", noopJob); err == nil {
		t.Fatal("AddFunc with seven fields error = nil, want error")
	}
	if got := len(c.Entries()); got != 2 {
		t.Fatalf("Entries() = %d, want 2", got)
	}
}

func TestNewOptionsOverrideDefaultParser(t *testing.T) {
	c := New(cron.WithParser(cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)))
	if _, err := c.AddFunc("*/10 * * * * *", noopJob); err == nil {
		t.Fatal("AddFunc with seconds field error = nil, want caller parser to win")
	}
}

// noopJob is the job these tests register with AddFunc.
func noopJob() {
	// Intentionally empty: these tests only check schedule parsing; the job never runs.
}
