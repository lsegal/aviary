// Agents a settings save renames, so config_save moves their data (#3619).

/** An agent a save renames, from the name it was saved with. */
export interface AgentRename {
	from: string;
	to: string;
}

interface Named {
	name: string;
}

/**
 * The agents next renames from saved. The form keeps saved agents in their
 * saved order and only appends new ones, so the agent at each saved index is
 * the same one: a different name there is a rename, as long as the old name
 * is gone from next and the new one was not already saved.
 */
export function agentRenames(
	saved: readonly Named[],
	next: readonly Named[],
): AgentRename[] {
	const savedNames = new Set(saved.map((a) => a.name));
	const nextNames = new Set(next.map((a) => a.name));
	const out: AgentRename[] = [];
	saved.forEach((was, i) => {
		const to = next[i]?.name ?? "";
		const from = was.name;
		if (!from || !to || from === to) return;
		if (nextNames.has(from) || savedNames.has(to)) return;
		out.push({ from, to });
	});
	return out;
}
