// @vitest-environment happy-dom
import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { MCPToolInfo } from "../composables/useMCP";
import { toolRunStorageKey } from "../lib/systemToolFields";
import { AppSelectStub } from "../test/uiStubs";
import SystemToolsView from "./SystemToolsView.vue";
import { AppLayoutStub } from "./viewTestStubs";

// #1615: System > Tools lists MCP tools and activated skills, and runs a
// tool from a form built from its input schema.

const listTools = vi.fn<() => Promise<MCPToolInfo[]>>();
const callTool =
	vi.fn<(name: string, args?: Record<string, unknown>) => Promise<string>>();

vi.mock("../composables/useMCP", () => ({
	useMCP: () => ({ listTools, callTool }),
}));

const TOOLS: MCPToolInfo[] = [
	{ name: "task_list", description: "List tasks" },
	{
		name: "task_run",
		description: "Run a task",
		inputSchema: {
			required: ["name"],
			properties: {
				name: { type: "string", description: "Task name" },
				count: { type: "integer", default: 2 },
				dry: { type: "boolean" },
				mode: { enum: ["fast", "slow"] },
				opts: { type: "object", default: { a: 1 } },
				note: { type: ["string", "null"] },
			},
		},
	},
	{ name: "agent_list", description: "  " },
];

const SKILLS = [
	{
		name: "zeta",
		description: "Z skill",
		path: "/z",
		enabled: true,
		source: "user",
	},
	{ name: "alpha", path: "/a", enabled: true, source: "builtin" },
	{
		name: "off",
		description: "Off",
		path: "/o",
		enabled: false,
		source: "user",
	},
];

function deferred<T>() {
	let resolve!: (value: T) => void;
	let reject!: (reason?: unknown) => void;
	const promise = new Promise<T>((res, rej) => {
		resolve = res;
		reject = rej;
	});
	return { promise, resolve, reject };
}

function mountView() {
	return mount(SystemToolsView, {
		global: {
			stubs: {
				AppLayout: AppLayoutStub,
				AppSelect: AppSelectStub,
				SystemSettingsLink: true,
				TranscriptionStatusCard: true,
				teleport: true,
			},
		},
	});
}

beforeEach(() => {
	listTools.mockResolvedValue(TOOLS);
	callTool.mockImplementation(async (name) =>
		name === "skills_list" ? JSON.stringify(SKILLS) : `ran ${name}`,
	);
});

afterEach(() => {
	vi.clearAllMocks();
	window.sessionStorage.clear();
});

describe("catalog", () => {
	it("shows skeletons and a disabled refresh button while loading", async () => {
		const pending = deferred<MCPToolInfo[]>();
		listTools.mockReturnValue(pending.promise);
		const wrapper = mountView();
		await flushPromises();
		const refresh = wrapper.get("nav button");
		expect(refresh.text()).toBe("Refreshing…");
		expect(refresh.attributes("disabled")).toBeDefined();
		expect(wrapper.text()).not.toContain("Tool Groups");
		pending.resolve(TOOLS);
		await flushPromises();
		expect(refresh.text()).toBe("Refresh");
		expect(refresh.attributes("disabled")).toBeUndefined();
	});

	it("renders grouped tools and enabled skills sorted by name", async () => {
		const wrapper = mountView();
		await flushPromises();
		expect(callTool).toHaveBeenCalledWith("skills_list");

		const counts = wrapper.findAll("p.text-3xl").map((p) => p.text());
		expect(counts).toEqual(["2", "3", "2"]);

		const groups = wrapper.findAll("h3").map((h3) => h3.text());
		expect(groups).toEqual(["Agent", "Tasks", "Activated Skills"]);
		expect(wrapper.findAll("code").map((c) => c.text())).toEqual([
			"agent_list",
			"task_list",
			"task_run",
		]);
		expect(wrapper.text()).toContain("1 tool");
		expect(wrapper.text()).toContain("2 tools");
		expect(wrapper.text()).toContain(
			"No description available from the MCP server.",
		);

		const skillNames = wrapper
			.findAll("span.text-sm.font-semibold")
			.map((s) => s.text());
		expect(skillNames).toEqual(["alpha", "zeta"]);
		expect(wrapper.text()).toContain(
			"No description available for this skill.",
		);
		expect(wrapper.text()).not.toContain("Off");
		expect(wrapper.text()).toContain("2 active");
	});

	it("says when no skills are enabled", async () => {
		callTool.mockResolvedValue("null");
		const wrapper = mountView();
		await flushPromises();
		expect(wrapper.text()).toContain(
			"No skills are enabled in the current configuration.",
		);
	});

	it("shows load errors and clears the catalog", async () => {
		const wrapper = mountView();
		await flushPromises();
		listTools.mockRejectedValueOnce(new Error("MCP down"));
		await wrapper.get("nav button").trigger("click");
		await flushPromises();
		expect(wrapper.text()).toContain("MCP down");
		expect(wrapper.findAll("code")).toHaveLength(0);
		expect(wrapper.findAll("p.text-3xl").map((p) => p.text())).toEqual([
			"0",
			"0",
			"0",
		]);

		callTool.mockRejectedValueOnce("plain failure");
		await wrapper.get("nav button").trigger("click");
		await flushPromises();
		expect(wrapper.text()).toContain("plain failure");
		expect(wrapper.text()).not.toContain("MCP down");
	});
});

describe("run modal", () => {
	async function openRun(name: string) {
		const wrapper = mountView();
		await flushPromises();
		await wrapper.get(`[data-testid="run-tool-${name}"]`).trigger("click");
		return wrapper;
	}

	const output = (wrapper: Awaited<ReturnType<typeof openRun>>) =>
		wrapper.get('[data-testid="tool-run-output"]');

	it("builds a form from the input schema with defaults", async () => {
		const wrapper = await openRun("task_run");
		expect(wrapper.text()).toContain("Run Tool");
		expect(wrapper.findAll("label").map((l) => l.text())).toEqual([
			"count",
			"dry",
			"mode",
			"name",
			"note",
			"opts",
		]);
		expect(wrapper.text()).toContain("Required");
		const inputs = wrapper.findAll<HTMLInputElement>("input[type=text]");
		expect(inputs.map((i) => i.element.value)).toEqual(["2"]);
		const name = wrapper.get<HTMLTextAreaElement>(
			'textarea[aria-label="name"]',
		);
		expect(name.element.value).toBe("");
		expect(name.attributes("placeholder")).toBe("Task name");
		expect(
			wrapper.get<HTMLTextAreaElement>('textarea[aria-label="opts"]').element
				.value,
		).toBe('{\n  "a": 1\n}');
		const selects = wrapper.findAll("select");
		expect(selects.map((s) => s.attributes("aria-label"))).toEqual([
			"dry",
			"mode",
			"note when empty",
		]);
		expect(selects[1].findAll("option").map((o) => o.text())).toEqual([
			"Choose mode",
			"fast",
			"slow",
		]);
		expect(wrapper.text()).toContain("Task name Type: string");
		expect(output(wrapper).text()).toBe("Run the tool to see its output.");
		expect(
			JSON.parse(
				window.sessionStorage.getItem(toolRunStorageKey("task_run")) ?? "",
			),
		).toEqual({
			values: {
				count: "2",
				dry: "",
				mode: "",
				name: "",
				note: "",
				opts: '{\n  "a": 1\n}',
			},
			blankModes: { note: "unset" },
			output: "",
		});
	});

	it("says when a tool declares no arguments", async () => {
		const wrapper = await openRun("agent_list");
		expect(wrapper.text()).toContain(
			"This tool does not declare any input arguments.",
		);
	});

	it("requires required fields", async () => {
		const wrapper = await openRun("task_run");
		await wrapper.get("button.bg-blue-600").trigger("click");
		await flushPromises();
		expect(wrapper.text()).toContain("name is required.");
		expect(callTool).not.toHaveBeenCalledWith("task_run", expect.anything());
	});

	it("reports invalid field values", async () => {
		const wrapper = await openRun("task_run");
		await wrapper.get('textarea[aria-label="name"]').setValue("build");
		await wrapper.get('input[aria-label="count"]').setValue("1.5");
		await wrapper.get("button.bg-blue-600").trigger("click");
		await flushPromises();
		expect(wrapper.text()).toContain("count must be an integer.");
	});

	it("runs the tool with parsed arguments and persists the result", async () => {
		const pending = deferred<string>();
		const wrapper = await openRun("task_run");
		callTool.mockReturnValueOnce(pending.promise);
		await wrapper.get('textarea[aria-label="name"]').setValue("  build\n");
		await wrapper.get('input[aria-label="count"]').setValue(" 3 ");
		// The stubbed teleport re-renders the modal, so query fresh elements.
		await wrapper.findAll("select")[0].setValue("true");
		await wrapper.findAll("select")[1].setValue("slow");

		const run = () => wrapper.get("button.bg-blue-600");
		await run().trigger("click");
		await flushPromises();
		expect(run().text()).toBe("Running…");
		expect(run().attributes("disabled")).toBeDefined();
		// #2790: text is sent exactly as entered; typed values are trimmed.
		expect(callTool).toHaveBeenLastCalledWith("task_run", {
			count: 3,
			dry: true,
			mode: "slow",
			name: "  build\n",
			opts: { a: 1 },
		});
		pending.resolve("task output");
		await flushPromises();
		expect(run().text()).toBe("Run Tool");
		expect(output(wrapper).text()).toBe("task output");
		expect(wrapper.text()).not.toContain("Showing stale output");
		expect(
			JSON.parse(
				window.sessionStorage.getItem(toolRunStorageKey("task_run")) ?? "",
			),
		).toMatchObject({
			values: { name: "  build\n", mode: "slow" },
			output: "task output",
		});
	});

	it("restores stored values and marks earlier output stale", async () => {
		window.sessionStorage.setItem(
			toolRunStorageKey("task_run"),
			JSON.stringify({
				values: { name: "deploy", count: 7 },
				output: "previous output",
			}),
		);
		const pending = deferred<string>();
		const wrapper = await openRun("task_run");
		// A non-string stored value falls back to the schema default.
		expect(
			wrapper.get<HTMLInputElement>('input[aria-label="count"]').element.value,
		).toBe("2");
		expect(
			wrapper.get<HTMLTextAreaElement>('textarea[aria-label="name"]').element
				.value,
		).toBe("deploy");
		expect(output(wrapper).text()).toBe("previous output");
		expect(wrapper.text()).toContain("Showing stale output");

		callTool.mockReturnValueOnce(pending.promise);
		await wrapper.get("button.bg-blue-600").trigger("click");
		expect(wrapper.text()).toContain("Showing stale output");
		expect(output(wrapper).classes()).toContain("text-gray-400");
		pending.reject("tool exploded");
		await flushPromises();
		expect(wrapper.text()).toContain("tool exploded");
		expect(wrapper.text()).toContain("Showing stale output");
		expect(output(wrapper).text()).toBe("previous output");
		expect(output(wrapper).classes()).toContain("text-gray-400");
	});

	it("marks the previous output stale when a later run fails", async () => {
		const wrapper = await openRun("task_list");
		const run = () => wrapper.get("button.bg-blue-600");
		callTool.mockResolvedValueOnce("bot output");
		await run().trigger("click");
		await flushPromises();
		expect(output(wrapper).text()).toBe("bot output");
		expect(wrapper.text()).not.toContain("Showing stale output");

		callTool.mockRejectedValueOnce(new Error('agent "nope-agent" not found'));
		await run().trigger("click");
		await flushPromises();
		expect(wrapper.text()).toContain('agent "nope-agent" not found');
		expect(wrapper.text()).toContain("Showing stale output");
		expect(output(wrapper).text()).toBe("bot output");
		expect(output(wrapper).classes()).toContain("text-gray-400");
	});

	it("does not mark the placeholder stale when the first run fails", async () => {
		const wrapper = await openRun("task_list");
		callTool.mockRejectedValueOnce(new Error("boom"));
		await wrapper.get("button.bg-blue-600").trigger("click");
		await flushPromises();
		expect(wrapper.text()).toContain("boom");
		expect(wrapper.text()).not.toContain("Showing stale output");
		expect(output(wrapper).classes()).toContain("text-gray-100");
	});

	// #2790: an optional field can send an empty string or null on purpose.
	it("sends an empty string or null for a blank optional field on request", async () => {
		const wrapper = await openRun("task_run");
		await wrapper.get('textarea[aria-label="name"]').setValue("build");
		const run = () => wrapper.get("button.bg-blue-600");
		await run().trigger("click");
		await flushPromises();
		expect(callTool).toHaveBeenLastCalledWith(
			"task_run",
			expect.not.objectContaining({ note: expect.anything() }),
		);

		const mode = () => wrapper.get('[data-testid="blank-mode-note"]');
		expect(
			mode()
				.findAll("option")
				.map((o) => o.text()),
		).toEqual(["Leave unset", "Send empty string", "Send null"]);
		await mode().setValue("empty");
		await run().trigger("click");
		await flushPromises();
		expect(callTool).toHaveBeenLastCalledWith(
			"task_run",
			expect.objectContaining({ note: "" }),
		);

		await mode().setValue("null");
		await run().trigger("click");
		await flushPromises();
		expect(callTool).toHaveBeenLastCalledWith(
			"task_run",
			expect.objectContaining({ note: null }),
		);
		expect(
			JSON.parse(
				window.sessionStorage.getItem(toolRunStorageKey("task_run")) ?? "",
			).blankModes,
		).toEqual({ note: "null" });

		// A whitespace-only value is text, so it is sent and hides the choice.
		await wrapper.get('textarea[aria-label="note"]').setValue("  ");
		expect(wrapper.find('[data-testid="blank-mode-note"]').exists()).toBe(
			false,
		);
		await run().trigger("click");
		await flushPromises();
		expect(callTool).toHaveBeenLastCalledWith(
			"task_run",
			expect.objectContaining({ note: "  " }),
		);
	});

	it("restores a stored blank-value choice", async () => {
		window.sessionStorage.setItem(
			toolRunStorageKey("task_run"),
			JSON.stringify({
				values: { name: "deploy" },
				blankModes: { note: "empty", name: "null" },
			}),
		);
		const wrapper = await openRun("task_run");
		expect(
			wrapper.get<HTMLSelectElement>('[data-testid="blank-mode-note"]').element
				.value,
		).toBe("empty");
		await wrapper.get("button.bg-blue-600").trigger("click");
		await flushPromises();
		expect(callTool).toHaveBeenLastCalledWith(
			"task_run",
			expect.objectContaining({ name: "deploy", note: "" }),
		);
	});

	it("shows Error messages from a failed run", async () => {
		const wrapper = await openRun("task_list");
		callTool.mockRejectedValueOnce(new Error("permission denied"));
		await wrapper.get("button.bg-blue-600").trigger("click");
		await flushPromises();
		expect(callTool).toHaveBeenLastCalledWith("task_list", {});
		expect(wrapper.text()).toContain("permission denied");
	});

	// #2798: closing the modal mid-run must not drop the run's result.
	describe("closed mid-run", () => {
		const closeModal = async (wrapper: Awaited<ReturnType<typeof openRun>>) => {
			const close = wrapper.findAll("button").find((b) => b.text() === "Close");
			await close?.trigger("click");
		};
		const stored = (name: string) =>
			JSON.parse(window.sessionStorage.getItem(toolRunStorageKey(name)) ?? "");

		it("stores a successful result and shows it on reopen", async () => {
			window.sessionStorage.setItem(
				toolRunStorageKey("task_list"),
				JSON.stringify({ values: {}, output: "old output" }),
			);
			const pending = deferred<string>();
			const wrapper = await openRun("task_list");
			callTool.mockReturnValueOnce(pending.promise);
			await wrapper.get("button.bg-blue-600").trigger("click");
			await closeModal(wrapper);
			// Another tool opened meanwhile must not receive the result.
			await wrapper.get('[data-testid="run-tool-agent_list"]').trigger("click");

			pending.resolve("late output");
			await flushPromises();
			expect(output(wrapper).text()).toBe("Run the tool to see its output.");
			expect(stored("task_list")).toMatchObject({
				values: {},
				output: "late output",
			});
			expect(stored("agent_list").output).toBe("");

			await closeModal(wrapper);
			await wrapper.get('[data-testid="run-tool-task_list"]').trigger("click");
			expect(output(wrapper).text()).toBe("late output");
			expect(wrapper.text()).toContain("Run Tool");
		});

		it("keeps the earlier stored output when the run fails", async () => {
			window.sessionStorage.setItem(
				toolRunStorageKey("task_list"),
				JSON.stringify({ values: {}, output: "old output" }),
			);
			const pending = deferred<string>();
			const wrapper = await openRun("task_list");
			callTool.mockReturnValueOnce(pending.promise);
			await wrapper.get("button.bg-blue-600").trigger("click");
			await closeModal(wrapper);

			pending.reject(new Error("boom"));
			await flushPromises();
			expect(stored("task_list")).toMatchObject({
				values: {},
				output: "old output",
			});

			await wrapper.get('[data-testid="run-tool-task_list"]').trigger("click");
			expect(output(wrapper).text()).toBe("old output");
			expect(wrapper.text()).toContain("Showing stale output");
			expect(wrapper.get("button.bg-blue-600").text()).toBe("Run Tool");
		});

		it("shows the run as going when the tool is reopened", async () => {
			const pending = deferred<string>();
			const wrapper = await openRun("task_run");
			callTool.mockReturnValueOnce(pending.promise);
			await wrapper.get('textarea[aria-label="name"]').setValue("build");
			await wrapper.get("button.bg-blue-600").trigger("click");
			await closeModal(wrapper);

			await wrapper.get('[data-testid="run-tool-task_run"]').trigger("click");
			const run = () => wrapper.get("button.bg-blue-600");
			expect(run().text()).toBe("Running…");
			expect(run().attributes("disabled")).toBeDefined();
			// An edit made after reopening survives the late result.
			await wrapper.get('textarea[aria-label="name"]').setValue("deploy");

			pending.reject(new Error("boom"));
			await flushPromises();
			expect(run().text()).toBe("Run Tool");
			expect(wrapper.text()).toContain("boom");

			callTool.mockReturnValueOnce(Promise.resolve("next output"));
			await run().trigger("click");
			await flushPromises();
			expect(output(wrapper).text()).toBe("next output");
			expect(stored("task_run")).toMatchObject({
				values: { name: "deploy" },
				output: "next output",
			});
		});

		it("delivers a success to the reopened modal and keeps its edits", async () => {
			const pending = deferred<string>();
			const wrapper = await openRun("task_run");
			callTool.mockReturnValueOnce(pending.promise);
			await wrapper.get('textarea[aria-label="name"]').setValue("build");
			await wrapper.get("button.bg-blue-600").trigger("click");
			await closeModal(wrapper);
			await wrapper.get('[data-testid="run-tool-task_run"]').trigger("click");
			await wrapper.get('textarea[aria-label="name"]').setValue("deploy");

			pending.resolve("late output");
			await flushPromises();
			expect(output(wrapper).text()).toBe("late output");
			expect(wrapper.text()).not.toContain("Showing stale output");
			expect(stored("task_run")).toMatchObject({
				values: { name: "deploy" },
				output: "late output",
			});
		});
	});

	it("closes", async () => {
		const wrapper = await openRun("task_list");
		const close = wrapper.findAll("button").find((b) => b.text() === "Close");
		await close?.trigger("click");
		expect(wrapper.text()).not.toContain("Run Tool");
		expect(wrapper.find('[data-testid="tool-run-output"]').exists()).toBe(
			false,
		);
	});
});
