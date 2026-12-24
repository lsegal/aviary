// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, type PropType } from "vue";
import type { WorkflowStatus } from "../../composables/useWorkflowStatus";
import type { TaskCompileAttempt } from "../../lib/compiledStatus";
import type { AgentTask } from "../../stores/settings";
import WorkflowStrip from "./WorkflowStrip.vue";

const callTool = vi.fn(async (_name: string, _args: unknown) => "[]");
vi.mock("../../composables/useMCP", () => ({
	useMCP: () => ({ callTool }),
}));

// Each card renders as an element naming its workflow, so the tests read the
// strip's order, filtering and compact mode from the DOM.
const WorkflowCardStub = defineComponent({
	name: "WorkflowCard",
	props: {
		agent: { type: String, required: true },
		workflow: { type: Object as PropType<AgentTask>, required: true },
		status: { type: Object as PropType<WorkflowStatus>, required: true },
		compact: { type: Boolean, default: false },
		attempts: { type: Array as PropType<TaskCompileAttempt[]> },
	},
	setup(props) {
		return () =>
			h(
				"div",
				{
					"data-testid": "workflow-card",
					"data-agent": props.agent,
					"data-compact": String(props.compact),
					"data-activity": props.status.activity,
					"data-attempts": props.attempts?.map((a) => a.status).join(","),
				},
				props.workflow.name,
			);
	},
});

const COLLAPSED_KEY = "aviary.channel.workflows.collapsed";
const HIDE_PAUSED_KEY = "aviary.channel.workflows.hidePaused";

let wrapper: VueWrapper | undefined;

function mountStrip(
	workflows: AgentTask[],
	statusOf = vi.fn(
		(_name: string) => ({ activity: "idle" }) as unknown as WorkflowStatus,
	),
) {
	wrapper = mount(WorkflowStrip, {
		props: { agent: "bot", workflows, statusOf },
		global: { stubs: { WorkflowCard: WorkflowCardStub } },
	});
	return { wrapper, statusOf };
}

const cardNames = (w: VueWrapper) =>
	w.findAll('[data-testid="workflow-card"]').map((c) => c.text());

const sample: AgentTask[] = [
	{ name: "zeta" },
	{ name: "beta", enabled: false },
	{ name: "alpha", enabled: true },
	{ name: "gamma", enabled: false },
];

beforeEach(() => {
	localStorage.clear();
	callTool.mockClear();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

describe("WorkflowStrip", () => {
	it("renders nothing when the channel has no workflows", () => {
		const { wrapper } = mountStrip([]);
		expect(wrapper.find('[data-testid="workflow-strip"]').exists()).toBe(false);
	});

	it("lists active workflows first, then paused ones, each alphabetically", () => {
		const { wrapper, statusOf } = mountStrip(sample);
		const strip = wrapper.get('[data-testid="workflow-strip"]');
		expect(strip.attributes("aria-label")).toBe("Workflows");
		expect(strip.attributes("data-collapsed")).toBe("false");
		expect(cardNames(wrapper)).toEqual(["alpha", "zeta", "beta", "gamma"]);
		expect(statusOf).toHaveBeenCalledWith("alpha");
		expect(statusOf).toHaveBeenCalledWith("gamma");
		const card = wrapper.get('[data-testid="workflow-card"]');
		expect(card.attributes("data-agent")).toBe("bot");
		expect(card.attributes("data-activity")).toBe("idle");
		expect(card.attributes("data-compact")).toBe("false");
	});

	it("counts active workflows in the toggle label", () => {
		const { wrapper } = mountStrip(sample);
		expect(
			wrapper.get('[data-testid="workflow-strip-toggle"]').text(),
		).toContain("(2 active)");
	});

	it("offers Hide paused only when some workflow is paused", () => {
		const { wrapper } = mountStrip([
			{ name: "a" },
			{ name: "b", enabled: true },
		]);
		expect(
			wrapper.find('[data-testid="workflow-strip-hide-paused"]').exists(),
		).toBe(false);
		expect(
			wrapper.get('[data-testid="workflow-strip-toggle"]').text(),
		).toContain("(2 active)");
	});

	it("hides paused workflows and remembers the choice", async () => {
		const { wrapper } = mountStrip(sample);
		const box = wrapper.get<HTMLInputElement>(
			'[data-testid="workflow-strip-hide-paused"]',
		);
		expect(box.element.checked).toBe(false);

		await box.setValue(true);
		expect(cardNames(wrapper)).toEqual(["alpha", "zeta"]);
		expect(localStorage.getItem(HIDE_PAUSED_KEY)).toBe("1");

		await box.setValue(false);
		expect(cardNames(wrapper)).toEqual(["alpha", "zeta", "beta", "gamma"]);
		expect(localStorage.getItem(HIDE_PAUSED_KEY)).toBe("0");
	});

	it("collapses to compact cards and remembers the choice", async () => {
		const { wrapper } = mountStrip(sample);
		const toggle = wrapper.get('[data-testid="workflow-strip-toggle"]');
		expect(toggle.attributes("aria-expanded")).toBe("true");

		await toggle.trigger("click");
		expect(toggle.attributes("aria-expanded")).toBe("false");
		expect(
			wrapper
				.get('[data-testid="workflow-strip"]')
				.attributes("data-collapsed"),
		).toBe("true");
		expect(
			wrapper
				.findAll('[data-testid="workflow-card"]')
				.every((c) => c.attributes("data-compact") === "true"),
		).toBe(true);
		expect(localStorage.getItem(COLLAPSED_KEY)).toBe("1");

		await toggle.trigger("click");
		expect(toggle.attributes("aria-expanded")).toBe("true");
		expect(localStorage.getItem(COLLAPSED_KEY)).toBe("0");
	});

	it("restores both remembered choices on mount", () => {
		localStorage.setItem(COLLAPSED_KEY, "1");
		localStorage.setItem(HIDE_PAUSED_KEY, "1");
		const { wrapper } = mountStrip(sample);
		expect(
			wrapper
				.get('[data-testid="workflow-strip"]')
				.attributes("data-collapsed"),
		).toBe("true");
		expect(
			wrapper.get<HTMLInputElement>(
				'[data-testid="workflow-strip-hide-paused"]',
			).element.checked,
		).toBe(true);
		expect(cardNames(wrapper)).toEqual(["alpha", "zeta"]);
	});

	it("keeps working when storage is unavailable", async () => {
		const blocked = () => {
			throw new Error("blocked");
		};
		const setItem = vi.fn(blocked);
		vi.stubGlobal("localStorage", {
			getItem: vi.fn(blocked),
			setItem,
			clear: () => {},
		});
		const { wrapper } = mountStrip(sample);
		const toggle = wrapper.get('[data-testid="workflow-strip-toggle"]');
		expect(toggle.attributes("aria-expanded")).toBe("true");

		await toggle.trigger("click");
		expect(toggle.attributes("aria-expanded")).toBe("false");
		expect(setItem).toHaveBeenCalledWith(COLLAPSED_KEY, "1");
	});

	it("does not reorder the workflows prop", () => {
		const workflows = [...sample];
		mountStrip(workflows);
		expect(workflows.map((w) => w.name)).toEqual(sample.map((w) => w.name));
	});

	it("gives a compiling workflow's card its compile attempts (#3307)", async () => {
		callTool.mockResolvedValueOnce(
			JSON.stringify([
				{
					id: "c1",
					task_name: "alpha",
					status: "failed",
					prompt: "go",
					created_at: "2026-12-24T10:00:00Z",
				},
			]),
		);
		const { wrapper } = mountStrip([
			{ name: "alpha", prompt: "go", precompile: true },
			{ name: "beta" },
		]);
		for (let i = 0; i < 5; i++) await Promise.resolve();
		await nextTick();
		expect(callTool).toHaveBeenCalledWith("task_compile_query", {
			agent: "bot",
		});
		const cards = wrapper.findAll('[data-testid="workflow-card"]');
		expect(cards[0].attributes("data-attempts")).toBe("failed");
		expect(cards[1].attributes("data-attempts")).toBeUndefined();
	});
});
