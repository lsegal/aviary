import { expect } from "@playwright/test";
import { type AviaryServer, test as serverTest } from "./aviaryServer";
import type { MCPClient } from "./mcpClient";
import { type StandInModel, startStandInModel } from "./standInModel";

// The fixture task-page real-server specs share: bot's model, vllm/test, is
// a local stand-in that replies "reply to <prompt>" (see standInModel.ts), so
// a run finishes fast, or stays running while its prompt has SLOW_MARKER and
// the stand-in has not been released. The stand-in closes after the server
// does, so a held run is still running when the server shuts down.

export const test = serverTest.extend<{ model: StandInModel }>({
	// biome-ignore lint/correctness/noEmptyPattern: Playwright needs the destructuring.
	model: async ({}, use) => {
		const model = await startStandInModel();
		await use(model);
		await model.close();
	},
	aviaryYaml: async ({ model }, use) => {
		// No precompiling: analysis requests would reach the stand-in too.
		await use(`models:
  providers:
    vllm:
      base_uri: ${model.url}
scheduler:
  precompute_tasks: false
`);
	},
});

/** Adds a prompt task to bot that fires hourly, so it only runs on demand. */
export async function addTask(
	aviary: AviaryServer,
	name: string,
	prompt: string,
	...flags: string[]
) {
	await aviary.cli(
		"task",
		"add",
		"bot",
		name,
		prompt,
		"--every",
		"1h",
		...flags,
	);
}

/** A job as job_list returns it. */
export interface Job {
	id: string;
	status: string;
}

/** The jobs job_list returns, for filter's task when it names one. */
export async function jobs(
	mcp: MCPClient,
	filter: { task?: string } = {},
): Promise<Job[]> {
	return (await mcp.callJSON<Job[] | null>("job_list", filter)) ?? [];
}

/** Waits until check passes for the jobs filter selects, and returns them. */
export async function waitForJobs(
	mcp: MCPClient,
	check: (jobs: Job[]) => boolean,
	filter: { task?: string } = {},
): Promise<Job[]> {
	let last: Job[] = [];
	await expect
		.poll(
			async () => {
				last = await jobs(mcp, filter);
				return check(last);
			},
			{ timeout: 30_000 },
		)
		.toBe(true);
	return last;
}
