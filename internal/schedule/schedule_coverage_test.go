package schedule

import (
	"strings"
	"testing"
	"time"
)

func TestDescribeEveryKind(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		f    Fields
		want string
	}{
		{"once", Fields{StartAt: "2026-03-04T05:06", Timezone: "America/New_York"}, "once at 2026-03-04 05:06 (America/New_York)"},
		{"interval", Fields{Every: "90m", Timezone: "UTC"}, "every 1h30m0s (UTC)"},
		{"interval days", Fields{Every: "2d", Timezone: "UTC"}, "every 48h0m0s (UTC)"},
		{"daily single", Fields{At: "9:05", Timezone: "UTC"}, "daily at 09:05 (UTC)"},
		{"daily multiple sorted", Fields{At: "18:30, 07:00,12:15", Timezone: "UTC"}, "daily at 07:00, 12:15, 18:30 (UTC)"},
		{"weekly", Fields{Days: "Monday, wed,fri,mon", At: "08:00,20:45", Timezone: "UTC"}, "weekly on Mon, Wed, Fri at 08:00, 20:45 (UTC)"},
		{"cron", Fields{Schedule: " 0 9 * * 1-5 ", Timezone: "UTC"}, "cron 0 9 * * 1-5 (UTC)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := mustParse(t, c.f).Describe(); got != c.want {
				t.Errorf("Describe() = %q, want %q", got, c.want)
			}
		})
	}
	// An RFC 3339 start_at is shown in the trigger's own timezone.
	s := Spec{Kind: KindOnce, StartAt: time.Date(2026, 7, 1, 16, 0, 0, 0, time.UTC), Location: ny}
	if got, want := s.Describe(), "once at 2026-07-01 12:00 (America/New_York)"; got != want {
		t.Errorf("Describe() = %q, want %q", got, want)
	}
}

func TestClockTimeString(t *testing.T) {
	for _, c := range []struct {
		ct   ClockTime
		want string
	}{
		{ClockTime{0, 0}, "00:00"},
		{ClockTime{7, 5}, "07:05"},
		{ClockTime{23, 59}, "23:59"},
	} {
		if got := c.ct.String(); got != c.want {
			t.Errorf("%+v.String() = %q, want %q", c.ct, got, c.want)
		}
	}
	if got := joinTimes(nil); got != "" {
		t.Errorf("joinTimes(nil) = %q, want empty", got)
	}
}

func TestInferKindEmpty(t *testing.T) {
	if got := (Fields{Timezone: "UTC", Overlap: "skip"}).InferKind(); got != "" {
		t.Errorf("InferKind() = %q, want empty", got)
	}
	if got := (Fields{Trigger: "  CRON "}).InferKind(); got != KindCron {
		t.Errorf("InferKind() = %q, want %q", got, KindCron)
	}
	if _, err := Parse(Fields{}); err == nil || err.Error() != "no trigger configured" {
		t.Errorf("Parse(empty) error = %v, want no trigger configured", err)
	}
}

func TestApplies(t *testing.T) {
	cases := []struct {
		field string
		kind  Kind
		want  bool
	}{
		{"schedule", KindCron, true},
		{"schedule", KindDaily, false},
		{"every", KindInterval, true},
		{"every", KindWeekly, false},
		{"at", KindDaily, true},
		{"at", KindWeekly, true},
		{"at", KindOnce, false},
		{"days", KindWeekly, true},
		{"days", KindDaily, false},
		// Fields that are not kind-specific apply to every trigger.
		{"start_at", KindCron, true},
		{"timezone", KindOnce, true},
	}
	for _, c := range cases {
		if got := Applies(c.field, c.kind); got != c.want {
			t.Errorf("Applies(%q, %q) = %v, want %v", c.field, c.kind, got, c.want)
		}
	}
}

func TestSelector(t *testing.T) {
	cases := []struct {
		f    Fields
		want string
	}{
		{Fields{Schedule: "* * * * *", Every: "1m"}, "schedule"},
		{Fields{Every: "1m", At: "09:00"}, "every"},
		{Fields{Days: "mon", At: "09:00"}, "days"},
		{Fields{At: "09:00"}, "at"},
		{Fields{StartAt: "2026-01-01T00:00"}, "start_at"},
		{Fields{Trigger: "daily", At: "  "}, "trigger"},
	}
	for _, c := range cases {
		if got := c.f.selector(); got != c.want {
			t.Errorf("selector(%+v) = %q, want %q", c.f, got, c.want)
		}
	}
	// The selector names the field in the error for an inferred trigger.
	wantErr(t, Fields{StartAt: "2099-01-01T00:00", Every: "1h", Days: "mon"}.CheckApplicable(),
		"days does not apply to the interval trigger that every selects; remove it or choose a different trigger")
}

func TestParseTime(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		in   string
		want string
	}{
		{"2026-05-06T07:08:09Z", "2026-05-06T07:08:09Z"},
		{"2026-05-06T07:08:09-04:00", "2026-05-06T07:08:09-04:00"},
		{"2026-05-06T07:08:09", "2026-05-06T07:08:09+09:00"},
		{"2026-05-06T07:08", "2026-05-06T07:08:00+09:00"},
		{"2026-05-06 07:08:09", "2026-05-06T07:08:09+09:00"},
		{"2026-05-06 07:08", "2026-05-06T07:08:00+09:00"},
	}
	for _, c := range cases {
		got, err := ParseTime(c.in, loc)
		if err != nil {
			t.Errorf("ParseTime(%q): %v", c.in, err)
			continue
		}
		if s := got.Format(time.RFC3339); s != c.want {
			t.Errorf("ParseTime(%q) = %s, want %s", c.in, s, c.want)
		}
	}
	for _, in := range []string{"", "tomorrow", "2026-05-06", "06/05/2026 07:08", "2026-13-01T00:00"} {
		got, err := ParseTime(in, loc)
		if err == nil {
			t.Errorf("ParseTime(%q) = %v, want error", in, got)
			continue
		}
		if !got.IsZero() || err.Error() != "expected RFC 3339 or YYYY-MM-DDTHH:MM" {
			t.Errorf("ParseTime(%q) = %v, %v", in, got, err)
		}
	}
	_, err = Parse(Fields{StartAt: "soon"})
	wantErr(t, err, `invalid start_at "soon": expected RFC 3339 or YYYY-MM-DDTHH:MM`)
}

func TestParseEvery(t *testing.T) {
	cases := []struct {
		in   string
		want time.Duration
	}{
		{"90s", 90 * time.Second},
		{" 15M ", 15 * time.Minute},
		{"2h", 2 * time.Hour},
		{"1d", 24 * time.Hour},
		{"1s", time.Second},
	}
	for _, c := range cases {
		got, err := ParseEvery(c.in)
		if err != nil || got != c.want {
			t.Errorf("ParseEvery(%q) = %v, %v; want %v", c.in, got, err, c.want)
		}
	}
	errs := []struct{ in, want string }{
		{"  ", "interval trigger requires every"},
		{"xd", `invalid every "xd": strconv.Atoi: parsing "x": invalid syntax`},
		{"soon", `invalid every "soon": time: invalid duration "soon"`},
		{"500ms", `invalid every "500ms": must be at least 1s`},
		{"0d", `invalid every "0d": must be at least 1s`},
		{"-5m", `invalid every "-5m": must be at least 1s`},
	}
	for _, c := range errs {
		got, err := ParseEvery(c.in)
		if got != 0 {
			t.Errorf("ParseEvery(%q) = %v, want 0", c.in, got)
		}
		wantErr(t, err, c.want)
	}
}

func TestParseClockTimesErrors(t *testing.T) {
	_, err := parseClockTimes(" ")
	wantErr(t, err, "daily and weekly triggers require at (HH:MM)")
	_, err = parseClockTimes("09:00, 25:00")
	wantErr(t, err, `invalid at "25:00": expected HH:MM`)
	_, err = Parse(Fields{At: "noon"})
	wantErr(t, err, `invalid at "noon": expected HH:MM`)
	_, err = Parse(Fields{Trigger: "weekly", At: "09:00"})
	wantErr(t, err, "weekly trigger requires days")
}

func TestNextEdges(t *testing.T) {
	at := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)

	// A once trigger never fires again once its time has passed.
	once := Spec{Kind: KindOnce, StartAt: at, Location: time.UTC}
	if got := once.Next(at); !got.IsZero() {
		t.Errorf("once.Next(at) = %v, want zero", got)
	}

	// A weekly trigger with no days never fires.
	none := Spec{Kind: KindWeekly, Times: []ClockTime{{9, 0}}, Location: time.UTC}
	if got := none.Next(at); !got.IsZero() {
		t.Errorf("weekly without days Next = %v, want zero", got)
	}

	// An unknown kind never fires.
	if got := (Spec{Kind: "bogus", Location: time.UTC}).Next(at); !got.IsZero() {
		t.Errorf("unknown kind Next = %v, want zero", got)
	}

	// A daily trigger may fire exactly at a future StartAt.
	daily := mustParse(t, Fields{At: "12:00", StartAt: "2026-06-03T12:00", Timezone: "UTC"})
	if got, want := daily.Next(at).Format(time.RFC3339), "2026-06-03T12:00:00Z"; got != want {
		t.Errorf("daily.Next = %s, want %s", got, want)
	}
}

func TestParseRejectsBadInputs(t *testing.T) {
	cases := []struct {
		f    Fields
		want string
	}{
		{Fields{Every: "1h", Timezone: "Mars/Olympus"}, `invalid timezone "Mars/Olympus"`},
		{Fields{Trigger: "once"}, "once trigger requires start_at"},
		{Fields{Trigger: "cron"}, "cron trigger requires schedule"},
		{Fields{Schedule: "not a cron"}, `invalid cron expression "not a cron"`},
		{Fields{Trigger: "hourly", Every: "1h"}, `invalid trigger "hourly"; must be once, interval, daily, weekly or cron`},
		{Fields{Every: "x"}, `invalid every "x"`},
	}
	for _, c := range cases {
		_, err := Parse(c.f)
		if err == nil || !strings.HasPrefix(err.Error(), c.want) {
			t.Errorf("Parse(%+v) error = %v, want prefix %q", c.f, err, c.want)
		}
	}
}
