package clidoctor

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lsegal/aviary/internal/clidefs"
)

// TestNewSkillsNoteIsEmptyForAnUnknownAgent checks the real doctor's skills
// reader says nothing about a name no registered CLI installs skills for,
// rather than guessing at one.
func TestNewSkillsNoteIsEmptyForAnUnknownAgent(t *testing.T) {
	doctor := New(testDoctorRegistry(t))
	if doctor.SkillsNote == nil {
		t.Fatal("New() left SkillsNote nil, want the real reader")
	}
	if note := doctor.SkillsNote("no-such-agent"); note != "" {
		t.Errorf("SkillsNote(no-such-agent) = %q, want empty", note)
	}
}

// TestProbeOfAnUnknownAgentRunsNothing checks a name the registry does not
// know is reported by name alone, with its auth unknown and no probe run.
func TestProbeOfAnUnknownAgentRunsNothing(t *testing.T) {
	doctor := stubDoctor(t, nil, noProbe, noProbe, noProbe, nil)
	doctor.LookPath = func(string) (string, error) {
		t.Fatal("LookPath called for an unregistered agent")
		return "", nil
	}
	report := doctor.Probe(context.Background(), "no-such-agent")
	want := Report{Name: "no-such-agent", Auth: Unknown}
	if report.Name != want.Name || report.Auth != want.Auth || report.Binary != "" || report.Path != "" {
		t.Errorf("Probe() = %+v, want only the name and unknown auth", report)
	}
}

// TestDoctorVersionAgainstTheMinimum checks each answer a version probe can
// give for a definition with a minimum: a version that clears it carries no
// note, and one that cannot be compared says so rather than calling the CLI
// too old.
func TestDoctorVersionAgainstTheMinimum(t *testing.T) {
	cases := []struct {
		name     string
		output   string
		wantNote string
	}{
		{name: "new enough", output: "2.1.0", wantNote: ""},
		{name: "unparseable", output: "nightly build", wantNote: "could not be compared with the required 2.0.0 or newer"},
		{name: "too old", output: "1.0.0", wantNote: "older than the required 2.0.0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			version := func(string) (string, bool) { return tc.output, true }
			doctor := stubDoctor(t, map[string]bool{"old": true}, version, noProbe, noProbe, nil)
			report := doctor.Probe(context.Background(), "old")
			if report.Version != tc.output {
				t.Errorf("version = %q, want %q", report.Version, tc.output)
			}
			if report.VersionNote != tc.wantNote {
				t.Errorf("versionNote = %q, want %q", report.VersionNote, tc.wantNote)
			}
		})
	}
}

// TestJoinNotes checks notes are joined with a semicolon and an empty one is
// skipped on either side.
func TestJoinNotes(t *testing.T) {
	cases := []struct{ a, b, want string }{
		{"", "", ""},
		{"", "second", "second"},
		{"first", "", "first"},
		{"first", "second", "first; second"},
	}
	for _, tc := range cases {
		if got := joinNotes(tc.a, tc.b); got != tc.want {
			t.Errorf("joinNotes(%q, %q) = %q, want %q", tc.a, tc.b, got, tc.want)
		}
	}
}

// TestDeclaredModelsReportsANoteOnlyDefinition checks a definition with no
// list but its own models note reports that note, trimmed, instead of the
// generic "any model" answer.
func TestDeclaredModelsReportsANoteOnlyDefinition(t *testing.T) {
	definition := clidefs.Definition{Name: "routed", Doctor: clidefs.Doctor{ModelsNote: "  provider/model as configured  "}}
	models, note := declaredModels(definition)
	if models != nil {
		t.Errorf("models = %v, want none", models)
	}
	if note != "provider/model as configured" {
		t.Errorf("note = %q, want the definition's trimmed note", note)
	}
}

// TestRunProbeWithNoCommandFails checks an empty argv is a failed probe
// rather than a panic.
func TestRunProbeWithNoCommandFails(t *testing.T) {
	out, ok := RunProbe(context.Background(), nil, clidefs.Doctor{}, nil)
	if ok || out != nil {
		t.Errorf("RunProbe(nil) = %q, %v, want nil, false", out, ok)
	}
}

// TestRunProbeConversationFailsWhenItCannotStart checks a conversational
// probe that cannot wire its pipes or start its process reports failure with
// no output instead of hanging on a conversation that never began.
func TestRunProbeConversationFailsWhenItCannotStart(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-such-cli")
	cases := []struct {
		name string
		cmd  func() *exec.Cmd
	}{
		{name: "stdin already set", cmd: func() *exec.Cmd {
			cmd := exec.Command(missing)
			cmd.Stdin = strings.NewReader("")
			return cmd
		}},
		{name: "stdout already set", cmd: func() *exec.Cmd {
			cmd := exec.Command(missing)
			cmd.Stdout = &bytes.Buffer{}
			return cmd
		}},
		{name: "binary missing", cmd: func() *exec.Cmd { return exec.Command(missing) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, ok := runProbeConversation(tc.cmd(), clidefs.Doctor{}, []string{"hello"})
			if ok || out != nil {
				t.Errorf("runProbeConversation() = %q, %v, want nil, false", out, ok)
			}
		})
	}
}
