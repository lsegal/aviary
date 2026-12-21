package browser

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/browser/cdptest"
	"github.com/lsegal/aviary/internal/testenv"
)

func TestFilteredChromeDPErrorfLogsIgnorableErrorsAtDebug(t *testing.T) {
	buf := testenv.CaptureLogs(t, slog.LevelDebug)

	tests := []struct {
		name      string
		format    string
		args      []any
		wantLevel string
	}{
		{
			name:      "unhandled node event",
			format:    "unhandled node event %s",
			args:      []any{"*dom.EventTopLayerElementsUpdated"},
			wantLevel: "level=DEBUG",
		},
		{
			name:      "FedCM initiator",
			format:    "could not unmarshal event: %v",
			args:      []any{`parse error: unknown InitiatorType value: FedCM`},
			wantLevel: "level=DEBUG",
		},
		{
			name:      "other unmarshal error",
			format:    "could not unmarshal event: %v",
			args:      []any{"unknown ResourceType value: Bogus"},
			wantLevel: "level=ERROR",
		},
		{
			name:      "unrelated error",
			format:    "could not retrieve document root for %s: %v",
			args:      []any{"F1", "boom"},
			wantLevel: "level=ERROR",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			buf.Reset()
			FilteredChromeDPErrorf(tt.format, tt.args...)
			out := buf.String()
			assert.Contains(t, out, tt.wantLevel)
			assert.Equal(t, 1, strings.Count(out, "\n"), "want exactly one log line, got %q", out)
			if tt.wantLevel == "level=ERROR" {
				assert.Contains(t, out, "component=browser")
				assert.NotContains(t, out, "ignored chromedp error")
			} else {
				assert.Contains(t, out, "ignored chromedp error")
			}
		})
	}
}

// fakeCDP is the shared fake DevTools endpoint, answering the commands
// chromedp sends when attaching to an existing tab.
type fakeCDP struct {
	*cdptest.Server
}

// newFakeCDP starts a fake endpoint whose methods in fail answer with the
// mapped error message.
func newFakeCDP(t *testing.T, fail map[string]string) *fakeCDP {
	t.Helper()
	f := &fakeCDP{Server: cdptest.New(t)}
	for method, message := range fail {
		f.Fail(method, message)
	}
	return f
}

// onEvaluate answers Runtime.evaluate with the remote object evaluate
// returns for the command's expression.
func (f *fakeCDP) onEvaluate(evaluate func(expression string) map[string]any) {
	f.Handle("Runtime.evaluate", func(r *cdptest.Request) (any, error) {
		var p struct {
			Expression string `json:"expression"`
		}
		if err := r.Decode(&p); err != nil {
			return nil, err
		}
		return map[string]any{"result": evaluate(p.Expression)}, nil
	})
}

func attachFakeSession(t *testing.T, f *fakeCDP) *Session {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	s, err := newRemoteSessionForTab(ctx, f.WSURL(), "tab-1")
	require.NoError(t, err)
	t.Cleanup(s.Detach)
	return s
}

func TestNewRemoteSessionForTabAttachesToTheTab(t *testing.T) {
	f := newFakeCDP(t, nil)
	s := attachFakeSession(t, f)

	assert.Equal(t, "tab-1", s.TabID())
	attaches := f.ParamsOf("Target.attachToTarget")
	require.Len(t, attaches, 1)
	var params struct {
		TargetID string `json:"targetId"`
		Flatten  bool   `json:"flatten"`
	}
	require.NoError(t, json.Unmarshal(attaches[0], &params))
	assert.Equal(t, "tab-1", params.TargetID)
	assert.True(t, params.Flatten)
	// Attaching must never create a new tab.
	assert.Empty(t, f.ParamsOf("Target.createTarget"))
}

func TestNewRemoteSessionForTabReportsAnAttachFailure(t *testing.T) {
	f := newFakeCDP(t, map[string]string{"Target.attachToTarget": "No target with given id found"})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	s, err := newRemoteSessionForTab(ctx, f.WSURL(), "tab-1")
	require.Error(t, err)
	assert.Nil(t, s)
	assert.Contains(t, err.Error(), "attaching to tab tab-1")
	assert.Contains(t, err.Error(), "No target with given id found")
}

func TestResizeWindowSetsTheTabsWindowBounds(t *testing.T) {
	f := newFakeCDP(t, nil)
	s := attachFakeSession(t, f)

	require.NoError(t, s.ResizeWindow(1280, 720))

	sets := f.ParamsOf("Browser.setWindowBounds")
	require.Len(t, sets, 1)
	var params struct {
		WindowID int64 `json:"windowId"`
		Bounds   struct {
			Width  int64 `json:"width"`
			Height int64 `json:"height"`
		} `json:"bounds"`
	}
	require.NoError(t, json.Unmarshal(sets[0], &params))
	assert.Equal(t, int64(7), params.WindowID, "bounds must be set on the tab's own window")
	assert.Equal(t, int64(1280), params.Bounds.Width)
	assert.Equal(t, int64(720), params.Bounds.Height)
}

func TestResizeWindowReportsAMissingWindow(t *testing.T) {
	f := newFakeCDP(t, map[string]string{"Browser.getWindowForTarget": "Browser window not found"})
	s := attachFakeSession(t, f)

	err := s.ResizeWindow(1280, 720)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Browser window not found")
	assert.Empty(t, f.ParamsOf("Browser.setWindowBounds"))
}

func TestResizeWindowReportsASetBoundsFailure(t *testing.T) {
	f := newFakeCDP(t, map[string]string{"Browser.setWindowBounds": "Window bounds unsupported"})
	s := attachFakeSession(t, f)

	err := s.ResizeWindow(1280, 720)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "Window bounds unsupported")
}

func TestResizeWindowFailsAfterTheSessionCloses(t *testing.T) {
	f := newFakeCDP(t, nil)
	s := attachFakeSession(t, f)
	s.Close()

	err := s.ResizeWindow(1280, 720)
	require.ErrorIs(t, err, context.Canceled)
	assert.Empty(t, f.ParamsOf("Browser.getWindowForTarget"))
}
