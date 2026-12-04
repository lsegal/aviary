package notify

import (
	"errors"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// stubSystem replaces the OS seams for one test.
func stubSystem(t *testing.T, platform string, look func(string) (string, error), runner func([]string) error) {
	t.Helper()
	oldGOOS, oldLook, oldRun := goos, lookPath, runCommand
	t.Cleanup(func() { goos, lookPath, runCommand = oldGOOS, oldLook, oldRun })
	goos, lookPath, runCommand = platform, look, runner
}

func missing(string) (string, error) { return "", errors.New("missing") }

func TestSystemNotifier_NilOffDarwin(t *testing.T) {
	for _, name := range []string{"linux", "windows", "freebsd"} {
		ran := false
		stubSystem(t, name, missing, func([]string) error { ran = true; return nil })
		assert.Nil(t, SystemNotifier(func() string { return "https://localhost:16677" }), name)
		assert.False(t, ran, name)
	}
}

func TestSystemNotifier_DarwinRunsCommandWithBaseURL(t *testing.T) {
	var got [][]string
	runErr := errors.New("exit status 1")
	found := func(string) (string, error) { return "/usr/local/bin/terminal-notifier", nil }
	stubSystem(t, "darwin", found, func(args []string) error { got = append(got, args); return runErr })

	base := "https://first:1/"
	notify := SystemNotifier(func() string { return base })
	require.NotNil(t, notify)

	n := Notification{Type: TypeChatReply, Title: "bot", Body: "hi", Link: "/agents/bot"}
	assert.ErrorIs(t, notify(n), runErr, "the command's error is returned")
	base, runErr = "https://second:2", nil
	assert.NoError(t, notify(n))

	require.Len(t, got, 2)
	assert.Equal(t, darwinCommand(n, "https://first:1/", found), got[0])
	assert.Contains(t, got[0], "https://first:1/agents/bot")
	assert.Contains(t, got[1], "https://second:2/agents/bot", "baseURL is read on every notification")
}

func TestDarwinCommand_EmptyBodyMovesTitleIntoBody(t *testing.T) {
	n := Notification{Type: TypeTest, Title: "Only a title", Link: "/settings"}

	found := func(string) (string, error) { return "/opt/homebrew/bin/terminal-notifier", nil }
	args := darwinCommand(n, "https://localhost:16677", found)
	assert.Equal(t, []string{"/opt/homebrew/bin/terminal-notifier",
		"-title", "Aviary", "-message", "Only a title", "-group", "aviary-" + TypeTest,
		"-open", "https://localhost:16677/settings"}, args, "no subtitle when the title moved into the body")

	args = darwinCommand(n, "", missing)
	assert.Equal(t, "osascript", args[0])
	assert.Equal(t, []string{"", "Only a title"}, args[len(args)-2:])
}

func TestDarwinCommand_TerminalNotifierWithoutLinkOrBaseURL(t *testing.T) {
	found := func(string) (string, error) { return "terminal-notifier", nil }
	args := darwinCommand(Notification{Type: TypeChatReply, Title: "t", Body: "b"}, "https://x", found)
	assert.NotContains(t, args, "-open")
	args = darwinCommand(Notification{Type: TypeChatReply, Title: "t", Body: "b", Link: "/x"}, "", found)
	assert.NotContains(t, args, "-open")
	assert.Contains(t, args, "-subtitle")
}

const helperEnv = "AVIARY_NOTIFY_RUN_HELPER"

// TestRunHelperProcess is the command run executes in TestRun; it is not a
// real test.
func TestRunHelperProcess(_ *testing.T) {
	switch os.Getenv(helperEnv) {
	case "":
		return
	case "fail":
		os.Exit(3)
	default:
		os.Exit(0)
	}
}

func TestRun(t *testing.T) {
	args := []string{os.Args[0], "-test.run=^TestRunHelperProcess$"}

	t.Setenv(helperEnv, "ok")
	assert.NoError(t, run(args))

	t.Setenv(helperEnv, "fail")
	var exitErr interface{ ExitCode() int }
	err := run(args)
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 3, exitErr.ExitCode())

	assert.Error(t, run([]string{"aviary-no-such-command-for-tests"}))
}
