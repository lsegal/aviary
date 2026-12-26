import { createRouter, createWebHistory } from "vue-router";
import { installUnsavedChanges } from "../composables/useUnsavedChanges";
import { afterLogin, loginRoute } from "../lib/loginRedirect";
import { minimalAllowsPath } from "../lib/minimalMode";
import { needsOnboarding } from "../lib/onboarding";
import { useAgentsStore } from "../stores/agents";
import { useAuthStore } from "../stores/auth";
import { prefetchSettingsViewWhenIdle, SettingsView } from "./settingsView";

const ProjectsView = () => import("../views/ProjectsView.vue");
const ProjectJobDetail = () =>
	import("../components/projects/ProjectJobDetail.vue");

const router = createRouter({
	history: createWebHistory(),
	routes: [
		{ path: "/", redirect: "/system/overview" },
		{ path: "/login", component: () => import("../views/LoginView.vue") },
		{
			path: "/onboarding",
			component: () => import("../views/OnboardingView.vue"),
			meta: { requiresAuth: true },
		},
		// Channels moved out of Agent Settings into their own sidebar section.
		{
			path: "/agents/:agent/settings/channels",
			redirect: (to) =>
				`/agents/${encodeURIComponent(String(to.params.agent))}/channels`,
		},
		// Everything an agent owns lives under its entry in the sidebar.
		// One record for every SettingsView-backed agent page, so moving between
		// them (or adding an agent from /agents) keeps the unsaved draft.
		{
			path: "/agents/:agent?/:subtab(settings|files|tasks)?/:section(permissions)?",
			component: SettingsView,
			meta: { requiresAuth: true, view: "settings" },
		},
		// A channel's settings form, opened from its view's gear or its
		// sidebar "…" Edit; the only place a channel is edited.
		{
			path: "/agents/:agent/channels/:channel/settings",
			component: SettingsView,
			meta: { requiresAuth: true, view: "settings" },
		},
		// The agent's channels, and one channel's conversation.
		{
			path: "/agents/:agent/channels/:channel?",
			component: () => import("../views/ChannelView.vue"),
			meta: { requiresAuth: true },
		},
		// One scheduled task's dashboard: its runs, their logs and the session
		// they share. A run opens at its own URL inside it, so the chat stays
		// mounted. Its settings stay on the Tasks page (?task=), behind the
		// view's gear.
		{
			path: "/agents/:agent/tasks/:task",
			component: () => import("../views/TaskView.vue"),
			meta: { requiresAuth: true },
			children: [
				{
					path: "runs/:run",
					component: () =>
						import("../components/tasks/dashboard/TaskRunPage.vue"),
				},
			],
		},
		{
			path: "/agents/:agent/chat/:sessionId?",
			component: () => import("../views/ChatView.vue"),
			meta: { requiresAuth: true },
		},
		// Code Loop: the board for every project the agent owns, and
		// one project's board. Their settings live in /projects/settings.
		{
			path: "/agents/:agent/projects",
			component: ProjectsView,
			meta: { requiresAuth: true },
		},
		// A job's details open inside its project page, so the project header
		// and its Chat and Logs panels stay mounted.
		{
			path: "/agents/:agent/projects/:project",
			component: ProjectsView,
			meta: { requiresAuth: true },
			children: [{ path: "jobs/:number(\\d+)", component: ProjectJobDetail }],
		},
		// Every agent's projects and the settings they all share, opened from
		// the boards' gear.
		{
			path: "/projects/settings",
			component: SettingsView,
			meta: { requiresAuth: true, view: "settings" },
		},
		// The instance's own pages.
		{ path: "/system", redirect: "/system/overview" },
		{
			path: "/system/overview",
			component: () => import("../views/OverviewView.vue"),
			meta: { requiresAuth: true },
		},
		{
			path: "/system/:tab(settings|providers|display|notifications|sessions|skills)",
			component: SettingsView,
			meta: { requiresAuth: true, view: "settings" },
		},
		{
			path: "/system/usage",
			component: () => import("../views/UsageView.vue"),
			meta: { requiresAuth: true },
		},
		// Task runs and their analytics live on an agent's Scheduled Tasks.
		{
			path: "/system/jobs",
			meta: { requiresAuth: true },
			redirect: () => ({ path: "/agents/_0/tasks", query: {} }),
		},
		{
			path: "/system/tools",
			component: () => import("../views/SystemToolsView.vue"),
			meta: { requiresAuth: true },
		},
		{
			path: "/system/models",
			component: () => import("../views/SystemModelsView.vue"),
			meta: { requiresAuth: true },
		},
		{
			path: "/system/logs",
			component: () => import("../views/LogsView.vue"),
			meta: { requiresAuth: true },
		},
		{
			path: "/system/daemons",
			component: () => import("../views/DaemonsView.vue"),
			meta: { requiresAuth: true },
		},
		// Runtime watches (aviary watch) that no agent owns.
		{
			path: "/system/watches/:project",
			component: ProjectsView,
			meta: { requiresAuth: true },
			children: [{ path: "jobs/:number(\\d+)", component: ProjectJobDetail }],
		},
	],
});

router.beforeEach(async (to) => {
	const auth = useAuthStore();
	// A server running without token authentication needs no login.
	if (
		(to.meta.requiresAuth || to.path === "/login") &&
		!auth.isLoggedIn &&
		(await auth.checkAuthDisabled())
	) {
		if (to.path === "/login") return afterLogin(to.query.redirect);
	}
	// Remember the requested page so signing in returns to it.
	if (to.meta.requiresAuth && !auth.isLoggedIn) {
		return loginRoute(to.fullPath);
	}
	// A signed-in user has no use for the login form.
	if (to.path === "/login" && auth.isLoggedIn) {
		return afterLogin(to.query.redirect);
	}
	// A watch session serves only Code Loop and Scheduled Tasks; anything
	// else lands on the session agent's Code Loop board. Its server needs no
	// token, so the health check above has always told the store.
	if (auth.minimal) {
		if (minimalAllowsPath(to.path)) return;
		return await minimalHome();
	}
	// With no agent configured, every page sends the user through the setup
	// wizard first, wherever the login or link landed.
	if (
		to.meta.requiresAuth &&
		to.path !== "/onboarding" &&
		(await needsOnboarding())
	) {
		return "/onboarding";
	}
});
/** A watch session's landing page: its agent's Code Loop board. */
async function minimalHome(): Promise<string> {
	const agents = useAgentsStore();
	if (!agents.agents.length) await agents.fetchAgents();
	const name = agents.agents[0]?.name;
	return name
		? `/agents/${encodeURIComponent(name)}/projects`
		: "/projects/settings";
}

installUnsavedChanges(router);
void router.isReady().then(prefetchSettingsViewWhenIdle);

export default router;
