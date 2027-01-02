import type { MCPClient } from "./mcpClient";

// What a real server has loaded from aviary.yaml and holds in its credential
// store, read through its MCP tools, for specs that check what the page
// wrote.

/** A provider under models.providers. */
export interface ProviderConfig {
	auth?: string;
	base_uri?: string;
}

/** A project under an agent's projects: list. */
export interface ProjectConfig {
	target: string;
	concurrency?: number;
	reserve?: number;
	finished_ttl?: string;
}

/** An agent in aviary.yaml. Specs add the fields they read, such as tasks. */
export interface AgentConfig {
	name: string;
	model?: string;
	projects?: ProjectConfig[];
}

/**
 * aviary.yaml's top-level settings sections the specs read. Fields hold only
 * what the file sets, or the server's defaults where it fills them in.
 */
export interface Settings {
	server?: { port?: number };
	scheduler?: { concurrency?: number | string };
	browser?: { cdp_port?: number; headless?: boolean };
	projects?: { concurrency?: number };
}

/** The parts of config_get's answer the specs read. */
interface Config extends Settings {
	models?: { providers?: Record<string, ProviderConfig> | null } | null;
	agents?: AgentConfig[] | null;
}

/** The config as the server loads it from aviary.yaml, through config_get. */
async function config(mcp: MCPClient): Promise<Config> {
	return mcp.callJSON<Config>("config_get");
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

/**
 * The agent called name in aviary.yaml, as the server loads it, or undefined
 * when none is configured. A spec that reads more of it names those fields in
 * A.
 */
export async function agent<A extends AgentConfig = AgentConfig>(
	mcp: MCPClient,
	name: string,
): Promise<A | undefined> {
	return (await agents<A>(mcp)).find((a) => a.name === name);
}

/** The top-level settings sections in aviary.yaml, as the server loads them. */
export async function settings(mcp: MCPClient): Promise<Settings> {
	return config(mcp);
}

/**
 * name's projects, keyed by target in list order, as the server loads them
 * from aviary.yaml.
 */
export async function projects(
	mcp: MCPClient,
	name: string,
): Promise<Record<string, ProjectConfig>> {
	return Object.fromEntries(
		((await agent(mcp, name))?.projects ?? []).map(
			(p) => [p.target, p] as const,
		),
	);
}

/** The credential names the server's store holds, through auth_list. */
export async function credentials(mcp: MCPClient): Promise<string[]> {
	return (await mcp.callJSON<string[] | null>("auth_list")) ?? [];
}

/** A problem config_validate reports. */
export interface ValidationIssue {
	level: string;
	field: string;
	message: string;
}

/** What config_validate reports now. */
export async function validationIssues(
	mcp: MCPClient,
): Promise<ValidationIssue[]> {
	return (
		(await mcp.callJSON<ValidationIssue[] | null>("config_validate")) ?? []
	);
}
