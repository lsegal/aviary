// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { defineComponent } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import type { WorkflowStatus } from "../../composables/useWorkflowStatus";
import type { TaskCompileAttempt } from "../../lib/compiledStatus";
import type { AgentTask } from "../../stores/settings";
import WorkflowCard from "./WorkflowCard.vue";

// A workflow card links to its task page and shows whether it is paused,
// what it matches, its current activity and how its last run ended.

let wrapper: VueWrapper | undefined;

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

async function mountCard(
	workflow: AgentTask,
	status: WorkflowStatus = { activity: "idle" },
	extra: {
		compact?: boolean;
		wide?: boolean;
		agent?: string;
		attempts?: TaskCompileAttempt[];
	} = {},
) {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{
				path: "/:rest(.*)*",
				component: defineComponent({ render: () => null }),
			},
		],
	});
	await router.push("/");
	await router.isReady();
	wrapper = mount(WorkflowCard, {
		props: { agent: extra.agent ?? "bot", workflow, status, ...extra },
		global: { plugins: [router] },
	});
	await flushPromises();
	return { wrapper, router };
}

const card = (w: VueWrapper) => w.get('[data-testid="workflow-card"]');

describe("WorkflowCard", () => {
	it("links to the workflow's task page and names it as active when idle", async () => {
		const { wrapper } = await mountCard(
			{ name: "greet me" },
			{ activity: "idle" },
			{ agent: "my bot" },
		);
		const el = card(wrapper);
		expect(el.attributes("href")).toBe("/agents/my%20bot/tasks/greet%20me");
		expect(el.attributes("data-workflow")).toBe("greet me");
		expect(el.attributes("data-activity")).toBe("idle");
		expect(el.attributes("data-paused")).toBe("false");
		expect(el.attributes("title")).toBe("greet me: active");
		expect(el.attributes("aria-label")).toBe("greet me: active");
		expect(el.classes()).not.toContain("snake-border");
		expect(el.classes()).toContain("w-56");
		expect(wrapper.get('[data-testid="workflow-card-state"]').text()).toBe(
			"Active",
		);
		expect(wrapper.find('[data-testid="workflow-card-last"]').exists()).toBe(
			false,
		);
	});

	it("navigates to the task page when clicked", async () => {
		const { wrapper, router } = await mountCard({ name: "wf" });
		await card(wrapper).trigger("click");
		await flushPromises();
		expect(router.currentRoute.value.path).toBe("/agents/bot/tasks/wf");
	});

	it.each([
		["running", "Running"],
		["triggering", "Triggered"],
	] as const)(
		"shows %s activity with the moving border",
		async (activity, label) => {
			const { wrapper } = await mountCard({ name: "wf" }, { activity });
			const el = card(wrapper);
			expect(el.classes()).toContain("snake-border");
			expect(el.attributes("title")).toBe(`wf: ${activity}`);
			expect(el.attributes("style")).toContain("--snake");
			expect(wrapper.get('[data-testid="workflow-card-state"]').text()).toBe(
				label,
			);
		},
	);

	it("uses different border colors while triggering and running", async () => {
		const running = (await mountCard({ name: "wf" }, { activity: "running" }))
			.wrapper;
		const runningStyle = card(running).attributes("style");
		running.unmount();
		const triggering = (
			await mountCard({ name: "wf" }, { activity: "triggering" })
		).wrapper;
		expect(card(triggering).attributes("style")).not.toBe(runningStyle);
	});

	it("marks a disabled workflow as paused", async () => {
		const { wrapper } = await mountCard(
			{ name: "wf", enabled: false },
			{ activity: "running" },
		);
		const el = card(wrapper);
		expect(el.attributes("data-paused")).toBe("true");
		expect(el.attributes("title")).toBe("wf: paused");
		expect(wrapper.find('[data-testid="workflow-card-state"]').exists()).toBe(
			false,
		);
		expect(wrapper.text()).toContain("Paused");
	});

	it.each([
		[undefined, "every message"],
		["*", "every message"],
		["   ", "every message"],
		[" hello ", "matches hello"],
	])("describes match %j as %j", async (match, text) => {
		const { wrapper } = await mountCard({ name: "wf", match });
		expect(wrapper.text()).toContain(text);
	});

	it("appends the entry point to the match text", async () => {
		const { wrapper } = await mountCard({
			name: "wf",
			match: "deploy",
			entry: "main.ts",
		});
		expect(wrapper.text()).toContain("matches deploy · main.ts");
	});

	it.each([
		["succeeded", "last run ok", undefined],
		["failed", "last run failed", undefined],
		[
			"fallback",
			"last run fell back",
			"Its precompiled script failed, so the model ran it",
		],
	] as const)("shows a %s last run", async (last, text, title) => {
		const { wrapper } = await mountCard(
			{ name: "wf" },
			{ activity: "idle", last },
		);
		const el = wrapper.get('[data-testid="workflow-card-last"]');
		expect(el.attributes("data-last")).toBe(last);
		expect(el.text()).toBe(text);
		expect(el.attributes("title")).toBe(title);
	});

	it("explains why a no-reply run skipped its reply", async () => {
		const { wrapper } = await mountCard(
			{ name: "wf" },
			{ activity: "idle", last: "no_reply", lastSkipReason: "off topic" },
		);
		const el = wrapper.get('[data-testid="workflow-card-last"]');
		expect(el.text()).toBe("last run: no reply");
		expect(el.attributes("title")).toBe("Skipped reply: off topic");
	});

	it("falls back to a generic reason when a no-reply run gave none", async () => {
		const { wrapper } = await mountCard(
			{ name: "wf" },
			{ activity: "idle", last: "no_reply" },
		);
		expect(
			wrapper.get('[data-testid="workflow-card-last"]').attributes("title"),
		).toBe("Skipped reply: the run chose not to reply");
	});

	it("shows only the icon in compact mode, with a dot when paused", async () => {
		const active = (
			await mountCard({ name: "wf", match: "x" }, undefined, { compact: true })
		).wrapper;
		expect(card(active).classes()).toContain("h-10");
		expect(active.text()).toBe("");
		expect(active.find("span.bg-amber-400").exists()).toBe(false);
		active.unmount();

		const paused = (
			await mountCard({ name: "wf", enabled: false }, undefined, {
				compact: true,
			})
		).wrapper;
		expect(paused.find("span.bg-amber-400").exists()).toBe(true);
		expect(card(paused).attributes("title")).toBe("wf: paused");
	});

	it("fills its cell when wide", async () => {
		const { wrapper } = await mountCard({ name: "wf" }, undefined, {
			wide: true,
		});
		expect(card(wrapper).classes()).toContain("w-full");
	});

	it("shows a failed compile from its attempts instead of Compiling… (#3307)", async () => {
		const workflow = {
			name: "triage",
			prompt: "do it",
			precompile: true,
		} as AgentTask;
		const { wrapper: compiling } = await mountCard(workflow);
		expect(compiling.get('[data-testid="compiled-status-chip"]').text()).toBe(
			"Compiling…",
		);
		compiling.unmount();
		const { wrapper } = await mountCard(workflow, undefined, {
			attempts: [
				{
					id: "c1",
					status: "failed",
					reason: "connection refused",
					created_at: "2026-12-24T10:00:00Z",
				},
			],
		});
		const chip = wrapper.get('[data-testid="compiled-status-chip"]');
		expect(chip.attributes("data-state")).toBe("failed");
		expect(chip.text()).toBe("Compile failed");
		expect(chip.attributes("title")).toBe("connection refused");
	});
});
