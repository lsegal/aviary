//go:build !windows

package process

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"

	"github.com/mattn/go-isatty"
)

// isTerminal reports whether fd is a terminal; tests replace it to cover the
// terminal-stdin case without a pty.
var isTerminal = isatty.IsTerminal

// isolateProcessTree puts the child in its own process group so aviary can
// signal the child and everything it spawns as one unit. A child that inherits
// aviary's terminal keeps sharing aviary's group: a background group reading the
// terminal is stopped with SIGTTIN, and such a child already receives the
// terminal's own interrupt and hangup signals.
func isolateProcessTree(cmd *exec.Cmd) {
	if file, ok := cmd.Stdin.(*os.File); ok && file != nil && isTerminal(file.Fd()) {
		return
	}
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
}

// signalProcessTree signals the child's whole process group, falling back to
// the child alone when it never got a group of its own. It reports
// os.ErrProcessDone once nothing in the tree is left to signal.
func signalProcessTree(cmd *exec.Cmd, signal processSignal) error {
	if cmd == nil || cmd.Process == nil || cmd.Process.Pid <= 0 {
		return os.ErrProcessDone
	}
	target := cmd.Process.Pid
	// Never signal aviary's own process group: a child that was not isolated
	// shares it, and killing the group would take the parent down too.
	if pgid, err := syscall.Getpgid(cmd.Process.Pid); err == nil && pgid != syscall.Getpgrp() {
		target = -pgid
	}
	if err := syscall.Kill(target, unixSignal(signal)); err != nil {
		return os.ErrProcessDone
	}
	return nil
}

func unixSignal(signal processSignal) syscall.Signal {
	switch signal {
	case terminateSignal:
		return syscall.SIGTERM
	case killSignal:
		return syscall.SIGKILL
	case pauseSignal:
		return syscall.SIGSTOP
	case resumeSignal:
		return syscall.SIGCONT
	default:
		return syscall.Signal(0)
	}
}

// reapLeftovers kills what is left of an exited child's process group and
// returns the PIDs it found there. The group outlives its leader while any
// member is alive, so its ID cannot have been reused by an unrelated group.
func reapLeftovers(cmd *exec.Cmd) []int {
	if cmd == nil || cmd.Process == nil || cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setpgid {
		return nil
	}
	pgid := cmd.Process.Pid
	if pgid <= 0 || pgid == syscall.Getpgrp() {
		return nil
	}
	pids := groupMembers(pgid)
	if err := syscall.Kill(-pgid, syscall.SIGKILL); err != nil {
		return nil
	}
	return pids
}

// groupMembers lists the processes in process group pgid, read from ps,
// whose -A -o pid=,pgid= form is the same on Linux and macOS.
func groupMembers(pgid int) []int {
	out, err := exec.Command("ps", "-A", "-o", "pid=,pgid=").Output()
	if err != nil {
		return nil
	}
	var pids []int
	for _, line := range strings.Split(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		pid, pidErr := strconv.Atoi(fields[0])
		group, groupErr := strconv.Atoi(fields[1])
		if pidErr == nil && groupErr == nil && group == pgid {
			pids = append(pids, pid)
		}
	}
	return pids
}
