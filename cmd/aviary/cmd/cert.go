package cmd

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/server"
)

var (
	certRegenerateFlag bool
	certJSONFlag       bool
)

var certCmd = &cobra.Command{
	Use:   "cert",
	Short: "Show or regenerate the server's TLS certificate",
	Long: `Print the paths of the TLS certificate and key the Aviary server serves with.

Without server.tls.cert and server.tls.key configured, this is a self-signed
cert covering localhost, 127.0.0.1, ::1, the hostname, the current LAN IPv4
addresses, and server.tls.sans. It is generated when missing and regenerated
when it no longer covers those names, such as after the LAN address changes.
Run with --regenerate to replace it with a fresh one. Restart the server to
serve a regenerated cert. --regenerate fails when a custom cert is configured,
since only the self-signed cert can be regenerated.

Setting only one of the cert and key, in YAML or with the
AVIARY_CONFIG_SERVER_TLS_CERT and AVIARY_CONFIG_SERVER_TLS_KEY overrides, is
an error.`,
	RunE: func(_ *cobra.Command, _ []string) error {
		cfg, err := config.Load(cfgFile)
		if err != nil {
			return fmt.Errorf("loading config: %w", err)
		}
		var errs []string
		for _, issue := range config.ServerTLSIssues(cfg.Server) {
			if issue.Level == config.LevelError {
				errs = append(errs, issue.Field+": "+issue.Message)
				continue
			}
			_, _ = fmt.Fprintf(rootCmd.ErrOrStderr(), "[%s] %s: %s\n", issue.Level, issue.Field, issue.Message)
		}
		if len(errs) > 0 {
			return fmt.Errorf("invalid TLS configuration: %s", strings.Join(errs, "; "))
		}
		tlsCfg := config.EffectiveServerTLS(cfg.Server)
		if certRegenerateFlag && tlsCfg.Cert != "" && tlsCfg.Key != "" {
			return fmt.Errorf("--regenerate only replaces the self-signed cert, but a custom cert is configured (%s); renew that cert with the tool that issued it, or unset server.tls.cert and server.tls.key to use a self-signed cert", tlsCfg.Cert)
		}
		certFile, keyFile, err := server.TLSFiles(tlsCfg, certRegenerateFlag)
		if err != nil {
			return fmt.Errorf("loading TLS cert: %w", err)
		}
		if certJSONFlag {
			return json.NewEncoder(rootCmd.OutOrStdout()).Encode(map[string]string{"cert": certFile, "key": keyFile, "server_url": config.ServerURL(cfg.Server)})
		}
		_, _ = fmt.Fprintf(rootCmd.OutOrStdout(), "cert: %s\nkey:  %s\n", certFile, keyFile)
		return nil
	},
}

func init() {
	certCmd.Flags().BoolVar(&certRegenerateFlag, "regenerate", false, "Replace the self-signed cert with a freshly generated one")
	certCmd.Flags().BoolVar(&certJSONFlag, "json", false, "Print the paths as JSON")
	rootCmd.AddCommand(certCmd)
}
