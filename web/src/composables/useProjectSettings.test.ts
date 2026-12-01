// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, nextTick, ref } from "vue";

const callTool = vi.fn();
vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool }) }));

const undo = vi.fn();
const insertProject = vi.fn(() => undo);
const dropProject = vi.fn();
const refreshProjectList = vi.fn(() => Promise.resolve());
vi.mock("./projectListStore", () => ({
	insertProject: (...args: unknown[]) => insertProject(...(args as [])),
	dropProject: (...args: unknown[]) => dropProject(...args),
	refreshProjectList: () => refreshProjectList(),
}));

import {
	useAddProject,
	useProjectCheck,
	useProjectClones,
	useProjectInstanceID,
	useRemoveProject,
} from "./useProjectSettings";

const wrappers: VueWrapper[] = [];

// Runs a composable inside a mounted host so its onMounted hooks fire.
function withSetup<T>(composable: () => T): T {
	let result!: T;
	wrappers.push(
		mount(
			defineComponent({
				setup() {
					result = composable();
					return () => null;
				},
			}),
		),
	);
	return result;
}

const flush = () => new Promise((r) => setTimeout(r, 0));

/** Answers each tool by name with JSON, or rejects with an Error. */
function answer(tools: Record<string, unknown>) {
	callTool.mockImplementation(async (name: string) => {
		const v = tools[name];
		if (v instanceof Error) throw v;
		if (v === undefined) throw new Error(`unexpected tool ${name}`);
		return JSON.stringify(v);
	});
}

beforeEach(() => {
	callTool.mockReset();
	undo.mockReset();
	insertProject.mockClear();
	dropProject.mockReset();
	refreshProjectList.mockClear();
});

afterEach(() => {
	while (wrappers.length) wrappers.pop()?.unmount();
	vi.useRealTimers();
});

describe("useProjectClones", () => {
	const listed = {
		roots: ["/tmp/a"],
		clones: [
			{ path: "/tmp/a/x", repository: "o/r", issue: 7, inUse: true, size: 10 },
			{ path: "" },
		],
		totalSize: 10,
		unmeasured: 1,
	};

	it("loads every clone on mount", async () => {
		answer({ project_clone_list: listed });
		const c = withSetup(useProjectClones);
		expect(c.loaded.value).toBe(false);
		await flush();
		expect(callTool).toHaveBeenCalledWith("project_clone_list", {});
		expect(c.loaded.value).toBe(true);
		expect(c.error.value).toBe("");
		expect(c.roots.value).toEqual(["/tmp/a"]);
		expect(c.clones.value).toHaveLength(1);
		expect(c.clones.value[0]).toMatchObject({
			path: "/tmp/a/x",
			repo: "o/r",
			issue: 7,
			inUse: true,
			size: 10,
		});
		expect(c.totalSize.value).toBe(10);
		expect(c.unmeasured.value).toBe(1);
	});

	it("keeps the error message and still marks the list loaded", async () => {
		answer({ project_clone_list: new Error("projects offline") });
		const c = withSetup(useProjectClones);
		await flush();
		expect(c.error.value).toBe("projects offline");
		expect(c.loaded.value).toBe(true);
		expect(c.clones.value).toEqual([]);
	});

	it("stringifies a non-Error failure", async () => {
		callTool.mockRejectedValue("boom");
		const c = withSetup(useProjectClones);
		await flush();
		expect(c.error.value).toBe("boom");
	});

	it("clears the error once a later load succeeds", async () => {
		answer({ project_clone_list: new Error("down") });
		const c = withSetup(useProjectClones);
		await flush();
		expect(c.error.value).toBe("down");
		answer({ project_clone_list: listed });
		await c.load();
		expect(c.error.value).toBe("");
		expect(c.clones.value).toHaveLength(1);
	});

	it("clears unused clones, then reloads the list", async () => {
		answer({ project_clone_list: { clones: [] } });
		const c = withSetup(useProjectClones);
		await flush();
		answer({
			project_clone_clear: {
				removed: ["/tmp/a/y", "/tmp/a/z"],
				kept: 1,
				reclaimed: 2048,
				errors: ["busy"],
			},
			project_clone_list: listed,
		});
		const pending = c.clear();
		expect(c.clearing.value).toBe(true);
		await pending;
		expect(c.clearing.value).toBe(false);
		expect(c.cleared.value).toEqual({
			removed: 2,
			kept: 1,
			reclaimed: 2048,
			errors: ["busy"],
		});
		expect(callTool.mock.calls.map((call) => call[0])).toEqual([
			"project_clone_list",
			"project_clone_clear",
			"project_clone_list",
		]);
		expect(c.clones.value).toHaveLength(1);
	});

	it("reports a failed clear without reloading", async () => {
		answer({ project_clone_list: { clones: [] } });
		const c = withSetup(useProjectClones);
		await flush();
		answer({ project_clone_clear: new Error("denied") });
		await c.clear();
		expect(c.error.value).toBe("denied");
		expect(c.cleared.value).toBeNull();
		expect(c.clearing.value).toBe(false);
		expect(callTool).toHaveBeenCalledTimes(2);
	});

	it("stringifies a non-Error clear failure", async () => {
		answer({ project_clone_list: { clones: [] } });
		const c = withSetup(useProjectClones);
		await flush();
		callTool.mockRejectedValueOnce(42);
		await c.clear();
		expect(c.error.value).toBe("42");
	});
});

describe("useProjectInstanceID", () => {
	it("reads the instance identity from project_status once", async () => {
		answer({ project_status: { identity: "/aviary:ABCD1234" } });
		const id = withSetup(useProjectInstanceID);
		expect(id.value).toBe("");
		await flush();
		expect(callTool).toHaveBeenCalledTimes(1);
		expect(callTool).toHaveBeenCalledWith("project_status", {});
		expect(id.value).toBe("/aviary:ABCD1234");
	});

	it("stays empty when Projects is unavailable", async () => {
		answer({ project_status: new Error("no projects") });
		const id = withSetup(useProjectInstanceID);
		await flush();
		expect(id.value).toBe("");
	});
});

describe("useProjectCheck", () => {
	const ok = {
		target: "o/r",
		kind: "repo",
		ok: true,
		checks: [{ name: "github", status: "ok", message: "fine" }],
	};

	it("checks the trimmed target with the options", async () => {
		answer({ project_check: ok });
		const target = ref("  o/r  ");
		const check = useProjectCheck(target, () => ({
			agent: "main",
			models: ["m1"],
			mode: "watch",
		}));
		const pending = check.run();
		expect(check.checking.value).toBe(true);
		await pending;
		expect(callTool).toHaveBeenCalledWith("project_check", {
			target: "o/r",
			agent: "main",
			models: ["m1"],
			mode: "watch",
		});
		expect(check.result.value).toMatchObject({
			target: "o/r",
			kind: "repo",
			ok: true,
			fork: false,
		});
		expect(check.result.value?.checks).toHaveLength(1);
		expect(check.checking.value).toBe(false);
		expect(check.error.value).toBe("");
	});

	it("marks the result not ok when any check fails", async () => {
		answer({
			project_check: {
				...ok,
				checks: [{ name: "github", status: "nope" }],
			},
		});
		const check = useProjectCheck(ref("o/r"));
		await check.run();
		expect(check.result.value?.ok).toBe(false);
		expect(check.result.value?.checks[0].status).toBe("fail");
	});

	it("resets without calling the server for an empty target", async () => {
		answer({ project_check: new Error("bad") });
		const target = ref("o/r");
		const check = useProjectCheck(target);
		await check.run();
		expect(check.error.value).toBe("bad");
		target.value = "   ";
		await check.run();
		expect(callTool).toHaveBeenCalledTimes(1);
		expect(check.result.value).toBeNull();
		expect(check.error.value).toBe("");
		expect(check.checking.value).toBe(false);
	});

	it("keeps the error and drops the result when the check fails", async () => {
		answer({ project_check: ok });
		const check = useProjectCheck(ref("o/r"));
		await check.run();
		expect(check.result.value).not.toBeNull();
		callTool.mockRejectedValueOnce("offline");
		await check.run();
		expect(check.result.value).toBeNull();
		expect(check.error.value).toBe("offline");
		expect(check.checking.value).toBe(false);
	});

	it("ignores a stale answer once a newer check has started", async () => {
		const resolvers: ((v: string) => void)[] = [];
		callTool.mockImplementation(
			() => new Promise<string>((r) => resolvers.push(r)),
		);
		const target = ref("o/old");
		const check = useProjectCheck(target);
		const first = check.run();
		target.value = "o/new";
		const second = check.run();
		resolvers[1](JSON.stringify({ ...ok, target: "o/new" }));
		await second;
		expect(check.result.value?.target).toBe("o/new");
		expect(check.checking.value).toBe(false);
		resolvers[0](JSON.stringify({ ...ok, target: "o/old" }));
		await first;
		expect(check.result.value?.target).toBe("o/new");
	});

	it("ignores a stale failure once a newer check has started", async () => {
		const settle: { ok: (v: string) => void; fail: (e: unknown) => void }[] =
			[];
		callTool.mockImplementation(
			() =>
				new Promise<string>((ok, fail) => {
					settle.push({ ok, fail });
				}),
		);
		const target = ref("o/old");
		const check = useProjectCheck(target);
		const first = check.run();
		target.value = "o/new";
		const second = check.run();
		settle[0].fail(new Error("stale"));
		await first;
		expect(check.error.value).toBe("");
		expect(check.checking.value).toBe(true);
		settle[1].ok(JSON.stringify(ok));
		await second;
		expect(check.checking.value).toBe(false);
	});

	it("re-checks, debounced, when the target changes", async () => {
		vi.useFakeTimers();
		answer({ project_check: ok });
		const target = ref("");
		const check = useProjectCheck(target, undefined, 100);
		target.value = "o/r";
		await nextTick();
		expect(check.checking.value).toBe(true);
		expect(check.result.value).toBeNull();
		target.value = "o/r2";
		await nextTick();
		await vi.advanceTimersByTimeAsync(99);
		expect(callTool).not.toHaveBeenCalled();
		await vi.advanceTimersByTimeAsync(1);
		expect(callTool).toHaveBeenCalledTimes(1);
		expect(callTool).toHaveBeenCalledWith("project_check", { target: "o/r2" });
		expect(check.result.value?.ok).toBe(true);
		expect(check.checking.value).toBe(false);
	});

	it("re-checks when the options change and clears the old result", async () => {
		vi.useFakeTimers();
		answer({ project_check: ok });
		const models = ref(["a"]);
		const check = useProjectCheck(ref("o/r"), () => ({
			agent: "main",
			models: models.value,
		}));
		await check.run();
		expect(check.result.value).not.toBeNull();
		models.value = ["a", "b"];
		await nextTick();
		expect(check.result.value).toBeNull();
		expect(check.checking.value).toBe(true);
		await vi.advanceTimersByTimeAsync(400);
		expect(callTool).toHaveBeenLastCalledWith("project_check", {
			target: "o/r",
			agent: "main",
			models: ["a", "b"],
		});
		expect(check.result.value).not.toBeNull();
	});

	it("does not show checking when the target is cleared", async () => {
		vi.useFakeTimers();
		const target = ref("o/r");
		const check = useProjectCheck(target);
		target.value = "";
		await nextTick();
		expect(check.checking.value).toBe(false);
		await vi.advanceTimersByTimeAsync(400);
		expect(callTool).not.toHaveBeenCalled();
	});
});

describe("useAddProject", () => {
	it("lists the project, then adds it without a mode for inherit", async () => {
		answer({ project_add: {} });
		const add = useAddProject();
		await add("o/r", "main");
		expect(insertProject).toHaveBeenCalledWith("o/r", "main");
		expect(callTool).toHaveBeenCalledWith("project_add", {
			target: "o/r",
			agent: "main",
		});
		expect(undo).not.toHaveBeenCalled();
		expect(refreshProjectList).toHaveBeenCalledTimes(1);
	});

	it("passes a mode override", async () => {
		answer({ project_add: {} });
		await useAddProject()("o/r", "main", "manual");
		expect(callTool).toHaveBeenCalledWith("project_add", {
			target: "o/r",
			agent: "main",
			mode: "manual",
		});
	});

	it("drops the listed project and rethrows when the add fails", async () => {
		const err = new Error("not found");
		answer({ project_add: err });
		await expect(useAddProject()("o/r", "main", "watch")).rejects.toBe(err);
		expect(insertProject).toHaveBeenCalledWith("o/r", "main");
		expect(undo).toHaveBeenCalledTimes(1);
		expect(refreshProjectList).not.toHaveBeenCalled();
	});
});

describe("useRemoveProject", () => {
	it("lists the in-flight jobs the deletion would stop", async () => {
		answer({
			project_job_list: {
				jobs: [
					{ number: 1, status: "active" },
					{ number: 2, status: "complete" },
					{ number: 3, status: "waiting" },
					{ number: 4, status: "queued" },
					{ number: 5, status: "paused" },
					{ number: 6 },
				],
			},
		});
		const r = useRemoveProject(ref("o/r"));
		await r.loadInFlight();
		expect(callTool).toHaveBeenCalledWith("project_job_list", {
			target: "o/r",
			limit: 500,
		});
		expect(r.inFlight.value).toEqual([1, 3, 4, 5]);
	});

	it("treats an empty job list as nothing in flight", async () => {
		callTool.mockResolvedValue("");
		const r = useRemoveProject(ref("o/r"));
		r.inFlight.value = [9];
		await r.loadInFlight();
		expect(r.inFlight.value).toEqual([]);
	});

	it("leaves nothing in flight when the job list fails", async () => {
		answer({ project_job_list: new Error("down") });
		const r = useRemoveProject(ref("o/r"));
		r.inFlight.value = [9];
		await expect(r.loadInFlight()).rejects.toThrow("down");
		expect(r.inFlight.value).toEqual([]);
	});

	it("removes the project and returns the jobs it stopped", async () => {
		answer({ project_remove: { stopped_jobs: [1, 3] } });
		const target = ref("o/r");
		const r = useRemoveProject(target);
		await expect(r.remove(true)).resolves.toEqual([1, 3]);
		expect(callTool).toHaveBeenCalledWith("project_remove", {
			target: "o/r",
			delete_data: true,
		});
		expect(dropProject).toHaveBeenCalledWith("o/r");
		expect(refreshProjectList).toHaveBeenCalledTimes(1);
	});

	it("returns no stopped jobs when the server lists none", async () => {
		callTool.mockResolvedValue("");
		const r = useRemoveProject(ref("o/r"));
		await expect(r.remove(false)).resolves.toEqual([]);
		expect(callTool).toHaveBeenCalledWith("project_remove", {
			target: "o/r",
			delete_data: false,
		});
		expect(dropProject).toHaveBeenCalledWith("o/r");
	});

	it("keeps the project when the removal fails", async () => {
		answer({ project_remove: new Error("forbidden") });
		const r = useRemoveProject(ref("o/r"));
		await expect(r.remove(false)).rejects.toThrow("forbidden");
		expect(dropProject).not.toHaveBeenCalled();
		expect(refreshProjectList).not.toHaveBeenCalled();
	});
});
