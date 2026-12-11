// @vitest-environment happy-dom
import { mount, RouterLinkStub, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { useDisplayPrefs } from "../../composables/useDisplayPrefs";
import type { JobEvent } from "../../lib/projects";
import JobTimeline from "./JobTimeline.vue";

// #2431: the job transcript renders each event kind in its own row.

const T = "2026-12-05T10:00:00Z";

let wrapper: VueWrapper | null = null;

beforeEach(() => {
	setActivePinia(createPinia());
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	useDisplayPrefs().prefs.value.toolCalls = "verbose";
});

function mountTimeline(events: JobEvent[], running = false) {
	wrapper = mount(JobTimeline, {
		props: { events, running },
		global: { stubs: { RouterLink: RouterLinkStub } },
	});
	return wrapper;
}

describe("JobTimeline", () => {
	it("shows an empty state when there are no events", () => {
		const w = mountTimeline([]);
		expect(w.text()).toContain("No activity yet.");
		expect(w.findAll("[data-event]")).toHaveLength(0);
	});

	it("renders messages as markdown and reasoning as collapsed thinking", () => {
		const w = mountTimeline([
			{ kind: "message", time: T, text: "Hello **world**" },
			{ kind: "reasoning", time: T, text: "pondering" },
		]);
		expect(w.text()).not.toContain("No activity yet.");
		expect(w.get('[data-event="message"] strong').text()).toBe("world");
		const thinking = w.get('[data-event="reasoning"] details');
		expect(thinking.get("summary").text()).toBe("Thinking");
		expect(thinking.text()).toContain("pondering");
	});

	it("renders a file change with its diff stats and classed diff lines", () => {
		const diff = "--- a/x\n+++ b/x\n@@ -1,2 +1,2 @@\n-old\n+new\n same\n";
		const w = mountTimeline([
			{ kind: "file_change", time: T, path: "src/x.go", diff },
		]);
		const row = w.get('[data-event="file_change"]');
		const summary = row.get("summary");
		expect(summary.text()).toContain("edit src/x.go");
		expect(summary.get(".text-green-600").text()).toBe("+1");
		expect(summary.get(".text-red-600").text()).toBe("-1");

		const lines = row.findAll("pre > span");
		expect(lines.map((l) => l.text())).toEqual([
			"--- a/x",
			"+++ b/x",
			"@@ -1,2 +1,2 @@",
			"-old",
			"+new",
			"same",
			"",
		]);
		expect(lines[2].classes()).toContain("bg-blue-50");
		expect(lines[3].classes()).toContain("bg-red-50");
		expect(lines[4].classes()).toContain("bg-green-50");
		expect(lines[5].classes()).toContain("text-gray-600");
		// An empty line still renders a placeholder space so it keeps its height.
		expect(lines[6].element.textContent).toBe(" ");
	});

	it("marks plan items by status", () => {
		const w = mountTimeline([
			{
				kind: "plan",
				time: T,
				items: [
					{ text: "Read code", status: "completed" },
					{ text: "Write fix", status: "in_progress" },
					{ text: "Ship", status: "pending" },
				],
			},
		]);
		const items = w.findAll('[data-event="plan"] ul > li');
		expect(items.map((i) => i.text())).toEqual([
			"☑Read code",
			"▸Write fix",
			"☐Ship",
		]);
		expect(items[0].classes()).toContain("line-through");
		expect(items[1].classes()).not.toContain("line-through");
		expect(items[2].classes()).toContain("text-gray-800");
	});

	it("shows token usage with cost only when nonzero", () => {
		const w = mountTimeline([
			{
				kind: "usage",
				time: T,
				inputTokens: 1200,
				outputTokens: 34,
				cost: 0.456,
			},
			{ kind: "usage", time: T, inputTokens: 5, outputTokens: 6, cost: 0 },
		]);
		const rows = w.findAll('[data-event="usage"]');
		expect(rows[0].text()).toContain("1,200 in");
		expect(rows[0].text()).toContain("34 out");
		expect(rows[0].text()).toContain("$0.46");
		expect(rows[1].text()).not.toContain("$");
	});

	it("links a relayed run output to its run inside the app", () => {
		const w = mountTimeline([
			{
				kind: "comment_relay",
				time: T,
				author: "",
				body: "run **done**",
				url: "/tasks/abc",
				source: "nightly-task",
			},
		]);
		const relay = w.get('[data-testid="job-output-relay"]');
		expect(relay.text()).toContain("Output from nightly-task");
		const link = w.getComponent(RouterLinkStub);
		expect(link.props("to")).toBe("/tasks/abc");
		expect(link.text()).toBe("view run");
		expect(w.get('[data-event="comment_relay"] strong').text()).toBe("done");
	});

	it("omits the run link when a relayed output has no url", () => {
		const w = mountTimeline([
			{
				kind: "comment_relay",
				time: T,
				author: "",
				body: "x",
				url: "",
				source: "nightly-task",
			},
		]);
		expect(w.findComponent(RouterLinkStub).exists()).toBe(false);
	});

	it("credits a relayed GitHub comment to its author with an external link", () => {
		const w = mountTimeline([
			{
				kind: "comment_relay",
				time: T,
				author: "octocat",
				body: "please fix",
				url: "https://github.com/o/r/issues/1#c",
				source: "",
			},
			{
				kind: "comment_relay",
				time: T,
				author: "hubot",
				body: "no link",
				url: "",
				source: "",
			},
		]);
		const rows = w.findAll('[data-event="comment_relay"]');
		expect(w.find('[data-testid="job-output-relay"]').exists()).toBe(false);
		expect(rows[0].text()).toContain("octocat commented");
		const a = rows[0].get("a");
		expect(a.attributes("href")).toBe("https://github.com/o/r/issues/1#c");
		expect(a.attributes("target")).toBe("_blank");
		expect(rows[1].text()).toContain("hubot commented");
		expect(rows[1].find("a").exists()).toBe(false);
	});

	it("shows system notes with a formatted time, dropping invalid ones", () => {
		const w = mountTimeline([
			{ kind: "system", time: T, text: "Job started" },
			{ kind: "system", time: "not-a-date", text: "Bad time" },
			{ kind: "system", time: "", text: "No time" },
		]);
		const rows = w.findAll('[data-event="system"]');
		const expected = new Date(T).toLocaleTimeString([], {
			hour: "2-digit",
			minute: "2-digit",
		});
		expect(rows[0].text()).toBe(`Job started · ${expected}`);
		expect(rows[1].text()).toBe("Bad time ·");
		expect(rows[2].text()).toBe("No time");
	});

	it("delegates tool calls and commands to their row components", () => {
		const w = mountTimeline([
			{
				kind: "tool_call",
				time: T,
				callID: "1",
				name: "Read",
				input: { file_path: "a.go" },
			},
			{
				kind: "tool_call",
				time: T,
				callID: "2",
				name: "Bash",
				input: { command: "false" },
				result: { output: "", error: true, images: [] },
			},
			{
				kind: "command",
				time: T,
				callID: "3",
				command: "go test ./...",
				output: "ok",
				exitCode: 0,
				running: false,
				failed: false,
			},
		]);
		const calls = w.findAllComponents({ name: "ChatToolCall" });
		expect(calls).toHaveLength(2);
		expect(calls[0].props("pending")).toBe(true);
		expect(calls[0].props("error")).toBeUndefined();
		expect(calls[1].props("pending")).toBe(false);
		expect(calls[1].props("error")).toBe("Error");
		const cmd = w.getComponent({ name: "JobCommandRow" });
		expect(cmd.props("command")).toBe("go test ./...");
		expect(cmd.props("exitCode")).toBe(0);
	});

	// #2720: consecutive calls to one tool show as one group.
	function call(
		id: string,
		name: string,
		result?: { output: string; error: boolean },
		time = T,
	): JobEvent {
		return {
			kind: "tool_call",
			time,
			callID: id,
			name,
			input: { id },
			result: result && { ...result, images: [] },
		};
	}
	const ok = { output: "done", error: false };
	const failed = { output: "boom", error: true };

	it("groups consecutive calls to the same tool, split by other tools and text", () => {
		const w = mountTimeline([
			call("1", "Read", ok),
			call("2", "Read", ok),
			call("3", "Read", ok),
			call("4", "Bash", ok),
			{ kind: "message", time: T, text: "Looking" },
			call("5", "Bash", ok),
		]);
		const rows = w.findAll("li[data-event]");
		expect(rows.map((r) => r.attributes("data-event"))).toEqual([
			"tool_call",
			"tool_call",
			"message",
			"tool_call",
		]);
		const group = w.get('[data-testid="chat-tool-group"]');
		expect(group.get('[data-testid="chat-tool-group-count"]').text()).toBe(
			"×3",
		);
		expect(group.findAllComponents({ name: "ChatToolCall" })).toHaveLength(3);
		expect(w.findAll('[data-testid="chat-tool-group"]')).toHaveLength(1);
		expect(w.findAllComponents({ name: "ChatToolCall" })).toHaveLength(5);
	});

	it("puts a turn's tool calls behind one compact disclosure", () => {
		useDisplayPrefs().prefs.value.toolCalls = "compact";
		const w = mountTimeline([
			call("1", "Read", ok, "2026-12-05T10:00:00Z"),
			{ kind: "message", time: "2026-12-05T10:00:10Z", text: "Hmm" },
			call("2", "Read", failed, "2026-12-05T10:00:20Z"),
			call("3", "Bash", ok, "2026-12-05T10:00:42Z"),
			{
				kind: "comment_relay",
				time: "2026-12-05T10:01:00Z",
				author: "lsegal",
				body: "more",
				url: "",
				source: "",
			},
			call("4", "Read", undefined, "2026-12-05T10:01:05Z"),
		]);
		const rows = w.findAll("li[data-event]");
		expect(rows.map((r) => r.attributes("data-event"))).toEqual([
			"tool_turn",
			"message",
			"comment_relay",
			"tool_turn",
		]);
		const turns = w.findAll('[data-testid="chat-tool-turn"]');
		expect(turns[0].attributes("data-state")).toBe("failed");
		expect(turns[0].get('[data-testid="chat-tool-turn-label"]').text()).toBe(
			"Thought for 42s · 3 tool calls",
		);
		expect(turns[0].get('[data-testid="chat-tool-turn-failed"]').text()).toBe(
			"· 1 failed",
		);
		expect(turns[0].findAllComponents({ name: "ChatToolCall" })).toHaveLength(
			3,
		);
		// A finished job's last turn has finished too.
		expect(turns[1].attributes("data-state")).toBe("succeeded");
	});

	it("shows the last turn running while the job runs", () => {
		useDisplayPrefs().prefs.value.toolCalls = "compact";
		const w = mountTimeline([call("1", "project_pr_checks")], true);
		const turn = w.get('[data-testid="chat-tool-turn"]');
		expect(turn.attributes("data-state")).toBe("running");
		expect(turn.get('[data-testid="chat-tool-turn-label"]').text()).toBe(
			"Checking jobs…",
		);
	});
});
