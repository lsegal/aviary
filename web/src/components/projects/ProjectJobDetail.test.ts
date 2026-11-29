// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, type Ref, ref } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { JobDetail, JobEvent, ProjectJob } from "../../lib/projects";

const state = vi.hoisted(() => ({
	detail: null as unknown as Ref<JobDetail | null>,
	error: null as unknown as Ref<string>,
	allowedCommenters: null as unknown as Ref<string[]>,
	retry: vi.fn(),
	stop: vi.fn(),
	target: "",
	number: 0,
	follows: [] as {
		onScroll: ReturnType<typeof vi.fn>;
		scrollToBottom: ReturnType<typeof vi.fn>;
		showMore: Ref<boolean>;
		newCount: Ref<number>;
		count?: () => number;
	}[],
}));

vi.mock("../../composables/useProjects", () => ({
	useProjectJob: (target: Ref<string>, number: Ref<number>) => {
		state.target = target.value;
		state.number = number.value;
		return {
			detail: state.detail,
			error: state.error,
			allowedCommenters: state.allowedCommenters,
			retry: state.retry,
			stop: state.stop,
		};
	},
}));

vi.mock("../../composables/useAutoFollow", async () => {
	const { ref } = await import("vue");
	return {
		useAutoFollow: (_el: unknown, options: { count?: () => number } = {}) => {
			const follow = {
				onScroll: vi.fn(),
				scrollToBottom: vi.fn(),
				showMore: ref(false),
				newCount: ref(0),
				count: options.count,
			};
			state.follows.push(follow);
			return follow;
		},
	};
});

import ProjectJobDetail from "./ProjectJobDetail.vue";

const HEADER_IDS = [
	"page-header-status",
	"page-header-subtitle",
	"page-header-actions",
];
const BOARD = "/agents/ana/projects/o%2Fr";

function job(over: Partial<ProjectJob> = {}): ProjectJob {
	return {
		id: "o/r#7",
		target: "o/r",
		repo: "o/r",
		number: 7,
		title: "Fix the thing",
		status: "active",
		state: "running",
		skill: "gh-fix",
		cli: "claude",
		modelSource: "project override",
		issueURL: "",
		pr: 0,
		prURL: "",
		prRepo: "o/r",
		prState: "",
		waitingReason: "",
		wakeAt: "",
		progressDone: 0,
		progressTotal: 0,
		startedAt: "",
		cloneDir: "/tmp/clone",
		cloneState: "present",
		cloneReusedBy: 0,
		session: "sess-1",
		actions: { retry: true, stop: true, retryUnavailable: "" },
		output: [],
		events: [],
		kind: "issue",
		queuePosition: 0,
		summary: "",
		scheduled: false,
		scheduleID: "",
		...over,
	} as ProjectJob;
}

function detailOf(
	over: Partial<ProjectJob> = {},
	events: JobEvent[] = [],
	output: string[] = [],
): JobDetail {
	return { job: job(over), events, output };
}

function sys(text: string): JobEvent {
	return { kind: "system", text } as JobEvent;
}

const Board = defineComponent({ render: () => h("div", "board") });

let wrappers: VueWrapper[] = [];
let router: Router;

async function mountDetail(detail: JobDetail | null) {
	state.detail.value = detail;
	router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/agents/:agent/projects/:project", component: Board },
			{
				path: "/agents/:agent/projects/:project/jobs/:number",
				component: Board,
			},
		],
	});
	await router.push("/agents/ana/projects/o%2Fr/jobs/7");
	await router.isReady();
	const w = mount(ProjectJobDetail, {
		attachTo: document.body,
		global: {
			plugins: [router],
			stubs: {
				JobTimeline: {
					props: ["events"],
					template: '<div data-testid="timeline">{{ events.length }}</div>',
				},
			},
		},
	});
	wrappers.push(w);
	await flushPromises();
	return w;
}

function q(sel: string): HTMLElement | null {
	return document.querySelector(sel);
}

function steps(): string[] {
	return [...document.querySelectorAll('[data-testid="lifecycle"] li')].map(
		(li) => li.getAttribute("data-step") ?? "",
	);
}

function animated(): boolean[] {
	return [...document.querySelectorAll('[data-testid="lifecycle-marker"]')].map(
		(m) => m.classList.contains("snake-border"),
	);
}

beforeEach(() => {
	state.detail = ref(null);
	state.error = ref("");
	state.allowedCommenters = ref([]);
	state.retry = vi.fn().mockResolvedValue(undefined);
	state.stop = vi.fn().mockResolvedValue(undefined);
	state.follows = [];
	localStorage.clear();
	for (const id of HEADER_IDS) {
		const el = document.createElement("div");
		el.id = id;
		document.body.appendChild(el);
	}
});

afterEach(() => {
	for (const w of wrappers) w.unmount();
	wrappers = [];
	document.body.innerHTML = "";
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

describe("ProjectJobDetail header", () => {
	it("reads the job from the route and links the issue and PR", async () => {
		await mountDetail(
			detailOf({ pr: 12, prState: "open", prRepo: "fork/r", issueURL: "" }),
		);
		expect(state.target).toBe("o/r");
		expect(state.number).toBe(7);
		const issue = q('[data-testid="job-detail-issue-link"]');
		expect(issue?.getAttribute("href")).toBe("https://github.com/o/r/issues/7");
		expect(issue?.textContent).toBe("#7");
		const pr = q('[data-testid="job-detail-pr-link"]');
		expect(pr?.getAttribute("href")).toBe("https://github.com/fork/r/pull/12");
		expect(pr?.getAttribute("title")).toBe("Open PR fork/r#12 on GitHub");
		expect(q('[data-testid="job-detail-job-title"]')?.textContent).toBe(
			"Fix the thing",
		);
		expect(q('[data-testid="job-detail-close"]')?.getAttribute("href")).toBe(
			BOARD,
		);
		const commentPR = [...document.querySelectorAll("footer a")].find((a) =>
			a.textContent?.includes("Comment on PR #12"),
		);
		expect(commentPR?.getAttribute("href")).toBe(
			"https://github.com/fork/r/pull/12#new_comment_field",
		);
	});

	it("prefers explicit URLs and labels a same-repo PR by number", async () => {
		await mountDetail(
			detailOf({
				pr: 3,
				prURL: "https://example.test/pr/3",
				issueURL: "https://example.test/issue/7",
			}),
		);
		expect(
			q('[data-testid="job-detail-issue-link"]')?.getAttribute("href"),
		).toBe("https://example.test/issue/7");
		expect(q('[data-testid="job-detail-pr-link"]')?.getAttribute("title")).toBe(
			"Open PR #3 on GitHub",
		);
		const comment = [...document.querySelectorAll("footer a")].map((a) =>
			a.getAttribute("href"),
		);
		expect(comment).toEqual([
			"https://example.test/issue/7#new_comment_field",
			"https://example.test/pr/3#new_comment_field",
		]);
	});

	it("shows a scheduled run without issue links, clone or lifecycle", async () => {
		await mountDetail(detailOf({ scheduled: true }));
		expect(q("#page-header-status")?.textContent).toContain("Scheduled");
		expect(q('[data-testid="job-detail-meta"]')).toBeNull();
		expect(q('[data-testid="job-clone"]')).toBeNull();
		expect(q('[data-testid="lifecycle"]')).toBeNull();
		expect(q("footer")).toBeNull();
	});

	it("shows loading, then errors, before any detail arrives", async () => {
		const w = await mountDetail(null);
		expect(w.text()).toContain("Loading…");
		expect(q('[data-testid="job-detail-actions"] [aria-label="Retry"]')).toBe(
			null,
		);
		expect(q('[data-testid="job-detail-meta"]')?.textContent).toContain("#7");
		expect(q('[data-testid="job-detail-issue-link"]')).toBeNull();
		state.error.value = "boom";
		await flushPromises();
		expect(w.text()).not.toContain("Loading…");
		expect(w.text()).toContain("boom");
	});
});

describe("ProjectJobDetail meta", () => {
	it("lists session, agent, model and allowed commenters", async () => {
		state.allowedCommenters.value = ["lsegal", "a b"];
		const w = await mountDetail(detailOf());
		expect(w.find('[data-testid="job-session"]').text()).toBe("sess-1");
		expect(w.find('[data-testid="job-agent"]').text()).toBe("claude · gh-fix");
		expect(w.find('[data-testid="job-model"]').text()).toBe(
			"claude (project override)",
		);
		const links = w.findAll('[data-testid="allowed-commenters"] a');
		expect(links.map((a) => a.text())).toEqual(["@lsegal", "@a b"]);
		expect(links[1].attributes("href")).toBe("https://github.com/a%20b");
		expect(w.find('[data-testid="allowed-commenters"]').text()).toBe(
			"@lsegal, @a b",
		);
	});

	it("omits empty session, agent and model rows", async () => {
		const w = await mountDetail(
			detailOf({ session: "", cli: "", skill: "", modelSource: "" }),
		);
		expect(w.find('[data-testid="job-session"]').exists()).toBe(false);
		expect(w.find('[data-testid="job-agent"]').exists()).toBe(false);
		expect(w.find('[data-testid="job-model"]').exists()).toBe(false);
		expect(w.find('[data-testid="allowed-commenters"]').exists()).toBe(false);
	});

	it.each([
		[{ cloneState: "reused", cloneReusedBy: 9 }, "handed to #9:"],
		[{ cloneState: "reused", cloneReusedBy: 0 }, "handed to a later job:"],
		[{ cloneState: "removed" }, "was removed:"],
		[{ cloneState: "", cloneDir: "" }, "No clone yet."],
	] as [Partial<ProjectJob>, string][])(
		"explains a clone that is not present (%o)",
		async (over, text) => {
			const w = await mountDetail(detailOf(over));
			const clone = w.find('[data-testid="job-clone"]');
			expect(clone.text()).toContain(text);
			expect(clone.find("code").exists()).toBe(!!(over.cloneDir ?? "x"));
			expect(w.find('[data-testid="job-clone-path"]').exists()).toBe(false);
		},
	);
});

describe("ProjectJobDetail copy clone path", () => {
	it("copies the path and resets the label after two seconds", async () => {
		vi.useFakeTimers();
		const writeText = vi.fn().mockResolvedValue(undefined);
		vi.stubGlobal("navigator", { clipboard: { writeText } });
		const w = await mountDetail(detailOf());
		expect(w.find('[data-testid="job-clone-path"]').text()).toBe("/tmp/clone");
		const button = w.find('[aria-label="Copy clone path"]');
		await button.trigger("click");
		await flushPromises();
		expect(writeText).toHaveBeenCalledWith("/tmp/clone");
		expect(button.text()).toBe("Copied");
		expect(button.attributes("aria-label")).toBe("Copied clone path");
		// A second copy restarts the timer.
		await vi.advanceTimersByTimeAsync(1500);
		await button.trigger("click");
		await flushPromises();
		await vi.advanceTimersByTimeAsync(1500);
		expect(button.text()).toBe("Copied");
		await vi.advanceTimersByTimeAsync(600);
		expect(button.text()).toBe("Copy");
	});

	it("stays on Copy when the clipboard refuses", async () => {
		const writeText = vi.fn().mockRejectedValue(new Error("denied"));
		vi.stubGlobal("navigator", { clipboard: { writeText } });
		const w = await mountDetail(detailOf());
		const button = w.find('[aria-label="Copy clone path"]');
		await button.trigger("click");
		await flushPromises();
		expect(writeText).toHaveBeenCalled();
		expect(button.text()).toBe("Copy");
	});

	it("does nothing when the clone path is gone", async () => {
		const writeText = vi.fn().mockResolvedValue(undefined);
		vi.stubGlobal("navigator", { clipboard: { writeText } });
		const w = await mountDetail(detailOf());
		const button = w.find('[aria-label="Copy clone path"]');
		state.detail.value = detailOf({ cloneDir: "" });
		await button.trigger("click");
		await flushPromises();
		expect(writeText).not.toHaveBeenCalled();
	});
});

describe("ProjectJobDetail lifecycle", () => {
	it("shows a queued job on its first step without animation", async () => {
		const w = await mountDetail(
			detailOf({ state: "starting", status: "queued" }),
		);
		expect(steps()).toEqual([
			"current",
			"pending",
			"pending",
			"pending",
			"pending",
			"pending",
		]);
		expect(animated()).toEqual([false, false, false, false, false, false]);
		expect(w.find('[data-testid="lifecycle-compact"]').text()).toBe(
			"1/6 · Claimed",
		);
		const first = w.find('[data-testid="lifecycle"] li');
		expect(first.attributes("aria-current")).toBe("step");
		expect(first.attributes("aria-label")).toBe("Claimed, current");
		expect(first.attributes("title")).toBe("Step 1 of 6: Claimed (current)");
	});

	it("animates only a running job's current step", async () => {
		await mountDetail(detailOf({ pr: 5 }, [sys("Marked ready for review")]));
		expect(steps()).toEqual([
			"done",
			"done",
			"done",
			"current",
			"pending",
			"pending",
		]);
		expect(animated()).toEqual([false, false, false, true, false, false]);
		const marker = document.querySelectorAll<HTMLElement>(
			'[data-testid="lifecycle-marker"]',
		)[3];
		expect(marker.getAttribute("style")).toContain("--snake");
	});

	it("marks a finished job's steps all done", async () => {
		const w = await mountDetail(
			detailOf({ state: "done", pr: 5, prState: "merged" }),
		);
		expect(steps()).toEqual(Array(6).fill("done"));
		expect(animated()).toEqual(Array(6).fill(false));
		expect(w.find('[data-testid="lifecycle-compact"]').text()).toBe(
			"6/6 · Merged ✓",
		);
		expect(w.findAll("li [aria-current]")).toHaveLength(0);
	});

	it("marks a failed job's current step failed", async () => {
		const w = await mountDetail(
			detailOf({ state: "failed", pr: 5, prState: "open" }),
		);
		expect(steps()).toEqual([
			"done",
			"done",
			"done",
			"done",
			"failed",
			"pending",
		]);
		expect(animated()).toEqual(Array(6).fill(false));
		expect(w.find('[data-testid="lifecycle-compact"]').text()).toBe(
			"5/6 · CI (failed)",
		);
		expect(w.findAll('[data-step="failed"] svg')).toHaveLength(1);
	});
});

describe("ProjectJobDetail actions", () => {
	it("retries and stops through run, disabling buttons while busy", async () => {
		let finish = () => {};
		state.retry.mockImplementation(
			() =>
				new Promise<void>((resolve) => {
					finish = resolve;
				}),
		);
		await mountDetail(detailOf());
		const retry = q('[aria-label="Retry"]') as HTMLButtonElement;
		const stop = q('[aria-label="Stop"]') as HTMLButtonElement;
		expect(retry.title).toBe("Retry this job");
		retry.click();
		await flushPromises();
		expect(state.retry).toHaveBeenCalledOnce();
		expect(retry.disabled).toBe(true);
		expect(stop.disabled).toBe(true);
		finish();
		await flushPromises();
		expect(retry.disabled).toBe(false);
		stop.click();
		await flushPromises();
		expect(state.stop).toHaveBeenCalledOnce();
		expect(state.error.value).toBe("");
	});

	it("reports an action's error", async () => {
		state.stop.mockRejectedValue(new Error("stop failed"));
		state.retry.mockRejectedValue("plain failure");
		const w = await mountDetail(detailOf());
		(q('[aria-label="Stop"]') as HTMLButtonElement).click();
		await flushPromises();
		expect(w.text()).toContain("stop failed");
		(q('[aria-label="Retry"]') as HTMLButtonElement).click();
		await flushPromises();
		expect(state.error.value).toBe("plain failure");
		expect(w.text()).toContain("plain failure");
	});

	it("hides Stop and explains an unavailable retry", async () => {
		await mountDetail(
			detailOf({
				actions: { retry: false, stop: false, retryUnavailable: "Busy" },
			}),
		);
		expect(q('[aria-label="Stop"]')).toBeNull();
		const retry = q('[aria-label="Retry"]') as HTMLButtonElement;
		expect(retry.disabled).toBe(true);
		expect(retry.title).toBe("Busy");
	});
});

describe("ProjectJobDetail raw output", () => {
	const heartbeat = JSON.stringify({ type: "tool_progress", heartbeat: true });

	it("toggles, remembers the choice and filters heartbeats", async () => {
		const w = await mountDetail(detailOf({}, [], ["one", heartbeat, "two"]));
		expect(w.find('[data-testid="raw-output"]').exists()).toBe(false);
		const toggle = q('[data-testid="raw-output-toggle"]') as HTMLButtonElement;
		expect(toggle.getAttribute("aria-pressed")).toBe("false");
		toggle.click();
		await flushPromises();
		expect(localStorage.getItem("aviary.projects.jobRawOutput")).toBe("1");
		expect(toggle.getAttribute("aria-pressed")).toBe("true");
		expect(w.find('[data-testid="run-output"]').text()).toBe("one\ntwo");
		expect(state.follows[1].count?.()).toBe(2);
		await w.find('[data-testid="raw-output-heartbeats"]').setValue(true);
		expect(w.find('[data-testid="run-output"]').text()).toBe(
			`one\n${heartbeat}\ntwo`,
		);
		expect(state.follows[1].count?.()).toBe(3);
		await w.find('[aria-label="Close raw output"]').trigger("click");
		expect(w.find('[data-testid="raw-output"]').exists()).toBe(false);
		expect(localStorage.getItem("aviary.projects.jobRawOutput")).toBe("0");
	});

	it("opens when remembered and says when there is no output", async () => {
		localStorage.setItem("aviary.projects.jobRawOutput", "1");
		const w = await mountDetail(detailOf());
		expect(w.find('[data-testid="run-output"]').text()).toBe("No output yet.");
	});

	it("shows the more-below pills and scrolls on click", async () => {
		localStorage.setItem("aviary.projects.jobRawOutput", "1");
		const w = await mountDetail(detailOf({}, [sys("a"), sys("b")]));
		const [transcript, output] = state.follows;
		expect(transcript.count?.()).toBe(2);
		transcript.showMore.value = true;
		transcript.newCount.value = 2;
		output.showMore.value = true;
		await flushPromises();
		await w.find('[data-testid="job-transcript-more-below"]').trigger("click");
		expect(transcript.scrollToBottom).toHaveBeenCalledWith();
		await w.find('[data-testid="run-output-more-below"]').trigger("click");
		expect(output.scrollToBottom).toHaveBeenCalledWith();
		await w.find('[data-testid="job-transcript"]').trigger("scroll");
		expect(transcript.onScroll).toHaveBeenCalled();
	});

	it("jumps both panes to the bottom when another job opens", async () => {
		await mountDetail(detailOf());
		await router.push("/agents/ana/projects/o%2Fr/jobs/8");
		await flushPromises();
		for (const f of state.follows) {
			expect(f.scrollToBottom).toHaveBeenCalledWith({ smooth: false });
		}
	});
});

describe("ProjectJobDetail Escape", () => {
	function press(target: EventTarget, init: KeyboardEventInit = {}) {
		const e = new KeyboardEvent("keydown", {
			key: "Escape",
			bubbles: true,
			cancelable: true,
			...init,
		});
		target.dispatchEvent(e);
		return e;
	}

	it("closes to the board", async () => {
		await mountDetail(detailOf());
		press(document.body);
		await flushPromises();
		expect(router.currentRoute.value.fullPath).toBe(BOARD);
	});

	it("ignores other keys, handled events, fields and dialogs", async () => {
		await mountDetail(detailOf());
		const path = router.currentRoute.value.fullPath;
		press(document.body, { key: "Enter" });
		const handled = new KeyboardEvent("keydown", {
			key: "Escape",
			cancelable: true,
		});
		handled.preventDefault();
		window.dispatchEvent(handled);
		const input = document.createElement("input");
		const dialog = document.createElement("div");
		dialog.setAttribute("role", "dialog");
		const inner = document.createElement("button");
		dialog.appendChild(inner);
		document.body.append(input, dialog);
		press(input);
		press(inner);
		await flushPromises();
		expect(router.currentRoute.value.fullPath).toBe(path);
		// A checkbox is not a text field, so Escape still closes.
		const box = document.createElement("input");
		box.type = "checkbox";
		document.body.append(box);
		press(box);
		await flushPromises();
		expect(router.currentRoute.value.fullPath).toBe(BOARD);
	});

	it("removes the listener on unmount", async () => {
		const remove = vi.spyOn(window, "removeEventListener");
		const w = await mountDetail(detailOf());
		w.unmount();
		wrappers = [];
		expect(remove).toHaveBeenCalledWith("keydown", expect.any(Function));
		const push = vi.spyOn(router, "push");
		press(document.body);
		await flushPromises();
		expect(push).not.toHaveBeenCalled();
	});
});
