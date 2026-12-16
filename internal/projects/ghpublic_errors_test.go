package projects

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestDoPublicGitHubRequestSendsHeadersAndReturnsResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Accept"); got != "application/vnd.github+json" {
			t.Errorf("Accept = %q", got)
		}
		if got := r.Header.Get("X-GitHub-Api-Version"); got != "2022-11-28" {
			t.Errorf("X-GitHub-Api-Version = %q", got)
		}
		w.Header().Set("Link", `<https://example.test/next>; rel="next"`)
		w.WriteHeader(http.StatusTeapot)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	body, header, status, err := doPublicGitHubRequest(context.Background(), server.URL+"/repos/owner/repo")
	if err != nil {
		t.Fatalf("doPublicGitHubRequest() error = %v", err)
	}
	if string(body) != `{"ok":true}` || status != http.StatusTeapot || header.Get("Link") == "" {
		t.Fatalf("doPublicGitHubRequest() = (%q, %v, %d)", body, header, status)
	}
}

func TestDoPublicGitHubRequestRejectsInvalidURL(t *testing.T) {
	body, header, status, err := doPublicGitHubRequest(context.Background(), "http://bad host\x7f/")
	if err == nil {
		t.Fatal("doPublicGitHubRequest() error = nil, want URL parse error")
	}
	if body != nil || header != nil || status != 0 {
		t.Fatalf("doPublicGitHubRequest() = (%q, %v, %d), want zero values", body, header, status)
	}
}

func TestDoPublicGitHubRequestReportsBodyReadError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		// Promise more bytes than are sent, then drop the connection so the
		// client's body read ends with an unexpected EOF.
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"partial"`))
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Errorf("Hijack() error = %v", err)
			return
		}
		_ = conn.Close()
	}))
	defer server.Close()

	body, header, status, err := doPublicGitHubRequest(context.Background(), server.URL)
	if err == nil {
		t.Fatal("doPublicGitHubRequest() error = nil, want body read error")
	}
	if body != nil || header != nil || status != 0 {
		t.Fatalf("doPublicGitHubRequest() = (%q, %v, %d), want zero values", body, header, status)
	}
}

func TestDoPublicGitHubRequestReportsTransportError(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	serverURL := server.URL
	server.Close()

	if _, _, _, err := doPublicGitHubRequest(context.Background(), serverURL); err == nil {
		t.Fatal("doPublicGitHubRequest() error = nil, want connection error")
	}
}

func TestIsPublicRepoFalseOnMalformedBody(t *testing.T) {
	gh := GHCLI{publicAPI: func(context.Context, string) ([]byte, http.Header, int, error) {
		return []byte(`not json`), nil, http.StatusOK, nil
	}}
	if gh.probePublicRepo(context.Background(), "owner/repo") {
		t.Fatal("probePublicRepo() = true, want false for an undecodable body")
	}
}

func TestApiReachable(t *testing.T) {
	const path = "repos/owner/repo/stacks?per_page=1"
	tests := []struct {
		name       string
		public     bool
		status     int
		publicErr  error
		ghOutput   string
		ghErr      error
		wantGHRuns int
		wantErr    string
	}{
		{name: "public success skips gh", public: true, status: http.StatusOK},
		{name: "public 404 falls back to gh", public: true, status: http.StatusNotFound, wantGHRuns: 1},
		{name: "public error falls back to gh", public: true, publicErr: errors.New("offline"), wantGHRuns: 1},
		{name: "private uses gh", wantGHRuns: 1},
		{name: "gh failure carries output", ghOutput: "gh: Not Found (HTTP 404)\n", ghErr: errors.New("exit status 1"), wantGHRuns: 1, wantErr: "exit status 1: gh: Not Found (HTTP 404)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			publicCalls, ghRuns := 0, 0
			gh := GHCLI{
				publicAPI: func(_ context.Context, requestURL string) ([]byte, http.Header, int, error) {
					publicCalls++
					if requestURL != "https://api.github.com/"+path {
						t.Errorf("public URL = %q", requestURL)
					}
					return nil, nil, tt.status, tt.publicErr
				},
				runCommand: func(_ context.Context, args ...string) ([]byte, error) {
					ghRuns++
					if want := []string{"api", path}; !reflect.DeepEqual(args, want) {
						t.Errorf("gh args = %q, want %q", args, want)
					}
					return []byte(tt.ghOutput), tt.ghErr
				},
			}
			err := gh.apiReachable(context.Background(), tt.public, path)
			if tt.wantErr == "" && err != nil {
				t.Fatalf("apiReachable() error = %v", err)
			}
			if tt.wantErr != "" && (err == nil || err.Error() != tt.wantErr) {
				t.Fatalf("apiReachable() error = %v, want %q", err, tt.wantErr)
			}
			if !errors.Is(err, tt.ghErr) {
				t.Fatalf("apiReachable() error = %v, want it to wrap %v", err, tt.ghErr)
			}
			if wantPublic := map[bool]int{true: 1, false: 0}[tt.public]; publicCalls != wantPublic {
				t.Fatalf("public calls = %d, want %d", publicCalls, wantPublic)
			}
			if ghRuns != tt.wantGHRuns {
				t.Fatalf("gh runs = %d, want %d", ghRuns, tt.wantGHRuns)
			}
		})
	}
}

func TestApiGETPaginatedFallsBackToGHOnMalformedPage(t *testing.T) {
	var ghArgs []string
	gh := GHCLI{
		publicAPI: func(context.Context, string) ([]byte, http.Header, int, error) {
			return []byte(`{"message":"not a list"}`), http.Header{}, http.StatusOK, nil
		},
		runCommand: func(_ context.Context, args ...string) ([]byte, error) {
			ghArgs = args
			return []byte(`[{"id":1}]`), nil
		},
	}
	body, err := gh.apiGETPaginated(context.Background(), true, "repos/owner/repo/issues/1/comments", "--jq", ".")
	if err != nil {
		t.Fatalf("apiGETPaginated() error = %v", err)
	}
	if string(body) != `[{"id":1}]` {
		t.Fatalf("apiGETPaginated() = %q", body)
	}
	if want := []string{"api", "repos/owner/repo/issues/1/comments", "--paginate", "--jq", "."}; !reflect.DeepEqual(ghArgs, want) {
		t.Fatalf("gh args = %q, want %q", ghArgs, want)
	}
}

func TestListPublicIssuesFailsWhenSelfLoginUnresolved(t *testing.T) {
	gh := GHCLI{
		publicAPI: func(_ context.Context, requestURL string) ([]byte, http.Header, int, error) {
			t.Errorf("unexpected public request %s", requestURL)
			return nil, nil, 0, errors.New("unexpected")
		},
		runCommand: func(context.Context, ...string) ([]byte, error) {
			return []byte("gh: not logged in"), errors.New("exit status 4")
		},
	}
	issues, ok := gh.listPublicIssues(context.Background(), "owner/repo", "assignee:@me", false)
	if ok || issues != nil {
		t.Fatalf("listPublicIssues() = (%#v, %v), want (nil, false)", issues, ok)
	}
}

func TestListPublicIssuesFailsOnMalformedPage(t *testing.T) {
	gh := GHCLI{publicAPI: func(context.Context, string) ([]byte, http.Header, int, error) {
		return []byte(`[]`), http.Header{}, http.StatusOK, nil
	}}
	issues, ok := gh.listPublicIssues(context.Background(), "owner/repo", "", true)
	if ok || issues != nil {
		t.Fatalf("listPublicIssues() = (%#v, %v), want (nil, false)", issues, ok)
	}
}

// searchItemsJSON returns a Search API items array of issues numbered from
// first through last.
func searchItemsJSON(t *testing.T, first, last int) string {
	t.Helper()
	items := make([]map[string]any, 0, last-first+1)
	for n := first; n <= last; n++ {
		items = append(items, map[string]any{"number": n, "title": fmt.Sprintf("issue %d", n), "state": "open"})
	}
	data, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestListPublicIssuesFollowsPagesAndStopsAtLimit(t *testing.T) {
	const page2 = "https://api.github.com/search/issues?page=2"
	var requested []string
	gh := GHCLI{publicAPI: func(_ context.Context, requestURL string) ([]byte, http.Header, int, error) {
		requested = append(requested, requestURL)
		if requestURL == page2 {
			// More than enough to pass the limit, plus a next page that
			// must never be requested.
			return []byte(`{"items":` + searchItemsJSON(t, 2, 1500) + `}`), newPublicHeader(`<https://api.github.com/search/issues?page=3>; rel="next"`), http.StatusOK, nil
		}
		return []byte(`{"items":[{"number":1,"title":"issue 1","state":"open"},{"number":99,"pull_request":{}}]}`), newPublicHeader(`<` + page2 + `>; rel="next"`), http.StatusOK, nil
	}}
	issues, ok := gh.listPublicIssues(context.Background(), "owner/repo", "", true)
	if !ok {
		t.Fatal("listPublicIssues() ok = false, want true")
	}
	if len(issues) != 1000 || issues[0].Number != 1 || issues[999].Number != 1000 {
		t.Fatalf("listPublicIssues() returned %d issues (first %d, last %d), want 1..1000", len(issues), issues[0].Number, issues[len(issues)-1].Number)
	}
	if len(requested) != 2 || requested[1] != page2 {
		t.Fatalf("requested = %q, want the first page then %s only", requested, page2)
	}
}

func TestListAuthenticatedIssues(t *testing.T) {
	tests := []struct {
		name       string
		output     string
		runErr     error
		wantNums   []int
		wantErr    string
		wantNilErr bool
	}{
		{
			name:       "concatenated pages skip pull requests",
			output:     `{"items":[{"number":1,"title":"a","state":"open"},{"number":2,"pull_request":{}}]}` + "\n" + `{"items":[{"number":3,"title":"c","state":"open"}]}`,
			wantNums:   []int{1, 3},
			wantNilErr: true,
		},
		{name: "empty output", wantNilErr: true},
		{
			name:      "gh failure carries output",
			output:    "gh: rate limited\n",
			runErr:    errors.New("exit status 1"),
			wantErr:   "list issues: exit status 1: gh: rate limited",
		},
		{name: "malformed output", output: `{"items":[`, wantErr: "decode issues: unexpected EOF"},
		{name: "incomplete results", output: `{"items":[{"number":1}],"incomplete_results":true}`, wantErr: "list issues: search API returned incomplete results"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var gotArgs []string
			gh := GHCLI{runCommand: func(_ context.Context, args ...string) ([]byte, error) {
				gotArgs = args
				return []byte(tt.output), tt.runErr
			}}
			issues, err := gh.listAuthenticatedIssues(context.Background(), "owner/repo", "", true)
			if want := []string{"api", "search/issues", "-X", "GET", "-f", "q=repo:owner/repo is:issue state:open", "-f", "per_page=100", "--paginate"}; !reflect.DeepEqual(gotArgs, want) {
				t.Fatalf("gh args = %q, want %q", gotArgs, want)
			}
			if tt.wantNilErr {
				if err != nil {
					t.Fatalf("listAuthenticatedIssues() error = %v", err)
				}
			} else if err == nil || err.Error() != tt.wantErr {
				t.Fatalf("listAuthenticatedIssues() error = %v, want %q", err, tt.wantErr)
			}
			if !tt.wantNilErr && issues != nil {
				t.Fatalf("listAuthenticatedIssues() issues = %#v, want nil on error", issues)
			}
			var nums []int
			for _, issue := range issues {
				nums = append(nums, issue.Number)
			}
			if !reflect.DeepEqual(nums, tt.wantNums) {
				t.Fatalf("issue numbers = %v, want %v", nums, tt.wantNums)
			}
		})
	}
}

func TestListAuthenticatedIssuesStopsAtLimit(t *testing.T) {
	output := `{"items":` + searchItemsJSON(t, 1, 600) + "}\n" + `{"items":` + searchItemsJSON(t, 601, 1200) + "}\n" + `not json after the limit`
	gh := GHCLI{runCommand: func(context.Context, ...string) ([]byte, error) {
		return []byte(output), nil
	}}
	issues, err := gh.listAuthenticatedIssues(context.Background(), "owner/repo", "", true)
	if err != nil {
		t.Fatalf("listAuthenticatedIssues() error = %v", err)
	}
	if len(issues) != 1000 || issues[0].Number != 1 || issues[999].Number != 1000 || !strings.HasPrefix(issues[999].Title, "issue 1000") {
		t.Fatalf("listAuthenticatedIssues() returned %d issues, want 1..1000", len(issues))
	}
}
