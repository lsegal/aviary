package cmd

import (
	"os"
	"runtime"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestAwaitExit_ReturnsOnceExited(t *testing.T) {
	exited := make(chan struct{})
	close(exited)
	ok, state := awaitExit(exited, os.Getpid(), time.Minute)
	assert.True(t, ok)
	assert.Empty(t, state)
}

// A process the kernel never reaps (#3316) must not hang the test: the wait
// gives up after its timeout and describes the process instead.
func TestAwaitExit_GivesUpOnUnreapedProcess(t *testing.T) {
	start := time.Now()
	ok, state := awaitExit(make(chan struct{}), os.Getpid(), 50*time.Millisecond)
	assert.False(t, ok)
	assert.Less(t, time.Since(start), 10*time.Second)
	if runtime.GOOS == "windows" {
		assert.Contains(t, state, "not available on Windows")
		return
	}
	assert.Contains(t, state, strconv.Itoa(os.Getpid()))
	assert.Contains(t, state, "STAT")
}

func TestProcessState_ReportsPSFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("ps is not used on Windows")
	}
	assert.Contains(t, processState(-12345), "ps -p -12345")
}
