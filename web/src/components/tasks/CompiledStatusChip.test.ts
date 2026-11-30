// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter } from "vue-router";
import type { TaskCompileAttempt } from "../../lib/compiledStatus";
import type { AgentTask } from "../../stores/settings";
import CompiledStatusChip from "./CompiledStatusChip.vue";

// #1882: the compiled status chip shows where a precompiling task's script
// stands, as a link, a button, or plain text.

const NOW = Date.parse("2026-11-29T12:00:00Z");
const COMPILED_AT = "2026-11-29T10:00:00Z";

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
	task({
		compiled: "print('hi')",
		compiled_key: "abcdef1234567",
		...overrides,
	});

const succeeded: TaskCompileAttempt = {
	id: "a1",
	status: "succeeded",
	created_at: COMPILED_AT,
	prompt: "Do the thing",
	script: "print('hi')",
};

function mountChip(
	props: InstanceType<typeof CompiledStatusChip>["$props"],
	plugins: unknown[] = [],
) {
	const w = mount(CompiledStatusChip, {
		props,
		global: { plugins: plugins as never[] },
	});
	wrappers.push(w);
	return w;
}

const chip = (w: VueWrapper) => w.get('[data-testid="compiled-status-chip"]');

beforeEach(() => {
	vi.useFakeTimers();
	vi.setSystemTime(NOW);
});

afterEach(() => {
	for (const w of wrappers.splice(0)) w.unmount();
	vi.useRealTimers();
});

describe("CompiledStatusChip", () => {
	it("renders nothing for a task that does not precompile", () => {
		const w = mountChip({ task: task({ precompile: false }) });
		expect(w.find('[data-testid="compiled-status-chip"]').exists()).toBe(false);
		expect(w.html()).not.toContain("Compil");
	});

	it("renders nothing for a script task", () => {
		const w = mountChip({ task: task({ type: "script" } as never) });
		expect(w.find('[data-testid="compiled-status-chip"]').exists()).toBe(false);
	});

	it.each([
		{
			name: "compiled",
			props: { task: compiledTask() },
			state: "compiled",
			label: "Compiled",
			tone: "bg-green-50",
		},
		{
			name: "stale through editedPrompt",
			props: { task: compiledTask(), editedPrompt: "Do another thing" },
			state: "stale",
			label: "Compiled (stale: prompt changed)",
			tone: "bg-amber-50",
		},
		{
			name: "not compiled",
			props: { task: task({ compiled_key: "abcdef1" }) },
			state: "not-compiled",
			label: "Not compiled",
			tone: "bg-gray-100",
		},
		{
			name: "compile failed",
			props: {
				task: task(),
				attempts: [
					{
						id: "f",
						status: "failed",
						created_at: COMPILED_AT,
						reason: "too vague",
					},
				],
			},
			state: "failed",
			label: "Compile failed",
			tone: "bg-red-50",
		},
		{
			name: "script failing back to the model",
			props: { task: compiledTask({ script_failures: 2 }) },
			state: "failing",
			label: "Script failing",
			tone: "bg-red-50",
		},
		{
			name: "compiling",
			props: { task: task() },
			state: "compiling",
			label: "Compiling…",
			tone: "bg-gray-100",
		},
	])("shows the $name state", ({ props, state, label, tone }) => {
		const el = chip(mountChip(props));
		expect(el.element.tagName).toBe("SPAN");
		expect(el.attributes("data-state")).toBe(state);
		expect(el.text()).toBe(label);
		expect(el.classes()).toContain(tone);
		expect(el.classes()).not.toContain("hover:underline");
		expect(el.attributes("aria-label")).toBeUndefined();
	});

	it("uses the failed attempt's reason as its title", () => {
		const el = chip(
			mountChip({
				task: task(),
				attempts: [
					{
						id: "f",
						status: "failed",
						created_at: COMPILED_AT,
						reason: "too vague",
					},
				],
			}),
		);
		expect(el.attributes("title")).toBe("too vague");
	});

	it("adds the version and compile age with detail", () => {
		const el = chip(
			mountChip({
				task: compiledTask(),
				attempts: [succeeded],
				detail: true,
			}),
		);
		expect(el.text()).toBe("Compiled · vabcdef1 · 2h ago");
		expect(el.attributes("title")).toBe(
			`Runs execute the compiled script with no model calls, and fall back to the model if it fails. Compiled ${new Date(COMPILED_AT).toLocaleString()}.`,
		);
	});

	it("omits the version and age when they are unknown", () => {
		const el = chip(
			mountChip({
				task: compiledTask({ compiled_key: "" }),
				detail: true,
			}),
		);
		expect(el.text()).toBe("Compiled");
		expect(el.attributes("title")).toBe(
			"Runs execute the compiled script with no model calls, and fall back to the model if it fails.",
		);
	});

	it("shows only the label with detail when nothing is compiled", () => {
		const el = chip(
			mountChip({
				task: task({ compiled_key: "abcdef1" }),
				attempts: [succeeded],
				detail: true,
			}),
		);
		expect(el.text()).toBe("Not compiled");
		expect(el.attributes("title")).not.toContain("Compiled ");
	});

	it("is a button that emits open when clickable", async () => {
		const w = mountChip({ task: compiledTask(), clickable: true });
		const el = chip(w);
		expect(el.element.tagName).toBe("BUTTON");
		expect(el.attributes("type")).toBe("button");
		expect(el.attributes("aria-label")).toBe("Compiled: show compile attempts");
		expect(el.classes()).toContain("hover:underline");
		await el.trigger("click");
		expect(w.emitted("open")).toHaveLength(1);
	});

	it("does not emit open from a plain chip", async () => {
		const w = mountChip({ task: compiledTask() });
		await chip(w).trigger("click");
		expect(w.emitted("open")).toBeUndefined();
	});

	it("links to its compile attempts when to is set", async () => {
		const router = createRouter({
			history: createMemoryHistory(),
			routes: [
				{ path: "/", component: { template: "<div />" } },
				{ path: "/tasks/t/compiles", component: { template: "<div />" } },
			],
		});
		await router.push("/");
		await router.isReady();
		const w = mountChip(
			{ task: compiledTask(), to: "/tasks/t/compiles", clickable: true },
			[router],
		);
		const el = chip(w);
		expect(el.element.tagName).toBe("A");
		expect(el.attributes("href")).toBe("/tasks/t/compiles");
		expect(el.attributes("type")).toBeUndefined();
		expect(el.attributes("aria-label")).toBe("Compiled: show compile attempts");
		expect(el.classes()).toContain("hover:underline");
		await el.trigger("click");
		expect(w.emitted("open")).toBeUndefined();
	});
});
