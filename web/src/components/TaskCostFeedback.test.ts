// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { TaskAnalysis } from "../lib/taskAnalysis";
import type { TriggerFields } from "../lib/trigger";
import TaskCostFeedback from "./TaskCostFeedback.vue";

// #2078: TaskCostFeedback looks a task's prompt up in task_analyze's cache,
// analyzes it once typing pauses on a miss, and shows the precompile verdict
// with per-run and monthly estimates.

const callTool =
	vi.fn<(name: string, args: Record<string, unknown>) => Promise<string>>();
const triggerRuns = vi.fn<(t: TriggerFields) => Promise<number>>();

vi.mock("../composables/useMCP", () => ({
	useMCP: () => ({ callTool }),
}));

vi.mock("../composables/useTriggerPreview", () => ({
	useTriggerRuns: () => triggerRuns,
}));

type Props = InstanceType<typeof TaskCostFeedback>["$props"];

let wrappers: VueWrapper[] = [];
// The component caches analyses by input at module level, so every test uses
// its own agent to start from an empty cache.
let agentSeq = 0;
let agent = "";

function analysis(over: Partial<TaskAnalysis> = {}): TaskAnalysis {
	return {
		verdict: "deterministic",
		will_precompile: false,
		estimate: { available: true, min_tokens: 2000, max_tokens: 12000 },
		...over,
	};
}

function mountFeedback(props: Partial<Props> = {}) {
	const wrapper = mount(TaskCostFeedback, {
		props: { agent, prompt: "Summarize the inbox", debounceMs: 100, ...props },
	});
	wrappers.push(wrapper);
	return wrapper;
}

function text(w: VueWrapper, id: string): string {
	return w.find(`[data-testid="${id}"]`).text();
}

function has(w: VueWrapper, id: string): boolean {
	return w.find(`[data-testid="${id}"]`).exists();
}

function state(w: VueWrapper): string | undefined {
	return w.find('[data-testid="task-cost-feedback"]').attributes("data-state");
}

/** Answers the cached-only lookup with miss and full analyses with full. */
function respond(miss: string, full: () => Promise<string>) {
	callTool.mockImplementation(async (_name, args) =>
		args.cached_only ? miss : full(),
	);
}

beforeEach(() => {
	vi.useFakeTimers();
	agent = `bot-${++agentSeq}`;
	callTool.mockReset();
	triggerRuns.mockReset();
	triggerRuns.mockResolvedValue(0);
	vi.spyOn(console, "warn").mockImplementation(() => {});
});

afterEach(() => {
	for (const w of wrappers) w.unmount();
	wrappers = [];
	vi.useRealTimers();
	vi.restoreAllMocks();
});

describe("TaskCostFeedback", () => {
	it("renders nothing without an agent or prompt", async () => {
		const w = mountFeedback({ prompt: "   " });
		await flushPromises();
		expect(has(w, "task-cost-feedback")).toBe(false);
		expect(callTool).not.toHaveBeenCalled();
		expect(w.emitted("analysis")).toBeUndefined();
	});

	it("needs a project for a project task", async () => {
		const w = mountFeedback({ type: "project", project: "" });
		await flushPromises();
		expect(has(w, "task-cost-feedback")).toBe(false);
		expect(callTool).not.toHaveBeenCalled();
	});

	it("shows a script task as free without calling the server", async () => {
		const w = mountFeedback({ type: "script" });
		await flushPromises();
		expect(state(w)).toBe("script");
		expect(text(w, "task-cost-verdict")).toBe("Runs a script");
		expect(text(w, "task-cost-estimate")).toBe("0 tokens/run");
		expect(w.find('[aria-hidden="true"]').text()).toBe("✔");
		expect(callTool).not.toHaveBeenCalled();
	});

	it("looks up the cache first, then analyzes once typing pauses", async () => {
		respond("{}", async () => JSON.stringify(analysis()));
		const w = mountFeedback({ model: "gpt", target: "chan" });
		await flushPromises();

		expect(callTool).toHaveBeenCalledTimes(1);
		const [name, args] = callTool.mock.calls[0];
		expect(name).toBe("task_analyze");
		expect(args).toMatchObject({
			agent,
			content: "Summarize the inbox",
			type: "prompt",
			target: "chan",
			model: "gpt",
			precompile: false,
			cached_only: true,
		});
		expect(args).not.toHaveProperty("trigger");
		expect(args).not.toHaveProperty("project");
		expect(String(args.editor)).toMatch(/^task-editor-/);
		expect(state(w)).toBe("checking");
		expect(text(w, "task-cost-verdict")).toBe("Checking…");
		expect(w.emitted("analysis")?.at(-1)).toEqual([null]);

		await vi.advanceTimersByTimeAsync(100);
		await flushPromises();

		expect(callTool).toHaveBeenCalledTimes(2);
		expect(callTool.mock.calls[1][1]).not.toHaveProperty("cached_only");
		expect(callTool.mock.calls[1][1]).not.toHaveProperty("force");
		expect(state(w)).toBe("ready");
		expect(text(w, "task-cost-verdict")).toBe(
			"This task can run deterministically",
		);
		expect(text(w, "task-cost-estimate")).toBe("≈ 2k–12k tokens/run");
		expect(text(w, "task-cost-note")).toBe(
			"Precompiling it into a script would let runs skip the model; until then each run uses the model.",
		);
		expect(has(w, "task-cost-cached")).toBe(false);
		expect(w.emitted("analysis")?.at(-1)).toEqual([analysis()]);
	});

	it("shows a cached server result with its age and no model call", async () => {
		const at = new Date(Date.now() - 5 * 60_000).toISOString();
		const cached = analysis({ cached: true, analyzed_at: at });
		callTool.mockResolvedValue(JSON.stringify(cached));
		const w = mountFeedback();
		await flushPromises();

		expect(callTool).toHaveBeenCalledTimes(1);
		expect(state(w)).toBe("ready");
		expect(text(w, "task-cost-cached")).toBe("Cached · checked 5m ago");
		expect(w.find('[data-testid="task-cost-cached"]').attributes("title")).toBe(
			`Analyzed ${new Date(at).toLocaleString()}`,
		);
		expect(w.emitted("analysis")?.at(-1)).toEqual([cached]);
	});

	it("says just now for a result analyzed moments ago", async () => {
		callTool.mockResolvedValue(
			JSON.stringify(
				analysis({ cached: true, analyzed_at: new Date().toISOString() }),
			),
		);
		const w = mountFeedback();
		await flushPromises();
		expect(text(w, "task-cost-cached")).toBe("Cached · checked just now");
	});

	it("falls back to analyzing when the cached lookup throws", async () => {
		callTool.mockImplementation(async (_n, args) => {
			if (args.cached_only) throw new Error("offline");
			return JSON.stringify(analysis({ verdict: "partial" }));
		});
		const w = mountFeedback();
		await flushPromises();
		expect(state(w)).toBe("checking");
		expect(console.warn).toHaveBeenCalledWith(
			"task_analyze lookup failed:",
			expect.any(Error),
		);
		await vi.advanceTimersByTimeAsync(100);
		await flushPromises();
		expect(state(w)).toBe("ready");
		expect(text(w, "task-cost-verdict")).toBe("Partially deterministic");
	});

	it("reuses the module cache for unchanged input without another lookup", async () => {
		respond("", async () => JSON.stringify(analysis()));
		const first = mountFeedback();
		await flushPromises();
		await vi.advanceTimersByTimeAsync(100);
		await flushPromises();
		expect(state(first)).toBe("ready");
		expect(callTool).toHaveBeenCalledTimes(2);

		const second = mountFeedback();
		await flushPromises();
		expect(callTool).toHaveBeenCalledTimes(2);
		expect(state(second)).toBe("ready");
		expect(second.emitted("analysis")?.at(-1)).toEqual([
			{ ...analysis(), cached: true },
		]);
	});

	it("debounces edits after the first lookup and drops the old verdict", async () => {
		callTool.mockResolvedValue(JSON.stringify(analysis()));
		const w = mountFeedback();
		await flushPromises();
		expect(state(w)).toBe("ready");

		callTool.mockResolvedValue(
			JSON.stringify(
				analysis({ verdict: "nondeterministic", reason: "uses the web" }),
			),
		);
		await w.setProps({ prompt: "Browse the web" });
		expect(state(w)).toBe("checking");
		await w.setProps({ prompt: "Browse the web daily" });
		await vi.advanceTimersByTimeAsync(99);
		expect(callTool).toHaveBeenCalledTimes(1);
		await vi.advanceTimersByTimeAsync(1);
		await flushPromises();

		expect(callTool).toHaveBeenCalledTimes(2);
		expect(callTool.mock.calls[1][1].content).toBe("Browse the web daily");
		expect(text(w, "task-cost-verdict")).toBe("Not deterministic");
		expect(w.find('[aria-hidden="true"]').text()).toBe("✖");
		expect(text(w, "task-cost-note")).toBe("Can't precompile: uses the web");

		// Clearing the prompt goes idle and reports no analysis.
		await w.setProps({ prompt: "" });
		expect(has(w, "task-cost-feedback")).toBe(false);
		expect(w.emitted("analysis")?.at(-1)).toEqual([null]);
	});

	it("shows an error with a retry that analyzes again", async () => {
		let fail = true;
		respond("", async () => {
			if (fail) throw new Error("model unavailable");
			return JSON.stringify(analysis({ verdict: "partial" }));
		});
		const w = mountFeedback();
		await flushPromises();
		await vi.advanceTimersByTimeAsync(100);
		await flushPromises();

		expect(state(w)).toBe("error");
		expect(text(w, "task-cost-verdict")).toBe("Couldn't analyze this task.");
		expect(text(w, "task-cost-error")).toBe("model unavailable");
		expect(w.find('[aria-hidden="true"]').text()).toBe("!");
		expect(has(w, "task-cost-estimate")).toBe(false);
		expect(w.emitted("analysis")?.at(-1)).toEqual([null]);

		fail = false;
		await w.find('[data-testid="task-cost-retry"]').trigger("click");
		expect(state(w)).toBe("checking");
		await flushPromises();
		expect(callTool.mock.calls.at(-1)?.[1]).not.toHaveProperty("force");
		expect(state(w)).toBe("ready");
		expect(w.find('[aria-hidden="true"]').text()).toBe("◐");
		expect(text(w, "task-cost-note")).toBe(
			"Some steps need the model, so the task is not precompiled and runs through the model.",
		);
	});

	it("reports an unparseable result and a non-Error failure", async () => {
		respond("", async () => "not json");
		const w = mountFeedback();
		await flushPromises();
		await vi.advanceTimersByTimeAsync(100);
		await flushPromises();
		expect(text(w, "task-cost-error")).toBe("unexpected task_analyze result");

		callTool.mockRejectedValue("");
		await w.find('[data-testid="task-cost-retry"]').trigger("click");
		await flushPromises();
		expect(text(w, "task-cost-error")).toBe("The analysis failed.");
	});

	it("ignores a request the server superseded", async () => {
		respond("", async () => {
			throw new Error("analysis superseded by a newer request");
		});
		const w = mountFeedback();
		await flushPromises();
		await vi.advanceTimersByTimeAsync(100);
		await flushPromises();
		expect(state(w)).toBe("checking");
		expect(console.warn).not.toHaveBeenCalledWith(
			"task_analyze failed:",
			expect.anything(),
		);
	});

	it("re-checks a result bypassing the cache", async () => {
		callTool.mockResolvedValue(
			JSON.stringify(
				analysis({ cached: true, analyzed_at: "2026-11-30T00:00:00Z" }),
			),
		);
		const w = mountFeedback();
		await flushPromises();
		expect(has(w, "task-cost-cached")).toBe(true);

		callTool.mockResolvedValue(
			JSON.stringify(analysis({ will_precompile: true })),
		);
		await w.find('[data-testid="task-cost-recheck"]').trigger("click");
		await flushPromises();
		expect(callTool.mock.calls.at(-1)?.[1]).toMatchObject({ force: true });
		expect(has(w, "task-cost-cached")).toBe(false);
		expect(text(w, "task-cost-note")).toBe(
			"It will be precompiled into a script, so runs need no model calls.",
		);
	});

	it("discards a stale analysis when the input changes mid-request", async () => {
		let resolve: (v: string) => void = () => {};
		respond("", () => new Promise((r) => (resolve = r)));
		const w = mountFeedback();
		await flushPromises();
		await vi.advanceTimersByTimeAsync(100);
		await w.setProps({ prompt: "" });
		resolve(JSON.stringify(analysis()));
		await flushPromises();
		expect(has(w, "task-cost-feedback")).toBe(false);
	});

	it("discards a stale lookup and a stale failure", async () => {
		let resolveLookup: (v: string) => void = () => {};
		callTool.mockImplementation(() => new Promise((r) => (resolveLookup = r)));
		const w = mountFeedback();
		await w.setProps({ prompt: "" });
		resolveLookup(JSON.stringify(analysis()));
		await flushPromises();
		expect(has(w, "task-cost-feedback")).toBe(false);

		let reject: (e: Error) => void = () => {};
		callTool.mockImplementation(() => new Promise((_r, j) => (reject = j)));
		await w.setProps({ prompt: "Another prompt" });
		await vi.advanceTimersByTimeAsync(100);
		await w.setProps({ prompt: "" });
		reject(new Error("boom"));
		await flushPromises();
		expect(has(w, "task-cost-feedback")).toBe(false);
	});

	it("shows the cost without precompile and the monthly estimate for a schedule", async () => {
		triggerRuns.mockResolvedValue(30);
		callTool.mockResolvedValue(
			JSON.stringify(
				analysis({
					will_precompile: true,
					estimate: {
						available: true,
						min_tokens: 1000,
						max_tokens: 1000,
						min_cost_usd: 0.01,
						max_cost_usd: 0.02,
					},
					without_precompile: {
						available: true,
						min_tokens: 5000,
						max_tokens: 9000,
					},
				}),
			),
		);
		const trigger: TriggerFields = {
			trigger: "daily",
			schedule: "",
			every: "",
			at: "09:00",
			days: "",
			startAt: "",
			timezone: "",
			overlap: "queue",
			missed: "skip",
		};
		const w = mountFeedback({ trigger, precompile: true });
		await flushPromises();
		expect(callTool.mock.calls[0][1].precompile).toBe(true);
		expect(text(w, "task-cost-estimate")).toBe(
			"≈ 1k tokens/run ($0.010–$0.020)",
		);
		expect(text(w, "task-cost-without-precompile")).toBe(
			"≈ 5k–9k tokens/run without precompile",
		);
		expect(has(w, "task-cost-monthly")).toBe(false);

		await vi.advanceTimersByTimeAsync(300);
		await flushPromises();
		expect(triggerRuns).toHaveBeenCalledWith(trigger);
		expect(text(w, "task-cost-monthly")).toBe(
			"≈ 30k tokens/month ($0.300–$0.600)",
		);
		expect(has(w, "task-cost-context")).toBe(false);

		// A one-off trigger has no monthly projection.
		await w.setProps({ trigger: { ...trigger, trigger: "once" } });
		expect(has(w, "task-cost-monthly")).toBe(false);
	});

	it("drops a stale run count when the trigger changes again", async () => {
		let resolveRuns: (n: number) => void = () => {};
		triggerRuns.mockImplementation(() => new Promise((r) => (resolveRuns = r)));
		callTool.mockResolvedValue(JSON.stringify(analysis()));
		const trigger = { trigger: "daily", at: "09:00" } as TriggerFields;
		const w = mountFeedback({ trigger });
		await flushPromises();
		await vi.advanceTimersByTimeAsync(300);
		await w.setProps({ trigger: null });
		resolveRuns(30);
		await flushPromises();
		expect(has(w, "task-cost-monthly")).toBe(false);
	});

	it("shows an unavailable estimate and no monthly projection", async () => {
		triggerRuns.mockResolvedValue(30);
		callTool.mockResolvedValue(
			JSON.stringify(
				analysis({
					verdict: "nondeterministic",
					estimate: { available: false, min_tokens: 0, max_tokens: 0 },
				}),
			),
		);
		const w = mountFeedback({
			trigger: { trigger: "daily" } as TriggerFields,
		});
		await flushPromises();
		await vi.advanceTimersByTimeAsync(300);
		await flushPromises();
		expect(text(w, "task-cost-estimate")).toBe(
			"Estimate unavailable: depends on the task's input",
		);
		expect(has(w, "task-cost-monthly")).toBe(false);
		expect(has(w, "task-cost-note")).toBe(false);
	});

	it("describes a workflow's message context and precompiled runs", async () => {
		callTool.mockResolvedValue(
			JSON.stringify(
				analysis({
					will_precompile: true,
					without_precompile: {
						available: true,
						min_tokens: 3000,
						max_tokens: 8000,
						min_context_tokens: 500,
						max_context_tokens: 2500,
					},
				}),
			),
		);
		const w = mountFeedback({ triggerType: "message" });
		await flushPromises();
		expect(callTool.mock.calls[0][1].trigger).toBe("message");
		expect(text(w, "task-cost-context")).toBe(
			"On the model, each run would also carry the matched message and the messages before it (≈ 500–2.5k tokens).",
		);
		expect(text(w, "task-cost-note")).toBe(
			"It will be precompiled into a script that runs on each matching message with no model calls; a run whose script fails falls back to the model.",
		);
	});

	it("describes a workflow run that uses the model", async () => {
		callTool.mockResolvedValue(
			JSON.stringify(
				analysis({
					estimate: {
						available: true,
						min_tokens: 3000,
						max_tokens: 8000,
						min_context_tokens: 1200,
						max_context_tokens: 1200,
					},
				}),
			),
		);
		const w = mountFeedback({ triggerType: "message" });
		await flushPromises();
		expect(text(w, "task-cost-context")).toBe(
			"Includes the matched message and the messages before it, ≈ 1.2k tokens each model call.",
		);
		expect(text(w, "task-cost-note")).toBe(
			"Precompiling it would let runs skip the model on each matching message; until then each run uses the model.",
		);
	});

	it("omits the context note when a workflow carries no context", async () => {
		callTool.mockResolvedValue(JSON.stringify(analysis()));
		const w = mountFeedback({ triggerType: "message" });
		await flushPromises();
		expect(has(w, "task-cost-context")).toBe(false);
	});

	it("describes a project task's clone", async () => {
		callTool.mockResolvedValue(
			JSON.stringify(analysis({ will_precompile: true })),
		);
		const w = mountFeedback({ type: "project", project: "acme/app" });
		await flushPromises();
		expect(callTool.mock.calls[0][1]).toMatchObject({
			type: "project",
			project: "acme/app",
		});
		expect(text(w, "task-cost-note")).toBe(
			"It will be precompiled into a script that runs in a clone of the project with no model calls; a run whose script fails falls back to the model.",
		);

		callTool.mockResolvedValue(JSON.stringify(analysis()));
		await w.setProps({ prompt: "Run the tests" });
		await vi.advanceTimersByTimeAsync(100);
		await flushPromises();
		expect(text(w, "task-cost-note")).toBe(
			"Precompiling it would let runs skip the model in the project's clone; until then each run uses the model.",
		);
	});

	it("names the model steps of a partial verdict", async () => {
		callTool.mockResolvedValue(
			JSON.stringify(
				analysis({
					verdict: "partial",
					model_steps: ["summarize", "classify"],
				}),
			),
		);
		const w = mountFeedback();
		await flushPromises();
		expect(text(w, "task-cost-note")).toBe(
			"Summarize; classify needs the model, so the task is not precompiled and runs through the model.",
		);
	});

	it("cancels pending work when unmounted", async () => {
		respond("", async () => JSON.stringify(analysis()));
		const w = mountFeedback({ trigger: { trigger: "daily" } as TriggerFields });
		await flushPromises();
		w.unmount();
		wrappers = wrappers.filter((x) => x !== w);
		await vi.advanceTimersByTimeAsync(500);
		expect(callTool).toHaveBeenCalledTimes(1);
		expect(triggerRuns).not.toHaveBeenCalled();
	});
});
