import { describe, expect, it } from "vitest";
import {
	activeScheduleRun,
	age,
	boardItems,
	type CLIStatus,
	cliProblem,
	cliProblemSummary,
	cliQuotaText,
	diffLines,
	diffStat,
	finishedScheduleRun,
	formatFire,
	githubURL,
	isHeartbeatLine,
	issueSearchURL,
	jobPath,
	lifecycleStep,
	nextRunText,
	normalizeEvents,
	normalizeGitHubRateLimit,
	normalizeJob,
	normalizeJobDetail,
	normalizeJobList,
	normalizeQueueCandidates,
	normalizeQueueResults,
	normalizeSchedule,
	normalizeStatus,
	normalizeUpcoming,
	type ProjectSchedule,
	parseIssueNumbers,
	projectPath,
	projectSlotsLabel,
	pullRequestStateLabel,
	rateLimitSummary,
	runResultClass,
	runResultIcon,
	runResultLabel,
	scheduleLastRun,
	scheduleNext,
	scheduleRunDot,
	shortProjectName,
	summarizeProjects,
	summarizePrompt,
	targetLink,
	toolCallSummary,
	triggerSummary,
	UP_NEXT_WINDOW_MS,
	type UpcomingRun,
	until,
	upNextRuns,
	waitText,
	withRunSummaries,
} from "./projects";

const run = (task_id: string, at: string) => ({
	task_id,
	name: task_id.split("/")[1],
	at,
});

describe("normalizeUpcoming", () => {
	it("keeps each task's soonest fire only, soonest first (#1574)", () => {
		const runs = normalizeUpcoming([
			run("a/every-30s", "2026-11-27T10:00:30Z"),
			run("a/every-minute", "2026-11-27T10:00:50Z"),
			run("a/every-30s", "2026-11-27T10:01:00Z"),
			run("a/nightly", "2026-11-28T02:00:00Z"),
			run("a/every-minute", "2026-11-27T10:01:50Z"),
			run("a/every-30s", "2026-11-27T10:00:10Z"),
		]);
		expect(runs).toEqual([
			{
				id: "a/every-30s",
				name: "every-30s",
				project: "",
				at: "2026-11-27T10:00:10Z",
			},
			{
				id: "a/every-minute",
				name: "every-minute",
				project: "",
				at: "2026-11-27T10:00:50Z",
			},
			{
				id: "a/nightly",
				name: "nightly",
				project: "",
				at: "2026-11-28T02:00:00Z",
			},
		]);
	});

	it("returns nothing for a payload that is not a list", () => {
		expect(normalizeUpcoming(null)).toEqual([]);
		expect(normalizeUpcoming({})).toEqual([]);
	});
});

describe("upNextRuns", () => {
	const now = Date.parse("2026-11-27T10:00:00Z");
	const due = (id: string, minutes: number): UpcomingRun => ({
		id,
		name: id,
		project: "o/r",
		at: new Date(now + minutes * 60_000).toISOString(),
	});

	it("defaults to a five-minute window (#1577)", () => {
		expect(UP_NEXT_WINDOW_MS).toBe(5 * 60_000);
	});

	it("keeps runs due within the window only (#1577)", () => {
		const runs = [due("soon", 3), due("edge", 5), due("later", 10)];
		expect(upNextRuns(runs, now).map((r) => r.id)).toEqual(["soon", "edge"]);
	});

	it("adds a run as it enters the window (#1577)", () => {
		const runs = [due("later", 10)];
		expect(upNextRuns(runs, now)).toEqual([]);
		expect(upNextRuns(runs, now + 5 * 60_000).map((r) => r.id)).toEqual([
			"later",
		]);
	});

	it("drops a run once its time passes (#1577)", () => {
		const runs = [due("soon", 1)];
		expect(upNextRuns(runs, now + 60_000)).toEqual([]);
		expect(upNextRuns(runs, now + 61_000)).toEqual([]);
	});

	it("takes a custom window", () => {
		expect(upNextRuns([due("later", 10)], now, 15 * 60_000)).toHaveLength(1);
	});
});

const cli = (name: string, quota: string, signedIn = true): CLIStatus => ({
	name,
	models: [],
	quota,
	quotaState: quota ? "known" : "untracked",
	signedIn,
});

describe("cliProblem (#1580)", () => {
	it("flags signed-out, exhausted and failing providers", () => {
		expect(cliProblem(cli("gemini", "signed out", false))).toBe("signed out");
		expect(cliProblem(cli("claude", "session 0% left, week 40% left"))).toBe(
			"out of quota",
		);
		expect(cliProblem(cli("claude", "0% of 5h quota left"))).toBe(
			"out of quota",
		);
		expect(cliProblem(cli("codex", "quota exhausted"))).toBe("out of quota");
		expect(cliProblem(cli("codex", "unavailable: timed out"))).toBe("error");
	});

	it("leaves healthy and untracked providers alone", () => {
		for (const quota of [
			"week 70% left",
			"10% left",
			"100% left",
			"38% of 5h quota left",
			"quota ok",
			"",
			"not tracked",
		])
			expect(cliProblem(cli("claude", quota)), quota).toBe("");
	});

	it("summarizes every provider with a problem", () => {
		expect(cliProblemSummary([cli("claude", "week 70% left")])).toBe("");
		expect(
			cliProblemSummary([
				cli("claude", "week 0% left"),
				cli("codex", "quota ok"),
				cli("gemini", "signed out", false),
			]),
		).toBe(
			"CLI provider needs attention: claude out of quota, gemini signed out",
		);
	});
});

describe("withRunSummaries", () => {
	it("gives each run its task's summary, or the start of its prompt", () => {
		const schedules = [
			normalizeSchedule({
				id: "a/x",
				type: "project",
				prompt: "Long prompt",
				summary: "Does x.",
			}),
			normalizeSchedule({
				id: "a/y",
				type: "project",
				prompt: "Triage issues",
			}),
		];
		const runs: UpcomingRun[] = [
			{ id: "a/x", name: "x", project: "o/r", at: "2026-11-27T10:00:00Z" },
			{ id: "a/y", name: "y", project: "o/r", at: "2026-11-27T10:01:00Z" },
			{ id: "a/z", name: "z", project: "o/r", at: "2026-11-27T10:02:00Z" },
		];
		expect(withRunSummaries(runs, schedules).map((r) => r.summary)).toEqual([
			"Does x.",
			"Triage issues",
			undefined,
		]);
	});
});

describe("targetLink (#1724)", () => {
	it("links an OWNER/REPO target's repository, filtered issues and pull requests", () => {
		expect(targetLink("lsegal/aviary", "assignee:@me")).toEqual({
			kind: "Repository",
			label: "lsegal/aviary",
			href: "https://github.com/lsegal/aviary",
			issues:
				"https://github.com/lsegal/aviary/issues?q=is%3Aissue%20is%3Aopen%20assignee%3A%40me",
			pulls: "https://github.com/lsegal/aviary/pulls",
		});
		expect(targetLink("https://github.com/o/r/", "").href).toBe(
			"https://github.com/o/r",
		);
	});

	it("links a project or Discussions board's URL, with no repository links", () => {
		for (const [target, kind] of [
			["https://github.com/orgs/acme/projects/3", "Project"],
			["https://github.com/o/r/projects/2", "Project"],
			["https://github.com/o/r/discussions", "Discussions"],
			["https://github.com/o/r/discussions/categories/ideas", "Discussions"],
		] as const) {
			const link = targetLink(target, "assignee:@me");
			expect(link.kind, target).toBe(kind);
			expect(link.href).toBe(target);
			expect(link.label).toBe(target.replace("https://github.com/", ""));
			expect(link.issues).toBe("");
			expect(link.pulls).toBe("");
		}
	});

	it("keeps a filter's own state and type in its issue search", () => {
		const q = (filter: string) =>
			decodeURIComponent(
				new URL(issueSearchURL("o/r", filter)).searchParams.get("q") ?? "",
			);
		expect(q("")).toBe("is:issue is:open");
		expect(q("is:closed label:bug")).toBe("is:issue is:closed label:bug");
		expect(q("is:pr is:open")).toBe("is:pr is:open");
		expect(q("state:open type:issue")).toBe("state:open type:issue");
	});
});

// #2105: a project's board tells a quota reading, a tracked quota not read
// yet and an untracked provider apart, instead of "no quota reported".
describe("CLI quota states (#2105)", () => {
	const clis = normalizeStatus({
		clis: [
			{
				name: "codex",
				models: ["gpt-6.1-terra"],
				quota: "5h 100% left, week 83% left",
				quota_state: "known",
			},
			{ name: "claude", models: ["opus"], quota: "", quota_state: "pending" },
			{ name: "quiet", models: [], quota: "", quota_state: "untracked" },
		],
	}).clis;

	it("reads each provider's quota state", () => {
		expect(clis.map((c) => [c.name, c.quotaState])).toEqual([
			["codex", "known"],
			["claude", "pending"],
			["quiet", "untracked"],
		]);
	});

	it("names each state in its own words", () => {
		expect(clis.map(cliQuotaText)).toEqual([
			"5h 100% left, week 83% left",
			"quota not read yet",
			"quota not tracked",
		]);
	});
});

describe("GitHub rate limit", () => {
	it("normalizes the budget, or null when status omits it", () => {
		expect(normalizeGitHubRateLimit(undefined)).toBeNull();
		expect(normalizeGitHubRateLimit(null)).toBeNull();
		expect(
			normalizeGitHubRateLimit({
				limited: true,
				remaining: 0,
				limit: 5000,
				reset: "2026-12-06T10:30:00Z",
			}),
		).toEqual({
			limited: true,
			remaining: 0,
			limit: 5000,
			reset: "2026-12-06T10:30:00Z",
		});
		expect(normalizeGitHubRateLimit({ remaining: "x" })).toEqual({
			limited: false,
			remaining: 0,
			limit: 0,
			reset: "",
		});
	});

	it("summarizes a spent budget only", () => {
		const rate = { limited: true, remaining: 0, limit: 5000, reset: "" };
		expect(rateLimitSummary(null)).toBe("");
		expect(rateLimitSummary({ ...rate, limited: false })).toBe("");
		expect(rateLimitSummary(rate)).toBe("GitHub rate-limited");
		expect(rateLimitSummary({ ...rate, reset: "not a time" })).toBe(
			"GitHub rate-limited",
		);
		expect(
			rateLimitSummary({ ...rate, reset: "2026-12-06T10:30:00Z" }),
		).toMatch(/^GitHub rate-limited until \S/);
	});
});

describe("normalizeEvents", () => {
	it("normalizes every event kind and drops unknown ones", () => {
		const events = normalizeEvents([
			{ kind: "message", time: "t1", text: "hi" },
			{ kind: "reasoning", time: "t2", text: "think" },
			{
				kind: "tool_call",
				time: "t3",
				call_id: "c1",
				name: "Read",
				input: { path: "a" },
			},
			{
				kind: "tool_result",
				call_id: "c1",
				output: "ok",
				is_error: true,
				images: ["img"],
			},
			{ kind: "tool_result", call_id: "missing", output: "lost" },
			{ kind: "file_change", time: "t4", path: "a.ts", diff: "+x" },
			{
				kind: "plan",
				time: "t5",
				items: [{ text: "one", status: "done" }, { text: "two" }],
			},
			{
				kind: "usage",
				time: "t6",
				usage: { input_tokens: 10, output_tokens: 5, cost_usd: 0.25 },
			},
			{
				kind: "comment_relay",
				time: "t7",
				author: "lsegal",
				text: "do it",
				url: "u",
				source: "issue",
			},
			{ kind: "system", time: "t8", text: "PR opened" },
			{ kind: "mystery", time: "t9" },
			"not an object",
		]);
		expect(events).toEqual([
			{ kind: "message", time: "t1", text: "hi" },
			{ kind: "reasoning", time: "t2", text: "think" },
			{
				kind: "tool_call",
				time: "t3",
				callID: "c1",
				name: "Read",
				input: { path: "a" },
				result: { output: "ok", error: true, images: ["img"] },
			},
			{ kind: "file_change", time: "t4", path: "a.ts", diff: "+x" },
			{
				kind: "plan",
				time: "t5",
				items: [
					{ text: "one", status: "done" },
					{ text: "two", status: "pending" },
				],
			},
			{
				kind: "usage",
				time: "t6",
				inputTokens: 10,
				outputTokens: 5,
				cost: 0.25,
			},
			{
				kind: "comment_relay",
				time: "t7",
				author: "lsegal",
				body: "do it",
				url: "u",
				source: "issue",
			},
			{ kind: "system", time: "t8", text: "PR opened" },
		]);
	});

	it("folds a command's completion into the row that started it", () => {
		const events = normalizeEvents([
			{
				kind: "command",
				time: "t1",
				call_id: "x",
				command: "go test",
				status: "running",
			},
			{
				kind: "command",
				time: "t2",
				call_id: "x",
				output: "FAIL",
				exit_code: 1,
			},
			{
				kind: "command",
				time: "t3",
				call_id: "y",
				command: "ls",
				output: "a",
				exit_code: 0,
			},
			{ kind: "command", time: "t4", command: "pwd", is_error: true },
		]);
		expect(events).toEqual([
			{
				kind: "command",
				time: "t1",
				callID: "x",
				command: "go test",
				output: "FAIL",
				exitCode: 1,
				running: false,
				failed: true,
			},
			{
				kind: "command",
				time: "t3",
				callID: "y",
				command: "ls",
				output: "a",
				exitCode: 0,
				running: false,
				failed: false,
			},
			{
				kind: "command",
				time: "t4",
				callID: "",
				command: "pwd",
				output: "",
				exitCode: null,
				running: false,
				failed: true,
			},
		]);
	});
});

describe("normalizeJob", () => {
	it("reads a job's clone state, or derives it from its checkout", () => {
		expect(normalizeJob({ checkout_state: "reused" }).cloneState).toBe(
			"reused",
		);
		expect(normalizeJob({ checkout_directory: "/tmp/x" }).cloneState).toBe(
			"present",
		);
		expect(normalizeJob({}).cloneState).toBe("none");
	});

	it("prefers a job detail's raw output over its scrollback", () => {
		expect(
			normalizeJobDetail({ scrollback: "a\nb\n", raw_output: ["raw"] }).output,
		).toEqual(["raw"]);
		const detail = normalizeJobDetail({
			scrollback: "a\r\nb\n",
			raw_output: "",
		});
		expect(detail.output).toEqual(["a", "b"]);
		expect(detail.events).toEqual([]);
	});
});

describe("lifecycleStep", () => {
	const detail = (job: Record<string, unknown>, events: unknown[] = []) =>
		normalizeJobDetail({ ...job, events });

	it("is done once the pull request merged or the job completed with one", () => {
		expect(lifecycleStep(detail({ pull_request_state: "merged" }))).toEqual({
			step: 5,
			done: true,
		});
		expect(
			lifecycleStep(detail({ status: "complete", pull_request: 3 })),
		).toEqual({ step: 5, done: true });
		expect(
			lifecycleStep(detail({}, [{ kind: "system", text: "PR Merged" }])),
		).toEqual({ step: 5, done: true });
	});

	it("advances through the steps its system events name", () => {
		expect(lifecycleStep(detail({}))).toEqual({ step: 0, done: false });
		expect(
			lifecycleStep(
				detail({}, [{ kind: "system", text: "Opened pull request" }]),
			),
		).toEqual({ step: 1, done: false });
		expect(
			lifecycleStep(
				detail({ pull_request: 2 }, [
					{ kind: "message", text: "working" },
					{ kind: "comment_relay", text: "hi" },
				]),
			),
		).toEqual({ step: 2, done: false });
		expect(
			lifecycleStep(detail({}, [{ kind: "system", text: "Marked ready" }])),
		).toEqual({ step: 3, done: false });
		expect(
			lifecycleStep(detail({}, [{ kind: "system", text: "Waiting on CI" }])),
		).toEqual({ step: 4, done: false });
		expect(lifecycleStep(detail({ pull_request_state: "open" }))).toEqual({
			step: 4,
			done: false,
		});
	});
});

describe("waitText and until", () => {
	const now = Date.parse("2026-12-06T10:00:00Z");

	it("says what a job waits on and when it wakes", () => {
		expect(waitText({ waitingReason: "", wakeAt: "" }, now)).toBe("");
		expect(waitText({ waitingReason: "CI", wakeAt: "" }, now)).toBe("CI");
		expect(
			waitText({ waitingReason: "CI", wakeAt: "2026-12-06T09:00:00Z" }, now),
		).toBe("CI");
		expect(
			waitText({ waitingReason: "CI", wakeAt: "2026-12-06T10:14:00Z" }, now),
		).toBe("CI · wakes in 14m");
	});

	it("counts down to a time", () => {
		expect(until("bad", now)).toBe("");
		expect(until("2026-12-06T09:59:00Z", now)).toBe("now");
		expect(until("2026-12-06T13:00:00Z", now)).toBe("in 3h");
		expect(nextRunText("bad", now)).toBe("");
		expect(nextRunText("2026-12-06T10:03:00Z", now)).toMatch(/^in 3m \(.+\)$/);
	});
});

const schedule = (over: Record<string, unknown> = {}): ProjectSchedule =>
	normalizeSchedule({ id: "s1", name: "nightly", ...over });

const historyRun = (status: string, fire_time: string, summary = "") => ({
	status,
	fire_time,
	summary,
});

describe("normalizeSchedule triggers and history", () => {
	it("infers a trigger from its fields when the type is missing", () => {
		expect(schedule({ trigger_type: "cron" }).trigger).toBe("cron");
		expect(schedule({ every: "5m" }).trigger).toBe("interval");
		expect(schedule({ days: "mon", at: "02:00" }).trigger).toBe("weekly");
		expect(schedule({ at: "02:00" }).trigger).toBe("daily");
		expect(schedule({ schedule: "0 2 * * *" }).trigger).toBe("cron");
		expect(schedule().trigger).toBe("once");
	});

	it("lists history most recent first", () => {
		const s = schedule({
			history: [
				{
					fire_time: "a",
					reason: "schedule",
					status: "completed",
					summary: "ok",
					duration_ms: 12,
				},
				{ fire_time: "b", status: "failed" },
			],
		});
		expect(s.history).toEqual([
			{
				fireTime: "b",
				reason: "",
				status: "failed",
				summary: "",
				durationMS: 0,
			},
			{
				fireTime: "a",
				reason: "schedule",
				status: "completed",
				summary: "ok",
				durationMS: 12,
			},
		]);
	});

	it("describes its trigger in words", () => {
		expect(triggerSummary(schedule({ description: "every night" }))).toBe(
			"every night",
		);
		expect(triggerSummary(schedule())).toBe("once");
		expect(triggerSummary(schedule({ start_at: "bad" }))).toBe("once at bad");
		expect(triggerSummary(schedule({ every: "5m" }))).toBe("every 5m (Local)");
		expect(triggerSummary(schedule({ at: "02:00", timezone: "UTC" }))).toBe(
			"daily at 02:00 (UTC)",
		);
		expect(triggerSummary(schedule({ days: "mon", at: "02:00" }))).toBe(
			"weekly on mon at 02:00 (Local)",
		);
		expect(triggerSummary(schedule({ schedule: "0 2 * * *" }))).toBe(
			"cron 0 2 * * * (Local)",
		);
		expect(formatFire("2026-12-06T10:00:00Z")).not.toBe("2026-12-06T10:00:00Z");
	});
});

describe("schedule runs", () => {
	it("finds the run in flight", () => {
		expect(activeScheduleRun(schedule())).toBeUndefined();
		expect(
			activeScheduleRun(schedule({ history: [historyRun("running", "a")] }))
				?.status,
		).toBe("running");
		expect(
			activeScheduleRun(schedule({ history: [historyRun("completed", "a")] })),
		).toBeUndefined();
	});

	it("says what is next for a schedule", () => {
		expect(scheduleNext(schedule({ enabled: false }))).toEqual({
			kind: "paused",
		});
		const entryJob = (next: Record<string, unknown>, state = "scheduled") =>
			normalizeJob({ kind: "schedule", state, recent_runs: [], next_run: next })
				.schedule;
		expect(scheduleNext(schedule(), entryJob({ paused: true }))).toEqual({
			kind: "paused",
		});
		expect(scheduleNext(schedule(), entryJob({ queued: true }))).toEqual({
			kind: "queued",
		});
		expect(
			scheduleNext(
				schedule({
					history: [historyRun("running", "b"), historyRun("queued", "a")],
				}),
			),
		).toEqual({ kind: "queued" });
		expect(scheduleNext(schedule({ next_run: "x" }))).toEqual({
			kind: "next",
			at: "x",
		});
		expect(scheduleNext(schedule(), entryJob({ at: "y" }))).toEqual({
			kind: "next",
			at: "y",
		});
		expect(
			scheduleNext(schedule({ history: [historyRun("running", "a")] })),
		).toEqual({ kind: "running" });
		expect(scheduleNext(schedule(), entryJob({}, "running"))).toEqual({
			kind: "running",
		});
		expect(scheduleNext(schedule())).toEqual({ kind: "none" });
	});

	it("reads a finished history run's result", () => {
		expect(
			finishedScheduleRun({
				fireTime: "a",
				reason: "",
				status: "running",
				summary: "",
				durationMS: 0,
			}),
		).toBeUndefined();
		const finished = (status: string, summary = "") =>
			finishedScheduleRun({
				fireTime: "a",
				reason: "",
				status,
				summary,
				durationMS: 0,
			});
		expect(finished("completed", "\n  done  \nmore")).toEqual({
			result: "succeeded",
			at: "a",
			summary: "done",
			status: "completed",
		});
		expect(finished("completed", "fell back to the model")?.result).toBe(
			"fallback",
		);
		expect(finished("failed")?.result).toBe("failed");
		expect(finished("canceled")?.result).toBe("failed");
		expect(finished("skipped")?.result).toBe("");
	});

	it("takes the newer of the board's and the history's last run", () => {
		const entry = (finished: string) =>
			normalizeJob({
				kind: "schedule",
				recent_runs: [],
				last_run: {
					number: 7,
					status: "complete",
					result: "succeeded",
					finished,
					summary: "board",
				},
			}).schedule;
		const s = schedule({
			history: [
				historyRun("skipped", "2026-12-06T12:00:00Z"),
				historyRun("failed", "2026-12-06T11:00:00Z", "history"),
			],
		});
		expect(scheduleLastRun(schedule())).toBeUndefined();
		expect(scheduleLastRun(s)?.summary).toBe("history");
		expect(
			scheduleLastRun(schedule(), entry("2026-12-06T10:00:00Z"))?.number,
		).toBe(7);
		expect(scheduleLastRun(s, entry("2026-12-06T10:00:00Z"))?.summary).toBe(
			"history",
		);
		expect(scheduleLastRun(s, entry("2026-12-06T13:00:00Z"))?.summary).toBe(
			"board",
		);
	});

	it("marks, colors and names each result", () => {
		expect(
			["succeeded", "failed", "fallback", ""].map((r) =>
				runResultIcon(r as never),
			),
		).toEqual(["✓", "✖", "⚠", "•"]);
		expect(
			["succeeded", "failed", "fallback", ""].map((r) =>
				runResultClass(r as never),
			),
		).toEqual([
			"text-green-500",
			"text-red-500",
			"text-amber-500",
			"text-gray-400",
		]);
		expect(
			["succeeded", "failed", "fallback", ""].map((r) =>
				runResultLabel(r as never),
			),
		).toEqual(["Succeeded", "Failed", "Fell back to the model", ""]);
		expect(
			["completed", "failed", "running", "queued", "retrying", "skipped"].map(
				scheduleRunDot,
			),
		).toEqual([
			"bg-green-500",
			"bg-red-500",
			"bg-blue-500",
			"bg-blue-500",
			"bg-blue-500",
			"bg-gray-400",
		]);
	});
});

describe("boardItems", () => {
	it("orders running, waiting, idle cards by next run, then finished jobs", () => {
		const later = schedule({ id: "later", next_run: "2026-12-06T12:00:00Z" });
		const sooner = schedule({ id: "sooner", next_run: "2026-12-06T11:00:00Z" });
		const paused = schedule({
			id: "paused",
			enabled: false,
			next_run: "2026-12-06T10:30:00Z",
		});
		const untimed = schedule({ id: "untimed" });
		const inFlight = schedule({
			id: "in-flight",
			history: [historyRun("running", "2026-12-06T09:00:00Z")],
		});
		const running = normalizeJob({
			key: "r",
			status: "active",
			started: "2026-12-06T09:30:00Z",
		});
		const waiting = normalizeJob({ key: "w", status: "waiting" });
		const done = normalizeJob({ key: "d", status: "complete" });
		const items = boardItems(
			[later, untimed, paused, sooner, inFlight],
			[],
			[done, waiting, running],
		);
		expect(
			items.map((i) => (i.kind === "job" ? i.job.id : i.schedule.id)),
		).toEqual([
			"r",
			"in-flight",
			"w",
			"sooner",
			"later",
			"untimed",
			"paused",
			"d",
		]);
	});
});

describe("normalizeStatus GitHub session and fallbacks", () => {
	it("reads browser delivery's sign-in and quota-switched jobs", () => {
		const status = normalizeStatus({
			github: {
				signed_out: true,
				url: "https://github.com/login",
				status: 401,
				last_error: "nope",
			},
			fallback_jobs: [
				{ target: "o/r", number: 4, title: "Fix", quota_switch: "codex" },
				{ target: "o/r", number: 5 },
			],
		});
		expect(status.github).toEqual({
			signedOut: true,
			signingIn: false,
			url: "https://github.com/login",
			httpStatus: 401,
			since: "",
			windowUnavailable: "",
			lastError: "nope",
		});
		expect(status.fallbackJobs).toEqual([
			{ target: "o/r", number: 4, title: "Fix", quotaSwitch: "codex" },
		]);
		expect(normalizeStatus({}).github).toBeNull();
	});
});

describe("project slots (#2696)", () => {
	it("reads each project's running jobs against its limit", () => {
		const status = normalizeStatus({
			targets: ["o/own", "o/shared", "o/none", "o/bad"],
			project_slots: {
				"o/own": { running: 3, limit: 4, own: true },
				"o/shared": { running: 1, limit: 20, own: false },
				"o/bad": { running: 1, limit: 0 },
			},
		});
		const slots = Object.fromEntries(
			status.targets.map((t) => [t.name, t.slots]),
		);
		expect(slots).toEqual({
			"o/own": { running: 3, limit: 4, own: true },
			"o/shared": { running: 1, limit: 20, own: false },
			"o/none": undefined,
			"o/bad": undefined,
		});
		expect(summarizeProjects(status)[0].slots).toEqual({
			running: 3,
			limit: 4,
			own: true,
		});
		expect("slots" in summarizeProjects(status)[2]).toBe(false);
	});

	it("labels own and shared limits", () => {
		expect(projectSlotsLabel({ running: 3, limit: 4, own: true })).toBe(
			"3/4 running",
		);
		expect(projectSlotsLabel({ running: 3, limit: 20, own: false })).toBe(
			"3/20 (global)",
		);
		expect(
			projectSlotsLabel({ running: 0, limit: 20, own: false, reserved: 1 }),
		).toBe("0/20 (global), 1 reserved");
	});

	it("reads a project's reserved slots (#2698)", () => {
		const status = normalizeStatus({
			targets: ["o/r"],
			project_slots: {
				"o/r": { running: 0, limit: 4, own: false, reserved: 2 },
			},
		});
		expect(status.targets[0].slots).toEqual({
			running: 0,
			limit: 4,
			own: false,
			reserved: 2,
		});
	});
});

describe("job list and queue payloads", () => {
	it("counts a job list, keeping the unfiltered total when given", () => {
		const list = normalizeJobList({ jobs: [{ key: "a" }, { key: "b" }] });
		expect(list.jobs.map((j) => j.id)).toEqual(["a", "b"]);
		expect(list.total).toBe(2);
		expect(list.unfilteredTotal).toBe(2);
		expect(
			normalizeJobList({ jobs: [], total: 3, unfiltered_total: 9 }),
		).toEqual({
			jobs: [],
			total: 3,
			unfilteredTotal: 9,
		});
	});

	it("reads queue candidates from pull requests or discussions", () => {
		const prs = normalizeQueueCandidates({
			no_merge: true,
			repository: "o/r",
			pull_requests: [{ number: 3, title: "PR", draft: true, ci: "success" }],
		});
		expect(prs.noMerge).toBe(true);
		expect(prs.repository).toBe("o/r");
		expect(prs.candidates[0]).toMatchObject({
			number: 3,
			title: "PR",
			draft: true,
			ci: "success",
			answered: false,
		});
		const discussions = normalizeQueueCandidates({
			unavailable: "rate limited",
			discussions: [
				{ number: 8, category: "Q&A", comments: 2, answered: true },
			],
		});
		expect(discussions.unavailable).toBe("rate limited");
		expect(discussions.candidates[0]).toMatchObject({
			number: 8,
			category: "Q&A",
			comments: 2,
			answered: true,
		});
		expect(
			normalizeQueueResults({
				results: [
					{ number: 1, queued: true, position: 2 },
					{ number: 2, owned_by: "x", reason: "owned" },
				],
			}),
		).toEqual([
			{ number: 1, queued: true, ownedBy: "", reason: "", position: 2 },
			{ number: 2, queued: false, ownedBy: "x", reason: "owned", position: 0 },
		]);
	});

	it("parses typed issue numbers, dropping duplicates and junk", () => {
		expect(parseIssueNumbers("#12, 7 12 x -3 0 4.5")).toEqual([12, 7]);
	});
});

describe("job text helpers", () => {
	it("recognizes stream-json heartbeats only", () => {
		expect(isHeartbeatLine('{"type":"tool_progress","heartbeat":true}')).toBe(
			true,
		);
		expect(isHeartbeatLine('{"type":"tool_progress","heartbeat":false}')).toBe(
			false,
		);
		expect(isHeartbeatLine("heartbeat {")).toBe(false);
		expect(isHeartbeatLine("plain output")).toBe(false);
	});

	it("builds links, paths and prompts", () => {
		expect(summarizePrompt({ repo: "o/r", number: 3 })).toBe(
			"Summarize the current session log of work on o/r#3",
		);
		expect(githubURL("o/r", "pull", 3)).toBe("https://github.com/o/r/pull/3");
		expect(projectPath("my agent", "o/r")).toBe(
			"/agents/my%20agent/projects/o%2Fr",
		);
		expect(projectPath("", "o/r")).toBe("/system/watches/o%2Fr");
		expect(jobPath("a", "o/r", 4)).toBe("/agents/a/projects/o%2Fr/jobs/4");
		expect(pullRequestStateLabel("")).toBe("Pull request");
		expect(pullRequestStateLabel("merged")).toBe("Merged pull request");
	});

	it("shortens a target's name", () => {
		expect(shortProjectName("o/repo")).toBe("repo");
		expect(shortProjectName("https://github.com/orgs/acme/projects/2")).toBe(
			"acme #2",
		);
		expect(shortProjectName("https://github.com/users/me/projects")).toBe(
			"https://github.com/users/me/projects",
		);
		expect(shortProjectName("owner")).toBe("owner");
	});

	it("gives a compact age", () => {
		const now = Date.parse("2026-12-06T10:00:00Z");
		expect(age("bad", now)).toBe("");
		expect(age("2026-12-06T10:00:30Z", now)).toBe("0s");
		expect(age("2026-12-06T09:59:15Z", now)).toBe("45s");
		expect(age("2026-12-06T09:46:00Z", now)).toBe("14m");
		expect(age("2026-12-06T07:00:00Z", now)).toBe("3h");
		expect(age("2026-12-04T10:00:00Z", now)).toBe("2d");
	});

	it("tags and counts diff lines", () => {
		const diff = "--- a\n+++ b\n@@ -1 +1 @@\n-old\n+new\n+more\n same";
		expect(diffLines(diff).map((l) => l.kind)).toEqual([
			"ctx",
			"ctx",
			"hunk",
			"del",
			"add",
			"add",
			"ctx",
		]);
		expect(diffStat(diff)).toEqual({ added: 2, removed: 1 });
	});

	it("summarizes a tool call by what it acts on", () => {
		expect(toolCallSummary("Bash", { command: "go  test\n./..." })).toBe(
			"Bash go test ./...",
		);
		expect(toolCallSummary("Read", { file_path: "", path: "a.ts" })).toBe(
			"Read a.ts",
		);
		expect(toolCallSummary("Custom", { n: 1 })).toBe('Custom {"n":1}');
		expect(toolCallSummary("Custom", {})).toBe("Custom");
		expect(toolCallSummary("Echo", "hello")).toBe("Echo hello");
		expect(toolCallSummary("Noop", null)).toBe("Noop");
	});
});
