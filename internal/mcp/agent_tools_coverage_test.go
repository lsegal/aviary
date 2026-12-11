package mcp

import (
	"context"
	"errors"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/agent"
	"github.com/lsegal/aviary/internal/config"
)

type failingListClient struct {
	listErr error
	closed  bool
}

func (c *failingListClient) ListTools(context.Context) ([]ToolInfo, error) {
	return nil, c.listErr
}

func (c *failingListClient) CallTool(context.Context, string, any) (*sdkmcp.CallToolResult, error) {
	return nil, errors.New("not implemented")
}

func (c *failingListClient) CallToolText(context.Context, string, any) (string, error) {
	return "", errors.New("not implemented")
}

func (c *failingListClient) Close() error {
	c.closed = true
	return nil
}

func setAgentToolDeps(t *testing.T, agents ...config.AgentConfig) {
	t.Helper()
	old := GetDeps()
	t.Cleanup(func() { SetDeps(old) })
	mgr := agent.NewManager(nil)
	mgr.Reconcile(&config.Config{Agents: agents})
	SetDeps(&Deps{Agents: mgr})
}

func TestAgentToolClient_ListToolsPropagatesClientError(t *testing.T) {
	wantErr := errors.New("list failed")
	base := &failingListClient{listErr: wantErr}
	c := &agentToolClient{client: base}

	tools, err := c.ListTools(context.Background())
	assert.ErrorIs(t, err, wantErr)
	assert.Nil(t, tools)

	assert.NoError(t, c.Close())
	assert.True(t, base.closed)
}

func TestScriptToolClient_NilBase(t *testing.T) {
	c := &scriptToolClient{ctx: context.Background()}

	out, err := c.CallToolText(context.Background(), "ping", nil)
	assert.EqualError(t, err, "tool client not initialized")
	assert.Empty(t, out)
	assert.NoError(t, c.Close())
}

func TestNewScriptToolClient_CanceledContextFails(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	c, err := newScriptToolClient(ctx)
	assert.Error(t, err)
	assert.Nil(t, c)
}

func TestRunnerForAgentContext(t *testing.T) {
	old := GetDeps()
	t.Cleanup(func() { SetDeps(old) })

	ctx := agent.WithSessionAgentID(context.Background(), "bot")

	SetDeps(nil)
	assert.Nil(t, runnerForAgentContext(ctx), "nil deps")

	SetDeps(&Deps{})
	assert.Nil(t, runnerForAgentContext(ctx), "nil agent manager")

	setAgentToolDeps(t, config.AgentConfig{Name: "bot", Model: config.Models("test/x")})
	assert.Nil(t, runnerForAgentContext(context.Background()), "no agent in context")
	assert.Nil(t, runnerForAgentContext(agent.WithSessionAgentID(context.Background(), "ghost")), "unknown agent")

	runner := runnerForAgentContext(ctx)
	require.NotNil(t, runner)
	assert.Equal(t, "bot", runner.Config().Name)
}

func TestAgentHasExecConfig(t *testing.T) {
	setAgentToolDeps(t,
		config.AgentConfig{Name: "plain", Model: config.Models("test/x")},
		config.AgentConfig{Name: "empty", Model: config.Models("test/x"), Permissions: &config.PermissionsConfig{
			Exec: &config.ExecPermissionsConfig{},
		}},
		config.AgentConfig{Name: "exec", Model: config.Models("test/x"), Permissions: &config.PermissionsConfig{
			Exec: &config.ExecPermissionsConfig{AllowedCommands: []string{"git *"}},
		}},
	)

	tests := []struct {
		agentID string
		want    bool
	}{
		{"", false},
		{"ghost", false},
		{"plain", false},
		{"empty", false},
		{"exec", true},
	}
	for _, tt := range tests {
		t.Run(tt.agentID, func(t *testing.T) {
			ctx := context.Background()
			if tt.agentID != "" {
				ctx = agent.WithSessionAgentID(ctx, tt.agentID)
			}
			assert.Equal(t, tt.want, agentHasExecConfig(ctx))
		})
	}
}
