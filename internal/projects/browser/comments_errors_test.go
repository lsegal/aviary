package browser

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

// plainCommentClient is an API client with no reaction capability: it only
// posts and lists comments.
type plainCommentClient struct {
	posts int
}

func (c *plainCommentClient) PostComment(context.Context, string, int, string) error {
	c.posts++
	return nil
}

func (c *plainCommentClient) ListComments(context.Context, string, int) ([]core.Comment, error) {
	return nil, nil
}

// navigateErrorPage is a comment tab whose navigation fails.
type navigateErrorPage struct {
	fakeCommentPage
	err error
}

func (p *navigateErrorPage) Navigate(string) error { return p.err }

// TestNewCommentSourceFallsBackWhenNoTabOpens checks the page reader
// NewCommentSource wires to the browser hands back the browser's own error
// when no tab can be opened, and that a read then falls back to the API
// rather than reporting the conversation as empty.
func TestNewCommentSourceFallsBackWhenNoTabOpens(t *testing.T) {
	api := newFakeCommentClient()
	api.comments["owner/repo#7"] = []core.Comment{{Body: "claim", Author: "bob", CreatedAt: time.Now()}}
	var logged []string
	source := NewCommentSource(&Browser{closed: true}, api, func(format string, args ...interface{}) {
		logged = append(logged, format)
	})

	page, err := source.pageFor(commentsTab)
	if err == nil || !strings.Contains(err.Error(), "browser is closed") {
		t.Fatalf("pageFor error %v, want the closed browser's error", err)
	}
	if page != nil {
		t.Fatalf("pageFor returned page %v alongside an error", page)
	}

	comments, err := source.ListComments(context.Background(), "owner/repo", 7)
	if err != nil {
		t.Fatalf("ListComments: %v", err)
	}
	if api.lists != 1 || len(comments) != 1 || comments[0].Author != "bob" {
		t.Fatalf("got %+v after %d API read(s), want the API's single answer", comments, api.lists)
	}
	if len(logged) != 1 {
		t.Fatalf("logged %d fallback line(s), want 1", len(logged))
	}
}

// TestCommentsNavigationErrorFallsBack checks a conversation whose page fails
// to load reports the load error and is answered by the API instead.
func TestCommentsNavigationErrorFallsBack(t *testing.T) {
	page := &navigateErrorPage{err: errors.New("net::ERR_CONNECTION_RESET")}
	page.status = 200
	api := newFakeCommentClient()
	source := newTestCommentSource(&page.fakeCommentPage, api, nil)
	source.pageFor = func(string) (Page, error) { return page, nil }

	if _, err := source.readComments(context.Background(), commentsURL("owner/repo", 7)); err == nil ||
		!strings.Contains(err.Error(), "load conversation at https://github.com/owner/repo/issues/7") ||
		!errors.Is(err, page.err) {
		t.Fatalf("readComments error %v, want the wrapped navigation error", err)
	}
	if page.evals != 0 {
		t.Fatalf("evaluated %d time(s) after a failed navigation", page.evals)
	}
	if _, err := source.ListComments(context.Background(), "owner/repo", 8); err != nil {
		t.Fatalf("ListComments: %v", err)
	}
	if api.lists != 1 {
		t.Fatalf("API read %d time(s), want one fallback", api.lists)
	}
}

// TestCommentsReactionIsANoOpWithoutAReactor checks AddReaction succeeds
// without doing anything when the wrapped client cannot react.
func TestCommentsReactionIsANoOpWithoutAReactor(t *testing.T) {
	api := &plainCommentClient{}
	source := newTestCommentSource(&fakeCommentPage{}, api, nil)

	if err := source.AddReaction(context.Background(), "owner/repo", 42, "eyes"); err != nil {
		t.Fatalf("AddReaction: %v", err)
	}
	if api.posts != 0 {
		t.Fatalf("a reaction posted %d comment(s)", api.posts)
	}
}
