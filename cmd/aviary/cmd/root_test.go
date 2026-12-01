package cmd

import (
	"bytes"
	"crypto/tls"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/logging"
	"github.com/lsegal/aviary/internal/store"
)

// TestResolvedServerURLReachesServer checks the CLI talks to the local server
// with the scheme and port it serves, with TLS on and off.
func TestResolvedServerURLReachesServer(t *testing.T) {
	t.Setenv("AVIARY_CONFIG_SERVER_NO_TLS", "")
	for _, noTLS := range []bool{false, true} {
		t.Run(fmt.Sprintf("no_tls=%v", noTLS), func(t *testing.T) {
			port := startNoContentServer(t, noTLS)
			useLocalServerConfig(t, port, noTLS)

			scheme := "https"
			if noTLS {
				scheme = "http"
			}
			url := resolvedServerURL()
			if want := scheme + "://localhost:" + port; url != want {
				t.Fatalf("resolvedServerURL() = %q, want %q", url, want)
			}
			client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec
			resp, err := client.Get(url + "/")                                                                         //nolint:noctx
			if err != nil {
				t.Fatalf("GET %s: %v", url, err)
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusNoContent {
				t.Fatalf("GET %s = %d", url, resp.StatusCode)
			}
		})
	}
}

// startNoContentServer starts a server answering 204 over HTTP when noTLS,
// otherwise HTTPS, until the test ends, and returns its port.
func startNoContentServer(t *testing.T, noTLS bool) string {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	if noTLS {
		srv.Start()
	} else {
		srv.StartTLS()
	}
	t.Cleanup(srv.Close)
	_, port, err := net.SplitHostPort(srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return port
}

// useLocalServerConfig points the CLI at a config serving on port with
// no_tls set to noTLS, and clears --server, until the test ends.
func useLocalServerConfig(t *testing.T, port string, noTLS bool) {
	t.Helper()
	cfgPath := filepath.Join(t.TempDir(), "aviary.yaml")
	body := fmt.Sprintf("server:\n  port: %s\n  no_tls: %v\n", port, noTLS)
	if err := os.WriteFile(cfgPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	prevCfg, prevServer := cfgFile, serverURL
	cfgFile, serverURL = cfgPath, ""
	t.Cleanup(func() { cfgFile, serverURL = prevCfg, prevServer })
}

func TestResolvedServerURLPrefersFlag(t *testing.T) {
	prev := serverURL
	serverURL = "https://aviary.lan:9443"
	t.Cleanup(func() { serverURL = prev })
	if got := resolvedServerURL(); got != "https://aviary.lan:9443" {
		t.Fatalf("resolvedServerURL() = %q", got)
	}
}

// TestDataDirFlagGetsTheLogFile checks the log file opens in --data-dir, not
// the default data directory, so the Logs page reads what the server writes.
func TestDataDirFlagGetsTheLogFile(t *testing.T) {
	useConfigureCfgFile(t, configureTestYAML)
	defaultDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", defaultDir)
	customDir := t.TempDir()

	logging.Shutdown()
	prevLogToFile, prevDataDir := logToFile, dataDir
	logToFile = true
	t.Cleanup(func() {
		logging.Shutdown()
		logToFile, dataDir = prevLogToFile, prevDataDir
		certRegenerateFlag, certJSONFlag = false, false
		store.SetDataDir(os.Getenv("AVIARY_CONFIG_BASE_DIR"))
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	})

	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs([]string{"--data-dir", customDir, "cert", "--json"})
	require.NoError(t, rootCmd.Execute(), out.String())

	assert.Equal(t, filepath.Join(customDir, "logs", "aviary.log"), logging.LogFilePath())
	assert.FileExists(t, filepath.Join(customDir, "logs", "aviary.log"))
	assert.NoDirExists(t, filepath.Join(defaultDir, "aviary", "logs"))
}

// runRoot runs executeRoot with args and returns what it printed to stdout
// and stderr.
func runRoot(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	t.Cleanup(func() {
		rootCmd.SetArgs(nil)
		rootCmd.SetOut(nil)
		rootCmd.SetErr(nil)
	})
	var out, errOut bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&errOut)
	rootCmd.SetArgs(args)
	err = executeRoot()
	return out.String(), errOut.String(), err
}

// A runtime error prints once, without the usage block.
func TestExecuteRootRuntimeErrorPrintsOnce(t *testing.T) {
	setTokenDataDir(t, t.TempDir())
	t.Cleanup(func() { tokenNewFlag = false })

	stdout, stderr, err := runRoot(t, "token")

	require.ErrorContains(t, err, "no token found")
	assert.Empty(t, stdout)
	assert.Equal(t, "Error: "+err.Error()+"\n", stderr)
}

// A command that already reported its failure on stdout fails without
// printing anything to stderr.
func TestExecuteRootSilentExitPrintsNothing(t *testing.T) {
	c := &cobra.Command{
		Use:  "silentfail",
		RunE: func(*cobra.Command, []string) error { return errSilentExit },
	}
	rootCmd.AddCommand(c)
	t.Cleanup(func() { rootCmd.RemoveCommand(c) })

	stdout, stderr, err := runRoot(t, "silentfail")

	require.ErrorIs(t, err, errSilentExit)
	assert.Empty(t, stdout)
	assert.Empty(t, stderr)
}

// Argument, flag, and unknown-command errors print once, followed by usage.
func TestExecuteRootMisuseShowsUsage(t *testing.T) {
	for _, tt := range []struct {
		name  string
		args  []string
		want  string
		usage string
	}{
		{"wrong arg count", []string{"auth", "get"}, "Error: accepts 1 arg(s), received 0\n", "aviary auth get <name>"},
		{"unknown flag", []string{"auth", "get", "x", "--nope"}, "Error: unknown flag: --nope\n", "aviary auth get <name>"},
		{"unknown command", []string{"nosuch"}, `Error: unknown command "nosuch" for "aviary"`, "aviary [command]"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, err := runRoot(t, tt.args...)

			require.Error(t, err)
			assert.Empty(t, stdout)
			assert.True(t, strings.HasPrefix(stderr, tt.want), stderr)
			assert.Equal(t, 1, strings.Count(stderr, err.Error()), stderr)
			assert.Contains(t, stderr, "\nUsage:\n  "+tt.usage)
		})
	}
}

// Subcommand help shows the root command's version, not an empty one.
func TestSubcommandHelpShowsVersion(t *testing.T) {
	prev := rootCmd.Version
	rootCmd.Version = "9.8.7"
	t.Cleanup(func() {
		rootCmd.Version = prev
		require.NoError(t, authGetCmd.Flags().Set("help", "false"))
	})

	stdout, _, err := runRoot(t, "auth", "get", "--help")

	require.NoError(t, err)
	assert.Contains(t, stdout, "Version: 9.8.7\n")
}

// commandGroups returns every command below root that only groups
// subcommands, with no run function of its own besides runCommandGroup.
func commandGroups(c *cobra.Command) []*cobra.Command {
	var groups []*cobra.Command
	group := reflect.ValueOf(runCommandGroup).Pointer()
	for _, sub := range c.Commands() {
		if sub.HasSubCommands() && sub.Run == nil && (sub.RunE == nil || reflect.ValueOf(sub.RunE).Pointer() == group) {
			groups = append(groups, sub)
		}
		groups = append(groups, commandGroups(sub)...)
	}
	return groups
}

// An unknown subcommand of any command group fails with cobra's
// unknown-command error and usage instead of printing help and succeeding
// (#2052), while the bare group still prints its help.
func TestExecuteRootRejectsUnknownSubcommandOfEveryGroup(t *testing.T) {
	setTokenDataDir(t, t.TempDir())
	groups := commandGroups(rootCmd)
	require.GreaterOrEqual(t, len(groups), 4, "project, task, job and auth at least")
	for _, group := range groups {
		path := strings.Fields(group.CommandPath())[1:]
		t.Run(strings.Join(path, "_"), func(t *testing.T) {
			stdout, stderr, err := runRoot(t, append(path, "bogus")...)
			require.Error(t, err)
			assert.Empty(t, stdout)
			assert.True(t, strings.HasPrefix(stderr, fmt.Sprintf("Error: unknown command %q for %q\n", "bogus", group.CommandPath())), stderr)
			assert.Contains(t, stderr, "Usage:")

			stdout, _, err = runRoot(t, path...)
			require.NoError(t, err)
			assert.Contains(t, stdout, "Available Commands:")
		})
	}
}

// A near miss of a subcommand is suggested, as for a root command.
func TestExecuteRootSuggestsSubcommand(t *testing.T) {
	setTokenDataDir(t, t.TempDir())
	_, stderr, err := runRoot(t, "project", "jbo")
	require.Error(t, err)
	assert.Contains(t, stderr, "Error: unknown command \"jbo\" for \"aviary project\"\n\nDid you mean this?\n\tjob\n")
}
