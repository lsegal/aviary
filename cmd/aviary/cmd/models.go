package cmd

import (
	"context"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/lsegal/aviary/internal/auth"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/llm"
	"github.com/lsegal/aviary/internal/models"
)

var modelsProvider string

// dynamicModelsContext bounds a dynamic provider's model listing request.
var dynamicModelsContext = defaultDynamicModelsContext

func defaultDynamicModelsContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 5*time.Second)
}

var modelsCmd = &cobra.Command{
	Use:   "models",
	Short: "Inspect supported provider/model pairs",
	RunE: func(cmd *cobra.Command, _ []string) error {
		return runModelsList(cmd.OutOrStdout(), modelsProvider)
	},
}

var modelsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List all supported provider/model pairs",
	RunE: func(cmd *cobra.Command, _ []string) error {
		return runModelsList(cmd.OutOrStdout(), modelsProvider)
	},
}

var modelsUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Download the latest model catalog from aviary.bot",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, _ []string) error {
		return runModelsUpdate(cmd.Context(), cmd.OutOrStdout())
	},
}

func init() {
	modelsCmd.Flags().StringVar(&modelsProvider, "provider", "", "filter to a provider name")
	modelsListCmd.Flags().StringVar(&modelsProvider, "provider", "", "filter to a provider name")
	modelsCmd.AddCommand(modelsListCmd)
	modelsCmd.AddCommand(modelsUpdateCmd)
	modelsCmd.AddCommand(newProjectToolCommand(projectToolCommand{
		path:  []string{"clis"},
		tool:  "provider_cli_list",
		short: "Check every provider reached through a CLI: installed, version, sign-in, quota and models",
	}))
	rootCmd.AddCommand(modelsCmd)
}

// runModelsUpdate downloads the latest catalog into the cache and reports
// whether it changed. A failure leaves the cache untouched.
func runModelsUpdate(ctx context.Context, w io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}
	url := catalogURL
	if url == "" {
		url = models.CatalogURL
	}
	path := catalogCachePath()
	result, err := models.UpdateCatalog(ctx, nil, url, path)
	if err != nil {
		return fmt.Errorf("model catalog update failed: %w", err)
	}
	count := len(models.Entries())
	switch result {
	case models.AlreadyCurrent:
		_, err = fmt.Fprintf(w, "Model catalog already current (%d models) at %s\n", count, path)
	default:
		_, err = fmt.Fprintf(w, "Model catalog updated (%d models) at %s\n", count, path)
	}
	return err
}

func runModelsList(w io.Writer, provider string) error {
	provider = strings.TrimSpace(provider)
	dynamic := provider == "vllm" || provider == "ollama"
	if provider != "" && !dynamic && !models.HasProvider(provider) {
		supported := append(models.Providers(), "vllm", "ollama")
		return fmt.Errorf("unknown provider %q; supported providers: %s", provider, strings.Join(supported, ", "))
	}

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "MODEL\tINPUT\tOUTPUT\tTYPE"); err != nil {
		return err
	}
	if !dynamic {
		if err := writeCatalogModels(tw, provider); err != nil {
			return err
		}
	}
	dynamicProviders := []string{}
	switch {
	case provider == "":
		dynamicProviders = []string{"vllm", "ollama"}
	case dynamic:
		dynamicProviders = []string{provider}
	}
	for _, dynamicProvider := range dynamicProviders {
		if err := writeDynamicModels(tw, dynamicProvider, provider != ""); err != nil {
			return err
		}
	}
	return tw.Flush()
}

// writeCatalogModels writes a row per built-in catalog model of provider, or
// of every provider when it is empty.
func writeCatalogModels(w io.Writer, provider string) error {
	for _, model := range models.EntriesByProvider(provider) {
		modelType := "text only"
		if model.SupportsImageInput {
			modelType = ""
		}
		if _, err := fmt.Fprintf(
			w,
			"%s\t%s\t%s\t%s\n",
			model.ID,
			formatTokenCount(model.InputTokens),
			formatTokenCount(model.OutputTokens),
			modelType,
		); err != nil {
			return err
		}
	}
	return nil
}

// writeDynamicModels writes a row per model a vLLM or Ollama endpoint lists.
func writeDynamicModels(w io.Writer, provider string, allowDefault bool) error {
	dynamicModels, err := listDynamicModels(provider, allowDefault)
	if err != nil {
		return err
	}
	for _, modelID := range dynamicModels {
		if _, err := fmt.Fprintf(w, "%s\t-\t-\t\n", modelID); err != nil {
			return err
		}
	}
	return nil
}

func listDynamicModels(provider string, allowDefault bool) ([]string, error) {
	if provider != "vllm" && provider != "ollama" {
		return nil, nil
	}
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return nil, err
	}
	pc, ok := cfg.Models.Providers[provider]
	if !ok && !allowDefault {
		return nil, nil
	}
	st := authStore()
	resolveAuth := func(ref string) (string, error) {
		return auth.Resolve(st, ref)
	}
	factory := llm.NewFactory(resolveAuth).WithProviderOptionsResolver(func(name string) (llm.ProviderOptions, bool) {
		if strings.TrimSpace(name) != provider {
			return llm.ProviderOptions{}, false
		}
		return llm.ProviderOptions{Auth: pc.Auth, BaseURI: pc.BaseURI}, true
	})
	providerInst, err := factory.ForModel(provider + "/_")
	if err != nil {
		return nil, err
	}
	ctx, cancel := dynamicModelsContext()
	defer cancel()
	var names []string
	switch p := providerInst.(type) {
	case *llm.VLLMProvider:
		names, err = p.ListModels(ctx)
	case *llm.OllamaProvider:
		names, err = p.ListModels(ctx)
	default:
		return nil, fmt.Errorf("unexpected provider type for %s", provider)
	}
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		out = append(out, provider+"/"+name)
	}
	return out, nil
}

func formatTokenCount(n int) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.2fM", float64(n)/1_000_000)
	case n >= 1_000:
		if n%1_000 == 0 {
			return fmt.Sprintf("%dk", n/1_000)
		}
		return fmt.Sprintf("%.1fk", float64(n)/1_000)
	default:
		return fmt.Sprintf("%d", n)
	}
}
