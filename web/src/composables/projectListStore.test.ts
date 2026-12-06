// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { reactive } from "vue";

interface FakeAgent {
	name: string;
	projects?: { target: string }[];
}
const settings = reactive<{ config: { agents: FakeAgent[] } | null }>({
	config: null,
});
vi.mock("../stores/settings", () => ({ useSettingsStore: () => settings }));

type Store = typeof import("./projectListStore");

// The store keeps its list in module state, so each test reads a fresh copy.
let store: Store;

function status(
	targets: string[],
	extra: Record<string, unknown> = {},
): string {
	return JSON.stringify({ targets, ...extra });
}

function deferred<T>() {
	let resolve!: (v: T) => void;
	const promise = new Promise<T>((r) => {
		resolve = r;
	});
	return { promise, resolve };
}

function names() {
	return store.projectList.value.map((p) => p.name);
}

beforeEach(async () => {
	vi.resetModules();
	settings.config = null;
	store = await import("./projectListStore");
});

afterEach(() => {
	vi.useRealTimers();
});

describe("refreshProjectList", () => {
	it("does nothing before a view registers its MCP client", async () => {
		await store.refreshProjectList();
		expect(store.projectList.value).toEqual([]);
		expect(store.projectListAvailable.value).toBe(false);
	});

	it("lists the projects project_status reports with their counts", async () => {
		const call = vi.fn(async () =>
			status(["a/x", "a/y"], {
				issue_counts: { "a/x": 3 },
				target_jobs: { "a/x": { running: 1, waiting: 2 } },
			}),
		);
		store.readProjectListFrom(call, false);
		await store.refreshProjectList();
		expect(call).toHaveBeenCalledTimes(1);
		expect(call).toHaveBeenCalledWith("project_status", {});
		expect(store.projectList.value).toEqual([
			{ name: "a/x", issues: 3, running: 1, waiting: 2 },
			{ name: "a/y", issues: 0, running: 0, waiting: 0 },
		]);
		expect(store.projectListAvailable.value).toBe(true);
	});

	it("counts scheduled tasks while a view reads schedules, until it releases", async () => {
		const call = vi.fn(async (name: string) =>
			name === "task_list"
				? JSON.stringify([
						{ id: "1", name: "n", type: "project", project: "a/x" },
						{ id: "2", name: "m", type: "project", project: "a/x" },
						{ id: "3", name: "o", type: "agent" },
					])
				: status(["a/x"]),
		);
		const release = store.readProjectListFrom(call, true);
		await store.refreshProjectList();
		expect(call).toHaveBeenCalledWith("task_list", {});
		expect(store.projectList.value[0]?.scheduled).toBe(2);

		release();
		call.mockClear();
		await store.refreshProjectList();
		expect(call).toHaveBeenCalledTimes(1);
		expect(call).toHaveBeenCalledWith("project_status", {});
		expect(store.projectList.value[0]?.scheduled).toBeUndefined();
	});

	it("releasing a view without schedules leaves other readers counting", async () => {
		const call = vi.fn(async (name: string) =>
			name === "task_list" ? "[]" : status(["a/x"]),
		);
		store.readProjectListFrom(call, true);
		store.readProjectListFrom(call, false)();
		await store.refreshProjectList();
		expect(call).toHaveBeenCalledWith("task_list", {});
		expect(store.projectList.value[0]?.scheduled).toBe(0);
	});

	it("marks the list unavailable when the read fails and keeps the last list", async () => {
		const call = vi.fn(async () => status(["a/x"]));
		store.readProjectListFrom(call, false);
		await store.refreshProjectList();
		expect(store.projectListAvailable.value).toBe(true);

		call.mockRejectedValueOnce(new Error("offline"));
		await store.refreshProjectList();
		expect(store.projectListAvailable.value).toBe(false);
		expect(names()).toEqual(["a/x"]);

		await store.refreshProjectList();
		expect(store.projectListAvailable.value).toBe(true);
	});

	it("joins a read under way and reads once more after it", async () => {
		const first = deferred<string>();
		const call = vi
			.fn<(name: string, args: unknown) => Promise<string>>()
			.mockReturnValueOnce(first.promise)
			.mockResolvedValue(status(["a/x", "a/y"]));
		store.readProjectListFrom(call, false);

		const a = store.refreshProjectList();
		const b = store.refreshProjectList();
		const c = store.refreshProjectList();
		expect(b).toBe(a);
		expect(c).toBe(a);
		first.resolve(status(["a/x"]));
		await a;
		// The two calls made during the first read share one follow-up read.
		expect(call).toHaveBeenCalledTimes(2);
		expect(names()).toEqual(["a/x", "a/y"]);

		// Once settled, a new call starts a new read.
		await store.refreshProjectList();
		expect(call).toHaveBeenCalledTimes(3);
	});
});

describe("insertProject", () => {
	it("lists a new project as loading until a read lists it", async () => {
		const call = vi.fn(async () => status([]));
		store.readProjectListFrom(call, false);
		store.insertProject("a/new");
		expect(store.projectList.value).toEqual([
			{ name: "a/new", issues: 0, running: 0, waiting: 0, loading: true },
		]);

		// A read that does not list it yet keeps it pending.
		await store.refreshProjectList();
		expect(names()).toEqual(["a/new"]);
		expect(store.projectList.value[0]?.loading).toBe(true);

		call.mockResolvedValue(status(["a/new"], { issue_counts: { "a/new": 4 } }));
		await store.refreshProjectList();
		expect(store.projectList.value).toEqual([
			{ name: "a/new", issues: 4, running: 0, waiting: 0 },
		]);

		// It is no longer pending, so a later read without it drops it.
		call.mockResolvedValue(status([]));
		await store.refreshProjectList();
		expect(names()).toEqual([]);
	});

	it("does not duplicate a project that is already listed", async () => {
		store.readProjectListFrom(async () => status(["a/x"]), false);
		await store.refreshProjectList();
		const undo = store.insertProject("a/x");
		expect(names()).toEqual(["a/x"]);
		expect(store.projectList.value[0]?.loading).toBeUndefined();
		undo();
		expect(names()).toEqual(["a/x"]);
	});

	it("files the project under its agent and undoes both on failure", () => {
		settings.config = {
			agents: [{ name: "bot" }, { name: "other", projects: [] }],
		};
		const undo = store.insertProject("a/new", "bot");
		expect(names()).toEqual(["a/new"]);
		expect(settings.config.agents[0]?.projects).toEqual([{ target: "a/new" }]);
		expect(settings.config.agents[1]?.projects).toEqual([]);

		undo();
		expect(names()).toEqual([]);
		expect(settings.config.agents[0]?.projects).toEqual([]);
	});

	it("leaves the config alone when the agent already owns the project", () => {
		settings.config = {
			agents: [{ name: "bot", projects: [{ target: "a/x" }] }],
		};
		const undo = store.insertProject("a/x", "bot");
		undo();
		// The undo must not remove an owner the insert did not add.
		expect(settings.config.agents[0]?.projects).toEqual([{ target: "a/x" }]);
	});

	it("leaves the config alone for an unknown agent or no config", () => {
		settings.config = { agents: [{ name: "bot" }] };
		store.insertProject("a/x", "ghost")();
		expect(settings.config.agents[0]?.projects).toBeUndefined();

		settings.config = null;
		const undo = store.insertProject("a/y", "bot");
		expect(names()).toEqual(["a/y"]);
		undo();
		expect(names()).toEqual([]);
	});

	it("brings back a project dropped before the read caught up", async () => {
		store.readProjectListFrom(async () => status(["a/x"]), false);
		await store.refreshProjectList();
		store.dropProject("a/x");
		expect(names()).toEqual([]);
		store.insertProject("a/x");
		expect(names()).toEqual(["a/x"]);
		expect(store.projectList.value[0]?.loading).toBeUndefined();
	});
});

describe("dropProject", () => {
	it("hides a listed project until a read no longer lists it", async () => {
		const call = vi.fn(async () => status(["a/x", "a/y"]));
		store.readProjectListFrom(call, false);
		await store.refreshProjectList();

		store.dropProject("a/x");
		store.dropProject("a/x");
		expect(names()).toEqual(["a/y"]);

		// A read that still lists it keeps it hidden.
		await store.refreshProjectList();
		expect(names()).toEqual(["a/y"]);

		// Once a read drops it, a later read listing it again shows it.
		call.mockResolvedValue(status(["a/y"]));
		await store.refreshProjectList();
		call.mockResolvedValue(status(["a/x", "a/y"]));
		await store.refreshProjectList();
		expect(names()).toEqual(["a/x", "a/y"]);
	});

	it("drops a pending project and removes it from every owning agent", () => {
		settings.config = {
			agents: [
				{ name: "bot" },
				{ name: "b", projects: [{ target: "a/x" }, { target: "a/z" }] },
				{ name: "c", projects: [{ target: "a/z" }] },
			],
		};
		store.insertProject("a/x", "bot");
		store.dropProject("a/x");
		expect(names()).toEqual([]);
		expect(settings.config.agents[0]?.projects).toEqual([]);
		expect(settings.config.agents[1]?.projects).toEqual([{ target: "a/z" }]);
		expect(settings.config.agents[2]?.projects).toEqual([{ target: "a/z" }]);
	});

	it("works without a loaded config", () => {
		store.insertProject("a/x");
		store.dropProject("a/x");
		expect(names()).toEqual([]);
	});
});

describe("applyProjectEvent", () => {
	it("shows an added project at once and reads the list", async () => {
		settings.config = { agents: [{ name: "bot" }] };
		const call = vi.fn(async () => status(["a/x"]));
		store.readProjectListFrom(call, false);
		expect(
			store.applyProjectEvent({
				type: "project-added",
				target: "a/x",
				agent_id: "bot",
			}),
		).toBe(true);
		expect(store.projectList.value[0]).toMatchObject({
			name: "a/x",
			loading: true,
		});
		expect(settings.config.agents[0]?.projects).toEqual([{ target: "a/x" }]);
		await store.refreshProjectList();
		expect(call).toHaveBeenCalled();
		expect(store.projectList.value[0]?.loading).toBeUndefined();
	});

	it("reads the list for an added event without a target", async () => {
		const call = vi.fn(async () => status([]));
		store.readProjectListFrom(call, false);
		expect(store.applyProjectEvent({ type: "project-added" })).toBe(true);
		await store.refreshProjectList();
		expect(call).toHaveBeenCalled();
		expect(names()).toEqual([]);
	});

	it("hides a removed project at once and reads the list", async () => {
		const call = vi.fn(async () => status(["a/x", "a/y"]));
		store.readProjectListFrom(call, false);
		await store.refreshProjectList();
		call.mockResolvedValue(status(["a/y"]));
		expect(
			store.applyProjectEvent({ type: "project-removed", target: "a/x" }),
		).toBe(true);
		expect(names()).toEqual(["a/y"]);
		// The event starts the read itself.
		expect(call).toHaveBeenCalledTimes(2);
		await store.refreshProjectList();
		expect(names()).toEqual(["a/y"]);
	});

	it("reads the list for a removed event without a target", async () => {
		const call = vi.fn(async () => status(["a/x"]));
		store.readProjectListFrom(call, false);
		expect(store.applyProjectEvent({ type: "project-removed" })).toBe(true);
		await store.refreshProjectList();
		expect(names()).toEqual(["a/x"]);
	});

	it("notifies update listeners and batches updates into one read", async () => {
		vi.useFakeTimers();
		const call = vi.fn(async () => status(["a/x"]));
		store.readProjectListFrom(call, false);
		const seen: string[] = [];
		const off = store.onProjectUpdated((t) => seen.push(t));

		expect(
			store.applyProjectEvent({ type: "project-updated", target: "a/x" }),
		).toBe(true);
		expect(store.applyProjectEvent({ type: "project-updated" })).toBe(true);
		expect(seen).toEqual(["a/x", ""]);
		expect(call).not.toHaveBeenCalled();

		await vi.advanceTimersByTimeAsync(store.PROJECT_EVENT_BATCH_MS);
		expect(call).toHaveBeenCalledTimes(1);
		expect(names()).toEqual(["a/x"]);

		// After the batch fires, the next update starts a new batch.
		off();
		store.applyProjectEvent({ type: "project-updated", target: "a/x" });
		expect(seen).toEqual(["a/x", ""]);
		await vi.advanceTimersByTimeAsync(store.PROJECT_EVENT_BATCH_MS);
		expect(call).toHaveBeenCalledTimes(2);
	});

	it("ignores other event types", () => {
		const call = vi.fn(async () => status([]));
		store.readProjectListFrom(call, false);
		expect(
			store.applyProjectEvent({ type: "job-updated", target: "a/x" }),
		).toBe(false);
		expect(call).not.toHaveBeenCalled();
		expect(names()).toEqual([]);
	});
});
