// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, reactive, ref } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import type { Agent } from "../stores/agents";
import type { DoctorIssue, Job, OverviewSection } from "../stores/overview";
import type { AppConfig } from "../stores/settings";
import OverviewView from "./OverviewView.vue";
import { AppLayoutStub } from "./viewTestStubs";

// #1800: the Overview page summarizes agents, jobs and config health, runs
// the doctor checks, and links to every System page.

const store = reactive({
	agents: [] as Agent[],
	jobs: [] as Job[],
	issues: [] as DoctorIssue[],
	loading: false,
	checking: false,
	fetched: true,
	errors: {} as Partial<Record<OverviewSection, string>>,
	errorMessages: [] as string[],
	lastChecked: null as Date | null,
	fetchAll: vi.fn(),
	recheck: vi.fn(),
});
const settings = reactive({ config: null as AppConfig | null });
const projects = ref<{ name: string }[]>([]);

vi.mock("../stores/overview", () => ({ useOverviewStore: () => store }));
vi.mock("../stores/settings", async (importOriginal) => ({
	...(await importOriginal<typeof import("../stores/settings")>()),
	useSettingsStore: () => settings,
}));
vi.mock("../composables/useProjects", () => ({
	useProjectList: () => ({ projects }),
}));

const agent = (name: string, state: string): Agent => ({
	id: name,
	name,
	model: "m",
	fallbacks: [],
	state,
});
const job = (id: string, status: string, agentId = "a"): Job => ({
	id,
	task_id: "t",
	agent_id: agentId,
	status,
	attempts: 1,
	created_at: "",
	updated_at: "",
});

const wrappers: VueWrapper[] = [];

async function mountView() {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{
				path: "/:rest(.*)*",
				component: defineComponent({ render: () => null }),
			},
		],
	});
	await router.push("/");
	const wrapper = mount(OverviewView, {
		global: {
			plugins: [router],
			stubs: {
				AppLayout: AppLayoutStub,
				SystemSettingsLink: true,
				SystemPageIcon: true,
			},
		},
	});
	wrappers.push(wrapper);
	await flushPromises();
	return wrapper;
}

const statCards = (w: VueWrapper) =>
	w.get('[data-testid="overview-stat-cards"]');
const healthCard = (w: VueWrapper) => statCards(w).findAll(":scope > *")[3];

beforeEach(() => {
	Object.assign(store, {
		agents: [],
		jobs: [],
		issues: [],
		loading: false,
		checking: false,
		fetched: true,
		errors: {},
		errorMessages: [],
		lastChecked: null,
	});
	store.fetchAll.mockReset();
	store.recheck.mockReset();
	settings.config = null;
	projects.value = [];
});

afterEach(() => {
	for (const w of wrappers.splice(0)) w.unmount();
	vi.useRealTimers();
});

describe("OverviewView", () => {
	it("fetches on mount and shows skeletons until the first load", async () => {
		store.fetched = false;
		const w = await mountView();
		expect(store.fetchAll).toHaveBeenCalledTimes(1);
		expect(w.findAll('[data-testid="overview-stat-skeleton"]')).toHaveLength(4);
		expect(w.find('[data-testid="overview-stat-cards"]').exists()).toBe(false);
	});

	it("refreshes from the header and disables it while loading", async () => {
		const w = await mountView();
		const refresh = w.get('[data-testid="overview-refresh"]');
		expect(refresh.text()).toBe("Refresh");
		await refresh.trigger("click");
		expect(store.fetchAll).toHaveBeenCalledTimes(2);

		store.loading = true;
		await flushPromises();
		expect(refresh.text()).toBe("Loading…");
		expect(refresh.attributes("disabled")).toBeDefined();
		expect(w.text()).toContain("Running checks…");
	});

	it("shows empty states when there are no agents, jobs, or issues", async () => {
		const w = await mountView();
		const cards = statCards(w);
		expect(cards.text()).toContain("none configured");
		expect(cards.text()).toContain("no jobs yet");
		expect(cards.text()).toContain("—");
		const links = cards.findAll("a").map((a) => a.attributes("href"));
		expect(links).toEqual(["/agents", "/system/sessions"]);
		expect(healthCard(w).text()).toContain("Healthy");
		expect(healthCard(w).text()).toContain("all checks passed");
		expect(healthCard(w).classes()).toContain("border-green-200");
		expect(w.text()).toContain("No issues found");
		expect(w.text()).not.toContain("checked ");
	});

	it("counts agents by state with a badge per state", async () => {
		store.agents = [
			agent("alpha", "idle"),
			agent("beta", "idle"),
			agent("gamma", "running"),
			agent("delta", "stopped"),
		];
		const w = await mountView();
		const cards = statCards(w);
		expect(cards.text()).toContain("4");
		expect(cards.text()).not.toContain("none configured");
		const badges = cards.findAll("a")[0].findAll("span.rounded-full");
		expect(badges.map((b) => b.text())).toEqual([
			"2 idle",
			"1 running",
			"1 stopped",
		]);
		expect(badges[0].classes()).toContain("bg-green-100");
		expect(badges[1].classes()).toContain("bg-yellow-100");
		expect(badges[2].classes()).toContain("bg-gray-100");
	});

	// #3644: the sidebar hides the built-in Code Loop agent, so the card does too.
	it("does not count the built-in agent", async () => {
		store.agents = [
			agent("alpha", "idle"),
			agent("beta", "idle"),
			{ ...agent("projects", "idle"), builtin: true },
		];
		const w = await mountView();
		const agentsCard = statCards(w).findAll("a")[0];
		expect(agentsCard.get("span.text-2xl").text()).toBe("2");
		expect(
			agentsCard.findAll("span.rounded-full").map((b) => b.text()),
		).toEqual(["2 idle"]);
	});

	// #3644: every counted job is reachable from the Jobs card, not only the
	// first agent's.
	it("links each agent's jobs to its task runs", async () => {
		store.agents = [
			agent("alpha", "idle"),
			agent("beta", "idle"),
			agent("gamma", "idle"),
			{ ...agent("projects", "idle"), builtin: true },
		];
		store.jobs = [
			job("1", "completed", "beta"),
			job("2", "completed", "alpha"),
			job("3", "failed", "beta"),
			job("4", "completed", "projects"),
		];
		const w = await mountView();
		const card = w.get('[data-testid="overview-jobs-card"]');
		expect(card.get("span.text-2xl").text()).toBe("4");
		const entries = card.findAll('[data-testid="overview-jobs-agent"]');
		expect(entries.map((e) => e.text())).toEqual([
			"alpha: 1",
			"beta: 2",
			"projects: 1",
		]);
		expect(entries.map((e) => e.attributes("href"))).toEqual([
			"/agents/alpha/tasks",
			"/agents/beta/tasks",
			undefined,
		]);
	});

	it("counts running and failed jobs", async () => {
		store.jobs = [
			job("1", "in_progress"),
			job("2", "in_progress"),
			job("3", "failed"),
			job("4", "completed"),
		];
		const w = await mountView();
		const jobsCard = w.get('[data-testid="overview-jobs-card"]');
		expect(jobsCard.text()).toContain("4");
		expect(jobsCard.text()).toMatch(/2\s+running/);
		expect(jobsCard.text()).toMatch(/1\s+failed/);
		expect(jobsCard.text()).not.toContain("no jobs yet");
	});

	it("lists errors and warnings and marks health as errors", async () => {
		store.issues = [
			{ level: "ERROR", field: "agents[0].model", message: "missing model" },
			{ level: "ERROR", field: "server.port", message: "bad port" },
			{ level: "WARN", field: "browser.binary", message: "not found" },
		];
		const w = await mountView();
		const health = healthCard(w);
		expect(health.text()).toContain("Errors");
		expect(health.text()).toContain("2 errors, 1 warning");
		expect(health.classes()).toContain("border-red-200");
		expect(w.text()).toContain("2 Errors");
		expect(w.text()).toContain("1 Warning");
		const rows = w.findAll("li");
		expect(rows.map((r) => r.get("code").text())).toEqual([
			"agents[0].model",
			"server.port",
			"browser.binary",
		]);
		expect(rows[1].text()).toContain("bad port");
		expect(w.text()).not.toContain("No issues found");
	});

	it("marks health as warnings when only warnings exist", async () => {
		store.issues = [
			{ level: "WARN", field: "a", message: "one" },
			{ level: "WARN", field: "b", message: "two" },
		];
		const w = await mountView();
		const health = healthCard(w);
		expect(health.text()).toContain("Warnings");
		expect(health.text()).toContain("2 warnings");
		expect(health.text()).not.toContain("error");
		expect(health.classes()).toContain("border-yellow-200");
		expect(w.text()).toContain("2 Warnings");
		expect(w.text()).not.toMatch(/\d Errors?/);
	});

	it("uses singular wording for a single error", async () => {
		store.issues = [{ level: "ERROR", field: "x", message: "y" }];
		const w = await mountView();
		expect(healthCard(w).text()).toContain("1 error");
		expect(healthCard(w).text()).not.toContain("1 errors");
		expect(w.text()).toContain("1 Error");
	});

	it("re-runs the doctor checks", async () => {
		const w = await mountView();
		const recheck = w
			.findAll("button")
			.find((b) => b.text().includes("Re-check"));
		await recheck?.trigger("click");
		expect(store.recheck).toHaveBeenCalledTimes(1);
	});

	it("shows every store error", async () => {
		store.errorMessages = ["agent_list: down", "job_list: offline"];
		const w = await mountView();
		const banner = w.get('[data-testid="overview-errors"]');
		expect(banner.findAll("p").map((p) => p.text())).toEqual([
			"agent_list: down",
			"job_list: offline",
		]);
	});

	it("hides the error banner when nothing failed", async () => {
		const w = await mountView();
		expect(w.find('[data-testid="overview-errors"]').exists()).toBe(false);
	});

	it("shows an unknown health state when config validation fails", async () => {
		store.errors = { config: "config_validate exploded" };
		const w = await mountView();
		const health = healthCard(w);
		expect(health.text()).toContain("Unknown");
		expect(health.text()).toContain("couldn't run checks");
		expect(health.text()).not.toContain("Healthy");
		expect(health.text()).not.toContain("all checks passed");
		expect(health.classes()).not.toContain("border-green-200");
		const panel = w.get('[data-testid="overview-config-failed"]');
		expect(panel.text()).toContain("Couldn't run checks");
		expect(panel.text()).toContain("config_validate exploded");
		expect(w.text()).not.toContain("No issues found");
	});

	it("marks failed agent and job sections instead of showing counts", async () => {
		store.agents = [agent("alpha", "idle")];
		store.errors = { agents: "down", jobs: "offline" };
		const w = await mountView();
		const agentsCard = statCards(w).findAll("a")[0];
		const jobsCard = w.get('[data-testid="overview-jobs-card"]');
		expect(agentsCard.text()).toContain("couldn't load agents");
		expect(agentsCard.text()).not.toContain("1 idle");
		expect(jobsCard.text()).toContain("—");
		expect(jobsCard.text()).toContain("couldn't load jobs");
		expect(jobsCard.text()).not.toContain("no jobs yet");
	});

	it("disables Re-check and shows progress while checks run", async () => {
		const w = await mountView();
		const recheck = w.get('[data-testid="overview-recheck"]');
		expect(recheck.text()).toBe("Re-check");
		expect(recheck.attributes("disabled")).toBeUndefined();

		store.checking = true;
		await flushPromises();
		expect(recheck.text()).toBe("Running checks…");
		expect(recheck.attributes("disabled")).toBeDefined();
		expect(
			w.get('[data-testid="overview-refresh"]').attributes("disabled"),
		).toBeDefined();
	});

	it.each([
		[30_000, "checked 30s ago"],
		[5 * 60_000, "checked 5m ago"],
		[3 * 3_600_000, "checked 3h ago"],
	])("shows when checks last ran (%i ms ago)", async (ago, label) => {
		vi.useFakeTimers({ toFake: ["Date"] });
		const now = new Date("2026-11-29T12:00:00Z");
		vi.setSystemTime(now);
		store.lastChecked = new Date(now.getTime() - ago);
		const w = await mountView();
		expect(w.text()).toContain(label);
	});

	it("links every System page plus unowned watches", async () => {
		projects.value = [{ name: "acme/owned" }, { name: "acme/free" }];
		settings.config = {
			agents: [{ name: "bot", projects: [{ target: "acme/owned" }] }],
		} as unknown as AppConfig;
		const w = await mountView();
		const section = w.get('[data-testid="overview-system-pages"]');
		expect(
			section.find('[data-testid="overview-system-card-usage"]').exists(),
		).toBe(true);
		const watch = section.get(
			'[data-testid="overview-system-card-watch:acme/free"]',
		);
		expect(watch.text()).toContain("Watch: acme/free");
		expect(watch.text()).toContain("A runtime watch no agent owns.");
		expect(watch.attributes("href")).toMatch(/^\/system\/watches\//);
		expect(
			section
				.find('[data-testid="overview-system-card-watch:acme/owned"]')
				.exists(),
		).toBe(false);
	});
});
