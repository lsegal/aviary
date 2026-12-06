import { describe, expect, it } from "vitest";
import { type CrumbContext, routeCrumbs } from "./breadcrumb";

const ctx: CrumbContext = {
	agentHome: (agent) => `/agents/${encodeURIComponent(agent)}/chat`,
	chatLabel: (agent, id) =>
		agent === "bot" && id === "s 1" ? "Morning chat" : undefined,
};

describe("routeCrumbs", () => {
	it("returns no crumbs for an unknown agent page", () => {
		expect(routeCrumbs("/agents/bot/nope", ctx)).toEqual([]);
	});

	it("returns no crumbs for a page outside agents and System", () => {
		expect(routeCrumbs("/elsewhere", ctx)).toEqual([]);
	});

	it("keeps a malformed escape in the agent name as written", () => {
		expect(routeCrumbs("/agents/bad%E0/projects", ctx)).toEqual([
			{ label: "bad%E0", to: "/agents/bad%25E0/chat" },
			{ label: "Code Loop", switcher: undefined },
		]);
	});

	it("names a known chat and falls back to Chat for an unknown one", () => {
		expect(routeCrumbs("/agents/bot/chat/s%201", ctx)).toEqual([
			{ label: "bot", to: "/agents/bot/chat" },
			{ label: "Chats", to: "/agents/bot/chat" },
			{ label: "Morning chat", switcher: undefined },
		]);
		expect(routeCrumbs("/agents/bot/chat/other", ctx).at(-1)).toEqual({
			label: "Chat",
			switcher: undefined,
		});
	});

	it("links a project and its job crumb", () => {
		expect(routeCrumbs("/agents/bot/projects/o%2Fr/jobs/7", ctx)).toEqual([
			{ label: "bot", to: "/agents/bot/chat" },
			{ label: "Code Loop", to: "/agents/bot/projects" },
			{ label: "o/r", to: "/agents/bot/projects/o%2Fr" },
			{ label: "#7", switcher: undefined },
		]);
	});

	it("lets the current project page switch between projects", () => {
		expect(routeCrumbs("/agents/bot/projects/o%2Fr/", ctx).at(-1)).toEqual({
			label: "o/r",
			switcher: { kind: "project", agent: "bot", current: "o/r" },
		});
	});

	it("ignores a project sub-path that is not a job", () => {
		expect(routeCrumbs("/agents/bot/projects/o%2Fr/jobs", ctx)).toHaveLength(3);
	});

	it("builds a channel crumb with its switcher", () => {
		expect(routeCrumbs("/agents/bot/channels/team%20chat", ctx)).toEqual([
			{ label: "bot", to: "/agents/bot/chat" },
			{ label: "Channels", to: "/agents/bot/channels" },
			{
				label: "team chat",
				switcher: { kind: "channel", agent: "bot", current: "team chat" },
			},
		]);
	});

	it("builds a task crumb and its run below it", () => {
		expect(routeCrumbs("/agents/bot/tasks/daily", ctx)).toEqual([
			{ label: "bot", to: "/agents/bot/chat" },
			{ label: "Scheduled Tasks", to: "/agents/bot/tasks" },
			{
				label: "daily",
				switcher: { kind: "task", agent: "bot", current: "daily" },
			},
		]);
		expect(routeCrumbs("/agents/bot/tasks/daily/runs/r%201", ctx)).toEqual([
			{ label: "bot", to: "/agents/bot/chat" },
			{ label: "Scheduled Tasks", to: "/agents/bot/tasks" },
			{ label: "daily", to: "/agents/bot/tasks/daily" },
			{ label: "run r 1", switcher: undefined },
		]);
	});

	it("shows the open file on the Files page", () => {
		expect(routeCrumbs("/agents/bot/files", ctx, "notes.md")).toEqual([
			{ label: "bot", to: "/agents/bot/chat" },
			{ label: "Files" },
			{
				label: "notes.md",
				switcher: { kind: "file", agent: "bot", current: "notes.md" },
			},
		]);
	});

	it("drops the link of an ancestor that leads back to the current page", () => {
		expect(routeCrumbs("/agents/bot/chat", ctx)).toEqual([
			{ label: "bot" },
			{ label: "Chats", switcher: undefined },
		]);
	});

	it("builds System crumbs for watches, overview and system pages", () => {
		expect(routeCrumbs("/system/watches/o%2Fr/jobs/3", ctx)).toEqual([
			{ label: "System", to: "/system/overview" },
			{ label: "Watch: o/r", to: "/system/watches/o%2Fr" },
			{ label: "#3", switcher: undefined },
		]);
		expect(routeCrumbs("/system/overview", ctx)).toEqual([
			{ label: "System" },
			{ label: "Overview", switcher: undefined },
		]);
		expect(routeCrumbs("/system/usage/detail", ctx)).toEqual([
			{ label: "System", to: "/system/overview" },
			{ label: "Usage", switcher: undefined },
		]);
	});
});
