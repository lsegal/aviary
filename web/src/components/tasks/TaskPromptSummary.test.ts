// @vitest-environment happy-dom
import { flushPromises, mount, RouterLinkStub } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import TaskPromptSummary from "./TaskPromptSummary.vue";

// #1691: a task's page says what it does, with its full prompt behind an
// expander.

const wrappers: { unmount(): void }[] = [];

function mountSummary(task: Record<string, unknown>) {
	const w = mount(TaskPromptSummary, {
		props: { task: { name: "t", ...task }, editTo: "/agents/a/tasks/t" },
		global: { stubs: { RouterLink: RouterLinkStub } },
	});
	wrappers.push(w);
	return w;
}

function mockClipboard(writeText: (text: string) => Promise<void>) {
	Object.defineProperty(navigator, "clipboard", {
		value: { writeText },
		configurable: true,
	});
}

afterEach(() => {
	for (const w of wrappers.splice(0)) w.unmount();
	vi.useRealTimers();
	vi.restoreAllMocks();
});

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
		mockClipboard(writeText);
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

	it("relabels the expander as it opens and closes", async () => {
		const w = mountSummary({ prompt: "Say hi." });
		const details = w.get('[data-testid="task-full-prompt"]');
		const el = details.element as HTMLDetailsElement;
		el.open = true;
		await details.trigger("toggle");
		expect(w.get('[data-testid="task-full-prompt-toggle"]').text()).toContain(
			"Hide full prompt",
		);
		el.open = false;
		await details.trigger("toggle");
		expect(w.get('[data-testid="task-full-prompt-toggle"]').text()).toContain(
			"Show full prompt",
		);
	});

	it("collapses and clears Copied when another task is shown", async () => {
		mockClipboard(vi.fn().mockResolvedValue(undefined));
		const w = mountSummary({ prompt: "Say hi." });
		const details = w.get('[data-testid="task-full-prompt"]');
		(details.element as HTMLDetailsElement).open = true;
		await details.trigger("toggle");
		await w.get('[data-testid="task-full-prompt-copy"]').trigger("click");
		await flushPromises();
		expect(w.get('[data-testid="task-full-prompt-copy"]').text()).toContain(
			"Copied",
		);
		await w.setProps({ task: { name: "other", prompt: "Say bye." } });
		expect(
			(w.get('[data-testid="task-full-prompt"]').element as HTMLDetailsElement)
				.open,
		).toBe(false);
		expect(w.get('[data-testid="task-full-prompt-toggle"]').text()).toContain(
			"Show full prompt",
		);
		expect(w.get('[data-testid="task-full-prompt-copy"]').text()).not.toContain(
			"Copied",
		);
	});

	it("reverts Copied to Copy after a moment", async () => {
		vi.useFakeTimers();
		mockClipboard(vi.fn().mockResolvedValue(undefined));
		const w = mountSummary({ prompt: "Say hi." });
		const button = w.get('[data-testid="task-full-prompt-copy"]');
		await button.trigger("click");
		await flushPromises();
		expect(button.text()).toContain("Copied");
		await vi.advanceTimersByTimeAsync(1499);
		expect(button.text()).toContain("Copied");
		await vi.advanceTimersByTimeAsync(1);
		expect(button.text()).not.toContain("Copied");
		expect(button.text()).toContain("Copy");
	});

	it("logs a failed copy and keeps the Copy label", async () => {
		const failure = new Error("denied");
		mockClipboard(vi.fn().mockRejectedValue(failure));
		const error = vi.spyOn(console, "error").mockImplementation(() => {});
		const w = mountSummary({ prompt: "Say hi." });
		const button = w.get('[data-testid="task-full-prompt-copy"]');
		await button.trigger("click");
		await flushPromises();
		expect(error).toHaveBeenCalledWith("copy prompt", failure);
		expect(button.text()).not.toContain("Copied");
	});
});
