// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, reactive } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import {
	allowFromError,
	groupChatHistoryError,
} from "../../lib/channelSettingsValidation";
import { settingsViewContextKey } from "./context";

const fakes = vi.hoisted(() => ({
	openItemDialog: vi.fn(),
	store: { config: null as unknown },
}));

vi.mock("../../composables/useAgentItemDialogs", () => ({
	useAgentItemDialogs: () => ({ open: fakes.openItemDialog }),
}));
vi.mock("../../stores/settings", async (importOriginal) => ({
	...(await importOriginal<object>()),
	useSettingsStore: () => fakes.store,
}));

import SettingsAgentsTab from "./SettingsAgentsTab.vue";

// biome-ignore lint/suspicious/noExplicitAny: the injected settings context is untyped
type Ctx = any;
// biome-ignore lint/suspicious/noExplicitAny: fixtures mirror the loose config shape
type Obj = Record<string, any>;

/** A named stand-in that accepts any props and renders its default slot. */
function stub(name: string, tag = "div") {
	return defineComponent({
		name,
		inheritAttrs: false,
		setup(_, { slots, attrs }) {
			return () => h(tag, { ...attrs, "data-stub": name }, slots.default?.());
		},
	});
}

const SwitchRoot = defineComponent({
	name: "SwitchRoot",
	props: { checked: Boolean },
	emits: ["update:checked"],
	setup(props, { emit, attrs, slots }) {
		return () =>
			h(
				"button",
				{
					type: "button",
					role: "switch",
					"aria-label": attrs["aria-label"],
					"aria-checked": String(props.checked),
					onClick: () => emit("update:checked", !props.checked),
				},
				slots.default?.(),
			);
	},
});

const stubs = {
	SwitchRoot,
	SwitchThumb: stub("SwitchThumb", "span"),
	ModelSelector: stub("ModelSelector"),
	AppSelect: stub("AppSelect"),
	AppCombobox: stub("AppCombobox"),
	SecretSelect: stub("SecretSelect"),
	CodeLoopJobSelect: stub("CodeLoopJobSelect"),
	SessionSelect: stub("SessionSelect"),
	TriggerEditor: stub("TriggerEditor"),
	TaskPromptSection: stub("TaskPromptSection"),
	TasksOverview: stub("TasksOverview"),
	ChannelWorkflows: stub("ChannelWorkflows"),
	FilePreviewSplit: stub("FilePreviewSplit"),
	MessagingLogo: stub("MessagingLogo", "span"),
	PausedChip: stub("PausedChip", "span"),
};

let wrapper: VueWrapper | null = null;
let router: Router;

function makeRouter() {
	const Blank = defineComponent({ render: () => null });
	return createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:rest(.*)*", component: Blank }],
	});
}

const TOOL_GROUPS = [
	["files", [{ name: "file_read" }, { name: "file_write" }]],
	["exec", [{ name: "exec" }]],
];

/** The context SettingsView provides, with every helper as a spy. */
function makeCtx(agents: Obj[], over: Obj = {}): Ctx {
	const fileStates: Record<string, Obj> = {};
	const slack: Record<string, Obj> = {};
	const ctx: Ctx = reactive({
		activeTab: "agents",
		isAgentFilesPage: false,
		onAgentSettingsPage: true,
		selectedAgentSubtab: "settings",
		selectedAgentIdx: 0,
		draft: { agents },
		get selectedAgentAsSingletonList() {
			return ctx.draft.agents.length
				? [{ agent: ctx.draft.agents[0], i: 0 }]
				: [];
		},
		availableModelOptions: [{ value: "a/m", label: "a/m" }],
		webSearchSecretOptions: ["SLACK"],
		execShellPlaceholder: "/bin/sh",
		toolGroupEntries: TOOL_GROUPS,
		PERMISSION_PRESET_OPTIONS: [
			{ value: "standard", label: "Standard", description: "Standard tools" },
			{ value: "full", label: "Full", description: "Every tool" },
		],
		addAgent: vi.fn(),
		removeAgent: vi.fn(),
		onAgentNameChange: vi.fn(),
		getAgentFileState: (name: string) => {
			fileStates[name] ??= reactive({
				error: "",
				selectedFile: "",
				content: "",
			});
			return fileStates[name];
		},
		saveAgentFile: vi.fn(),
		agentPermissionsPreset: vi.fn(() => "standard"),
		updateAgentPermissionsPreset: vi.fn(),
		hasToolRestriction: (a: Obj) => Array.isArray(a.permissions?.tools),
		setToolRestriction: vi.fn(),
		agentToolRestrictionError: (a: Obj) =>
			a.permissions?.tools?.length === 0 ? "Select at least one tool." : null,
		isAgentCategoryAccessible: (_a: Obj, cat: string) => cat !== "exec",
		isAgentToolAccessible: (_a: Obj, tool: string) => tool !== "exec",
		isCategoryFullyEnabled: (_a: Obj, cat: string) => cat === "files",
		isCategoryPartiallyEnabled: () => false,
		toggleCategory: vi.fn(),
		toolCategoryLabel: (cat: string) => `cat:${cat}`,
		isToolEnabled: (_a: Obj, tool: string) => tool === "file_read",
		toggleTool: vi.fn(),
		availableToolNamesForAgent: () => ["file_read", "file_write"],
		openToolInspectionModal: vi.fn(),
		agentInspectionTitle: () => "agent-title",
		agentToolResolution: () => "agent-resolution",
		channelInspectionTitle: () => "channel-title",
		channelToolResolution: () => "channel-resolution",
		entryInspectionTitle: () => "entry-title",
		entryToolResolution: () => "entry-resolution",
		agentFilesystemAllowedPaths: () => "@/**",
		setAgentFilesystemAllowedPaths: vi.fn(),
		agentExecAllowedCommands: () => "git status",
		setAgentExecAllowedCommands: vi.fn(),
		setAgentExecShell: vi.fn(),
		setAgentExecShellInterpolate: vi.fn(),
		setAgentCLIBuiltinTools: vi.fn(),
		selectedChannel: null,
		selectedChannelIdx: 0,
		channelNotFound: false,
		channelCardClass: () => "card",
		channelTypeIconClass: () => "icon",
		channelTypeLabel: (ch: Obj) => `type:${ch.type}`,
		isChannelEnabled: (ch: Obj) => ch.enabled !== false,
		setChannelEnabled: vi.fn(),
		allowFromError,
		groupChatHistoryError,
		channelPrimaryLabel: () => "Primary",
		channelPrimaryPlaceholder: () => "primary-placeholder",
		channelPrimaryHelp: () => "primary help",
		addAllowFrom: vi.fn(),
		removeAllowFrom: vi.fn(),
		allowFromCardClass: () => "entry-card",
		statusBadgeClass: () => "badge",
		isAllowFromEnabled: (e: Obj) => e.enabled !== false,
		setAllowFromEnabled: vi.fn(),
		entryMentionPrefixes: () => "@bot",
		setEntryMentionPrefixes: vi.fn(),
		entryExcludePrefixes: () => "!",
		setEntryExcludePrefixes: vi.fn(),
		hasEntryToolRestriction: (e: Obj) => Array.isArray(e.tools),
		setEntryToolRestriction: vi.fn(),
		isEntryCategoryFullyEnabled: () => false,
		isEntryCategoryPartiallyEnabled: (_e: Obj, cat: string) => cat === "files",
		toggleEntryCategory: vi.fn(),
		isEntryToolEnabled: (_e: Obj, tool: string) => tool === "file_write",
		toggleEntryTool: vi.fn(),
		openChannelTokenSecretModal: vi.fn(),
		slackWorkspaceState: (i: number, k: number) => {
			slack[`${i}:${k}`] ??= reactive({
				loading: false,
				error: "",
				result: null,
			});
			return slack[`${i}:${k}`];
		},
		slackVisibleChannels: (i: number, k: number) =>
			slack[`${i}:${k}`]?.result?.channels ?? [],
		browseSlackChannels: vi.fn(),
		tasksRoot: false,
		selectedTask: null,
		selectedTaskIdx: 0,
		isTaskEnabled: (t: Obj) => t.enabled !== false,
		setSelectedTaskEnabled: vi.fn(),
		taskDefinedIn: (t: Obj) => (t.from_file ? "tasks/x.md" : "aviary.yaml"),
		onTaskNameFocus: vi.fn(),
		onTaskNameBlur: vi.fn(),
		renamingTask: false,
		taskTrigger: (t: Obj) => t.trigger ?? "",
		previewTrigger: vi.fn(),
		setTaskTrigger: vi.fn(),
		projectTargetOptions: () => ["o/a", "o/b"],
		taskChannelSelection: (t: Obj) => t.channel ?? "",
		configuredTaskChannelOptions: () => [
			{ value: "codeloop", label: "Code Loop" },
		],
		setTaskChannelSelection: vi.fn(),
		selectedTaskTarget: (t: Obj) => t.target ?? "",
		setSelectedTaskTarget: vi.fn(),
		moveTaskToFile: vi.fn(),
		...over,
	});
	return ctx;
}

async function mountTab(ctx: Ctx | undefined, path = "/") {
	router = makeRouter();
	await router.push(path);
	await router.isReady();
	wrapper = mount(SettingsAgentsTab, {
		global: {
			plugins: [router],
			stubs,
			provide: ctx ? { [settingsViewContextKey as symbol]: ctx } : {},
		},
	});
	await flushPromises();
	return wrapper;
}

/** The stubbed component matching a CSS selector. */
function comp(w: VueWrapper, selector: string) {
	return w.findComponent(selector) as unknown as VueWrapper;
}

function byStub(w: VueWrapper, name: string) {
	return w.findAllComponents({ name });
}

function buttonByText(w: VueWrapper, text: string) {
	const b = w.findAll("button").find((x) => x.text().includes(text));
	if (!b) throw new Error(`no button "${text}"`);
	return b;
}

function inputByPlaceholder(w: VueWrapper, placeholder: string) {
	const el = w
		.findAll("input, textarea")
		.find((x) => x.attributes("placeholder") === placeholder);
	if (!el) throw new Error(`no input "${placeholder}"`);
	return el;
}

function checkboxByLabel(w: VueWrapper, text: string, nth = 0) {
	const found = w
		.findAll("label")
		.filter((l) => l.text().includes(text))
		.map((l) => l.find('input[type="checkbox"]'))
		.filter((i) => i.exists());
	if (!found[nth]) throw new Error(`no checkbox "${text}"`);
	return found[nth];
}

beforeEach(() => {
	fakes.openItemDialog.mockReset();
	fakes.store.config = null;
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("setup", () => {
	it("throws without the settings view context", async () => {
		const err = vi.spyOn(console, "warn").mockImplementation(() => {});
		await expect(mountTab(undefined)).rejects.toThrow(
			"Settings view context is not available.",
		);
		err.mockRestore();
	});
});

describe("agent settings page", () => {
	it("offers to add the first agent when none is configured", async () => {
		const ctx = makeCtx([]);
		const w = await mountTab(ctx);
		expect(w.text()).toContain("No agents configured.");
		await w.get('[data-testid="empty-add-agent"]').trigger("click");
		expect(ctx.addAgent).toHaveBeenCalled();
		expect(w.find('[data-testid="agent-danger-zone"]').exists()).toBe(false);
	});

	it("edits the general settings", async () => {
		const agent: Obj = { name: "alpha", model: "", fallbacks: [] };
		const ctx = makeCtx([agent]);
		const w = await mountTab(ctx);
		const name = inputByPlaceholder(w, "assistant");
		await name.setValue("bravo");
		expect(ctx.draft.agents[0].name).toBe("bravo");
		expect(ctx.onAgentNameChange).toHaveBeenCalledWith(ctx.draft.agents[0]);

		const [model, fallbacks] = byStub(w, "ModelSelector");
		model.vm.$emit("update:modelValue", "a/m");
		fallbacks.vm.$emit("update:modelValue", ["a/m"]);
		await inputByPlaceholder(
			w,
			"Default: process working directory (e.g. /home/user/projects/myrepo)",
		).setValue("/work");
		await checkboxByLabel(w, "Verbose mode").setValue(true);
		expect(ctx.draft.agents[0]).toMatchObject({
			model: "a/m",
			fallbacks: ["a/m"],
			working_dir: "/work",
			verbose: true,
		});
	});

	it("removes the agent from the danger zone", async () => {
		const ctx = makeCtx([{ name: "alpha" }]);
		const w = await mountTab(ctx);
		await buttonByText(w, "Remove Agent").trigger("click");
		expect(ctx.removeAgent).toHaveBeenCalledWith(0);
	});
});

describe("files page", () => {
	it("edits and saves the open file with Ctrl+S", async () => {
		const ctx = makeCtx([{ name: "alpha" }], {
			selectedAgentSubtab: "files",
			isAgentFilesPage: true,
			onAgentSettingsPage: false,
		});
		const state = ctx.getAgentFileState("alpha");
		state.selectedFile = "AGENTS.md";
		state.content = "hello";
		state.error = "could not read";
		const w = await mountTab(ctx);
		expect(w.text()).toContain("could not read");
		const editor = w.get('[data-testid="agent-file-editor"]');
		expect(editor.attributes("disabled")).toBeUndefined();
		await editor.setValue("changed");
		expect(state.content).toBe("changed");

		await editor.trigger("keydown", { key: "a", ctrlKey: true });
		await editor.trigger("keydown", { key: "s" });
		expect(ctx.saveAgentFile).not.toHaveBeenCalled();
		await editor.trigger("keydown", { key: "S", metaKey: true });
		await editor.trigger("keydown", { key: "s", ctrlKey: true });
		expect(ctx.saveAgentFile).toHaveBeenCalledTimes(2);
		expect(ctx.saveAgentFile).toHaveBeenCalledWith("alpha");
	});

	it("disables the editor until the agent is named", async () => {
		const ctx = makeCtx([{ name: "" }], { selectedAgentSubtab: "files" });
		const w = await mountTab(ctx);
		const editor = w.get('[data-testid="agent-file-editor"]');
		expect(editor.attributes("disabled")).toBeDefined();
		expect(editor.attributes("placeholder")).toBe(
			"Name the agent first to manage files.",
		);
		expect(w.find("p.border-red-200").exists()).toBe(false);
	});

	it("asks for a file once the agent is named", async () => {
		const ctx = makeCtx([{ name: "alpha" }], { selectedAgentSubtab: "files" });
		const w = await mountTab(ctx);
		const editor = w.get('[data-testid="agent-file-editor"]');
		expect(editor.attributes("disabled")).toBeDefined();
		expect(editor.attributes("placeholder")).toContain("Pick a file");
	});
});

describe("permissions", () => {
	it("picks a tool preset and shows its description", async () => {
		const ctx = makeCtx([{ name: "alpha" }]);
		const w = await mountTab(ctx);
		const preset = byStub(w, "AppSelect")[0];
		expect(preset.attributes("id")).toBe("tool-preset-alpha");
		expect(preset.vm.$attrs.options).toEqual(ctx.PERMISSION_PRESET_OPTIONS);
		expect(w.text()).toContain("Standard tools");
		preset.vm.$emit("update:modelValue", "full");
		expect(ctx.updateAgentPermissionsPreset).toHaveBeenCalledWith(
			ctx.draft.agents[0],
			"full",
		);
	});

	it("leaves the description empty for an unknown preset", async () => {
		const ctx = makeCtx([{ name: "" }], {
			agentPermissionsPreset: () => "custom",
		});
		const w = await mountTab(ctx);
		expect(byStub(w, "AppSelect")[0].attributes("id")).toBe("tool-preset-0");
		expect(w.text()).not.toContain("Standard tools");
	});

	it("flags a restriction with no tools selected", async () => {
		const w = await mountTab(
			makeCtx([{ name: "alpha", permissions: { tools: [] } }]),
		);
		const err = w.get('[data-testid="agent-tool-restriction-error-alpha"]');
		expect(err.attributes("role")).toBe("alert");
		expect(err.text()).toBe("Select at least one tool.");

		const ok = await mountTab(
			makeCtx([{ name: "beta", permissions: { tools: ["file_read"] } }]),
		);
		expect(
			ok.find('[data-testid="agent-tool-restriction-error-beta"]').exists(),
		).toBe(false);
	});

	it("restricts and toggles the agent's tools", async () => {
		const ctx = makeCtx([{ name: "alpha", permissions: { tools: [] } }]);
		const w = await mountTab(ctx);
		const restrict = checkboxByLabel(w, "Restrict tools");
		expect((restrict.element as HTMLInputElement).checked).toBe(true);
		await restrict.setValue(false);
		expect(ctx.setToolRestriction).toHaveBeenCalledWith(
			ctx.draft.agents[0],
			false,
		);

		const files = w.get('[data-testid="agent-tool-group-alpha-files"]');
		expect(files.classes()).not.toContain("opacity-50");
		expect(files.text()).toContain("cat:files");
		const exec = w.get('[data-testid="agent-tool-group-alpha-exec"]');
		expect(exec.classes()).toContain("opacity-50");
		expect(
			w
				.get('[data-testid="agent-tool-group-checkbox-alpha-exec"]')
				.attributes("disabled"),
		).toBeDefined();
		expect(
			w
				.get('[data-testid="agent-tool-checkbox-alpha-exec"]')
				.attributes("disabled"),
		).toBeDefined();

		await w
			.get('[data-testid="agent-tool-group-checkbox-alpha-files"]')
			.setValue(false);
		expect(ctx.toggleCategory).toHaveBeenCalledWith(
			ctx.draft.agents[0],
			"files",
			false,
		);
		const write = w.get('[data-testid="agent-tool-checkbox-alpha-file_write"]');
		expect((write.element as HTMLInputElement).checked).toBe(false);
		await write.setValue(true);
		expect(ctx.toggleTool).toHaveBeenCalledWith(
			ctx.draft.agents[0],
			"file_write",
			true,
		);
	});

	it("says when no tools could be listed", async () => {
		const ctx = makeCtx([{ name: "alpha", permissions: { tools: [] } }], {
			toolGroupEntries: [],
		});
		const w = await mountTab(ctx);
		expect(w.text()).toContain(
			"No tools found. The server may not be reachable.",
		);
	});

	it("edits disabled tools, paths, exec rules and the shell", async () => {
		const agent: Obj = { name: "alpha" };
		const ctx = makeCtx([agent]);
		const w = await mountTab(ctx);
		const disabled = byStub(w, "ModelSelector").find(
			(s) => s.vm.$attrs.placeholder === "Exclude tools after restrict tools…",
		);
		if (!disabled) throw new Error("no disabled-tools selector");
		expect(disabled.vm.$attrs["model-value"]).toEqual([]);
		disabled.vm.$emit("update:modelValue", ["file_write"]);
		expect(ctx.draft.agents[0].permissions).toEqual({
			disabled_tools: ["file_write"],
		});
		disabled.vm.$emit("update:modelValue", "bogus");
		expect(ctx.draft.agents[0].permissions.disabled_tools).toEqual([]);

		await w
			.get('[data-testid="agent-tool-permissions-inspect-alpha"]')
			.trigger("click");
		expect(ctx.openToolInspectionModal).toHaveBeenCalledWith(
			"agent-title",
			"agent-resolution",
		);

		const paths = w
			.findAll("textarea")
			.find((t) => (t.element as HTMLTextAreaElement).value === "@/**");
		await paths?.trigger("change");
		expect(ctx.setAgentFilesystemAllowedPaths).toHaveBeenCalled();
		const commands = w
			.findAll("textarea")
			.find((t) => (t.element as HTMLTextAreaElement).value === "git status");
		await commands?.trigger("change");
		expect(ctx.setAgentExecAllowedCommands).toHaveBeenCalled();
		await inputByPlaceholder(w, "/bin/sh").trigger("change");
		expect(ctx.setAgentExecShell).toHaveBeenCalled();
		const interpolate = checkboxByLabel(w, "Enable shell interpolation");
		expect((interpolate.element as HTMLInputElement).checked).toBe(false);
		await interpolate.setValue(true);
		expect(ctx.setAgentExecShellInterpolate).toHaveBeenCalledWith(
			ctx.draft.agents[0],
			true,
		);
	});

	it("offers CLI built-in tools only with the full preset", async () => {
		const standard = await mountTab(makeCtx([{ name: "alpha" }]));
		const off = checkboxByLabel(standard, "CLI built-in tools");
		expect((off.element as HTMLInputElement).disabled).toBe(true);
		expect((off.element as HTMLInputElement).checked).toBe(false);
		expect(standard.text()).toContain(
			"outside Aviary's exec and filesystem policies",
		);

		const ctx = makeCtx(
			[
				{
					name: "alpha",
					permissions: { preset: "full", cli_builtin_tools: true },
				},
			],
			{ agentPermissionsPreset: vi.fn(() => "full") },
		);
		const w = await mountTab(ctx);
		const on = checkboxByLabel(w, "CLI built-in tools");
		expect((on.element as HTMLInputElement).disabled).toBe(false);
		expect((on.element as HTMLInputElement).checked).toBe(true);
		await on.setValue(false);
		expect(ctx.setAgentCLIBuiltinTools).toHaveBeenCalledWith(
			ctx.draft.agents[0],
			false,
		);
	});

	it("shows the configured shell and interpolation", async () => {
		const ctx = makeCtx([
			{
				name: "alpha",
				permissions: { exec: { shell: "/bin/zsh", shell_interpolate: true } },
			},
		]);
		const w = await mountTab(ctx);
		expect(
			(inputByPlaceholder(w, "/bin/sh").element as HTMLInputElement).value,
		).toBe("/bin/zsh");
		expect(
			(
				checkboxByLabel(w, "Enable shell interpolation")
					.element as HTMLInputElement
			).checked,
		).toBe(true);
	});
});

function channelAgent(ch: Obj): Obj {
	return { name: "alpha", channels: [ch] };
}

async function mountChannel(ch: Obj, over: Obj = {}, path = "/") {
	const agent = channelAgent(ch);
	const ctx = makeCtx([agent], {
		selectedAgentSubtab: "channels",
		onAgentSettingsPage: false,
		selectedChannel: agent.channels[0],
		...over,
	});
	const w = await mountTab(ctx, path);
	return { ctx, w, ch: ctx.draft.agents[0].channels[0] };
}

describe("channel settings", () => {
	it("reports a channel that does not exist", async () => {
		const { w } = await mountChannel(
			{ type: "slack" },
			{ selectedChannel: null },
			"/agents/alpha/channels/missing/settings",
		);
		expect(w.text()).toContain("No channel named");
		expect(w.find('[data-testid="channel-settings-tabs"]').exists()).toBe(
			false,
		);
		expect(w.find('[data-testid="channel-open-conversation"]').exists()).toBe(
			false,
		);
	});

	it("reports a channel the route names but the agent lacks", async () => {
		const { w } = await mountChannel(
			{ type: "slack" },
			{ channelNotFound: true },
		);
		expect(w.text()).toContain("No channel named");
	});

	it("shows the channel's workflows on the workflows tab", async () => {
		const { w } = await mountChannel(
			{ type: "slack", name: "ops" },
			{},
			"/?tab=workflows",
		);
		const flows = byStub(w, "ChannelWorkflows");
		expect(flows).toHaveLength(1);
		expect(flows[0].vm.$attrs.agent).toBe("alpha");
		expect(
			w
				.get('[data-testid="channel-tab-workflows"]')
				.attributes("aria-selected"),
		).toBe("true");
		expect(
			w.get('[data-testid="channel-open-conversation"]').attributes("href"),
		).toBe("/agents/alpha/channels/ops");
	});

	it("edits a slack channel's connection settings", async () => {
		const { ctx, w, ch } = await mountChannel({
			type: "slack",
			name: "ops",
			primary: "",
			model: "a/m",
		});
		expect(
			w.get('[data-testid="channel-tab-settings"]').attributes("aria-selected"),
		).toBe("true");
		expect(w.text()).toContain("type:slack");
		expect(w.text()).toContain("primary help");
		expect(w.text()).toContain("sent to this channel");
		expect(
			w.get('[data-testid="channel-deliver-to"]').attributes("placeholder"),
		).toBe("C1234567890");
		expect(w.get('[data-testid="channel-owner"]').text()).toBe("alpha");

		await w.get('[aria-label="Toggle channel enabled"]').trigger("click");
		expect(ctx.setChannelEnabled).toHaveBeenCalledWith(ch, false);

		comp(w, '[aria-label="Type"]').vm.$emit("update:modelValue", "discord");
		await inputByPlaceholder(w, "primary-placeholder").setValue("bot");
		await w.get('[data-testid="channel-deliver-to"]').setValue("C1");
		expect(ch).toMatchObject({ type: "discord", primary: "bot" });
		expect(ch.deliver_to).toBe("C1");
	});

	it("updates the channel's model, fallback and tool overrides", async () => {
		const { ctx, w, ch } = await mountChannel({ type: "slack", name: "ops" });
		const sel = (placeholder: string) => {
			const s = byStub(w, "ModelSelector").find(
				(x) => x.vm.$attrs.placeholder === placeholder,
			);
			if (!s) throw new Error(`no selector ${placeholder}`);
			return s;
		};
		const model = sel("Default agent model");
		expect(model.vm.$attrs["model-value"]).toBe("");
		model.vm.$emit("update:modelValue", "a/m");
		expect(ch.model).toBe("a/m");
		model.vm.$emit("update:modelValue", "");
		expect(ch.model).toBeUndefined();
		model.vm.$emit("update:modelValue", ["a/m"]);
		expect(ch.model).toBeUndefined();

		const fallbacks = sel("Default agent fallbacks");
		fallbacks.vm.$emit("update:modelValue", ["a/m"]);
		expect(ch.fallbacks).toEqual(["a/m"]);
		fallbacks.vm.$emit("update:modelValue", "a/m");
		expect(ch.fallbacks).toEqual([]);

		const tools = sel("Exclude tools for this channel…");
		tools.vm.$emit("update:modelValue", ["exec"]);
		expect(ch.disabled_tools).toEqual(["exec"]);
		tools.vm.$emit("update:modelValue", null);
		expect(ch.disabled_tools).toEqual([]);

		await w
			.get('[data-testid="channel-tool-permissions-inspect-alpha-0"]')
			.trigger("click");
		expect(ctx.openToolInspectionModal).toHaveBeenCalledWith(
			"channel-title",
			"channel-resolution",
		);
	});

	it("explains a disabled channel", async () => {
		const { w, ch } = await mountChannel({ type: "signal", enabled: false });
		expect(w.text()).toContain("Disabled channels are not started");
		expect(
			w.get('[data-testid="channel-deliver-to"]').attributes("placeholder"),
		).toBe("+15551234567 or group ID");
		expect(w.text()).toContain("sent to this number or group");
		await inputByPlaceholder(w, "+15551234567").setValue("+1555");
		await inputByPlaceholder(w, "127.0.0.1:7583").setValue("127.0.0.1:1");
		expect(ch).toMatchObject({ id: "+1555", url: "127.0.0.1:1" });
	});

	it("clears a slack channel's secrets when switched to signal and flags bad signal fields", async () => {
		const { w, ch } = await mountChannel({
			type: "slack",
			name: "alerts",
			id: "ws-bot",
			url: "xapp-fake",
			token: "xoxb-fake-one",
		});
		expect(w.get('[data-testid="channel-type-help"]').text()).toContain(
			"clears the connection fields",
		);
		comp(w, '[aria-label="Type"]').vm.$emit("update:modelValue", "signal");
		await flushPromises();
		expect(ch).toMatchObject({ type: "signal", name: "alerts" });
		expect(ch.url).toBeUndefined();
		expect(ch.token).toBeUndefined();
		expect(ch.id).toBeUndefined();
		const url = w.get<HTMLInputElement>('[data-testid="channel-signal-url"]');
		expect(url.element.value).toBe("");
		expect(w.find('[data-testid="channel-signal-url-problem"]').exists()).toBe(
			false,
		);

		await w.get('[data-testid="channel-signal-id"]').setValue("ws-bot");
		await url.setValue("xapp-fake");
		expect(w.get('[data-testid="channel-signal-id-problem"]').text()).toContain(
			"E.164",
		);
		expect(
			w.get('[data-testid="channel-signal-url-problem"]').text(),
		).toContain("Slack token");
		expect(url.attributes("aria-invalid")).toBe("true");
	});

	it("edits a discord channel", async () => {
		const { ctx, w, ch } = await mountChannel({ type: "discord" });
		expect(
			w.get('[data-testid="channel-deliver-to"]').attributes("placeholder"),
		).toBe("123456789012345678");
		await inputByPlaceholder(w, "server-bot").setValue("123");
		expect(ch.id).toBe("123");
		const secret = comp(w, '[data-testid="channel-secret-alpha-0-token"]');
		secret.vm.$emit("update:modelValue", "discord-token");
		secret.vm.$emit("add-secret");
		expect(ch.token).toBe("discord-token");
		expect(ctx.openChannelTokenSecretModal).toHaveBeenCalledWith(ch, "token");
		expect(w.text()).not.toContain("Workspace Channels");
	});

	it("falls back to a generic deliver-to placeholder", async () => {
		const { w } = await mountChannel({ type: "matrix" });
		expect(
			w.get('[data-testid="channel-deliver-to"]').attributes("placeholder"),
		).toBe("Conversation ID");
	});

	it("edits the channel's behavior toggles", async () => {
		const { w, ch } = await mountChannel({ type: "slack" });
		await checkboxByLabel(w, "Show typing indicator").setValue(true);
		await checkboxByLabel(w, "Reply to replies").setValue(true);
		await checkboxByLabel(w, "Deliver reactions to agent").setValue(true);
		await inputByPlaceholder(w, "50").setValue("12");
		expect(ch).toMatchObject({
			show_typing: true,
			reply_to_replies: true,
			react_to_emoji: true,
			group_chat_history: 12,
		});
	});

	it("shows Send read receipts only for Signal channels", async () => {
		for (const type of ["slack", "discord"]) {
			const { w } = await mountChannel({ type });
			expect(w.text()).not.toContain("Send read receipts");
		}
		const { w, ch } = await mountChannel({ type: "signal" });
		await checkboxByLabel(w, "Send read receipts").setValue(true);
		expect(ch.send_read_receipts).toBe(true);
	});
});

describe("slack workspace", () => {
	it("edits slack credentials", async () => {
		const { ctx, w, ch } = await mountChannel({ type: "slack" });
		await inputByPlaceholder(w, "workspace-bot").setValue("ws");
		const url = comp(w, '[data-testid="channel-secret-alpha-0-url"]');
		url.vm.$emit("update:modelValue", "xapp-1");
		url.vm.$emit("add-secret");
		const token = comp(w, '[data-testid="channel-secret-alpha-0-token"]');
		token.vm.$emit("update:modelValue", "xoxb-1");
		token.vm.$emit("add-secret");
		await checkboxByLabel(w, "Separate top-level Slack messages").setValue(
			true,
		);
		expect(ch).toMatchObject({
			id: "ws",
			url: "xapp-1",
			token: "xoxb-1",
			separate_top_level_sessions: true,
		});
		expect(ctx.openChannelTokenSecretModal).toHaveBeenCalledWith(ch, "url");
		expect(ctx.openChannelTokenSecretModal).toHaveBeenCalledWith(ch, "token");
	});

	it("browses channels once a bot token is set", async () => {
		const { ctx, w, ch } = await mountChannel({ type: "slack" });
		expect(
			buttonByText(w, "Browse Channels").attributes("disabled"),
		).toBeDefined();
		ch.token = "xoxb-1";
		await flushPromises();
		await buttonByText(w, "Browse Channels").trigger("click");
		expect(ctx.browseSlackChannels).toHaveBeenCalledWith(0, 0, ch);

		const state = ctx.slackWorkspaceState(0, 0);
		state.loading = true;
		await flushPromises();
		expect(buttonByText(w, "Loading…").attributes("disabled")).toBeDefined();
	});

	it("shows a browse error", async () => {
		const { ctx, w } = await mountChannel({ type: "slack" });
		ctx.slackWorkspaceState(0, 0).error = "invalid_auth";
		await flushPromises();
		expect(w.text()).toContain("invalid_auth");
		expect(w.text()).not.toContain("Connected to");
	});

	it("lists the workspace's visible channels", async () => {
		const { ctx, w } = await mountChannel({ type: "slack" });
		ctx.slackWorkspaceState(0, 0).result = {
			team_name: "Acme",
			channels: [
				{
					id: "C1",
					name: "general",
					is_private: true,
					is_member: true,
					num_members: 3,
				},
				{ id: "C2", name: "random" },
			],
		};
		await flushPromises();
		expect(w.text()).toContain("Connected to Acme with 2 visible channels.");
		expect(w.text()).toContain("#general");
		expect(w.text()).toContain("C2");
		expect(w.text()).toContain("Private");
		expect(w.text()).toContain("Joined");
		expect(w.text()).toContain("3 members");
		expect(w.text()).not.toContain("No visible channels");
	});

	it("says when the token sees no channels", async () => {
		const { ctx, w } = await mountChannel({ type: "slack" });
		ctx.slackWorkspaceState(0, 0).result = { channels: [] };
		await flushPromises();
		expect(w.text()).toContain("Connected to Slack with 0 visible channels.");
		expect(w.text()).toContain(
			"No visible channels were returned for this bot token.",
		);
	});
});

describe("allow-from entries", () => {
	it("adds the first entry", async () => {
		const { ctx, w } = await mountChannel({ type: "slack" });
		expect(w.text()).toContain("No entries — all messages will be rejected.");
		await buttonByText(w, "+ Add Entry").trigger("click");
		expect(ctx.addAllowFrom).toHaveBeenCalledWith(0, 0);
	});

	it("flags a blank From and invalid group chat history inline (#3245)", async () => {
		const { w, ch } = await mountChannel({
			type: "signal",
			allow_from: [{ from: "", allowed_groups: "*" }],
			group_chat_history: 2.5,
		});
		const from = w.get('[data-testid="allow-from-from-0-0"]');
		expect(from.attributes("required")).toBeDefined();
		expect(from.attributes("aria-invalid")).toBe("true");
		expect(w.get('[data-testid="allow-from-error-0-0"]').text()).toContain(
			"From is required",
		);
		expect(w.get('[data-testid="group-chat-history-error"]').text()).toBe(
			"Group chat history must be a whole number of at least -1, not 2.5.",
		);

		await from.setValue("*");
		await w.get('[data-testid="group-chat-history"]').setValue("-1");
		expect(ch.group_chat_history).toBe(-1);
		expect(w.find('[data-testid="allow-from-error-0-0"]').exists()).toBe(false);
		expect(w.find('[data-testid="group-chat-history-error"]').exists()).toBe(
			false,
		);
	});

	it("edits an entry", async () => {
		const { ctx, w, ch } = await mountChannel({
			type: "slack",
			allow_from: [{ from: "*", enabled: false }],
		});
		const entry = ch.allow_from[0];
		expect(w.text()).toContain("Entry 1");
		expect(w.text()).toContain("Disabled");
		expect(w.text()).toContain("Disabled entries are ignored");

		await w
			.get('[aria-label="Toggle allow-from entry enabled"]')
			.trigger("click");
		expect(ctx.setAllowFromEnabled).toHaveBeenCalledWith(entry, true);
		await buttonByText(w, "Remove").trigger("click");
		expect(ctx.removeAllowFrom).toHaveBeenCalledWith(0, 0, 0);

		await inputByPlaceholder(w, "*, +15551234567").setValue("+1");
		await inputByPlaceholder(
			w,
			"Leave empty for DMs only, * for any group",
		).setValue("*");
		await inputByPlaceholder(w, "@bot, !help").trigger("change");
		expect(ctx.setEntryMentionPrefixes).toHaveBeenCalled();
		await inputByPlaceholder(w, "!, /").trigger("change");
		expect(ctx.setEntryExcludePrefixes).toHaveBeenCalled();
		await checkboxByLabel(w, "Respond to @mentions").setValue(true);
		expect(entry).toMatchObject({
			from: "+1",
			allowed_groups: "*",
			respond_to_mentions: true,
		});
	});

	it("switches between group-only and DM mention prefixes", async () => {
		const { w, ch } = await mountChannel({
			type: "slack",
			allow_from: [{ from: "*" }],
		});
		const entry = ch.allow_from[0];
		expect(w.text()).toContain("Enabled");
		const groupOnly = () => checkboxByLabel(w, "Group chats only");
		const dms = () => checkboxByLabel(w, "Require mention prefix in");
		expect((groupOnly().element as HTMLInputElement).checked).toBe(true);
		expect((dms().element as HTMLInputElement).checked).toBe(false);

		await groupOnly().setValue(false);
		expect(entry.mention_prefix_group_only).toBe(false);
		await groupOnly().setValue(true);
		expect(entry.mention_prefix_group_only).toBeUndefined();
		await dms().setValue(true);
		expect(entry.mention_prefix_group_only).toBe(false);
		await dms().setValue(false);
		expect(entry.mention_prefix_group_only).toBeUndefined();
	});

	it("updates the entry's model and fallback overrides", async () => {
		const { w, ch } = await mountChannel({
			type: "slack",
			allow_from: [{ from: "*" }],
		});
		const entry = ch.allow_from[0];
		// The channel's selectors come first; the entry's follow them.
		const models = byStub(w, "ModelSelector").filter(
			(s) => s.vm.$attrs.placeholder === "Default agent model",
		);
		const fallbacks = byStub(w, "ModelSelector").filter(
			(s) => s.vm.$attrs.placeholder === "Default agent fallbacks",
		);
		const model = models[1];
		model.vm.$emit("update:modelValue", "a/m");
		expect(entry.model).toBe("a/m");
		model.vm.$emit("update:modelValue", "");
		expect(entry.model).toBeUndefined();
		model.vm.$emit("update:modelValue", 3);
		expect(entry.model).toBeUndefined();
		fallbacks[1].vm.$emit("update:modelValue", ["a/m"]);
		expect(entry.fallbacks).toEqual(["a/m"]);
		fallbacks[1].vm.$emit("update:modelValue", "x");
		expect(entry.fallbacks).toEqual([]);
	});

	it("restricts an entry's tools", async () => {
		const { ctx, w, ch } = await mountChannel({
			type: "slack",
			allow_from: [{ from: "*", tools: [] }],
		});
		const entry = ch.allow_from[0];
		// The agent-wide "Restrict tools" stays mounted, hidden, first.
		const restrict = checkboxByLabel(w, "Restrict tools", 1);
		expect((restrict.element as HTMLInputElement).checked).toBe(true);
		await restrict.setValue(false);
		expect(ctx.setEntryToolRestriction).toHaveBeenCalledWith(entry, false);

		await w
			.get('[data-testid="entry-tool-permissions-inspect-alpha-0-0"]')
			.trigger("click");
		expect(ctx.openToolInspectionModal).toHaveBeenCalledWith(
			"entry-title",
			"entry-resolution",
		);

		const groups = w
			.findAll("label")
			.filter((l) => l.text().startsWith("cat:"))
			.map((l) => l.get('input[type="checkbox"]'));
		expect(groups).toHaveLength(2);
		expect(groups[1].attributes("disabled")).toBeDefined();
		expect(groups[0].attributes("disabled")).toBeUndefined();
		await groups[0].setValue(true);
		expect(ctx.toggleEntryCategory).toHaveBeenCalledWith(entry, "files", true);

		const write = w.get(
			'[data-testid="entry-tool-checkbox-alpha-0-0-file_write"]',
		);
		expect((write.element as HTMLInputElement).checked).toBe(true);
		await write.setValue(false);
		expect(ctx.toggleEntryTool).toHaveBeenCalledWith(
			entry,
			"file_write",
			false,
		);
		expect(
			w
				.get('[data-testid="entry-tool-checkbox-alpha-0-0-exec"]')
				.attributes("disabled"),
		).toBeDefined();
	});

	it("warns when an entry's restriction allows no tools", async () => {
		const { w } = await mountChannel({
			type: "slack",
			allow_from: [
				{ from: "*", tools: [], restrict_tools: [] },
				{ from: "U1", tools: [], restrict_tools: ["file_write"] },
				{ from: "U2" },
			],
		});
		const none = (ei: number) =>
			w.find(`[data-testid="entry-tool-none-alpha-0-${ei}"]`);
		expect(none(0).text()).toContain(
			"No tools selected: senders matching this entry get no tools.",
		);
		expect(none(1).exists()).toBe(false);
		expect(none(2).exists()).toBe(false);
	});

	it("says when no tools could be listed for an entry", async () => {
		const { w } = await mountChannel(
			{ type: "slack", allow_from: [{ from: "*", tools: [] }] },
			{ toolGroupEntries: [] },
		);
		expect(w.text()).toContain(
			"No tools found. The server may not be reachable.",
		);
	});
});

async function mountTask(task: Obj, over: Obj = {}) {
	const agent: Obj = { name: "alpha", tasks: [task] };
	const ctx = makeCtx([agent], {
		selectedAgentSubtab: "tasks",
		onAgentSettingsPage: false,
		...over,
	});
	ctx.selectedTask = ctx.draft.agents[0].tasks[0];
	const w = await mountTab(ctx);
	return { ctx, w, task: ctx.selectedTask };
}

describe("tasks page", () => {
	it("shows the overview at the tasks root", async () => {
		const ctx = makeCtx([{ name: "alpha" }], {
			selectedAgentSubtab: "tasks",
			tasksRoot: true,
		});
		const w = await mountTab(ctx);
		const overview = byStub(w, "TasksOverview");
		expect(overview).toHaveLength(1);
		expect(overview[0].vm.$attrs.agent).toBe("alpha");
	});

	it("asks to pick a task when none is open", async () => {
		const ctx = makeCtx([{ name: "alpha" }], { selectedAgentSubtab: "tasks" });
		const w = await mountTab(ctx);
		expect(w.text()).toContain("Select a task to edit.");
		expect(w.find('[data-testid="task-danger-zone"]').exists()).toBe(false);
	});

	it("edits a scheduled prompt task", async () => {
		fakes.store.config = {
			agents: [{ name: "alpha", tasks: [{ name: "daily", script: "s" }] }],
		};
		const { ctx, w, task } = await mountTask({
			name: "daily",
			type: "prompt",
			trigger: "0 9 * * *",
			prompt: "hi",
		});
		expect(w.findAll('[data-stub="PausedChip"]')).toHaveLength(0);
		expect(w.text()).toContain("Defined in: aviary.yaml");
		expect(w.text()).toContain("prompt");

		await w.get('[aria-label="Toggle task enabled"]').trigger("click");
		expect(ctx.setSelectedTaskEnabled).toHaveBeenCalledWith(false);

		const name = inputByPlaceholder(w, "daily-briefing");
		await name.trigger("focus");
		await name.trigger("blur");
		expect(ctx.onTaskNameFocus).toHaveBeenCalled();
		expect(ctx.onTaskNameBlur).toHaveBeenCalled();
		await name.setValue("weekly");
		expect(task.name).toBe("weekly");

		const typeSelect = byStub(w, "AppSelect").find(
			(s) => s.vm.$attrs["aria-label"] === "Task type",
		);
		typeSelect?.vm.$emit("update:modelValue", "script");
		expect(task.type).toBe("script");
		task.type = "prompt";

		const trigger = byStub(w, "TriggerEditor")[0];
		expect(trigger.vm.$attrs["model-value"]).toBe("0 9 * * *");
		trigger.vm.$emit("update:modelValue", "0 10 * * *");
		expect(ctx.setTaskTrigger).toHaveBeenCalledWith(task, "0 10 * * *");

		await inputByPlaceholder(w, "./docs/**/*.md").setValue("./x");
		expect(task.watch).toBe("./x");

		const sendVia = comp(w, '[data-testid="task-send-via"]');
		expect(sendVia.vm.$attrs.options).toEqual([
			{ value: "", label: "silent" },
			{ value: "codeloop", label: "Code Loop" },
		]);
		sendVia.vm.$emit("update:modelValue", "codeloop");
		expect(ctx.setTaskChannelSelection).toHaveBeenCalledWith(task, "codeloop");
		expect(byStub(w, "CodeLoopJobSelect")).toHaveLength(0);
		expect(byStub(w, "SessionSelect")).toHaveLength(0);
		expect(w.find('[data-testid="task-model"]').exists()).toBe(false);
	});

	it("wires the prompt section for a scheduled prompt", async () => {
		fakes.store.config = {
			agents: [{ name: "alpha", tasks: [{ name: "daily", script: "s" }] }],
		};
		const { w, task } = await mountTask({
			name: "daily",
			trigger: "0 9 * * *",
			precompile: true,
		});
		const section = byStub(w, "TaskPromptSection")[0];
		const attrs = section.vm.$attrs;
		expect(attrs).toMatchObject({
			prompt: "",
			type: "prompt",
			target: "",
			project: "",
			trigger: "0 9 * * *",
			"trigger-type": "schedule",
			"show-precompile": true,
			precompile: true,
			"show-model": false,
			model: "",
		});
		expect(attrs["precompile-help"]).toContain("Compile a deterministic");
		expect(attrs["saved-task"]).toEqual({ name: "daily", script: "s" });
		section.vm.$emit("update:prompt", "new prompt");
		section.vm.$emit("update:precompile", false);
		section.vm.$emit("update:model", "a/m");
		expect(task).toMatchObject({
			prompt: "new prompt",
			precompile: false,
			model: "a/m",
		});
		section.vm.$emit("update:model", "");
		expect(task.model).toBeUndefined();
	});

	it("wires the prompt section for a workflow script", async () => {
		const { w } = await mountTask({
			name: "flow",
			type: "script",
			trigger: "message",
			enabled: false,
		});
		expect(w.findAll('[data-stub="PausedChip"]')).toHaveLength(1);
		expect(w.find(".bg-purple-100").text()).toBe("script");
		const attrs = byStub(w, "TaskPromptSection")[0].vm.$attrs;
		expect(attrs).toMatchObject({
			trigger: null,
			"trigger-type": "message",
			"show-precompile": false,
			"show-model": true,
			"precompile-help": "",
			"saved-task": undefined,
		});
	});

	it("picks a Code Loop job target", async () => {
		const { ctx, w, task } = await mountTask({
			name: "t",
			channel: "codeloop",
			target: "job-1",
		});
		const select = byStub(w, "CodeLoopJobSelect")[0];
		expect(select.vm.$attrs["model-value"]).toBe("job-1");
		select.vm.$emit("update:modelValue", "job-2");
		expect(ctx.setSelectedTaskTarget).toHaveBeenCalledWith(task, "job-2");
	});

	it("picks a session target", async () => {
		const { ctx, w, task } = await mountTask({
			name: "t",
			channel: "session",
			target: "s1",
		});
		const select = byStub(w, "SessionSelect")[0];
		expect(select.vm.$attrs.agent).toBe("alpha");
		select.vm.$emit("update:modelValue", "s2");
		expect(ctx.setSelectedTaskTarget).toHaveBeenCalledWith(task, "s2");
	});

	it("edits a project task", async () => {
		fakes.store.config = {
			agents: [{ name: "alpha", projects: [{ target: "o/a" }] }],
		};
		const { w, task } = await mountTask({
			name: "nightly",
			type: "project",
			project: "o/a",
		});
		expect(w.find(".bg-emerald-100").text()).toBe("project");
		expect(w.find('input[placeholder="./docs/**/*.md"]').exists()).toBe(false);
		const project = byStub(w, "AppCombobox")[0];
		expect(project.vm.$attrs.options).toEqual([
			{ value: "o/a", label: "o/a" },
			{ value: "o/b", label: "o/b" },
		]);
		expect(
			w.get('[data-testid="task-project-schedule-link"]').attributes("href"),
		).toBe("/agents/alpha/projects/o%2Fa?state=scheduled");
		project.vm.$emit("update:modelValue", "o/b");
		expect(task.project).toBe("o/b");

		const model = w
			.get('[data-testid="task-model"]')
			.findComponent({ name: "ModelSelector" });
		model.vm.$emit("update:modelValue", "a/m");
		expect(task.model).toBe("a/m");
		model.vm.$emit("update:modelValue", "");
		expect(task.model).toBeUndefined();
		// Several models are a list balanced per run (#2718).
		model.vm.$emit("update:modelValue", ["a/m", "b/n"]);
		expect(task.model).toEqual(["a/m", "b/n"]);

		const notify = w
			.get('[data-testid="task-notify-on-finish"]')
			.findComponent({ name: "AppSelect" });
		expect(notify.vm.$attrs["model-value"]).toBe("inherit");
		notify.vm.$emit("update:modelValue", "always");
		expect(task.notify_on_finish).toBe("always");
		notify.vm.$emit("update:modelValue", "never");
		expect(task.notify_on_finish).toBe("never");
		notify.vm.$emit("update:modelValue", "inherit");
		expect(task.notify_on_finish).toBeUndefined();
	});

	it("links an unowned project task to its watch", async () => {
		const { w } = await mountTask({ name: "n", type: "project", project: "" });
		expect(w.find('[data-testid="task-project-schedule-link"]').exists()).toBe(
			false,
		);
	});

	it("moves a task to its own file and removes it", async () => {
		const { ctx, w } = await mountTask({ name: "daily" });
		const move = buttonByText(w, "Move to File");
		expect(move.attributes("title")).toContain("Move this task out");
		await move.trigger("click");
		expect(ctx.moveTaskToFile).toHaveBeenCalledWith(0, 0, "alpha", "daily");

		const zone = w.get('[data-testid="task-danger-zone"]');
		expect(zone.text()).not.toContain("definition file");
		await buttonByText(w, "Remove Task").trigger("click");
		expect(fakes.openItemDialog).toHaveBeenCalledWith({
			kind: "task",
			agent: "alpha",
			mode: "delete",
			name: "daily",
		});
	});

	it("cannot move an unnamed task", async () => {
		const { ctx, w } = await mountTask({ name: "" }, { selectedTaskIdx: null });
		const move = buttonByText(w, "Move to File");
		expect(move.attributes("disabled")).toBeDefined();
		expect(move.attributes("title")).toBe("Task must have a name to be moved");
		(move.element as HTMLButtonElement).disabled = false;
		await move.trigger("click");
		expect(ctx.moveTaskToFile).toHaveBeenCalledWith(0, 0, "alpha", "");
		expect(w.find('[data-testid="task-danger-zone"]').exists()).toBe(false);
	});

	it("names the definition file of a file-backed task", async () => {
		const { w } = await mountTask({ name: "daily", from_file: true });
		expect(w.findAll("button").some((b) => b.text() === "Move to File")).toBe(
			false,
		);
		expect(w.get('[data-testid="task-danger-zone"]').text()).toContain(
			"including its definition file tasks/x.md",
		);
	});
});
