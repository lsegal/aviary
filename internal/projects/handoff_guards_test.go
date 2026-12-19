package projects

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/store"
)

// An instance whose state directory cannot be read or written has no
// identity, and says why.
func TestNewIdentityReportsAnUnusableStateDirectory(t *testing.T) {
	blocker := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocker, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	store.SetDataDir(blocker)
	t.Cleanup(func() { store.SetDataDir("") })

	id, err := newIdentity()
	if err == nil || id != "" {
		t.Fatalf("newIdentity() = (%q, %v), want an error and no identity", id, err)
	}
	if !strings.Contains(err.Error(), "load instance identity") {
		t.Fatalf("err = %v, want it to name the identity load", err)
	}
}

func TestMentionedIdentityNeverMatchesAnEmptyIdentity(t *testing.T) {
	if mentionedIdentity("@/aviary: please look", "") {
		t.Fatal("an empty identity must not be mentioned by any comment")
	}
	if !mentionedIdentity("@/aviary:ABC please look", "ABC") {
		t.Fatal("a direct mention of ABC should match")
	}
}

// A comment list that is out of timestamp order keeps the newer claim, so an
// older release listed after it does not withdraw it.
func TestLatestClaimMatchingKeepsTheNewerClaimOverAnOlderDuplicate(t *testing.T) {
	now := time.Now()
	comments := []Comment{
		{Body: signComment(startingClaimBody, "A"), CreatedAt: now},
		{Body: signComment(releaseClaimBody, "A"), CreatedAt: now.Add(-time.Minute)},
	}
	at, index, owner, ok := latestClaimMatching(comments, func(Identity) bool { return true })
	if !ok || owner != "A" || index != 0 || !at.Equal(now) {
		t.Fatalf("latestClaimMatching = (%v, %d, %q, %v), want A's claim at index 0", at, index, owner, ok)
	}
}

// An engine without a comment client reads, posts, and matches nothing.
func TestHandoffWithoutACommentClientDoesNothing(t *testing.T) {
	w := &Engine{Identity: "SELF", Out: io.Discard}
	issue := Issue{Number: 1, Repository: "o/r", Target: "o/r"}
	standing, err := w.claimStanding(context.Background(), ownershipTarget{Repo: "o/r", Number: 1})
	if err != nil || standing != (claimStanding{}) {
		t.Fatalf("claimStanding = (%+v, %v), want an empty standing", standing, err)
	}
	matched, err := w.lastCommentMatches(context.Background(), "o/r", 1, "body")
	if err != nil || matched {
		t.Fatalf("lastCommentMatches = (%v, %v), want (false, nil)", matched, err)
	}
	// Neither call may panic on the nil client.
	w.rescindOwnership(context.Background(), issue)
	w.reclaimRescinded(context.Background(), nil, issue)
}

func TestOwnershipTargetForFallsBackToIssueWhenTheLookupFails(t *testing.T) {
	checker := &fakeClosureSource{
		state: OriginatingWorkState{PullRequests: []PullRequestWorkState{{Number: 9, State: "open"}}},
		err:   errors.New("lookup down"),
	}
	target := ownershipTargetFor(context.Background(), checker, Issue{Number: 3, Repository: "o/r", Target: "o/r"})
	if target != (ownershipTarget{Repo: "o/r", Number: 3}) {
		t.Fatalf("target = %+v, want issue o/r#3", target)
	}
}

func TestNegotiateOwnershipReturnsAFailedAsk(t *testing.T) {
	comments := newFakeCommentClient()
	comments.postErr = errors.New("post down")
	waited := false
	w := &Engine{Comments: comments, Identity: "SELF", Out: io.Discard, ownershipWait: func(context.Context) bool {
		waited = true
		return true
	}}
	claimed, err := w.negotiateOwnership(context.Background(), ownershipTarget{Repo: "o/r", Number: 1})
	if claimed || !errors.Is(err, comments.postErr) {
		t.Fatalf("negotiateOwnership = (%v, %v), want (false, post down)", claimed, err)
	}
	if waited {
		t.Fatal("the grace window must not start when the ask was never posted")
	}
}

// A shutdown rescinds the claim on both the issue and the open pull request
// continuing it.
func TestRescindOwnershipCoversTheLinkedPullRequest(t *testing.T) {
	comments := newFakeCommentClient()
	comments.inject("o/r", 1, Comment{Body: signComment(startingClaimBody, "SELF"), CreatedAt: time.Now()})
	comments.inject("o/r", 7, Comment{Body: signComment(continuingClaimBody, "SELF"), CreatedAt: time.Now()})
	checker := &fakeClosureSource{state: OriginatingWorkState{PullRequests: []PullRequestWorkState{{Number: 7, State: "open"}}}}
	targets := ownershipTargetsFor(context.Background(), checker, Issue{Number: 1, Repository: "o/r", Target: "o/r"})
	want := []ownershipTarget{{Repo: "o/r", Number: 1}, {Repo: "o/r", Number: 7, Continue: true}}
	if len(targets) != 2 || targets[0] != want[0] || targets[1] != want[1] {
		t.Fatalf("targets = %+v, want %+v", targets, want)
	}
	w := &Engine{Comments: comments, Identity: "SELF", Issues: checker, Out: io.Discard}
	w.rescindOwnership(context.Background(), Issue{Number: 1, Repository: "o/r", Target: "o/r"})
	for _, number := range []int{1, 7} {
		posted, _ := comments.ListComments(context.Background(), "o/r", number)
		if last := posted[len(posted)-1].Body; last != signComment(stoppingClaimBody, "SELF") {
			t.Fatalf("o/r#%d last comment = %q, want the stop", number, last)
		}
	}
}

func TestAwaitOwnershipWindowStopsOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if (&Engine{}).awaitOwnershipWindow(ctx) {
		t.Fatal("a cancelled context must end the grace window early")
	}
}

func TestWaitOrCancelReturnsTrueAfterTheDuration(t *testing.T) {
	if !waitOrCancel(context.Background(), time.Millisecond) {
		t.Fatal("waitOrCancel should report a completed wait")
	}
}

func TestClaimCommentContinuing(t *testing.T) {
	if got, want := claimComment("SELF", true), signComment(continuingClaimBody, "SELF"); got != want {
		t.Fatalf("claimComment(continuing) = %q, want %q", got, want)
	}
}
