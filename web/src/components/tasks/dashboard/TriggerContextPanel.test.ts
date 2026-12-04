// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import type { TriggerContext, TriggerMessage } from "../../../stores/jobs";
import TriggerContextPanel from "./TriggerContextPanel.vue";

const TS = "2026-11-30T15:04:05Z";

function msg(overrides: Partial<TriggerMessage> = {}): TriggerMessage {
	return { sender: "Ada", text: "hello", timestamp: TS, ...overrides };
}

function ctx(overrides: Partial<TriggerContext> = {}): TriggerContext {
	return {
		channel_type: "slack",
		configured_id: "slack-1",
		channel: "#general",
		entry: "Thread",
		recorded_at: TS,
		message: msg({ text: "deploy please" }),
		...overrides,
	};
}

function mountPanel(context: TriggerContext) {
	return mount(TriggerContextPanel, { props: { context } });
}

describe("TriggerContextPanel", () => {
	it("shows the channel, entry and received time in the header", () => {
		const w = mountPanel(ctx());
		expect(w.get('[data-testid="trigger-context-where"]').text()).toBe(
			"#general · Thread",
		);
		expect(w.get("header").text()).toContain(
			`received ${new Date(TS).toLocaleString()}`,
		);
	});

	it("omits the entry separator when the entry is empty", () => {
		const w = mountPanel(ctx({ entry: "" }));
		expect(w.get('[data-testid="trigger-context-where"]').text()).toBe(
			"#general",
		);
	});

	it("shows an unparseable received timestamp verbatim", () => {
		const w = mountPanel(ctx({ message: msg({ timestamp: "not-a-date" }) }));
		expect(w.get("header").text()).toContain("received not-a-date");
	});

	it("renders the trigger message with its time, sender and text", () => {
		const w = mountPanel(ctx());
		const line = w.get('[data-testid="trigger-context-message"]').text();
		expect(line).toContain(new Date(TS).toLocaleTimeString());
		expect(line).toContain("Ada: ");
		expect(line).toContain("deploy please");
		expect(
			w.findAll('[data-testid="trigger-context-attachment"]'),
		).toHaveLength(0);
		expect(w.findAll('[data-testid="trigger-context-before"]')).toHaveLength(0);
		expect(w.findAll('[data-testid="trigger-context-after"]')).toHaveLength(0);
	});

	it("labels agent messages as Agent and nameless senders as Unknown sender", () => {
		const w = mountPanel(
			ctx({
				message: msg({ sender: "Bot Name", from_agent: true, text: "on it" }),
				before: [msg({ sender: "", text: "anyone?" })],
				after: [msg({ sender: undefined, text: "thanks" })],
			}),
		);
		expect(w.get('[data-testid="trigger-context-message"]').text()).toContain(
			"Agent: on it",
		);
		expect(
			w.get('[data-testid="trigger-context-message"]').text(),
		).not.toContain("Bot Name");
		expect(w.get('[data-testid="trigger-context-before"]').text()).toContain(
			"Unknown sender: anyone?",
		);
		expect(w.get('[data-testid="trigger-context-after"]').text()).toContain(
			"Unknown sender: thanks",
		);
	});

	it("lists messages before and after the trigger in order", () => {
		const w = mountPanel(
			ctx({
				before: [
					msg({ sender: "Bo", text: "first" }),
					msg({ sender: "Cy", text: "second" }),
				],
				after: [msg({ sender: "Di", text: "later" })],
			}),
		);
		const before = w.findAll('[data-testid="trigger-context-before"]');
		expect(before.map((li) => li.text())).toEqual([
			expect.stringContaining("Bo: first"),
			expect.stringContaining("Cy: second"),
		]);
		const after = w.findAll('[data-testid="trigger-context-after"]');
		expect(after).toHaveLength(1);
		expect(after[0].text()).toContain("Di: later");

		const items = w
			.findAll("ol > li")
			.map((li) => li.attributes("data-testid"));
		expect(items).toEqual([
			"trigger-context-before",
			"trigger-context-before",
			"trigger-context-message",
			"trigger-context-after",
		]);
	});

	it("lists the trigger message's attachments", () => {
		const w = mountPanel(
			ctx({ message: msg({ attachments: ["report.pdf", "log.txt"] }) }),
		);
		const atts = w.findAll('[data-testid="trigger-context-attachment"]');
		expect(atts.map((a) => a.text())).toEqual(["📎 report.pdf", "📎 log.txt"]);
	});
});
