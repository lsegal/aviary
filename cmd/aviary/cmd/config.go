package cmd

import (
	"fmt"
	"os"
	"strings"

	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/lsegal/aviary/internal/config"
)

var configCmd = &cobra.Command{
	Use:   "config <key> [value]",
	Short: "Get or set a configuration value",
	Long: `Get or set individual configuration values using dot-separated keys (git-style).

Get a value:
  aviary config browser.profile_directory
  aviary config server.port

Set a value:
  aviary config browser.profile_directory Aviary
  aviary config browser.binary /usr/bin/chromium
  aviary config browser.cdp_port 9333
  aviary config browser.reuse_tabs false
  aviary config server.port 8080
  aviary config models.defaults.model anthropic/claude-sonnet-5-5
  aviary config scheduler.concurrency 4

Unset a value so its default applies:
  aviary config server.port null

Keys must be part of the config schema; unknown keys are rejected.

A set is validated before it is saved: when the new value causes a
configuration error, such as an out-of-range port or an unknown model
provider, the errors are printed, aviary.yaml is left unchanged and the
command exits non-zero. Credentials are not checked.`,
	Args: cobra.RangeArgs(1, 2),
	RunE: runConfigGetSet,
}

var configConvertTaskToScriptCmd = newAgentToolCmd(agentToolSpec{
	use:   "convert-task-to-script [agent] <task>",
	short: "Precompile a prompt task, keeping its prompt to fall back to",
	long: `Turn precompile on for a prompt task, project task or prompt workflow and
compile a fresh Lua script beside its prompt in the background, discarding any
existing script. The task keeps its type and prompt: runs execute the script
and fall back to the model if it fails. YAML-defined tasks stay in aviary.yaml
and file-based tasks stay in their .md file. The agent may be omitted when only
one agent exists.

Example:
  aviary config convert-task-to-script myagent weather-check`,
	args:     cobra.RangeArgs(1, 2),
	tool:     "config_task_convert_to_script",
	agentKey: "agent",
	restKeys: []string{"task"},
})

var configMoveTaskToFileCmd = newAgentToolCmd(agentToolSpec{
	use:   "move-task-to-file [agent] <task>",
	short: "Move a task from aviary.yaml to a markdown file in the agent's tasks/ directory",
	long: `Move a scheduled task that is currently defined inline in aviary.yaml to a
markdown file inside the agent's tasks/ directory. The task is removed from
aviary.yaml, keeping the file's other entries and comments, and written as
<task-name>.md. When that file already exists, for example because another
task's name produces the same filename, it is written as <task-name>-2.md (and
so on) instead; an existing file is never overwritten. The agent may be
omitted when only one agent exists.

Example:
  aviary config move-task-to-file myagent daily-report`,
	args:     cobra.RangeArgs(1, 2),
	tool:     "config_task_move_to_file",
	agentKey: "agent",
	restKeys: []string{"task"},
})

func init() {
	configCmd.AddCommand(configConvertTaskToScriptCmd, configMoveTaskToFileCmd)
	rootCmd.AddCommand(configCmd)
}

func runConfigGetSet(_ *cobra.Command, args []string) error {
	key := args[0]
	cfg, err := config.Load(cfgFile)
	if err != nil {
		return err
	}

	if len(args) == 1 {
		val, err := configGetKey(cfg, key)
		if err != nil {
			return err
		}
		fmt.Println(val)
		return nil
	}

	before := config.Validate(cfg, nil)
	if err := configSetKey(cfg, key, args[1]); err != nil {
		return err
	}
	if err := checkConfigSet(before, config.Validate(cfg, nil)); err != nil {
		return err
	}
	return config.SaveKey(cfgFile, cfg, strings.Split(key, "."))
}

// checkConfigSet prints the validation issues a set introduced to stderr and
// returns an error when any of them is an error, so a bad value never reaches
// aviary.yaml where `aviary serve` would refuse to start. Errors the file
// already had do not block the set, so they can be fixed one key at a time.
// Credentials are not checked: they live in the auth store and may be added
// after the config.
func checkConfigSet(before, after []config.Issue) error {
	existing := make(map[config.Issue]bool, len(before))
	for _, issue := range before {
		existing[issue] = true
	}
	nerrs := 0
	for _, issue := range after {
		if existing[issue] {
			continue
		}
		fmt.Fprintf(os.Stderr, "[%s] %s: %s\n", issue.Level, issue.Field, issue.Message)
		if issue.Level == config.LevelError {
			nerrs++
		}
	}
	if nerrs > 0 {
		return fmt.Errorf("config not saved: the new value causes %d configuration error(s)", nerrs)
	}
	return nil
}

// configGetKey reads a dot-separated key from cfg (using YAML field names).
func configGetKey(cfg *config.Config, key string) (string, error) {
	m, err := configToMap(cfg)
	if err != nil {
		return "", err
	}
	val, err := getInMap(m, strings.Split(key, "."))
	if err != nil {
		return "", fmt.Errorf("config key %q: %w", key, err)
	}
	if val == nil {
		return "", nil
	}
	return fmt.Sprintf("%v", val), nil
}

// configSetKey writes value at the dot-separated key in cfg (using YAML field
// names). A key that is not part of the config schema is rejected, and a null
// or empty value resets the field to its default by leaving it unset.
func configSetKey(cfg *config.Config, key, value string) error {
	m, err := configToMap(cfg)
	if err != nil {
		return err
	}
	if err := setInMap(m, strings.Split(key, "."), value); err != nil {
		return fmt.Errorf("config key %q: %w", key, err)
	}
	return mapToConfig(m, cfg)
}

// unknownConfigKeyError reports the first key in data that matches no config
// field, with the closest known field as a hint when there is one.
func unknownConfigKeyError(data []byte) error {
	issues := config.UnknownFields(data)
	if len(issues) == 0 {
		return nil
	}
	issue := issues[0]
	hint := strings.TrimSpace(strings.TrimPrefix(issue.Message, "unknown field"))
	if hint != "" {
		return fmt.Errorf("unknown config key %q %s", issue.Field, hint)
	}
	return fmt.Errorf("unknown config key %q", issue.Field)
}

// yamlMarshal is yaml.Marshal, swappable in tests to exercise marshal failures.
var yamlMarshal = yaml.Marshal

// configToMap marshals cfg through YAML to produce a map keyed by YAML field names.
func configToMap(cfg *config.Config) (map[string]any, error) {
	data, err := yamlMarshal(cfg)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	return m, yaml.Unmarshal(data, &m)
}

// mapToConfig round-trips a map back into cfg via YAML marshal/unmarshal.
// It decodes into a fresh Config so a null leaf leaves its field at the zero
// value (unset, so the runtime default applies) instead of keeping the old
// value, and it rejects keys that are not part of the config schema.
func mapToConfig(m map[string]any, cfg *config.Config) error {
	data, err := yamlMarshal(m)
	if err != nil {
		return err
	}
	if err := unknownConfigKeyError(data); err != nil {
		return err
	}
	var fresh config.Config
	if err := yaml.Unmarshal(data, &fresh); err != nil {
		return err
	}
	*cfg = fresh
	return nil
}

// getInMap navigates parts into m, returning the leaf value.
func getInMap(m map[string]any, parts []string) (any, error) {
	val, ok := m[parts[0]]
	if !ok {
		return nil, fmt.Errorf("not found")
	}
	if len(parts) == 1 {
		return val, nil
	}
	sub, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("cannot traverse into %T at %q", val, parts[0])
	}
	return getInMap(sub, parts[1:])
}

// setInMap navigates parts into m and sets the leaf to value, decoding the
// scalar using YAML semantics so booleans, numbers, nulls, and collections
// round-trip as typed config values.
func setInMap(m map[string]any, parts []string, value string) error {
	p := parts[0]
	if len(parts) == 1 {
		var decoded any
		if err := yaml.Unmarshal([]byte(value), &decoded); err != nil {
			return fmt.Errorf("invalid config value %q: %w", value, err)
		}
		m[p] = decoded
		return nil
	}
	sub := m[p]
	subMap, ok := sub.(map[string]any)
	if !ok {
		subMap = map[string]any{}
		m[p] = subMap
	}
	return setInMap(subMap, parts[1:], value)
}
