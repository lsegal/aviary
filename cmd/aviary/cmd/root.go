package cmd

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/buildinfo"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/logging"
	"github.com/lsegal/aviary/internal/mcp"
	"github.com/lsegal/aviary/internal/server"
	"github.com/lsegal/aviary/internal/store"
	"github.com/lsegal/aviary/internal/update"
)

var (
	cfgFile   string
	dataDir   string
	serverURL string
	token     string
)

var rootCmd = &cobra.Command{
	Use:   "aviary",
	Short: "Aviary — the AI agent orchestrator",
	Long: `Aviary is an autonomous AI agent orchestrator. Connect your AI models
to messaging channels, set up scheduled tasks, and let your agents work for you.`,
	Version: buildinfo.Version,
	// executeRoot prints errors itself, once, with usage only for misuse.
	SilenceErrors: true,
	SilenceUsage:  true,
}

// commandStarted records that cobra accepted the command line: flags parsed
// and arguments validated, so the command's hooks and run function started.
// An error after that is a runtime failure; one before it is misuse.
var commandStarted bool

// markCommandStarted is called from every PersistentPreRunE, which cobra
// runs only once flag and argument validation passed.
func markCommandStarted() { commandStarted = true }

// usageError marks a misuse a command only detects once it runs, such as a
// malformed argument or flag value, so executeRoot follows it with usage.
type usageError struct{ err error }

func (e usageError) Error() string { return e.err.Error() }
func (e usageError) Unwrap() error { return e.err }

// dispatcher is the global MCP dispatcher used by all subcommands.
var dispatcher *mcp.Dispatcher

// logToFile makes flag initialization open Aviary's log file. Execute sets
// it for every command except `aviary watch`, so tests running rootCmd
// directly keep logging to stderr.
var logToFile bool

// Execute runs the root command.
func Execute() {
	// A watch session logs into its own temporary directory once it has
	// one, never into the user's.
	// The log file opens once flags are parsed, so it lands in --data-dir.
	if cmd, _, err := rootCmd.Find(os.Args[1:]); err != nil || cmd != watchCmd {
		logToFile = true
	}

	// Wire server package into MCP dispatcher.
	mcp.SetServerChecker(func() bool {
		running, _, _ := server.IsRunning()
		return running
	})
	mcp.SetTokenLoader(server.LoadToken)
	agent.SetToolClientFactory(mcp.NewAgentToolClient)

	if err := executeRoot(); err != nil {
		os.Exit(1)
	}
}

// executeRoot runs the root command and prints a failure to stderr once. A
// flag, argument, or unknown-command error, or a usageError, is followed by
// the command's usage; a runtime error from the command itself is not.
func executeRoot() error {
	commandStarted = false
	rejectUnknownSubcommands(rootCmd)
	cmd, err := rootCmd.ExecuteC()
	if err == nil {
		return nil
	}
	if errors.Is(err, errSilentExit) {
		return err
	}
	cmd.PrintErrln(cmd.ErrPrefix(), err.Error())
	if !commandStarted || errors.As(err, &usageError{}) {
		cmd.PrintErr("\n" + cmd.UsageString())
	}
	return err
}

// rejectUnknownSubcommands gives every command group below root a run
// function, so an unknown subcommand such as `aviary project bogus` fails
// with cobra's unknown-command error instead of printing the group's help
// and exiting 0. A bare group still prints its help. Root already rejects
// unknown commands itself.
func rejectUnknownSubcommands(root *cobra.Command) {
	for _, c := range root.Commands() {
		if c.HasSubCommands() && !c.Runnable() {
			c.RunE = runCommandGroup
		}
		rejectUnknownSubcommands(c)
	}
}

// runCommandGroup prints a command group's help when it is given no
// subcommand and rejects any other argument as an unknown subcommand.
func runCommandGroup(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return cmd.Help()
	}
	msg := fmt.Sprintf("unknown command %q for %q", args[0], cmd.CommandPath())
	if cmd.SuggestionsMinimumDistance <= 0 {
		cmd.SuggestionsMinimumDistance = 2
	}
	if suggestions := cmd.SuggestionsFor(args[0]); len(suggestions) > 0 {
		msg += "\n\nDid you mean this?\n\t" + strings.Join(suggestions, "\n\t")
	}
	return usageError{errors.New(msg)}
}

// errSilentExit makes the command exit 1 without printing anything to
// stderr, for a command that already reported its failure on stdout.
var errSilentExit = errors.New("command failed")

func init() {
	rootCmd.SetHelpTemplate(`{{with (or .Long .Short)}}{{.}}{{end}}

Version: {{.Root.Version}}

{{if or .Runnable .HasSubCommands}}{{.UsageString}}{{end}}`)
	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default: ~/.config/aviary/aviary.yaml)")
	rootCmd.PersistentFlags().StringVar(&dataDir, "data-dir", "", "data directory (default: ~/.config/aviary)")
	rootCmd.PersistentFlags().StringVar(&serverURL, "server", "", "Aviary server URL (default: the local server's URL from config, https://localhost:16677)")
	rootCmd.PersistentFlags().StringVar(&token, "token", "", "authentication token (overrides stored token)")
	rootCmd.PersistentPreRunE = func(_ *cobra.Command, _ []string) error {
		markCommandStarted()
		return update.ConfigureEmulation(os.Getenv("AVIARY_EMULATE_VERSIONS"))
	}

	// Initialize the dispatcher after flags are parsed.
	cobra.OnInitialize(initFromFlags)
}

// initFromFlags applies the parsed persistent flags: it sets the data
// directory, opens the log file in it, and creates the dispatcher.
func initFromFlags() {
	if dataDir != "" {
		store.SetDataDir(dataDir)
	}
	if logToFile {
		if err := logging.Init(); err != nil {
			fmt.Fprintf(os.Stderr, "warning: failed to initialize logging: %v\n", err)
		}
	}
	loadCachedCatalog()
	dispatcher = newDispatcher()
}

// newDispatcher returns the dispatcher for the parsed root flags. An explicit
// --server always goes to that server, never to an in-process one.
func newDispatcher() *mcp.Dispatcher {
	if serverURL != "" {
		return mcp.NewRemoteDispatcher(serverURL, token)
	}
	return mcp.NewDispatcher(resolvedServerURL(), token)
}

// resolvedServerURL returns the --server URL, or else the local server's URL
// from config, so the CLI uses the scheme and port the server serves.
func resolvedServerURL() string {
	if serverURL != "" {
		return serverURL
	}
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return config.ServerURL(config.ServerConfig{})
	}
	return config.ServerURL(cfg.Server)
}
