import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { useMCP } from "../composables/useMCP";

export interface UsageRecord {
	timestamp: string;
	session_id: string;
	agent_id: string;
	model: string;
	provider: string;
	input_tokens: number;
	output_tokens: number;
	cache_read_tokens?: number;
	cache_write_tokens?: number;
	tool_calls?: number;
	has_error?: boolean;
	has_throttle?: boolean;
	cost_usd?: number;
	project?: ProjectUsage;
	/** Set on a record that logs a task's or workflow's output delivery. */
	delivery?: { target: string; status: string; message: string };
	/** The "<agent>/<task>" scheduled task or workflow whose run spent the tokens. */
	task?: string;
	/** The channel whose message fired a workflow run. */
	channel?: string;
	/** The session's name, kind and owner when the tokens were spent. */
	session_name?: string;
	session_kind?: SessionKind;
	session_owner?: string;
}

export type SessionKind = "chat" | "job" | "task" | "workflow";

/** One session's usage in range, as usage_sessions pages it. */
export interface UsageSession {
	session_id: string;
	agent_id: string;
	model: string;
	provider: string;
	input: number;
	output: number;
	cache_read: number;
	cache_write: number;
	tool_calls: number;
	messages: number;
	cost_usd?: number;
	has_error: boolean;
	has_throttle: boolean;
	first_ts: string;
	last_ts: string;
	/** Live name, else the snapshot, else "Unknown session (deleted)". */
	name: string;
	kind: SessionKind;
	owner?: string;
	task?: string;
	channel?: string;
	deleted?: boolean;
	deleted_at?: string;
}

interface UsageSessionsPage {
	sessions: UsageSession[];
	total: number;
	offset: number;
	limit: number;
	agents: string[];
	models: string[];
}

export type SessionSort =
	| "name"
	| "agent"
	| "model"
	| "tokens"
	| "tools"
	| "last";
export type SortOrder = "asc" | "desc";
export type StatusFilter = "" | "ok" | "error";
export type DeletedFilter = "include" | "exclude" | "only";

/** Sessions per page of the Sessions list. */
export const SESSIONS_PAGE_SIZE = 50;

// ProjectUsage is the Projects work a usage record reports instead of token
// use: a job run's wall time, or an issue's merged or failed outcome. A
// merged outcome also carries the merged pull request's diff size.
export interface ProjectUsage {
	issue: string;
	outcome?: "merged" | "failed";
	duration_ms?: number;
	additions?: number;
	deletions?: number;
}

export interface ProjectSummary {
	issues: number;
	merged: number;
	failed: number;
	wallMs: number;
	additions: number;
	deletions: number;
}

const pad2 = (n: number) => String(n).padStart(2, "0");

/** A date's calendar day in the viewer's time zone, as YYYY-MM-DD. */
export function localDate(d: Date): string {
	return `${d.getFullYear()}-${pad2(d.getMonth() + 1)}-${pad2(d.getDate())}`;
}

/** Local midnight of a YYYY-MM-DD date, or null when it is not one. */
export function parseLocalDate(s: string): Date | null {
	const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s);
	if (!m) return null;
	return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
}

/** A time as RFC 3339 with the viewer's UTC offset. */
export function localRFC3339(d: Date): string {
	const off = -d.getTimezoneOffset();
	const sign = off < 0 ? "-" : "+";
	const abs = Math.abs(off);
	return `${localDate(d)}T${pad2(d.getHours())}:${pad2(d.getMinutes())}:${pad2(d.getSeconds())}${sign}${pad2(Math.floor(abs / 60))}:${pad2(abs % 60)}`;
}

/**
 * The [start, end) bounds of the local calendar days from start through
 * end, as RFC 3339, so the server reads the viewer's days rather than its
 * own or UTC ones (#2323). A value that is not a date passes through.
 */
export function localDayBounds(start: string, end: string) {
	const s = parseLocalDate(start);
	const e = parseLocalDate(end);
	if (e) e.setDate(e.getDate() + 1);
	return {
		start: s ? localRFC3339(s) : start,
		end: e ? localRFC3339(e) : end,
	};
}

function fmtDate(daysAgo: number): string {
	const d = new Date();
	d.setDate(d.getDate() - daysAgo);
	return localDate(d);
}

/**
 * The first day of a preset covering the last `days` calendar days
 * including today; 0 means today only.
 */
export function presetStart(days: number): string {
	return fmtDate(Math.max(days - 1, 0));
}

/** The label a breakdown groups token use under when its key is blank. */
export const UNKNOWN_LABEL = "Unknown";

/** The agent ID Code Loop records its runs and bookkeeping under. */
export const CODE_LOOP_AGENT_ID = "projects";

/** The label Code Loop bookkeeping that names no model is grouped under. */
export const CODE_LOOP_BOOKKEEPING_LABEL = "Code Loop bookkeeping";

/** The label a record whose key is blank is shown and grouped under. */
export function blankKeyLabel(r: Pick<UsageRecord, "agent_id">) {
	return r.agent_id === CODE_LOOP_AGENT_ID
		? CODE_LOOP_BOOKKEEPING_LABEL
		: UNKNOWN_LABEL;
}

/**
 * The provider a usage record's tokens belong to: its provider field, or the
 * prefix of a provider/model name when the field is blank.
 */
export function usageProvider(r: Pick<UsageRecord, "model" | "provider">) {
	const provider = r.provider?.trim() ?? "";
	if (provider) return provider;
	const model = r.model?.trim() ?? "";
	const slash = model.indexOf("/");
	return slash > 0 ? model.slice(0, slash) : "";
}

/**
 * The provider/model name of a usage record's model. Older Code Loop records
 * store the bare model ("opus") beside provider "claude", while core's
 * prompts store "claude/opus"; both name the same model.
 */
export function usageModel(r: Pick<UsageRecord, "model" | "provider">) {
	const model = r.model?.trim() ?? "";
	const provider = r.provider?.trim() ?? "";
	if (!model || !provider || model === provider) return model;
	return model.startsWith(`${provider}/`) ? model : `${provider}/${model}`;
}

function sumCost(records: UsageRecord[]): number | null {
	let total: number | null = null;
	for (const r of records) {
		if (r.cost_usd) total = (total ?? 0) + r.cost_usd;
	}
	return total;
}

export const useUsageStore = defineStore("usage", () => {
	const { callTool } = useMCP();

	// Token records drive every token and cost metric; project records only
	// the Projects summary, so they never count as messages.
	const records = ref<UsageRecord[]>([]);
	const projectRecords = ref<UsageRecord[]>([]);
	const loading = ref(false);
	const error = ref<string | null>(null);

	// Date range (YYYY-MM-DD)
	const startDate = ref<string>(presetStart(7));
	const endDate = ref<string>(fmtDate(0));

	// Filters narrow both the records behind the totals and charts and the
	// Sessions list; sorting and paging only the list.
	const agentFilter = ref("");
	const modelFilter = ref("");
	const statusFilter = ref<StatusFilter>("");
	const deletedFilter = ref<DeletedFilter>("include");
	const sort = ref<SessionSort>("last");
	const order = ref<SortOrder>("desc");
	const offset = ref(0);

	const sessions = ref<UsageSession[]>([]);
	const sessionTotal = ref(0);
	const agentOptions = ref<string[]>([]);
	const modelOptions = ref<string[]>([]);
	const sessionsLoading = ref(false);

	function filterArgs(): Record<string, string> {
		const args: Record<string, string> = localDayBounds(
			startDate.value,
			endDate.value,
		);
		if (agentFilter.value) args.agent = agentFilter.value;
		if (modelFilter.value) args.model = modelFilter.value;
		if (statusFilter.value) args.status = statusFilter.value;
		if (deletedFilter.value !== "include") args.deleted = deletedFilter.value;
		return args;
	}

	async function fetchSessions() {
		sessionsLoading.value = true;
		try {
			const raw = await callTool("usage_sessions", {
				...filterArgs(),
				sort: sort.value,
				order: order.value,
				limit: SESSIONS_PAGE_SIZE,
				offset: offset.value,
			});
			const page = JSON.parse(raw) as UsageSessionsPage;
			sessions.value = page.sessions ?? [];
			sessionTotal.value = page.total ?? 0;
			agentOptions.value = page.agents ?? [];
			modelOptions.value = page.models ?? [];
		} catch (e) {
			error.value = e instanceof Error ? e.message : String(e);
		} finally {
			sessionsLoading.value = false;
		}
	}

	async function fetch() {
		loading.value = true;
		error.value = null;
		try {
			const [raw] = await Promise.all([
				callTool("usage_query", filterArgs()),
				fetchSessions(),
			]);
			const all = (JSON.parse(raw) as UsageRecord[]) ?? [];
			// Delivery records log where task output went and spend no tokens.
			records.value = all.filter((r) => !r.project && !r.delivery);
			projectRecords.value = all.filter((r) => r.project);
		} catch (e) {
			error.value = e instanceof Error ? e.message : String(e);
		} finally {
			loading.value = false;
		}
	}

	/** Reloads everything from the first page, after a filter changed. */
	function applyFilters() {
		offset.value = 0;
		return fetch();
	}

	/** Sorts the Sessions list by column, flipping the order on a repeat. */
	function sortBy(column: SessionSort) {
		if (sort.value === column) {
			order.value = order.value === "asc" ? "desc" : "asc";
		} else {
			sort.value = column;
			order.value =
				column === "name" || column === "agent" || column === "model"
					? "asc"
					: "desc";
		}
		offset.value = 0;
		return fetchSessions();
	}

	function goToPage(page: number) {
		const last = Math.max(
			0,
			Math.ceil(sessionTotal.value / SESSIONS_PAGE_SIZE) - 1,
		);
		offset.value = Math.min(Math.max(0, page), last) * SESSIONS_PAGE_SIZE;
		return fetchSessions();
	}

	function setPreset(days: number) {
		endDate.value = fmtDate(0);
		startDate.value = presetStart(days);
		applyFilters();
	}

	// ── Totals ────────────────────────────────────────────────────────────────

	const totalInput = computed(() =>
		records.value.reduce((s, r) => s + r.input_tokens, 0),
	);
	const totalOutput = computed(() =>
		records.value.reduce((s, r) => s + r.output_tokens, 0),
	);
	const totalCacheRead = computed(() =>
		records.value.reduce((s, r) => s + (r.cache_read_tokens ?? 0), 0),
	);
	const totalCacheWrite = computed(() =>
		records.value.reduce((s, r) => s + (r.cache_write_tokens ?? 0), 0),
	);
	// Only CLI backends report a cost, so the total is null when no record in
	// range carries one rather than a misleading $0.00.
	const totalCost = computed(() => sumCost(records.value));
	const totalTokens = computed(() => totalInput.value + totalOutput.value);
	const totalMessages = computed(() => records.value.length);
	const totalToolCalls = computed(() =>
		records.value.reduce((s, r) => s + (r.tool_calls ?? 0), 0),
	);
	const totalErrors = computed(
		() => records.value.filter((r) => r.has_error).length,
	);
	const totalThrottles = computed(
		() => records.value.filter((r) => r.has_throttle).length,
	);
	const sessionCount = computed(() => sessionTotal.value);
	const avgTokensPerMsg = computed(() =>
		totalMessages.value
			? Math.round(totalTokens.value / totalMessages.value)
			: 0,
	);
	const errorRate = computed(() =>
		totalMessages.value ? (totalErrors.value / totalMessages.value) * 100 : 0,
	);
	const throttleRate = computed(() =>
		totalMessages.value
			? (totalThrottles.value / totalMessages.value) * 100
			: 0,
	);
	const cacheHitRate = computed(() => {
		const total = totalInput.value + totalCacheRead.value;
		return total > 0 ? (totalCacheRead.value / total) * 100 : 0;
	});

	// ── Projects ──────────────────────────────────────────────────────────────

	// An issue counts as merged when any of its pull requests merged in range,
	// and as failed when it did not and its latest outcome in range failed.
	// Lines added and removed total the pull requests that merged in range.
	function summarizeProjects(list: UsageRecord[]): ProjectSummary {
		const issues = new Set<string>();
		const merged = new Set<string>();
		const latest = new Map<string, { at: string; outcome: string }>();
		let wallMs = 0;
		let additions = 0;
		let deletions = 0;
		for (const r of list) {
			const p = r.project;
			if (!p) continue;
			issues.add(p.issue);
			wallMs += p.duration_ms ?? 0;
			additions += p.additions ?? 0;
			deletions += p.deletions ?? 0;
			if (!p.outcome) continue;
			if (p.outcome === "merged") merged.add(p.issue);
			const prev = latest.get(p.issue);
			if (!prev || r.timestamp >= prev.at)
				latest.set(p.issue, { at: r.timestamp, outcome: p.outcome });
		}
		let failed = 0;
		for (const [issue, last] of latest) {
			if (last.outcome === "failed" && !merged.has(issue)) failed++;
		}
		return {
			issues: issues.size,
			merged: merged.size,
			failed,
			wallMs,
			additions,
			deletions,
		};
	}

	const projectSummary = computed(() =>
		summarizeProjects(projectRecords.value),
	);

	// Each project is the repository of the issues its jobs worked, the
	// "owner/repo" before the issue's "#number".
	const projectBreakdown = computed(() => {
		const byProject = new Map<string, UsageRecord[]>();
		for (const r of projectRecords.value) {
			if (!r.project) continue;
			const name = r.project.issue.replace(/#\d+$/, "");
			const list = byProject.get(name) ?? [];
			list.push(r);
			byProject.set(name, list);
		}
		return [...byProject.entries()]
			.map(([name, list]) => ({ name, ...summarizeProjects(list) }))
			.sort((a, b) => a.name.localeCompare(b.name));
	});

	// ── Breakdowns ────────────────────────────────────────────────────────────

	// Records that spent no tokens, such as a failed prompt, count as
	// messages but name no model worth a row, so breakdowns skip them. A
	// token-bearing record with a blank key is grouped under a clear label
	// rather than a nameless row.
	function tally(keyOf: (r: UsageRecord) => string) {
		const m = new Map<string, { tokens: number; cost: number | null }>();
		for (const r of records.value) {
			if (!(r.input_tokens + r.output_tokens) && !r.cost_usd) continue;
			const k = keyOf(r).trim() || blankKeyLabel(r);
			const v = m.get(k) ?? { tokens: 0, cost: null };
			v.tokens += r.input_tokens + r.output_tokens;
			if (r.cost_usd) v.cost = (v.cost ?? 0) + r.cost_usd;
			m.set(k, v);
		}
		return [...m.entries()]
			.sort((a, b) => b[1].tokens - a[1].tokens)
			.slice(0, 5)
			.map(([name, v]) => ({ name, ...v }));
	}

	const topModels = computed(() => tally(usageModel));
	const topProviders = computed(() => tally(usageProvider));
	const topAgents = computed(() => tally((r) => r.agent_id ?? ""));

	// ── Time activity ─────────────────────────────────────────────────────────

	const byDayOfWeek = computed(() => {
		const days = Array(7).fill(0) as number[];
		for (const r of records.value) {
			days[new Date(r.timestamp).getDay()] += r.input_tokens + r.output_tokens;
		}
		return days;
	});

	const byHour = computed(() => {
		const hours = Array(24).fill(0) as number[];
		for (const r of records.value) {
			hours[new Date(r.timestamp).getHours()] +=
				r.input_tokens + r.output_tokens;
		}
		return hours;
	});

	// ── Daily chart data ──────────────────────────────────────────────────────

	const byDay = computed(() => {
		const m = new Map<
			string,
			{ input: number; output: number; cache: number }
		>();
		for (const r of records.value) {
			const d = localDate(new Date(r.timestamp));
			const v = m.get(d) ?? { input: 0, output: 0, cache: 0 };
			v.input += r.input_tokens;
			v.output += r.output_tokens;
			v.cache += r.cache_read_tokens ?? 0;
			m.set(d, v);
		}
		// Fill gaps in the range.
		const result: Array<{
			date: string;
			input: number;
			output: number;
			cache: number;
		}> = [];
		// Local days on both sides, so every record counted in the totals
		// lands on a bar (#2323).
		const cur = parseLocalDate(startDate.value);
		const endD = parseLocalDate(endDate.value);
		while (cur && endD && cur <= endD) {
			const key = localDate(cur);
			result.push({
				date: key,
				...(m.get(key) ?? { input: 0, output: 0, cache: 0 }),
			});
			cur.setDate(cur.getDate() + 1);
		}
		return result;
	});

	return {
		records,
		projectRecords,
		projectSummary,
		projectBreakdown,
		loading,
		error,
		startDate,
		endDate,
		fetch,
		setPreset,
		fmtDate,
		totalInput,
		totalOutput,
		totalCacheRead,
		totalCacheWrite,
		totalTokens,
		totalCost,
		totalMessages,
		totalToolCalls,
		totalErrors,
		totalThrottles,
		sessionCount,
		avgTokensPerMsg,
		errorRate,
		throttleRate,
		cacheHitRate,
		topModels,
		topProviders,
		topAgents,
		byDayOfWeek,
		byHour,
		byDay,
		agentFilter,
		modelFilter,
		statusFilter,
		deletedFilter,
		sort,
		order,
		offset,
		sessions,
		sessionTotal,
		sessionsLoading,
		agentOptions,
		modelOptions,
		applyFilters,
		sortBy,
		goToPage,
		fetchSessions,
	};
});
