// The user's order of the items inside each sidebar section (#2102): an
// agent's Code Loop projects, channels, scheduled tasks and chats. The
// section's default order (config order, recency) still decides where an
// item the saved order lacks goes, so a new item takes its default place
// without disturbing the rest, and a deleted one drops out.

import { mergeOrder } from "./navPrefs";

/** The sidebar sections whose items the user can reorder. */
export type SidebarSectionKind = "projects" | "channels" | "tasks" | "chats";

/** Per section, the item keys in the user's order. */
export type SidebarOrder = Record<string, string[]>;

/** The key of an agent's section in the saved order. */
export function sidebarSection(
	kind: SidebarSectionKind,
	agent: string,
): string {
	return `${kind}:${agent}`;
}

/** value as a saved order, keeping only lists of string keys. */
export function normalizeSidebarOrder(value: unknown): SidebarOrder {
	const out: SidebarOrder = {};
	if (!value || typeof value !== "object" || Array.isArray(value)) return out;
	for (const [section, keys] of Object.entries(value)) {
		if (!Array.isArray(keys)) continue;
		const kept = keys.filter((k): k is string => typeof k === "string" && !!k);
		if (kept.length) out[section] = kept;
	}
	return out;
}

/** items, given in their default order, in the saved order. */
export function arrangeByOrder<T>(
	items: readonly T[],
	key: (item: T) => string,
	saved?: string[],
): T[] {
	if (!saved?.length) return [...items];
	const byKey = new Map(items.map((item) => [key(item), item]));
	return mergeOrder([...byKey.keys()], saved).map((k) => byKey.get(k) as T);
}
