package agent

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestSessionProcessingIgnoresBlankSessionKey(t *testing.T) {
	var notified []bool
	SetSessionProcessingObserver(func(_, _ string, processing bool) {
		notified = append(notified, processing)
	})
	t.Cleanup(func() { SetSessionProcessingObserver(nil) })

	canceled := false
	release := trackSessionRun("  ", "\t", func() { canceled = true })

	assert.False(t, IsSessionProcessing("", " "))
	assert.Equal(t, 0, StopSession(" ", ""))
	release()

	assert.False(t, canceled, "an untracked run must not be canceled")
	assert.Empty(t, notified, "an untracked run must not report processing changes")
	runs.mu.Lock()
	_, tracked := runs.bySession[""]
	runs.mu.Unlock()
	assert.False(t, tracked, "a blank key must not be recorded")
}
