package cliagent

import (
	"strconv"

	"github.com/lsegal/aviary/internal/clidefs"
)

// HeadlessMCP is how a CLI run outside a chat, such as a Code Loop job, is
// handed Aviary's MCP server at url alongside its own: the arguments to add
// to its command line and the environment carrying token. claude and codex
// take their native flags, and any other definition its mcp block. ok is
// false for a CLI that cannot be handed the server, which then runs without
// it. cleanup removes any files written for the run.
//
// Unlike a chat, the run keeps the CLI's own tools and MCP servers: nothing
// here restricts them.
func HeadlessMCP(definition clidefs.Definition, url, token string) (args, env []string, cleanup func(), ok bool, err error) {
	cleanup = func() { // nothing to clean up yet
	}
	if url == "" || token == "" {
		return nil, nil, cleanup, false, nil
	}
	env = []string{mcpTokenEnv + "=" + token, mcpAuthEnv + "=Bearer " + token}
	switch Backend(definition.Name) {
	case Claude:
		args = []string{
			"--mcp-config", claudeMCPConfig(Options{MCPURL: url}),
			// The server only serves the tools the job was scoped to, so its
			// calls never wait on an approval prompt.
			"--allowedTools", "mcp__" + MCPServerName,
		}
		return args, env, cleanup, true, nil
	case Codex:
		prefix := "mcp_servers." + MCPServerName + "."
		args = []string{
			"-c", prefix + "url=" + tomlString(url),
			"-c", prefix + "bearer_token_env_var=" + tomlString(mcpTokenEnv),
			"-c", prefix + "default_tools_approval_mode=" + tomlString("approve"),
			"-c", prefix + "tool_timeout_sec=" + strconv.Itoa(int(MCPToolTimeout.Seconds())),
		}
		return args, env, cleanup, true, nil
	}
	if !definition.TakesMCP() {
		return nil, nil, cleanup, false, nil
	}
	var cleanups []func()
	cleanup = func() {
		for _, remove := range cleanups {
			remove()
		}
	}
	mcpArgs, mcpEnv, err := definitionMCPWiring(definition, url, &cleanups)
	if err != nil {
		cleanup()
		return nil, nil, func() { // cleanup already ran above
		}, false, err
	}
	return mcpArgs, append(env, mcpEnv...), cleanup, true, nil
}
