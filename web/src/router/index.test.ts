// @vitest-environment happy-dom
import { beforeEach, describe, expect, it, vi } from "vitest";

const auth = vi.hoisted(() => ({
	isLoggedIn: false,
	minimal: false,
	checkAuthDisabled: vi.fn(async () => false),
}));
const agentsStore = vi.hoisted(() => ({
	agents: [] as { name: string }[],
	fetchAgents: vi.fn(async () => {}),
}));
const needsOnboarding = vi.hoisted(() => vi.fn(async () => false));
const installUnsavedChanges = vi.hoisted(() => vi.fn());
const prefetchSettingsViewWhenIdle = vi.hoisted(() => vi.fn());

vi.mock("../stores/auth", () => ({ useAuthStore: () => auth }));
vi.mock("../stores/agents", () => ({ useAgentsStore: () => agentsStore }));
vi.mock("../lib/onboarding", () => ({ needsOnboarding }));
vi.mock("../composables/useUnsavedChanges", () => ({
	installUnsavedChanges,
}));
vi.mock("./settingsView", () => ({
	SettingsView: async () => ({ default: { name: "SettingsView" } }),
	prefetchSettingsViewWhenIdle,
}));

// Every lazy page is a named stand-in, so a test can tell which one a
// route resolved to without loading the real views.
function page(name: string) {
	return () => ({ default: { name, render: () => null } });
}
vi.mock("../views/LoginView.vue", page("LoginView"));
vi.mock("../views/OnboardingView.vue", page("OnboardingView"));
vi.mock("../views/ChannelView.vue", page("ChannelView"));
vi.mock("../views/TaskView.vue", page("TaskView"));
vi.mock("../components/tasks/dashboard/TaskRunPage.vue", page("TaskRunPage"));
vi.mock("../views/ChatView.vue", page("ChatView"));
vi.mock("../views/ProjectsView.vue", page("ProjectsView"));
vi.mock(
	"../components/projects/ProjectJobDetail.vue",
	page("ProjectJobDetail"),
);
vi.mock("../views/OverviewView.vue", page("OverviewView"));
vi.mock("../views/UsageView.vue", page("UsageView"));
vi.mock("../views/SystemToolsView.vue", page("SystemToolsView"));
vi.mock("../views/SystemModelsView.vue", page("SystemModelsView"));
vi.mock("../views/LogsView.vue", page("LogsView"));
vi.mock("../views/DaemonsView.vue", page("DaemonsView"));

import router from "./index";

// Captured at import, before any per-test mock reset clears the calls.
const installedWith = [...installUnsavedChanges.mock.calls];

/** Names of the components the current route renders, outermost first. */
function rendered(): string[] {
	return router.currentRoute.value.matched.map(
		(record) => (record.components?.default as { name?: string })?.name ?? "",
	);
}

async function go(path: string) {
	await router.push(path);
	return router.currentRoute.value;
}

beforeEach(async () => {
	auth.isLoggedIn = false;
	auth.minimal = false;
	auth.checkAuthDisabled.mockReset().mockResolvedValue(false);
	agentsStore.agents = [];
	agentsStore.fetchAgents.mockReset().mockResolvedValue(undefined);
	needsOnboarding.mockReset().mockResolvedValue(false);
	// Park on a neutral page so each test's first push is a real navigation.
	await router.replace("/login");
	auth.checkAuthDisabled.mockClear();
});

describe("router setup", () => {
	it("installs the unsaved-changes guard and prefetches Settings when ready", async () => {
		await router.isReady();
		expect(installedWith).toEqual([[router]]);
		expect(prefetchSettingsViewWhenIdle).toHaveBeenCalled();
	});
});

describe("route table", () => {
	beforeEach(() => {
		auth.isLoggedIn = true;
	});

	it.each([
		["/onboarding", ["OnboardingView"]],
		["/agents/a/channels", ["ChannelView"]],
		["/agents/a/channels/c", ["ChannelView"]],
		["/agents/a/channels/c/settings", ["SettingsView"]],
		["/agents/a/settings", ["SettingsView"]],
		["/agents/a/tasks/t", ["TaskView"]],
		["/agents/a/tasks/t/runs/r", ["TaskView", "TaskRunPage"]],
		["/agents/a/chat", ["ChatView"]],
		["/agents/a/chat/s1", ["ChatView"]],
		["/agents/a/projects", ["ProjectsView"]],
		["/agents/a/projects/p", ["ProjectsView"]],
		["/agents/a/projects/p/jobs/7", ["ProjectsView", "ProjectJobDetail"]],
		["/projects/settings", ["SettingsView"]],
		["/system/overview", ["OverviewView"]],
		["/system/providers", ["SettingsView"]],
		["/system/usage", ["UsageView"]],
		["/system/tools", ["SystemToolsView"]],
		["/system/models", ["SystemModelsView"]],
		["/system/logs", ["LogsView"]],
		["/system/daemons", ["DaemonsView"]],
		["/system/watches/w", ["ProjectsView"]],
		["/system/watches/w/jobs/3", ["ProjectsView", "ProjectJobDetail"]],
	])("%s renders %j", async (path, components) => {
		const route = await go(path);
		expect(route.fullPath).toBe(path);
		expect(rendered()).toEqual(components);
	});

	it("sends the root and /system to the overview", async () => {
		expect((await go("/")).path).toBe("/system/overview");
		await go("/system/usage");
		expect((await go("/system")).path).toBe("/system/overview");
	});

	it("moves old channel settings links to the agent's channels", async () => {
		const route = await go("/agents/my%20agent/settings/channels");
		expect(route.path).toBe("/agents/my%20agent/channels");
		expect(rendered()).toEqual(["ChannelView"]);
	});

	it("moves /system/jobs to the first agent's tasks without a query", async () => {
		const route = await go("/system/jobs?x=1");
		expect(route.path).toBe("/agents/_0/tasks");
		expect(route.query).toEqual({});
		expect(rendered()).toEqual(["SettingsView"]);
	});
});

describe("auth guard", () => {
	it("renders the login page for a signed-out visitor", async () => {
		await go("/system/usage");
		const route = await go("/login");
		expect(route.path).toBe("/login");
		expect(rendered()).toEqual(["LoginView"]);
		expect(auth.checkAuthDisabled).toHaveBeenCalled();
	});

	it("sends a signed-out visitor from a protected page to login", async () => {
		const route = await go("/system/usage");
		expect(route.path).toBe("/login");
		expect(auth.checkAuthDisabled).toHaveBeenCalled();
	});

	// #3473: the login page remembers the requested page, and a signed-in
	// visitor skips the form.
	it("remembers the requested page, query included, in ?redirect=", async () => {
		const route = await go("/system/logs?x=1");
		expect(route.path).toBe("/login");
		expect(route.query.redirect).toBe("/system/logs?x=1");
	});

	it("sends a signed-in visitor from /login into the app", async () => {
		auth.isLoggedIn = true;
		// A query makes this a real navigation away from the parked /login.
		const route = await go("/login?from=bookmark");
		expect(route.path).toBe("/agents");
		expect(rendered()).toEqual(["SettingsView"]);
	});

	it("sends a signed-in visitor from /login to its safe redirect", async () => {
		auth.isLoggedIn = true;
		const route = await go("/login?redirect=%2Fsystem%2Flogs%3Fx%3D1");
		expect(route.fullPath).toBe("/system/logs?x=1");
		expect(rendered()).toEqual(["LogsView"]);
	});

	it("ignores an off-site redirect for a signed-in visitor", async () => {
		auth.isLoggedIn = true;
		const route = await go("/login?redirect=%2F%2Fevil.example");
		expect(route.path).toBe("/agents");
	});

	it("skips login when the server runs without token auth", async () => {
		auth.checkAuthDisabled.mockImplementation(async () => {
			// The store flips to logged in once it learns auth is disabled.
			auth.isLoggedIn = true;
			return true;
		});
		await go("/system/usage");
		expect(router.currentRoute.value.path).toBe("/system/usage");
		auth.isLoggedIn = false;
		const route = await go("/login");
		expect(route.path).toBe("/agents");
		expect(rendered()).toEqual(["SettingsView"]);
	});

	it("follows a safe redirect when the server runs without token auth", async () => {
		auth.checkAuthDisabled.mockImplementation(async () => {
			auth.isLoggedIn = true;
			return true;
		});
		const route = await go("/login?redirect=%2Fsystem%2Fusage");
		expect(route.path).toBe("/system/usage");
	});

	it("does not ask the server about public pages", async () => {
		auth.isLoggedIn = true;
		await go("/system/usage");
		auth.checkAuthDisabled.mockClear();
		await go("/system/overview");
		expect(auth.checkAuthDisabled).not.toHaveBeenCalled();
	});
});

describe("onboarding guard", () => {
	beforeEach(() => {
		auth.isLoggedIn = true;
	});

	it("sends a protected page to onboarding when no agent exists", async () => {
		needsOnboarding.mockResolvedValue(true);
		const route = await go("/system/usage");
		expect(route.path).toBe("/onboarding");
		expect(rendered()).toEqual(["OnboardingView"]);
	});

	it("lets the onboarding page itself through", async () => {
		await go("/system/usage");
		needsOnboarding.mockClear().mockResolvedValue(true);
		const route = await go("/onboarding");
		expect(route.path).toBe("/onboarding");
	});
});

describe("watch session (minimal mode)", () => {
	beforeEach(() => {
		auth.isLoggedIn = true;
		auth.minimal = true;
	});

	it("allows Code Loop pages", async () => {
		const route = await go("/agents/a/projects/p");
		expect(route.path).toBe("/agents/a/projects/p");
		expect(needsOnboarding).not.toHaveBeenCalled();
	});

	it("sends other pages to the loaded agent's Code Loop board", async () => {
		agentsStore.agents = [{ name: "my agent" }];
		const route = await go("/system/usage");
		expect(route.path).toBe("/agents/my%20agent/projects");
		expect(agentsStore.fetchAgents).not.toHaveBeenCalled();
	});

	it("fetches agents when none are loaded yet", async () => {
		agentsStore.fetchAgents.mockImplementation(async () => {
			agentsStore.agents = [{ name: "w" }];
		});
		const route = await go("/system/usage");
		expect(agentsStore.fetchAgents).toHaveBeenCalledOnce();
		expect(route.path).toBe("/agents/w/projects");
	});

	it("falls back to project settings when there is no agent", async () => {
		const route = await go("/system/usage");
		expect(agentsStore.fetchAgents).toHaveBeenCalled();
		expect(route.path).toBe("/projects/settings");
	});
});
