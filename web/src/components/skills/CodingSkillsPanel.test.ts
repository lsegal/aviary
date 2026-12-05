// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { reactive } from "vue";
import type { AppConfig } from "../../stores/settings";
import CodingSkillsPanel from "./CodingSkillsPanel.vue";

// #2359: the coding-skills panel lists each skill's install state per CLI,
// installs or updates skills through MCP, and saves its two settings.

const mcp = vi.hoisted(() => ({ callTool: vi.fn() }));

vi.mock("../../composables/useMCP", () => ({
	useMCP: () => ({ callTool: mcp.callTool }),
}));

const settings = vi.hoisted(() => ({
	store: null as unknown as {
		config: AppConfig | null;
		fetchConfig: ReturnType<typeof vi.fn>;
		saveConfig: ReturnType<typeof vi.fn>;
	},
}));

vi.mock("../../stores/settings", () => ({
	useSettingsStore: () => settings.store,
}));

function statusPayload(overrides: Record<string, unknown> = {}) {
	return {
		version: "v1.2.0",
		source: "acme/skills",
		release: true,
		outdated: 1,
		clis: [
			{ id: "codex", name: "Codex", target: "codex" },
			{ id: "claude", name: "Claude Code", target: "claude-code" },
		],
		skills: [
			{
				name: "gh-fix",
				summary: "Fixes an issue",
				run_by_projects: true,
				installs: [
					{
						cli: "codex",
						installed: true,
						current: false,
						version: "v1.1.0",
						path: "/skills/codex/gh-fix",
					},
					{ cli: "claude", installed: false, current: false },
				],
			},
			{
				name: "gh-create",
				summary: "Files an issue",
				run_by_projects: false,
				installs: [
					{ cli: "codex", installed: true, current: true },
					{ cli: "claude", installed: true, current: true, version: "v1.2.0" },
				],
			},
		],
		...overrides,
	};
}

let listResponses: Array<string | Error>;
let installResponse: string | Error;
let wrapper: VueWrapper | undefined;

beforeEach(() => {
	listResponses = [JSON.stringify(statusPayload())];
	installResponse = JSON.stringify({ installed: ["gh-fix"] });
	settings.store = reactive({
		config: { coding_skills: {} } as AppConfig | null,
		fetchConfig: vi.fn(),
		saveConfig: vi.fn(),
	});
	mcp.callTool.mockReset();
	mcp.callTool.mockImplementation(async (name: string) => {
		const response =
			name === "coding_skills_list"
				? listResponses.length > 1
					? listResponses.shift()
					: listResponses[0]
				: installResponse;
		if (response instanceof Error) throw response;
		return response;
	});
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

async function mountPanel() {
	wrapper = mount(CodingSkillsPanel);
	await flushPromises();
	return wrapper;
}

function button(w: VueWrapper, text: string) {
	const found = w.findAll("button").find((b) => b.text() === text);
	if (!found) throw new Error(`no button "${text}"`);
	return found;
}

describe("CodingSkillsPanel", () => {
	it("renders each skill's install state per CLI", async () => {
		const w = await mountPanel();

		expect(mcp.callTool).toHaveBeenCalledWith("coding_skills_list");
		expect(settings.store.fetchConfig).not.toHaveBeenCalled();
		expect(w.text()).toContain("acme/skills");
		expect(w.findAll("th").map((th) => th.text())).toEqual([
			"Skill",
			"Codex",
			"Claude Code",
		]);
		expect(w.text()).not.toContain("development build");

		const outdated = w.get('[data-testid="coding-skill-gh-fix-codex"]');
		expect(outdated.text()).toContain("v1.1.0");
		expect(outdated.text()).toContain("Update to v1.2.0");
		expect(outdated.get("[title]").attributes("title")).toBe(
			"/skills/codex/gh-fix",
		);
		expect(
			w.get('[data-testid="coding-skill-gh-fix-claude"]').text(),
		).toContain("Not installed");

		const current = w.get('[data-testid="coding-skill-gh-create-codex"]');
		expect(current.text()).toContain("Older copy");
		expect(current.find("button").exists()).toBe(false);
		expect(w.get('[data-testid="coding-skill-gh-fix"]').text()).toContain(
			"run by Code Loop",
		);
		expect(w.get('[data-testid="coding-skill-gh-create"]').text()).toContain(
			"you run it",
		);

		const updateAll = w.get('[data-testid="coding-skills-update-all"]');
		expect(updateAll.text()).toBe("Update all (1)");
		expect(updateAll.attributes("disabled")).toBeUndefined();
		expect(w.text()).toContain(
			"npx skills add acme/skills@gh-fix --global --agent codex -y",
		);
	});

	it("warns on development builds and when no CLI is on the PATH", async () => {
		listResponses = [
			JSON.stringify(
				statusPayload({ release: false, clis: [], skills: [], outdated: 0 }),
			),
		];
		const w = await mountPanel();

		expect(w.text()).toContain("This is a development build");
		expect(w.text()).toContain("No CLI providers were found on the PATH");
		expect(w.find("table").exists()).toBe(false);
		expect(
			w.get('[data-testid="coding-skills-update-all"]').attributes("disabled"),
		).toBeDefined();
		expect(w.text()).toContain(
			"npx skills add acme/skills@gh-fix --global --agent claude-code -y",
		);
	});

	it("fetches the config when the store has none and shows load errors", async () => {
		settings.store.config = null;
		listResponses = [new Error("list failed")];
		const w = await mountPanel();

		expect(settings.store.fetchConfig).toHaveBeenCalledTimes(1);
		expect(w.text()).toContain("list failed");
		expect(w.text()).toContain("lsegal/aviary");
		expect(w.text()).toContain(
			"npx skills add lsegal/aviary@gh-fix --global --agent claude-code -y",
		);
		expect(w.text()).toContain("Check for updates");
	});

	it("shows non-Error load failures as text", async () => {
		listResponses = ["not json"];
		mcp.callTool.mockRejectedValueOnce("boom");
		const w = await mountPanel();

		expect(w.text()).toContain("boom");
	});

	it("shows the skeleton while loading and reloads on Check for updates", async () => {
		let resolve: (value: string) => void = () => {};
		mcp.callTool.mockImplementationOnce(
			() => new Promise<string>((r) => (resolve = r)),
		);
		wrapper = mount(CodingSkillsPanel);
		await flushPromises();

		expect(wrapper.text()).toContain("Checking...");
		expect(wrapper.find("table").exists()).toBe(false);
		resolve(JSON.stringify(statusPayload()));
		await flushPromises();
		expect(wrapper.find("table").exists()).toBe(true);

		await button(wrapper, "Check for updates").trigger("click");
		await flushPromises();
		expect(mcp.callTool).toHaveBeenCalledTimes(2);
	});

	it("updates one outdated skill and reports what was installed", async () => {
		const w = await mountPanel();
		let resolve: (value: string) => void = () => {};
		mcp.callTool.mockImplementationOnce(
			() => new Promise<string>((r) => (resolve = r)),
		);

		await button(w, "Update to v1.2.0").trigger("click");
		expect(mcp.callTool).toHaveBeenLastCalledWith("coding_skills_install", {
			skill: "gh-fix",
			cli: "codex",
		});
		expect(
			w.get('[data-testid="coding-skill-gh-fix-codex"] button').text(),
		).toBe("Updating...");
		expect(
			w.get('[data-testid="coding-skills-update-all"]').attributes("disabled"),
		).toBeDefined();

		resolve(JSON.stringify({ installed: ["gh-fix"] }));
		await flushPromises();
		expect(w.text()).toContain("Installed gh-fix.");
		expect(mcp.callTool).toHaveBeenLastCalledWith("coding_skills_list");
	});

	it("installs a missing skill for one CLI", async () => {
		const w = await mountPanel();
		let resolve: (value: string) => void = () => {};
		mcp.callTool.mockImplementationOnce(
			() => new Promise<string>((r) => (resolve = r)),
		);

		await button(w, "Install").trigger("click");
		expect(mcp.callTool).toHaveBeenLastCalledWith("coding_skills_install", {
			skill: "gh-fix",
			cli: "claude",
		});
		expect(
			w.get('[data-testid="coding-skill-gh-fix-claude"] button').text(),
		).toBe("Installing...");

		resolve(JSON.stringify({ installed: ["gh-fix", "gh-create"] }));
		await flushPromises();
		expect(w.text()).toContain("Installed gh-fix, gh-create.");
	});

	it("updates all outdated skills and reports when nothing changed", async () => {
		const w = await mountPanel();
		let resolve: (value: string) => void = () => {};
		mcp.callTool.mockImplementationOnce(
			() => new Promise<string>((r) => (resolve = r)),
		);

		await w.get('[data-testid="coding-skills-update-all"]').trigger("click");
		expect(w.get('[data-testid="coding-skills-update-all"]').text()).toBe(
			"Updating...",
		);
		resolve(JSON.stringify({ installed: [] }));
		await flushPromises();

		expect(mcp.callTool).toHaveBeenCalledWith("coding_skills_install", {
			update_only: true,
		});
		expect(w.text()).toContain("Everything is already up to date.");
	});

	it("reloads the list after a failed install and shows the error", async () => {
		const w = await mountPanel();
		installResponse = new Error("npx failed");
		await button(w, "Install").trigger("click");
		await flushPromises();
		expect(w.text()).not.toContain("Installed");
		expect(w.text()).toContain("npx failed");
		expect(mcp.callTool).toHaveBeenLastCalledWith("coding_skills_list");
		expect(button(w, "Install").attributes("disabled")).toBeUndefined();

		mcp.callTool.mockRejectedValueOnce("plain failure");
		await button(w, "Install").trigger("click");
		await flushPromises();
		expect(w.text()).not.toContain("Installed");
		expect(w.text()).toContain("plain failure");
		expect(w.text()).not.toContain("npx failed");
		expect(mcp.callTool).toHaveBeenLastCalledWith("coding_skills_list");

		await button(w, "Check for updates").trigger("click");
		await flushPromises();
		expect(w.text()).not.toContain("plain failure");
	});

	it("shows both errors when the reload after a failed install fails", async () => {
		const w = await mountPanel();
		installResponse = new Error("npx failed");
		listResponses = [new Error("list failed")];
		await button(w, "Install").trigger("click");
		await flushPromises();
		expect(w.text()).toContain("npx failed");
		expect(w.text()).toContain("list failed");
	});

	it("shows a reload failure after a successful install", async () => {
		const w = await mountPanel();
		listResponses = [new Error("list failed")];
		await button(w, "Install").trigger("click");
		await flushPromises();
		expect(w.text()).toContain("list failed");
	});

	it("reflects and saves the auto-update settings", async () => {
		settings.store.config = {
			coding_skills: { auto_update: false },
			other: "kept",
		} as unknown as AppConfig;
		const w = await mountPanel();

		const autoUpdate = w.get('[data-testid="coding-skills-auto-update"]');
		const installNew = w.get('[data-testid="coding-skills-install-new"]');
		expect((autoUpdate.element as HTMLInputElement).checked).toBe(false);
		expect((installNew.element as HTMLInputElement).checked).toBe(true);

		await autoUpdate.setValue(true);
		await flushPromises();
		expect(settings.store.saveConfig).toHaveBeenLastCalledWith({
			coding_skills: { auto_update: true },
			other: "kept",
		});

		await installNew.setValue(false);
		await flushPromises();
		expect(settings.store.saveConfig).toHaveBeenLastCalledWith({
			coding_skills: { auto_update: false, install_new_clis: false },
			other: "kept",
		});
	});

	it("disables the settings while saving and shows save errors", async () => {
		const w = await mountPanel();
		let reject: (reason: unknown) => void = () => {};
		settings.store.saveConfig.mockImplementationOnce(
			() => new Promise((_, r) => (reject = r)),
		);

		const autoUpdate = w.get('[data-testid="coding-skills-auto-update"]');
		await autoUpdate.setValue(false);
		await flushPromises();
		expect(autoUpdate.attributes("disabled")).toBeDefined();

		reject(new Error("save failed"));
		await flushPromises();
		expect(autoUpdate.attributes("disabled")).toBeUndefined();
		expect(w.text()).toContain("save failed");

		settings.store.saveConfig.mockRejectedValueOnce("denied");
		await autoUpdate.setValue(true);
		await flushPromises();
		expect(w.text()).toContain("denied");
	});

	it("fetches the config before saving and skips saving when none loads", async () => {
		const w = await mountPanel();
		settings.store.config = null;
		settings.store.fetchConfig.mockImplementationOnce(async () => {
			settings.store.config = {} as AppConfig;
		});

		await w.get('[data-testid="coding-skills-install-new"]').setValue(false);
		await flushPromises();
		expect(settings.store.fetchConfig).toHaveBeenCalledTimes(1);
		expect(settings.store.saveConfig).toHaveBeenLastCalledWith({
			coding_skills: { install_new_clis: false },
		});

		settings.store.config = null;
		settings.store.saveConfig.mockClear();
		await w.get('[data-testid="coding-skills-auto-update"]').setValue(false);
		await flushPromises();
		expect(settings.store.fetchConfig).toHaveBeenCalledTimes(2);
		expect(settings.store.saveConfig).not.toHaveBeenCalled();
	});
});
