import { expect, it } from "vitest";
import { createSSRApp, h } from "vue";
import { renderToString } from "vue/server-renderer";
import type { CLIStatus, FallbackJob } from "../../lib/projects";
import CLIProviderList from "./CLIProviderList.vue";

// #1582: the board's list of agent models and their quota is labelled for
// what it shows, not "CLI providers".

const CLIS: CLIStatus[] = [
	{
		name: "claude",
		models: ["opus"],
		quota: "week 65% left",
		quotaState: "known",
		signedIn: true,
	},
	{
		name: "gemini",
		models: [],
		quota: "",
		quotaState: "untracked",
		signedIn: false,
	},
];

const render = (props: {
	clis: readonly CLIStatus[];
	fallbackJobs?: readonly FallbackJob[];
	stacked?: boolean;
	testid?: string;
}) => renderToString(createSSRApp({ render: () => h(CLIProviderList, props) }));

it("labels the list as the agents' models and quota", async () => {
	const html = await render({ clis: CLIS, testid: "board-info-clis" });
	expect(html).toContain('aria-label="Models and quota"');
	expect(html).toContain(">Models &amp; quota</span>");
	expect(html).not.toContain("CLI providers");
	expect(html).toContain('data-testid="board-info-clis"');
	expect(html.match(/data-testid="cli-provider"/g)).toHaveLength(2);
	expect(html).toContain("week 65% left");
	expect(html).toContain("quota not tracked");
	expect(html).not.toContain("no quota reported");
});

// #2105: a project-level codex model's provider shows the quota the server
// reports for codex, and a tracked quota not read yet says so.
it("shows a project's codex quota and a quota not read yet", async () => {
	const html = await render({
		clis: [
			{
				name: "codex",
				models: ["gpt-6.1-terra"],
				quota: "5h 100% left, week 83% left",
				quotaState: "known",
				signedIn: true,
			},
			{
				name: "claude",
				models: ["opus"],
				quota: "",
				quotaState: "pending",
				signedIn: true,
			},
		],
	});
	expect(html).toMatch(
		/<b[^>]*>codex<\/b>.*gpt-6\.1-terra.*5h 100% left, week 83% left/s,
	);
	expect(html).toContain('data-quota-state="pending"');
	expect(html).toContain("quota not read yet");
	expect(html).not.toContain("no quota reported");
	expect(html).not.toContain("quota not tracked");
});

it("stacks one agent per line in the details", async () => {
	const html = await render({ clis: CLIS, stacked: true });
	expect(html).toContain("flex-col items-start");
});

// #2132: the popover names the running jobs quota moved to a fallback model.
it("lists the jobs running on fallback models", async () => {
	const html = await render({
		clis: CLIS,
		stacked: true,
		fallbackJobs: [
			{
				target: "o/r",
				number: 42,
				title: "Fix it",
				quotaSwitch:
					"switched codex/gpt-6.1-terra → claude/opus (codex 5h quota 0%)",
			},
		],
	});
	expect(html).toContain('data-testid="cli-fallback-jobs"');
	expect(html).toContain("On fallback models");
	expect(html.match(/data-testid="cli-fallback-job"/g)).toHaveLength(1);
	expect(html).toContain("#42");
	expect(html).toContain(
		"switched codex/gpt-6.1-terra → claude/opus (codex 5h quota 0%)",
	);
	expect(await render({ clis: CLIS })).not.toContain("cli-fallback-jobs");
});
