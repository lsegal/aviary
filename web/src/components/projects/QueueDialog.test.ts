// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

// MCP is the external boundary; the real lib/projects normalizers and
// SearchInput run on top of it.
const callTool = vi.fn();
vi.mock("../../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

// radix-vue's Dialog parts become plain elements. The root renders only while
// open, and DialogClose dismisses it the way radix-vue does.
vi.mock("radix-vue", async () => {
	const { defineComponent, h, inject, provide } = await import("vue");
	const dismissKey = Symbol("dismiss");
	const pass = (name: string, tag = "div") =>
		defineComponent({
			name,
			inheritAttrs: false,
			setup(_, { slots, attrs }) {
				return () => h(tag, attrs, slots.default?.());
			},
		});
	return {
		DialogRoot: defineComponent({
			name: "DialogRoot",
			props: { open: Boolean },
			emits: ["update:open"],
			setup(props, { slots, emit }) {
				provide(dismissKey, () => emit("update:open", false));
				return () => (props.open ? h("div", slots.default?.()) : null);
			},
		}),
		DialogPortal: pass("DialogPortal"),
		DialogOverlay: pass("DialogOverlay"),
		DialogContent: pass("DialogContent"),
		DialogTitle: pass("DialogTitle", "h2"),
		DialogDescription: pass("DialogDescription", "p"),
		DialogClose: defineComponent({
			name: "DialogClose",
			props: { asChild: Boolean },
			setup(_, { slots }) {
				const dismiss = inject<() => void>(dismissKey);
				return () =>
					h(
						"span",
						{ "data-testid": "queue-close", onClick: () => dismiss?.() },
						slots.default?.(),
					);
			},
		}),
	};
});

import type { QueueSkill } from "../../lib/projects";
import QueueDialog from "./QueueDialog.vue";

/** Answers tools by name; an Error value rejects that call. */
function answer(tools: Record<string, unknown>) {
	callTool.mockImplementation(async (name: string) => {
		const v = tools[name];
		if (v instanceof Error) throw v;
		if (v === undefined) throw new Error(`unexpected tool ${name}`);
		return JSON.stringify(v);
	});
}

/** Holds every tool call open until the returned resolver runs. */
function hold() {
	let resolve: (v: string) => void = () => {};
	callTool.mockImplementation(
		() =>
			new Promise<string>((r) => {
				resolve = r;
			}),
	);
	return (v: unknown) => resolve(JSON.stringify(v));
}

const PRS = [
	{
		number: 11,
		title: "Fix parser",
		author: "alice",
		url: "https://github.com/o/r/pull/11",
		ci: "passing",
		review: "approved",
		mergeable: "mergeable",
	},
	{
		number: 12,
		title: "Add widget",
		author: "bob",
		url: "https://github.com/o/r/pull/12",
		ci: "failing",
		review: "changes_requested",
		mergeable: "weird_state",
		draft: true,
	},
	{
		number: 23,
		title: "Owned work",
		author: "carol",
		url: "https://github.com/o/r/pull/23",
		ci: "pending",
		review: "review_required",
		mergeable: "conflicting",
		owned_by: "J-7",
	},
];

let wrapper: VueWrapper | undefined;

async function mountDialog(
	skill: QueueSkill | null,
	extra: { noMerge?: boolean } = {},
) {
	wrapper = mount(QueueDialog, {
		props: { target: "o/r", skill, ...extra },
	});
	await flushPromises();
	return wrapper;
}

const find = (id: string) => wrapper?.find(`[data-testid="${id}"]`);
const rows = () => wrapper?.findAll('[data-testid="queue-candidate"]') ?? [];
const row = (n: number) =>
	wrapper?.find(`[data-testid="queue-candidate"][data-number="${n}"]`);
const orderOf = (n: number) => row(n)?.find('[data-testid="queue-order"]');
const submitButton = () => find("queue-submit");
const inputValue = (id: string) =>
	(find(id)?.element as HTMLInputElement | undefined)?.value;

beforeEach(() => {
	callTool.mockReset();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("QueueDialog", () => {
	it("stays closed and fetches nothing without a skill", async () => {
		await mountDialog(null);
		expect(find("queue-dialog")?.exists()).toBe(false);
		expect(callTool).not.toHaveBeenCalled();
	});

	describe("gh-fix", () => {
		it("queues typed issue numbers and shows each result", async () => {
			answer({
				project_job_queue: {
					results: [
						{ number: 5, queued: true, position: 2 },
						{ number: 6, queued: true, reason: "queued behind others" },
						{ number: 7, queued: true },
						{ number: 8, queued: false, owned_by: "J-3" },
						{ number: 9, queued: false, reason: "issue is closed" },
					],
				},
			});
			await mountDialog("gh-fix");
			expect(find("queue-dialog")?.attributes("data-skill")).toBe("gh-fix");
			expect(wrapper?.find("h2").text()).toBe("Fix issues");
			expect(callTool).not.toHaveBeenCalled();
			expect(submitButton()?.text()).toBe("Queue");
			expect(submitButton()?.attributes("disabled")).toBeDefined();

			const input = find("queue-issues");
			await input?.setValue("#5");
			expect(submitButton()?.text()).toBe("Queue 1 issue");
			await input?.setValue("#5, 6 7 #8,9 5 nope");
			expect(submitButton()?.text()).toBe("Queue 5 issues");
			expect(find("queue-close")?.text()).toBe("Cancel");

			await input?.trigger("keydown", { key: "Enter" });
			await flushPromises();
			expect(callTool).toHaveBeenCalledWith("project_job_queue", {
				target: "o/r",
				skill: "gh-fix",
				numbers: [5, 6, 7, 8, 9],
				titles: {},
			});
			const items = find("queue-results")?.findAll("li") ?? [];
			expect(items.map((li) => li.text())).toEqual([
				"#5: queued, priority #2",
				"#6: queued behind others",
				"#7: queued",
				"#8: already owned by job J-3; not queued again",
				"#9: issue is closed",
			]);
			expect(items[0]?.classes()).toContain("text-green-700");
			expect(items[3]?.classes()).toContain("text-amber-700");
			expect(wrapper?.emitted("queued")).toHaveLength(1);
			expect(inputValue("queue-issues")).toBe("");
			expect(find("queue-close")?.text()).toBe("Close");
		});

		it("shows a failed queue call and keeps the numbers", async () => {
			answer({ project_job_queue: new Error("rate limited") });
			await mountDialog("gh-fix");
			await find("queue-issues")?.setValue("4");
			await submitButton()?.trigger("click");
			await flushPromises();
			expect(wrapper?.find('[role="alert"]').text()).toBe("rate limited");
			expect(wrapper?.emitted("queued")).toBeUndefined();
			expect(inputValue("queue-issues")).toBe("4");
			expect(submitButton()?.attributes("disabled")).toBeUndefined();
		});

		it("reports a non-Error rejection as text", async () => {
			callTool.mockRejectedValue("boom");
			await mountDialog("gh-fix");
			await find("queue-issues")?.setValue("4");
			await submitButton()?.trigger("click");
			await flushPromises();
			expect(wrapper?.find('[role="alert"]').text()).toBe("boom");
		});

		it("cannot be closed while a queue call is in flight", async () => {
			const resolve = hold();
			await mountDialog("gh-fix");
			await find("queue-issues")?.setValue("4");
			await submitButton()?.trigger("click");
			expect(submitButton()?.text()).toBe("Queueing…");
			expect(submitButton()?.attributes("disabled")).toBeDefined();
			await find("queue-close")?.trigger("click");
			expect(wrapper?.emitted("close")).toBeUndefined();

			resolve({ results: [] });
			await flushPromises();
			await find("queue-close")?.trigger("click");
			expect(wrapper?.emitted("close")).toHaveLength(1);
		});

		it("does not queue with nothing typed", async () => {
			await mountDialog("gh-fix");
			await find("queue-issues")?.trigger("keydown", { key: "Enter" });
			expect(callTool).not.toHaveBeenCalled();
		});
	});

	describe("gh-safe-merge", () => {
		it("lists pull requests with their status and owners", async () => {
			answer({ project_queue_candidates: { pull_requests: PRS } });
			await mountDialog("gh-safe-merge");
			expect(callTool).toHaveBeenCalledWith("project_queue_candidates", {
				target: "o/r",
				skill: "gh-safe-merge",
			});
			expect(wrapper?.find("h2").text()).toBe("Safe merge pull requests");
			expect(wrapper?.findAll("th").map((th) => th.text())).toEqual([
				"Order",
				"Pull request",
				"Author",
				"CI",
				"Review",
				"Mergeable",
				"Job",
			]);
			expect(rows()).toHaveLength(3);
			const first = row(11);
			for (const text of [
				"#11",
				"Fix parser",
				"alice",
				"passing",
				"approved",
				"clean",
			])
				expect(first?.text()).toContain(text);
			expect(first?.find("a").attributes("href")).toBe(PRS[0]?.url);
			expect(first?.findAll("span.text-green-700")).toHaveLength(3);
			const second = row(12);
			expect(second?.text()).toContain("draft");
			expect(second?.text()).toContain("changes requested");
			// An unknown mergeable state shows as-is.
			expect(second?.text()).toContain("weird_state");
			const owned = row(23);
			expect(owned?.attributes("aria-disabled")).toBe("true");
			expect(owned?.find('[data-testid="queue-owned"]').text()).toBe("J-7");
			expect(owned?.find("input").attributes("disabled")).toBeDefined();
			expect(owned?.text()).toContain("conflicts");
			expect(owned?.text()).toContain("review required");
			expect(wrapper?.text()).toContain("Queue PR #…");
			expect(wrapper?.text()).toContain("Merges run side by side");
			expect(find("queue-number")?.attributes("placeholder")).toBe(
				"#1156, #1159",
			);
		});

		it("picks rows in order and queues them with typed numbers", async () => {
			answer({
				project_queue_candidates: { pull_requests: PRS },
				project_job_queue: {
					results: [
						{ number: 11, queued: true, position: 1 },
						{ number: 12, queued: true, position: 2 },
						{ number: 40, queued: true, position: 3 },
					],
				},
			});
			await mountDialog("gh-safe-merge");
			await row(12)?.trigger("click");
			await row(11)?.find("input").trigger("click");
			expect(orderOf(12)?.text()).toBe("1");
			expect(orderOf(11)?.text()).toBe("2");
			// An owned row cannot be picked.
			await row(23)?.trigger("click");
			expect(orderOf(23)?.exists()).toBe(false);
			expect(submitButton()?.text()).toBe("Queue 2 PRs");

			// Unpicking renumbers the rest; picking again goes last.
			await row(12)?.trigger("click");
			expect(orderOf(12)?.exists()).toBe(false);
			expect(orderOf(11)?.text()).toBe("1");
			await row(12)?.trigger("click");

			// A typed number already picked is not duplicated.
			await find("queue-number")?.setValue("#40, 11");
			expect(submitButton()?.text()).toBe("Queue 3 PRs");
			await find("queue-number")?.trigger("keydown", { key: "Enter" });
			await flushPromises();
			expect(callTool).toHaveBeenLastCalledWith("project_job_queue", {
				target: "o/r",
				skill: "gh-safe-merge",
				numbers: [11, 12, 40],
				titles: { "11": "Fix parser", "12": "Add widget" },
			});
			expect(wrapper?.findAll('[data-testid="queue-order"]')).toHaveLength(0);
			expect(inputValue("queue-number")).toBe("");
			expect(wrapper?.emitted("queued")).toHaveLength(1);
		});

		it("searches by number, title and author", async () => {
			answer({ project_queue_candidates: { pull_requests: PRS } });
			await mountDialog("gh-safe-merge");
			const search = find("queue-search");
			const numbers = () => rows().map((r) => r.attributes("data-number"));
			expect(search?.attributes("aria-label")).toBe("Search pull requests");
			await search?.setValue("#1");
			expect(numbers()).toEqual(["11", "12"]);
			await search?.setValue("WIDGET");
			expect(numbers()).toEqual(["12"]);
			await search?.setValue("carol");
			expect(numbers()).toEqual(["23"]);
			await search?.setValue("zzz");
			expect(rows()).toHaveLength(0);
			expect(wrapper?.text()).toContain("No open pull requests match.");
			await search?.setValue("  ");
			expect(rows()).toHaveLength(3);
		});

		it("says when there are no open pull requests", async () => {
			answer({ project_queue_candidates: { pull_requests: [] } });
			await mountDialog("gh-safe-merge");
			expect(wrapper?.text()).toContain("No open pull requests.");
			expect(find("queue-candidates")?.exists()).toBe(false);
		});

		it("shows loading while the list is fetched", async () => {
			const resolve = hold();
			await mountDialog("gh-safe-merge");
			expect(wrapper?.text()).toContain("Loading pull requests…");
			resolve({ pull_requests: PRS });
			await flushPromises();
			expect(wrapper?.text()).not.toContain("Loading");
			expect(rows()).toHaveLength(3);
		});

		it("blocks queueing when the project's no_merge prop is set", async () => {
			answer({ project_queue_candidates: { pull_requests: PRS } });
			await mountDialog("gh-safe-merge", { noMerge: true });
			expect(find("queue-no-merge")?.text()).toContain("Safe merge is off");
			expect(row(11)?.attributes("aria-disabled")).toBe("true");
			expect(row(11)?.classes()).toContain("opacity-60");
			await row(11)?.trigger("click");
			expect(orderOf(11)?.exists()).toBe(false);
			expect(find("queue-number")?.attributes("disabled")).toBeDefined();
			await find("queue-number")?.setValue("11");
			expect(submitButton()?.attributes("disabled")).toBeDefined();
			await find("queue-number")?.trigger("keydown", { key: "Enter" });
			expect(callTool).not.toHaveBeenCalledWith(
				"project_job_queue",
				expect.anything(),
			);
		});

		it("blocks queueing when the listing reports no_merge", async () => {
			answer({
				project_queue_candidates: { pull_requests: PRS, no_merge: true },
			});
			await mountDialog("gh-safe-merge");
			expect(find("queue-no-merge")?.exists()).toBe(true);
		});

		it("shows why the list is unavailable and still queues by number", async () => {
			answer({
				project_queue_candidates: {
					unavailable: "GitHub sign-in needed to list pull requests.",
				},
				project_job_queue: { results: [{ number: 3, queued: true }] },
			});
			await mountDialog("gh-safe-merge");
			expect(find("queue-unavailable")?.text()).toBe(
				"GitHub sign-in needed to list pull requests.",
			);
			expect(find("queue-search")?.exists()).toBe(false);
			expect(find("queue-candidates")?.exists()).toBe(false);
			await find("queue-number")?.setValue("3");
			await submitButton()?.trigger("click");
			await flushPromises();
			expect(callTool).toHaveBeenLastCalledWith("project_job_queue", {
				target: "o/r",
				skill: "gh-safe-merge",
				numbers: [3],
				titles: {},
			});
		});

		it("falls back to typing numbers when listing fails", async () => {
			answer({ project_queue_candidates: new Error("offline") });
			await mountDialog("gh-safe-merge");
			expect(find("queue-unavailable")?.text()).toBe(
				"Can't list pull requests right now. You can still queue by number.",
			);
		});
	});

	describe("gh-discuss", () => {
		const DISCUSSIONS = [
			{
				number: 44,
				title: "How do I configure X?",
				author: "dave",
				url: "https://github.com/o/r/discussions/44",
				category: "Q&A",
				comments: 3,
			},
			{
				number: 45,
				title: "Solved thing",
				author: "erin",
				url: "https://github.com/o/r/discussions/45",
				category: "General",
				comments: 1,
				answered: true,
			},
		];

		it("lists discussions with category and replies", async () => {
			answer({ project_queue_candidates: { discussions: DISCUSSIONS } });
			await mountDialog("gh-discuss");
			expect(wrapper?.find("h2").text()).toBe("Discuss");
			expect(wrapper?.findAll("th").map((th) => th.text())).toEqual([
				"Order",
				"Discussion",
				"Author",
				"Category",
				"Replies",
				"Job",
			]);
			expect(row(44)?.text()).toContain("Q&A");
			expect(row(44)?.text()).toContain("3");
			expect(row(45)?.text()).toContain("answered");
			expect(find("queue-number")?.attributes("placeholder")).toBe("#44");
			expect(wrapper?.text()).toContain("Queue discussion #…");
			expect(wrapper?.text()).not.toContain("Merges run side by side");
			await row(44)?.trigger("click");
			expect(submitButton()?.text()).toBe("Queue 1 discussion");
		});

		it("names discussions when listing fails", async () => {
			answer({ project_queue_candidates: new Error("offline") });
			await mountDialog("gh-discuss");
			expect(find("queue-unavailable")?.text()).toContain(
				"Can't list discussions right now.",
			);
		});
	});

	it("resets its state when the skill changes and closes on dismiss", async () => {
		answer({
			project_queue_candidates: { pull_requests: PRS },
			project_job_queue: { results: [{ number: 11, queued: true }] },
		});
		await mountDialog("gh-safe-merge");
		await row(11)?.trigger("click");
		await submitButton()?.trigger("click");
		await flushPromises();
		expect(find("queue-results")?.exists()).toBe(true);
		await find("queue-search")?.setValue("fix");

		await wrapper?.setProps({ skill: "gh-fix" });
		await flushPromises();
		expect(find("queue-results")?.exists()).toBe(false);
		expect(find("queue-issues")?.exists()).toBe(true);
		expect(submitButton()?.text()).toBe("Queue");

		await find("queue-close")?.trigger("click");
		expect(wrapper?.emitted("close")).toHaveLength(1);

		await wrapper?.setProps({ skill: null });
		await flushPromises();
		expect(find("queue-dialog")?.exists()).toBe(false);
	});
});
