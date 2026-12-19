package testenv

import (
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSkipUnlessPermissionsEnforced(t *testing.T) {
	ran := false
	t.Run("inner", func(t *testing.T) {
		SkipUnlessPermissionsEnforced(t)
		ran = true
	})
	wantRun := runtime.GOOS != "windows" && os.Geteuid() != 0
	assert.Equal(t, wantRun, ran)
}

func TestCaptureLogsFiltersByLevelAndRestores(t *testing.T) {
	prev := slog.Default()
	t.Run("capture", func(t *testing.T) {
		buf := CaptureLogs(t, slog.LevelWarn)
		slog.Info("quiet")
		assert.Zero(t, buf.Len())
		slog.Warn("loud", "k", "v")
		assert.Contains(t, buf.String(), `level=WARN msg=loud k=v`)
		buf.Reset()
		assert.Empty(t, buf.String())
	})
	assert.Same(t, prev, slog.Default(), "the previous default logger is restored")
}

func TestCaptureLogsDefaultsToInfo(t *testing.T) {
	buf := CaptureLogs(t, nil)
	slog.Debug("hidden")
	slog.Info("shown")
	assert.NotContains(t, buf.String(), "hidden")
	assert.Contains(t, buf.String(), "msg=shown")
}

func TestCaptureLogsConcurrentWriters(t *testing.T) {
	buf := CaptureLogs(t, slog.LevelDebug)
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			slog.Debug(fmt.Sprintf("line-%d", i))
			_ = buf.String()
		}()
	}
	wg.Wait()
	assert.Equal(t, 20, strings.Count(buf.String(), "msg=line-"))
}
