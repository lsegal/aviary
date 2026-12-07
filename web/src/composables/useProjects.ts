import { nextTick, onMounted, onUnmounted, type Ref, ref, watch } from "vue";
import { markBoardLoad } from "../lib/boardTiming";
import {
	applyJobListRead,
	BOARD_JOB_KINDS,
	BOARD_STATES,
	type BoardState,
	type JobDetail,
	type JobListState,
	normalizeJobDetail,
	normalizeStatus,
	normalizeUpcoming,
	type ProjectJob,
	type ProjectSchedule,
	type ProjectStatus,
	parseToolJSON,
	projectSchedules,
	sortJobs,
	type UpcomingRun,
	withRunSummaries,
} from "../lib/projects";
import { useSettingsStore } from "../stores/settings";
import {
	onProjectUpdated,
	PROJECT_EVENT_BATCH_MS,
	projectList,
	projectListAvailable,
	readProjectListFrom,
	refreshProjectList,
} from "./projectListStore";
import { useMCP } from "./useMCP";

/** How often the board and run view re-read the engine, in milliseconds. */
export const PROJECTS_POLL_MS = 2_000;
/** Lines of terminal output shown on a board card. */
export const CARD_OUTPUT_LINES = 12;
/** Latest transcript events read for a board card's rich output. */
export const CARD_OUTPUT_EVENTS = 40;
export const JOBS_PAGE_SIZE = 12;
// project_job_list's page size when the board reads every job at once.
const ALL_JOBS_LIMIT = 1_000;

// Polls fn every interval while the component is mounted, without
// overlapping calls, and pauses while the tab is hidden.
function usePoll(fn: () => Promise<void>, interval: number) {
	let timer: ReturnType<typeof setTimeout> | null = null;
	let stopped = false;

	async function tick() {
		if (stopped) return;
		if (document.visibilityState !== "hidden") {
			await fn().catch(() => {});
		}
		if (!stopped) timer = setTimeout(tick, interval);
	}

	onMounted(() => {
		stopped = false;
		void tick();
	});
	onUnmounted(() => {
		stopped = true;
		if (timer) clearTimeout(timer);
	});
	return { refresh: fn };
}

/**
 * The watched projects and their live counts, shared by every view that
 * lists them, polled every interval and kept live by /api/ws project events.
 * With withSchedules it also counts each project's scheduled tasks.
 */
export function useProjectList(interval = 10_000, withSchedules = false) {
	const { callTool } = useMCP();
	const release = readProjectListFrom(callTool, withSchedules);
	onUnmounted(release);
	const { refresh } = usePoll(refreshProjectList, interval);
	return { projects: projectList, available: projectListAvailable, refresh };
}

// The job lists and statuses read in this browser session, by their request,
// shared by every board and kept when one unmounts: returning to a board
// shows its last jobs at once while they are read again, and that read costs
// only what changed since (#2551). The least recently read go first.
const boardLists = new Map<string, JobListState>();
const boardStatuses = new Map<string, ProjectStatus>();
const BOARD_CACHE_SIZE = 32;

function remember<T>(cache: Map<string, T>, key: string, value: T) {
	cache.delete(key);
	cache.set(key, value);
	for (const oldest of cache.keys()) {
		if (cache.size <= BOARD_CACHE_SIZE) break;
		cache.delete(oldest);
	}
}

/** Forgets every board read in this session, for tests. */
export function clearBoardCache() {
	boardLists.clear();
	boardStatuses.clear();
}

/**
 * The live status and one page of the jobs of a set of projects, with their
 * recent output: one project's board, or an agent's board of all its
 * projects. No projects means an empty board. A non-empty search narrows the
 * jobs to those with the text in any field, including their output, and
 * total then counts only the matches. In kanban mode it reads every job in
 * the filter instead, without their output. A schedule is one entry, never a
 * job per fire, and lists only while it is in a job state, so a finished run
 * is never done. With withSchedules, a project's board reads its schedules'
 * entries apart from the jobs, as scheduleEntries, for its scheduled cards.
 */
export function useProjectBoard(
	targets: Ref<string[]>,
	states: Ref<BoardState[]>,
	search: Ref<string> = ref(""),
	kanban: Ref<boolean> = ref(false),
	withSchedules: Ref<boolean> = ref(false),
) {
	const { callTool } = useMCP();
	const status = ref<ProjectStatus | null>(null);
	const jobs = ref<ProjectJob[]>([]);
	const total = ref(0);
	/** The jobs in the current filter before the search narrowed them. */
	const unfilteredTotal = ref(0);
	const page = ref(0);
	const error = ref("");
	const loading = ref(true);
	/** The board entries of the projects' schedules, one per schedule. */
	const scheduleEntries = ref<ProjectJob[]>([]);

	// A poll that finds a list unchanged since its last read keeps what it
	// shows rather than re-reading and re-rendering it (#1657). A poll that
	// finds it changed reads only the entries added or changed and the keys
	// removed since, and applies them in place, so the cards of unchanged
	// jobs keep their objects and don't re-render (#1661).
	type ListRequest = { key: string; args: Record<string, unknown> };
	function listRequest(args: Record<string, unknown>): ListRequest {
		return { key: JSON.stringify(args), args };
	}
	async function readList({ key, args }: ListRequest): Promise<JobListState> {
		// The read is a delta against this state, whatever another board
		// caches while it is under way.
		const last = boardLists.get(key);
		const parsed = parseToolJSON(
			await callTool("project_job_list", {
				...args,
				revision: last?.revision ?? "new",
				delta: true,
			}),
		);
		const next = applyJobListRead(last, parsed);
		if (next.revision) remember(boardLists, key, next);
		return next;
	}

	function jobsRequest(): ListRequest {
		// The kanban view lays every job out in its state's column, so it
		// reads them all instead of one page. A list card shows its job's
		// latest output, which the list carries, so a board load is one
		// request however many cards it shows (#1657); kanban cards show
		// none.
		const all = kanban.value;
		return listRequest({
			targets: targets.value,
			// Naming every job state leaves out schedules between runs.
			states: states.value.length ? states.value : BOARD_STATES,
			kinds: withSchedules.value ? BOARD_JOB_KINDS : undefined,
			query: search.value.trim() || undefined,
			offset: all ? 0 : page.value * JOBS_PAGE_SIZE,
			limit: all ? ALL_JOBS_LIMIT : JOBS_PAGE_SIZE,
			output_lines: all ? undefined : CARD_OUTPUT_LINES,
			output_events: all ? undefined : CARD_OUTPUT_EVENTS,
		});
	}

	function schedulesRequest(): ListRequest {
		// A scheduled card shows its run's output only while it runs; the
		// list carries it for those entries alone.
		return listRequest({
			targets: targets.value,
			kinds: ["schedule"],
			limit: ALL_JOBS_LIMIT,
			output_lines: kanban.value ? undefined : CARD_OUTPUT_LINES,
			output_events: kanban.value ? undefined : CARD_OUTPUT_EVENTS,
		});
	}

	// What the board shows now, so an unchanged list is left as it is.
	let shownJobs: JobListState | null = null;
	let shownEntries: JobListState | null = null;
	function showJobs(list: JobListState | null) {
		if (list === shownJobs) return;
		shownJobs = list;
		jobs.value = list ? sortJobs(list.jobs) : [];
		total.value = list?.total ?? 0;
		unfilteredTotal.value = list?.unfilteredTotal ?? 0;
	}
	function showEntries(list: JobListState | null) {
		if (list === shownEntries) return;
		shownEntries = list;
		scheduleEntries.value = list?.jobs ?? [];
	}

	// Shows what this session last read of the board, if anything, before
	// it is read again. Another project's jobs never stand in for it.
	let shownTargets = "";
	function showCached() {
		const key = targets.value.join(" ");
		const moved = key !== shownTargets;
		shownTargets = key;
		const list = boardLists.get(jobsRequest().key);
		if (list || moved) showJobs(list ?? null);
		const entries = withSchedules.value
			? boardLists.get(schedulesRequest().key)
			: undefined;
		if (entries || moved || !withSchedules.value) showEntries(entries ?? null);
		status.value = boardStatuses.get(key) ?? status.value;
		if (list) loading.value = false;
	}
	showCached();

	// Typing fires a load per keystroke, so only the latest one may land.
	let latest = 0;
	async function load() {
		const call = ++latest;
		const projects = targets.value;
		const key = projects.join(" ");
		if (!projects.length) {
			showJobs(null);
			showEntries(null);
			loading.value = false;
			return;
		}
		const current = () => key === targets.value.join(" ") && call === latest;
		// Each response shows as it arrives, so the jobs never wait for the
		// status or the schedules (#2551).
		async function loadStatus() {
			// The stat cards count the board's own projects, like its filters.
			const text = await callTool("project_status", { targets: projects });
			const next = normalizeStatus(parseToolJSON(text));
			remember(boardStatuses, key, next);
			if (current()) status.value = next;
		}
		async function loadJobs() {
			try {
				const list = await readList(jobsRequest());
				if (!current()) return;
				markBoardLoad("response");
				showJobs(list);
			} finally {
				if (current()) loading.value = false;
			}
			markBoardLoad("parsed");
			await nextTick();
			markBoardLoad("rendered");
		}
		async function loadEntries() {
			if (!withSchedules.value) return showEntries(null);
			const list = await readList(schedulesRequest());
			if (current()) showEntries(list);
		}
		markBoardLoad("start");
		const reads = await Promise.allSettled([
			loadStatus(),
			loadJobs(),
			loadEntries(),
		]);
		if (!current()) return;
		const failed = reads.find((read) => read.status === "rejected");
		const reason = failed?.reason ?? "";
		error.value = reason instanceof Error ? reason.message : String(reason);
	}

	const { refresh } = usePoll(load, PROJECTS_POLL_MS);

	// A job that changes in one of the board's projects shows at once rather
	// than at the next poll: /api/ws project-updated events, batched, read
	// the board's lists again, which costs only what changed (#1661).
	let liveTimer: ReturnType<typeof setTimeout> | null = null;
	const stopLive = onProjectUpdated((target) => {
		if (liveTimer || (target && !targets.value.includes(target))) return;
		liveTimer = setTimeout(() => {
			liveTimer = null;
			void refresh();
		}, PROJECT_EVENT_BATCH_MS);
	});
	onUnmounted(() => {
		stopLive();
		if (liveTimer) clearTimeout(liveTimer);
	});

	watch(
		[
			() => targets.value.join(" "),
			() => states.value.join(","),
			kanban,
			withSchedules,
		],
		() => {
			page.value = 0;
			loading.value = true;
			showCached();
			void refresh();
		},
	);
	// A new search starts on the first page of its matches; when the page is
	// already first, the page watcher stays quiet, so load here.
	watch(search, () => {
		if (page.value === 0) reload();
		else page.value = 0;
	});
	watch(page, reload);
	function reload() {
		showCached();
		void refresh();
	}

	async function action(
		tool:
			| "project_job_retry"
			| "project_job_stop"
			| "project_job_dismiss"
			| "project_job_clear",
		job: ProjectJob,
	) {
		await callTool(tool, { target: job.target, number: job.number });
		await refresh();
	}

	async function checkNow() {
		// One check reads every project, so a board of several asks once.
		const [target] = targets.value;
		await callTool(
			"project_refresh",
			targets.value.length === 1 ? { target } : {},
		);
		await refresh();
	}

	/** Opens GitHub's sign-in page in Aviary's browser. */
	async function signInToGitHub() {
		await callTool("project_github_signin", {});
		await refresh();
	}

	/** Reads GitHub through gh polling instead of Aviary's browser. */
	async function switchToPolling() {
		await callTool("project_github_use_polling", {});
		await refresh();
	}

	/** Imports the GitHub sign-in from a profile signed in elsewhere. */
	async function importProfile(profile: string) {
		await callTool("project_github_import", { profile });
		await refresh();
	}

	return {
		status,
		jobs,
		total,
		unfilteredTotal,
		page,
		error,
		loading,
		refresh,
		checkNow,
		signInToGitHub,
		switchToPolling,
		importProfile,
		scheduleEntries,
		retry: (job: ProjectJob) => action("project_job_retry", job),
		stop: (job: ProjectJob) => action("project_job_stop", job),
		/** Takes a schedule's failed last run off the Failed state. */
		dismiss: (job: ProjectJob) => action("project_job_dismiss", job),
		/** Clears a done or failed job from the board and job store (#1460). */
		clear: (job: ProjectJob) => action("project_job_clear", job),
	};
}

/** One job's state, typed event timeline and raw output, kept live. */
export function useProjectJob(target: Ref<string>, number: Ref<number>) {
	const { callTool } = useMCP();
	const detail = ref<JobDetail | null>(null);
	const error = ref("");
	// The footer names who may steer the job; the setting rarely changes, so
	// it is read once rather than polled.
	const allowedCommenters = ref<string[]>([]);
	onMounted(async () => {
		try {
			allowedCommenters.value = normalizeStatus(
				parseToolJSON(await callTool("project_status", {})),
			).allowedCommenters;
		} catch {
			// The footer still explains how to steer without the names.
		}
	});

	const { refresh } = usePoll(async () => {
		const key = `${target.value}#${number.value}`;
		try {
			const next = normalizeJobDetail(
				parseToolJSON(
					await callTool("project_job_get", {
						target: target.value,
						number: number.value,
						lines: -1,
						events: -1,
					}),
				),
			);
			if (key !== `${target.value}#${number.value}`) return;
			detail.value = next;
			error.value = "";
		} catch (e) {
			error.value = e instanceof Error ? e.message : String(e);
		}
	}, PROJECTS_POLL_MS);

	watch([target, number], () => {
		detail.value = null;
		void refresh();
	});

	async function action(tool: string) {
		await callTool(tool, { target: target.value, number: number.value });
		await refresh();
	}

	return {
		detail,
		error,
		allowedCommenters,
		refresh,
		retry: () => action("project_job_retry"),
		stop: () => action("project_job_stop"),
	};
}

/**
 * Next runs the board's "Up next" strip loads, and the most per schedule: one,
 * so a task that fires often doesn't push every other task out of the strip.
 * The strip shows only runs due within UP_NEXT_WINDOW_MS, which bounds it, so
 * the limit is a generous cap that keeps a task due soon from being cut off
 * by others due sooner.
 */
export const UP_NEXT_RUNS = 50;
export const UP_NEXT_PER_SCHEDULE = 1;

/**
 * The projects' scheduled prompts, kept live, with the next runs of the
 * board's projects for its "Up next" strip.
 */
export function useProjectSchedules(
	project: Ref<string>,
	targets: Ref<string[]>,
	interval = 5_000,
) {
	const { callTool } = useMCP();
	const schedules = ref<ProjectSchedule[]>([]);
	const upcoming = ref<UpcomingRun[]>([]);
	const agents = ref<string[]>([]);
	const error = ref("");
	const loaded = ref(false);
	// A refresh can overlap a poll; only the latest call's lists are shown,
	// so an older poll can't hide a task a later refresh found.
	let loadSeq = 0;

	const { refresh } = usePoll(async () => {
		const target = project.value;
		const projects = targets.value;
		const key = projects.join(" ");
		if (!projects.length) return;
		const seq = ++loadSeq;
		try {
			const [taskText, upcomingText, agentText] = await Promise.all([
				callTool("task_list", {}),
				// One project's board asks for that project's runs; a board of
				// several asks for every task's and keeps its projects' below.
				callTool("task_upcoming", {
					...(target ? { project: target } : {}),
					limit: UP_NEXT_RUNS,
					per_task: UP_NEXT_PER_SCHEDULE,
				}),
				agents.value.length ? Promise.resolve("") : callTool("agent_list", {}),
			]);
			if (
				seq !== loadSeq ||
				target !== project.value ||
				key !== targets.value.join(" ")
			)
				return;
			const tasks = parseToolJSON(taskText);
			schedules.value = projects.flatMap((t) => projectSchedules(tasks, t));
			upcoming.value = withRunSummaries(
				normalizeUpcoming(parseToolJSON(upcomingText)).filter(
					(r) => target || projects.includes(r.project),
				),
				schedules.value,
			);
			if (agentText) {
				const list = parseToolJSON(agentText);
				agents.value = Array.isArray(list)
					? list
							.map((a) =>
								a && typeof a === "object"
									? String((a as { name?: unknown }).name ?? "")
									: "",
							)
							.filter(Boolean)
					: [];
			}
			error.value = "";
		} catch (e) {
			error.value = e instanceof Error ? e.message : String(e);
		} finally {
			loaded.value = true;
		}
	}, interval);

	watch([project, () => targets.value.join(" ")], () => {
		schedules.value = [];
		upcoming.value = [];
		loaded.value = false;
		void refresh();
	});

	// A task paused or resumed elsewhere, such as from the sidebar, shows on
	// its box at once rather than at the next poll.
	const settings = useSettingsStore();
	watch(
		() =>
			(settings.config?.agents ?? [])
				.flatMap((a) => a.tasks.map((t) => `${a.name}/${t.name}:${t.enabled}`))
				.join("\n"),
		() => {
			for (const s of schedules.value) {
				const task = settings.config?.agents
					.find((a) => a.name === s.agent)
					?.tasks.find((t) => t.name === s.name);
				if (task) s.enabled = task.enabled !== false;
			}
		},
	);

	async function runNow(s: ProjectSchedule) {
		await callTool("task_run", { name: s.id });
		await refresh();
	}

	return {
		schedules,
		upcoming,
		agents,
		error,
		loaded,
		refresh,
		runNow,
	};
}
