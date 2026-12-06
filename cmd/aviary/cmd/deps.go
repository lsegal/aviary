package cmd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"

	"github.com/spf13/cobra"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/transcribe"
)

// depsDetect and depsInstall are seams so tests never shell out to package
// managers or download a model.
var (
	depsDetect  = transcribe.Detect
	depsInstall = transcribe.Install
)

var depsCmd = &cobra.Command{
	Use:   "deps",
	Short: "Show or install external programs Aviary uses",
}

var depsStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show whether whisper-cli, its model, and ffmpeg are installed",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		model, err := depsModel()
		if err != nil {
			return err
		}
		printDepsStatus(cmd.OutOrStdout(), depsDetect(model))
		return nil
	},
}

var depsInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Install whisper-cli and ffmpeg, and download the whisper model",
	Args:  cobra.NoArgs,
	Long: `Install what voice transcription needs: whisper.cpp's whisper-cli and
ffmpeg through Homebrew (or winget on Windows), and the configured whisper
model (default base.en), downloaded to Aviary's deps directory. ffmpeg
converts channel voice notes; the web UI's mic doesn't need it.`,
	RunE: func(cmd *cobra.Command, _ []string) error {
		model, err := depsModel()
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		// Ctrl-C or SIGTERM cancels the download instead of killing the
		// process, so the partial model file is removed on the way out.
		ctx, stop := signal.NotifyContext(cmd.Context(), interruptSignals...)
		defer stop()
		st, err := depsInstall(ctx, model, func(line string) {
			_, _ = fmt.Fprintln(out, line)
		})
		printDepsStatus(out, st)
		return err
	},
}

func init() {
	depsCmd.AddCommand(depsStatusCmd, depsInstallCmd)
	rootCmd.AddCommand(depsCmd)
}

// depsModel returns the whisper model the config asks for. A config that
// fails to load, or a --config path that doesn't exist, is an error rather
// than a silent fallback to the default model, so deps never checks or
// downloads a model the user didn't configure.
func depsModel() (string, error) {
	if cfgFile != "" {
		if _, err := os.Stat(cfgFile); errors.Is(err, fs.ErrNotExist) {
			return "", fmt.Errorf("config file %s not found", cfgFile)
		}
	}
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return "", fmt.Errorf("cannot determine the whisper model: %w", err)
	}
	return transcribe.SettingsFrom(cfg.Transcription).Model, nil
}

func printDepsStatus(w io.Writer, st transcribe.Status) {
	line := func(name string, ok bool, okText, missingText, path string) {
		state := missingText
		if ok {
			state = okText
		}
		if path != "" {
			state += "  " + path
		}
		_, _ = fmt.Fprintf(w, "  %-12s %s\n", name, state)
	}
	_, _ = fmt.Fprintln(w, "Transcription")
	line("whisper-cli", st.Whisper.Installed, "installed", "missing", st.Whisper.Path)
	line("model", st.Model.Downloaded, modelState(st.Model, "downloaded"), modelState(st.Model, "missing"), st.Model.Path)
	line("ffmpeg", st.FFmpeg.Installed, "installed", "missing", st.FFmpeg.Path)
	if !st.Ready() {
		_, _ = fmt.Fprintln(w, "Run `aviary deps install` to install what is missing.")
	}
}

// modelState describes the model for the status line. A model configured as
// a path is printed once, as the resolved path after the state, rather than
// also in place of the model name.
func modelState(m transcribe.Model, state string) string {
	switch {
	case !m.Downloaded && m.Problem != "":
		state = "unusable (" + m.Problem + ")"
	case m.IsPath() && state == "downloaded":
		state = "found"
	}
	if m.IsPath() {
		return state
	}
	return m.Name + " " + state
}
