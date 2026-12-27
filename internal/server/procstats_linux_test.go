package server

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestParseLinuxProcStat(t *testing.T) {
	// Fields between the state and utime, then utime=120, stime=30 and cutime.
	const rest = " 1 42 42 0 -1 4194304 10 11 12 13 120 30 999"

	tests := []struct {
		name   string
		data   string
		ticks  uint64
		status string
		ok     bool
	}{
		{"running", "42 (aviary) R" + rest, 150, "running", true},
		{"sleeping", "42 (aviary) S" + rest, 150, "sleeping", true},
		{"disk wait", "42 (aviary) D" + rest, 150, "disk-wait", true},
		{"zombie", "42 (aviary) Z" + rest, 150, "zombie", true},
		{"stopped", "42 (aviary) T" + rest, 150, "stopped", true},
		{"traced", "42 (aviary) t" + rest, 150, "stopped", true},
		{"other state", "42 (aviary) I" + rest, 150, "i", true},
		{"command with spaces and parentheses", "42 (a) R (b) c) S" + rest, 150, "sleeping", true},
		{"no command name", "42 aviary S" + rest, 0, "unknown", false},
		{"empty", "", 0, "unknown", false},
		{"nothing after command name", "42 (aviary)", 0, "", true},
		{"stime missing", "42 (aviary) S 1 42 42 0 -1 4194304 10 11 12 13 120", 0, "sleeping", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ticks, status, ok := parseLinuxProcStat(tt.data)
			assert.Equal(t, tt.ticks, ticks)
			assert.Equal(t, tt.status, status)
			assert.Equal(t, tt.ok, ok)
		})
	}
}

func TestProcSamplerLinuxCPUPercent(t *testing.T) {
	pid := os.Getpid()
	s := NewProcSampler()

	s.Sample([]int{pid})
	first, ok := s.Get(pid)
	assert.True(t, ok)
	assert.Equal(t, -1.0, first.CPUPercent, "one reading has no delta")
	assert.NotZero(t, first.RSSBytes)

	// Pretend the first reading was 10 seconds ago with no CPU used, so the
	// expected percentage follows from the process's total ticks.
	before, _ := readLinuxProcStats(linuxProcRoot, pid)
	s.prev[pid] = prevSample{ticks: 0, at: time.Now().Add(-10 * time.Second)}
	s.Sample([]int{pid})
	second, _ := s.Get(pid)
	ticks, elapsed := s.prev[pid].ticks, 10.0
	assert.GreaterOrEqual(t, ticks, before)
	assert.GreaterOrEqual(t, second.CPUPercent, 0.0)
	assert.LessOrEqual(t, second.CPUPercent, float64(ticks)/clkTck/elapsed*100)

	// A tick count that went backwards means the PID was reused.
	s.prev[pid] = prevSample{ticks: math.MaxUint64, at: time.Now().Add(-time.Second)}
	s.Sample([]int{pid})
	reused, _ := s.Get(pid)
	assert.Equal(t, -1.0, reused.CPUPercent)
}

func TestProcSamplerLinuxMissingProcess(t *testing.T) {
	s := NewProcSampler()
	s.Sample([]int{-1})
	got, ok := s.Get(-1)
	assert.True(t, ok)
	assert.Equal(t, ProcStats{CPUPercent: -1, Status: "gone"}, got)
}

func TestReadLinuxProcStatsFromRoot(t *testing.T) {
	writeProc := func(t *testing.T, stat, statm string) string {
		t.Helper()
		root := t.TempDir()
		dir := filepath.Join(root, "42")
		assert.NoError(t, os.Mkdir(dir, 0o755))
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "stat"), []byte(stat), 0o600))
		if statm != "" {
			assert.NoError(t, os.WriteFile(filepath.Join(dir, "statm"), []byte(statm), 0o600))
		}
		return root
	}

	t.Run("malformed stat skips statm", func(t *testing.T) {
		root := writeProc(t, "42 aviary S 1 2 3", "100 25 0 0 0 0 0")
		ticks, stats := readLinuxProcStats(root, 42)
		assert.Zero(t, ticks)
		assert.Equal(t, ProcStats{CPUPercent: -1, Status: "unknown"}, stats)
	})

	t.Run("valid stat and statm", func(t *testing.T) {
		root := writeProc(t, "42 (aviary) R 1 42 42 0 -1 4194304 10 11 12 13 120 30 999", "100 25 0 0 0 0 0")
		ticks, stats := readLinuxProcStats(root, 42)
		assert.Equal(t, uint64(150), ticks)
		assert.Equal(t, ProcStats{CPUPercent: -1, Status: "running", RSSBytes: 25 * uint64(os.Getpagesize())}, stats)
	})

	t.Run("missing statm leaves RSS zero", func(t *testing.T) {
		root := writeProc(t, "42 (aviary) S 1 42 42 0 -1 4194304 10 11 12 13 1 2 999", "")
		ticks, stats := readLinuxProcStats(root, 42)
		assert.Equal(t, uint64(3), ticks)
		assert.Equal(t, ProcStats{CPUPercent: -1, Status: "sleeping"}, stats)
	})
}
