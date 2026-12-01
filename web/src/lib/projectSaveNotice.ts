// The Settings page's save confirmation names the projects whose own
// settings a save changed (#2104), such as "Saved job models for
// owner/repo", so it is clear the save went to that project and not to the
// shared Code Loop settings or another project.

import type { AgentProjectsSection, ProjectEntry } from "./projectSettings";

/** The parts of a config a save notice compares. */
export interface SaveNoticeConfig {
	agents?: { name: string; projects?: AgentProjectsSection }[];
	[key: string]: unknown;
}

// Each per-project field's area, as the project settings name it.
const AREAS: [string, (key: string) => boolean][] = [
	[
		"job models",
		(k) =>
			k === "model" ||
			k === "fallbacks" ||
			/^(merge|discuss|unblock)_(model|fallbacks)$/.test(k),
	],
	["issue discovery", (k) => k === "mode"],
	["finished jobs", (k) => k === "finished_ttl"],
	["reports", (k) => k === "reports"],
];

const same = (a: unknown, b: unknown) =>
	JSON.stringify(a ?? null) === JSON.stringify(b ?? null);

function entries(cfg: SaveNoticeConfig | null | undefined) {
	const out = new Map<string, ProjectEntry>();
	for (const agent of cfg?.agents ?? [])
		for (const p of agent.projects ?? [])
			if (p.target?.trim()) out.set(p.target.trim().toLowerCase(), p);
	return out;
}

/** The areas of a project's own settings that differ between two entries. */
export function changedProjectAreas(
	before: ProjectEntry,
	after: ProjectEntry,
): string[] {
	const keys = new Set([...Object.keys(before), ...Object.keys(after)]);
	keys.delete("target");
	const areas: string[] = [];
	for (const key of keys) {
		if (same(before[key], after[key])) continue;
		const area = AREAS.find(([, match]) => match(key))?.[0] ?? "settings";
		if (!areas.includes(area)) areas.push(area);
	}
	// The named areas in the order the settings page shows them.
	const order = [...AREAS.map(([a]) => a), "settings"];
	return areas.sort((a, b) => order.indexOf(a) - order.indexOf(b));
}

/** The config without its agents' projects lists. */
function withoutProjects(cfg: SaveNoticeConfig | null | undefined) {
	return {
		...cfg,
		agents: (cfg?.agents ?? []).map(({ projects: _, ...a }) => a),
	};
}

function joinAreas(areas: string[]): string {
	if (areas.length <= 1) return areas[0] ?? "settings";
	return `${areas.slice(0, -1).join(", ")} and ${areas.at(-1)}`;
}

/**
 * The save confirmation for a save from before to after: it names each
 * already listed project whose own settings changed, and falls back to
 * "Settings saved" when no project's settings did.
 */
export function projectSaveNotice(
	before: SaveNoticeConfig | null | undefined,
	after: SaveNoticeConfig | null | undefined,
): string {
	const old = entries(before);
	const changed: { target: string; areas: string[] }[] = [];
	for (const [key, entry] of entries(after)) {
		const prev = old.get(key);
		if (!prev || same(prev, entry)) continue;
		changed.push({
			target: entry.target.trim(),
			areas: changedProjectAreas(prev, entry),
		});
	}
	if (!changed.length) return "Settings saved";
	const what =
		changed.length === 1
			? `${joinAreas(changed[0].areas)} for ${changed[0].target}`
			: `settings for ${joinAreas(changed.map((c) => c.target))}`;
	const others = !same(withoutProjects(before), withoutProjects(after));
	return others ? `Settings saved, with ${what}` : `Saved ${what}`;
}
