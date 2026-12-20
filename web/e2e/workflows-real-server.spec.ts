import { mkdir, writeFile } from "node:fs/promises";
import path from "node:path";
import { expect } from "@playwright/test";
import { type AviaryServer, test } from "./helpers/aviaryServer";
import { MCPClient } from "./helpers/mcpClient";

// Workflows created, changed, renamed and removed through the MCP tools of a
// real server (#3137). workflows.spec.ts covers the page on a mocked MCP, and
// internal/mcp/workflow_tools_test.go the tools in process; these go through
// the config on disk, as a restart reads it.

/**
 * bot's Slack channels: Team (ID T0TEAM), Ops (ID T0OPS) and T0BUILDS, which
 * has no name, so tasks refer to it by its ID.
 */
test.use({
	aviaryYaml: `    channels:
      - {type: slack, id: T0TEAM, name: Team, token: xoxb-fake, url: xapp-fake, enabled: false}
      - {type: slack, id: T0OPS, name: Ops, token: xoxb-fake, url: xapp-fake, enabled: false}
      - {type: slack, id: T0BUILDS, token: xoxb-fake, url: xapp-fake, enabled: false}
`,
});

interface Task {
	name: string;
	trigger?: string;
	channel?: string;
	target?: string;
	model?: string | string[];
	model_balance?: string;
	overlap?: string;
	match?: string;
	enabled?: boolean;
}

interface PreviewMessage {
	text: string;
	matches: boolean;
}

const call = (aviary: AviaryServer, tool: string, args: object = {}) =>
	new MCPClient(aviary).callTool(tool, args);

/** bot's tasks and workflows as the config on disk holds them. */
async function tasks(aviary: AviaryServer): Promise<Task[]> {
	const cfg = JSON.parse(await call(aviary, "config_get")) as {
		agents?: { name: string; tasks?: Task[] }[];
	};
	return cfg.agents?.find((a) => a.name === "bot")?.tasks ?? [];
}

async function task(aviary: AviaryServer, name: string): Promise<Task> {
	const found = (await tasks(aviary)).find((t) => t.name === name);
	expect(found, `task ${name}`).toBeDefined();
	return found as Task;
}

/** Creates a workflow on channel with task_schedule, without precompiling. */
const schedule = (aviary: AviaryServer, args: Record<string, unknown>) =>
	call(aviary, "task_schedule", {
		agent: "bot",
		trigger: "message",
		content: "Triage it.",
		precompile: false,
		...args,
	});

/**
 * `aviary doctor` passes: the config validates, so the next `aviary serve`
 * starts instead of exiting with configuration errors.
 */
async function expectDoctorClean(aviary: AviaryServer) {
	// doctor also fails on the unreachable vllm provider, so only its
	// Validation section counts.
	const out = await aviary.cli("doctor").catch((err: Error) => err.message);
	const validation = /\nValidation\n─+\n([\s\S]*?)\n\n/.exec(out)?.[1];
	expect(validation, out).toBeDefined();
	expect(validation).not.toContain("[ERROR]");
}

/**
 * Writes the conversation entry Team received: texts from user U1, oldest
 * first.
 */
async function seedConversation(
	aviary: AviaryServer,
	entry: string,
	texts: string[],
) {
	const dir = path.join(aviary.agentDir, "sessions");
	await mkdir(dir, { recursive: true });
	const name = `slack:${entry}`;
	const start = Date.now() - texts.length * 1000;
	const at = (i: number) => new Date(start + i * 1000).toISOString();
	const lines = [
		{ id: name, name, type: "channel", created_at: at(0), updated_at: at(0) },
		...texts.map((content, i) => ({
			id: `msg-${i}`,
			role: "user",
			sender: { id: "U1", name: "Alice", participant: true },
			content,
			timestamp: at(i),
		})),
	];
	await writeFile(
		path.join(dir, `slack_${entry}.jsonl`),
		`${lines.map((l) => JSON.stringify(l)).join("\n")}\n`,
	);
	// bot has several Slack channels, so the session names the one it is on.
	await writeFile(
		path.join(dir, `slack_${entry}.channels.json`),
		JSON.stringify({
			session_id: name,
			agent_id: "bot",
			channels: [{ type: "slack", configured_id: "T0TEAM", id: entry }],
		}),
	);
}

async function preview(
	aviary: AviaryServer,
	match: string,
	limit?: number,
): Promise<PreviewMessage[]> {
	return JSON.parse(
		await call(aviary, "workflow_preview", {
			agent: "bot",
			channel: "Team",
			entry: "C1",
			match,
			...(limit === undefined ? {} : { limit }),
		}),
	) as PreviewMessage[];
}

test("a wildcard match takes messages containing * and ? (#3134)", async ({
	aviary,
}) => {
	await seedConversation(aviary, "C1", [
		"crash",
		"**crash** in prod",
		"*crash*",
		"deploy *staging*",
		"is it a crash?",
		"all good",
	]);

	const matched = async (match: string) =>
		(await preview(aviary, match)).filter((m) => m.matches).map((m) => m.text);

	expect(await matched("*crash*")).toEqual([
		"crash",
		"**crash** in prod",
		"*crash*",
		"is it a crash?",
	]);
	expect(await matched("deploy *")).toEqual(["deploy *staging*"]);
	expect(await matched("*?")).toHaveLength(6);
	expect(await matched("*crash?")).toEqual(["*crash*", "is it a crash?"]);
});

test("workflow_preview tests at most the latest 100 messages (#3136)", async ({
	aviary,
}) => {
	await seedConversation(
		aviary,
		"C1",
		Array.from({ length: 120 }, (_, i) => `message ${i}`),
	);

	expect(await preview(aviary, "")).toHaveLength(20);
	const all = await preview(aviary, "", 150);
	expect(all).toHaveLength(100);
	expect(all[0]?.text).toBe("message 20");
	expect(all.at(-1)?.text).toBe("message 119");
});

test.describe("task_schedule refuses a workflow the config would reject (#3135)", () => {
	for (const [what, args] of [
		["a target on a missing channel", { target: "channel:Missing" }],
		["an invalid model", { model: "nonsense" }],
		["an unknown overlap", { overlap: "bogus" }],
		[
			"an unknown model_balance",
			{ model: "vllm/a,vllm/b", model_balance: "zigzag" },
		],
	] as const) {
		test(`with ${what}`, async ({ aviary }) => {
			await expect(
				schedule(aviary, { name: "bad", channel: "Ops", ...args }),
			).rejects.toThrow();
			expect((await tasks(aviary)).map((t) => t.name)).not.toContain("bad");
			await expectDoctorClean(aviary);
		});
	}

	test("and task_update refuses a target on a missing channel", async ({
		aviary,
	}) => {
		await schedule(aviary, { name: "triage", channel: "Ops" });
		await expect(
			call(aviary, "task_update", {
				name: "bot/triage",
				target: "channel:Missing",
			}),
		).rejects.toThrow();
		expect((await task(aviary, "triage")).target ?? "").toBe("");
		await expectDoctorClean(aviary);
	});
});

test("model_balance survives creating and updating a workflow (#3136)", async ({
	aviary,
}) => {
	await schedule(aviary, {
		name: "balanced",
		channel: "Team",
		model: "vllm/a,vllm/b",
		model_balance: "random",
	});
	expect(await task(aviary, "balanced")).toMatchObject({
		model: ["vllm/a", "vllm/b"],
		model_balance: "random",
	});

	await call(aviary, "task_update", {
		name: "bot/balanced",
		match: "*deploy*",
	});
	expect(await task(aviary, "balanced")).toMatchObject({
		model: ["vllm/a", "vllm/b"],
		model_balance: "random",
	});
	await expectDoctorClean(aviary);
});

/**
 * A workflow on Team, a hand-written workflow on T0BUILDS by its ID, and
 * tasks on other channels that deliver to channel:Team and channel:T0BUILDS.
 */
async function seedChannelReferences(aviary: AviaryServer) {
	await schedule(aviary, { name: "on-team", channel: "Team" });
	await writeFile(
		path.join(aviary.agentDir, "tasks", "on-builds.md"),
		"---\ntype: prompt\ntrigger: message\nchannel: T0BUILDS\nprecompile: false\n---\n\nTriage the build.\n",
	);
	expect((await task(aviary, "on-builds")).channel).toBe("T0BUILDS");
	await schedule(aviary, {
		name: "ops-to-team",
		channel: "Ops",
		target: "channel:Team",
	});
	await schedule(aviary, {
		name: "ops-to-builds",
		channel: "Ops",
		target: "channel:T0BUILDS",
	});
	await call(aviary, "task_schedule", {
		agent: "bot",
		name: "daily-to-team",
		content: "Report.",
		schedule: "0 9 * * *",
		target: "channel:Team",
		precompile: false,
	});
	await expectDoctorClean(aviary);
}

test("channel_rename moves the channel's workflows and the targets on it", async ({
	aviary,
}) => {
	await seedChannelReferences(aviary);

	await call(aviary, "channel_rename", {
		agent: "bot",
		channel: "Team",
		new_name: "Alerts",
	});
	await call(aviary, "channel_rename", {
		agent: "bot",
		channel: "T0BUILDS",
		new_name: "Builds",
	});

	expect((await task(aviary, "on-team")).channel).toBe("Alerts");
	expect((await task(aviary, "on-builds")).channel).toBe("Builds");
	expect(await task(aviary, "ops-to-team")).toMatchObject({
		channel: "Ops",
		target: "channel:Alerts",
	});
	expect(await task(aviary, "ops-to-builds")).toMatchObject({
		channel: "Ops",
		target: "channel:Builds",
	});
	expect((await task(aviary, "daily-to-team")).target).toBe("channel:Alerts");
	await expectDoctorClean(aviary);
});

test("channel_remove deletes the channel's workflows and clears targets on it", async ({
	aviary,
}) => {
	await seedChannelReferences(aviary);

	for (const channel of ["Team", "T0BUILDS"])
		await call(aviary, "channel_remove", {
			agent: "bot",
			channel,
			delete_data: true,
		});

	const left = await tasks(aviary);
	expect(left.map((t) => t.name).sort()).toEqual([
		"daily-to-team",
		"ops-to-builds",
		"ops-to-team",
	]);
	for (const t of left) expect(t.target ?? "", t.name).toBe("");
	await expectDoctorClean(aviary);
});

test("task_schedule with a paused workflow's name replaces it, active again", async ({
	aviary,
}) => {
	await schedule(aviary, {
		name: "triage",
		channel: "Team",
		match: "*crash*",
		model: "vllm/a,vllm/b",
	});
	await call(aviary, "task_update", { name: "bot/triage", enabled: false });
	expect((await task(aviary, "triage")).enabled).toBe(false);

	const out = await schedule(aviary, {
		name: "triage",
		channel: "Team",
		match: "*deploy*",
	});
	expect(out).toContain(`Workflow "triage" updated`);

	const saved = (await tasks(aviary)).filter((t) => t.name === "triage");
	expect(saved).toHaveLength(1);
	expect(saved[0]?.match).toBe("*deploy*");
	expect(saved[0]?.enabled ?? true).toBe(true);
	expect(saved[0]?.model ?? []).toEqual([]);
});
