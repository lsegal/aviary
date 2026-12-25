package clidefs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestAllowListJSONEdgeStates checks a non-array value is rejected, [] decodes
// to the declared empty list, and a declared list built with no values writes
// back as [] rather than null.
func TestAllowListJSONEdgeStates(t *testing.T) {
	var list AllowList
	if err := json.Unmarshal([]byte(`"low"`), &list); err == nil {
		t.Fatal("a string value decoded without error, want an error")
	}
	if list.Declared() {
		t.Error("a failed decode left the list declared")
	}
	if err := json.Unmarshal([]byte(`[]`), &list); err != nil {
		t.Fatal(err)
	}
	if !list.AcceptsNothing() || list.Admits("low") {
		t.Errorf("[] = %+v, want a declared list that admits nothing", list)
	}
	raw, err := json.Marshal(NewAllowList())
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != "[]" {
		t.Errorf("empty declared list marshals to %s, want []", raw)
	}
}

// TestQuotaTimeoutDurationFallsBack checks an unparseable or non-positive
// timeout falls back to the default rather than bounding the read by it.
func TestQuotaTimeoutDurationFallsBack(t *testing.T) {
	for _, timeout := range []string{"soon", "0s", "-5s"} {
		if got := (Quota{Timeout: timeout}).TimeoutDuration(); got != DefaultQuotaTimeout {
			t.Errorf("timeout %q = %v, want the default %v", timeout, got, DefaultQuotaTimeout)
		}
	}
	if got := (Quota{Timeout: "3s"}).TimeoutDuration(); got != 3*time.Second {
		t.Errorf("timeout 3s = %v", got)
	}
}

// TestConfiguredModelEmptyWithoutAReadableSetting checks each way the
// configured model is unknown comes back empty: no file declared, a config
// home that cannot be resolved, and a file that does not parse.
func TestConfiguredModelEmptyWithoutAReadableSetting(t *testing.T) {
	spec := &DefaultModelConfig{File: "config.toml", Key: "model"}
	if got := (Definition{ConfigHome: &ConfigHome{Env: "FAKE_HOME_3367"}}).ConfiguredModel(); got != "" {
		t.Errorf("no declared file = %q, want empty", got)
	}

	t.Setenv("FAKE_HOME_3367", "")
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("home", "")
	unresolvable := Definition{
		ConfigHome: &ConfigHome{Env: "FAKE_HOME_3367", Default: "~/.fake"},
		Doctor:     Doctor{DefaultModelConfig: spec},
	}
	if _, err := unresolvable.ConfigHome.Home(); err == nil {
		t.Skip("the home directory resolves without HOME on this platform")
	}
	if got := unresolvable.ConfiguredModel(); got != "" {
		t.Errorf("unresolvable home = %q, want empty", got)
	}

	dir := t.TempDir()
	t.Setenv("FAKE_HOME_3367", dir)
	for name, body := range map[string]string{
		"config.toml":   "model = \n",
		"settings.json": `{"model":`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		definition := unresolvable
		definition.Doctor.DefaultModelConfig = &DefaultModelConfig{File: name, Key: "model"}
		if got := definition.ConfiguredModel(); got != "" {
			t.Errorf("malformed %s = %q, want empty", name, got)
		}
	}
}

// TestAuthDetailFromEdgeCases checks the auth detail is empty when the JSON
// path finds nothing, no pattern is declared or it does not compile, and that
// a pattern without a capture group yields its whole trimmed match.
func TestAuthDetailFromEdgeCases(t *testing.T) {
	for name, tc := range map[string]struct {
		doctor Doctor
		output string
		want   string
	}{
		"json path misses":       {Doctor{AuthDetailJSON: "account.email"}, `{"other":1}`, ""},
		"json path hits":         {Doctor{AuthDetailJSON: "account.email"}, `{"account":{"email":"a@b"}}`, "a@b"},
		"no pattern":             {Doctor{AuthDetail: "  "}, "Logged in", ""},
		"invalid pattern":        {Doctor{AuthDetail: "("}, "Logged in", ""},
		"no match":               {Doctor{AuthDetail: `as (\S+)`}, "Logged out", ""},
		"capture group":          {Doctor{AuthDetail: `as (\S+)`}, "Logged in as me\n", "me"},
		"whole match no capture": {Doctor{AuthDetail: `API key\s*`}, "using API key  ", "API key"},
	} {
		if got := tc.doctor.AuthDetailFrom(tc.output); got != tc.want {
			t.Errorf("%s: AuthDetailFrom = %q, want %q", name, got, tc.want)
		}
	}
}

// TestReadsPromptFromStdinInPerMode checks each mode reports stdin prompts only
// when its own template carries the prompt argument, a resume falls back to
// the run template for an agent with no session, and an agent without
// promptStdin or an unknown mode never reads stdin.
func TestReadsPromptFromStdinInPerMode(t *testing.T) {
	prompt := []Fragment{{Args: []string{"-p", "{prompt}"}}}
	other := []Fragment{{Args: []string{"--quiet"}}}
	definition := Definition{
		PromptStdin: &[]string{"-"},
		Args:        Args{Run: prompt, Resume: other, Vision: prompt},
	}
	for mode, want := range map[Mode]bool{ModeRun: true, ModeResume: false, ModeVision: true, Mode("other"): false} {
		if got := definition.ReadsPromptFromStdinIn(mode); got != want {
			t.Errorf("mode %q = %v, want %v", mode, got, want)
		}
	}

	sessionless := definition
	sessionless.Args.Resume = nil
	sessionless.Session.Assign = AssignNone
	if !sessionless.ReadsPromptFromStdinIn(ModeResume) {
		t.Error("a sessionless resume does not follow the run template")
	}

	noStdin := definition
	noStdin.PromptStdin = nil
	if noStdin.ReadsPromptFromStdinIn(ModeRun) {
		t.Error("an agent without promptStdin reads stdin")
	}
}
