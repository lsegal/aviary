package config

import (
	"maps"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/lsegal/aviary/internal/clidefs"
)

func TestProjectsDefaults(t *testing.T) {
	var p ProjectsConfig
	if p.EffectiveConcurrency() != DefaultProjectsConcurrency || p.EffectiveInterval() != DefaultProjectsBrowserInterval {
		t.Fatalf("defaults = %d, %s", p.EffectiveConcurrency(), p.EffectiveInterval())
	}
	if p.EffectiveDelivery() != "browser" || p.EffectiveFilter() != DefaultProjectsFilter {
		t.Fatalf("defaults = %q, %q", p.EffectiveDelivery(), p.EffectiveFilter())
	}
	p = ProjectsConfig{Concurrency: 5, Interval: "2m", Delivery: "Webhook", Filter: []string{"label:bug", "author:@me"}}
	if p.EffectiveConcurrency() != 5 || p.EffectiveInterval() != 2*time.Minute || p.EffectiveDelivery() != "webhook" {
		t.Fatalf("overrides = %d, %s, %s", p.EffectiveConcurrency(), p.EffectiveInterval(), p.EffectiveDelivery())
	}
	if p.EffectiveFilter() != "label:bug author:@me" {
		t.Fatalf("overrides = %q", p.EffectiveFilter())
	}
}

func TestProjectsDeliveryInterval(t *testing.T) {
	if got := (ProjectsConfig{}).EffectiveInterval(); got != 20*time.Second {
		t.Fatalf("browser delivery interval = %s, want 20s", got)
	}
	for _, mode := range []string{"poll", "webhook", "Poll"} {
		p := ProjectsConfig{Delivery: mode}
		if p.EffectiveDelivery() != strings.ToLower(mode) || p.EffectiveInterval() != DefaultProjectsInterval {
			t.Fatalf("%s = %q every %s", mode, p.EffectiveDelivery(), p.EffectiveInterval())
		}
	}
	if got := (ProjectsConfig{Delivery: "browser", Interval: "1m"}).EffectiveInterval(); got != time.Minute {
		t.Fatalf("explicit interval = %s", got)
	}
}

func TestProjectsTargetsDropDuplicates(t *testing.T) {
	p := AgentProjectsConfig{{Target: "o/r"}, {Target: " o/r "}, {Target: ""}, {Target: "o/s"}}
	if got := strings.Join(p.Targets(), ","); got != "o/r,o/s" {
		t.Fatalf("targets = %s", got)
	}
}

// TestProjectsSectionOnlyHoldsChangedValues checks a config with no project
// settings writes no projects: section, and one changed value writes only
// that value.
func TestProjectsSectionOnlyHoldsChangedValues(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := Default()
	if err := Save(path, &cfg); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "projects") {
		t.Fatalf("default config wrote a projects section:\n%s", data)
	}
	cfg.Agents = []AgentConfig{{Name: "coder", Model: Models("m")}}
	if err := Save(path, &cfg); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	if strings.Contains(string(data), "projects") {
		t.Fatalf("an agent without projects wrote a projects section:\n%s", data)
	}
	cfg.Projects.NoMerge = true
	if err := Save(path, &cfg); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	if !strings.Contains(string(data), "\nprojects:\n  no_merge: true\n") || strings.Contains(string(data), "    projects:") {
		t.Fatalf("config = \n%s", data)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !loaded.Projects.NoMerge || loaded.Projects.IsZero() {
		t.Fatalf("loaded projects = %+v", loaded.Projects)
	}
}

func TestProjectsModelOverrideRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := Default()
	cfg.Projects.Model, cfg.Projects.Fallbacks = Models("claude/opus"), []string{"codex/gpt-5.6"}
	if cfg.Projects.IsZero() {
		t.Fatal("a model override counts as unset")
	}
	if err := Save(path, &cfg); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "\nprojects:\n  model: claude/opus\n  fallbacks:\n    - codex/gpt-5.6\n") {
		t.Fatalf("config = \n%s", data)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Projects.Model.String() != "claude/opus" || len(loaded.Projects.Fallbacks) != 1 || loaded.Projects.Fallbacks[0] != "codex/gpt-5.6" {
		t.Fatalf("loaded projects = %+v", loaded.Projects)
	}
	merged := ProjectsConfig{Model: Models("claude/sonnet"), Fallbacks: []string{"gemini/x"}}.Override(ProjectsConfig{Model: Models("claude/opus")})
	if merged.Model.String() != "claude/opus" || len(merged.Fallbacks) != 1 || merged.Fallbacks[0] != "gemini/x" {
		t.Fatalf("override = %+v", merged)
	}
}

func TestProjectReportsEnabledAndEvents(t *testing.T) {
	var unset *ProjectReportsConfig
	if unset.Enabled() || unset.Reports(ProjectReportFailed) {
		t.Fatal("unset reports are on")
	}
	all := &ProjectReportsConfig{Agent: "bot", Targets: []string{"session:projects"}}
	for _, event := range ProjectReportEvents {
		if !all.Reports(event) {
			t.Errorf("reports without events skip %s", event)
		}
	}
	some := &ProjectReportsConfig{Agent: "bot", Targets: []string{"session:projects"}, Events: []string{" Failed "}}
	if !some.Reports(ProjectReportFailed) || some.Reports(ProjectReportMerged) {
		t.Fatalf("event filter not applied: %+v", some)
	}
}

func TestValidateProjectReports(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{{Name: "bot", Model: Models("m")}}}
	if err := cfg.ValidateProjectReports(nil); err != nil {
		t.Fatalf("nil reports: %v", err)
	}
	if err := cfg.ValidateProjectReports(&ProjectReportsConfig{Agent: "bot", Targets: []string{"session:x"}, Events: []string{"merged", "waiting"}}); err != nil {
		t.Fatalf("valid reports: %v", err)
	}
	for name, reports := range map[string]*ProjectReportsConfig{
		"no agent":      {Targets: []string{"session:x"}},
		"unknown agent": {Agent: "ghost", Targets: []string{"session:x"}},
		"no targets":    {Agent: "bot"},
		"bad event":     {Agent: "bot", Targets: []string{"session:x"}, Events: []string{"started"}},
	} {
		if err := cfg.ValidateProjectReports(reports); err == nil {
			t.Errorf("%s: accepted %+v", name, reports)
		}
	}
}

// TestProjectReportsRoundTrip checks reports are written only for a project
// that opted in and load back unchanged.
func TestProjectReportsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := Default()
	cfg.Agents = []AgentConfig{{Name: "bot", Model: Models("m"), Projects: AgentProjectsConfig{
		{Target: "acme/quiet"},
		{Target: "acme/app", Reports: &ProjectReportsConfig{Agent: "bot", Targets: []string{"channel:Main"}, Events: []string{"failed"}}},
	}}}
	if err := Save(path, &cfg); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), "    projects:\n      - target: acme/quiet\n") {
		t.Fatalf("projects: is not a plain list under the agent:\n%s", data)
	}
	if got := strings.Count(string(data), "reports:"); got != 1 {
		t.Fatalf("config has %d reports sections:\n%s", got, data)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Agents[0].Projects[0].Reports != nil {
		t.Fatalf("quiet project loaded reports: %+v", loaded.Agents[0].Projects[0].Reports)
	}
	reports := loaded.Agents[0].Projects[1].Reports
	if !reports.Enabled() || reports.Agent != "bot" || reports.Targets[0] != "channel:Main" || !reports.Reports(ProjectReportFailed) || reports.Reports(ProjectReportMerged) {
		t.Fatalf("loaded reports = %+v", reports)
	}
}

func TestProjectToolsByPreset(t *testing.T) {
	if ToolGroup("project_job_stop") != "project" {
		t.Fatalf("group = %q", ToolGroup("project_job_stop"))
	}
	if !IsToolAllowedByPreset(PermissionsPresetStandard, "project_status") || !IsToolAllowedByPreset(PermissionsPresetFull, "project_job_stop") {
		t.Fatal("standard and full presets should allow project tools")
	}
	if IsToolAllowedByPreset(PermissionsPresetMinimal, "project_job_stop") {
		t.Fatal("the minimal preset should block project tools")
	}
}

// TestProjectsLiveUnderTheirAgent checks the engine sees every agent's
// projects with their owners, under the one shared top-level projects:
// settings.
func TestProjectsLiveUnderTheirAgent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	yaml := `agents:
  - name: coder
    model: cli/claude/opus
    projects:
      - target: acme/app
  - name: docs
    model: cli/codex/gpt-5
    projects:
      - target: acme/docs
projects:
  concurrency: 5
`
	if err := os.WriteFile(path, []byte(yaml), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := AgentProjectsConfig(cfg.ProjectList()).Targets(); !slices.Equal(got, []string{"acme/app", "acme/docs"}) {
		t.Fatalf("targets = %v", got)
	}
	if cfg.Projects.Concurrency != 5 || cfg.Projects.NoMerge {
		t.Fatalf("shared settings = %+v", cfg.Projects)
	}
	if cfg.ProjectOwner("acme/app") != "coder" || cfg.ProjectOwner("acme/docs") != "docs" || cfg.ProjectOwner("acme/other") != "" {
		t.Fatalf("owners = %v", cfg.ProjectOwners())
	}
}

func TestValidateRejectsAProjectOwnedTwice(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{
		{Name: "a", Model: Models("cli/claude/opus"), Projects: AgentProjectsConfig{{Target: "o/r"}}},
		{Name: "b", Model: Models("cli/claude/opus"), Projects: AgentProjectsConfig{{Target: "o/r"}}},
	}}
	for _, issue := range Validate(cfg, nil) {
		if issue.Field == "agents[1].projects[0]" && issue.Level == LevelError {
			return
		}
	}
	t.Fatalf("issues = %+v", Validate(cfg, nil))
}

func TestValidateWarnsOnATaskForAnotherAgentsProject(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{
		{Name: "a", Model: Models("cli/claude/opus"), Projects: AgentProjectsConfig{{Target: "o/a"}},
			Tasks: []TaskConfig{{Name: "mine", Schedule: "0 3 * * *", Project: "o/a", Prompt: "x"}}},
		{Name: "b", Model: Models("cli/claude/opus"), Projects: AgentProjectsConfig{{Target: "o/b"}},
			Tasks: []TaskConfig{{Name: "theirs", Schedule: "0 3 * * *", Project: "o/a", Prompt: "x"}}},
	}}
	var fields []string
	for _, issue := range Validate(cfg, nil) {
		if strings.HasSuffix(issue.Field, ".project") {
			fields = append(fields, issue.Field+" "+string(issue.Level))
		}
	}
	if !slices.Equal(fields, []string{"agents[1].tasks[0].project WARN"}) {
		t.Fatalf("project issues = %v", fields)
	}
}

func TestProjectMode(t *testing.T) {
	for mode, want := range map[string]string{"": ProjectModeWatch, "watch": ProjectModeWatch, " Manual ": ProjectModeManual} {
		if got, err := NormalizeProjectMode(mode); err != nil || got != want {
			t.Errorf("NormalizeProjectMode(%q) = %q, %v; want %q", mode, got, err, want)
		}
	}
	if _, err := NormalizeProjectMode("sometimes"); err == nil || !strings.Contains(err.Error(), "use watch or manual") {
		t.Errorf("NormalizeProjectMode accepted an unknown mode: %v", err)
	}
	list := AgentProjectsConfig{{Target: "acme/inherit"}, {Target: "acme/manual", Mode: "manual"}, {Target: "acme/manual", Mode: "watch"}, {Target: "acme/watch", Mode: "watch"}}
	if got := list.Modes(); !maps.Equal(got, map[string]string{"acme/manual": "manual", "acme/watch": "watch"}) {
		t.Errorf("Modes = %v", got)
	}
}

// A project's own mode overrides the shared mode; no override inherits it
// (issue #1371).
func TestProjectModeOverride(t *testing.T) {
	for mode, want := range map[string]string{"": "", "inherit": "", " Inherit ": "", "watch": ProjectModeWatch, "MANUAL": ProjectModeManual} {
		if got, err := NormalizeProjectModeOverride(mode); err != nil || got != want {
			t.Errorf("NormalizeProjectModeOverride(%q) = %q, %v; want %q", mode, got, err, want)
		}
	}
	if _, err := NormalizeProjectModeOverride("sometimes"); err == nil || !strings.Contains(err.Error(), "use watch, manual or inherit") {
		t.Errorf("NormalizeProjectModeOverride accepted an unknown mode: %v", err)
	}
	for _, tc := range []struct {
		global, override, mode, source string
	}{
		{"", "", ProjectModeWatch, ProjectModeSourceGlobal},
		{"manual", "", ProjectModeManual, ProjectModeSourceGlobal},
		{"manual", "inherit", ProjectModeManual, ProjectModeSourceGlobal},
		{"manual", "watch", ProjectModeWatch, ProjectModeSourceProject},
		{"watch", "manual", ProjectModeManual, ProjectModeSourceProject},
		{"bogus", "", ProjectModeWatch, ProjectModeSourceGlobal},
	} {
		mode, source := ProjectsConfig{Mode: tc.global}.ModeFor(tc.override)
		if mode != tc.mode || source != tc.source {
			t.Errorf("global %q, override %q: ModeFor = %q, %q; want %q, %q", tc.global, tc.override, mode, source, tc.mode, tc.source)
		}
	}
	if (ProjectsConfig{Mode: "manual"}).IsZero() {
		t.Error("a shared manual mode reads as empty settings")
	}
	if got := (ProjectsConfig{}).Override(ProjectsConfig{Mode: "manual"}).Mode; got != "manual" {
		t.Errorf("Override dropped the mode: %q", got)
	}
}

func TestProjectModeRoundTripAndValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := Default()
	cfg.Agents = []AgentConfig{{Name: "bot", Model: Models("m"), Projects: AgentProjectsConfig{{Target: "acme/watched"}, {Target: "acme/manual", Mode: ProjectModeManual}}}}
	if err := Save(path, &cfg); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if got := strings.Count(string(data), "mode:"); got != 1 {
		t.Fatalf("config has %d mode keys; omitting mode keeps watch:\n%s", got, data)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Agents[0].Projects[0].Mode != "" || loaded.Agents[0].Projects[1].Mode != ProjectModeManual {
		t.Fatalf("loaded projects = %+v", loaded.Agents[0].Projects)
	}
	cfg.Agents[0].Projects[0].Mode = "sometimes"
	issues := Validate(&cfg, nil)
	if !slices.ContainsFunc(issues, func(issue Issue) bool {
		return issue.Field == "agents[0].projects[0].mode" && strings.Contains(issue.Message, "unknown project mode")
	}) {
		t.Fatalf("an unknown mode passed validation: %+v", issues)
	}
	cfg.Agents[0].Projects[0].Mode = ""
	cfg.Projects.Mode = "sometimes"
	if issues := Validate(&cfg, nil); !slices.ContainsFunc(issues, func(issue Issue) bool {
		return issue.Field == "projects.mode" && strings.Contains(issue.Message, "unknown project mode")
	}) {
		t.Fatalf("an unknown shared mode passed validation: %+v", issues)
	}
}

func TestParseFinishedTTL(t *testing.T) {
	for value, want := range map[string]time.Duration{
		"336h": 336 * time.Hour,
		"14d":  14 * 24 * time.Hour,
		"2w":   14 * 24 * time.Hour,
		" 3D ": 3 * 24 * time.Hour,
		"0":    0,
		"90m":  90 * time.Minute,
	} {
		got, err := ParseFinishedTTL(value)
		if err != nil || got != want {
			t.Errorf("ParseFinishedTTL(%q) = %v, %v; want %v", value, got, err, want)
		}
	}
	for _, bad := range []string{"", "soon", "-1h", "-2d", "xd", "w"} {
		if _, err := ParseFinishedTTL(bad); err == nil {
			t.Errorf("ParseFinishedTTL(%q) accepted", bad)
		}
	}
}

func TestParseFinishedTTLOverflow(t *testing.T) {
	const day, week = 24 * time.Hour, 7 * 24 * time.Hour
	maxDays, maxWeeks := int64(math.MaxInt64/day), int64(math.MaxInt64/week)
	for value, want := range map[string]time.Duration{
		strconv.FormatInt(maxDays, 10) + "d":  time.Duration(maxDays) * day,
		strconv.FormatInt(maxWeeks, 10) + "w": time.Duration(maxWeeks) * week,
	} {
		if got, err := ParseFinishedTTL(value); err != nil || got != want {
			t.Errorf("ParseFinishedTTL(%q) = %v, %v; want %v", value, got, err, want)
		}
	}
	for _, long := range []string{
		strconv.FormatInt(maxDays+1, 10) + "d",
		strconv.FormatInt(maxWeeks+1, 10) + "w",
		"213504d", "99999999999d", "106752d", "30500w",
		"99999999999999999999d",
	} {
		_, err := ParseFinishedTTL(long)
		if err == nil || !strings.Contains(err.Error(), "too long") || !strings.Contains(err.Error(), "use 0") {
			t.Errorf("ParseFinishedTTL(%q) error = %v; want a too-long error", long, err)
		}
	}
	for _, negative := range []string{"-106752d", "-213504d", "-99999999999999999999d"} {
		if _, err := ParseFinishedTTL(negative); err == nil || strings.Contains(err.Error(), "too long") {
			t.Errorf("ParseFinishedTTL(%q) error = %v; want a non-too-long error", negative, err)
		}
	}
}

func TestFinishedTTLFor(t *testing.T) {
	var shared ProjectsConfig
	if ttl, source := shared.FinishedTTLFor(""); ttl != DefaultProjectsFinishedTTL || source != ProjectModeSourceGlobal {
		t.Fatalf("default finished_ttl = %v from %s", ttl, source)
	}
	shared.FinishedTTL = "1w"
	if ttl, source := shared.FinishedTTLFor("inherit"); ttl != 7*24*time.Hour || source != ProjectModeSourceGlobal {
		t.Fatalf("inherited finished_ttl = %v from %s", ttl, source)
	}
	if ttl, source := shared.FinishedTTLFor("12h"); ttl != 12*time.Hour || source != ProjectModeSourceProject {
		t.Fatalf("overridden finished_ttl = %v from %s", ttl, source)
	}
	projects := AgentProjectsConfig{{Target: "o/a", FinishedTTL: "3d"}, {Target: "o/b", FinishedTTL: "inherit"}, {Target: "o/c", FinishedTTL: "bogus"}}
	if got := projects.FinishedTTLs(); len(got) != 1 || got["o/a"] != "3d" {
		t.Fatalf("FinishedTTLs = %v", got)
	}
	if got := shared.Override(ProjectsConfig{FinishedTTL: "5d"}).FinishedTTL; got != "5d" {
		t.Fatalf("an overlay's finished_ttl = %q", got)
	}
}

func TestValidateFinishedTTL(t *testing.T) {
	cfg := Config{
		Agents:   []AgentConfig{{Name: "coder", Projects: AgentProjectsConfig{{Target: "o/a", FinishedTTL: "soon"}}}},
		Projects: ProjectsConfig{FinishedTTL: "-1h"},
	}
	issues := Validate(&cfg, nil)
	for _, field := range []string{"agents[0].projects[0].finished_ttl", "projects.finished_ttl"} {
		if !slices.ContainsFunc(issues, func(issue Issue) bool { return issue.Field == field }) {
			t.Errorf("an invalid %s passed validation: %+v", field, issues)
		}
	}

	// A day count past the Duration range is reported as too long, both for
	// a project override and for the shared value, instead of wrapping.
	cfg = Config{
		Agents:   []AgentConfig{{Name: "coder", Projects: AgentProjectsConfig{{Target: "o/a", FinishedTTL: "213504d"}}}},
		Projects: ProjectsConfig{FinishedTTL: "30500w"},
	}
	issues = Validate(&cfg, nil)
	for _, field := range []string{"agents[0].projects[0].finished_ttl", "projects.finished_ttl"} {
		if !slices.ContainsFunc(issues, func(issue Issue) bool {
			return issue.Field == field && strings.Contains(issue.Message, "too long")
		}) {
			t.Errorf("a too-long %s passed validation: %+v", field, issues)
		}
	}
}

func TestValidateProjectConcurrency(t *testing.T) {
	cfg := Config{Agents: []AgentConfig{{Name: "coder", Projects: AgentProjectsConfig{
		{Target: "o/zero", Concurrency: new(0)},
		{Target: "o/negative", Concurrency: new(-2)},
		{Target: "o/ok", Concurrency: new(3)},
		{Target: "o/unset"},
	}}}}
	issues := Validate(&cfg, nil)
	for _, field := range []string{"agents[0].projects[0].concurrency", "agents[0].projects[1].concurrency"} {
		if !slices.ContainsFunc(issues, func(issue Issue) bool { return issue.Field == field }) {
			t.Errorf("an invalid %s passed validation: %+v", field, issues)
		}
	}
	for _, field := range []string{"agents[0].projects[2].concurrency", "agents[0].projects[3].concurrency"} {
		if slices.ContainsFunc(issues, func(issue Issue) bool { return issue.Field == field }) {
			t.Errorf("a valid %s failed validation: %+v", field, issues)
		}
	}
	if got := cfg.Agents[0].Projects.Concurrencies(); !maps.Equal(got, map[string]int{"o/ok": 3}) {
		t.Errorf("Concurrencies = %v", got)
	}
}

func TestProjectConcurrencyYAML(t *testing.T) {
	var cfg Config
	if err := yaml.Unmarshal([]byte("agents:\n  - name: coder\n    projects:\n      - target: o/a\n        concurrency: 3\n      - target: o/b\n"), &cfg); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Agents[0].Projects.Concurrencies(); !maps.Equal(got, map[string]int{"o/a": 3}) {
		t.Errorf("Concurrencies = %v", got)
	}
	if err := yaml.Unmarshal([]byte("agents:\n  - name: coder\n    projects:\n      - target: o/a\n        concurrency: lots\n"), &cfg); err == nil {
		t.Error("a non-numeric concurrency loaded")
	}
}

// TestValidateProjectReportsTargets checks each target rejection path and that
// blank targets are skipped and channel targets resolve against the owner.
func TestValidateProjectReportsTargets(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{
		{Name: "other", Model: Models("m"), Channels: []ChannelConfig{{Type: "slack", ID: "ops"}}},
		{Name: "bot", Model: Models("m"), Channels: []ChannelConfig{{Type: "slack", ID: "c1", Name: "Alerts"}}},
	}}
	valid := &ProjectReportsConfig{Agent: " bot ", Targets: []string{"", "  ", "channel:alerts", "session:main"}, Events: []string{" Merged "}}
	if err := cfg.ValidateProjectReports(valid); err != nil {
		t.Fatalf("valid reports: %v", err)
	}
	for name, tc := range map[string]struct {
		targets []string
		want    string
	}{
		"silent target":      {[]string{"silent"}, `invalid report target "silent"`},
		"notify target":      {[]string{"notify"}, `invalid report target "notify"`},
		"codeloop target":    {[]string{"codeloop:o/r#1"}, `invalid report target "codeloop:o/r#1"`},
		"unparsable target":  {[]string{"session:"}, `invalid report target "session:"`},
		"other agent's chan": {[]string{"channel:ops"}, `agent "bot" has no channel named "ops"`},
		"missing channel":    {[]string{"session:x", "channel:nope"}, `agent "bot" has no channel named "nope"`},
	} {
		err := cfg.ValidateProjectReports(&ProjectReportsConfig{Agent: "bot", Targets: tc.targets})
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v; want it to contain %q", name, err, tc.want)
		}
	}
	err := cfg.ValidateProjectReports(&ProjectReportsConfig{Agent: "bot", Targets: []string{"  "}})
	if err == nil || !strings.Contains(err.Error(), "at least one target") {
		t.Errorf("blank targets: err = %v; want a missing-target error", err)
	}
	err = cfg.ValidateProjectReports(&ProjectReportsConfig{Agent: "bot", Targets: []string{"session:x"}, Events: []string{"merged", "started"}})
	if err == nil || !strings.Contains(err.Error(), `unknown report event "started"; use one of merged, failed, waiting`) {
		t.Errorf("bad event: err = %v", err)
	}
}

func TestJoinFilter(t *testing.T) {
	for _, tc := range []struct {
		filter []string
		want   string
	}{
		{nil, ""},
		{[]string{}, ""},
		{[]string{"", "  ", "\t"}, ""},
		{[]string{"label:bug"}, "label:bug"},
		{[]string{"  label:bug  "}, "label:bug"},
		{[]string{"label:bug", "assignee:@me"}, "label:bug assignee:@me"},
		{[]string{" is:open  label:bug ", "", "assignee:@me\n"}, "is:open label:bug assignee:@me"},
	} {
		if got := JoinFilter(tc.filter); got != tc.want {
			t.Errorf("JoinFilter(%q) = %q; want %q", tc.filter, got, tc.want)
		}
	}
}

func TestFilterFor(t *testing.T) {
	defaults := ProjectsConfig{}
	shared := ProjectsConfig{Filter: []string{"label:shared", "is:open"}}
	for _, tc := range []struct {
		name     string
		shared   ProjectsConfig
		override []string
		want     string
	}{
		{"no override, no shared", defaults, nil, DefaultProjectsFilter},
		{"blank override, no shared", defaults, []string{" ", ""}, DefaultProjectsFilter},
		{"no override uses shared", shared, nil, "label:shared is:open"},
		{"blank override uses shared", shared, []string{"  "}, "label:shared is:open"},
		{"single override", shared, []string{"label:mine"}, "label:mine"},
		{"multi override", defaults, []string{" label:mine ", "milestone:v2"}, "label:mine milestone:v2"},
	} {
		if got := tc.shared.FilterFor(tc.override); got != tc.want {
			t.Errorf("%s: FilterFor(%q) = %q; want %q", tc.name, tc.override, got, tc.want)
		}
	}
}

func TestProjectFilters(t *testing.T) {
	if got := (AgentProjectsConfig{}).Filters(); len(got) != 0 {
		t.Fatalf("empty projects: Filters() = %v; want empty", got)
	}
	projects := AgentProjectsConfig{
		{Target: "o/none"},
		{Target: "o/blank", Filter: []string{" ", ""}},
		{Target: "  ", Filter: []string{"label:orphan"}},
		{Target: " o/single ", Filter: []string{"label:bug"}},
		{Target: "o/multi", Filter: []string{"label:bug ", " assignee:@me"}},
		{Target: "o/single", Filter: []string{"label:later"}},
	}
	want := map[string]string{
		"o/single": "label:bug",
		"o/multi":  "label:bug assignee:@me",
	}
	if got := projects.Filters(); !maps.Equal(got, want) {
		t.Fatalf("Filters() = %v; want %v", got, want)
	}
}

// TestProjectsOverride checks every field Override lays over the base, and
// that unset overlay fields keep the base value.
func TestProjectsOverride(t *testing.T) {
	baseHook := &ProjectsWebhookConfig{Path: "/base"}
	base := ProjectsConfig{
		Concurrency:       2,
		Interval:          "1m",
		Delivery:          "poll",
		ReadyState:        "Ready",
		Filter:            []string{"label:base"},
		AllIssues:         true,
		AllowedCommenters: []string{"alice"},
		Mode:              ProjectModeWatch,
		FinishedTTL:       "7d",
		ApprovalMode:      clidefs.ApprovalMode("base-mode"),
		Yolo:              true,
		BrowserVision:     true,
		BrowserVisible:    true,
		NoMerge:           true,
		NoChangelog:       true,
		Model:             Models("claude/sonnet"),
		Fallbacks:         []string{"gemini/base"},
		QuotaLowWater:     10,
		UnblockInterval:   "10m",
		UnblockAgent:      "base-agent",
		UnblockModel:      Models("claude/haiku"),
		ChatModel:         Models("claude/chat"),
		ChatFallbacks:     []string{"gemini/chat"},
		TempDirs:          []string{"/tmp/base"},
		Webhook:           baseHook,
	}

	if got := base.Override(ProjectsConfig{}); !reflect.DeepEqual(got, base) {
		t.Fatalf("empty overlay changed base:\n got %+v\nwant %+v", got, base)
	}
	// Non-positive numbers and empty slices are unset too.
	if got := base.Override(ProjectsConfig{Concurrency: -1, QuotaLowWater: -5, Filter: []string{}, Fallbacks: []string{}}); !reflect.DeepEqual(got, base) {
		t.Fatalf("zero-valued overlay changed base:\n got %+v\nwant %+v", got, base)
	}

	overlayHook := &ProjectsWebhookConfig{Path: "/overlay"}
	overlay := ProjectsConfig{
		Concurrency:       5,
		Interval:          "2m",
		Delivery:          "webhook",
		ReadyState:        "Todo",
		Filter:            []string{"label:overlay"},
		AllowedCommenters: []string{"bob"},
		Mode:              ProjectModeManual,
		FinishedTTL:       "1d",
		ApprovalMode:      clidefs.ApprovalMode("overlay-mode"),
		Model:             Models("claude/opus"),
		Fallbacks:         []string{"gemini/overlay"},
		QuotaLowWater:     20,
		UnblockInterval:   "0",
		UnblockAgent:      "overlay-agent",
		UnblockModel:      Models("claude/opus"),
		ChatModel:         Models("claude/chat2"),
		ChatFallbacks:     []string{"gemini/chat2"},
		TempDirs:          []string{"/tmp/overlay"},
		Webhook:           overlayHook,
	}
	want := overlay
	// Booleans only ever turn on, so the base's true values survive.
	want.AllIssues, want.Yolo, want.BrowserVision, want.BrowserVisible, want.NoMerge, want.NoChangelog = true, true, true, true, true, true
	if got := base.Override(overlay); !reflect.DeepEqual(got, want) {
		t.Fatalf("full overlay:\n got %+v\nwant %+v", got, want)
	}
	if base.Webhook != baseHook || base.Model.String() != "claude/sonnet" {
		t.Fatalf("Override mutated its receiver: %+v", base)
	}

	// An overlay turns booleans on over an empty base.
	flags := ProjectsConfig{AllIssues: true, Yolo: true, BrowserVision: true, BrowserVisible: true, NoMerge: true, NoChangelog: true}
	if got := (ProjectsConfig{}).Override(flags); !reflect.DeepEqual(got, flags) {
		t.Fatalf("boolean overlay:\n got %+v\nwant %+v", got, flags)
	}
}

func TestValidateProjectReserve(t *testing.T) {
	cfg := Config{Projects: ProjectsConfig{Concurrency: 4}, Agents: []AgentConfig{{Name: "coder", Projects: AgentProjectsConfig{
		{Target: "o/zero", Reserve: new(0)},
		{Target: "o/over", Reserve: new(3), Concurrency: new(2)},
		{Target: "o/ok", Reserve: new(2)},
		{Target: "o/unset"},
	}}}}
	issues := Validate(&cfg, nil)
	for _, field := range []string{"agents[0].projects[0].reserve", "agents[0].projects[1].reserve"} {
		if !slices.ContainsFunc(issues, func(issue Issue) bool { return issue.Field == field }) {
			t.Errorf("an invalid %s passed validation: %+v", field, issues)
		}
	}
	for _, field := range []string{"agents[0].projects[2].reserve", "agents[0].projects[3].reserve", "agents[].projects[].reserve"} {
		if slices.ContainsFunc(issues, func(issue Issue) bool { return issue.Field == field }) {
			t.Errorf("a valid %s failed validation: %+v", field, issues)
		}
	}
	if got := cfg.Agents[0].Projects.Reserves(); !maps.Equal(got, map[string]int{"o/ok": 2}) {
		t.Errorf("Reserves = %v", got)
	}
}

func TestValidateReservedTotal(t *testing.T) {
	cfg := Config{Projects: ProjectsConfig{Concurrency: 3}, Agents: []AgentConfig{
		{Name: "a", Projects: AgentProjectsConfig{{Target: "o/a", Reserve: new(2)}}},
		{Name: "b", Projects: AgentProjectsConfig{{Target: "o/b", Reserve: new(2)}}},
	}}
	issues := Validate(&cfg, nil)
	if !slices.ContainsFunc(issues, func(issue Issue) bool {
		return issue.Field == "agents[].projects[].reserve" && strings.Contains(issue.Message, "reserve 4 slots in total, above the shared projects.concurrency of 3")
	}) {
		t.Errorf("reservations above the global limit passed validation: %+v", issues)
	}
	cfg.Projects.Concurrency = 4
	if err := cfg.ReservedTotalError(); err != nil {
		t.Errorf("reservations at the global limit failed: %v", err)
	}
}

func TestProjectReserveYAML(t *testing.T) {
	var cfg Config
	if err := yaml.Unmarshal([]byte("agents:\n  - name: coder\n    projects:\n      - target: o/a\n        reserve: 1\n      - target: o/b\n"), &cfg); err != nil {
		t.Fatal(err)
	}
	if got := cfg.Agents[0].Projects.Reserves(); !maps.Equal(got, map[string]int{"o/a": 1}) {
		t.Errorf("Reserves = %v", got)
	}
}
