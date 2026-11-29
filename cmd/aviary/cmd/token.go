package cmd

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/lsegal/aviary/internal/server"
)

var tokenNewFlag bool

var tokenCmd = &cobra.Command{
	Use:   "token",
	Short: "Show or regenerate the Aviary server token",
	Long: `Show the current Aviary authentication token, or generate a new one.

The token is used to authenticate with the Aviary web UI and API.
Run with --new to replace the existing token with a freshly generated one.
A running server switches to the new token at once without a restart: the
old token stops working, and web UI sessions must sign in again.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		out := cmd.OutOrStdout()
		if tokenNewFlag {
			tok, err := server.GenerateToken()
			if err != nil {
				return fmt.Errorf("generating token: %w", err)
			}
			_, _ = fmt.Fprintln(out, "New token generated:")
			_, _ = fmt.Fprintln(out, tok)
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "A running server now accepts only this token; sign in to the web UI again.")
			return nil
		}

		tok, err := server.LoadToken()
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(out, tok)
		return nil
	},
}

func init() {
	tokenCmd.Flags().BoolVar(&tokenNewFlag, "new", false, "Generate and store a new token")
	rootCmd.AddCommand(tokenCmd)
}
