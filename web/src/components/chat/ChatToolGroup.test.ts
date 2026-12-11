// @vitest-environment happy-dom
// #2720: consecutive calls to one tool show as one pill with a count.

import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import type { ToolCallEntry } from "../../lib/toolCallGroups";
import ChatToolGroup from "./ChatToolGroup.vue";

function call(key: string, extra: Partial<ToolCallEntry> = {}): ToolCallEntry {
	return {
		key,
		name: "mcp__aviary__project_github_read",
		args: { path: key },
		result: `result ${key}`,
		pending: false,
		...extra,
	};
}

function render(calls: ToolCallEntry[]) {
	return mount(ChatToolGroup, { props: { calls } });
}

describe("ChatToolGroup", () => {
	it("renders a lone call as its own pill", () => {
		const w = render([call("1", { anchor: "message-1", pending: true })]);
		expect(w.find('[data-testid="chat-tool-group"]').exists()).toBe(false);
		const row = w.get('[data-testid="chat-tool-call"]');
		expect(row.attributes("id")).toBe("message-1");
		expect(row.attributes("data-pending")).toBe("true");
		expect(w.findAllComponents({ name: "ChatToolCall" })).toHaveLength(1);
	});

	it("shows a succeeded group with its count and lists each call", async () => {
		const w = render([call("1"), call("2"), call("3"), call("4"), call("5")]);
		const group = w.get('[data-testid="chat-tool-group"]');
		expect(group.attributes("data-state")).toBe("succeeded");
		expect(w.get('[data-testid="chat-tool-group-name"]').text()).toBe(
			"project_github_read",
		);
		expect(w.get('[data-testid="chat-tool-group-count"]').text()).toBe("×5");
		expect(w.find('[data-testid="chat-tool-group-detail"]').exists()).toBe(
			false,
		);
		const summary = w.get('[data-testid="chat-tool-group-summary"]');
		expect(summary.find('[data-testid="tool-call-check"]').exists()).toBe(true);

		const calls = w.findAllComponents({ name: "ChatToolCall" });
		expect(calls).toHaveLength(5);
		expect(calls[1].props("args")).toEqual({ path: "2" });
		expect(calls[1].props("result")).toBe("result 2");

		(group.element as HTMLDetailsElement).open = true;
		await group.trigger("toggle");
		expect(summary.find("svg:last-of-type").classes()).toContain("rotate-180");
	});

	it("shows a failed group's failure count and error styling", () => {
		const w = render([
			call("1"),
			call("2", { error: "boom" }),
			call("3", { error: "bang" }),
		]);
		const group = w.get('[data-testid="chat-tool-group"]');
		expect(group.attributes("data-state")).toBe("failed");
		expect(w.get('[data-testid="chat-tool-group-detail"]').text()).toBe(
			"· 2 failed",
		);
		const summary = w.get('[data-testid="chat-tool-group-summary"]');
		expect(summary.classes()).toContain("text-red-600");
		expect(summary.find('[data-testid="tool-call-warning"]').exists()).toBe(
			true,
		);
		const calls = w.findAllComponents({ name: "ChatToolCall" });
		expect(calls[2].props("error")).toBe("bang");
	});

	it("shows a running group while any call runs, even beside a failure", () => {
		const w = render([
			call("1", { error: "boom" }),
			call("2", { pending: true }),
		]);
		expect(
			w.get('[data-testid="chat-tool-group"]').attributes("data-state"),
		).toBe("running");
		expect(w.get('[data-testid="chat-tool-group-detail"]').text()).toBe(
			"· running",
		);
		const summary = w.get('[data-testid="chat-tool-group-summary"]');
		const spinner = summary.get('[data-testid="tool-call-spinner"]');
		expect(spinner.classes()).toContain("motion-reduce:animate-none");
		expect(
			w.findAll('[data-testid="chat-tool-call"]')[1].attributes("data-pending"),
		).toBe("true");
	});
});
