package cliagent

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// missingTempDir points every platform's temp-dir variable at a directory
// that does not exist, so creating a temp file fails.
func missingTempDir(t *testing.T) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "missing")
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
}

func TestWriteSystemPromptFile_TempDirMissing(t *testing.T) {
	missingTempDir(t)
	path, cleanup, err := writeSystemPromptFile("be brief")
	require.ErrorContains(t, err, "writing the system prompt file")
	assert.Empty(t, path)
	assert.Nil(t, cleanup)
}

func TestClaudeSession_StartFailsWithoutTempDir(t *testing.T) {
	opts := fakeOptions(t, Claude)
	opts.SystemPrompt = "be brief"
	s := newClaudeSession(opts)
	defer s.Close() //nolint:errcheck
	missingTempDir(t)

	_, err := s.Send(context.Background(), Turn{Text: "one"}, nil)
	require.ErrorContains(t, err, "writing the system prompt file")
	assert.Nil(t, s.proc, "no process is kept when it could not start")
}

func TestClaudeSession_MalformedDataURL(t *testing.T) {
	s := newClaudeSession(fakeOptions(t, Claude))
	defer s.Close() //nolint:errcheck

	_, err := s.Send(context.Background(), Turn{Text: "look", MediaURLs: []string{"data:image/png,notbase64"}}, nil)
	require.EqualError(t, err, "image must be a base64 data URL")
	assert.Nil(t, s.proc, "a turn that cannot be encoded starts no process")
}

// endedProc is a claudeProc whose process has already ended.
func endedProc(stderr string, err error) *claudeProc {
	p := &claudeProc{
		cmd:    &exec.Cmd{},
		stdin:  failingWriter{},
		lines:  make(chan []byte),
		stderr: &tailBuffer{max: 4096},
		done:   make(chan struct{}),
		err:    err,
	}
	_, _ = p.stderr.Write([]byte(stderr))
	close(p.lines)
	close(p.done)
	return p
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("broken pipe") }
func (failingWriter) Close() error              { return nil }

func TestClaudeProc_ExitError(t *testing.T) {
	waitErr := errors.New("exit status 2")
	assert.EqualError(t, endedProc("  oops\n", waitErr).exitError(), "claude exited: oops", "stderr explains the exit first")
	err := endedProc("", waitErr).exitError()
	assert.EqualError(t, err, "claude exited: exit status 2")
	assert.ErrorIs(t, err, waitErr)
	assert.EqualError(t, endedProc("", nil).exitError(), "claude exited before finishing the turn")
}

func TestClaudeSession_DeliverFailureReportsStderr(t *testing.T) {
	s := newClaudeSession(Options{})
	s.proc = endedProc("auth expired\n", nil)

	p, err := s.deliver([]byte("{}\n"))
	assert.Nil(t, p)
	require.EqualError(t, err, "claude stopped before it could take the turn: auth expired")
	assert.Nil(t, s.proc, "the failed process is discarded")

	s.proc = endedProc("", nil)
	_, err = s.deliver([]byte("{}\n"))
	require.EqualError(t, err, "claude stopped before it could take the turn")
}

func TestClaudeUserMessage_EmptyTurn(t *testing.T) {
	raw, err := claudeUserMessage(Turn{})
	require.NoError(t, err)
	var msg struct {
		Message struct {
			Content []map[string]any `json:"content"`
		} `json:"message"`
	}
	require.NoError(t, json.Unmarshal(raw, &msg))
	assert.Equal(t, []map[string]any{{"type": "text", "text": " "}}, msg.Message.Content, "an empty turn still sends a text block")
}

func TestClaudeImageBlock_URL(t *testing.T) {
	block, err := claudeImageBlock("https://example.test/cat.png")
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"type":   "image",
		"source": map[string]any{"type": "url", "url": "https://example.test/cat.png"},
	}, block)
}

func TestClaudeResultError_SubtypeFallback(t *testing.T) {
	_, done, err := claudeResult(map[string]any{"type": "result", "subtype": "error_max_turns"})
	assert.True(t, done)
	assert.EqualError(t, err, "claude: turn failed (error_max_turns)")
}

func TestTailBuffer_KeepsLastBytes(t *testing.T) {
	b := &tailBuffer{max: 5}
	n, err := b.Write([]byte("abc"))
	require.NoError(t, err)
	assert.Equal(t, 3, n)
	n, err = b.Write([]byte("defgh"))
	require.NoError(t, err)
	assert.Equal(t, 5, n, "reports the whole write even when it truncates")
	assert.Equal(t, "defgh", b.String())
	_, _ = b.Write([]byte(strings.Repeat("x", 3)))
	assert.Equal(t, "ghxxx", b.String())
}
