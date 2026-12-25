package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/llm"
)

// The tool client a prompt opens sees that prompt's media, so tools such as
// project_issue_create can attach it.
func TestPromptMedia_ToolsSeeTheTurnMedia(t *testing.T) {
	setTestDataDir(t)
	var seen []string
	SetToolClientFactory(func(ctx context.Context) (ToolClient, error) {
		seen = TurnMediaFromContext(ctx)
		return &recordingToolClient{}, nil
	})
	t.Cleanup(func() { SetToolClientFactory(nil) })
	runner := NewAgentRunner(
		&domain.Agent{ID: "agent_turn_media", Name: "turn-media"},
		&config.AgentConfig{Name: "turn-media", Model: config.Models("test/model")},
		&captureProvider{}, nil,
	)
	media := []string{"data:image/png;base64,Zmlyc3Q=", llm.FileURL("/tmp/clip.mp4")}
	promptAndWait(context.Background(), t, runner, "file this", media, RunOverrides{})
	assert.Equal(t, media, seen)
}

// Tools also reach the images the user sent in earlier messages of the chat,
// kept apart from the turn's own media, so a tool can attach "the screenshot
// I sent" without the user re-sending it (#2313).
func TestPromptMedia_ToolsSeeEarlierChatImages(t *testing.T) {
	setTestDataDir(t)
	var turn, chat []string
	SetToolClientFactory(func(ctx context.Context) (ToolClient, error) {
		turn, chat = TurnMediaFromContext(ctx), ChatMediaFromContext(ctx)
		return &recordingToolClient{}, nil
	})
	t.Cleanup(func() { SetToolClientFactory(nil) })
	runner := NewAgentRunner(
		&domain.Agent{ID: "agent_chat_media", Name: "chat-media"},
		&config.AgentConfig{Name: "chat-media", Model: config.Models("test/model")},
		&captureProvider{}, nil,
	)
	ctx := WithSessionID(context.Background(), "chat")
	first := "data:image/png;base64,Zmlyc3Q="
	promptAndWait(ctx, t, runner, "look at this", []string{first}, RunOverrides{})
	assert.Equal(t, []string{first}, turn)
	assert.Empty(t, chat, "the turn's own image is not an earlier one")

	second := "data:image/png;base64,c2Vjb25k"
	promptAndWait(ctx, t, runner, "and this one", []string{second}, RunOverrides{})
	assert.Equal(t, []string{second}, turn, "the turn's media stays only this message's")
	assert.Equal(t, []string{first}, chat)

	promptAndWait(ctx, t, runner, "file an issue with the screenshots I sent", nil, RunOverrides{})
	assert.Empty(t, turn)
	assert.Equal(t, []string{first, second}, chat)
}

func TestMediaFile(t *testing.T) {
	setTestDataDir(t)

	path, err := MediaFile(llm.FileURL("/tmp/shot.png"))
	require.NoError(t, err)
	assert.Equal(t, filepath.FromSlash("/tmp/shot.png"), path)

	path, err = MediaFile("/tmp/plain.png")
	require.NoError(t, err)
	assert.Equal(t, "/tmp/plain.png", path)

	// A data URL is saved under the turn media directory, named by its
	// content with an extension for its type, once.
	path, err = MediaFile("data:image/jpeg;base64,c2Vjb25k")
	require.NoError(t, err)
	assert.Equal(t, TurnMediaDir(), filepath.Dir(path))
	assert.True(t, strings.HasSuffix(path, "_attachment.jpg"), path)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "second", string(data))
	again, err := MediaFile("data:image/jpeg;base64,c2Vjb25k")
	require.NoError(t, err)
	assert.Equal(t, path, again)

	named, err := MediaFile("data:image/png;name=login%20error.png;base64,Zmlyc3Q=")
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(named, "_login error.png"), named)

	for _, bad := range []string{"https://example.com/a.png", "data:image/png,raw", "data:image/png;base64,!!!", " "} {
		_, err := MediaFile(bad)
		assert.Error(t, err, bad)
	}
}

func TestWithTurnMediaKeepsACopy(t *testing.T) {
	media := []string{"a"}
	ctx := WithTurnMedia(context.Background(), media)
	media[0] = "b"
	assert.Equal(t, []string{"a"}, TurnMediaFromContext(ctx))
	assert.Nil(t, TurnMediaFromContext(WithTurnMedia(context.Background(), nil)))
}

func TestMediaExtension(t *testing.T) {
	assert.Equal(t, ".jpg", mediaExtension("image/jpeg"))
	assert.Equal(t, ".mov", mediaExtension("video/quicktime"))
	assert.Equal(t, ".pdf", mediaExtension("application/pdf"))
	assert.Equal(t, "", mediaExtension("application/x-aviary-unknown"))
	assert.Equal(t, "", mediaExtension(""))
}

func TestTruncateMediaURL(t *testing.T) {
	short := strings.Repeat("a", 40)
	assert.Equal(t, short, truncateMediaURL(short))
	long := "https://example.com/" + strings.Repeat("b", 40)
	assert.Equal(t, long[:40]+"...", truncateMediaURL(long))

	_, err := MediaFile(long)
	require.Error(t, err)
	assert.Contains(t, err.Error(), long[:40]+"...")
	assert.NotContains(t, err.Error(), long)
}

// A data URL whose type has no known extension is saved without one.
func TestMediaFileUnknownTypeHasNoExtension(t *testing.T) {
	setTestDataDir(t)
	path, err := MediaFile("data:application/x-aviary-unknown;base64,Zmlyc3Q=")
	require.NoError(t, err)
	assert.True(t, strings.HasSuffix(path, "_attachment"), path)
}

// When the turn media directory cannot be created, the error is returned
// and no path is reported.
func TestMediaFileMediaDirIsAFile(t *testing.T) {
	setTestDataDir(t)
	dir := TurnMediaDir()
	require.NoError(t, os.MkdirAll(filepath.Dir(dir), 0o700))
	require.NoError(t, os.WriteFile(dir, []byte("not a dir"), 0o600))

	path, err := MediaFile("data:image/png;base64,Zmlyc3Q=")
	assert.Error(t, err)
	assert.Empty(t, path)
}

// When the media file cannot be written, the error is returned and no path
// is reported.
func TestMediaFileWriteFails(t *testing.T) {
	setTestDataDir(t)
	const dataURL = "data:image/png;base64,Zmlyc3Q="
	path, err := MediaFile(dataURL)
	require.NoError(t, err)
	require.NoError(t, os.Remove(path))
	// A directory where the file belongs makes the write fail.
	require.NoError(t, os.Mkdir(path, 0o700))

	got, err := MediaFile(dataURL)
	assert.Error(t, err)
	assert.Empty(t, got)
}

// A nil loader leaves the context alone, so a turn without earlier chat
// images reports none instead of panicking on first use.
func TestWithChatMedia_NilLoader(t *testing.T) {
	ctx := context.Background()
	assert.Equal(t, ctx, WithChatMedia(ctx, nil))
	assert.Nil(t, ChatMediaFromContext(WithChatMedia(ctx, nil)))
	assert.Nil(t, ChatMediaFromContext(ctx))
}

// The loader runs once, and callers get their own copy of its result.
func TestWithChatMedia_LoadsOnceAndCopies(t *testing.T) {
	calls := 0
	ctx := WithChatMedia(context.Background(), func() []string {
		calls++
		return []string{"a", "b"}
	})
	got := ChatMediaFromContext(ctx)
	got[0] = "changed"
	assert.Equal(t, []string{"a", "b"}, ChatMediaFromContext(ctx))
	assert.Equal(t, 1, calls)
}
