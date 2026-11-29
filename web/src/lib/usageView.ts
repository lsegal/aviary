// Pure display helpers for the Usage page (#1796), kept out of UsageView.vue
// so they can be unit-tested directly.
import { blankKeyLabel, type UsageSession } from "../stores/usage";

// A filter stays choosable after a date change leaves it no records.
export function withSelected(list: string[], selected: string): string[] {
	return selected && !list.includes(selected) ? [selected, ...list] : list;
}

const KIND_LABELS: Record<UsageSession["kind"], string> = {
	chat: "Chat",
	job: "Code Loop job",
	task: "Task",
	workflow: "Workflow",
};

export function kindLabel(s: UsageSession): string {
	const kind = KIND_LABELS[s.kind] ?? s.kind;
	// A task's owner is its own "agent/task" key, which the name repeats.
	return s.owner && s.kind !== "task" ? `${kind} · ${s.owner}` : kind;
}

export function statusDot(s: UsageSession): string {
	if (s.has_error) return "bg-red-500";
	return s.has_throttle ? "bg-amber-500" : "bg-green-500";
}

export function nameClass(s: UsageSession): string {
	return s.deleted
		? "text-gray-400 line-through dark:text-gray-500"
		: "text-gray-700 dark:text-gray-300";
}

export function deletedTooltip(s: UsageSession): string {
	if (!s.deleted_at) return "Session deleted";
	const d = new Date(s.deleted_at);
	return `Session deleted on ${d.toLocaleDateString(undefined, { month: "short", day: "numeric", year: "numeric" })} ${d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })}`;
}

// Live chats open in Chat; deleted sessions and job runs have nowhere to go.
export function sessionLink(s: UsageSession): string | null {
	if (s.deleted || s.kind !== "chat") return null;
	return `/agents/${encodeURIComponent(s.agent_id)}/chat/${encodeURIComponent(s.session_id)}`;
}

// The server names models provider/model; a blank one gets the breakdowns' label.
export function sessionModel(s: UsageSession): string {
	return s.model || blankKeyLabel(s);
}

export function fmtCount(n: number): string {
	return n.toLocaleString("en-US");
}

export function fmtTokens(n: number): string {
	if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(1)}M`;
	if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`;
	return String(n);
}

export function fmtCost(n: number): string {
	return `$${n.toFixed(n < 0.01 ? 4 : 2)}`;
}

export function fmtLines(n: number): string {
	return n.toLocaleString("en-US");
}

export function fmtDuration(ms: number): string {
	const minutes = Math.floor(ms / 60_000);
	if (minutes < 1) return `${Math.floor(ms / 1000)}s`;
	const hours = Math.floor(minutes / 60);
	if (hours < 1) return `${minutes}m`;
	return `${hours}h ${minutes % 60}m`;
}

export function fmtTs(ts: string): string {
	if (!ts) return "-";
	const d = new Date(ts);
	return (
		d.toLocaleDateString(undefined, { month: "short", day: "numeric" }) +
		" " +
		d.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit" })
	);
}

export function pct(part: number, total: number): string {
	if (!total) return "0%";
	return `${Math.round((part / total) * 100)}%`;
}

export function barHeight(val: number, arr: number[]): string {
	const max = Math.max(...arr, 1);
	return `${Math.max(2, Math.round((val / max) * 56))}px`;
}

const heatBuckets = [
	"bg-gray-100 dark:bg-gray-800",
	"bg-blue-100 dark:bg-blue-950",
	"bg-blue-200 dark:bg-blue-900",
	"bg-blue-400 dark:bg-blue-700",
	"bg-blue-600",
	"bg-red-500",
];
export function heatClass(val: number, arr: number[]): string {
	const max = Math.max(...arr, 1);
	const ratio = val / max;
	const idx = Math.min(
		heatBuckets.length - 1,
		Math.floor(ratio * heatBuckets.length),
	);
	return heatBuckets[idx];
}

export function sH(
	row: { input: number; output: number; cache: number },
	field: "input" | "output" | "cache",
	allRows: { input: number; output: number; cache: number }[],
): number {
	const maxTotal = Math.max(
		...allRows.map((r) => r.input + r.output + r.cache),
		1,
	);
	const total = row.input + row.output + row.cache;
	if (!total) return 0;
	const totalH = Math.max(2, Math.round((total / maxTotal) * 80));
	const outputH = Math.round((row.output / total) * totalH);
	const cacheH = Math.round((row.cache / total) * totalH);
	const inputH = totalH - outputH - cacheH;
	return field === "input" ? inputH : field === "output" ? outputH : cacheH;
}

export function showLabel(i: number, len: number): boolean {
	if (len <= 8) return true;
	const step = Math.max(1, Math.ceil(len / 8));
	return i === 0 || i === len - 1 || i % step === 0;
}
