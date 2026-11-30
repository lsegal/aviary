// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { nextTick, reactive } from "vue";
import { settingsViewContextKey } from "../settings/context";
import AgentFileActions from "./AgentFileActions.vue";

const openItemDialog = vi.fn();

vi.mock("../../composables/useAgentItemDialogs", () => ({
	useAgentItemDialogs: () => ({ open: openItemDialog }),
}));

vi.mock("radix-vue", async (importOriginal) => {
	const { defineComponent, h } = await import("vue");
	const passthrough = (tag: string) =>
		defineComponent({
			setup:
				(_, { slots }) =>
				() =>
					h(tag, slots.default?.()),
		});
	return {
		...(await importOriginal<object>()),
		DropdownMenuRoot: passthrough("div"),
		DropdownMenuTrigger: passthrough("div"),
		DropdownMenuContent: passthrough("div"),
		DropdownMenuItem: defineComponent({
			props: { disabled: Boolean, title: String },
			emits: ["select"],
			setup:
				(props, { slots, emit }) =>
				() =>
					h(
						"div",
						{
							"data-testid": "file-menu-item",
							"data-disabled": props.disabled ? "" : undefined,
							title: props.title,
							onClick: () => emit("select"),
						},
						slots.default?.(),
					),
		}),
	};
});

interface FileState {
	loading: boolean;
	syncing: boolean;
	saving: boolean;
	saveFlash: boolean;
	selectedFile: string;
}

function setup(overrides: Partial<FileState> = {}, agent = "main") {
	const state = reactive<FileState>({
		loading: false,
		syncing: false,
		saving: false,
		saveFlash: false,
		selectedFile: "",
		...overrides,
	});
	const settings = {
		getAgentFileState: vi.fn(() => state),
		isProtectedAgentFile: vi.fn((name: string) => name === "AGENTS.md"),
		refreshAgentFiles: vi.fn(),
		syncAgentTemplates: vi.fn(),
		saveAgentFile: vi.fn(),
	};
	const wrapper = mount(AgentFileActions, {
		props: { agent },
		global: { provide: { [settingsViewContextKey as symbol]: settings } },
	});
	wrappers.push(wrapper);
	return { wrapper, state, settings };
}

const wrappers: VueWrapper[] = [];

afterEach(() => {
	for (const wrapper of wrappers.splice(0)) wrapper.unmount();
	openItemDialog.mockReset();
});

const button = (wrapper: VueWrapper, label: string) =>
	wrapper.get(`button[aria-label="${label}"]`);
const menuItems = (wrapper: VueWrapper) =>
	wrapper.findAll('[data-testid="file-menu-item"]');

describe("AgentFileActions", () => {
	it("reads the agent's file state and shows idle labels", () => {
		const { wrapper, settings } = setup();
		expect(settings.getAgentFileState).toHaveBeenCalledWith("main");
		const refresh = button(wrapper, "Refresh");
		expect(refresh.text()).toBe("Refresh");
		expect(refresh.attributes("title")).toBe("Refresh");
		expect(refresh.attributes("disabled")).toBeUndefined();
		expect(refresh.find("svg").classes()).not.toContain("animate-spin");
		const sync = button(wrapper, "Sync Templates");
		expect(sync.text()).toBe("Sync Templates");
		expect(sync.attributes("disabled")).toBeUndefined();
		expect(wrapper.text()).not.toContain("Saved");
	});

	it("shows Loading… and Syncing… while busy, disabling both buttons", async () => {
		const { wrapper, state } = setup({ loading: true, syncing: true });
		const loading = button(wrapper, "Loading…");
		expect(loading.text()).toBe("Loading…");
		expect(loading.attributes("disabled")).toBeDefined();
		expect(loading.find("svg").classes()).toContain("animate-spin");
		const syncing = button(wrapper, "Syncing…");
		expect(syncing.attributes("title")).toBe("Syncing…");
		expect(syncing.attributes("disabled")).toBeDefined();

		state.loading = false;
		state.syncing = false;
		await nextTick();
		expect(button(wrapper, "Refresh").attributes("disabled")).toBeUndefined();
		expect(
			button(wrapper, "Sync Templates").attributes("disabled"),
		).toBeUndefined();
	});

	it("calls refresh, sync and save on the context with the agent", async () => {
		const { wrapper, settings } = setup({ selectedFile: "notes.md" }, "bot");
		await button(wrapper, "Refresh").trigger("click");
		expect(settings.refreshAgentFiles).toHaveBeenCalledWith("bot");
		await button(wrapper, "Sync Templates").trigger("click");
		expect(settings.syncAgentTemplates).toHaveBeenCalledWith("bot");
		await wrapper.get('[data-testid="agent-file-save"]').trigger("click");
		expect(settings.saveAgentFile).toHaveBeenCalledWith("bot");
	});

	it("disables Save without a selected file and while saving", async () => {
		const { wrapper, state } = setup();
		const save = () => wrapper.get('[data-testid="agent-file-save"]');
		expect(save().attributes("disabled")).toBeDefined();
		expect(save().text()).toBe("Save");

		state.selectedFile = "notes.md";
		await nextTick();
		expect(save().attributes("disabled")).toBeUndefined();

		state.saving = true;
		await nextTick();
		expect(save().text()).toBe("Saving…");
		expect(save().attributes("disabled")).toBeDefined();
	});

	it("disables Save and the menu trigger without an agent", () => {
		const { wrapper } = setup({ selectedFile: "notes.md" }, "");
		expect(
			wrapper.get('[data-testid="agent-file-save"]').attributes("disabled"),
		).toBeDefined();
		expect(
			wrapper.get('[data-testid="agent-file-menu"]').attributes("disabled"),
		).toBeDefined();
	});

	it("shows the Saved indicator after a save", () => {
		const { wrapper } = setup({ saveFlash: true });
		expect(wrapper.text()).toContain("Saved");
	});

	it("locks Rename and Delete until a file is open", () => {
		const { wrapper, settings } = setup();
		const items = menuItems(wrapper);
		expect(items.map((item) => item.text())).toEqual(["Rename", "Delete"]);
		for (const item of items) {
			expect(item.attributes("data-disabled")).toBeDefined();
			expect(item.attributes("title")).toBe("Open a file first");
		}
		expect(settings.isProtectedAgentFile).not.toHaveBeenCalled();
	});

	it("locks Rename and Delete for a protected built-in file", () => {
		const { wrapper, settings } = setup({ selectedFile: "AGENTS.md" });
		expect(settings.isProtectedAgentFile).toHaveBeenCalledWith("AGENTS.md");
		for (const item of menuItems(wrapper)) {
			expect(item.attributes("data-disabled")).toBeDefined();
			expect(item.attributes("title")).toBe(
				"Built-in files cannot be renamed or deleted",
			);
		}
	});

	it("enables Rename and Delete for an editable file", () => {
		const { wrapper } = setup({ selectedFile: "notes.md" });
		for (const item of menuItems(wrapper)) {
			expect(item.attributes("data-disabled")).toBeUndefined();
			expect(item.attributes("title")).toBeUndefined();
		}
		const [rename, deleteItem] = menuItems(wrapper);
		expect(rename.classes()).not.toContain("text-red-600");
		expect(deleteItem.classes()).toContain("text-red-600");
	});

	it("opens the file dialog in edit mode for Rename and delete mode for Delete", async () => {
		const { wrapper } = setup({ selectedFile: "notes.md" }, "bot");
		const [rename, deleteItem] = menuItems(wrapper);
		await rename.trigger("click");
		expect(openItemDialog).toHaveBeenLastCalledWith({
			kind: "file",
			agent: "bot",
			mode: "edit",
			name: "notes.md",
		});
		await deleteItem.trigger("click");
		expect(openItemDialog).toHaveBeenLastCalledWith({
			kind: "file",
			agent: "bot",
			mode: "delete",
			name: "notes.md",
		});
		expect(openItemDialog).toHaveBeenCalledTimes(2);
	});
});
