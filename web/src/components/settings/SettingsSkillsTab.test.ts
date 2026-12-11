// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { reactive } from "vue";
import { settingsViewContextKey } from "./context";
import SettingsSkillsTab from "./SettingsSkillsTab.vue";

interface SchemaEntry {
	type?: string;
	title?: string;
	placeholder?: string;
	description?: unknown;
}

interface InstalledSkill {
	name: string;
	description?: string;
	path: string;
	source: string;
	error?: string;
	warnings?: string[];
	settings_schema?: { properties?: Record<string, SchemaEntry> };
}

interface SkillConfig {
	enabled?: boolean;
	settings?: Record<string, unknown>;
}

let wrapper: VueWrapper | null = null;

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

// A stand-in for the context SettingsView provides, with the same skill
// helpers so the tab's inputs read and write a real config draft.
function makeContext(
	skills: InstalledSkill[],
	configs: Record<string, SkillConfig> = {},
	extra: Record<string, unknown> = {},
) {
	const ctx = reactive({
		activeTab: "skills",
		installedSkills: skills,
		skillsLoading: false,
		skills: configs,
		loadInstalledSkills: vi.fn(),
		skillConfig(name: string): SkillConfig {
			if (!ctx.skills[name]) ctx.skills[name] = { settings: {} };
			return ctx.skills[name];
		},
		skillSettingEntries: (skill: InstalledSkill) =>
			Object.entries(skill.settings_schema?.properties ?? {}),
		skillSettingInputKind: (schema: SchemaEntry) =>
			schema.type === "array" ? "array" : "string",
		skillSettingLabel: (key: string, schema: SchemaEntry) =>
			schema.title || key.replaceAll("_", " "),
		skillSettingPlaceholder: (schema: SchemaEntry) => schema.placeholder || "",
		skillStringSetting(name: string, key: string) {
			const value = ctx.skillConfig(name).settings?.[key];
			return typeof value === "string" ? value : "";
		},
		setSkillStringSetting(name: string, key: string, event: Event) {
			const value = (event.target as HTMLInputElement).value;
			ctx.skillConfig(name).settings = {
				...ctx.skillConfig(name).settings,
				[key]: value,
			};
		},
		skillArraySetting(name: string, key: string) {
			const value = ctx.skillConfig(name).settings?.[key];
			return Array.isArray(value) ? value.join(", ") : "";
		},
		setSkillArraySetting(name: string, key: string, event: Event) {
			const values = (event.target as HTMLInputElement).value
				.split(",")
				.map((v) => v.trim())
				.filter(Boolean);
			ctx.skillConfig(name).settings = {
				...ctx.skillConfig(name).settings,
				[key]: values,
			};
		},
		...extra,
	});
	return ctx;
}

async function mountTab(ctx: ReturnType<typeof makeContext>) {
	wrapper = mount(SettingsSkillsTab, {
		attachTo: document.body,
		global: {
			provide: { [settingsViewContextKey as symbol]: ctx },
			stubs: { CodingSkillsPanel: true },
		},
	});
	await flushPromises();
	return wrapper;
}

const SKILLS: InstalledSkill[] = [
	{
		name: "zeta",
		description: "Zeta helper",
		path: "/skills/zeta",
		source: "builtin",
	},
	{ name: "alpha", path: "/disk/alpha", source: "disk" },
	{
		name: "beta",
		description: "Talks to Notion",
		path: "/skills/beta",
		source: "builtin",
	},
];

const skillNames = (w: VueWrapper) => w.findAll("h4").map((h) => h.text());
const stat = (w: VueWrapper, index: number) =>
	w.findAll('[data-testid="skill-stats"] p.text-3xl')[index].text();
const filterButton = (w: VueWrapper, group: string, label: string) => {
	const button = w
		.findAll(`[role="group"][aria-label="${group}"] button`)
		.find((b) => b.text() === label);
	if (!button) throw new Error(`no ${group} filter ${label}`);
	return button;
};

describe("SettingsSkillsTab", () => {
	it("throws without the settings view context", () => {
		const errors = vi.spyOn(console, "warn").mockImplementation(() => {});
		expect(() => mount(SettingsSkillsTab)).toThrow(
			"Settings view context is not available.",
		);
		errors.mockRestore();
	});

	it("shows the empty state and refreshes on demand", async () => {
		const ctx = makeContext([]);
		const w = await mountTab(ctx);

		expect(w.text()).toContain("No installed skills found.");
		expect(w.find('[data-testid="skill-filters"]').exists()).toBe(false);
		expect(stat(w, 0)).toBe("0");
		expect(w.text()).toContain("npx skills find notion");
		expect(w.findComponent({ name: "CodingSkillsPanel" }).exists()).toBe(true);

		const refresh = w.findAll("button").find((b) => b.text() === "Refresh");
		await refresh?.trigger("click");
		expect(ctx.loadInstalledSkills).toHaveBeenCalledTimes(1);
	});

	it("disables the refresh button while skills load", async () => {
		const w = await mountTab(makeContext([], {}, { skillsLoading: true }));
		const button = w.findAll("button").find((b) => b.text() === "Refreshing…");
		expect(button?.attributes("disabled")).toBeDefined();
	});

	it("lists enabled skills first, then by name, with counts", async () => {
		const w = await mountTab(
			makeContext(SKILLS, { zeta: { enabled: true, settings: {} } }),
		);

		expect(skillNames(w)).toEqual(["zeta", "alpha", "beta"]);
		expect([stat(w, 0), stat(w, 1), stat(w, 2)]).toEqual(["3", "1", "3"]);
		expect(w.text()).toContain("Zeta helper");
		expect(w.text()).toContain("/disk/alpha");
		const badges = w.findAll("span.rounded-full.px-2").map((s) => s.text());
		expect(badges).toContain("enabled");
		expect(badges).toContain("disabled");
	});

	it("shows load errors and name collisions on the skill", async () => {
		const w = await mountTab(
			makeContext([
				{
					name: "broken",
					path: "/disk/broken/SKILL.md",
					source: "disk",
					error: "invalid frontmatter: yaml: line 1",
				},
				{
					name: "himalaya",
					path: "/disk/notes/SKILL.md",
					source: "disk",
					warnings: ["overrides builtin himalaya; keeps its runtime tool"],
				},
			]),
		);

		expect(w.get('[data-testid="skill-error"]').text()).toBe(
			"Failed to load: invalid frontmatter: yaml: line 1",
		);
		expect(w.get('[data-testid="skill-warnings"]').text()).toBe(
			"overrides builtin himalaya; keeps its runtime tool",
		);
		const boxes = w.findAll('input[type="checkbox"]');
		expect(boxes[0].attributes("disabled")).toBeDefined();
		expect(boxes[1].attributes("disabled")).toBeUndefined();
	});

	it("toggles a skill through its Enabled checkbox", async () => {
		const ctx = makeContext(SKILLS);
		const w = await mountTab(ctx);

		const checkbox = w.findAll('input[type="checkbox"]')[0];
		await checkbox.setValue(true);
		expect(ctx.skills.alpha.enabled).toBe(true);
		expect(stat(w, 1)).toBe("1");
		expect(skillNames(w)[0]).toBe("alpha");
	});

	it("filters by status and source", async () => {
		const w = await mountTab(
			makeContext(SKILLS, { beta: { enabled: true, settings: {} } }),
		);

		await filterButton(w, "Status", "Enabled").trigger("click");
		expect(skillNames(w)).toEqual(["beta"]);
		expect(
			filterButton(w, "Status", "Enabled").attributes("aria-pressed"),
		).toBe("true");
		expect(filterButton(w, "Status", "All").attributes("aria-pressed")).toBe(
			"false",
		);

		await filterButton(w, "Status", "Disabled").trigger("click");
		expect(skillNames(w)).toEqual(["alpha", "zeta"]);

		await filterButton(w, "Source", "Disk").trigger("click");
		expect(skillNames(w)).toEqual(["alpha"]);

		await filterButton(w, "Status", "All").trigger("click");
		await filterButton(w, "Source", "Built-in").trigger("click");
		expect(skillNames(w)).toEqual(["beta", "zeta"]);

		await filterButton(w, "Source", "Any Source").trigger("click");
		expect(skillNames(w)).toHaveLength(3);
	});

	it("searches name, description and path, and reports no matches", async () => {
		const w = await mountTab(makeContext(SKILLS));
		const search = w.find('input[name="skill-search"]');

		await search.setValue("  NOTION ");
		expect(skillNames(w)).toEqual(["beta"]);

		await search.setValue("/disk/");
		expect(skillNames(w)).toEqual(["alpha"]);

		await search.setValue("ZETA");
		expect(skillNames(w)).toEqual(["zeta"]);

		await search.setValue("nothing-like-this");
		expect(skillNames(w)).toEqual([]);
		expect(w.text()).toContain("No skills match.");
		expect(stat(w, 2)).toBe("0");
	});

	it("renders and edits string and array settings from the schema", async () => {
		const skill: InstalledSkill = {
			name: "notion",
			path: "/skills/notion",
			source: "disk",
			settings_schema: {
				properties: {
					api_key: {
						type: "string",
						title: "API key",
						placeholder: "secret_…",
						description: "Your integration token",
					},
					allowed_pages: { type: "array", description: 42 },
				},
			},
		};
		const ctx = makeContext([skill], {
			notion: { settings: { api_key: "k1", allowed_pages: ["a", "b"] } },
		});
		const w = await mountTab(ctx);

		const labels = w.findAll("label.field-label").map((l) => l.text());
		expect(labels).toEqual(["API key", "allowed pages"]);
		expect(w.text()).toContain("Your integration token");
		expect(w.text()).not.toContain("42");

		const [stringInput, arrayInput] = w.findAll("input.field-input[type=text]");
		expect(stringInput.attributes("placeholder")).toBe("secret_…");
		expect((stringInput.element as HTMLInputElement).value).toBe("k1");
		expect((arrayInput.element as HTMLInputElement).value).toBe("a, b");

		await stringInput.setValue("k2");
		expect(ctx.skills.notion.settings?.api_key).toBe("k2");
		await arrayInput.setValue("x, y ,, z");
		expect(ctx.skills.notion.settings?.allowed_pages).toEqual(["x", "y", "z"]);
	});

	it("hides when another settings tab is active", async () => {
		const w = await mountTab(makeContext(SKILLS, {}, { activeTab: "general" }));
		expect((w.element as HTMLElement).style.display).toBe("none");
		expect(w.findComponent({ name: "CodingSkillsPanel" }).exists()).toBe(false);
	});
});
