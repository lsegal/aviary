// Grouping of tool calls for display (#2720). Consecutive calls to the same
// tool show as one pill with a count, and in the compact display mode all of
// a turn's tool calls sit behind one "Thinking…" disclosure.

import { toolDisplayName } from "./aviaryTools";

/** One tool call, as the chat and job transcripts render it. */
export interface ToolCallEntry {
	key: string;
	name: string;
	args?: unknown;
	result?: string;
	error?: string;
	images?: string[];
	pending: boolean;
	/** Seconds the call has taken, once it is slow. */
	elapsed?: number;
	/** The element ID the call's row gets, for links to it. */
	anchor?: string;
}

export type ToolCallState = "running" | "failed" | "succeeded";

export function toolCallState(call: ToolCallEntry): ToolCallState {
	if (call.error) return "failed";
	return call.pending ? "running" : "succeeded";
}

/** The aggregate status of several calls: any running → running, otherwise
 * any failed → failed, otherwise succeeded. */
export interface ToolCallsStatus {
	state: ToolCallState;
	total: number;
	running: number;
	failed: number;
}

export function toolCallsStatus(calls: ToolCallEntry[]): ToolCallsStatus {
	let running = 0;
	let failed = 0;
	for (const call of calls) {
		const state = toolCallState(call);
		if (state === "running") running++;
		else if (state === "failed") failed++;
	}
	const state: ToolCallState =
		running > 0 ? "running" : failed > 0 ? "failed" : "succeeded";
	return { state, total: calls.length, running, failed };
}

/** A run of items: either one item that is not a tool call, or one or more
 * consecutive calls to the same tool. */
export type ToolRun<T> =
	| { kind: "item"; item: T }
	| { kind: "tools"; name: string; items: T[] };

/** Splits items into runs, joining consecutive calls to the same tool.
 * toolNameOf returns undefined for an item that is not a tool call, which
 * ends any run before it. */
export function toolRuns<T>(
	items: T[],
	toolNameOf: (item: T) => string | undefined,
): ToolRun<T>[] {
	const runs: ToolRun<T>[] = [];
	for (const item of items) {
		const name = toolNameOf(item);
		if (name === undefined) {
			runs.push({ kind: "item", item });
			continue;
		}
		const last = runs[runs.length - 1];
		if (last?.kind === "tools" && last.name === name) last.items.push(item);
		else runs.push({ kind: "tools", name, items: [item] });
	}
	return runs;
}

/** Groups calls into runs of consecutive calls to the same tool. */
export function groupToolCalls(calls: ToolCallEntry[]): ToolCallEntry[][] {
	return toolRuns(calls, (c) => c.name).flatMap((run) =>
		run.kind === "tools" ? [run.items] : [],
	);
}

// The words of a tool name that say what it does, checked in order.
const ACTIVITY_LABELS: [string[], string][] = [
	[["check", "checks", "job", "jobs", "run", "runs", "ci"], "Checking jobs…"],
	[
		["github", "gh", "issue", "issues", "pr", "pull", "pulls"],
		"Reading GitHub…",
	],
	[["search", "grep", "glob", "find", "query"], "Searching…"],
	[["browser", "web", "fetch", "url", "page", "navigate"], "Browsing…"],
	[["wait", "sleep", "poll"], "Waiting…"],
	[["bash", "exec", "shell", "command", "terminal"], "Running commands…"],
	[
		[
			"write",
			"edit",
			"create",
			"update",
			"patch",
			"delete",
			"set",
			"add",
			"remove",
			"save",
		],
		"Editing…",
	],
	[
		["read", "get", "list", "view", "show", "status", "open", "cat", "ls"],
		"Reading…",
	],
	[["agent", "task", "todo", "plan", "think"], "Planning…"],
];

/** A tool name's words: Web_Fetch, webFetch and web-fetch are web, fetch. */
function toolWords(name: string): Set<string> {
	return new Set(
		name
			.replace(/([a-z0-9])([A-Z])/g, "$1 $2")
			.toLowerCase()
			.split(/[^a-z0-9]+/)
			.filter(Boolean),
	);
}

/** The compact disclosure's status text for a running tool, derived from
 * its name. */
export function toolActivityLabel(name: string): string {
	const shown = toolDisplayName(name);
	const words = toolWords(shown);
	for (const [keys, label] of ACTIVITY_LABELS)
		if (keys.some((k) => words.has(k))) return label;
	return shown ? `Using ${shown}…` : "Thinking…";
}

/** A running timer's text: m:ss. */
export function formatClock(seconds: number): string {
	const s = Math.max(0, Math.floor(seconds));
	return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}`;
}

/** A finished duration's text: 42s, or 2m 5s. */
export function formatDuration(seconds: number): string {
	const s = Math.max(0, Math.round(seconds));
	if (s < 60) return `${s}s`;
	const m = Math.floor(s / 60);
	const rest = s % 60;
	return rest ? `${m}m ${rest}s` : `${m}m`;
}

/** The parsed epoch ms of an ISO time, or undefined. */
export function timeMs(iso: string | undefined): number | undefined {
	if (!iso) return undefined;
	const ms = Date.parse(iso);
	return Number.isNaN(ms) ? undefined : ms;
}
