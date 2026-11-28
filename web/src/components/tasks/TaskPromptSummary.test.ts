// @vitest-environment happy-dom
import { flushPromises, mount, RouterLinkStub } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import TaskPromptSummary from "./TaskPromptSummary.vue";

// #1691: a task's page says what it does, with its full prompt behind an
// expander.

function mountSummary(task: Record<string, unknown>) {
	return mount(TaskPromptSummary, {
		props: { task: { name: "t", ...task }, editTo: "/agents/a/tasks/t" },
		global: { stubs: { RouterLink: RouterLinkStub } },
	});
}

describe("TaskPromptSummary", () => {
	it("shows the generated summary and the full prompt collapsed", () => {
		const w = mountSummary({
			type: "project",
			prompt: "# Codecs\n\nFind **missing** codecs.",
			summary: "Finds codecs zvidlib can't decode yet.",
		});
		const text = w.get('[data-testid="task-summary-text"]');
		expect(text.text()).toBe("Finds codecs zvidlib can't decode yet.");
		expect(text.attributes("data-generated")).toBe("true");
		const details = w.get('[data-testid="task-full-prompt"]');
		expect((details.element as HTMLDetailsElement).open).toBe(false);
		expect(w.get('[data-testid="task-full-prompt-toggle"]').text()).toContain(
			"Show full prompt",
		);
		const body = w.get('[data-testid="task-full-prompt-body"]');
		expect(body.find("h1").text()).toBe("Codecs");
		expect(body.find("strong").text()).toBe("missing");
		expect(w.getComponent(RouterLinkStub).props("to")).toBe(
			"/agents/a/tasks/t",
		);
	});

	it("falls back to the start of the prompt and escapes raw HTML", () => {
		const w = mountSummary({ prompt: "Say hi <script>alert(1)</script>" });
		const text = w.get('[data-testid="task-summary-text"]');
		expect(text.attributes("data-generated")).toBe("false");
		expect(text.text()).toBe("Say hi <script>alert(1)</script>");
		expect(
			w.get('[data-testid="task-full-prompt-body"]').find("script").exists(),
		).toBe(false);
	});

	it("copies the full prompt", async () => {
		const writeText = vi.fn().mockResolvedValue(undefined);
		Object.defineProperty(navigator, "clipboard", {
			value: { writeText },
			configurable: true,
		});
		const w = mountSummary({ prompt: "  Say hi.  " });
		await w.get('[data-testid="task-full-prompt-copy"]').trigger("click");
		await flushPromises();
		expect(writeText).toHaveBeenCalledWith("Say hi.");
		expect(w.get('[data-testid="task-full-prompt-copy"]').text()).toContain(
			"Copied",
		);
	});

	it("describes a script task by its comment, or renders nothing", () => {
		const commented = mountSummary({
			type: "script",
			prompt: "-- Cleans old files\nprint(1)",
		});
		expect(commented.get('[data-testid="task-summary-text"]').text()).toBe(
			"Cleans old files",
		);
		expect(commented.find('[data-testid="task-full-prompt"]').exists()).toBe(
			false,
		);
		const bare = mountSummary({ type: "script", prompt: "print(1)" });
		expect(bare.find('[data-testid="task-summary"]').exists()).toBe(false);
	});
});
