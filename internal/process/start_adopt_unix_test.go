//go:build !windows

package process

import (
	"errors"
	"os/exec"
	"testing"
)

// A child that cannot be adopted is killed and reaped rather than handed back
// to the caller, and Start reports the adoption failure.
func TestStartKillsChildWhenAdoptionFails(t *testing.T) {
	adoptErr := errors.New("adopt failed")
	original := adoptOrphaned
	adoptOrphaned = func(*exec.Cmd) error { return adoptErr }
	t.Cleanup(func() { adoptOrphaned = original })

	cmd := exec.Command("sleep", "60")
	if err := Start(cmd); !errors.Is(err, adoptErr) {
		t.Fatalf("Start error = %v, want %v", err, adoptErr)
	}
	if cmd.ProcessState == nil {
		t.Fatal("child was not waited for after adoption failed")
	}
	if cmd.ProcessState.Success() {
		t.Fatal("child exited normally, want it killed")
	}
	if isTracked(cmd) {
		t.Fatal("child is still tracked after adoption failed")
	}
}
