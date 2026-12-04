package cmd

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// runCLIHook runs `aviary cli-hook` with input on stdin and returns stdout.
func runCLIHook(t *testing.T, input string) string {
	t.Helper()
	t.Cleanup(func() { rootCmd.SetIn(nil) })
	rootCmd.SetIn(strings.NewReader(input))
	stdout, stderr, err := runRoot(t, "cli-hook")
	require.NoError(t, err, stderr)
	assert.Empty(t, stderr)
	return stdout
}

func hookCall(command string) string {
	data, _ := json.Marshal(map[string]any{
		"hook_event_name": "PreToolUse",
		"tool_name":       "Bash",
		"tool_input":      map[string]string{"command": command},
	})
	return string(data)
}

// The cli-hook command passes an allowed shell command through silently
// and writes a deny decision for one the agent's rules refuse, reading the
// rules from AVIARY_COMMAND_HOOK.
func TestCLIHookCommand(t *testing.T) {
	t.Setenv("AVIARY_COMMAND_HOOK", `{"agent":"helper","rules":["gh *","!gh auth *"]}`)

	assert.Empty(t, runCLIHook(t, hookCall("gh pr list")))

	var decision struct {
		Output struct {
			Event    string `json:"hookEventName"`
			Decision string `json:"permissionDecision"`
			Reason   string `json:"permissionDecisionReason"`
		} `json:"hookSpecificOutput"`
	}
	require.NoError(t, json.Unmarshal([]byte(runCLIHook(t, hookCall("gh auth token"))), &decision))
	assert.Equal(t, "PreToolUse", decision.Output.Event)
	assert.Equal(t, "deny", decision.Output.Decision)
	assert.Equal(t, `Refused by Aviary: rule "!gh auth *" in agent "helper"'s Allowed Exec Commands denies this command: gh auth token`, decision.Output.Reason)
}

// Without a hook configuration the command refuses rather than allowing.
func TestCLIHookCommandWithoutConfigRefuses(t *testing.T) {
	t.Setenv("AVIARY_COMMAND_HOOK", "")

	out := runCLIHook(t, hookCall("echo hi"))

	assert.Contains(t, out, `"permissionDecision":"deny"`)
	assert.Contains(t, out, "the AVIARY_COMMAND_HOOK hook configuration is unreadable")
}

// cli-hook takes no arguments.
func TestCLIHookCommandRejectsArgs(t *testing.T) {
	_, _, err := runRoot(t, "cli-hook", "extra")
	require.ErrorContains(t, err, `unknown command "extra" for "aviary cli-hook"`)
}
