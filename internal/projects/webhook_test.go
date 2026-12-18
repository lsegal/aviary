package projects

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"
)

func TestWebhookHandlerTriggersEvents(t *testing.T) {
	tests := []struct {
		kind   string
		body   string
		action string
		check  func(*testing.T, WebhookEvent)
	}{
		{kind: "issues", body: `{"action":"opened"}`, action: "opened"},
		{kind: "pull_request", body: `{"action":"closed"}`, action: "closed"},
		{kind: "projects_v2_item", body: `{"action":"edited"}`, action: "edited"},
		{kind: "issue_comment", body: `{"action":"created"}`, action: "created"},
		// A new Discussions thread arrives as a `discussion` delivery, which is
		// the push-mode counterpart to polling a Discussions-board target.
		{
			kind:   "discussion",
			body:   `{"action":"created","repository":{"full_name":"o/r"},"discussion":{"number":7,"title":"How do I run it?"}}`,
			action: "created",
			check: func(t *testing.T, event WebhookEvent) {
				if event.Repository != "o/r" || event.DiscussionNumber != 7 || event.DiscussionTitle != "How do I run it?" {
					t.Fatalf("event = %#v", event)
				}
				// A discussion must not be mistaken for an issue: the two number
				// spaces overlap and the issue fields key the follow-up refresh chain.
				if event.IssueNumber != 0 {
					t.Fatalf("discussion delivery set IssueNumber = %d", event.IssueNumber)
				}
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			events := make(chan WebhookEvent, 1)
			req := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(tt.body))
			req.Header.Set("X-GitHub-Event", tt.kind)
			res := httptest.NewRecorder()
			WebhookHandler{Events: events, WebhookPath: "/webhook"}.ServeHTTP(res, req)
			if res.Code != http.StatusAccepted {
				t.Fatalf("status = %d, want %d", res.Code, http.StatusAccepted)
			}
			select {
			case event := <-events:
				if event.Kind != tt.kind || event.Action != tt.action {
					t.Fatalf("event = %#v", event)
				}
				if tt.check != nil {
					tt.check(t, event)
				}
			default:
				t.Fatalf("%s webhook did not trigger a refresh", tt.kind)
			}
		})
	}
}

func TestWebhookHandlerValidatesSignature(t *testing.T) {
	secret := "test-secret"
	body := []byte(`{"ref":"refs/heads/main"}`)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	req := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	req.Header.Set("X-GitHub-Event", "push")
	req.Header.Set("X-Hub-Signature-256", fmt.Sprintf("sha256=%x", mac.Sum(nil)))
	res := httptest.NewRecorder()
	WebhookHandler{Events: make(chan WebhookEvent, 1), Secret: secret, WebhookPath: "/webhook"}.ServeHTTP(res, req)
	if res.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusAccepted)
	}

	bad := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(string(body)))
	bad.Header.Set("X-GitHub-Event", "push")
	bad.Header.Set("X-Hub-Signature-256", "sha256=00")
	badRes := httptest.NewRecorder()
	WebhookHandler{Events: make(chan WebhookEvent, 1), Secret: secret, WebhookPath: "/webhook"}.ServeHTTP(badRes, bad)
	if badRes.Code != http.StatusUnauthorized {
		t.Fatalf("invalid signature status = %d, want %d", badRes.Code, http.StatusUnauthorized)
	}
}

func TestDecodeWebhookEventIncludesPushDetails(t *testing.T) {
	event := decodeWebhookEvent("push", []byte(`{"ref":"refs/heads/main","before":"abc","after":"def","repository":{"full_name":"o/r"},"commits":[{},{}]}`))
	if event.Kind != "push" || event.Repository != "o/r" || event.Ref != "refs/heads/main" || event.Before != "abc" || event.After != "def" || event.CommitCount != 2 {
		t.Fatalf("event = %#v", event)
	}
}

func TestDecodeWebhookEventIncludesIssueDetails(t *testing.T) {
	event := decodeWebhookEvent("issues", []byte(`{"action":"opened","repository":{"full_name":"o/r"},"issue":{"number":54,"title":"new bug","body":"Continues #7 and #7 after #12, not other/repo#99."}}`))
	if event.Kind != "issues" || event.Action != "opened" || event.Repository != "o/r" || event.IssueNumber != 54 || event.IssueTitle != "new bug" {
		t.Fatalf("event = %#v", event)
	}
	if !reflect.DeepEqual(event.MentionedIssues, []int{7, 12}) {
		t.Fatalf("mentioned issues = %v, want [7 12]", event.MentionedIssues)
	}
}

func TestDecodeWebhookEventIncludesPullRequestMentions(t *testing.T) {
	event := decodeWebhookEvent("pull_request", []byte(`{"action":"closed","repository":{"full_name":"o/r"},"pull_request":{"body":"Unblocks #7."}}`))
	if !reflect.DeepEqual(event.MentionedIssues, []int{7}) {
		t.Fatalf("mentioned issues = %v, want [7]", event.MentionedIssues)
	}
}

func TestDecodeWebhookEventIncludesCommentDetails(t *testing.T) {
	event := decodeWebhookEvent("issue_comment", []byte(`{"action":"created","repository":{"full_name":"o/r"},"issue":{"number":54},"comment":{"id":9001,"body":"Does anyone have this? /aviary:ABC","user":{"login":"lsegal"}}}`))
	if event.Kind != "issue_comment" || event.Action != "created" || event.Repository != "o/r" || event.IssueNumber != 54 || event.CommentBody != "Does anyone have this? /aviary:ABC" || event.CommentAuthor != "lsegal" || event.CommentID != 9001 {
		t.Fatalf("event = %#v", event)
	}
}

func TestWebhookHandlerRejectsRequests(t *testing.T) {
	const secret = "test-secret"
	body := `{"action":"opened"}`
	tests := []struct {
		name      string
		method    string
		target    string
		body      io.Reader
		event     string
		signature string
		status    int
		allow     string
	}{
		{name: "method", method: http.MethodGet, target: "/webhook", body: http.NoBody, event: "issues", status: http.StatusMethodNotAllowed, allow: http.MethodPost},
		{name: "path", method: http.MethodPost, target: "/other", body: strings.NewReader(body), event: "issues", signature: signWebhookBody(secret, body), status: http.StatusNotFound},
		{name: "body read", method: http.MethodPost, target: "/webhook", body: iotest.ErrReader(errors.New("read failed")), event: "issues", status: http.StatusBadRequest},
		{name: "body too large", method: http.MethodPost, target: "/webhook", body: strings.NewReader(strings.Repeat("x", 1<<20+1)), event: "issues", status: http.StatusBadRequest},
		{name: "missing signature", method: http.MethodPost, target: "/webhook", body: strings.NewReader(body), event: "issues", status: http.StatusUnauthorized},
		{name: "signature without prefix", method: http.MethodPost, target: "/webhook", body: strings.NewReader(body), event: "issues", signature: strings.TrimPrefix(signWebhookBody(secret, body), "sha256="), status: http.StatusUnauthorized},
		{name: "signature not hex", method: http.MethodPost, target: "/webhook", body: strings.NewReader(body), event: "issues", signature: "sha256=zz", status: http.StatusUnauthorized},
		{name: "signature for other secret", method: http.MethodPost, target: "/webhook", body: strings.NewReader(body), event: "issues", signature: signWebhookBody("other-secret", body), status: http.StatusUnauthorized},
		{name: "unknown event", method: http.MethodPost, target: "/webhook", body: strings.NewReader(body), event: "star", signature: signWebhookBody(secret, body), status: http.StatusNoContent},
		{name: "missing event", method: http.MethodPost, target: "/webhook", body: strings.NewReader(body), signature: signWebhookBody(secret, body), status: http.StatusNoContent},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			events := make(chan WebhookEvent, 1)
			req := httptest.NewRequest(tt.method, tt.target, tt.body)
			if tt.event != "" {
				req.Header.Set("X-GitHub-Event", tt.event)
			}
			if tt.signature != "" {
				req.Header.Set("X-Hub-Signature-256", tt.signature)
			}
			res := httptest.NewRecorder()
			WebhookHandler{Events: events, Secret: secret, WebhookPath: "/webhook"}.ServeHTTP(res, req)
			if res.Code != tt.status {
				t.Fatalf("status = %d, want %d (body %q)", res.Code, tt.status, res.Body.String())
			}
			if got := res.Header().Get("Allow"); got != tt.allow {
				t.Fatalf("Allow = %q, want %q", got, tt.allow)
			}
			select {
			case event := <-events:
				t.Fatalf("rejected request queued event %#v", event)
			default:
			}
		})
	}
}

func TestWebhookHandlerAcceptsAnyPathWhenUnset(t *testing.T) {
	events := make(chan WebhookEvent, 1)
	req := httptest.NewRequest(http.MethodPost, "/anything", strings.NewReader(`{"action":"opened"}`))
	req.Header.Set("X-GitHub-Event", "issues")
	res := httptest.NewRecorder()
	WebhookHandler{Events: events}.ServeHTTP(res, req)
	if res.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusAccepted)
	}
	if event := <-events; event.Kind != "issues" || event.Action != "opened" {
		t.Fatalf("event = %#v", event)
	}
}

// A full events channel must not block the delivery: GitHub still gets a 202
// and the pending refresh already queued covers the dropped one.
func TestWebhookHandlerDropsEventWhenChannelFull(t *testing.T) {
	events := make(chan WebhookEvent, 1)
	events <- WebhookEvent{Kind: "queued"}
	req := httptest.NewRequest(http.MethodPost, "/webhook", strings.NewReader(`{"action":"opened"}`))
	req.Header.Set("X-GitHub-Event", "issues")
	res := httptest.NewRecorder()
	WebhookHandler{Events: events, WebhookPath: "/webhook"}.ServeHTTP(res, req)
	if res.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d", res.Code, http.StatusAccepted)
	}
	if event := <-events; event.Kind != "queued" {
		t.Fatalf("queued event = %#v, want the earlier event kept", event)
	}
	select {
	case event := <-events:
		t.Fatalf("dropped delivery was queued: %#v", event)
	default:
	}
}

func signWebhookBody(secret, body string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(body))
	return fmt.Sprintf("sha256=%x", mac.Sum(nil))
}
