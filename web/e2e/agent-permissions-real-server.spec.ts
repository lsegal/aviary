import { expect, type Locator, type Page } from "@playwright/test";
import {
	type AviaryServer,
	enter,
	readAviaryYaml,
	saveSucceeds,
	test,
} from "./helpers/aviaryServer";
import { agents } from "./helpers/config";
import { MCPClient } from "./helpers/mcpClient";
import { chooseValue, expectValue, listbox } from "./helpers/select";

// Agent Settings → Permissions (/agents/:agent/settings/permissions) against a
// real server (#3598): each test edits the section, saves with Save Changes,
// and reads back what aviary.yaml holds, as the server loads it (config_get).
// The bugs these guard (#3595, #3596, #3597) only show up across the web
// serializer and the server's config normalization together, so mocked
// tests in components/settings cannot catch them.

test.use({ viewport: { width: 1280, height: 1000 } });

/** An agent's permissions block in aviary.yaml. */
interface Permissions {
	preset?: string;
	tools?: string[];
	disabled_tools?: string[];
	filesystem?: { allowed_paths?: string[] };
	exec?: {
		allowed_commands?: string[];
		shell?: string;
		shell_interpolate?: boolean;
	};
	cli_builtin_tools?: boolean;
}

/** The Inspect tool permissions modal's resolution JSON. */
interface Resolution {
	preset: string;
	requestedRestrictTools: string[];
	effectiveRestrictTools: string[];
	disabledSources: { agent: string[] };
	effectiveDisabledTools: string[];
}

/** agent's permissions as aviary.yaml holds them, through config_get. */
async function savedPermissions(
	aviary: AviaryServer,
	agent = "bot",
): Promise<Permissions | undefined> {
	const configured = await agents<{ name: string; permissions?: Permissions }>(
		new MCPClient(aviary),
	);
	const found = configured.find((a) => a.name === agent);
	expect(found, `${agent} is configured`).toBeDefined();
	return found?.permissions;
}

/**
 * aviary.yaml with bot (and other, when given) under agents, each with the
 * permissions YAML lines given, indented under the agent.
 */
function agentsYaml(bot: string[], other?: string[]): string {
	const agent = (name: string, perms: string[]) =>
		`  - name: ${name}\n    model: vllm/test\n${
			perms.length
				? `    permissions:\n${perms.map((l) => `      ${l}\n`).join("")}`
				: ""
		}`;
	return `agents:\n${agent("bot", bot)}${other ? agent("other", other) : ""}`;
}

const section = (page: Page) => page.locator("#agent-settings-permissions");
const preset = (page: Page) => page.locator("#tool-preset-bot");
const restrictTools = (page: Page) =>
	section(page).getByLabel("Restrict tools");
const groupCheckboxes = (page: Page) =>
	section(page).locator('[data-testid^="agent-tool-group-checkbox-bot-"]');
const toolCheckbox = (page: Page, tool: string) =>
	page.getByTestId(`agent-tool-checkbox-bot-${tool}`);
const filesystem = (page: Page) =>
	section(page).locator('textarea[placeholder^="@/**"]');
const execCommands = (page: Page) =>
	section(page).locator('textarea[placeholder^="git status"]');
const shellInterpolation = (page: Page) =>
	section(page).getByLabel("Enable shell interpolation");
const disabledTools = (page: Page): Locator =>
	section(page).getByPlaceholder("Exclude tools after restrict tools…");

async function openPermissions(page: Page, aviary: AviaryServer) {
	await page.goto(`${aviary.url}/agents/bot/settings/permissions`);
	await expect(section(page)).toBeVisible();
	await expect(filesystem(page)).toBeVisible();
}

/** Opens Inspect tool permissions, returns its resolution, and closes it. */
async function inspect(page: Page): Promise<Resolution> {
	await page.getByTestId("agent-tool-permissions-inspect-bot").click();
	const output = page.getByTestId("tool-permissions-inspector-output");
	await expect(output).toBeVisible();
	const resolution = JSON.parse(
		(await output.textContent()) ?? "",
	) as Resolution;
	await page.getByRole("button", { name: "Close", exact: true }).click();
	await expect(output).toHaveCount(0);
	return resolution;
}

const sorted = (names: string[] | undefined) => [...(names ?? [])].sort();

for (const otherPreset of ["minimal", "full"]) {
	test.describe(`another agent with preset ${otherPreset}`, () => {
		test.use({
			aviaryNoAgents: true,
			aviaryYaml: agentsYaml([], [`preset: ${otherPreset}`]),
		});

		test("keeps its preset when bot is saved", async ({ page, aviary }) => {
			// A preset-only permissions block is dropped on save (#3595).
			test.fail(true, "#3595: a preset-only permissions block is dropped");
			await openPermissions(page, aviary);
			await enter(filesystem(page), "./docs/**");
			await saveSucceeds(page);

			expect((await savedPermissions(aviary))?.filesystem).toEqual({
				allowed_paths: ["./docs/**"],
			});
			expect((await savedPermissions(aviary, "other"))?.preset).toBe(
				otherPreset,
			);
			expect(await readAviaryYaml(aviary)).toContain(`preset: ${otherPreset}`);
		});
	});
}

test("a preset-only change to Minimal saves and reloads", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#3595: a preset-only permissions block is dropped");
	await openPermissions(page, aviary);
	await expectValue(preset(page), "standard");
	await chooseValue(preset(page), "minimal");
	await saveSucceeds(page);

	expect((await savedPermissions(aviary))?.preset).toBe("minimal");
	await page.reload();
	await expect(section(page)).toBeVisible();
	await expectValue(preset(page), "minimal");
});

test.describe("cli_builtin_tools", () => {
	test.use({
		aviaryNoAgents: true,
		aviaryYaml: agentsYaml([
			"preset: full",
			"cli_builtin_tools: true",
			"exec:",
			"  allowed_commands: [git status]",
		]),
	});

	test("survives saving a filesystem rule", async ({ page, aviary }) => {
		test.fail(true, "#3596: the web save drops cli_builtin_tools");
		await openPermissions(page, aviary);
		await enter(filesystem(page), "./src/**");
		await saveSucceeds(page);

		const saved = await savedPermissions(aviary);
		expect(saved?.filesystem?.allowed_paths).toEqual(["./src/**"]);
		expect(saved?.exec?.allowed_commands).toEqual(["git status"]);
		expect(saved?.preset).toBe("full");
		expect(saved?.cli_builtin_tools).toBe(true);
	});
});

test("unchecking every Restrict tools group does not unrestrict the agent", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#3597: unchecking the last tool turns the restriction off");
	await openPermissions(page, aviary);
	await restrictTools(page).check();
	const groups = groupCheckboxes(page);
	await expect(groups.first()).toBeVisible();

	// Unchecks the enabled groups one at a time. On main the restriction (and
	// with it the group list) goes away as the last one is unchecked, and a
	// group with no tools selected reads as checked again.
	const enabled = groups.and(page.locator(":enabled"));
	for (let left = await enabled.count(); left > 0; left--) {
		if (!(await restrictTools(page).isChecked())) break;
		const checked = enabled.and(page.locator(":checked, :indeterminate"));
		if (!(await checked.count())) break;
		await checked.first().click();
	}

	// Either fix #3597 might choose keeps Restrict tools on: an inline error
	// with Save blocked, or a restriction to zero tools.
	await expect(restrictTools(page)).toBeChecked();

	const before = await readAviaryYaml(aviary);
	const save = page.getByRole("button", { name: "Save Changes" });
	if (await save.isEnabled()) await save.click();
	if ((await readAviaryYaml(aviary)) !== before) {
		await page.reload();
		await expect(section(page)).toBeVisible();
		await expect(restrictTools(page)).toBeChecked();
	}
	expect((await savedPermissions(aviary))?.tools ?? []).toEqual(
		expect.not.arrayContaining(["session_list"]),
	);
});

test.describe("preset downgrade", () => {
	test.use({
		aviaryNoAgents: true,
		aviaryYaml: agentsYaml(["preset: full"]),
	});

	test("clamps restricted and disabled tools to what Inspect shows", async ({
		page,
		aviary,
	}) => {
		test.fail(true, "#3603: the web and server preset tables disagree");
		await openPermissions(page, aviary);
		await expectValue(preset(page), "full");
		await restrictTools(page).check();
		await expect(toolCheckbox(page, "exec")).toBeChecked();
		await expect(toolCheckbox(page, "file_read")).toBeChecked();
		await disabledTools(page).fill("exec");
		await listbox(disabledTools(page))
			.getByRole("option", { name: "exec", exact: true })
			.click();
		await page.keyboard.press("Escape");
		await expect(listbox(disabledTools(page))).toHaveCount(0);

		const underFull = await inspect(page);
		expect(underFull.requestedRestrictTools).toEqual(
			expect.arrayContaining(["exec", "file_read"]),
		);
		expect(underFull.disabledSources.agent).toEqual(["exec"]);

		await chooseValue(preset(page), "minimal");
		const underMinimal = await inspect(page);
		expect(underMinimal.preset).toBe("minimal");
		// The selections themselves are clamped, not just masked.
		expect(sorted(underMinimal.requestedRestrictTools)).toEqual(
			sorted(underMinimal.effectiveRestrictTools),
		);
		expect(underMinimal.effectiveRestrictTools).not.toContain("exec");
		expect(underMinimal.effectiveRestrictTools).not.toContain("file_read");
		expect(underMinimal.effectiveRestrictTools.length).toBeGreaterThan(0);
		expect(underMinimal.disabledSources.agent).toEqual([]);
		await saveSucceeds(page);

		const saved = await savedPermissions(aviary);
		expect(saved?.preset).toBe("minimal");
		expect(sorted(saved?.tools)).toEqual(
			sorted(underMinimal.effectiveRestrictTools),
		);
		expect(sorted(saved?.disabled_tools)).toEqual(
			sorted(underMinimal.effectiveDisabledTools),
		);
	});
});

test("filesystem and exec rules save as trimmed ordered lists", async ({
	page,
	aviary,
}) => {
	await openPermissions(page, aviary);
	await enter(filesystem(page), "\n  @/**  \r\n\r\n!@/token\n\t./docs/** \n\n");
	// The draft holds each list once its textarea shows it normalized.
	await expect(filesystem(page)).toHaveValue("@/**\n!@/token\n./docs/**");
	await enter(execCommands(page), " git status \r\n\n!rm *\r\n   npm test\n");
	await expect(execCommands(page)).toHaveValue("git status\n!rm *\nnpm test");
	await saveSucceeds(page);

	const saved = await savedPermissions(aviary);
	expect(saved?.filesystem?.allowed_paths).toEqual([
		"@/**",
		"!@/token",
		"./docs/**",
	]);
	expect(saved?.exec?.allowed_commands).toEqual([
		"git status",
		"!rm *",
		"npm test",
	]);

	await page.reload();
	await expect(filesystem(page)).toHaveValue("@/**\n!@/token\n./docs/**");
	await expect(execCommands(page)).toHaveValue("git status\n!rm *\nnpm test");
});

test.describe("shell interpolation", () => {
	test.use({
		aviaryNoAgents: true,
		aviaryYaml: agentsYaml([
			"exec:",
			"  allowed_commands: [git status]",
			"  shell_interpolate: true",
		]),
	});

	test("clearing the exec commands keeps the exec block", async ({
		page,
		aviary,
	}) => {
		await openPermissions(page, aviary);
		await expect(execCommands(page)).toHaveValue("git status");
		await expect(shellInterpolation(page)).toBeChecked();
		await enter(execCommands(page), "");
		await saveSucceeds(page);

		const exec = (await savedPermissions(aviary))?.exec;
		expect(exec?.shell_interpolate).toBe(true);
		expect(exec?.allowed_commands ?? []).toEqual([]);
		expect(await readAviaryYaml(aviary)).toMatch(
			/\n {6}exec:\n {8}shell_interpolate: true\n/,
		);

		await page.reload();
		await expect(shellInterpolation(page)).toBeChecked();
		await expect(execCommands(page)).toHaveValue("");
	});
});
