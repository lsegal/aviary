// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { reactive, ref } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";

// MCP, the settings store, the CLI provider status and the project list store
// are the external boundaries; the real useProjectCheck and useAddProject run
// on top of them.
const callTool = vi.fn();
vi.mock("../../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

const insertProject = vi.fn(() => undo);
const undo = vi.fn();
const refreshProjectList = vi.fn(() => Promise.resolve());
vi.mock("../../composables/projectListStore", () => ({
	insertProject: (...args: unknown[]) =>
		(insertProject as (...a: unknown[]) => () => void)(...args),
	dropProject: () => {},
	refreshProjectList: () => refreshProjectList(),
}));

const clis = ref<{ name: string }[] | null>(null);
const refreshCLIs = vi.fn(() => Promise.resolve());
vi.mock("../../composables/useProviderAuth", () => ({
	useProviderStatus: () => ({ clis, refresh: refreshCLIs }),
}));

type Config = Record<string, unknown> | null;
const store = reactive<{ config: Config; fetchConfig: () => Promise<void> }>({
	config: null,
	fetchConfig: vi.fn(),
});
vi.mock("../../stores/settings", () => ({ useSettingsStore: () => store }));

const { default: AddProjectDialog } = await import("./AddProjectDialog.vue");

const BASE_CONFIG = {
	agents: [
		{ name: "bot", model: "claude/opus", fallbacks: ["anthropic/x"] },
		{ name: "other", projects: [{ target: "acme/taken" }] },
	],
	projects: { concurrency: 3 },
};

let checkAnswer: unknown;
let addAnswer: unknown;

function answerTools() {
	callTool.mockImplementation(async (name: string) => {
		const v = name === "project_check" ? checkAnswer : addAnswer;
		if (v instanceof Error) throw v;
		if (typeof v === "string") throw v;
		return JSON.stringify(v ?? {});
	});
}

let wrapper: VueWrapper | undefined;
let router: Router;

async function mountDialog(props: { initial?: string; agent?: string } = {}) {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/", component: { template: "<div />" } },
			{ path: "/projects/settings", component: { template: "<div />" } },
			{ path: "/system/skills", component: { template: "<div />" } },
		],
	});
	await router.push("/");
	wrapper = mount(AddProjectDialog, {
		props: { agent: "bot", ...props },
		global: { plugins: [router] },
		attachTo: document.body,
	});
	await flushPromises();
	return wrapper;
}

/** Lets the debounced project_check run and settle. */
async function settleCheck() {
	await vi.advanceTimersByTimeAsync(400);
	await flushPromises();
}

async function typeTarget(w: VueWrapper, value: string) {
	await w.get("#add-project-target").setValue(value);
	await settleCheck();
}

const submit = (w: VueWrapper) => w.get('button[type="submit"]');
const checksTitle = (w: VueWrapper) =>
	w.get('[data-testid="add-project-checks"] p').text();

beforeEach(() => {
	vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
	callTool.mockReset();
	insertProject.mockClear();
	undo.mockClear();
	refreshProjectList.mockClear();
	refreshCLIs.mockClear();
	clis.value = [{ name: "claude" }];
	store.config = structuredClone(BASE_CONFIG);
	store.fetchConfig = vi.fn(() => Promise.resolve());
	checkAnswer = {
		target: "acme/app",
		ok: true,
		checks: [{ name: "github", status: "ok", message: "Signed in" }],
	};
	addAnswer = {};
	answerTools();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	vi.useRealTimers();
});

describe("AddProjectDialog", () => {
	it("focuses the target, loads the config when missing and probes CLIs once", async () => {
		store.config = null;
		clis.value = null;
		const w = await mountDialog();
		expect(document.activeElement).toBe(w.get("#add-project-target").element);
		expect(store.fetchConfig).toHaveBeenCalledTimes(1);
		expect(refreshCLIs).toHaveBeenCalledTimes(1);
		// Without a config the runs-on line falls back to no model.
		expect(w.text()).toContain("Runs on bot (no model)");
		expect(submit(w).attributes("disabled")).toBeDefined();
		expect(w.find('[data-testid="add-project-checks"]').exists()).toBe(false);
	});

	it("skips the config fetch and CLI probe when both are cached", async () => {
		const w = await mountDialog();
		expect(store.fetchConfig).not.toHaveBeenCalled();
		expect(refreshCLIs).not.toHaveBeenCalled();
		expect(w.text()).toContain("Up to 3 jobs at once");
		expect(w.text()).toContain("Merges when CI passes");
		expect(w.text()).toContain("Runs on bot: claude/opus, aviary/bot");
	});

	it("prefills the initial target", async () => {
		const w = await mountDialog({ initial: "acme/start" });
		expect(
			(w.get("#add-project-target").element as HTMLInputElement).value,
		).toBe("acme/start");
		expect(w.get("footer code").text()).toBe(
			"aviary project add acme/start --agent bot",
		);
	});

	it("checks a typed target and starts watching it", async () => {
		const w = await mountDialog();
		await w.get("#add-project-target").setValue("https://github.com/acme/app");
		expect(checksTitle(w)).toBe("Checking…");
		await settleCheck();

		expect(callTool).toHaveBeenCalledWith("project_check", {
			target: "https://github.com/acme/app",
			agent: "bot",
			models: ["claude/opus", "anthropic/x"],
		});
		expect(checksTitle(w)).toBe("Ready to go");
		const item = w.get('[data-check="github"]');
		expect(item.attributes("data-status")).toBe("ok");
		expect(item.text()).toContain("GitHub:");
		expect(item.text()).toContain("Signed in");
		// The ok icon is a bare check mark, without the circle.
		expect(item.find("svg").attributes("aria-label")).toBe("ok");
		expect(item.find("circle").exists()).toBe(false);
		// The normalized target shows in the CLI hint.
		expect(w.get("footer code").text()).toBe(
			"aviary project add acme/app --agent bot",
		);
		expect(submit(w).text()).toBe("Start watching");

		await w.get("form").trigger("submit");
		expect(submit(w).text()).toBe("Starting…");
		await flushPromises();

		expect(insertProject).toHaveBeenCalledWith("acme/app", "bot");
		expect(callTool).toHaveBeenCalledWith("project_add", {
			target: "acme/app",
			agent: "bot",
		});
		expect(store.fetchConfig).toHaveBeenCalledTimes(1);
		expect(w.emitted("added")).toEqual([["acme/app", "bot"]]);
		expect(submit(w).text()).toBe("Start watching");
	});

	it("renders warn, fail and info checks and offers to start anyway", async () => {
		checkAnswer = {
			target: "acme/app",
			ok: false,
			checks: [
				{ name: "skills", status: "warn", message: "Missing gh-fix" },
				{ name: "clis", status: "fail", message: "No CLI" },
				{ name: "fork", status: "info", message: "Works from a fork" },
				{ name: "custom", status: "info", message: "Note" },
			],
		};
		const w = await mountDialog();
		await typeTarget(w, "acme/app");

		expect(checksTitle(w)).toBe("Needs attention");
		const skills = w.get('[data-check="skills"]');
		expect(skills.text()).toContain("Skills:");
		expect(skills.get("a").attributes("href")).toBe("/system/skills");
		expect(skills.find("circle").exists()).toBe(true);
		expect(w.get('[data-check="clis"]').text()).toContain("CLI providers:");
		expect(w.get('[data-check="clis"] svg').attributes("aria-label")).toBe(
			"fail",
		);
		const fork = w.get('[data-check="fork"]');
		expect(fork.classes()).toContain("text-xs");
		expect(fork.text()).toBe("Works from a fork");
		expect(w.get('[data-check="custom"]').text()).toBe("Note");
		expect(submit(w).text()).toBe("Start anyway");
		expect(submit(w).attributes("disabled")).toBeUndefined();
	});

	it("shows a check error and keeps start disabled", async () => {
		checkAnswer = new Error("repository not found");
		const w = await mountDialog();
		await typeTarget(w, "acme/missing");

		expect(checksTitle(w)).toBe("Can't watch this");
		expect(w.get('[data-testid="add-project-checks"]').text()).toContain(
			"repository not found",
		);
		expect(submit(w).attributes("disabled")).toBeDefined();
		// Submitting while start is disabled does nothing.
		await w.get("form").trigger("submit");
		await flushPromises();
		expect(callTool).not.toHaveBeenCalledWith("project_add", expect.anything());
	});

	it("names the agent that already owns the target", async () => {
		checkAnswer = { target: "acme/taken", ok: true, checks: [] };
		const w = await mountDialog();
		await typeTarget(w, "acme/taken");

		expect(w.get('[data-testid="add-project-owned"]').text()).toBe(
			"acme/taken already belongs to agent other.",
		);
		expect(submit(w).attributes("disabled")).toBeDefined();
	});

	it("shows the add error, keeps the dialog open and undoes the insert", async () => {
		addAnswer = new Error("config is read-only");
		const w = await mountDialog();
		await typeTarget(w, "acme/app");
		await w.get("form").trigger("submit");
		await flushPromises();

		expect(w.text()).toContain("config is read-only");
		expect(undo).toHaveBeenCalledTimes(1);
		expect(w.emitted("added")).toBeUndefined();
		expect(submit(w).text()).toBe("Start watching");
	});

	it("shows a non-Error add failure as text", async () => {
		addAnswer = "boom";
		const w = await mountDialog();
		await typeTarget(w, "acme/app");
		await w.get("form").trigger("submit");
		await flushPromises();
		expect(w.text()).toContain("boom");
	});

	it("passes a picked mode override to the check, the add and the CLI hint", async () => {
		const w = await mountDialog();
		await typeTarget(w, "acme/app");
		expect(w.text()).toContain("Open issues matching the issue filter");

		await w
			.get('[data-testid="add-project-mode-manual"] input')
			.trigger("change");
		expect(w.text()).toContain("Issues are never picked up on their own");
		expect(
			w.get('[data-testid="add-project-mode-manual"]').classes(),
		).toContain("border-blue-500");
		await settleCheck();
		expect(callTool).toHaveBeenLastCalledWith(
			"project_check",
			expect.objectContaining({ mode: "manual" }),
		);
		expect(w.get("footer code").text()).toBe(
			"aviary project add acme/app --agent bot --mode manual",
		);

		await w.get("form").trigger("submit");
		await flushPromises();
		expect(callTool).toHaveBeenCalledWith("project_add", {
			target: "acme/app",
			agent: "bot",
			mode: "manual",
		});
	});

	it("follows a manual global mode and leaves pull requests when merging is off", async () => {
		store.config = {
			...BASE_CONFIG,
			projects: { mode: "manual", no_merge: true },
		};
		const w = await mountDialog();
		expect(w.text()).toContain("Issues are never picked up on their own");
		expect(w.text()).toContain("Leaves pull requests for you to merge");
		expect(
			(
				w.get('[data-testid="add-project-mode-manual"] input')
					.element as HTMLInputElement
			).checked,
		).toBe(true);
	});

	it("opens the projects settings with the target when changing settings first", async () => {
		const w = await mountDialog();
		await typeTarget(w, "acme/app");
		await w
			.findAll("button")
			.find((b) => b.text() === "Change settings first")
			?.trigger("click");
		await flushPromises();

		expect(w.emitted("close")).toHaveLength(1);
		expect(router.currentRoute.value.path).toBe("/projects/settings");
		expect(router.currentRoute.value.query).toEqual({
			agent: "bot",
			add: "acme/app",
		});
	});

	it("closes on Cancel, Escape and a backdrop click", async () => {
		const w = await mountDialog();
		await w
			.findAll("button")
			.find((b) => b.text() === "Cancel")
			?.trigger("click");
		await w.get("#add-project-target").trigger("keydown", { key: "Escape" });
		await w.get('[role="dialog"]').trigger("click");
		expect(w.emitted("close")).toHaveLength(2);
		await w.trigger("click");
		expect(w.emitted("close")).toHaveLength(3);
	});
});
