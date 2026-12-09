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

describe("JobOutputRows row content", () => {
	it("renders agent messages as markdown and drops blank ones", () => {
		const wrapper = mount(JobOutputRows, {
			props: {
				events: [
					{ kind: "message", time: T, text: "Fixed the **parser**." },
					{ kind: "message", time: T, text: "   \n" },
				],
			},
		});
		const messages = wrapper.findAll('[data-row="message"]');
		expect(messages).toHaveLength(1);
		expect(messages[0].find("strong").text()).toBe("parser");
		wrapper.unmount();
	});

	it("shows a file change as an edit row with its line counts", () => {
		const wrapper = mount(JobOutputRows, {
			props: {
				events: [
					{
						kind: "file_change",
						time: T,
						path: "web/src/app.ts",
						diff: "@@ -1,2 +1,3 @@\n context\n-old line\n+new line\n+another line",
					},
				],
			},
		});
		const row = wrapper.get('[data-row="tool"]');
		expect(row.attributes("data-status")).toBe("ok");
		expect(row.get('[data-testid="tool-text"]').text()).toBe(
			"edit web/src/app.ts",
		);
		expect(row.get('[data-testid="tool-status"]').text()).toBe("✓ +2 −1");
		wrapper.unmount();
	});

	it("leaves reasoning and token usage out of the card", () => {
		const wrapper = mount(JobOutputRows, {
			props: {
				events: [
					{ kind: "reasoning", time: T, text: "Thinking it over" },
					{
						kind: "usage",
						time: T,
						inputTokens: 10,
						outputTokens: 5,
						cost: 0.01,
					},
				],
			},
		});
		expect(wrapper.findAll("li")).toHaveLength(0);
		expect(wrapper.text()).not.toContain("Thinking it over");
		wrapper.unmount();
	});

	it("marks running, failed and relayed-output rows", () => {
		const wrapper = mount(JobOutputRows, {
			props: {
				events: [
					{
						kind: "tool_call",
						time: T,
						callID: "c1",
						name: "Bash",
						input: { command: "ls" },
					},
					{
						kind: "tool_call",
						time: T,
						callID: "c2",
						name: "Bash",
						input: { command: "false" },
						result: { output: "boom", error: true, images: [] },
					},
					{
						kind: "command",
						time: T,
						callID: "",
						command: "make test",
						output: "",
						exitCode: 2,
						running: false,
						failed: true,
					},
					{
						kind: "comment_relay",
						time: T,
						author: "",
						body: "all green",
						url: "",
						source: "ci",
					},
				],
			},
		});
		const rows = wrapper.findAll('[data-row="tool"]');
		expect(rows.map((r) => r.attributes("data-status"))).toEqual([
			"running",
			"error",
			"error",
			"ok",
		]);
		expect(rows[0].attributes("data-call-id")).toBe("c1");
		expect(rows[0].get('[data-testid="tool-status"]').text()).toBe("running");
		const failed = rows[1].get('[data-testid="tool-status"]');
		expect(failed.text()).toBe("✕ error");
		expect(failed.attributes("title")).toBe("boom");
		expect(rows[2].get('[data-testid="tool-status"]').text()).toBe("✕ exit 2");
		expect(rows[3].get('[data-testid="tool-text"]').text()).toBe(
			"output from ci: all green",
		);
		wrapper.unmount();
	});
});

// Aviary's own MCP tools drop their prefix and get their own icon and
// success color; other tools and commands keep theirs (#2637).
describe("JobOutputRows Aviary MCP tool calls", () => {
	const ok = { output: "{}", error: false, images: [] };
	const wrapper = mount(JobOutputRows, {
		props: {
			events: [
				{
					kind: "tool_call",
					time: T,
					callID: "a1",
					name: "mcp__aviary__project_pr_checks",
					input: { number: 141 },
					result: ok,
				},
				{
					kind: "tool_call",
					time: T,
					callID: "a2",
					name: "mcp__aviary__project_pr_read",
					input: { number: 141 },
					result: { output: "denied", error: true, images: [] },
				},
				{
					kind: "tool_call",
					time: T,
					callID: "o1",
					name: "mcp__github__get_issue",
					input: { number: 1 },
					result: ok,
				},
				{
					kind: "command",
					time: T,
					callID: "",
					command: "git status",
					output: "",
					exitCode: 0,
					running: false,
					failed: false,
				},
			],
		},
	});
	const rows = wrapper.findAll('[data-row="tool"]');

	it("shows a successful Aviary call by its bare name with a violet badge", () => {
		const text = rows[0].get('[data-testid="tool-text"]');
		expect(text.text()).toBe('project_pr_checks {"number":141}');
		expect(text.attributes("title")).toBe(
			'mcp__aviary__project_pr_checks {"number":141}',
		);
		expect(rows[0].get("svg").classes().includes("text-violet-300")).toBe(true);
		// A different icon from the generic tool and terminal icons.
		const icon = rows[0].get("svg").html();
		expect(icon).not.toBe(rows[2].get("svg").html());
		expect(icon).not.toBe(rows[3].get("svg").html());
		const badge = rows[0].get('[data-testid="tool-status"]');
		expect(badge.text()).toBe("✓ ok");
		expect(badge.classes()).toContain("text-violet-300");
		expect(badge.classes()).not.toContain("text-green-300");
	});

	it("keeps the error badge on a failed Aviary call", () => {
		expect(rows[1].get('[data-testid="tool-text"]').text()).toBe(
			'project_pr_read {"number":141}',
		);
		const badge = rows[1].get('[data-testid="tool-status"]');
		expect(badge.text()).toBe("✕ error");
		expect(badge.classes()).toContain("text-red-300");
	});

	it("leaves other MCP tools and commands as they were", () => {
		for (const [i, text] of [
			[2, 'mcp__github__get_issue {"number":1}'],
			[3, "git status"],
		] as const) {
			const t = rows[i].get('[data-testid="tool-text"]');
			expect(t.text()).toBe(text);
			expect(t.attributes("title")).toBe(text);
			expect(rows[i].get("svg").classes().includes("text-violet-300")).toBe(
				false,
			);
			const badge = rows[i].get('[data-testid="tool-status"]');
			expect(badge.classes()).toContain("text-green-300");
		}
	});
});
