package projects

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/testenv"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/projects/core"
)

// configuredAPITestManager is apiTestManager reconciled to cfg before its
// stopped engine is attached, so the reconcile does not restart it.
func configuredAPITestManager(t *testing.T, cfg *config.Config, jobs ...core.JobSnapshot) *Manager {
	t.Helper()
	m := newTestManager(t)
	m.Reconcile(cfg)
	m.running = &engineRun{engine: &Engine{Targets: []string{"o/r"}, StatePath: filepath.Join(t.TempDir(), "state.json"), Out: &testenv.LogBuffer{}}}
	m.snapshot.Store(&core.Snapshot{Targets: []string{"o/r"}, Jobs: jobs, Running: 1, Concurrency: 3})
	return m
}

func TestJobListQueryValidate(t *testing.T) {
	for _, tc := range []struct {
		name  string
		query JobListQuery
		want  string
	}{
		{"empty", JobListQuery{}, ""},
		{"valid", JobListQuery{Status: "failed", Offset: 5, Limit: 10}, ""},
		{"unknown status", JobListQuery{Status: "bogus"}, `unknown status "bogus": must be one of active, waiting`},
		{"negative offset", JobListQuery{Offset: -1}, "offset must not be negative, got -1"},
		{"negative limit", JobListQuery{Limit: -2}, "limit must not be negative, got -2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.query.Validate()
			if tc.want == "" {
				if err != nil {
					t.Fatalf("Validate() = %v, want nil", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("Validate() = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

// A manual project's cached issue count is dropped, and a spent GitHub
// budget is reported with its reset time when it has one.
func TestStatusDropsManualCountsAndReportsRateLimit(t *testing.T) {
	cfg := ownedBy(config.ProjectsConfig{}, "o/r", "o/m")
	cfg.Agents[0].Projects[1].Mode = config.ProjectModeManual
	m := configuredAPITestManager(t, cfg)
	reset := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	m.snapshot.Store(&core.Snapshot{
		Targets:     []string{"o/r", "o/m"},
		IssueCounts: map[string]int{"o/r": 3, "o/m": 7},
		RateLimit:   core.GitHubRateLimit{Limited: true, Limit: 5000, Remaining: 0, Reset: reset},
	})
	status := m.Status(t.Context(), 0, nil)
	if counts := status["issue_counts"].(map[string]int); !reflect.DeepEqual(counts, map[string]int{"o/r": 3}) {
		t.Errorf("issue_counts = %v, want only the watched project's", counts)
	}
	want := map[string]any{"limited": true, "remaining": 0, "limit": 5000, "reset": reset}
	if got := status["github_rate_limit"]; !reflect.DeepEqual(got, want) {
		t.Errorf("github_rate_limit = %v, want %v", got, want)
	}

	m.snapshot.Store(&core.Snapshot{Targets: []string{"o/r"}, RateLimit: core.GitHubRateLimit{Limit: 5000, Remaining: 4200}})
	status = m.Status(t.Context(), 0, nil)
	want = map[string]any{"limited": false, "remaining": 4200, "limit": 5000}
	if got := status["github_rate_limit"]; !reflect.DeepEqual(got, want) {
		t.Errorf("github_rate_limit without a reset = %v, want %v", got, want)
	}

	m.snapshot.Store(&core.Snapshot{Targets: []string{"o/r"}})
	if _, ok := m.Status(t.Context(), 0, nil)["github_rate_limit"]; ok {
		t.Error("github_rate_limit reported before any budget was read")
	}
}

// Two entries with one key can't be diffed, so the list carries its
// revision but is never stored for a later delta.
func TestListJobsPageWithDuplicateKeysSkipsDelta(t *testing.T) {
	m, _ := apiTestManager(t,
		core.JobSnapshot{Target: "o/r", Number: 1, Status: "active"},
		core.JobSnapshot{Target: "o/r", Number: 1, Status: "failed"},
	)
	list := m.ListJobsPage(JobListQuery{Revision: "old"})
	if list["revision"] == nil || list["revision"] == "" {
		t.Fatalf("list = %v, want a revision", list)
	}
	if _, ok := list["delta"]; ok {
		t.Errorf("a list with duplicate keys carries a delta: %v", list)
	}
	if jobs := list["jobs"].([]map[string]any); len(jobs) != 2 {
		t.Errorf("jobs = %v, want both entries", jobs)
	}
	if _, ok := m.listDeltas.get(list["revision"].(string)); ok {
		t.Error("a list with duplicate keys was stored for later deltas")
	}
}

// A merge job on its project's balanced merge models reports the whole list
// and how it was balanced.
func TestGetJobReportsBalancedKindModels(t *testing.T) {
	m := configuredAPITestManager(t, &config.Config{Agents: []config.AgentConfig{{Name: "coder", Model: config.Models("cli/codex"), Projects: config.AgentProjectsConfig{
		{Target: "o/r", MergeModel: config.ModelList{{Model: "claude/opus"}, {Model: "codex/gpt-5"}}, ModelBalance: "random"},
	}}}}, core.JobSnapshot{Target: "o/r", Number: 9, Kind: core.JobKindMerge, Status: "active", Agent: "codex", Model: "gpt-5"})
	detail, err := m.GetJob("o/r", 9, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if detail["model_source"] == nil || detail["model_source"] == "" {
		t.Errorf("model_source = %v, want where the merge models come from", detail["model_source"])
	}
	if got := detail["model_primaries"]; !reflect.DeepEqual(got, []string{"claude/opus", "codex/gpt-5"}) {
		t.Errorf("model_primaries = %v", got)
	}
	if _, ok := detail["model_balance"]; !ok {
		t.Errorf("model_balance missing: %v", detail)
	}
}

func TestAttachedListIsNeverNull(t *testing.T) {
	if got := attachedList(nil); got == nil || len(got) != 0 {
		t.Errorf("attachedList(nil) = %#v, want an empty list", got)
	}
	if got := attachedList([]string{"a.png"}); !reflect.DeepEqual(got, []string{"a.png"}) {
		t.Errorf("attachedList = %v", got)
	}
}

func TestExplainJobSaysARetryingJobIsNotFailed(t *testing.T) {
	got := explainJob(core.JobSnapshot{Status: "failed", Retrying: true, WaitReason: "retrying in 1m"}, core.Snapshot{})
	if want := "It is not failed: retrying in 1m. project_job_retry requeues it now."; got != want {
		t.Errorf("explanation = %q, want %q", got, want)
	}
}

func TestJobSummaryReportsQuotaSwitchAndAssignment(t *testing.T) {
	summary := jobSummary(core.JobSnapshot{Target: "o/r", Number: 1, Status: "active", QuotaSwitch: "claude out of quota", Assignment: "balanced to codex"})
	if summary["quota_switch"] != "claude out of quota" || summary["assignment"] != "balanced to codex" {
		t.Errorf("summary = %v", summary)
	}
	plain := jobSummary(core.JobSnapshot{Target: "o/r", Number: 2, Status: "active"})
	for _, key := range []string{"quota_switch", "assignment"} {
		if _, ok := plain[key]; ok {
			t.Errorf("%s set on a job without one: %v", key, plain[key])
		}
	}
}

func TestIssueFilterCustomAndProjectSlots(t *testing.T) {
	limit := 1
	m := configuredAPITestManager(t, &config.Config{Agents: []config.AgentConfig{{Name: "coder", Model: config.Models("cli/codex"), Projects: config.AgentProjectsConfig{
		{Target: "o/r", Filter: []string{"label:bug"}, Concurrency: &limit}, {Target: "o/s"},
	}}}})
	if !m.IssueFilterCustom("o/r") {
		t.Error("o/r with its own filter is not custom")
	}
	if m.IssueFilterCustom("o/s") {
		t.Error("o/s on the shared filter is custom")
	}
	m.snapshot.Store(&core.Snapshot{Targets: []string{"o/r", "o/s"}, ProjectSlots: map[string]core.ProjectSlots{"o/r": {Running: 1}}})
	slots := m.ProjectSlots([]string{"o/r", "o/s"})
	if got := slots["o/r"]; got.Running != 1 || got.Limit != 1 || !got.Own {
		t.Errorf("o/r slots = %+v, want 1 of its own 1", got)
	}
	if got := slots["o/s"]; got.Running != 0 || got.Own || got.Limit != config.DefaultProjectsConcurrency {
		t.Errorf("o/s slots = %+v, want the global limit", got)
	}
}
