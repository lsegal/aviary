package mcp

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/llm"
)

// project_issue_create and project_issue_comment attach the turn's images and
// videos by default, leave its other files out and name them, add explicit
// attachments, and attach none of the turn's media when told to skip it.
func TestIssueAttachmentsDefaultToTheTurnMedia(t *testing.T) {
	voice := filepath.Join(t.TempDir(), "123_voice.m4a")
	clip := filepath.Join(t.TempDir(), "123_clip.mp4")
	ctx := agent.WithTurnMedia(context.Background(), []string{"data:image/png;base64,Zmlyc3Q=", llm.FileURL(voice), llm.FileURL(clip)})

	files, skipped, err := issueAttachments(ctx, []string{"/extra/diagram.png"}, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 3 || filepath.Dir(files[0]) != agent.TurnMediaDir() || files[1] != clip || files[2] != "/extra/diagram.png" {
		t.Errorf("files = %q", files)
	}
	if len(skipped) != 1 || skipped[0] != voice {
		t.Errorf("skipped = %q", skipped)
	}

	files, skipped, err = issueAttachments(ctx, nil, true, nil)
	if err != nil || len(files) != 0 || len(skipped) != 0 {
		t.Errorf("opting out attached %q, skipped %q, %v", files, skipped, err)
	}

	// Explicit attachments are never skipped; GitHub's checks name a bad one.
	files, _, err = issueAttachments(context.Background(), []string{"/notes.txt"}, false, nil)
	if err != nil || len(files) != 1 {
		t.Errorf("explicit attachment: %q, %v", files, err)
	}
	if _, _, err := issueAttachments(context.Background(), []string{"https://example.com/a.png"}, false, nil); err == nil || !strings.Contains(err.Error(), "remote URL") {
		t.Errorf("a remote URL: %v", err)
	}
}

// Images the user sent earlier in the chat are attached only when picked with
// earlier_images, counting back from the latest, never by default (#2313).
func TestIssueAttachmentsPickEarlierChatImages(t *testing.T) {
	older, latest := filepath.Join(t.TempDir(), "older.png"), filepath.Join(t.TempDir(), "latest.png")
	current := filepath.Join(t.TempDir(), "current.png")
	ctx := agent.WithTurnMedia(context.Background(), []string{llm.FileURL(current)})
	ctx = agent.WithChatMedia(ctx, func() []string { return []string{llm.FileURL(older), llm.FileURL(latest)} })

	files, _, err := issueAttachments(ctx, nil, false, nil)
	if err != nil || len(files) != 1 || files[0] != current {
		t.Errorf("default attached %q, %v; want only the turn's media", files, err)
	}

	files, _, err = issueAttachments(ctx, nil, true, []int{1})
	if err != nil || len(files) != 1 || files[0] != latest {
		t.Errorf("earlier_images [1] attached %q, %v; want the latest earlier image", files, err)
	}

	files, _, err = issueAttachments(ctx, nil, false, []int{2, 1})
	if err != nil || len(files) != 3 || files[0] != current || files[1] != older || files[2] != latest {
		t.Errorf("earlier_images [2 1] attached %q, %v", files, err)
	}

	if _, _, err := issueAttachments(ctx, nil, false, []int{3}); err == nil || !strings.Contains(err.Error(), "2 earlier images") {
		t.Errorf("an out-of-range earlier image: %v", err)
	}
	if _, _, err := issueAttachments(context.Background(), nil, false, []int{1}); err == nil {
		t.Error("picking an earlier image with none in the chat did not fail")
	}
}

func TestWithSkippedMediaReportsLeftOutFiles(t *testing.T) {
	result, err := withSkippedMedia(map[string]any{"url": "u"}, nil, []string{"/v.m4a"})
	if err != nil || result["skipped_turn_media"] == nil {
		t.Errorf("result = %v, %v", result, err)
	}
	result, _ = withSkippedMedia(map[string]any{"url": "u"}, nil, nil)
	if _, ok := result["skipped_turn_media"]; ok {
		t.Errorf("result names skipped media when none was: %v", result)
	}
}
