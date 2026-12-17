// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { DataOwnerKind } from "../../lib/deleteData";
import DeleteDataOption from "./DeleteDataOption.vue";

// #2879: the real "Delete session data and files" choice, for each kind of
// owner, checked and unchecked. delete_preview is faked.

const fakes = vi.hoisted(() => ({ callTool: vi.fn() }));

vi.mock("../../composables/useMCP", () => ({
	useMCP: () => ({ callTool: fakes.callTool }),
}));

let wrapper: VueWrapper | null = null;

function counts(sessions: number, messages = 0, runs = 0, files = 0) {
	return JSON.stringify({ sessions, messages, runs, files });
}

async function mountOption(
	props: {
		kind: DataOwnerKind;
		name: string;
		agent?: string;
		testId?: string;
		modelValue?: boolean;
	},
	onUpdate?: (v: boolean) => void,
) {
	wrapper = mount(DeleteDataOption, {
		props: {
			...props,
			...(onUpdate ? { "onUpdate:modelValue": onUpdate } : {}),
		},
	});
	await flushPromises();
	return wrapper;
}

const text = (w: VueWrapper, id = "delete-data") => ({
	covers: w.get(`[data-testid="${id}"] label .block`).text(),
	summary: w.get(`[data-testid="${id}-summary"]`).text(),
});

beforeEach(() => {
	fakes.callTool.mockReset();
	fakes.callTool.mockResolvedValue(counts(0));
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("DeleteDataOption", () => {
	const cases: {
		kind: DataOwnerKind;
		covers: string;
		unchecked: string;
	}[] = [
		{
			kind: "agent",
			covers:
				"Its AGENTS.md, MEMORY.md, memory, notes, chat sessions, run logs, media and other files.",
			unchecked:
				"Only removes the agent from the configuration. Its data stays on disk, so adding an agent with the same name brings it back.",
		},
		{
			kind: "project",
			covers:
				"Its job records, job transcripts, and the clones no job still uses.",
			unchecked: "Keeps its job records, transcripts and clones on disk.",
		},
		{
			kind: "channel",
			covers: "Its chat history and sessions, run logs, and media.",
			unchecked:
				"Keeps its data on disk. Its sessions become regular chats, marked archived.",
		},
		{
			kind: "task",
			covers: "Its chat history and sessions, run logs, and media.",
			unchecked:
				"Keeps its data on disk. Its sessions become regular chats, marked archived.",
		},
	];

	for (const c of cases) {
		it(`describes a ${c.kind} checked and unchecked`, async () => {
			fakes.callTool.mockResolvedValue(counts(2, 34, 1, 3));
			const w = await mountOption({
				kind: c.kind,
				agent: "bot",
				name: "thing",
			});
			expect(fakes.callTool).toHaveBeenCalledWith("delete_preview", {
				kind: c.kind,
				agent: "bot",
				name: "thing",
			});
			expect(text(w)).toEqual({
				covers: c.covers,
				summary:
					"Deletes 2 sessions, 34 messages, 1 run, 3 files. This can't be undone.",
			});
			expect(w.get('[data-testid="delete-data-summary"]').classes()).toContain(
				"text-red-700",
			);

			await w.setProps({ modelValue: false });
			expect(text(w)).toEqual({ covers: c.covers, summary: c.unchecked });
			expect(w.get('[data-testid="delete-data-summary"]').classes()).toContain(
				"text-gray-600",
			);
		});
	}

	it("is checked by default and emits the model when toggled", async () => {
		const updates: boolean[] = [];
		const w = await mountOption(
			{ kind: "channel", name: "general", testId: "chan-data" },
			(v) => updates.push(v),
		);
		const box = w.get<HTMLInputElement>('[data-testid="chan-data-checkbox"]');
		expect(box.element.checked).toBe(true);
		expect(text(w, "chan-data").summary).toBe(
			"It has no saved sessions, runs or files yet.",
		);

		await box.setValue(false);
		expect(updates).toEqual([false]);
		expect(text(w, "chan-data").summary).toBe(
			"Keeps its data on disk. Its sessions become regular chats, marked archived.",
		);

		await box.setValue(true);
		expect(updates).toEqual([false, true]);
		expect(text(w, "chan-data").summary).toBe(
			"It has no saved sessions, runs or files yet.",
		);
	});

	it("loads no counts without a name and falls back when the preview fails", async () => {
		const w = await mountOption({ kind: "agent", name: "" });
		expect(fakes.callTool).not.toHaveBeenCalled();
		expect(text(w).summary).toBe("Deletes its data too. This can't be undone.");

		fakes.callTool.mockRejectedValueOnce(new Error("boom"));
		await w.setProps({ name: "bot" });
		await flushPromises();
		expect(text(w).summary).toBe("Deletes its data too. This can't be undone.");

		fakes.callTool.mockResolvedValueOnce(JSON.stringify({ sessions: "x" }));
		await w.setProps({ name: "other" });
		await flushPromises();
		expect(text(w).summary).toBe("Deletes its data too. This can't be undone.");
	});

	it("ignores counts for a name that has since changed", async () => {
		let resolveFirst: (v: string) => void = () => {};
		fakes.callTool.mockImplementationOnce(
			() =>
				new Promise<string>((r) => {
					resolveFirst = r;
				}),
		);
		const w = await mountOption({ kind: "task", agent: "bot", name: "a" });
		fakes.callTool.mockResolvedValueOnce(counts(1));
		await w.setProps({ name: "b" });
		await flushPromises();
		expect(text(w).summary).toBe("Deletes 1 session. This can't be undone.");

		resolveFirst(counts(9));
		await flushPromises();
		expect(text(w).summary).toBe("Deletes 1 session. This can't be undone.");
	});
});
