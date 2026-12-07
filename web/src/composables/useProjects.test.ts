// @vitest-environment happy-dom
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, type Ref, ref } from "vue";

const callTool = vi.fn();
enableAutoUnmount(afterEach);
vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool }) }));

const {
	JOBS_PAGE_SIZE,
	PROJECTS_POLL_MS,
	UP_NEXT_PER_SCHEDULE,
	UP_NEXT_RUNS,
	clearBoardCache,
	useProjectBoard,
	useProjectJob,
	useProjectList,
	useProjectSchedules,
} = await import("./useProjects");
const { applyProjectEvent, PROJECT_EVENT_BATCH_MS, projectList } = await import(
	"./projectListStore"
);
const { useSettingsStore } = await import("../stores/settings");

type Handler = (args: Record<string, unknown>) => unknown;
let handlers: Record<string, Handler> = {};

function serve(tool: string, args: Record<string, unknown> = {}) {
	const handler = handlers[tool];
	if (!handler) throw new Error(`unexpected ${tool}`);
	const out = handler(args);
	return typeof out === "string" || out instanceof Promise
		? out
		: JSON.stringify(out);
}

const calls = (tool: string) =>
	callTool.mock.calls.filter(([name]) => name === tool);

function withSetup<T>(fn: () => T): T {
	let result!: T;
	mount(
		defineComponent({
			setup() {
				result = fn();
				return () => h("div");
			},
		}),
	);
	return result;
}

function job(n: number, target = "o/r") {
	return {
		key: `${target}#${n}`,
		target,
		number: n,
		title: `Job ${n}`,
		status: "active",
		state: "running",
		kind: "issue",
	};
}

function deferred<T>() {
	let resolve!: (v: T) => void;
	const promise = new Promise<T>((r) => {
		resolve = r;
	});
	return { promise, resolve };
}

beforeEach(() => {
	setActivePinia(createPinia());
	callTool.mockReset();
	callTool.mockImplementation(async (tool: string, args) => serve(tool, args));
	handlers = {};
	Object.defineProperty(document, "visibilityState", {
		configurable: true,
		get: () => "visible",
	});
});

afterEach(() => {
	vi.useRealTimers();
});

describe("useProjectList", () => {
	it("reads the shared project list and its schedules on mount", async () => {
		handlers.project_status = () => ({ targets: ["o/r", "o/s"] });
		handlers.task_list = () => [];
		const list = withSetup(() => useProjectList(60_000, true));
		await flushPromises();
		expect(list.projects).toBe(projectList);
		expect(list.available.value).toBe(true);
		expect(list.projects.value.map((p) => p.name)).toEqual(["o/r", "o/s"]);
		expect(calls("task_list")).toHaveLength(1);
	});
});

describe("usePoll", () => {
	it("skips reads while the tab is hidden and stops polling on unmount", async () => {
		vi.useFakeTimers();
		let visibility = "hidden";
		Object.defineProperty(document, "visibilityState", {
			configurable: true,
			get: () => visibility,
		});
		handlers.project_job_get = () => ({ target: "o/r", number: 1 });
		handlers.project_status = () => ({});
		const wrapper = mount(
			defineComponent({
				setup() {
					useProjectJob(ref("o/r"), ref(1));
					return () => h("div");
				},
			}),
		);
		await vi.advanceTimersByTimeAsync(0);
		expect(calls("project_job_get")).toHaveLength(0);

		visibility = "visible";
		await vi.advanceTimersByTimeAsync(PROJECTS_POLL_MS);
		expect(calls("project_job_get")).toHaveLength(1);

		wrapper.unmount();
		await vi.advanceTimersByTimeAsync(PROJECTS_POLL_MS * 3);
		expect(calls("project_job_get")).toHaveLength(1);
	});
});

describe("useProjectBoard", () => {
	beforeEach(() => {
		clearBoardCache();
		handlers.project_status = () => ({ targets: ["o/r"] });
		handlers.project_job_list = (args) =>
			(args.kinds as string[] | undefined)?.includes("schedule")
				? {
						jobs: [{ ...job(90), kind: "schedule" }],
						total: 1,
						revision: `s-${Math.random()}`,
					}
				: {
						jobs: [job(1), job(2)],
						total: 2,
						unfiltered_total: 5,
						revision: `j-${Math.random()}`,
					};
		for (const tool of [
			"project_job_retry",
			"project_job_stop",
			"project_job_dismiss",
			"project_job_clear",
			"project_refresh",
			"project_github_signin",
			"project_github_use_polling",
			"project_github_import",
		])
			handlers[tool] = () => ({});
	});

	function mountBoard(
		opts: {
			targets?: Ref<string[]>;
			states?: Ref<never[]>;
			search?: Ref<string>;
			kanban?: Ref<boolean>;
			withSchedules?: Ref<boolean>;
		} = {},
	) {
		const refs = {
			targets: opts.targets ?? ref(["o/r"]),
			states: opts.states ?? ref([]),
			search: opts.search ?? ref(""),
			kanban: opts.kanban ?? ref(false),
			withSchedules: opts.withSchedules ?? ref(false),
		};
		const board = withSetup(() =>
			useProjectBoard(
				refs.targets,
				refs.states,
				refs.search,
				refs.kanban,
				refs.withSchedules,
			),
		);
		return { board, ...refs };
	}

	it("shows an empty board for no projects without reading the engine", async () => {
		const { board } = mountBoard({ targets: ref([]) });
		await flushPromises();
		expect(callTool).not.toHaveBeenCalled();
		expect(board.jobs.value).toEqual([]);
		expect(board.scheduleEntries.value).toEqual([]);
		expect(board.total.value).toBe(0);
		expect(board.unfilteredTotal.value).toBe(0);
		expect(board.loading.value).toBe(false);
	});

	it("loads the board with defaults and no schedule entries", async () => {
		const board = withSetup(() => useProjectBoard(ref(["o/r"]), ref([])));
		await flushPromises();
		expect(board.jobs.value.map((j) => j.number)).toEqual([1, 2]);
		expect(board.total.value).toBe(2);
		expect(board.unfilteredTotal.value).toBe(5);
		expect(board.status.value?.targets.map((t) => t.name)).toEqual(["o/r"]);
		expect(board.scheduleEntries.value).toEqual([]);
		expect(board.loading.value).toBe(false);
		expect(board.error.value).toBe("");
		const lists = calls("project_job_list");
		expect(lists).toHaveLength(1);
		expect(lists[0][1]).toMatchObject({ offset: 0, limit: JOBS_PAGE_SIZE });
		expect(lists[0][1].kinds).toBeUndefined();
		expect(lists[0][1].query).toBeUndefined();
	});

	it("reads schedule entries apart from the jobs", async () => {
		const { board } = mountBoard({ withSchedules: ref(true) });
		await flushPromises();
		expect(board.scheduleEntries.value.map((j) => j.number)).toEqual([90]);
	});

	it("reports a failed read and keeps the board", async () => {
		const { board } = mountBoard();
		await flushPromises();
		handlers.project_status = () => {
			throw new Error("engine down");
		};
		await board.refresh();
		expect(board.error.value).toBe("engine down");
		expect(board.jobs.value).toHaveLength(2);

		callTool.mockImplementationOnce(() => Promise.reject("plain failure"));
		await board.refresh();
		expect(board.error.value).toBe("plain failure");
		expect(board.loading.value).toBe(false);

		handlers.project_status = () => ({ targets: ["o/r"] });
		await board.refresh();
		expect(board.error.value).toBe("");
	});

	it("drops a read that a newer one overtook", async () => {
		const { board, targets } = mountBoard();
		await flushPromises();
		const slow = deferred<string>();
		callTool.mockImplementationOnce(() => slow.promise);
		const stale = board.refresh();
		targets.value = ["o/s"];
		handlers.project_job_list = () => ({
			jobs: [job(7, "o/s")],
			total: 1,
			revision: "s1",
		});
		await flushPromises();
		slow.resolve(JSON.stringify({ targets: ["o/r"] }));
		await stale;
		await flushPromises();
		expect(board.jobs.value.map((j) => j.target)).toEqual(["o/s"]);
		expect(board.page.value).toBe(0);
	});

	it("reloads from the first page when its filter, search or page changes", async () => {
		const { board, search, kanban, states } = mountBoard();
		await flushPromises();
		const reads = () => calls("project_job_list").length;

		let before = reads();
		board.page.value = 2;
		await flushPromises();
		expect(reads()).toBe(before + 1);
		expect(calls("project_job_list").at(-1)?.[1].offset).toBe(
			2 * JOBS_PAGE_SIZE,
		);

		before = reads();
		search.value = "  bug  ";
		await flushPromises();
		expect(board.page.value).toBe(0);
		expect(reads()).toBe(before + 1);
		expect(calls("project_job_list").at(-1)?.[1].query).toBe("bug");

		before = reads();
		search.value = "crash";
		await flushPromises();
		expect(reads()).toBe(before + 1);

		board.page.value = 1;
		await flushPromises();
		before = reads();
		kanban.value = true;
		await flushPromises();
		expect(board.page.value).toBe(0);
		expect(board.loading.value).toBe(false);
		expect(reads()).toBeGreaterThan(before);
		expect(calls("project_job_list").at(-1)?.[1]).toMatchObject({
			offset: 0,
			limit: 1_000,
		});

		states.value = ["failed"] as never[];
		await flushPromises();
		expect(calls("project_job_list").at(-1)?.[1].states).toEqual(["failed"]);
	});

	it("keeps only the latest filters' lists", async () => {
		const { board } = mountBoard();
		await flushPromises();
		for (let p = 1; p <= 32; p++) {
			board.page.value = p;
			await flushPromises();
		}
		board.page.value = 0;
		await flushPromises();
		// Page 0's list was evicted, so it is read as new again.
		expect(calls("project_job_list").at(-1)?.[1].revision).toBe("new");
	});

	it("shows the jobs before the status and schedules arrive", async () => {
		const held = deferred<string>();
		handlers.project_status = () => held.promise;
		const jobList = handlers.project_job_list;
		handlers.project_job_list = (args) =>
			(args.kinds as string[] | undefined)?.join() === "schedule"
				? held.promise
				: jobList(args);
		const { board } = mountBoard({ withSchedules: ref(true) });
		await flushPromises();
		expect(board.status.value).toBeNull();
		expect(board.loading.value).toBe(false);
		expect(board.jobs.value.length).toBeGreaterThan(0);
	});

	// #2551: leaving a board used to drop its jobs, so coming back showed
	// the loading state until they were read again.
	it("shows a board's last jobs at once when it is opened again", async () => {
		let board!: ReturnType<typeof useProjectBoard>;
		const open = () =>
			mount(
				defineComponent({
					setup() {
						board = useProjectBoard(ref(["o/r"]), ref([]));
						return () => h("div");
					},
				}),
			);
		handlers.project_job_list = () => ({
			jobs: [job(1), job(2)],
			total: 2,
			revision: "r1",
		});
		const first = open();
		await flushPromises();
		first.unmount();

		const held = deferred<string>();
		handlers.project_job_list = () => held.promise;
		const second = open();
		expect(board.loading.value).toBe(false);
		expect(board.jobs.value.map((j) => j.number)).toEqual([1, 2]);
		expect(board.total.value).toBe(2);
		await flushPromises();
		expect(calls("project_job_list").at(-1)?.[1].revision).toBe("r1");
		expect(board.loading.value).toBe(false);
		expect(board.jobs.value).toHaveLength(2);

		held.resolve(
			JSON.stringify({
				delta: true,
				jobs: [job(3)],
				removed: ["o/r#1"],
				keys: ["o/r#3", "o/r#2"],
				total: 2,
				revision: "r2",
			}),
		);
		await flushPromises();
		expect(board.jobs.value.map((j) => j.number).sort()).toEqual([2, 3]);
		second.unmount();
	});

	it("switches between projects without showing one's jobs as the other's", async () => {
		handlers.project_job_list = (args) => {
			const [target] = args.targets as string[];
			return args.revision === target
				? { unchanged: true, revision: target }
				: { jobs: [job(1, target)], total: 1, revision: target };
		};
		const { board, targets } = mountBoard();
		await flushPromises();
		const shown = () => board.jobs.value.map((j) => j.target);
		expect(shown()).toEqual(["o/r"]);

		targets.value = ["o/s"];
		await nextTick();
		expect(shown()).toEqual([]);
		expect(board.loading.value).toBe(true);
		await flushPromises();
		expect(shown()).toEqual(["o/s"]);

		targets.value = ["o/r"];
		await nextTick();
		expect(shown()).toEqual(["o/r"]);
		expect(board.loading.value).toBe(false);
		await flushPromises();
		expect(shown()).toEqual(["o/r"]);
	});

	it("ignores events for other projects and clears a pending batch on unmount", async () => {
		vi.useFakeTimers();
		const wrapper = mount(
			defineComponent({
				setup() {
					useProjectBoard(ref(["o/r"]), ref([]));
					return () => h("div");
				},
			}),
		);
		await vi.advanceTimersByTimeAsync(0);
		const before = calls("project_job_list").length;
		applyProjectEvent({ type: "project-updated", target: "x/y" });
		await vi.advanceTimersByTimeAsync(PROJECT_EVENT_BATCH_MS + 10);
		expect(calls("project_job_list")).toHaveLength(before);

		applyProjectEvent({ type: "project-updated", target: "o/r" });
		wrapper.unmount();
		await vi.advanceTimersByTimeAsync(PROJECT_EVENT_BATCH_MS + 10);
		expect(calls("project_job_list")).toHaveLength(before);
	});

	it("runs job actions and refreshes", async () => {
		const { board } = mountBoard();
		await flushPromises();
		const [first] = board.jobs.value;
		await board.retry(first);
		await board.stop(first);
		await board.dismiss(first);
		await board.clear(first);
		for (const tool of [
			"project_job_retry",
			"project_job_stop",
			"project_job_dismiss",
			"project_job_clear",
		])
			expect(calls(tool)[0][1]).toEqual({ target: "o/r", number: 1 });
	});

	it("checks one project by name and several at once", async () => {
		const { board, targets } = mountBoard();
		await flushPromises();
		await board.checkNow();
		expect(calls("project_refresh")[0][1]).toEqual({ target: "o/r" });
		targets.value = ["o/r", "o/s"];
		await flushPromises();
		await board.checkNow();
		expect(calls("project_refresh")[1][1]).toEqual({});
	});

	it("drives the GitHub sign-in actions", async () => {
		const { board } = mountBoard();
		await flushPromises();
		await board.signInToGitHub();
		await board.switchToPolling();
		await board.importProfile("Default");
		expect(calls("project_github_signin")).toHaveLength(1);
		expect(calls("project_github_use_polling")).toHaveLength(1);
		expect(calls("project_github_import")[0][1]).toEqual({
			profile: "Default",
		});
	});
});

describe("useProjectJob", () => {
	beforeEach(() => {
		handlers.project_status = () => ({ allowed_commenters: ["alice", ""] });
		handlers.project_job_get = (args) => ({
			target: args.target,
			number: args.number,
			title: `Job ${args.number}`,
			raw_output: "line one\nline two",
		});
		handlers.project_job_retry = () => ({});
		handlers.project_job_stop = () => ({});
	});

	it("reads the job with its full output and who may steer it", async () => {
		const target = ref("o/r");
		const number = ref(3);
		const view = withSetup(() => useProjectJob(target, number));
		await flushPromises();
		expect(view.allowedCommenters.value).toEqual(["alice"]);
		expect(view.detail.value?.job.number).toBe(3);
		expect(view.detail.value?.output).toEqual(["line one", "line two"]);
		expect(calls("project_job_get")[0][1]).toEqual({
			target: "o/r",
			number: 3,
			lines: -1,
			events: -1,
		});

		const next = deferred<string>();
		callTool.mockImplementationOnce(() => next.promise);
		number.value = 4;
		await nextTick();
		expect(view.detail.value).toBeNull();
		next.resolve(await serve("project_job_get", { target: "o/r", number: 4 }));
		await flushPromises();
		expect(view.detail.value?.job.number).toBe(4);

		await view.retry();
		await view.stop();
		expect(calls("project_job_retry")[0][1]).toEqual({
			target: "o/r",
			number: 4,
		});
		expect(calls("project_job_stop")[0][1]).toEqual({
			target: "o/r",
			number: 4,
		});
	});

	it("reports read errors and tolerates a missing status", async () => {
		handlers.project_status = () => {
			throw new Error("no status");
		};
		handlers.project_job_get = () => {
			throw new Error("gone");
		};
		const view = withSetup(() => useProjectJob(ref("o/r"), ref(1)));
		await flushPromises();
		expect(view.allowedCommenters.value).toEqual([]);
		expect(view.error.value).toBe("gone");

		callTool.mockImplementationOnce(() => Promise.reject("plain"));
		await view.refresh();
		expect(view.error.value).toBe("plain");

		handlers.project_job_get = () => ({ target: "o/r", number: 1 });
		await view.refresh();
		expect(view.error.value).toBe("");
		expect(view.detail.value?.job.number).toBe(1);
	});

	it("drops a read for a job the view has left", async () => {
		const number = ref(1);
		const view = withSetup(() => useProjectJob(ref("o/r"), number));
		await flushPromises();
		const slow = deferred<string>();
		callTool.mockImplementationOnce(() => slow.promise);
		const stale = view.refresh();
		number.value = 2;
		await flushPromises();
		slow.resolve(JSON.stringify({ target: "o/r", number: 1 }));
		await stale;
		expect(view.detail.value?.job.number).toBe(2);
	});
});

describe("useProjectSchedules", () => {
	const task = (name: string, project: string, agent = "bot") => ({
		id: `${agent}/${name}`,
		name,
		agent_name: agent,
		type: "project",
		project,
		prompt: `Run ${name}`,
		enabled: true,
	});

	beforeEach(() => {
		handlers.task_list = () => [
			task("nightly", "o/r"),
			task("weekly", "o/s"),
			{ ...task("chat", "o/r"), type: "prompt" },
		];
		handlers.task_upcoming = () => [
			{
				task_id: "bot/nightly",
				name: "nightly",
				project: "o/r",
				at: "2026-12-06T01:00:00Z",
			},
			{
				task_id: "bot/weekly",
				name: "weekly",
				project: "o/s",
				at: "2026-12-06T02:00:00Z",
			},
			{
				task_id: "x/other",
				name: "other",
				project: "x/y",
				at: "2026-12-06T03:00:00Z",
			},
		];
		handlers.agent_list = () => [{ name: "bot" }, { name: "" }, null, "x"];
		handlers.task_run = () => ({});
	});

	it("lists one project's schedules, its next runs and the agents", async () => {
		const view = withSetup(() => useProjectSchedules(ref("o/r"), ref(["o/r"])));
		await flushPromises();
		expect(view.loaded.value).toBe(true);
		expect(view.schedules.value.map((s) => s.name)).toEqual(["nightly"]);
		expect(view.agents.value).toEqual(["bot"]);
		// One project's board keeps every run the engine returned for it.
		expect(view.upcoming.value).toHaveLength(3);
		expect(view.upcoming.value[0].summary).toBeTruthy();
		expect(calls("task_upcoming")[0][1]).toEqual({
			project: "o/r",
			limit: UP_NEXT_RUNS,
			per_task: UP_NEXT_PER_SCHEDULE,
		});

		// The agents are read once.
		await view.refresh();
		expect(calls("agent_list")).toHaveLength(1);

		await view.runNow(view.schedules.value[0]);
		expect(calls("task_run")[0][1]).toEqual({ name: "bot/nightly" });
	});

	it("keeps a multi-project board's own runs and reloads when its projects change", async () => {
		const targets = ref(["o/r", "o/s"]);
		const view = withSetup(() => useProjectSchedules(ref(""), targets));
		await flushPromises();
		expect(view.schedules.value.map((s) => s.name)).toEqual([
			"nightly",
			"weekly",
		]);
		expect(view.upcoming.value.map((r) => r.project)).toEqual(["o/r", "o/s"]);
		expect(calls("task_upcoming")[0][1]).not.toHaveProperty("project");

		targets.value = ["o/s"];
		await nextTick();
		expect(view.schedules.value).toEqual([]);
		expect(view.loaded.value).toBe(false);
		await flushPromises();
		expect(view.schedules.value.map((s) => s.name)).toEqual(["weekly"]);
	});

	it("reads nothing for no projects", async () => {
		const view = withSetup(() => useProjectSchedules(ref(""), ref([])));
		await flushPromises();
		expect(callTool).not.toHaveBeenCalled();
		expect(view.loaded.value).toBe(false);
	});

	it("treats a non-list agent reply as no agents", async () => {
		handlers.agent_list = () => ({ error: "nope" });
		const view = withSetup(() => useProjectSchedules(ref("o/r"), ref(["o/r"])));
		await flushPromises();
		expect(view.agents.value).toEqual([]);
	});

	it("reports a failed read and still marks it loaded", async () => {
		handlers.task_list = () => {
			throw new Error("tasks down");
		};
		const view = withSetup(() => useProjectSchedules(ref("o/r"), ref(["o/r"])));
		await flushPromises();
		expect(view.error.value).toBe("tasks down");
		expect(view.loaded.value).toBe(true);

		callTool.mockImplementationOnce(() => Promise.reject("plain"));
		await view.refresh();
		expect(view.error.value).toBe("plain");
	});

	it("drops a read a newer one overtook", async () => {
		const view = withSetup(() => useProjectSchedules(ref("o/r"), ref(["o/r"])));
		await flushPromises();
		const slow = deferred<string>();
		callTool.mockImplementationOnce(() => slow.promise);
		const stale = view.refresh();
		handlers.task_list = () => [task("nightly", "o/r"), task("hourly", "o/r")];
		await view.refresh();
		slow.resolve("[]");
		await stale;
		expect(view.schedules.value.map((s) => s.name)).toEqual([
			"hourly",
			"nightly",
		]);
	});

	it("shows a task paused elsewhere at once", async () => {
		const view = withSetup(() => useProjectSchedules(ref("o/r"), ref(["o/r"])));
		await flushPromises();
		expect(view.schedules.value[0].enabled).toBe(true);
		const settings = useSettingsStore();
		settings.config = {
			agents: [
				{
					name: "bot",
					tasks: [
						{ name: "nightly", enabled: false },
						{ name: "unlisted", enabled: true },
					],
				},
			],
		} as never;
		await nextTick();
		expect(view.schedules.value[0].enabled).toBe(false);

		settings.config = {
			agents: [{ name: "bot", tasks: [{ name: "nightly" }] }],
		} as never;
		await nextTick();
		expect(view.schedules.value[0].enabled).toBe(true);

		settings.config = null as never;
		await nextTick();
		expect(view.schedules.value[0].enabled).toBe(true);
	});
});
