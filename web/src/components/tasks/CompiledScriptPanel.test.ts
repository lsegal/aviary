// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";
import type { TaskCompileAttempt } from "../../lib/compiledStatus";
import type { TaskAnalysis } from "../../lib/taskAnalysis";
import type { Job } from "../../stores/jobs";
import { type AgentTask, taskRunPath } from "../../stores/settings";
import CompiledScriptPanel from "./CompiledScriptPanel.vue";

// #2241: the compiled script panel shows a precompiling task's script beside
// its prompt, with the compiler's notes, compile attempts and actions.

const NOW = Date.parse("2026-12-03T12:00:00Z");
const SCRIPT = "-- greet\nlocal x = 1\nprint('hi', x)";

const wrappers: VueWrapper[] = [];

function task(overrides: Partial<AgentTask> = {}): AgentTask {
	return {
		name: "t",
		prompt: "Do the thing",
		precompile: true,
		...overrides,
	} as AgentTask;
}

const compiledTask = (overrides: Partial<AgentTask> = {}) =>
	task({ compiled: SCRIPT, compiled_key: "abcdef1234567", ...overrides });

function attempt(
	overrides: Partial<TaskCompileAttempt> = {},
): TaskCompileAttempt {
	return {
		id: "a1",
		status: "succeeded",
		created_at: "2026-12-03T11:00:00Z",
		prompt: "Do the thing",
		script: SCRIPT,
		...overrides,
	};
}

type Props = InstanceType<typeof CompiledScriptPanel>["$props"];

async function mountPanel(props: Partial<Props> = {}) {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:p(.*)*", component: { template: "<div />" } }],
	});
	await router.push("/");
	await router.isReady();
	const w = mount(CompiledScriptPanel, {
		props: {
			agent: "bot",
			task: compiledTask(),
			attempts: [],
			lastFailedRun: null,
			...props,
		} as Props,
		global: { plugins: [router] },
	});
	wrappers.push(w);
	return w;
}

const byId = (w: VueWrapper, id: string) => w.find(`[data-testid="${id}"]`);

beforeEach(() => {
	vi.useFakeTimers();
	vi.setSystemTime(NOW);
});

afterEach(() => {
	for (const w of wrappers.splice(0)) w.unmount();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

describe("CompiledScriptPanel", () => {
	it("renders the compiled script highlighted and numbered", async () => {
		const w = await mountPanel({ attempts: [attempt()] });
		const lines = w.findAll('[data-testid="compiled-panel-line"]');
		expect(lines.map((l) => l.attributes("data-line"))).toEqual([
			"1",
			"2",
			"3",
		]);
		expect(lines[0].text()).toContain("-- greet");
		expect(lines[1].find(".text-purple-700").text()).toBe("local");
		expect(lines[2].find(".text-green-700").text()).toBe("'hi'");
		expect(byId(w, "compiled-panel-empty").exists()).toBe(false);
		expect(byId(w, "compiled-panel-stale").exists()).toBe(false);
		expect(
			w.get('[data-testid="compiled-panel"]').attributes("data-stale"),
		).toBe("false");
	});

	it("highlights the line the last failed run's error points at", async () => {
		const run = {
			id: "run-1",
			created_at: "2026-12-03T11:30:00Z",
			script_error: '[string "<string>"]:<string>:2: boom',
		} as Job;
		const w = await mountPanel({ lastFailedRun: run });
		const lines = w.findAll('[data-testid="compiled-panel-line"]');
		expect(lines[1].classes()).toContain("bg-red-50");
		expect(lines[0].classes()).not.toContain("bg-red-50");
		const link = w.get('[data-testid="compiled-panel-last-failed"]');
		expect(link.attributes("href")).toBe(taskRunPath("bot", "t", "run-1"));
		expect(link.attributes("title")).toBe(run.script_error);
		expect(link.text()).toBe("Last failed run (30m ago)");
	});

	it("shows the stale notice with the source prompt and version", async () => {
		const src = attempt({ prompt: "Old prompt" });
		const w = await mountPanel({ attempts: [src], editedPrompt: "New prompt" });
		const stale = w.get('[data-testid="compiled-panel-stale"]');
		expect(
			w.get('[data-testid="compiled-panel"]').attributes("data-stale"),
		).toBe("true");
		expect(byId(w, "compiled-panel-source-version").text()).toBe("vabcdef1");
		expect(stale.text()).toContain(new Date(src.created_at).toLocaleString());
		expect(byId(w, "compiled-panel-source-prompt").text()).toBe("Old prompt");
		expect(byId(w, "compiled-panel-prediction").exists()).toBe(false);
	});

	it("shows an unknown version when the stale script has no compile key or source", async () => {
		const w = await mountPanel({
			task: compiledTask({ compiled_key: undefined }),
			editedPrompt: "Changed",
		});
		expect(byId(w, "compiled-panel-source-version").text()).toBe("unknown");
		expect(byId(w, "compiled-panel-source-prompt").exists()).toBe(false);
	});

	it.each([
		{
			name: "would not compile, with a reason",
			analysis: {
				verdict: "model",
				will_precompile: false,
				reason: "uses judgement",
			},
			text: "Live analysis predicts the edited prompt would not compile (model: uses judgement), so runs would use the model.",
		},
		{
			name: "would not compile, without a reason",
			analysis: { verdict: "model", will_precompile: false },
			text: "Live analysis predicts the edited prompt would not compile (model), so runs would use the model.",
		},
		{
			name: "compiles differently",
			analysis: { verdict: "deterministic", will_precompile: true },
			text: "Live analysis predicts the edited prompt compiles to a different script when saved.",
		},
	])(
		"predicts a recompile when the analysis $name",
		async ({ analysis, text }) => {
			const w = await mountPanel({
				attempts: [attempt()],
				editedPrompt: "Edited",
				analysis: analysis as unknown as TaskAnalysis,
			});
			expect(byId(w, "compiled-panel-prediction").text()).toBe(text);
		},
	);

	it.each([
		{
			name: "compiling",
			task: task(),
			attempts: [],
			text: "Compiling… the script shows here once it is compiled.",
		},
		{
			name: "failed",
			task: task(),
			attempts: [attempt({ status: "failed", reason: "syntax error" })],
			text: "The last compile attempt failed, so there is no compiled script.",
		},
		{
			name: "not compiled",
			task: task({ compiled_key: "k" }),
			attempts: [],
			text: "The prompt is not deterministic enough to compile, so runs use the model.",
		},
		{
			name: "not precompiling",
			task: task({ precompile: false }),
			attempts: [],
			text: "Not compiled yet. Save with precompile on to compile the prompt.",
		},
	])(
		"explains a missing script when $name",
		async ({ task: t, attempts, text }) => {
			const w = await mountPanel({ task: t, attempts });
			expect(byId(w, "compiled-panel-empty").text()).toBe(text);
			expect(byId(w, "compiled-panel-script").exists()).toBe(false);
			expect(byId(w, "compiled-panel-copy").exists()).toBe(false);
		},
	);

	it("shows the source attempt's reason as a compiler note", async () => {
		const w = await mountPanel({
			attempts: [attempt({ reason: "  Pure data fetch  " })],
		});
		const notes = w.get('[data-testid="compiled-panel-notes"]');
		expect(notes.findAll("p").map((p) => p.text())).toEqual([
			"Compiler notes",
			"Pure data fetch",
		]);
	});

	it("shows the newest attempt's reason as a note when there is no script", async () => {
		const w = await mountPanel({
			task: task(),
			attempts: [attempt({ status: "failed", reason: "syntax error" })],
		});
		expect(byId(w, "compiled-panel-notes").text()).toContain("syntax error");
	});

	it("omits the notes when no attempt gives a reason", async () => {
		const w = await mountPanel({ attempts: [attempt({ reason: "   " })] });
		expect(byId(w, "compiled-panel-notes").exists()).toBe(false);
	});

	it("lists at most five compile attempts with their status and age", async () => {
		const attempts = Array.from({ length: 6 }, (_, i) =>
			attempt({
				id: `a${i}`,
				status: i === 0 ? "succeeded" : "failed",
				created_at: new Date(NOW - (i + 1) * 60_000).toISOString(),
				reason: i === 1 ? "bad output" : undefined,
			}),
		);
		const w = await mountPanel({ attempts });
		const items = w.findAll('[data-testid="compiled-panel-attempt"]');
		expect(items).toHaveLength(5);
		expect(items[0].attributes("data-status")).toBe("succeeded");
		expect(items[0].text()).toContain("1m ago");
		expect(items[0].attributes("title")).toBe("");
		expect(items[1].attributes("title")).toBe("bad output");
		expect(items[1].text()).toContain("bad output");
	});

	it("omits the attempts list when there are none", async () => {
		const w = await mountPanel();
		expect(byId(w, "compiled-panel-attempts").exists()).toBe(false);
	});

	it("shows an error", async () => {
		const w = await mountPanel({ error: "Recompile failed" });
		expect(w.get('[role="alert"]').text()).toBe("Recompile failed");
	});

	it("emits recompile and disable from its actions", async () => {
		const w = await mountPanel();
		await byId(w, "compiled-panel-recompile").trigger("click");
		await byId(w, "compiled-panel-disable").trigger("click");
		expect(w.emitted("recompile")).toHaveLength(1);
		expect(w.emitted("disable")).toHaveLength(1);
		expect(byId(w, "compiled-panel-recompile").attributes("title")).toBe(
			"Discard the compiled script and compile a fresh one",
		);
	});

	it("explains that recompiling uses the saved prompt while it is edited", async () => {
		const w = await mountPanel({ editedPrompt: "Edited prompt" });
		expect(byId(w, "compiled-panel-recompile").attributes("title")).toBe(
			"Compiles the saved prompt; save to compile your edits",
		);
	});

	it("disables its actions while busy and spins while recompiling", async () => {
		const w = await mountPanel({ busy: true, recompiling: true });
		const btn = byId(w, "compiled-panel-recompile");
		expect(btn.attributes("disabled")).toBeDefined();
		expect(
			byId(w, "compiled-panel-disable").attributes("disabled"),
		).toBeDefined();
		expect(btn.find("svg").classes()).toContain("animate-spin");
	});

	it("hides disable precompile and the failed-run link when not applicable", async () => {
		const w = await mountPanel({ task: compiledTask({ precompile: false }) });
		expect(byId(w, "compiled-panel-disable").exists()).toBe(false);
		expect(byId(w, "compiled-panel-last-failed").exists()).toBe(false);
		expect(
			byId(w, "compiled-panel-recompile").find("svg").classes(),
		).not.toContain("animate-spin");
	});

	it("copies the script and resets the label after a moment", async () => {
		const writeText = vi.fn().mockResolvedValue(undefined);
		vi.stubGlobal("navigator", { clipboard: { writeText } });
		const w = await mountPanel();
		const btn = w.get('[data-testid="compiled-panel-copy"]');
		expect(btn.text()).toBe("Copy");
		await btn.trigger("click");
		await flushPromises();
		expect(writeText).toHaveBeenCalledWith(SCRIPT);
		expect(btn.text()).toBe("Copied");
		vi.advanceTimersByTime(1500);
		await flushPromises();
		expect(btn.text()).toBe("Copy");
	});

	it("keeps the copy label when clipboard access is denied", async () => {
		const writeText = vi.fn().mockRejectedValue(new Error("denied"));
		vi.stubGlobal("navigator", { clipboard: { writeText } });
		const w = await mountPanel();
		const btn = w.get('[data-testid="compiled-panel-copy"]');
		await btn.trigger("click");
		await flushPromises();
		expect(writeText).toHaveBeenCalled();
		expect(btn.text()).toBe("Copy");
	});
});
