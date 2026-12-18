// @vitest-environment happy-dom
// #2720: the compact display puts a turn's tool calls behind one disclosure.

import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { ToolCallEntry } from "../../lib/toolCallGroups";
import ChatToolTurn from "./ChatToolTurn.vue";

type Props = InstanceType<typeof ChatToolTurn>["$props"];

let wrapper: VueWrapper | null = null;

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.useRealTimers();
});

function call(
	key: string,
	name: string,
	extra: Partial<ToolCallEntry> = {},
): ToolCallEntry {
	return { key, name, pending: false, ...extra };
}

function render(props: Props) {
	wrapper = mount(ChatToolTurn, { props });
	return wrapper;
}

const label = (w: VueWrapper) =>
	w.get('[data-testid="chat-tool-turn-label"]').text();

describe("ChatToolTurn", () => {
	it("names the running tool and counts up while the turn runs", async () => {
		vi.useFakeTimers();
		const start = new Date("2026-12-11T10:00:00Z").getTime();
		vi.setSystemTime(start + 14_000);
		const w = render({
			calls: [
				call("1", "Read"),
				call("2", "mcp__aviary__project_github_read", { pending: true }),
			],
			running: true,
			startedAt: start,
		});
		const turn = w.get('[data-testid="chat-tool-turn"]');
		expect(turn.attributes("data-state")).toBe("running");
		expect(label(w)).toBe("Reading GitHub…");
		expect(w.get('[data-testid="chat-tool-turn-timer"]').text()).toBe("· 0:14");
		// The status text pulses, except under reduced motion.
		expect(w.get('[data-testid="chat-tool-turn-label"]').classes()).toEqual(
			expect.arrayContaining(["animate-pulse", "motion-reduce:animate-none"]),
		);
		expect(w.get('[data-testid="tool-call-spinner"]').classes()).toContain(
			"motion-reduce:animate-none",
		);

		vi.advanceTimersByTime(3000);
		await w.vm.$nextTick();
		expect(w.get('[data-testid="chat-tool-turn-timer"]').text()).toBe("· 0:17");

		// Between tools, the turn is thinking.
		await w.setProps({
			calls: [call("1", "Read"), call("2", "mcp__aviary__project_github_read")],
		});
		expect(label(w)).toBe("Thinking…");
	});

	it("settles to a summary once the turn finishes", async () => {
		const start = Date.parse("2026-12-11T10:00:00Z");
		const calls = [
			call("1", "Read"),
			call("2", "Read"),
			call("3", "Bash"),
			call("4", "Read"),
		];
		const w = render({
			calls,
			running: false,
			startedAt: start,
			finishedAt: start + 42_000,
		});
		const turn = w.get('[data-testid="chat-tool-turn"]');
		expect(turn.attributes("data-state")).toBe("succeeded");
		expect(label(w)).toBe("Thought for 42s · 4 tool calls");
		expect(w.find('[data-testid="chat-tool-turn-timer"]').exists()).toBe(false);
		expect(w.find('[data-testid="chat-tool-turn-failed"]').exists()).toBe(
			false,
		);
		expect(turn.attributes("open")).toBeUndefined();

		// Expanded, it lists the calls grouped by consecutive tool.
		const groups = w.findAllComponents({ name: "ChatToolGroup" });
		expect(groups.map((g) => g.props("calls").length)).toEqual([2, 1, 1]);
		expect(w.findAllComponents({ name: "ChatToolCall" })).toHaveLength(4);
	});

	it("keeps failures visible when collapsed", () => {
		const w = render({
			calls: [call("1", "Read"), call("2", "Bash", { error: "exit 1" })],
			running: false,
		});
		const turn = w.get('[data-testid="chat-tool-turn"]');
		expect(turn.attributes("data-state")).toBe("failed");
		expect(label(w)).toBe("2 tool calls");
		expect(w.get('[data-testid="chat-tool-turn-failed"]').text()).toBe(
			"· 1 failed",
		);
		expect(w.get('[data-testid="chat-tool-turn-summary"]').classes()).toContain(
			"text-red-600",
		);
		expect(w.find('[data-testid="tool-call-warning"]').exists()).toBe(true);
	});

	it("marks a failure while the turn still runs, and says one tool call", () => {
		const w = render({
			calls: [call("1", "Bash", { error: "exit 1" })],
			running: true,
		});
		expect(w.get('[data-testid="chat-tool-turn-failed"]').text()).toBe(
			"· 1 failed",
		);
		expect(w.find('[data-testid="chat-tool-turn-timer"]').exists()).toBe(false);
		wrapper?.setProps({ running: false });
	});

	it("flips the chevron as the disclosure opens and closes", async () => {
		const w = render({ calls: [call("1", "Read")], running: false });
		const details = w.get('[data-testid="chat-tool-turn"]');
		const chevron = () => w.getComponent({ name: "ToolChevron" });
		expect(chevron().props("open")).toBe(false);

		(details.element as HTMLDetailsElement).open = true;
		await details.trigger("toggle");
		expect(chevron().props("open")).toBe(true);
		expect(chevron().classes()).toContain("rotate-180");

		(details.element as HTMLDetailsElement).open = false;
		await details.trigger("toggle");
		expect(chevron().props("open")).toBe(false);
		expect(chevron().classes()).not.toContain("rotate-180");
	});

	it("summarizes a single call without a known duration", () => {
		const w = render({ calls: [call("1", "Read")], running: false });
		expect(label(w)).toBe("1 tool call");
	});
});
