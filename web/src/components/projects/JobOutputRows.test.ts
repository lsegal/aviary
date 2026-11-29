// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import type { JobEvent } from "../../lib/projects";
import JobOutputRows from "./JobOutputRows.vue";

const T = "2026-11-29T22:00:00Z";
const LONG =
	"Got it: I'll drop sharding from the plan and keep the suite in one job, since the split only saved a minute and doubled the setup.";

// Prose wraps on a card; tool calls and commands stay on one line (#1823).
describe("JobOutputRows wrap rules", () => {
	const events: JobEvent[] = [
		{ kind: "system", time: T, text: LONG },
		{
			kind: "plan",
			time: T,
			items: [
				{ text: "Run the whole suite in one job", status: "in_progress" },
			],
		},
		{
			kind: "command",
			time: T,
			callID: "",
			command: "git push origin fix/issue-1823-compact-card-output",
			output: "",
			exitCode: 0,
			running: false,
			failed: false,
		},
		{
			kind: "tool_call",
			time: T,
			callID: "c1",
			name: "Read",
			input: { file_path: "web/src/components/projects/ScheduledCard.vue" },
		},
		{
			kind: "comment_relay",
			time: T,
			author: "lsegal",
			body: LONG,
			url: "",
			source: "",
		},
	];
	const wrapper = mount(JobOutputRows, { props: { events } });

	it("wraps status and plan notes instead of truncating them", () => {
		const notes = wrapper.findAll('[data-row="note"]');
		expect(notes).toHaveLength(2);
		for (const note of notes) {
			expect(note.classes()).not.toContain("truncate");
			expect(note.classes()).toContain("whitespace-pre-line");
		}
		expect(notes[0].text()).toBe(LONG);
	});

	it("keeps tool calls and commands on one truncated monospace line", () => {
		const tools = wrapper
			.findAll('[data-row="tool"]')
			.filter((r) => !r.text().includes("relayed"));
		expect(tools).toHaveLength(2);
		for (const row of tools) {
			const text = row.get('[data-testid="tool-text"]');
			expect(text.classes()).toContain("truncate");
			expect(text.classes()).toContain("font-mono");
		}
	});

	it("wraps a relayed comment, clamped to a few lines", () => {
		const relay = wrapper
			.findAll('[data-row="tool"]')
			.find((r) => r.text().includes("relayed"));
		const text = relay?.get('[data-testid="tool-text"]');
		expect(text?.classes()).toContain("line-clamp-3");
		expect(text?.classes()).not.toContain("truncate");
		expect(text?.text()).toBe(`lsegal: ${LONG}`);
	});
});
