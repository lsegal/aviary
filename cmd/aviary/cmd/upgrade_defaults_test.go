package cmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/update"
)

var (
	errNoExecutable = errors.New("executable not found")
	errConsoleRead  = errors.New("console read failed")
)

// stubExecutable makes locating this binary fail.
func stubExecutable(t *testing.T) {
	t.Helper()
	orig := osExecutable
	t.Cleanup(func() { osExecutable = orig })
	osExecutable = func() (string, error) { return "", errNoExecutable }
}

// A release upgrade that cannot find its own binary installs nothing and
// leaves the server alone.
func TestRunReleaseUpgradeWithoutTheExecutable(t *testing.T) {
	stubExecutable(t)
	installs, skills := stubInstall(t)
	calls := stubServer(t, serverState(runningServer{CheckResult: update.CheckResult{InstallType: update.InstallRelease, CurrentVersion: "0.7.3"}}))

	out, err := captureStdout(t, func() error {
		return runReleaseUpgrade(update.CheckResult{CurrentVersion: "0.7.3", LatestVersion: "0.7.5", UpgradeAvailable: true}, false)
	})
	require.ErrorIs(t, err, errNoExecutable)
	assert.EqualError(t, err, "locating executable: executable not found")
	assert.Contains(t, out, "Upgrading v0.7.3 → v0.7.5")
	assert.Empty(t, *installs)
	assert.Empty(t, *skills)
	assert.Zero(t, *calls)
}

// The doctor names no binary when it cannot find its own.
func TestDoctorUpgradeTargetWithoutTheExecutable(t *testing.T) {
	stubExecutable(t)
	polls := stubServer(t, serverState(runningServer{CheckResult: update.CheckResult{CurrentVersion: "0.7.5"}}))
	assert.Empty(t, doctorUpgradeTarget(update.CheckResult{InstallType: update.InstallRelease, CurrentVersion: "v0.7.3"}))
	assert.Equal(t, 1, *polls)
}

func TestDoctorUpgradeTargetNamesTheBinary(t *testing.T) {
	orig := osExecutable
	t.Cleanup(func() { osExecutable = orig })
	osExecutable = func() (string, error) { return "/opt/aviary/bin/aviary", nil }
	stubServer(t, serverState(runningServer{CheckResult: update.CheckResult{CurrentVersion: "0.7.5"}}))
	assert.Equal(t, " for /opt/aviary/bin/aviary (the running server is at v0.7.5)",
		doctorUpgradeTarget(update.CheckResult{InstallType: update.InstallRelease, CurrentVersion: "v0.7.3"}))
}

// The default installRelease installs through update.Install, which an
// emulated upgrade answers without touching the target.
func TestInstallReleaseDefault(t *testing.T) {
	require.NoError(t, update.ConfigureEmulation("0.7.3:0.7.5"))
	t.Cleanup(func() { require.NoError(t, update.ConfigureEmulation("")) })
	target := filepath.Join(t.TempDir(), "aviary")

	got, err := installRelease("0.7.5", target)
	require.NoError(t, err)
	assert.Equal(t, update.NormalizeVersion("0.7.5"), got)

	_, err = installRelease("0.7.5", " ")
	require.EqualError(t, err, "target path is required")
}

// The default updateSkills updates nothing for a build that is not a release.
func TestUpdateSkillsDefaultSkipsNonReleases(t *testing.T) {
	for _, version := range []string{"dev", "0123abc", "v1.2"} {
		require.NoError(t, updateSkills(context.Background(), version), version)
	}
}

// A dev server from the pulled checkout that cannot hot-reload, and has no
// supervisor to restart it, still runs the old code, which the upgrade
// reports as its error after the rest of its report.
func TestRunUpgradeSourceFailsWhenAnUnsupervisedServerCannotReload(t *testing.T) {
	orig := waitHotReload
	t.Cleanup(func() { waitHotReload = orig })
	waitHotReload = func(context.Context, string, int, update.HotReloadWait) update.HotReloadResult {
		return update.HotReloadResult{Generation: 1, Reason: "a type changed shape"}
	}

	f, out, err := devServerUpgrade(t, "main.go", "package main\n", update.GitState{HotReload: true, HotReloadDir: t.TempDir()})
	require.EqualError(t, err, "the running Aviary server still runs the old code. "+restartHint)
	assert.Contains(t, out, "could not hot-reload the pulled code: a type changed shape.")
	assert.Contains(t, out, releaseHint, "the dev build report still prints before the error")
	assert.Empty(t, f.whens, "an unsupervised server is never restarted")
}

func TestPrintDevBuildStaleness(t *testing.T) {
	tests := []struct {
		name    string
		msg     string
		stale   bool
		want    []string
		without []string
	}{
		{name: "stale", msg: "the binary is stale", stale: true, want: []string{"the binary is stale\n", "Rebuild it with: cd /src/aviary && go build"}},
		{name: "current", msg: "built from HEAD", want: []string{"built from HEAD\n"}, without: []string{"Rebuild it with"}},
		{name: "nothing to compare", without: []string{"Rebuild it with"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orig := binaryStaleness
			t.Cleanup(func() { binaryStaleness = orig })
			var gotHead string
			binaryStaleness = func(head string) (string, bool) {
				gotHead = head
				return tt.msg, tt.stale
			}
			out, err := captureStdout(t, func() error {
				printDevBuildStaleness("abc123", "/src/aviary")
				return nil
			})
			require.NoError(t, err)
			assert.Equal(t, "abc123", gotHead)
			for _, want := range tt.want {
				assert.Contains(t, out, want)
			}
			for _, unwanted := range tt.without {
				assert.NotContains(t, out, unwanted)
			}
			assert.Contains(t, out, releaseHint+"\n")
		})
	}
}

// findRunningServer reports a server whose version reply it cannot use as
// one it cannot restart, quoting the reply.
func TestFindRunningServerUnusableReplies(t *testing.T) {
	tests := []struct {
		name  string
		reply *sdkmcp.CallToolResult
		want  string
	}{
		{
			name:  "tool error",
			reply: &sdkmcp.CallToolResult{IsError: true, Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: "version check failed"}}},
			want:  "could not report its install (version check failed)",
		},
		{
			name:  "tool error with JSON text",
			reply: &sdkmcp.CallToolResult{IsError: true, Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: `{"install_type":"release"}`}}},
			want:  `could not report its install ({"install_type":"release"})`,
		},
		{
			name:  "unparseable reply",
			reply: &sdkmcp.CallToolResult{Content: []sdkmcp.Content{&sdkmcp.TextContent{Text: " not json \n"}}},
			want:  "could not report its install (not json)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := startFakeServer(t, &runningServer{})
			f.versionReply = tt.reply
			srv, ok := findRunningServer()
			assert.True(t, ok)
			assert.Equal(t, tt.want, srv.Problem)
			assert.Equal(t, []string{"server_version_check"}, f.tools())
		})
	}
}

// restartServer turns a reply that is not a restart status into the error.
func TestRestartServerUnparseableReply(t *testing.T) {
	f := startFakeServer(t, &runningServer{})
	f.restartReply = "  restarts are disabled \n"
	require.EqualError(t, restartServer("idle"), "restarts are disabled")
	assert.Equal(t, []string{"idle"}, f.whens)
}

func TestPromptYesNoDefault(t *testing.T) {
	tests := []struct {
		name    string
		stdin   string
		want    bool
		wantErr bool
	}{
		{name: "y", stdin: "y\n", want: true},
		{name: "yes in any case with spaces", stdin: "  YeS \r\n", want: true},
		{name: "no", stdin: "n\n"},
		{name: "anything else", stdin: "sure\n"},
		{name: "end of input", stdin: ""},
		{name: "read error", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			console, stdin := openConsoleDevice, consoleStdin
			t.Cleanup(func() { openConsoleDevice, consoleStdin = console, stdin })
			openConsoleDevice = func() (*os.File, error) { return nil, os.ErrNotExist }
			if tt.wantErr {
				consoleStdin = iotest.ErrReader(errConsoleRead)
			} else {
				consoleStdin = strings.NewReader(tt.stdin)
			}

			var got bool
			out, err := captureStdout(t, func() error {
				var err error
				got, err = promptYesNo("Upgrade to v0.7.5 now? [y/N]: ")
				return err
			})
			assert.Equal(t, "Upgrade to v0.7.5 now? [y/N]: ", out)
			if tt.wantErr {
				require.ErrorIs(t, err, errConsoleRead)
				assert.False(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
