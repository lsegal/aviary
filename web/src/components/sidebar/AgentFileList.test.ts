// @vitest-environment happy-dom
import { flushPromises, type VueWrapper } from "@vue/test-utils";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { reactive } from "vue";
import type { Router } from "vue-router";
import AgentFileList from "./AgentFileList.vue";
import { mountSidebarList, sidebarRows } from "./testSupport";

// #1884: the sidebar's file list under an agent. The agent files store and
// the item dialogs are faked; the "…" menu is stubbed to one button per
// action so each test picks an action directly.

const fakes = vi.hoisted(() => ({
	open: vi.fn(),
	load: vi.fn(),
	byAgent: {} as Record<string, string[]>,
}));

vi.mock("../../composables/useAgentItemDialogs", () => ({
	useAgentItemDialogs: () => ({ open: fakes.open }),
}));
vi.mock("../../stores/agentFiles", async (importOriginal) => {
	const actual =
		await importOriginal<typeof import("../../stores/agentFiles")>();
	return {
		...actual,
		useAgentFilesStore: () => ({
			files: (agent: string) => fakes.byAgent[agent] ?? [],
			load: fakes.load,
		}),
	};
});

let router: Router;

const { rows, row, action } = sidebarRows("file");

async function mountFiles(path?: string, agent?: string) {
	let wrapper: VueWrapper;
	({ wrapper, router } = await mountSidebarList(AgentFileList, {
		path,
		agent,
	}));
	return wrapper;
}

beforeEach(() => {
	vi.clearAllMocks();
	fakes.load.mockResolvedValue(undefined);
	fakes.byAgent = reactive({
		bot: ["AGENTS.md", "notes.md", "memory.md"],
		other: ["todo.md"],
	});
});

describe("AgentFileList", () => {
	it("loads the agent's files on mount and lists them with links", async () => {
		const w = await mountFiles();
		expect(fakes.load).toHaveBeenCalledTimes(1);
		expect(fakes.load).toHaveBeenCalledWith("bot");
		expect(rows(w).map((r) => r.attributes("data-file"))).toEqual([
			"AGENTS.md",
			"notes.md",
			"memory.md",
		]);
		expect(
			w
				.findAll('[data-testid="sidebar-item-link"]')
				.map((l) => l.attributes("href")),
		).toEqual([
			"/agents/bot/files?file=AGENTS.md",
			"/agents/bot/files?file=notes.md",
			"/agents/bot/files?file=memory.md",
		]);
	});

	it("reloads and relists when the agent changes", async () => {
		const w = await mountFiles();
		await w.setProps({ agent: "other" });
		await flushPromises();
		expect(fakes.load).toHaveBeenCalledTimes(2);
		expect(fakes.load).toHaveBeenLastCalledWith("other");
		expect(rows(w).map((r) => r.attributes("data-file"))).toEqual(["todo.md"]);
	});

	it("logs a failed load", async () => {
		const error = vi.spyOn(console, "error").mockImplementation(() => {});
		const failure = new Error("nope");
		fakes.load.mockRejectedValue(failure);
		const w = await mountFiles();
		expect(error).toHaveBeenCalledWith("Failed to load agent files", failure);
		expect(rows(w)).toHaveLength(3);
	});

	it("shows the empty state for an agent without files", async () => {
		const w = await mountFiles("/", "nobody");
		expect(rows(w)).toHaveLength(0);
		expect(w.text()).toContain("No files yet");
	});

	it("highlights the file named by ?file on the agent's Files page", async () => {
		const w = await mountFiles("/agents/bot/files?file=notes.md");
		expect(row(w, "notes.md").get("a").classes()).toContain("font-semibold");
		expect(w.findAll("a.font-semibold")).toHaveLength(1);
	});

	it.each([
		["another page", "/agents/bot/chats?file=notes.md"],
		["another agent's Files page", "/agents/other/files?file=notes.md"],
		["the Files page without ?file", "/agents/bot/files"],
		["a repeated ?file", "/agents/bot/files?file=notes.md&file=memory.md"],
	])("highlights nothing on %s", async (_label, path) => {
		const w = await mountFiles(path);
		expect(w.findAll("a.font-semibold")).toHaveLength(0);
	});

	it("follows route changes to the active file", async () => {
		const w = await mountFiles("/agents/bot/files?file=notes.md");
		await router.push("/agents/bot/files?file=memory.md");
		await flushPromises();
		expect(row(w, "memory.md").get("a").classes()).toContain("font-semibold");
		expect(row(w, "notes.md").get("a").classes()).not.toContain(
			"font-semibold",
		);
	});

	it.each(["AGENTS.md", "memory.md"])(
		"locks the actions of built-in %s",
		async (name) => {
			const w = await mountFiles();
			for (const key of ["edit", "delete"]) {
				const button = action(w, name, key);
				expect(button.attributes("disabled")).toBeDefined();
				expect(button.attributes("title")).toBe(
					"Built-in files cannot be renamed or deleted",
				);
			}
		},
	);

	it("offers Edit and Delete for an editable file", async () => {
		const w = await mountFiles();
		const buttons = row(w, "notes.md").findAll("button[data-action]");
		expect(buttons.map((b) => [b.attributes("data-action"), b.text()])).toEqual(
			[
				["edit", "Edit"],
				["delete", "Delete"],
			],
		);
		for (const b of buttons) {
			expect(b.attributes("disabled")).toBeUndefined();
			expect(b.attributes("title")).toBeUndefined();
		}
		expect(action(w, "notes.md", "delete").attributes("data-danger")).toBe(
			"true",
		);
	});

	it.each([
		["edit", "edit"],
		["delete", "delete"],
	])("opens the %s dialog for an editable file", async (key, mode) => {
		const w = await mountFiles();
		await action(w, "notes.md", key).trigger("click");
		expect(fakes.open).toHaveBeenCalledWith({
			kind: "file",
			agent: "bot",
			mode,
			name: "notes.md",
		});
	});
});
