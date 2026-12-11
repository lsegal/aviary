package mcp

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
)

func TestAgentToolPermitted(t *testing.T) {
	setAgentToolDeps(t,
		config.AgentConfig{Name: "plain", Model: config.Models("test/x")},
		config.AgentConfig{Name: "full", Model: config.Models("test/x"), Permissions: &config.PermissionsConfig{
			Preset: config.PermissionsPresetFull,
		}},
		config.AgentConfig{Name: "allowlist", Model: config.Models("test/x"), Permissions: &config.PermissionsConfig{
			Preset: config.PermissionsPresetFull,
			Tools:  []string{"session_list"},
		}},
		config.AgentConfig{Name: "emptylist", Model: config.Models("test/x"), Permissions: &config.PermissionsConfig{
			Preset: config.PermissionsPresetFull,
			Tools:  []string{},
		}},
		config.AgentConfig{Name: "disabled", Model: config.Models("test/x"), Permissions: &config.PermissionsConfig{
			Preset:        config.PermissionsPresetFull,
			DisabledTools: []string{"session_list"},
		}},
		config.AgentConfig{Name: "minimal", Model: config.Models("test/x"), Permissions: &config.PermissionsConfig{
			Preset: config.PermissionsPresetMinimal,
		}},
		config.AgentConfig{Name: "exec", Model: config.Models("test/x"), Permissions: &config.PermissionsConfig{
			Preset: config.PermissionsPresetFull,
			Exec:   &config.ExecPermissionsConfig{AllowedCommands: []string{"go *"}},
		}},
	)

	tests := []struct {
		name    string
		agentID string
		script  bool
		tool    string
		wantErr string
	}{
		{name: "no agent in context", tool: "exec"},
		{name: "unknown agent", agentID: "ghost", tool: "exec"},
		{name: "project script exec bypasses preset", agentID: "minimal", script: true, tool: "exec"},
		{name: "no-reply tool always permitted", agentID: "allowlist", tool: TaskNoReplyTool},
		{name: "standard preset allows tool", agentID: "plain", tool: "session_list"},
		{name: "standard preset denies file tool", agentID: "plain", tool: "file_read", wantErr: `tool "file_read" is not enabled for this agent`},
		{name: "minimal preset denies agent tool", agentID: "minimal", tool: "agent_list", wantErr: `tool "agent_list" is not enabled for this agent`},
		{name: "exec without exec config denied", agentID: "full", tool: "exec", wantErr: `tool "exec" is not enabled for this agent`},
		{name: "exec with exec config allowed", agentID: "exec", tool: "exec"},
		{name: "allow list permits listed tool", agentID: "allowlist", tool: "session_list"},
		{name: "allow list denies unlisted tool", agentID: "allowlist", tool: "agent_list", wantErr: `tool "agent_list" is not enabled for this agent`},
		{name: "empty allow list permits any preset tool", agentID: "emptylist", tool: "agent_list"},
		{name: "disabled tool denied", agentID: "disabled", tool: "session_list", wantErr: `tool "session_list" is disabled for this agent`},
		{name: "tool not disabled permitted", agentID: "disabled", tool: "agent_list"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			if tt.agentID != "" {
				ctx = agent.WithSessionAgentID(ctx, tt.agentID)
			}
			if tt.script {
				ctx = agent.WithProjectTaskScript(ctx)
			}
			err := agentToolPermitted(ctx, tt.tool)
			if tt.wantErr == "" {
				assert.NoError(t, err)
				return
			}
			require.Error(t, err)
			assert.EqualError(t, err, tt.wantErr)
		})
	}
}
