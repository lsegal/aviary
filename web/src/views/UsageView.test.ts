// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { reactive } from "vue";
import { createMemoryHistory, createRouter } from "vue-router";
import type { UsageSession } from "../stores/usage";
import { AppSelectStub } from "../test/uiStubs";
import UsageView from "./UsageView.vue";
import { AppLayoutStub } from "./viewTestStubs";

// #1796: the Usage page renders the usage store's totals, breakdowns, charts,
// and paged sessions, and drives its filters, presets, sorting, and paging.

function makeStore() {
	return {
		loading: false,
		error: "",
		startDate: "2026-11-22",
		endDate: "2026-11-29",
		totalInput: 0,
		totalOutput: 0,
		totalCacheRead: 0,
		totalCacheWrite: 0,
		totalTokens: 0,
		totalCost: null as number | null,
		totalMessages: 0,
		totalToolCalls: 0,
		totalErrors: 0,
		totalThrottles: 0,
		sessionCount: 0,
		avgTokensPerMsg: 0,
		errorRate: 0,
		throttleRate: 0,
		projectSummary: {
			issues: 0,
			merged: 0,
			failed: 0,
			wallMs: 0,
			additions: 0,
			deletions: 0,
		},
		projectBreakdown: [] as {
			name: string;
			issues: number;
			merged: number;
			failed: number;
			wallMs: number;
			additions: number;
			deletions: number;
		}[],
		topModels: [] as { name: string; tokens: number; cost: number | null }[],
		topProviders: [] as { name: string; tokens: number; cost: number | null }[],
		topAgents: [] as { name: string; tokens: number; cost: number | null }[],
		byDayOfWeek: [0, 0, 0, 0, 0, 0, 0],
		byHour: Array.from({ length: 24 }, () => 0),
		byDay: [] as {
			date: string;
			input: number;
			output: number;
			cache: number;
		}[],
		agentFilter: "",
		modelFilter: "",
		statusFilter: "",
		deletedFilter: "include",
		sort: "last",
		order: "desc",
		offset: 0,
		sessions: [] as UsageSession[],
		sessionTotal: 0,
		sessionsLoading: false,
		agentOptions: [] as string[],
		modelOptions: [] as string[],
		fetch: vi.fn(),
		setPreset: vi.fn(),
		applyFilters: vi.fn(),
		sortBy: vi.fn(),
		goToPage: vi.fn(),
	};
}

let store = reactive(makeStore());

vi.mock("../stores/usage", async (importOriginal) => ({
	...(await importOriginal<typeof import("../stores/usage")>()),
	useUsageStore: () => store,
}));

function session(over: Partial<UsageSession> = {}): UsageSession {
	return {
		session_id: "s1",
		agent_id: "bot",
		model: "anthropic/claude",
		provider: "anthropic",
		input: 1200,
		output: 300,
		cache_read: 0,
		cache_write: 0,
		tool_calls: 1,
		messages: 2,
		has_error: false,
		has_throttle: false,
		first_ts: "2026-11-28T10:00:00Z",
		last_ts: "2026-11-28T11:00:00Z",
		name: "Live chat",
		kind: "chat",
		...over,
	};
}

let wrapper: VueWrapper | null = null;

async function mountView() {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:p(.*)*", component: { render: () => null } }],
	});
	await router.push("/usage");
	await router.isReady();
	wrapper = mount(UsageView, {
		global: {
			plugins: [router],
			stubs: {
				AppLayout: AppLayoutStub,
				AppSelect: AppSelectStub,
				SystemSettingsLink: true,
			},
		},
	});
	await flushPromises();
	return wrapper;
}

function byTestId(w: VueWrapper, id: string) {
	return w.find(`[data-testid="${id}"]`);
}

beforeEach(() => {
	store = reactive(makeStore());
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("UsageView", () => {
	it("fetches on mount and shows empty states", async () => {
		const w = await mountView();
		expect(store.fetch).toHaveBeenCalledTimes(1);
		expect(w.text()).toContain("No sessions match in this date range.");
		expect(w.text()).toContain("No data in selected range");
		expect(w.findAll("p").filter((p) => p.text() === "No data")).toHaveLength(
			3,
		);
		expect(byTestId(w, "usage-total-cost").exists()).toBe(false);
		expect(byTestId(w, "usage-projects-breakdown").exists()).toBe(false);
		expect(byTestId(w, "usage-session-total").text()).toBe("0 sessions");
		expect(w.text()).not.toContain("Cost");
	});

	it("shows loading and errors, and refreshes on click", async () => {
		store.loading = true;
		store.error = "usage failed";
		const w = await mountView();
		const refresh = w.findAll("button").find((b) => b.text() === "Loading...");
		expect(refresh?.attributes("disabled")).toBeDefined();
		expect(w.text()).toContain("usage failed");

		store.loading = false;
		await flushPromises();
		const btn = w.findAll("button").find((b) => b.text() === "Refresh");
		await btn?.trigger("click");
		expect(store.fetch).toHaveBeenCalledTimes(2);
	});

	it("applies date presets and custom dates", async () => {
		const w = await mountView();
		const presetButton = (label: string) =>
			w.findAll("button").find((b) => b.text() === label);
		expect(presetButton("7d")?.classes()).toContain("bg-blue-600");

		await presetButton("30d")?.trigger("click");
		expect(store.setPreset).toHaveBeenCalledWith(30);
		expect(presetButton("30d")?.classes()).toContain("bg-blue-600");
		expect(presetButton("7d")?.classes()).not.toContain("bg-blue-600");

		const [start, end] = w.findAll('input[type="date"]');
		await start.setValue("2026-11-01");
		expect(store.startDate).toBe("2026-11-01");
		expect(store.applyFilters).toHaveBeenCalledTimes(1);
		expect(presetButton("30d")?.classes()).not.toContain("bg-blue-600");

		await end.setValue("2026-11-15");
		expect(store.endDate).toBe("2026-11-15");
		expect(store.applyFilters).toHaveBeenCalledTimes(2);
	});

	// #2324: a cleared date or an inverted range never reaches the store.
	it("restores a cleared date without querying", async () => {
		const w = await mountView();
		const [start, end] = w.findAll('input[type="date"]');
		await start.setValue("");
		expect((start.element as HTMLInputElement).value).toBe("2026-11-22");
		await end.setValue("");
		expect((end.element as HTMLInputElement).value).toBe("2026-11-29");
		expect(store.startDate).toBe("2026-11-22");
		expect(store.endDate).toBe("2026-11-29");
		expect(store.applyFilters).not.toHaveBeenCalled();
		expect(byTestId(w, "usage-range-error").exists()).toBe(false);
	});

	it("shows an inline message for an end date before the start", async () => {
		const w = await mountView();
		const presetButton = (label: string) =>
			w.findAll("button").find((b) => b.text() === label);
		const [start, end] = w.findAll('input[type="date"]');
		await start.setValue("2026-12-10");
		await end.setValue("2026-12-01");
		expect(byTestId(w, "usage-range-error").text()).toBe(
			"End date is before start date.",
		);
		expect(start.attributes("aria-invalid")).toBe("true");
		expect(store.applyFilters).not.toHaveBeenCalled();
		expect(store.startDate).toBe("2026-11-22");
		expect(presetButton("7d")?.classes()).toContain("bg-blue-600");

		await end.setValue("2026-12-12");
		expect(byTestId(w, "usage-range-error").exists()).toBe(false);
		expect(store.startDate).toBe("2026-12-10");
		expect(store.endDate).toBe("2026-12-12");
		expect(store.applyFilters).toHaveBeenCalledTimes(1);
	});

	it("clears the range message when a preset is applied", async () => {
		const w = await mountView();
		const [start, end] = w.findAll('input[type="date"]');
		await start.setValue("2026-12-10");
		await end.setValue("2026-12-01");
		expect(byTestId(w, "usage-range-error").exists()).toBe(true);
		await w
			.findAll("button")
			.find((b) => b.text() === "30d")
			?.trigger("click");
		expect(byTestId(w, "usage-range-error").exists()).toBe(false);
		expect((start.element as HTMLInputElement).value).toBe("2026-11-22");
		expect((end.element as HTMLInputElement).value).toBe("2026-11-29");
	});

	it("renders totals, stat cards, and project summary", async () => {
		Object.assign(store, {
			totalInput: 1_500_000,
			totalOutput: 2500,
			totalCacheRead: 500,
			totalCacheWrite: 0,
			totalTokens: 1_503_000,
			totalCost: 3.5,
			totalMessages: 12,
			totalToolCalls: 4,
			totalErrors: 2,
			totalThrottles: 1,
			sessionCount: 3,
			avgTokensPerMsg: 1200,
			errorRate: 10,
			throttleRate: 2.5,
			projectSummary: {
				issues: 5,
				merged: 3,
				failed: 1,
				wallMs: 90 * 60_000,
				additions: 1234,
				deletions: 56,
			},
			projectBreakdown: [
				{
					name: "lsegal/aviary",
					issues: 5,
					merged: 3,
					failed: 1,
					wallMs: 90 * 60_000,
					additions: 1234,
					deletions: 56,
				},
			],
		});
		const w = await mountView();
		expect(byTestId(w, "usage-total-cost").text()).toBe("$3.50");
		expect(w.text()).toContain("1.5M tokens");
		const card = (label: string) =>
			w.findAll("span").find((s) => s.text() === label)?.element
				.nextElementSibling as HTMLElement;
		expect(card("Cost").textContent).toBe("$3.50");
		expect(card("Errors").className).toContain("text-red-500");
		expect(card("Throttles").className).toContain("text-amber-500");
		expect(card("Error Rate").textContent).toBe("10.0%");
		expect(card("Error Rate").className).toContain("text-red-500");
		expect(card("Throttle Rate").className).toContain("text-gray-900");
		expect(card("Avg Tokens/Msg").textContent).toBe("1.2K");

		expect(byTestId(w, "usage-projects-issues").text()).toBe("5");
		expect(byTestId(w, "usage-projects-merged").classes()).toContain(
			"text-green-600",
		);
		expect(byTestId(w, "usage-projects-failed").classes()).toContain(
			"text-red-500",
		);
		expect(byTestId(w, "usage-projects-wall-time").text()).toBe("1h 30m");
		expect(byTestId(w, "usage-projects-additions").text()).toBe("+1,234");
		expect(byTestId(w, "usage-projects-deletions").text()).toBe("−56");
		expect(byTestId(w, "usage-project-name").text()).toBe("lsegal/aviary");
		expect(byTestId(w, "usage-project-row").text()).toContain("1h 30m");
		expect(w.text()).toContain("Total 1.5M");
	});

	it("colors zero rates green and high throttle rates amber", async () => {
		store.throttleRate = 8;
		const w = await mountView();
		const card = (label: string) =>
			w.findAll("span").find((s) => s.text() === label)?.element
				.nextElementSibling as HTMLElement;
		expect(card("Throttle Rate").className).toContain("text-amber-500");
		expect(card("Error Rate").className).toContain("text-green-600");
		expect(card("Errors").className).toContain("text-gray-900");
	});

	it("renders breakdowns and charts with hover tooltips", async () => {
		Object.assign(store, {
			topModels: [
				{ name: "claude", tokens: 2000, cost: 1.25 },
				{ name: "gpt", tokens: 1000, cost: null },
			],
			byDayOfWeek: [0, 10, 0, 0, 0, 0, 5],
			byHour: Array.from({ length: 24 }, (_, i) => (i === 9 ? 1500 : 0)),
			byDay: [
				{ date: "2026-11-27", input: 100, output: 50, cache: 50 },
				{ date: "2026-11-28", input: 40, output: 10, cache: 0 },
			],
		});
		const w = await mountView();
		expect(
			w.findAll('[data-testid="usage-item-cost"]').map((c) => c.text()),
		).toEqual(["$1.25"]);
		expect(w.text()).toContain("claude");
		expect(w.text()).toContain("2.0K");

		const dayBars = w.findAll('div[style*="height: 56px"]');
		expect(dayBars).toHaveLength(1);
		await dayBars[0].trigger("mouseenter");
		expect(w.text()).toContain("10");
		expect(dayBars[0].classes()).toContain("bg-blue-500");
		await dayBars[0].trigger("mouseleave");
		expect(dayBars[0].classes()).not.toContain("bg-blue-500");

		const hot = w.find(".bg-red-500.h-5");
		await hot.trigger("mouseenter");
		expect(hot.text()).toBe("9:00 - 1.5K");
		await hot.trigger("mouseleave");
		expect(hot.text()).toBe("");

		const dayCols = w.findAll(".flex-col.justify-end");
		expect(dayCols).toHaveLength(2);
		await dayCols[0].trigger("mouseenter");
		expect(dayCols[0].text()).toContain("2026-11-27");
		expect(dayCols[0].text()).toContain("Cache: 50");
		await dayCols[1].trigger("mouseleave");
		await dayCols[1].trigger("mouseenter");
		expect(dayCols[1].text()).not.toContain("Cache:");
		await dayCols[1].trigger("mouseleave");
		expect(dayCols[1].text()).toBe("");
		expect(w.text()).toContain("11-27");
	});

	it("lists sessions with links, deleted markers, and labels", async () => {
		Object.assign(store, {
			sessions: [
				session(),
				session({
					session_id: "s2",
					name: "Old chat",
					deleted: true,
					deleted_at: "2026-11-20T10:00:00Z",
					has_error: true,
					model: "",
					tool_calls: 2,
				}),
				session({
					session_id: "s3",
					agent_id: "projects",
					name: "Fix #1",
					kind: "job",
					owner: "lsegal/aviary#1",
					has_throttle: true,
				}),
			],
			sessionTotal: 1,
		});
		const w = await mountView();
		const rows = w.findAll('[data-testid="usage-session-row"]');
		expect(rows).toHaveLength(3);
		const names = w.findAll('[data-testid="usage-session-name"]');
		expect(names[0].element.tagName).toBe("A");
		expect(names[0].attributes("href")).toBe("/agents/bot/chat/s1");
		expect(names[1].element.tagName).toBe("SPAN");
		expect(names[1].classes()).toContain("line-through");
		expect(names[1].attributes("title")).toContain("Session deleted on");
		expect(names[2].attributes("title")).toBeUndefined();
		// The trash icon marks only the deleted session (heroicons drop test IDs).
		expect(rows.map((r) => r.findAll("svg").length)).toEqual([0, 1, 0]);
		expect(
			w.findAll('[data-testid="usage-session-kind"]').map((k) => k.text()),
		).toEqual(["Chat", "Chat", "Code Loop job · lsegal/aviary#1"]);
		expect(rows[0].text()).toContain("1.5K");
		expect(rows[1].text()).toContain("Unknown");
		expect(rows[1].find(".bg-red-500").exists()).toBe(true);
		expect(rows[2].find(".bg-amber-500").exists()).toBe(true);
		expect(byTestId(w, "usage-session-total").text()).toBe("1 session");

		const cards = w.findAll('[data-testid="usage-session-card"]');
		expect(cards).toHaveLength(3);
		expect(cards[0].find("a").attributes("href")).toBe("/agents/bot/chat/s1");
		expect(cards[0].text()).toContain("1 tool ·");
		expect(cards[1].text()).toContain("2 tools ·");
		expect(cards[1].find(".line-through").attributes("title")).toContain(
			"Session deleted on",
		);
		expect(cards[2].find("span[title]").exists()).toBe(false);
	});

	it("sorts sessions by column and marks the sorted one", async () => {
		Object.assign(store, { sessions: [session()], sessionTotal: 1 });
		const w = await mountView();
		const th = (key: string) =>
			byTestId(w, `usage-sort-${key}`).element.parentElement as HTMLElement;
		expect(th("last").getAttribute("aria-sort")).toBe("descending");
		expect(th("name").getAttribute("aria-sort")).toBe("none");
		expect(byTestId(w, "usage-sort-last").find("svg").exists()).toBe(true);

		await byTestId(w, "usage-sort-tokens").trigger("click");
		expect(store.sortBy).toHaveBeenCalledWith("tokens");

		store.sort = "tokens";
		store.order = "asc";
		await flushPromises();
		expect(th("tokens").getAttribute("aria-sort")).toBe("ascending");
		expect(byTestId(w, "usage-sort-tokens").find("svg").exists()).toBe(true);
		expect(byTestId(w, "usage-sort-last").find("svg").exists()).toBe(false);
	});

	it("filters sessions and keeps a stale selection choosable", async () => {
		Object.assign(store, {
			sessions: [session()],
			sessionTotal: 1,
			agentOptions: ["bot"],
			modelOptions: ["anthropic/claude"],
			agentFilter: "gone",
			modelFilter: "anthropic/claude",
		});
		const w = await mountView();
		const agent = byTestId(w, "usage-filter-agent");
		expect(agent.findAll("option").map((o) => o.text())).toEqual([
			"All agents",
			"gone",
			"bot",
		]);
		expect(
			byTestId(w, "usage-filter-model")
				.findAll("option")
				.map((o) => o.text()),
		).toEqual(["All models", "anthropic/claude"]);

		await agent.setValue("bot");
		expect(store.agentFilter).toBe("bot");
		await byTestId(w, "usage-filter-model").setValue("");
		expect(store.modelFilter).toBe("");
		await byTestId(w, "usage-filter-status").setValue("error");
		expect(store.statusFilter).toBe("error");
		await byTestId(w, "usage-filter-deleted").setValue("only");
		expect(store.deletedFilter).toBe("only");
		expect(store.applyFilters).toHaveBeenCalledTimes(4);
	});

	it("pages through sessions", async () => {
		Object.assign(store, {
			sessions: Array.from({ length: 50 }, (_, i) =>
				session({ session_id: `s${i}` }),
			),
			sessionTotal: 120,
			offset: 50,
		});
		const w = await mountView();
		expect(byTestId(w, "usage-session-range").text()).toBe("51–100 of 120");
		expect(byTestId(w, "usage-page").text()).toBe("Page 2 of 3");
		await byTestId(w, "usage-page-prev").trigger("click");
		expect(store.goToPage).toHaveBeenCalledWith(0);
		await byTestId(w, "usage-page-next").trigger("click");
		expect(store.goToPage).toHaveBeenCalledWith(2);

		store.offset = 100;
		store.sessions = store.sessions.slice(0, 20);
		await flushPromises();
		expect(byTestId(w, "usage-session-range").text()).toBe("101–120 of 120");
		expect(byTestId(w, "usage-page-next").attributes("disabled")).toBeDefined();

		store.offset = 0;
		store.sessionsLoading = true;
		await flushPromises();
		expect(byTestId(w, "usage-page-prev").attributes("disabled")).toBeDefined();
		expect(byTestId(w, "usage-page-next").attributes("disabled")).toBeDefined();
	});
});
