import { taskSummary } from "./taskSummary";
import { type ScheduleTrigger, TRIGGERS, type TriggerFields } from "./trigger";

// View models for the Projects board and run view, normalized from the
// project_* MCP tools (project_status, project_job_list, project_job_get)
// served by internal/projects. Every tool response passes through the
// normalizers here so the views never depend on the raw payload shape.

/** Job states as internal/projects/core reports them. */
export type JobStatus =
	| "queued"
	| "active"
	| "waiting"
	| "paused"
	| "stopping"
	| "complete"
	| "failed";

/**
 * The five states the board shows a job in, as internal/projects/core's
 * BoardState maps every engine status onto them.
 */
export type BoardState = "starting" | "paused" | "running" | "done" | "failed";

export const BOARD_STATES: BoardState[] = [
	"starting",
	"paused",
	"running",
	"done",
	"failed",
];

/**
 * The job kinds a board lists as job cards when it shows its schedules as
 * scheduled cards apart: issue and Discussion jobs, and the pull requests and
 * threads queued for gh-safe-merge and gh-discuss (#1095), which the stat
 * cards and chips count too (#1423).
 */
export const BOARD_JOB_KINDS = ["issue", "discussion", "merge", "discuss"];

/**
 * The board's filter chips: its scheduled items, then the five job states. A
 * scheduled item is an upcoming run, not a job; once it runs, its job shows
 * under its job state.
 */
export type BoardFilter = "scheduled" | BoardState;

export const BOARD_FILTERS: BoardFilter[] = ["scheduled", ...BOARD_STATES];

/**
 * The board filters a comma-separated list such as the board's ?state= query
 * names, in board order; unknown names are dropped and none means no filter.
 */
export function parseBoardStates(v: unknown): BoardFilter[] {
	const names = typeof v === "string" ? v.split(",") : [];
	return BOARD_FILTERS.filter((s) => names.includes(s));
}

/** The job states among the board filters. */
export function jobStates(filters: BoardFilter[]): BoardState[] {
	return filters.filter((s): s is BoardState => s !== "scheduled");
}

/** The state of a job's pull request, empty while it has none. */
export type PullRequestState = "" | "draft" | "open" | "merged";

export interface ProjectSummary {
	name: string;
	/** The project's board entries in the Running state, counted as the
	 * board's state counts count them: a schedule once however many of its
	 * runs overlap (#1359). */
	running: number;
	waiting: number;
	issues: number;
	/** Manual mode: never searched for issues, so issues is not counted. */
	manual?: boolean;
	/** The project's scheduled tasks, when the list read them. */
	scheduled?: number;
	/** Code Loop has not read the project from GitHub yet, so its counts
	 * are not known: it was just added. */
	loading?: boolean;
	/** The project's running jobs against its concurrency limit (#2696). */
	slots?: ProjectSlots;
}

/**
 * A project's running jobs against its limit, from project_status's
 * project_slots (#2696). own is false when the limit is the shared
 * projects.concurrency because the project has none of its own.
 */
export interface ProjectSlots {
	running: number;
	limit: number;
	own: boolean;
	/** Slots kept for the project alone (#2698); absent when none. */
	reserved?: number;
}

/** A project's slot use, such as "3/4 running" or "3/20 (global)", with
 * ", 1 reserved" when it reserves slots. */
export function projectSlotsLabel(slots: ProjectSlots): string {
	const reserved = slots.reserved ? `, ${slots.reserved} reserved` : "";
	return `${slots.running}/${slots.limit} ${slots.own ? "running" : "(global)"}${reserved}`;
}

/** Reads project_slots' entries, skipping any without a positive limit. */
export function normalizeProjectSlots(
	v: unknown,
): Record<string, ProjectSlots> {
	const out: Record<string, ProjectSlots> = {};
	for (const [target, entry] of Object.entries(obj(v))) {
		const e = obj(entry);
		const limit = num(e.limit);
		const reserved = num(e.reserved);
		if (limit > 0)
			out[target] = {
				running: num(e.running),
				limit,
				own: e.own === true,
				...(reserved > 0 ? { reserved } : {}),
			};
	}
	return out;
}

/** One CLI provider: the models the board's jobs run on and its quota. */
export interface CLIStatus {
	name: string;
	models: string[];
	quota: string;
	/**
	 * Whether the quota has been read (#2105): known (a reading, or why a
	 * tracked read failed), pending (tracked, not read yet since the watch
	 * started) or untracked (no quota reader for this provider).
	 */
	quotaState: CLIQuotaState;
	signedIn: boolean;
}

export type CLIQuotaState = "known" | "pending" | "untracked";

/** The quota text a CLI provider shows for its quota state. */
export function cliQuotaText(cli: CLIStatus): string {
	if (cli.quota) return cli.quota;
	return cli.quotaState === "pending"
		? "quota not read yet"
		: "quota not tracked";
}

/**
 * Why a CLI provider needs attention -- signed out, out of quota, or its
 * quota reader failed -- or "" when it is fine. The narrow Code Loop header
 * marks its details icon when any provider has a problem (#1580).
 */
export function cliProblem(cli: CLIStatus): string {
	if (!cli.signedIn) return "signed out";
	if (/(?<![\d.])0%[^,]*\bleft\b|exhausted|limit reached/i.test(cli.quota))
		return "out of quota";
	if (/^unavailable\b|\berror\b|\bfailed\b/i.test(cli.quota)) return "error";
	return "";
}

/**
 * A running job moved off a model that ran out of quota, with the switch as
 * "switched codex/gpt-6.1 → claude/opus (codex 5h quota 0%)" (#2132).
 */
export interface FallbackJob {
	target: string;
	number: number;
	title: string;
	quotaSwitch: string;
}

/** One sentence naming each CLI provider with a problem, or "". */
export function cliProblemSummary(clis: readonly CLIStatus[]): string {
	const problems = clis
		.map((cli) => [cli.name, cliProblem(cli)])
		.filter(([, problem]) => problem)
		.map(([name, problem]) => `${name} ${problem}`);
	if (!problems.length) return "";
	return `CLI provider needs attention: ${problems.join(", ")}`;
}

export interface ProjectTarget {
	name: string;
	issues: number;
	/** Board entries in the Running state, a schedule once (#1359). */
	running?: number;
	/** Jobs waiting, paused or queued. */
	waiting?: number;
	/** Manual mode: never searched for issues, so issues is not counted. */
	manual?: boolean;
	/** Not read from GitHub yet, so issues is not known. */
	loading?: boolean;
	/** Running jobs against the project's concurrency limit (#2696). */
	slots?: ProjectSlots;
}

export interface ProjectStatus {
	instanceID: string;
	running: boolean;
	error: string;
	delivery: string;
	deliveryOnline: boolean;
	lastChecked: string;
	/**
	 * Some of the board's projects show the state Code Loop cached before its
	 * last restart, until the first live poll confirms them.
	 */
	stale: boolean;
	/** When that cached state was saved; empty when nothing is cached. */
	cachedAt: string;
	interval: string;
	/** The issue search that selects work; empty picks up every open issue. */
	issueFilter: string;
	/** Each project's issue search: its own filter, else issueFilter. */
	issueFilters: Record<string, string>;
	/** The projects with their own issue filter instead of the shared one. */
	customFilters: string[];
	/** GitHub logins whose comments may steer jobs. */
	allowedCommenters: string[];
	/** no_merge leaves pull requests for a human, so safe merge is off. */
	noMerge: boolean;
	/** The shared mode every project without its own follows (#1371). */
	defaultMode: ProjectMode;
	slotsUsed: number;
	slotsTotal: number;
	/** The jobs in each board state, counted as the board's filters count them. */
	states: Record<BoardState, number>;
	merged24h: number;
	targets: ProjectTarget[];
	clis: CLIStatus[];
	/** Running jobs moved to a fallback model by quota (#2132). */
	fallbackJobs: FallbackJob[];
	log: string[];
	/** Browser delivery's GitHub sign-in; null in other delivery modes. */
	github: GitHubSession | null;
	/** The GitHub REST budget; null before any response reported it. */
	rateLimit: GitHubRateLimit | null;
}

/** The GitHub REST rate-limit budget Code Loop's gh client last saw (#1693). */
export interface GitHubRateLimit {
	/** The budget is spent and not reset yet. */
	limited: boolean;
	remaining: number;
	limit: number;
	/** When the window resets; empty once it has. */
	reset: string;
}

export function normalizeGitHubRateLimit(v: unknown): GitHubRateLimit | null {
	if (v === undefined || v === null) return null;
	const raw = obj(v);
	return {
		limited: raw.limited === true,
		remaining: num(raw.remaining),
		limit: num(raw.limit),
		reset: str(raw.reset),
	};
}

/** The one-line summary of a spent budget, or "" while it is not spent. */
export function rateLimitSummary(rate: GitHubRateLimit | null): string {
	if (!rate?.limited) return "";
	if (!rate.reset) return "GitHub rate-limited";
	const at = new Date(rate.reset);
	if (Number.isNaN(at.getTime())) return "GitHub rate-limited";
	return `GitHub rate-limited until ${at.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}`;
}

/** What browser delivery knows about its GitHub sign-in. */
export interface GitHubSession {
	/** The last read was served to a signed-out session. */
	signedOut: boolean;
	/** A sign-in window is open in Aviary's browser now. */
	signingIn: boolean;
	/** The page that showed the signed-out session. */
	url: string;
	/** Its HTTP status when a 404 or 403 gave the session away. */
	httpStatus: number;
	since: string;
	/** Why no sign-in window can appear here, such as no display. */
	windowUnavailable: string;
	/** Why the last sign-in attempt did not work. */
	lastError: string;
}

export interface JobActions {
	retry: boolean;
	stop: boolean;
	retryUnavailable: string;
}

export interface ProjectJob {
	/** The engine's job key, `<target>#<number>`. */
	id: string;
	/** The watched target the job belongs to, which is also its project. */
	target: string;
	/** The OWNER/REPO hosting the issue. */
	repo: string;
	number: number;
	title: string;
	status: JobStatus;
	/** The board state the job shows in. */
	state: BoardState;
	skill: string;
	cli: string;
	/**
	 * Where the job's model comes from, "project override" or "from agent
	 * <name>", when it runs on its project's models; only the job detail
	 * reports it.
	 */
	modelSource: string;
	issueURL: string;
	pr: number;
	prURL: string;
	/** The OWNER/REPO hosting the pull request, which differs for forks. */
	prRepo: string;
	prState: PullRequestState;
	waitingReason: string;
	wakeAt: string;
	/** The model switch quota forced on the job, or "" (#2132). */
	quotaSwitch: string;
	/** Which of several primary models the job was assigned and why, as
	 * "assigned claude/opus (round_robin 1/2)", or "" (#2718). */
	assignment: string;
	progressDone: number;
	progressTotal: number;
	startedAt: string;
	cloneDir: string;
	/** Where the job's clone stands; only the job detail reports it. */
	cloneState: CloneState;
	/** The job that was handed this job's clone, when cloneState is "reused". */
	cloneReusedBy: number;
	session: string;
	actions: JobActions;
	output: string[];
	/** The job's latest structured transcript events, when it emits them. */
	events: JobEvent[];
	/** The engine's job kind: issue, discussion, schedule, merge or discuss. */
	kind: string;
	/** A waiting merge's priority among its repository's queued merges, from 1 for the next to start; 0 for running merges and other jobs. */
	queuePosition: number;
	/** The last line of a finished merge or discuss job, which says why it ended. */
	summary: string;
	/** A scheduled prompt's run, which has no issue: its number is its fire time. */
	scheduled: boolean;
	/** The `agent/task` key of the schedule a scheduled run fired from. */
	scheduleID: string;
	/**
	 * A schedule's one board entry, which project_job_list reports in place of
	 * a job per fire: this job is its latest run.
	 */
	schedule?: ScheduleEntry;
}

/** How a finished scheduled run ended; fallback means the model ran it after its precompiled script failed. */
export type RunResult = "succeeded" | "failed" | "fallback";

/** One scheduled run as its schedule's board entry lists it. */
export interface ScheduleEntryRun {
	number: number;
	status: JobStatus;
	state: BoardState;
	startedAt: string;
	finishedAt: string;
	/** Empty while the run is in flight. */
	result: RunResult | "";
	summary: string;
	durationMS: number;
	dismissed: boolean;
}

/** A schedule's board entry: its state, last and next run, and recent runs. */
export interface ScheduleEntry {
	/** Starting or running while a run is in flight, failed while the last run failed, else scheduled. */
	state: BoardState | "scheduled";
	lastRun?: ScheduleEntryRun;
	/** Undefined when the scheduler did not report the schedule. */
	nextRun?: { at: string; paused: boolean; queued: boolean };
	/** Newest first. */
	recentRuns: ScheduleEntryRun[];
}

export type JobEvent =
	| { kind: "message"; time: string; text: string }
	| { kind: "reasoning"; time: string; text: string }
	| {
			kind: "tool_call";
			time: string;
			callID: string;
			name: string;
			input: unknown;
			result?: { output: string; error: boolean; images: string[] };
	  }
	| {
			kind: "command";
			time: string;
			callID: string;
			command: string;
			output: string;
			exitCode: number | null;
			running: boolean;
			failed: boolean;
	  }
	| { kind: "file_change"; time: string; path: string; diff: string }
	| {
			kind: "plan";
			time: string;
			items: { text: string; status: string }[];
	  }
	| {
			kind: "usage";
			time: string;
			inputTokens: number;
			outputTokens: number;
			cost: number;
	  }
	| {
			kind: "comment_relay";
			time: string;
			author: string;
			body: string;
			url: string;
			/** The task or workflow run whose output this is, when it came from one rather than a GitHub comment. */
			source: string;
	  }
	| { kind: "system"; time: string; text: string };

export interface JobDetail {
	job: ProjectJob;
	events: JobEvent[];
	/** Raw CLI stdout, falling back to the job's scrollback. */
	output: string[];
}

type Raw = Record<string, unknown>;

function obj(v: unknown): Raw {
	return v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : {};
}

function arr(v: unknown): unknown[] {
	return Array.isArray(v) ? v : [];
}

function str(v: unknown): string {
	if (typeof v === "string") return v;
	if (typeof v === "number") return String(v);
	return "";
}

function num(v: unknown): number {
	return typeof v === "number" && Number.isFinite(v) ? v : 0;
}

function lines(v: unknown): string[] {
	if (typeof v === "string") {
		const text = v.replaceAll("\r\n", "\n").replace(/\n$/, "");
		return text === "" ? [] : text.split("\n");
	}
	return arr(v).map(str);
}

/** Parses a tool's text result as JSON, returning null for empty or invalid text. */
export function normalizeGitHubSession(v: unknown): GitHubSession | null {
	if (v === undefined || v === null) return null;
	const raw = obj(v);
	return {
		signedOut: raw.signed_out === true,
		signingIn: raw.signing_in === true,
		url: str(raw.url),
		httpStatus: num(raw.status),
		since: str(raw.since),
		windowUnavailable: str(raw.window_unavailable),
		lastError: str(raw.last_error),
	};
}

export function parseToolJSON(text: string): unknown {
	if (!text.trim()) return null;
	try {
		return JSON.parse(text);
	} catch {
		return null;
	}
}

const STATUSES: JobStatus[] = [
	"queued",
	"active",
	"waiting",
	"paused",
	"stopping",
	"complete",
	"failed",
];

export function normalizeJobStatus(v: unknown): JobStatus {
	const s = (str(v) === "completed" ? "complete" : str(v)) as JobStatus;
	return STATUSES.includes(s) ? s : "queued";
}

export function normalizeBoardState(v: unknown): BoardState {
	const s = str(v) as BoardState;
	return BOARD_STATES.includes(s) ? s : "starting";
}

const PR_STATES: PullRequestState[] = ["draft", "open", "merged"];

function normalizePullRequestState(v: unknown): PullRequestState {
	const s = str(v) as PullRequestState;
	return PR_STATES.includes(s) ? s : "";
}

const SKILLS: Record<string, string> = {
	issue: "gh-fix",
	discussion: "gh-discuss",
	schedule: "schedule",
	merge: "gh-safe-merge",
	discuss: "gh-discuss",
};

/** The OWNER/REPO of a github.com issue or pull request URL. */
function repoOf(url: string): string {
	const m = /^https:\/\/github\.com\/([^/]+\/[^/]+)\//.exec(url);
	return m ? m[1] : "";
}

/**
 * Where a job's clone stands: none assigned yet, on disk, handed to a later
 * job on the same repository, or deleted.
 */
export type CloneState = "none" | "present" | "reused" | "removed";

function normalizeCloneState(v: unknown, cloneDir: string): CloneState {
	if (v === "none" || v === "present" || v === "reused" || v === "removed")
		return v;
	return cloneDir ? "present" : "none";
}

export function normalizeJob(v: unknown): ProjectJob {
	const raw = obj(v);
	const progress = obj(raw.progress);
	const actions = obj(raw.actions);
	const target = str(raw.target);
	const number = num(raw.number);
	const issueURL = str(raw.issue_url);
	const repo = str(raw.repository) || repoOf(issueURL) || target;
	const prURL = str(raw.pull_request_url);
	const agent = str(raw.agent);
	const model = str(raw.model);
	return {
		id: str(raw.key) || `${target}#${number}`,
		target,
		repo,
		number,
		title: str(raw.title),
		status: normalizeJobStatus(raw.status),
		// A schedule between runs is in no job state: its latest run's own.
		state:
			str(raw.state) === "scheduled"
				? normalizeBoardState(obj(arr(raw.recent_runs)[0]).state)
				: normalizeBoardState(raw.state),
		skill: SKILLS[str(raw.kind)] ?? str(raw.kind),
		cli: model ? `${agent}/${model}` : agent,
		modelSource: str(raw.model_source),
		issueURL,
		pr: num(raw.pull_request),
		prURL,
		prRepo: repoOf(prURL) || repo,
		prState: normalizePullRequestState(raw.pull_request_state),
		waitingReason: str(raw.wait_reason),
		wakeAt: str(raw.wake_at),
		quotaSwitch: str(raw.quota_switch),
		assignment: str(raw.assignment),
		progressDone: num(progress.done),
		progressTotal: num(progress.total),
		startedAt: str(raw.started),
		cloneDir: str(raw.checkout_directory),
		cloneState: normalizeCloneState(
			raw.checkout_state,
			str(raw.checkout_directory),
		),
		cloneReusedBy: num(raw.checkout_reused_by),
		session: str(raw.session_id),
		actions: {
			retry: actions.retry !== false,
			stop: actions.stop === true,
			retryUnavailable: str(raw.retry_unavailable),
		},
		output: lines(raw.scrollback),
		events: normalizeEvents(raw.events),
		kind: str(raw.kind),
		queuePosition: num(raw.queue_position),
		summary: str(raw.summary),
		scheduled: str(raw.kind) === "schedule",
		scheduleID: str(raw.schedule_id),
		schedule: Array.isArray(raw.recent_runs)
			? normalizeScheduleEntry(raw)
			: undefined,
	};
}

const RUN_RESULTS: RunResult[] = ["succeeded", "failed", "fallback"];

function normalizeScheduleEntryRun(v: unknown): ScheduleEntryRun {
	const raw = obj(v);
	const result = str(raw.result) as RunResult;
	return {
		number: num(raw.number),
		status: normalizeJobStatus(raw.status),
		state: normalizeBoardState(raw.state),
		startedAt: str(raw.started),
		finishedAt: str(raw.finished),
		result: RUN_RESULTS.includes(result) ? result : "",
		summary: str(raw.summary),
		durationMS: num(raw.duration_ms),
		dismissed: raw.dismissed === true,
	};
}

function normalizeScheduleEntry(raw: Raw): ScheduleEntry {
	const state = str(raw.state);
	const next = raw.next_run === undefined ? undefined : obj(raw.next_run);
	return {
		state: state === "scheduled" ? "scheduled" : normalizeBoardState(state),
		lastRun:
			raw.last_run === undefined
				? undefined
				: normalizeScheduleEntryRun(raw.last_run),
		nextRun: next && {
			at: str(next.at),
			paused: next.paused === true,
			queued: next.queued === true,
		},
		recentRuns: arr(raw.recent_runs).map(normalizeScheduleEntryRun),
	};
}

export function normalizeJobList(v: unknown): {
	jobs: ProjectJob[];
	total: number;
	/** The jobs before a search query narrowed them; total without one. */
	unfilteredTotal: number;
} {
	const raw = obj(v);
	const jobs = arr(raw.jobs).map(normalizeJob);
	const total = num(raw.total) || jobs.length;
	return {
		jobs,
		total,
		unfilteredTotal:
			raw.unfiltered_total === undefined ? total : num(raw.unfiltered_total),
	};
}

/**
 * A job list as a board last read it (#1661): its revision, its entries in
 * order and by key, and its counts. A later read applies only what changed.
 */
export interface JobListState {
	revision: string;
	keys: string[];
	byKey: Map<string, ProjectJob>;
	jobs: ProjectJob[];
	total: number;
	unfilteredTotal: number;
}

/**
 * Applies a project_job_list response to the list it was read against. An
 * unchanged list returns last itself. A delta replaces only the entries it
 * carries and drops the keys it removes, so every other entry keeps its
 * object and its card doesn't re-render. A full list replaces everything.
 */
export function applyJobListRead(
	last: JobListState | undefined,
	v: unknown,
): JobListState {
	const raw = obj(v);
	if (raw.unchanged === true && last) return last;
	const delta = raw.delta === true && last !== undefined;
	const byKey = new Map(delta ? last.byKey : []);
	for (const key of arr(raw.removed)) byKey.delete(str(key));
	const read: string[] = [];
	for (const entry of arr(raw.jobs)) {
		const job = normalizeJob(entry);
		byKey.set(job.id, job);
		read.push(job.id);
	}
	const keys =
		raw.keys !== undefined
			? arr(raw.keys).map(str)
			: delta
				? last.keys.filter((key) => byKey.has(key))
				: read;
	const jobs = keys.flatMap((key) => byKey.get(key) ?? []);
	const total = num(raw.total) || jobs.length;
	return {
		revision: str(raw.revision),
		keys,
		byKey,
		jobs,
		total,
		unfilteredTotal:
			raw.unfiltered_total === undefined ? total : num(raw.unfiltered_total),
	};
}

function normalizeEvent(v: unknown): JobEvent | null {
	const raw = obj(v);
	const time = str(raw.time);
	switch (str(raw.kind)) {
		case "message":
			return { kind: "message", time, text: str(raw.text) };
		case "reasoning":
			return { kind: "reasoning", time, text: str(raw.text) };
		case "tool_call":
			return {
				kind: "tool_call",
				time,
				callID: str(raw.call_id),
				name: str(raw.name),
				input: raw.input,
			};
		case "command": {
			const exitCode = typeof raw.exit_code === "number" ? raw.exit_code : null;
			return {
				kind: "command",
				time,
				callID: str(raw.call_id),
				command: str(raw.command),
				output: str(raw.output),
				exitCode,
				running: str(raw.status) === "running",
				failed: raw.is_error === true || (exitCode !== null && exitCode !== 0),
			};
		}
		case "file_change":
			return {
				kind: "file_change",
				time,
				path: str(raw.path),
				diff: str(raw.diff),
			};
		case "plan":
			return {
				kind: "plan",
				time,
				items: arr(raw.items).map((i) => {
					const item = obj(i);
					return {
						text: str(item.text),
						status: str(item.status) || "pending",
					};
				}),
			};
		case "usage": {
			const usage = obj(raw.usage);
			return {
				kind: "usage",
				time,
				inputTokens: num(usage.input_tokens),
				outputTokens: num(usage.output_tokens),
				cost: num(usage.cost_usd),
			};
		}
		case "comment_relay":
			return {
				kind: "comment_relay",
				time,
				author: str(raw.author),
				body: str(raw.text),
				url: str(raw.url),
				source: str(raw.source),
			};
		case "system":
			return { kind: "system", time, text: str(raw.text) };
		default:
			return null;
	}
}

/**
 * Normalizes typed job events, attaching each tool_result to its tool_call
 * and folding each command's completion into the row that started it.
 */
export function normalizeEvents(v: unknown): JobEvent[] {
	const events: JobEvent[] = [];
	const calls = new Map<string, Extract<JobEvent, { kind: "tool_call" }>>();
	const commands = new Map<string, Extract<JobEvent, { kind: "command" }>>();
	for (const item of arr(v)) {
		const raw = obj(item);
		if (str(raw.kind) === "tool_result") {
			const call = calls.get(str(raw.call_id));
			if (call) {
				call.result = {
					output: str(raw.output),
					error: raw.is_error === true,
					images: arr(raw.images).map(str),
				};
			}
			continue;
		}
		const event = normalizeEvent(item);
		if (!event) continue;
		if (event.kind === "tool_call" && event.callID)
			calls.set(event.callID, event);
		if (event.kind === "command" && event.callID) {
			const started = commands.get(event.callID);
			if (started) {
				started.command ||= event.command;
				started.output = event.output || started.output;
				started.exitCode = event.exitCode;
				started.running = event.running;
				started.failed = event.failed;
				continue;
			}
			commands.set(event.callID, event);
		}
		events.push(event);
	}
	return events;
}

export function normalizeJobDetail(v: unknown): JobDetail {
	const raw = obj(v);
	const job = normalizeJob(raw);
	const rawOutput = lines(raw.raw_output);
	return {
		job,
		events: job.events,
		output: rawOutput.length > 0 ? rawOutput : job.output,
	};
}

export function normalizeStatus(v: unknown): ProjectStatus {
	const raw = obj(v);
	const jobs = obj(raw.jobs);
	const counts = obj(raw.issue_counts);
	const modes = obj(raw.modes);
	const states = obj(raw.states);
	const loading = arr(raw.loading_targets).map(str);
	const targetJobs = obj(raw.target_jobs);
	const slots = normalizeProjectSlots(raw.project_slots);
	return {
		instanceID: str(raw.identity),
		running: raw.running !== false,
		error: str(raw.error),
		delivery: str(raw.delivery),
		// Only webhook delivery reports whether its tunnel is up.
		deliveryOnline: raw.webhook_online !== false,
		lastChecked: str(raw.last_check),
		stale: raw.stale === true,
		cachedAt: str(raw.cached_at),
		interval: str(raw.poll_interval),
		issueFilter: str(raw.issue_filter),
		issueFilters: Object.fromEntries(
			Object.entries(obj(raw.issue_filters)).map(([k, v]) => [k, str(v)]),
		),
		customFilters: arr(raw.custom_filters).map(str).filter(Boolean),
		allowedCommenters: arr(raw.allowed_commenters).map(str).filter(Boolean),
		noMerge: raw.no_merge === true,
		defaultMode: raw.default_mode === "manual" ? "manual" : "watch",
		slotsUsed: num(jobs.running),
		slotsTotal: num(raw.concurrency),
		states: Object.fromEntries(
			BOARD_STATES.map((s) => [s, num(states[s])]),
		) as Record<BoardState, number>,
		merged24h: num(jobs.merged_24h),
		github: normalizeGitHubSession(raw.github),
		rateLimit: normalizeGitHubRateLimit(raw.github_rate_limit),
		targets: arr(raw.targets).map((t) => ({
			name: str(t),
			issues: num(counts[str(t)]),
			running: num(obj(targetJobs[str(t)]).running),
			waiting: num(obj(targetJobs[str(t)]).waiting),
			...(modes[str(t)] === "manual" ? { manual: true } : {}),
			...(loading.includes(str(t)) ? { loading: true } : {}),
			...(slots[str(t)] ? { slots: slots[str(t)] } : {}),
		})),
		clis: arr(raw.clis)
			.map(obj)
			.filter((c) => str(c.name))
			.map((c) => {
				const quota = str(c.quota);
				const state = str(c.quota_state);
				return {
					name: str(c.name),
					models: arr(c.models).map(str).filter(Boolean),
					quota,
					quotaState: (state === "pending" || state === "untracked"
						? state
						: quota
							? "known"
							: "untracked") as CLIQuotaState,
					signedIn: !/signed out|not signed in|unauthenticated/i.test(quota),
				};
			}),
		fallbackJobs: arr(raw.fallback_jobs)
			.map(obj)
			.filter((j) => str(j.quota_switch))
			.map((j) => ({
				target: str(j.target),
				number: num(j.number),
				title: str(j.title),
				quotaSwitch: str(j.quota_switch),
			})),
		log: lines(raw.recent_logs),
	};
}

/**
 * Per-target live counts for the sidebar, from status, and
 * each target's scheduled tasks when a task_list response is given.
 */
export function summarizeProjects(
	status: ProjectStatus,
	tasks?: unknown,
): ProjectSummary[] {
	// project_status counts each project's running and waiting entries, so
	// the list never reads every job to count them (#1657).
	return status.targets.map((t) => ({
		name: t.name,
		issues: t.issues,
		...(t.manual ? { manual: true } : {}),
		running: t.running ?? 0,
		waiting: t.waiting ?? 0,
		...(t.loading ? { loading: true } : {}),
		...(t.slots ? { slots: t.slots } : {}),
		...(tasks === undefined
			? {}
			: { scheduled: projectSchedules(tasks, t.name).length }),
	}));
}

/** How work reaches a project (#1307). */
export type ProjectMode = "watch" | "manual";

/** A project's mode override: its own mode, or inherit the shared mode. */
export type ProjectModeChoice = ProjectMode | "inherit";

/** The issue discovery menu's label for a project's effective mode. */
export function projectModeLabel(mode: ProjectMode): string {
	return mode === "manual"
		? "Issue discovery: Manual (no issue watching)"
		: "Issue discovery: Watch";
}

/**
 * The override that picking mode stores for a project (#1461): none when it
 * is the shared defaultMode, so the project keeps following the shared mode,
 * else mode itself.
 */
export function projectModeOverride(
	mode: ProjectMode,
	defaultMode: ProjectMode,
): ProjectModeChoice {
	return mode === defaultMode ? "inherit" : mode;
}

/**
 * The project modes, as every issue discovery picker offers them. The
 * selected one is the project's effective mode (#1461).
 */
export const PROJECT_MODES: {
	value: ProjectMode;
	label: string;
	hint: string;
}[] = [
	{
		value: "watch",
		label: "Watch issues",
		hint: "Pick up open issues matching the filter",
	},
	{
		value: "manual",
		label: "Manual: only what I queue",
		hint: "No issue watching; queued work, schedules and agent tools only",
	},
];

/** A project's issue count as the board shows it: "manual" in manual mode. */
export function issueCountLabel(t: ProjectTarget): string {
	return t.manual ? "manual" : String(t.issues);
}

/** The board header's open-issue chip (#1434): the total across the board's
 * watched projects, with each project's count in the tooltip. Manual projects
 * add nothing to the total; they show "manual" in the tooltip. Null when no
 * project on the board is watched or counted yet. */
export function issueSummary(
	all: ProjectTarget[],
	names: string[],
): { label: string; title: string } | null {
	const wanted = new Set(names.map((n) => n.toLowerCase()));
	const shown = all.filter((t) => wanted.has(t.name.toLowerCase()));
	const counted = shown.filter((t) => !t.manual && !t.loading);
	if (!counted.length) return null;
	const total = counted.reduce((sum, t) => sum + t.issues, 0);
	return {
		label: `${total} open ${total === 1 ? "issue" : "issues"}`,
		title: shown
			.filter((t) => !t.loading)
			.map((t) => `${t.name}: ${issueCountLabel(t)}`)
			.join("\n"),
	};
}

export function isRunning(status: JobStatus): boolean {
	return status === "active" || status === "stopping";
}

export function isWaiting(status: JobStatus): boolean {
	return status === "waiting" || status === "paused" || status === "queued";
}

const STATUS_ORDER: Record<JobStatus, number> = {
	active: 0,
	stopping: 0,
	failed: 1,
	waiting: 2,
	paused: 3,
	queued: 4,
	complete: 5,
};

/** Orders jobs with running and errored jobs first, then newest first. */
export function sortJobs(jobs: ProjectJob[]): ProjectJob[] {
	return [...jobs].sort(
		(a, b) =>
			STATUS_ORDER[a.status] - STATUS_ORDER[b.status] ||
			b.startedAt.localeCompare(a.startedAt),
	);
}

const STATE_LABELS: Record<BoardFilter, string> = {
	scheduled: "Scheduled",
	starting: "Starting",
	paused: "Paused",
	running: "Running",
	done: "Done",
	failed: "Failed",
};

export function stateLabel(state: BoardFilter): string {
	return STATE_LABELS[state];
}

const PR_STATE_LABELS: Record<Exclude<PullRequestState, "">, string> = {
	draft: "Draft pull request",
	open: "Open pull request",
	merged: "Merged pull request",
};

/** The hover text of a pull request's state icon. */
export function pullRequestStateLabel(state: PullRequestState): string {
	return state ? PR_STATE_LABELS[state] : "Pull request";
}

export const LIFECYCLE_STEPS = [
	"Claimed",
	"Branch + draft PR",
	"Implementing",
	"Ready for review",
	"CI",
	"Merged",
] as const;

/**
 * The lifecycle step a job is on (0-based) and whether it finished, derived
 * from its state and the system events it has emitted. The pull request's
 * state, which the board's PR icon shows, sets the lowest step it can be on.
 */
export function lifecycleStep(detail: JobDetail): {
	step: number;
	done: boolean;
} {
	const { job, events } = detail;
	if (job.prState === "merged") return { step: 5, done: true };
	if (job.status === "complete" && job.pr > 0) return { step: 5, done: true };
	let step = job.prState === "open" ? 4 : job.pr > 0 ? 1 : 0;
	for (const e of events) {
		if (e.kind === "system") {
			const t = e.text.toLowerCase();
			if (t.includes("merged")) return { step: 5, done: true };
			if (/\bci\b|checks?\b/.test(t)) step = Math.max(step, 4);
			else if (t.includes("ready")) step = Math.max(step, 3);
			else if (/\bpr\b|pull request|branch/.test(t)) step = Math.max(step, 1);
		} else if (step >= 1 && e.kind !== "comment_relay") {
			step = Math.max(step, 2);
		}
	}
	return { step, done: false };
}

/** Whether a raw output line is a stream-json heartbeat with nothing to read. */
export function isHeartbeatLine(line: string): boolean {
	if (!line.includes("heartbeat")) return false;
	try {
		const raw = obj(JSON.parse(line));
		return raw.type === "tool_progress" && raw.heartbeat === true;
	} catch {
		return false;
	}
}

/** The prompt chat's request for a summary of a job's session log. */
export function summarizePrompt(job: Pick<ProjectJob, "repo" | "number">) {
	return `Summarize the current session log of work on ${job.repo}#${job.number}`;
}

export function githubURL(repo: string, kind: "issues" | "pull", n: number) {
	return `https://github.com/${repo}/${kind}/${n}`;
}

/** A compact "14m" / "3h" / "2d" age for an RFC 3339 timestamp. */
export function age(iso: string, now = Date.now()): string {
	const t = Date.parse(iso);
	if (Number.isNaN(t)) return "";
	const s = Math.max(0, Math.round((now - t) / 1000));
	if (s < 60) return `${s}s`;
	if (s < 3600) return `${Math.floor(s / 60)}m`;
	if (s < 86400) return `${Math.floor(s / 3600)}h`;
	return `${Math.floor(s / 86400)}d`;
}

/** Splits a unified diff into lines tagged by kind for coloring. */
export function diffLines(
	diff: string,
): { text: string; kind: "add" | "del" | "hunk" | "ctx" }[] {
	return diff.split("\n").map((text) => {
		if (text.startsWith("@@")) return { text, kind: "hunk" };
		if (text.startsWith("+") && !text.startsWith("+++"))
			return { text, kind: "add" };
		if (text.startsWith("-") && !text.startsWith("---"))
			return { text, kind: "del" };
		return { text, kind: "ctx" };
	});
}

// Input fields that name what a tool call acts on, most telling first.
const TOOL_SUMMARY_FIELDS = [
	"command",
	"cmd",
	"file_path",
	"path",
	"pattern",
	"url",
	"query",
	"description",
	"prompt",
];

/** A one-line summary of a tool call: its name and what it acts on. */
export function toolCallSummary(name: string, input: unknown): string {
	let detail = "";
	if (typeof input === "string") detail = input;
	else if (input && typeof input === "object") {
		const fields = input as Raw;
		const key = TOOL_SUMMARY_FIELDS.find(
			(k) => typeof fields[k] === "string" && fields[k],
		);
		detail = key
			? String(fields[key])
			: Object.keys(fields).length
				? JSON.stringify(fields)
				: "";
	}
	detail = detail.replace(/\s+/g, " ").trim();
	return detail ? `${name} ${detail}` : name;
}

export function diffStat(diff: string): { added: number; removed: number } {
	let added = 0;
	let removed = 0;
	for (const l of diffLines(diff)) {
		if (l.kind === "add") added++;
		else if (l.kind === "del") removed++;
	}
	return { added, removed };
}

/**
 * The GitHub page of a watch target: an OWNER/REPO target's repository, or
 * the repository, project board, or Discussions URL a target is written as.
 */
export function targetURL(target: string): string {
	return target.startsWith("https://")
		? target
		: `https://github.com/${target}`;
}

/** A watch target's GitHub page, as the board header's details link it (#1724). */
export interface TargetLink {
	/** What the page is: the target's repository, project board or Discussions. */
	kind: "Repository" | "Project" | "Discussions";
	/** The link's text: OWNER/REPO, or the board's path on github.com. */
	label: string;
	href: string;
	/** The repository's issues matching the filter; empty for a board. */
	issues: string;
	/** The repository's pull requests; empty for a board. */
	pulls: string;
}

/** The OWNER/REPO an OWNER/REPO or repository URL target names, else "". */
function targetRepo(target: string): string {
	const path = target
		.replace(/^https:\/\/github\.com\//, "")
		.replace(/\/+$/, "");
	return /^[^/\s]+\/[^/\s]+$/.test(path) ? path : "";
}

/**
 * The GitHub issue search for a repository and a Code Loop issue filter.
 * GitHub's issues page replaces its default `is:issue is:open` with q, so
 * those come back unless the filter picks its own state or type.
 */
export function issueSearchURL(repo: string, filter: string): string {
	const terms = filter.trim() ? filter.trim().split(/\s+/) : [];
	if (!terms.some((t) => /^-?(is:(open|closed)|state:)/i.test(t)))
		terms.unshift("is:open");
	if (!terms.some((t) => /^-?(is:(issue|pr|pull-request)|type:)/i.test(t)))
		terms.unshift("is:issue");
	return `https://github.com/${repo}/issues?q=${encodeURIComponent(terms.join(" "))}`;
}

/**
 * Where a watch target lives on GitHub (#1724): its repository, with its
 * issues matching filter and its pull requests, or the project board or
 * Discussions URL it is written as.
 */
export function targetLink(target: string, filter: string): TargetLink {
	const repo = targetRepo(target);
	if (repo)
		return {
			kind: "Repository",
			label: repo,
			href: `https://github.com/${repo}`,
			issues: issueSearchURL(repo, filter),
			pulls: `https://github.com/${repo}/pulls`,
		};
	const href = targetURL(target);
	return {
		kind: /\/discussions(\/|$)/.test(href) ? "Discussions" : "Project",
		label: href.replace(/^https:\/\/github\.com\//, ""),
		href,
		issues: "",
		pulls: "",
	};
}

/**
 * A watch target's short name, for a card with little room (#1647): an
 * OWNER/REPO target's repository name, or the repository or owner a GitHub
 * URL target names. The full target goes in the card's tooltip.
 */
export function shortProjectName(target: string): string {
	const parts = target
		.replace(/^https:\/\/github\.com\//, "")
		.split("/")
		.filter(Boolean);
	if (parts[0] === "orgs" || parts[0] === "users")
		return parts[1] && parts[3] ? `${parts[1]} #${parts[3]}` : target;
	return parts[1] || parts[0] || target;
}

export function encodeProject(name: string): string {
	return encodeURIComponent(name);
}

/**
 * The board path of target: under its owning agent's Code Loop, or
 * under System → Watches for a runtime watch no agent owns.
 */
export function projectPath(owner: string, target: string): string {
	return owner
		? `/agents/${encodeURIComponent(owner)}/projects/${encodeProject(target)}`
		: `/system/watches/${encodeProject(target)}`;
}

export function jobPath(owner: string, target: string, number: number): string {
	return `${projectPath(owner, target)}/jobs/${number}`;
}

export interface ScheduleRun {
	fireTime: string;
	reason: string;
	status: string;
	summary: string;
	durationMS: number;
}

/** A project's scheduled prompt: an Aviary task of type `project`. */
export interface ProjectSchedule extends TriggerFields {
	/** The task's `agent/task` key. */
	id: string;
	agent: string;
	name: string;
	project: string;
	/** Overrides the project agent's model for the task's runs; empty uses the agent's own. */
	model: string;
	prompt: string;
	/** The model-written summary of the prompt; empty until Aviary generates one. */
	summary: string;
	enabled: boolean;
	/** Whether runs try the task's compiled script in the clone before the model. */
	precompile: boolean;
	/** Whether the task has a compiled script, its prompt having passed the determinism gate. */
	compiled: boolean;
	trigger: ScheduleTrigger;
	description: string;
	nextRun: string;
	/** Most recent first, at most 20. */
	history: ScheduleRun[];
}

function normalizeTrigger(raw: Record<string, unknown>): ScheduleTrigger {
	const t = str(raw.trigger_type);
	if ((TRIGGERS as string[]).includes(t)) return t as ScheduleTrigger;
	if (str(raw.every)) return "interval";
	if (str(raw.days)) return "weekly";
	if (str(raw.at)) return "daily";
	if (str(raw.schedule)) return "cron";
	return "once";
}

export function normalizeSchedule(v: unknown): ProjectSchedule {
	const raw = obj(v);
	return {
		id: str(raw.id),
		agent: str(raw.agent_name) || str(raw.agent_id),
		name: str(raw.name),
		project: str(raw.project),
		model: str(raw.model),
		prompt: str(raw.prompt),
		summary: str(raw.summary),
		enabled: raw.enabled !== false,
		precompile: raw.precompile === true,
		compiled: raw.compiled === true,
		trigger: normalizeTrigger(raw),
		schedule: str(raw.schedule),
		every: str(raw.every),
		at: str(raw.at),
		days: str(raw.days),
		startAt: str(raw.start_at),
		timezone: str(raw.timezone),
		overlap: str(raw.overlap) === "skip" ? "skip" : "queue",
		missed: str(raw.missed) === "run_once" ? "run_once" : "skip",
		description: str(raw.description),
		nextRun: str(raw.next_run),
		history: arr(raw.history)
			.map((h) => {
				const run = obj(h);
				return {
					fireTime: str(run.fire_time),
					reason: str(run.reason),
					status: str(run.status),
					summary: str(run.summary),
					durationMS: num(run.duration_ms),
				};
			})
			.reverse(),
	};
}

/** The scheduled prompts of project from a task_list response. */
export function projectSchedules(
	v: unknown,
	project: string,
): ProjectSchedule[] {
	return arr(v)
		.filter((t) => str(obj(t).type) === "project")
		.map(normalizeSchedule)
		.filter((s) => s.project === project)
		.sort((a, b) => a.name.localeCompare(b.name));
}

export interface UpcomingRun {
	id: string;
	name: string;
	project: string;
	at: string;
	/** What the task does, for the chip's tooltip; see withRunSummaries. */
	summary?: string;
}

/**
 * runs with each one's task summary from schedules, the project tasks
 * task_list returned, for the "Up next" chips' tooltips.
 */
export function withRunSummaries(
	runs: UpcomingRun[],
	schedules: ProjectSchedule[],
): UpcomingRun[] {
	const byID = new Map(schedules.map((s) => [s.id, s]));
	return runs.map((run) => {
		const schedule = byID.get(run.id);
		if (!schedule) return run;
		const summary = taskSummary({
			type: "project",
			prompt: schedule.prompt,
			summary: schedule.summary,
		}).text;
		return summary ? { ...run, summary } : run;
	});
}

/**
 * How far ahead the "Up next" strip looks: it lists only fires due within
 * this window, so it shows what is about to run rather than the whole day.
 */
export const UP_NEXT_WINDOW_MS = 5 * 60_000;

/**
 * The runs the "Up next" strip shows at now: those due after now and within
 * windowMs of it. Checked against a ticking clock, a run joins the strip as it
 * enters the window and leaves once its time passes, between polls.
 */
export function upNextRuns(
	runs: UpcomingRun[],
	now: number,
	windowMs = UP_NEXT_WINDOW_MS,
): UpcomingRun[] {
	return runs.filter((r) => {
		const t = Date.parse(r.at);
		return t > now && t - now <= windowMs;
	});
}

/**
 * The upcoming runs as the "Up next" strip shows them: each task's soonest
 * fire only, soonest first, so a task that fires every minute takes one chip
 * and leaves room for other tasks.
 */
export function normalizeUpcoming(v: unknown): UpcomingRun[] {
	const runs = new Map<string, UpcomingRun>();
	for (const u of arr(v)) {
		const raw = obj(u);
		const run = {
			id: str(raw.task_id),
			name: str(raw.name),
			project: str(raw.project),
			at: str(raw.at),
		};
		const prev = runs.get(run.id);
		if (!prev || Date.parse(run.at) < Date.parse(prev.at))
			runs.set(run.id, run);
	}
	return [...runs.values()].sort((a, b) => Date.parse(a.at) - Date.parse(b.at));
}

/**
 * What a waiting or paused job waits on, as the engine recorded it, with the
 * time left until a scheduled wakeup; empty when it records no reason.
 */
export function waitText(
	job: Pick<ProjectJob, "waitingReason" | "wakeAt">,
	now = Date.now(),
): string {
	if (!job.waitingReason) return "";
	const wake = Date.parse(job.wakeAt);
	return Number.isNaN(wake) || wake <= now
		? job.waitingReason
		: `${job.waitingReason} · wakes ${until(job.wakeAt, now)}`;
}

/** A compact "in 14m" / "in 3h" countdown to an RFC 3339 timestamp. */
export function until(iso: string, now = Date.now()): string {
	const t = Date.parse(iso);
	if (Number.isNaN(t)) return "";
	if (t <= now) return "now";
	return `in ${age(new Date(now - (t - now)).toISOString(), now)}`;
}

const ACTIVE_RUNS = ["queued", "running", "retrying"];

/** The schedule's run in flight: its latest run while it is not done. */
export function activeScheduleRun(
	s: Pick<ProjectSchedule, "history">,
): ScheduleRun | undefined {
	const latest = s.history[0];
	return latest && ACTIVE_RUNS.includes(latest.status) ? latest : undefined;
}

/**
 * What a schedule's card says about its next run. Paused and queued, a fire
 * waiting on the overlap policy for the run in flight, take the place of its
 * time. The scheduler reports no next run for a one-time trigger once it
 * fires, so while that run is in flight the card says it is running rather
 * than that nothing is next; "none" means it has finished and nothing else
 * is scheduled.
 */
export type ScheduleNext =
	| { kind: "paused" }
	| { kind: "queued" }
	| { kind: "next"; at: string }
	| { kind: "running" }
	| { kind: "none" };

export function scheduleNext(
	s: Pick<ProjectSchedule, "enabled" | "nextRun" | "history">,
	entry?: ScheduleEntry,
): ScheduleNext {
	if (!s.enabled || entry?.nextRun?.paused) return { kind: "paused" };
	const active = s.history.filter((r) => ACTIVE_RUNS.includes(r.status));
	const waiting = active.some((r) => r.status !== "running");
	if (entry?.nextRun?.queued || (waiting && active.length > 1))
		return { kind: "queued" };
	const at = s.nextRun || entry?.nextRun?.at;
	if (at) return { kind: "next", at };
	if (activeScheduleRun(s) || scheduleRunning(entry))
		return { kind: "running" };
	return { kind: "none" };
}

/** Whether a schedule's board entry has a run in flight. */
export function scheduleRunning(entry?: ScheduleEntry): boolean {
	return entry?.state === "starting" || entry?.state === "running";
}

/** A schedule's last finished run as its card shows it. */
export interface LastRun {
	result: RunResult | "";
	/** When it ended, or fired when the scheduler does not say. */
	at: string;
	summary: string;
	status: string;
	/** The run's job number on the board, when the board has it. */
	number?: number;
}

// Fires the overlap or missed-run policy dropped: they never ran.
const DROPPED_FIRES = ["skipped", "missed"];

/**
 * A schedule's last finished run of any trigger, scheduled, manual or a
 * catch-up: the newer of its board entry's and the scheduler history's, so a
 * run the board has not caught up with still counts. Fires the overlap or
 * missed-run policy dropped are not runs.
 */
export function scheduleLastRun(
	s: Pick<ProjectSchedule, "history">,
	entry?: ScheduleEntry,
): LastRun | undefined {
	const run = entry?.lastRun;
	const board: LastRun | undefined = run && {
		result: run.result,
		at: run.finishedAt || run.startedAt,
		summary: run.summary,
		status: run.status,
		number: run.number,
	};
	const fire = s.history.find(
		(r) => finishedScheduleRun(r) && !DROPPED_FIRES.includes(r.status),
	);
	const history = fire && finishedScheduleRun(fire);
	if (!board || !history) return board ?? history;
	return Date.parse(history.at) > Date.parse(board.at) ? history : board;
}

/** A history entry as a finished run, or undefined while it is in flight. */
export function finishedScheduleRun(run: ScheduleRun): LastRun | undefined {
	if (ACTIVE_RUNS.includes(run.status)) return undefined;
	return {
		result: historyResult(run),
		at: run.fireTime,
		summary: firstLine(run.summary),
		status: run.status,
	};
}

// A history summary's fallback note, as core's scheduler appends it.
const FALLBACK_NOTE = "fell back to the model";

function historyResult(run: ScheduleRun): RunResult | "" {
	switch (run.status) {
		case "completed":
			return run.summary.includes(FALLBACK_NOTE) ? "fallback" : "succeeded";
		case "failed":
		case "canceled":
			return "failed";
	}
	return "";
}

function firstLine(text: string): string {
	return (
		text
			.split("\n")
			.map((l) => l.trim())
			.find(Boolean) ?? ""
	);
}

/** A run result's mark: ✓ succeeded, ✖ failed, ⚠ fell back to the model. */
export function runResultIcon(result: RunResult | ""): string {
	switch (result) {
		case "succeeded":
			return "✓";
		case "failed":
			return "✖";
		case "fallback":
			return "⚠";
	}
	return "•";
}

/** A run result's text color. */
export function runResultClass(result: RunResult | ""): string {
	switch (result) {
		case "succeeded":
			return "text-green-500";
		case "failed":
			return "text-red-500";
		case "fallback":
			return "text-amber-500";
	}
	return "text-gray-400";
}

/** A run result in words. */
export function runResultLabel(result: RunResult | ""): string {
	switch (result) {
		case "succeeded":
			return "Succeeded";
		case "failed":
			return "Failed";
		case "fallback":
			return "Fell back to the model";
	}
	return "";
}

/** A next fire as "in 3m (10:20)", in the browser's zone. */
export function nextRunText(iso: string, now = Date.now()): string {
	const t = Date.parse(iso);
	if (Number.isNaN(t)) return "";
	const clock = new Date(t).toLocaleTimeString(undefined, {
		hour: "2-digit",
		minute: "2-digit",
	});
	return `${until(iso, now)} (${clock})`;
}

/** The board entry of a schedule, if the board has its runs. */
export function scheduleJob(
	jobs: ProjectJob[],
	scheduleID: string,
): ProjectJob | undefined {
	let latest: ProjectJob | undefined;
	for (const job of jobs) {
		if (!job.scheduled || job.scheduleID !== scheduleID) continue;
		if (!latest || job.number > latest.number) latest = job;
	}
	return latest;
}

/** A box of the board's list, in the order it shows. */
export type BoardItem =
	| { kind: "schedule"; schedule: ProjectSchedule }
	| { kind: "job"; job: ProjectJob };

/** When a run started, in milliseconds, or 0 when it does not say. */
function startedMS(iso: string | undefined): number {
	const t = Date.parse(iso || "");
	return Number.isNaN(t) ? 0 : t;
}

/**
 * Orders the board's list (#2139): running work first, scheduled cards with a
 * run in flight among the running jobs, most recently started first; then the
 * waiting, paused and queued jobs; then the idle scheduled cards by their next
 * run, soonest first, with paused cards and cards with no next run last (#1207);
 * then the failed and finished jobs. A card moves into the running group when
 * its run starts and back among the idle cards when it ends, as its entry
 * changes, without a reload.
 */
export function boardItems(
	schedules: ProjectSchedule[],
	entries: ProjectJob[],
	jobs: ProjectJob[],
): BoardItem[] {
	type Card = { schedule: ProjectSchedule; at: number; started?: number };
	const running: Card[] = [];
	const idle: Card[] = [];
	for (const schedule of schedules) {
		const job = scheduleJob(entries, schedule.id);
		const entry = job?.schedule;
		// The card's own rule for a run in flight: its entry's state, or its
		// latest history run while the board has no entry for it.
		if (scheduleRunning(entry)) {
			running.push({ schedule, at: 0, started: startedMS(job?.startedAt) });
			continue;
		}
		const active = !entry && activeScheduleRun(schedule);
		if (active) {
			running.push({ schedule, at: 0, started: startedMS(active.fireTime) });
			continue;
		}
		const paused = !schedule.enabled || entry?.nextRun?.paused;
		const at = Date.parse(schedule.nextRun || entry?.nextRun?.at || "");
		idle.push({ schedule, at: paused || Number.isNaN(at) ? Infinity : at });
	}
	// Ties, as between untimed cards, keep their name order.
	idle.sort((a, b) => (a.at === b.at ? 0 : a.at < b.at ? -1 : 1));
	const schedule = (c: Card): BoardItem => ({
		kind: "schedule",
		schedule: c.schedule,
	});
	const job = (j: ProjectJob): BoardItem => ({ kind: "job", job: j });
	const live: { item: BoardItem; started: number }[] = [
		...running.map((c) => ({ item: schedule(c), started: c.started ?? 0 })),
		...jobs
			.filter((j) => isRunning(j.status))
			.map((j) => ({ item: job(j), started: startedMS(j.startedAt) })),
	];
	// Stable, so equal start times keep the jobs' and cards' own order.
	live.sort((a, b) => b.started - a.started);
	return [
		...live.map((l) => l.item),
		...jobs.filter((j) => isWaiting(j.status)).map(job),
		...idle.map(schedule),
		...jobs
			.filter((j) => !isRunning(j.status) && !isWaiting(j.status))
			.map(job),
	];
}

/** The dot color of a schedule run's status. */
export function scheduleRunDot(status: string): string {
	switch (status) {
		case "completed":
			return "bg-green-500";
		case "failed":
			return "bg-red-500";
		case "running":
		case "queued":
		case "retrying":
			return "bg-blue-500";
		default:
			return "bg-gray-400";
	}
}

/** A schedule fire time as "Tue, Nov 21, 02:00" in the browser's zone. */
export function formatFire(iso: string): string {
	const t = Date.parse(iso);
	return Number.isNaN(t)
		? iso
		: new Date(t).toLocaleString(undefined, {
				weekday: "short",
				month: "short",
				day: "numeric",
				hour: "2-digit",
				minute: "2-digit",
			});
}

/** The schedule's trigger in words, as the scheduler describes it. */
export function triggerSummary(s: ProjectSchedule): string {
	if (s.description) return s.description;
	const zone = ` (${s.timezone || "Local"})`;
	switch (s.trigger) {
		case "once":
			return s.startAt ? `once at ${formatFire(s.startAt)}` : "once";
		case "interval":
			return `every ${s.every}${zone}`;
		case "daily":
			return `daily at ${s.at}${zone}`;
		case "weekly":
			return `weekly on ${s.days} at ${s.at}${zone}`;
		case "cron":
			return `cron ${s.schedule}${zone}`;
	}
}

/** Whether a schedule matches the board's search text. */
export function scheduleMatches(s: ProjectSchedule, search: string): boolean {
	const q = search.trim().toLowerCase();
	if (!q) return true;
	return [s.id, s.name, s.prompt, s.summary, triggerSummary(s)].some((f) =>
		f.toLowerCase().includes(q),
	);
}

/** The skills the board's Queue menu queues jobs for (#1095). */
export type QueueSkill = "gh-fix" | "gh-safe-merge" | "gh-discuss";

/** One row of the safe-merge or gh-discuss picker. */
export interface QueueCandidate {
	number: number;
	title: string;
	author: string;
	url: string;
	/** The job that already owns it, which it cannot be queued beside. */
	ownedBy: string;
	/** Pull requests: passing, failing, pending or none. */
	ci: string;
	/** Pull requests: approved, changes_requested, review_required or none. */
	review: string;
	/** Pull requests: mergeable, conflicting or unknown. */
	mergeable: string;
	draft: boolean;
	/** Discussions: its category and reply count. */
	category: string;
	comments: number;
	answered: boolean;
}

/**
 * project_queue_candidates' rows, pull requests or Discussion threads, or the
 * notice saying why they could not be listed.
 */
export function normalizeQueueCandidates(v: unknown): {
	candidates: QueueCandidate[];
	noMerge: boolean;
	repository: string;
	unavailable: string;
} {
	const raw = obj(v);
	const rows = Array.isArray(raw.pull_requests)
		? raw.pull_requests
		: arr(raw.discussions);
	return {
		noMerge: raw.no_merge === true,
		repository: str(raw.repository),
		unavailable: str(raw.unavailable),
		candidates: rows.map((row) => {
			const r = obj(row);
			return {
				number: num(r.number),
				title: str(r.title),
				author: str(r.author),
				url: str(r.url),
				ownedBy: str(r.owned_by),
				ci: str(r.ci),
				review: str(r.review),
				mergeable: str(r.mergeable),
				draft: r.draft === true,
				category: str(r.category),
				comments: num(r.comments),
				answered: r.answered === true,
			};
		}),
	};
}

/** What project_job_queue did with one number. */
export interface QueueResult {
	number: number;
	queued: boolean;
	ownedBy: string;
	reason: string;
	position: number;
}

export function normalizeQueueResults(v: unknown): QueueResult[] {
	return arr(obj(v).results).map((row) => {
		const r = obj(row);
		return {
			number: num(r.number),
			queued: r.queued === true,
			ownedBy: str(r.owned_by),
			reason: str(r.reason),
			position: num(r.position),
		};
	});
}

/**
 * Parses the issue numbers typed into the gh-fix picker: numbers separated by
 * commas or spaces, each with an optional leading "#".
 */
export function parseIssueNumbers(text: string): number[] {
	const numbers: number[] = [];
	for (const part of text.split(/[\s,]+/)) {
		const n = Number(part.replace(/^#/, ""));
		if (Number.isInteger(n) && n > 0 && !numbers.includes(n)) numbers.push(n);
	}
	return numbers;
}
