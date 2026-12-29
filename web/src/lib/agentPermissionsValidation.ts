// Validation for an agent's Permissions form. The config treats an empty
// tools list as "no restriction", so a restriction with nothing selected
// cannot be saved: it would silently give the agent every tool (#3597).

import type { AgentPermissions } from "../stores/settings";

// toolRestrictionError returns a message when Restrict tools is on but no
// tool is selected.
export function toolRestrictionError(
	permissions: Pick<AgentPermissions, "tools"> | undefined,
): string | null {
	const tools = permissions?.tools;
	if (!Array.isArray(tools) || tools.some(Boolean)) return null;
	return "Select at least one tool, or uncheck Restrict tools. To block more tools, switch the preset to Minimal.";
}

// firstAgentPermissionsError returns the first error among the agents,
// prefixed with the agent it belongs to, or null.
export function firstAgentPermissionsError(
	agents: Array<{ name?: string; permissions?: AgentPermissions }>,
): string | null {
	for (const agent of agents) {
		const err = toolRestrictionError(agent.permissions);
		if (err) return `${agent.name || "Agent"} / Restrict tools: ${err}`;
	}
	return null;
}
