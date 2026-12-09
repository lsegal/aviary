// Calls to Aviary's own MCP tools are shown under their bare tool name, with
// their own icon and success color, wherever tool calls are rendered
// (#2637). Claude Code names them mcp__aviary__<tool>; Codex transcripts
// name them aviary.<tool>.

const AVIARY_TOOL_PREFIXES = ["mcp__aviary__", "aviary."];

function aviaryPrefix(name: string): string {
	return (
		AVIARY_TOOL_PREFIXES.find(
			(p) => name.startsWith(p) && name.length > p.length,
		) ?? ""
	);
}

/** Whether a tool call went to Aviary's own MCP server. */
export function isAviaryTool(name: string): boolean {
	return aviaryPrefix(name) !== "";
}

/** The name to show for a tool call: Aviary's prefix is dropped. */
export function toolDisplayName(name: string): string {
	return name.slice(aviaryPrefix(name).length);
}
