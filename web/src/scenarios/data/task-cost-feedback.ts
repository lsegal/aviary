// Task cost feedback fixture data shared by
// web/src/scenarios/task-cost-feedback.component.test.ts and the Playwright
// spec web/e2e/task-cost-feedback.spec.ts. It imports no test runner, so both
// runners load it; each wires analyzerServer's tools into its own mockMCP.
// Analyses follow task_analyze's result (internal/mcp/task_analyze.go).

export type Analysis = Record<string, unknown>;

export const DETERMINISTIC: Analysis = {
	verdict: "deterministic",
	will_precompile: true,
	reason: "fixed URL check",
	estimate: { available: true, min_tokens: 0, max_tokens: 0 },
};

export const PARTIAL: Analysis = {
	verdict: "partial",
	will_precompile: false,
	reason: "summarizing needs judgment",
	model_steps: ["summarizing the results"],
	estimate: {
		available: true,
		min_tokens: 4600,
		max_tokens: 12400,
		min_cost_usd: 0.014,
		max_cost_usd: 0.05,
	},
};

export const NONDETERMINISTIC: Analysis = {
	verdict: "nondeterministic",
	will_precompile: false,
	reason: "open-ended search",
	estimate: { available: true, min_tokens: 2300, max_tokens: 2300 },
};

export const UNAVAILABLE: Analysis = {
	verdict: "nondeterministic",
	will_precompile: false,
	reason: "summaries need judgment",
	estimate: {
		available: false,
		reason: "depends on the size of fetched data",
		min_tokens: 0,
		max_tokens: 0,
	},
};

export interface Task {
	name: string;
	type?: string;
	prompt?: string;
	[key: string]: unknown;
}

/**
 * The MCP tools for one agent with `tasks` and an analyzer answering through
 * `analyze`, recording every task_analyze call that analyzes into `calls`.
 * Cache lookups (cached_only) are answered by `lookup`, a miss by default.
 * Pass `tools` to the runner's mockMCP.
 */
export function analyzerServer(
	analyze: (args: Record<string, unknown>) => Analysis | Promise<Analysis>,
	tasks: Task[] = [],
	lookup: (args: Record<string, unknown>) => Analysis = () => ({
		miss: true,
	}),
) {
	const config = {
		agents: [{ name: "assistant", model: "x/y", tasks }],
	};
	const calls: Record<string, unknown>[] = [];
	const tools = {
		agent_list: [
			{ id: "assistant", name: "assistant", model: "x/y", state: "idle" },
		],
		config_get: () => config,
		config_save: () => "ok",
		config_validate: [],
		config_task_convert_to_script: () => "task_compile_1",
		task_preview: (args?: Record<string, unknown>) => taskPreview(args ?? {}),
		task_analyze: (args?: Record<string, unknown>) => {
			if (args?.cached_only) return lookup(args);
			calls.push(args ?? {});
			return analyze(args ?? {});
		},
		job_list: [],
		session_list: [],
		auth_list: [],
		tool_list: [],
		agent_file_list: [],
	};
	return { calls, tools };
}

/**
 * task_preview's answer for args, with runs_per_30_days as the server gives
 * it: hourly interval and cron triggers fire 720 times, daily ones 30 times,
 * and one-time triggers have no rate.
 */
export function taskPreview(args: Record<string, unknown>) {
	const out = { description: "preview", next: [] as string[] };
	if (args.every === "1h" || args.schedule === "0 * * * *")
		return { ...out, runs_per_30_days: 720 };
	if (args.trigger === "daily" && args.at)
		return { ...out, runs_per_30_days: 30 };
	return out;
}
