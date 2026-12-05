// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// MCP is the only external boundary; the editor's debounce, dry-run check
// and save run for real on top of it.
const callTool = vi.fn();
vi.mock("../../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

import IssueFilterEditor from "./IssueFilterEditor.vue";

type Props = { target: string; filter: string; custom: boolean };

let wrapper: VueWrapper | null = null;

function mountEditor(props: Partial<Props> = {}) {
	wrapper = mount(IssueFilterEditor, {
		props: { target: "acme/app", filter: "label:bug", custom: false, ...props },
		attachTo: document.body,
	});
	return wrapper;
}

/** A promise the test settles by hand, to order overlapping tool calls. */
function deferred<T = string>() {
	let resolve!: (v: T) => void;
	let reject!: (e: unknown) => void;
	const promise = new Promise<T>((res, rej) => {
		resolve = res;
		reject = rej;
	});
	return { promise, resolve, reject };
}

/** Answers project_filter_check with a match count and project_update with {}. */
function answerMatches(matches: unknown) {
	callTool.mockImplementation(async (name: string) => {
		if (name === "project_filter_check") return JSON.stringify({ matches });
		if (name === "project_update") return "{}";
		throw new Error(`unexpected tool ${name}`);
	});
}

const find = (w: VueWrapper, id: string) => w.find(`[data-testid="${id}"]`);
const status = (w: VueWrapper) => find(w, "issue-filter-status").text();
const inputEl = (w: VueWrapper) =>
	find(w, "issue-filter-input").element as HTMLInputElement;
const filterChecks = () =>
	callTool.mock.calls.filter(([name]) => name === "project_filter_check");

/** Opens the editor and lets its immediate dry-run check finish. */
async function openEditor(w: VueWrapper) {
	await find(w, "issue-filter-edit").trigger("click");
	await flushPromises();
	await vi.advanceTimersByTimeAsync(0);
	await flushPromises();
}

async function type(w: VueWrapper, value: string) {
	await find(w, "issue-filter-input").setValue(value);
}

beforeEach(() => {
	vi.useFakeTimers();
	callTool.mockReset();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.useRealTimers();
});

describe("IssueFilterEditor display", () => {
	it("shows the project's filter and its custom badge", () => {
		const w = mountEditor({ custom: true });
		expect(find(w, "issue-filter").text()).toBe("label:bug");
		expect(find(w, "issue-filter-custom").exists()).toBe(true);
		expect(find(w, "issue-filter-editor").exists()).toBe(false);
	});

	it("reads All open issues without a filter or badge", () => {
		const w = mountEditor({ filter: "" });
		expect(w.text()).toContain("All open issues");
		expect(find(w, "issue-filter").exists()).toBe(false);
		expect(find(w, "issue-filter-custom").exists()).toBe(false);
	});
});

describe("IssueFilterEditor editing", () => {
	it("opens on the pencil with the filter selected and checks it at once", async () => {
		answerMatches(3);
		const w = mountEditor();
		await openEditor(w);

		expect(w.emitted("update:editing")).toEqual([[true]]);
		expect(inputEl(w).value).toBe("label:bug");
		expect(document.activeElement).toBe(inputEl(w));
		expect(callTool).toHaveBeenCalledWith("project_filter_check", {
			target: "acme/app",
			filter: "label:bug",
		});
		expect(status(w)).toBe("Matches 3 open issues");
		expect(find(w, "issue-filter-save").attributes("disabled")).toBeUndefined();
		// Only a custom filter offers a reset.
		expect(find(w, "issue-filter-reset").exists()).toBe(false);
		expect(w.find("label").text()).toBe("Issue filter for acme/app");
	});

	it("opens on double-clicking the filter and through the exposed open()", async () => {
		answerMatches(1);
		const w = mountEditor();
		await find(w, "issue-filter").trigger("dblclick");
		await flushPromises();
		expect(find(w, "issue-filter-editor").exists()).toBe(true);
		await vi.advanceTimersByTimeAsync(0);
		await flushPromises();
		expect(status(w)).toBe("Matches 1 open issue");

		await find(w, "issue-filter-cancel").trigger("click");
		expect(find(w, "issue-filter-editor").exists()).toBe(false);
		await (w.vm as unknown as { open: () => Promise<void> }).open();
		await flushPromises();
		expect(find(w, "issue-filter-editor").exists()).toBe(true);
	});

	it("debounces checks while typing and normalizes whitespace", async () => {
		answerMatches(2);
		const w = mountEditor();
		await openEditor(w);
		callTool.mockClear();

		await type(w, "  label:bug ");
		await type(w, "  label:bug    is:open ");
		expect(status(w)).toBe("Checking…");
		await vi.advanceTimersByTimeAsync(399);
		expect(filterChecks()).toHaveLength(0);
		await vi.advanceTimersByTimeAsync(1);
		await flushPromises();
		expect(filterChecks()).toEqual([
			[
				"project_filter_check",
				{ target: "acme/app", filter: "label:bug is:open" },
			],
		]);
		expect(status(w)).toBe("Matches 2 open issues");
	});

	it("treats an empty or unparseable check answer as zero matches", async () => {
		callTool.mockResolvedValue("not json");
		const w = mountEditor();
		await openEditor(w);
		expect(status(w)).toBe("Matches 0 open issues");
	});

	it("asks for a filter and disables save when the draft is blank", async () => {
		answerMatches(4);
		const w = mountEditor();
		await openEditor(w);
		callTool.mockClear();

		await type(w, "   ");
		await vi.advanceTimersByTimeAsync(1000);
		expect(filterChecks()).toHaveLength(0);
		expect(status(w)).toBe("Enter a filter, or cancel");
		expect(find(w, "issue-filter-save").attributes("disabled")).toBeDefined();
		// Submitting anyway does nothing.
		await find(w, "issue-filter-editor").trigger("submit");
		await flushPromises();
		expect(callTool).not.toHaveBeenCalled();
		expect(find(w, "issue-filter-editor").exists()).toBe(true);
	});

	it("shows an invalid filter's reason and blocks saving", async () => {
		callTool.mockRejectedValue(new Error("invalid filter:   unknown key nope"));
		const w = mountEditor();
		await openEditor(w);

		expect(status(w)).toBe("Invalid filter: unknown key nope");
		expect(find(w, "issue-filter-input").attributes("aria-invalid")).toBe(
			"true",
		);
		expect(find(w, "issue-filter-input").classes()).toContain("border-red-400");
		expect(find(w, "issue-filter-save").attributes("disabled")).toBeDefined();
	});

	it("shows a non-Error rejection as text", async () => {
		callTool.mockRejectedValue("network down");
		const w = mountEditor();
		await openEditor(w);
		expect(status(w)).toBe("network down");
	});

	it("shows only the latest check's answer", async () => {
		const first = deferred();
		const second = deferred();
		callTool
			.mockReturnValueOnce(first.promise)
			.mockReturnValueOnce(second.promise);
		const w = mountEditor();
		await find(w, "issue-filter-edit").trigger("click");
		await vi.advanceTimersByTimeAsync(0);

		await type(w, "label:docs");
		await vi.advanceTimersByTimeAsync(400);
		expect(filterChecks()).toHaveLength(2);

		// The stale check settles last either way and is ignored.
		second.resolve(JSON.stringify({ matches: 7 }));
		await flushPromises();
		expect(status(w)).toBe("Matches 7 open issues");
		first.resolve(JSON.stringify({ matches: 99 }));
		await flushPromises();
		expect(status(w)).toBe("Matches 7 open issues");
	});

	it("ignores a stale check that fails", async () => {
		const first = deferred();
		const second = deferred();
		callTool
			.mockReturnValueOnce(first.promise)
			.mockReturnValueOnce(second.promise);
		const w = mountEditor();
		await find(w, "issue-filter-edit").trigger("click");
		await vi.advanceTimersByTimeAsync(0);
		await type(w, "label:docs");
		await vi.advanceTimersByTimeAsync(400);

		first.reject(new Error("invalid filter: stale"));
		await flushPromises();
		expect(status(w)).toBe("Checking…");
		second.resolve(JSON.stringify({ matches: 5 }));
		await flushPromises();
		expect(status(w)).toBe("Matches 5 open issues");
	});

	it("cancels on Escape, dropping a check still in flight", async () => {
		const pending = deferred();
		callTool.mockReturnValueOnce(pending.promise);
		const w = mountEditor();
		await find(w, "issue-filter-edit").trigger("click");
		await vi.advanceTimersByTimeAsync(0);
		await type(w, "label:x");

		await find(w, "issue-filter-input").trigger("keydown", { key: "Escape" });
		await flushPromises();
		expect(find(w, "issue-filter-editor").exists()).toBe(false);
		expect(w.emitted("update:editing")).toEqual([[true], [false]]);
		// The debounced check never fires and the open one is ignored.
		await vi.advanceTimersByTimeAsync(1000);
		pending.resolve(JSON.stringify({ matches: 1 }));
		await flushPromises();
		expect(filterChecks()).toHaveLength(1);
		expect(callTool).not.toHaveBeenCalledWith(
			"project_update",
			expect.anything(),
		);
	});
});

describe("IssueFilterEditor saving", () => {
	it("saves the normalized filter and closes", async () => {
		answerMatches(2);
		const w = mountEditor();
		await openEditor(w);
		await type(w, " label:bug   is:open ");
		await find(w, "issue-filter-editor").trigger("submit");
		await flushPromises();

		expect(callTool).toHaveBeenCalledWith("project_update", {
			target: "acme/app",
			filter: "label:bug is:open",
		});
		expect(w.emitted("saved")).toHaveLength(1);
		expect(find(w, "issue-filter-editor").exists()).toBe(false);
		// The pending debounced check was dropped by the save.
		await vi.advanceTimersByTimeAsync(1000);
		expect(filterChecks()).toHaveLength(1);
	});

	it("saves an unchanged shared filter as the project's own", async () => {
		answerMatches(2);
		const w = mountEditor({ custom: false });
		await openEditor(w);
		await find(w, "issue-filter-editor").trigger("submit");
		await flushPromises();
		expect(callTool).toHaveBeenCalledWith("project_update", {
			target: "acme/app",
			filter: "label:bug",
		});
		expect(w.emitted("saved")).toHaveLength(1);
	});

	it("closes without saving an unchanged custom filter", async () => {
		answerMatches(2);
		const w = mountEditor({ custom: true });
		await openEditor(w);
		await find(w, "issue-filter-editor").trigger("submit");
		await flushPromises();
		expect(callTool).not.toHaveBeenCalledWith(
			"project_update",
			expect.anything(),
		);
		expect(w.emitted("saved")).toBeUndefined();
		expect(find(w, "issue-filter-editor").exists()).toBe(false);
	});

	it("keeps the editor open with the error when saving fails", async () => {
		callTool.mockImplementation(async (name: string) => {
			if (name === "project_filter_check")
				return JSON.stringify({ matches: 1 });
			throw new Error("invalid filter: rejected by server");
		});
		const w = mountEditor();
		await openEditor(w);
		await type(w, "label:new");
		(document.body as HTMLElement).focus();
		await find(w, "issue-filter-editor").trigger("submit");
		await flushPromises();

		expect(find(w, "issue-filter-editor").exists()).toBe(true);
		expect(status(w)).toBe("Invalid filter: rejected by server");
		expect(document.activeElement).toBe(inputEl(w));
		expect(w.emitted("saved")).toBeUndefined();
	});

	it("shows Saving… and ignores cancel until the save settles", async () => {
		const update = deferred();
		callTool.mockImplementation((name: string) =>
			name === "project_update"
				? update.promise
				: Promise.resolve(JSON.stringify({ matches: 1 })),
		);
		const w = mountEditor();
		await openEditor(w);
		await type(w, "label:new");
		await find(w, "issue-filter-editor").trigger("submit");
		await flushPromises();

		expect(status(w)).toBe("Saving…");
		expect(find(w, "issue-filter-save").attributes("disabled")).toBeDefined();
		expect(find(w, "issue-filter-cancel").attributes("disabled")).toBeDefined();
		await find(w, "issue-filter-input").trigger("keydown", { key: "Escape" });
		expect(find(w, "issue-filter-editor").exists()).toBe(true);
		// A second submit while saving is ignored.
		await find(w, "issue-filter-editor").trigger("submit");
		expect(
			callTool.mock.calls.filter(([name]) => name === "project_update"),
		).toHaveLength(1);

		update.resolve("{}");
		await flushPromises();
		expect(find(w, "issue-filter-editor").exists()).toBe(false);
		expect(w.emitted("saved")).toHaveLength(1);
	});

	it("resets a custom filter to the shared default", async () => {
		answerMatches(2);
		const w = mountEditor({ custom: true });
		await openEditor(w);
		await find(w, "issue-filter-reset").trigger("click");
		await flushPromises();

		expect(callTool).toHaveBeenCalledWith("project_update", {
			target: "acme/app",
			reset_filter: true,
		});
		expect(w.emitted("saved")).toHaveLength(1);
		expect(find(w, "issue-filter-editor").exists()).toBe(false);
	});
});
