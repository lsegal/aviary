package projects

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/lsegal/aviary/internal/projects/browser"
)

// browserDeliveryEngine is an engine whose issues come through the browser
// delivery client, as on a board with delivery: browser, with gh answering
// through run.
func browserDeliveryEngine(run func(context.Context, ...string) ([]byte, error)) *Engine {
	return &Engine{
		Repo:       "o/r",
		Issues:     browser.NewSignInGuard(&fakeSource{}, nil),
		Candidates: GHCLI{runCommand: run},
	}
}

func TestQueueCandidatesListWithGHInBrowserDelivery(t *testing.T) {
	calls := 0
	w := browserDeliveryEngine(func(_ context.Context, args ...string) ([]byte, error) {
		calls++
		if args[0] == "pr" {
			return []byte(`[{"number":7,"title":"Fix it","url":"u","mergeable":"MERGEABLE","reviewDecision":"APPROVED","author":{"login":"alice"},"statusCheckRollup":[{"status":"COMPLETED","conclusion":"SUCCESS"}]}]`), nil
		}
		return []byte(`{"data":{"repository":{"discussions":{"nodes":[{"number":3,"title":"How?","url":"d","author":{"login":"bob"},"category":{"name":"Q&A"},"comments":{"totalCount":2}}]}}}}`), nil
	})
	result, err := w.QueueCandidates(context.Background(), "o/r", "", SkillSafeMerge)
	if err != nil {
		t.Fatal(err)
	}
	pulls, _ := result["pull_requests"].([]OpenPullRequest)
	if len(pulls) != 1 || pulls[0] != (OpenPullRequest{Number: 7, Title: "Fix it", Author: "alice", URL: "u", CI: "passing", Review: "approved", Mergeable: "mergeable"}) {
		t.Fatalf("pull_requests = %+v", result["pull_requests"])
	}
	if _, ok := result["unavailable"]; ok {
		t.Fatalf("unavailable = %v", result["unavailable"])
	}
	result, err = w.QueueCandidates(context.Background(), "o/r", "", SkillDiscuss)
	if err != nil {
		t.Fatal(err)
	}
	discussions, _ := result["discussions"].([]OpenDiscussion)
	if len(discussions) != 1 || discussions[0] != (OpenDiscussion{Number: 3, Title: "How?", Author: "bob", URL: "d", Category: "Q&A", Comments: 2}) {
		t.Fatalf("discussions = %+v", result["discussions"])
	}
	// Reopening the dialog soon after reuses both listings.
	for _, skill := range []string{SkillSafeMerge, SkillDiscuss} {
		if _, err := w.QueueCandidates(context.Background(), "o/r", "", skill); err != nil {
			t.Fatal(err)
		}
	}
	if calls != 2 {
		t.Fatalf("gh ran %d times, want 2", calls)
	}
}

func TestQueueCandidatesNoticeWhenGHUnavailable(t *testing.T) {
	calls := 0
	w := browserDeliveryEngine(func(context.Context, ...string) ([]byte, error) {
		calls++
		return nil, errors.New("gh: To get started with GitHub CLI, please run: gh auth login")
	})
	for _, c := range []struct{ skill, list, noun string }{
		{SkillSafeMerge, "pull_requests", "pull requests"},
		{SkillDiscuss, "discussions", "discussions"},
	} {
		result, err := w.QueueCandidates(context.Background(), "o/r", "", c.skill)
		if err != nil {
			t.Fatalf("%s: %v", c.skill, err)
		}
		if _, ok := result[c.list]; ok {
			t.Errorf("%s: listed %v though gh failed", c.skill, result[c.list])
		}
		notice, _ := result["unavailable"].(string)
		if !strings.Contains(notice, "Can't list "+c.noun) || !strings.Contains(notice, "gh auth login") {
			t.Errorf("%s: unavailable = %q", c.skill, notice)
		}
		encoded, _ := json.Marshal(result)
		if strings.Contains(string(encoded), "SignInGuard") {
			t.Errorf("%s: result names an internal type: %s", c.skill, encoded)
		}
	}
	// A failed listing is not cached, so signing in takes effect on the next
	// open.
	if _, err := w.QueueCandidates(context.Background(), "o/r", "", SkillSafeMerge); err != nil {
		t.Fatal(err)
	}
	if calls != 3 {
		t.Fatalf("gh ran %d times, want 3", calls)
	}
}

func TestQueueCandidatesNoticeWithoutClient(t *testing.T) {
	w := &Engine{Repo: "o/r", Issues: browser.NewSignInGuard(&fakeSource{}, nil)}
	result, err := w.QueueCandidates(context.Background(), "o/r", "", SkillSafeMerge)
	if err != nil {
		t.Fatal(err)
	}
	if notice, _ := result["unavailable"].(string); !strings.Contains(notice, "Can't list pull requests") {
		t.Fatalf("unavailable = %q", notice)
	}
}

func TestListOpenCandidatesRejectBadJSON(t *testing.T) {
	g := GHCLI{runCommand: func(context.Context, ...string) ([]byte, error) { return []byte("not json"), nil }}
	if pulls, err := g.ListOpenPullRequests(context.Background(), "o/r"); err == nil || !strings.Contains(err.Error(), "decode open pull requests for o/r") || pulls != nil {
		t.Fatalf("ListOpenPullRequests = %v, %v", pulls, err)
	}
	if discussions, err := g.ListOpenDiscussions(context.Background(), "o/r"); err == nil || !strings.Contains(err.Error(), "decode open discussions for o/r") || discussions != nil {
		t.Fatalf("ListOpenDiscussions = %v, %v", discussions, err)
	}
}

func TestListOpenDiscussionsRejectsInvalidRepository(t *testing.T) {
	g := GHCLI{runCommand: func(context.Context, ...string) ([]byte, error) {
		t.Fatal("gh ran for an invalid repository")
		return nil, nil
	}}
	if _, err := g.ListOpenDiscussions(context.Background(), "noslash"); err == nil || !strings.Contains(err.Error(), `invalid repository "noslash"`) {
		t.Fatalf("err = %v", err)
	}
}

func TestQueueCandidatesRejectsMissingRepositoryAndUnsupportedSkill(t *testing.T) {
	w := browserDeliveryEngine(func(context.Context, ...string) ([]byte, error) {
		t.Fatal("gh ran for a rejected request")
		return nil, nil
	})
	if result, err := w.QueueCandidates(context.Background(), "", "", SkillSafeMerge); err == nil || !strings.Contains(err.Error(), "name the repository") || result != nil {
		t.Fatalf("missing repository = %v, %v", result, err)
	}
	if result, err := w.QueueCandidates(context.Background(), "o/r", "", "gh-fix"); err == nil || !strings.Contains(err.Error(), `skill "gh-fix" has nothing to list`) || result != nil {
		t.Fatalf("unsupported skill = %v, %v", result, err)
	}
}

func TestQueueCandidatesNameOwningJobs(t *testing.T) {
	w := browserDeliveryEngine(func(_ context.Context, args ...string) ([]byte, error) {
		if args[0] == "pr" {
			return []byte(`[{"number":7,"title":"Owned"},{"number":8,"title":"Free"}]`), nil
		}
		return []byte(`{"data":{"repository":{"discussions":{"nodes":[{"number":3,"title":"Owned"},{"number":4,"title":"Free"}]}}}}`), nil
	})
	w.published.Store(&EngineSnapshot{Jobs: []JobSnapshot{
		{Target: "o/r", Number: 7, Status: "active", Repository: "o/r"},
		{Target: "o/r", Number: 3, Status: "queued", Repository: "o/r"},
		{Target: "o/r", Number: 4, Status: "complete", Repository: "o/r"},
	}})
	result, err := w.QueueCandidates(context.Background(), "o/r", "", SkillSafeMerge)
	if err != nil {
		t.Fatal(err)
	}
	pulls, _ := result["pull_requests"].([]OpenPullRequest)
	if len(pulls) != 2 || pulls[0].OwnedBy != "o/r#7" || pulls[1].OwnedBy != "" {
		t.Fatalf("pull_requests = %+v", pulls)
	}
	result, err = w.QueueCandidates(context.Background(), "o/r", "", SkillDiscuss)
	if err != nil {
		t.Fatal(err)
	}
	discussions, _ := result["discussions"].([]OpenDiscussion)
	if len(discussions) != 2 || discussions[0].OwnedBy != "o/r#3" || discussions[1].OwnedBy != "" {
		t.Fatalf("discussions = %+v", discussions)
	}
}
