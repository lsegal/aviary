package clidefs

import (
	"reflect"
	"testing"
)

// TestResumesSessions checks only a CLI that keeps its own session and
// declares a resume template reports that it resumes sessions.
func TestResumesSessions(t *testing.T) {
	resume := []Fragment{{Args: []string{"--resume", "{session}"}}}
	tests := []struct {
		name       string
		definition Definition
		want       bool
	}{
		{"resumable", Definition{Session: Session{Assign: AssignEngine}, Args: Args{Resume: resume}}, true},
		{"captured session", Definition{Session: Session{Assign: AssignCapture}, Args: Args{Resume: resume}}, true},
		{"in-process", Definition{InProcess: true, Session: Session{Assign: AssignEngine}, Args: Args{Resume: resume}}, false},
		{"sessionless", Definition{Session: Session{Assign: AssignNone}, Args: Args{Resume: resume}}, false},
		{"no resume args", Definition{Session: Session{Assign: AssignEngine}}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := test.definition.ResumesSessions(); got != test.want {
				t.Fatalf("ResumesSessions() = %v, want %v", got, test.want)
			}
		})
	}
}

// TestSupportsModes checks an in-process agent takes every known mode and no
// unknown one, and a CLI agent rejects an unknown mode.
func TestSupportsModes(t *testing.T) {
	inProcess := Definition{InProcess: true}
	for _, mode := range []Mode{ModeRun, ModeResume, ModeVision} {
		if !inProcess.Supports(mode) {
			t.Errorf("in-process agent does not support %q", mode)
		}
	}
	if inProcess.Supports(Mode("bogus")) {
		t.Error("in-process agent supports an unknown mode")
	}
	cli := Definition{Args: Args{Run: []Fragment{{Args: []string{"go"}}}, Vision: []Fragment{{Args: []string{"look"}}}}}
	if !cli.Supports(ModeVision) {
		t.Error("CLI agent with a vision template does not support vision")
	}
	if cli.Supports(Mode("bogus")) {
		t.Error("CLI agent supports an unknown mode")
	}
}

// TestRenderConditionsAndPlaceholders checks every fragment condition renders
// its fragment only when it holds, negations invert it, and every value
// placeholder substitutes while unknown placeholders stay literal.
func TestRenderConditionsAndPlaceholders(t *testing.T) {
	definition := Definition{Args: Args{Run: []Fragment{
		{When: "remoteControl", Args: []string{"--rc", "{settings}"}},
		{When: "oneShot", Args: []string{"--one-shot"}},
		{When: "noCheckout", Args: []string{"--no-checkout"}},
		{When: "!yolo", Args: []string{"--careful"}},
		{When: "level", Args: []string{"--level={level}"}},
		{When: "image", Args: []string{"--image", "{image}"}},
		{When: "sessionName", Args: []string{"--name", "{sessionName}"}},
		{Args: []string{"{unknown}-{model}", "{prompt}"}},
	}}}

	got := definition.Render(ModeRun, Values{Prompt: "hi", Model: "m"})
	want := []string{"--careful", "{unknown}-m", "hi"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("bare argv = %#v, want %#v", got, want)
	}

	got = definition.Render(ModeRun, Values{
		Prompt: "hi", Model: "m", Level: "high", Image: "shot.png",
		Settings: "{}", SessionName: "job", RemoteControl: true,
		OneShot: true, NoCheckout: true, Approval: ApprovalFull,
	})
	want = []string{
		"--rc", "{}", "--one-shot", "--no-checkout", "--level=high",
		"--image", "shot.png", "--name", "job", "{unknown}-m", "hi",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("full argv = %#v, want %#v", got, want)
	}
}

// TestRenderApprovalArgsOverride checks caller-supplied approval arguments
// replace the ones the approval mode would render.
func TestRenderApprovalArgsOverride(t *testing.T) {
	definition := Definition{Args: Args{Run: []Fragment{{Args: []string{"{approval}", "{prompt}"}}}}}
	got := definition.Render(ModeRun, Values{Prompt: "p", ApprovalArgs: []string{"--allow", "Read"}})
	want := []string{"--allow", "Read", "p"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("argv = %#v, want %#v", got, want)
	}
}

// TestValueOfAnUnknownName checks a name that is not a value placeholder reads
// as absent, so a condition on it does not hold.
func TestValueOfAnUnknownName(t *testing.T) {
	values := Values{Prompt: "p", Session: "s"}
	if got := values.value("bogus"); got != "" {
		t.Fatalf("value(bogus) = %q, want empty", got)
	}
	if values.holds("bogus") {
		t.Fatal("an unknown condition held")
	}
	if !values.holds("session") {
		t.Fatal("a present session did not hold")
	}
}

// TestSessionPattern checks the capture expression compiles only for a
// capturing agent that declares one, and an invalid one yields nil.
func TestSessionPattern(t *testing.T) {
	tests := []struct {
		name    string
		session Session
		match   string
	}{
		{"capture", Session{Assign: AssignCapture, Capture: `session: (\S+)`}, "abc"},
		{"engine assigned", Session{Assign: AssignEngine, Capture: `session: (\S+)`}, ""},
		{"no expression", Session{Assign: AssignCapture}, ""},
		{"invalid expression", Session{Assign: AssignCapture, Capture: `(`}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			expr := Definition{Session: test.session}.SessionPattern()
			if test.match == "" {
				if expr != nil {
					t.Fatalf("SessionPattern() = %v, want nil", expr)
				}
				return
			}
			if expr == nil {
				t.Fatal("SessionPattern() = nil")
			}
			if got := expr.FindStringSubmatch("session: abc"); len(got) < 2 || got[1] != test.match {
				t.Fatalf("match = %#v, want %q", got, test.match)
			}
		})
	}
}
