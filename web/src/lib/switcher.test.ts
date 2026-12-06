import { describe, expect, it } from "vitest";
import type { AgentChannel, AgentTask } from "../stores/settings";
import type { ProjectSummary } from "./projects";
import {
	type CrumbSwitcher,
	channelItems,
	fileItems,
	filterSwitcherItems,
	projectItems,
	projectKind,
	type SwitcherItem,
	taskItems,
} from "./switcher";

const sw = (
	kind: CrumbSwitcher["kind"],
	current: string,
	agent = "bot one",
): CrumbSwitcher => ({ kind, agent, current });

const project = (name: string, running = 0): ProjectSummary => ({
	name,
	running,
	waiting: 0,
	issues: 0,
});

describe("filterSwitcherItems", () => {
	const items: SwitcherItem[] = [
		"Nightly Build",
		"Daily digest",
		"build docs",
	].map((label) => ({
		key: label,
		label,
		to: "/",
		icon: "task",
		current: false,
	}));

	it("returns every item for a blank query", () => {
		expect(filterSwitcherItems(items, "   ")).toBe(items);
	});

	it("keeps items containing every word, ignoring case", () => {
		expect(filterSwitcherItems(items, " BUILD ").map((i) => i.label)).toEqual([
			"Nightly Build",
			"build docs",
		]);
		expect(
			filterSwitcherItems(items, "build  docs").map((i) => i.label),
		).toEqual(["build docs"]);
		expect(filterSwitcherItems(items, "missing")).toEqual([]);
	});
});

describe("projectKind", () => {
	it("tells boards, Discussions and repositories apart", () => {
		expect(projectKind("https://github.com/users/me/projects/3")).toBe("board");
		expect(projectKind("me/repo/discussions")).toBe("discussions");
		expect(projectKind("me/repo/discussions/categories")).toBe("discussions");
		expect(projectKind("me/repo")).toBe("repo");
		expect(projectKind("me/discussions-bot")).toBe("repo");
		expect(projectKind("me/repo/projects/new")).toBe("repo");
	});
});

describe("projectItems", () => {
	it("links each project, keeping only the board's view query", () => {
		const items = projectItems(
			sw("project", "me/repo"),
			[
				project("me/repo", 2),
				project("https://github.com/orgs/o/projects/7"),
				project("me/repo/discussions"),
			],
			{ state: "running", tab: "jobs", view: "list", job: "12", dialog: "x" },
		);
		const query = { state: "running", tab: "jobs", view: "list" };
		expect(items).toEqual([
			{
				key: "me/repo",
				label: "me/repo",
				to: { path: "/agents/bot%20one/projects/me%2Frepo", query },
				icon: "repo",
				detail: "2 running",
				current: true,
			},
			{
				key: "https://github.com/orgs/o/projects/7",
				label: "https://github.com/orgs/o/projects/7",
				to: {
					path: "/agents/bot%20one/projects/https%3A%2F%2Fgithub.com%2Forgs%2Fo%2Fprojects%2F7",
					query,
				},
				icon: "board",
				detail: undefined,
				current: false,
			},
			{
				key: "me/repo/discussions",
				label: "me/repo/discussions",
				to: {
					path: "/agents/bot%20one/projects/me%2Frepo%2Fdiscussions",
					query,
				},
				icon: "discussions",
				detail: undefined,
				current: false,
			},
		]);
	});

	it("links a runtime watch under System → Watches", () => {
		const [item] = projectItems(sw("project", "", ""), [project("me/r")], {});
		expect(item.to).toEqual({ path: "/system/watches/me%2Fr", query: {} });
		expect(item.current).toBe(false);
	});
});

describe("taskItems", () => {
	it("lists named tasks with their type, paused state and dashboard", () => {
		const tasks: AgentTask[] = [
			{ name: "nightly" },
			{ name: "", prompt: "unnamed" },
			{ name: "on message", trigger: " Message ", enabled: false },
			{ name: "digest", enabled: true },
		];
		expect(taskItems(sw("task", "digest"), tasks)).toEqual([
			{
				key: "nightly",
				label: "nightly",
				to: "/agents/bot%20one/tasks/nightly",
				icon: "task",
				detail: undefined,
				current: false,
			},
			{
				key: "on message",
				label: "on message",
				to: "/agents/bot%20one/tasks/on%20message",
				icon: "workflow",
				detail: "Paused",
				current: false,
			},
			{
				key: "digest",
				label: "digest",
				to: "/agents/bot%20one/tasks/digest",
				icon: "task",
				detail: undefined,
				current: true,
			},
		]);
	});
});

describe("channelItems", () => {
	it("names each channel and picks its type icon", () => {
		const channels: AgentChannel[] = [
			{ type: "Slack", name: " team " },
			{ type: "discord", id: "guild-1", enabled: false },
			{ type: "signal" },
			{ type: "telegram", name: "tg" },
		];
		expect(channelItems(sw("channel", "guild-1"), channels)).toEqual([
			{
				key: "team",
				label: "team",
				to: "/agents/bot%20one/channels/team",
				icon: "slack",
				detail: undefined,
				current: false,
			},
			{
				key: "guild-1",
				label: "guild-1",
				to: "/agents/bot%20one/channels/guild-1",
				icon: "discord",
				detail: "Disabled",
				current: true,
			},
			{
				key: "signal",
				label: "signal",
				to: "/agents/bot%20one/channels/signal",
				icon: "signal",
				detail: undefined,
				current: false,
			},
			{
				key: "tg",
				label: "tg",
				to: "/agents/bot%20one/channels/tg",
				icon: "channel",
				detail: undefined,
				current: false,
			},
		]);
	});
});

describe("fileItems", () => {
	it("opens each file on the Files page, marking built-in files", () => {
		expect(
			fileItems(sw("file", "notes.md"), ["memory.md", "notes.md"]),
		).toEqual([
			{
				key: "memory.md",
				label: "memory.md",
				to: { path: "/agents/bot%20one/files", query: { file: "memory.md" } },
				icon: "builtin",
				detail: "Built-in",
				current: false,
			},
			{
				key: "notes.md",
				label: "notes.md",
				to: { path: "/agents/bot%20one/files", query: { file: "notes.md" } },
				icon: "file",
				detail: undefined,
				current: true,
			},
		]);
	});
});
