import type { MCPClient } from "./mcpClient";

// What a real server has loaded from aviary.yaml and holds in its credential
// store, read through its MCP tools, for specs that check what the page
// wrote.

/** A provider under models.providers. */
export interface ProviderConfig {
	auth?: string;
	base_uri?: string;
}

/** An agent in aviary.yaml. Specs add the fields they read, such as tasks. */
export interface AgentConfig {
	name: string;
	model?: string;
}

/** The parts of config_get's answer the specs read. */
interface Config {
	models?: { providers?: Record<string, ProviderConfig> | null } | null;
	agents?: AgentConfig[] | null;
}

/** The config as the server loads it from aviary.yaml, through config_get. */
async function config(mcp: MCPClient): Promise<Config> {
	return JSON.parse(await mcp.callTool("config_get")) as Config;
}

/** models.providers as the server loads it from aviary.yaml. */
export async function providers(
	mcp: MCPClient,
): Promise<Record<string, ProviderConfig>> {
	return (await config(mcp)).models?.providers ?? {};
}

/**
 * The agents configured in aviary.yaml, as the server loads them. A spec
 * that reads more of an agent, such as its channels, names them in A.
 */
export async function agents<A extends AgentConfig = AgentConfig>(
	mcp: MCPClient,
): Promise<A[]> {
	return ((await config(mcp)).agents ?? []) as A[];
}

/** The credential names the server's store holds, through auth_list. */
export async function credentials(mcp: MCPClient): Promise<string[]> {
	return (JSON.parse(await mcp.callTool("auth_list")) as string[] | null) ?? [];
}
