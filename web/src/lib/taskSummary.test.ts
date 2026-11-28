import { describe, expect, it } from "vitest";
import {
	luaLeadingComment,
	PROMPT_FALLBACK_CHARS,
	promptExcerpt,
	taskSummary,
} from "./taskSummary";

describe("taskSummary", () => {
	it("shows the generated summary of a prompt, project or workflow task", () => {
		expect(
			taskSummary({
				type: "project",
				prompt: "long prompt",
				summary: " Finds codecs. ",
			}),
		).toEqual({ text: "Finds codecs.", generated: true });
		expect(taskSummary({ prompt: "p", summary: "Says hi." }).generated).toBe(
			true,
		);
	});

	it("falls back to the first ~200 characters of the prompt", () => {
		const prompt = `# Heading\n\n${"word ".repeat(100)}`;
		const { text, generated } = taskSummary({ prompt });
		expect(generated).toBe(false);
		expect(text.startsWith("# Heading word")).toBe(true);
		expect(text.length).toBeLessThanOrEqual(PROMPT_FALLBACK_CHARS);
		expect(text.endsWith("…")).toBe(true);
		expect(promptExcerpt("short")).toBe("short");
	});

	it("describes a script task by its leading comment, or not at all", () => {
		expect(
			taskSummary({
				type: "script",
				prompt: "-- Posts the daily report\n-- to Slack.\nprint(1)",
				summary: "ignored",
			}),
		).toEqual({ text: "Posts the daily report to Slack.", generated: false });
		expect(luaLeadingComment("--[[ Cleans up\nold files ]]\nprint(1)")).toBe(
			"Cleans up old files",
		);
		expect(
			taskSummary({ type: "script", prompt: "print(1)\n-- later" }).text,
		).toBe("");
		expect(taskSummary(undefined).text).toBe("");
	});
});
