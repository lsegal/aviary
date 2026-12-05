// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { computed, ref } from "vue";
import type { LogEntry, LogLevel } from "../composables/useLogs";
import LogsView from "./LogsView.vue";
import { AppSelectStub } from "../test/uiStubs";
import { AppLayoutStub } from "./viewTestStubs";

// #1837: System > Logs renders the live log stream with level and component
// filters, collapses very long lines, and shows the "More below" pill.

function makeLogs() {
	const entries = ref<LogEntry[]>([]);
	const filterComponents = ref(new Set<string>());
	const filterLevel = ref<LogLevel>("debug");
	const filterText = ref("");
	return {
		entries,
		filtered: computed(() => entries.value),
		allComponents: ref<string[]>([]),
		connected: ref(true),
		error: ref(""),
		hasMore: ref(false),
		loadingMore: ref(false),
		filterComponents,
		filterLevel,
		filterText,
		historyPageSize: 200,
		toggleComponent: vi.fn((comp: string) => {
			const next = new Set(filterComponents.value);
			if (next.has(comp)) next.delete(comp);
			else next.add(comp);
			filterComponents.value = next;
		}),
		loadPrevious: vi.fn(async () => {}),
		clearLogs: vi.fn(() => {
			entries.value = [];
		}),
	};
}

function makeFollow() {
	return {
		following: ref(true),
		overflowing: ref(false),
		showMore: ref(false),
		newCount: ref(0),
		onScroll: vi.fn(),
		scrollToBottom: vi.fn(),
		reveal: vi.fn(),
		keepPosition: vi.fn(async (add: () => unknown) => {
			await add();
		}),
	};
}

let logs = makeLogs();
let follow = makeFollow();

vi.mock("../composables/useLogs", () => ({ useLogs: () => logs }));
vi.mock("../composables/useAutoFollow", () => ({
	useAutoFollow: () => follow,
}));

const ACTIVE_PALETTE = [
	"border-blue-500 bg-blue-900/40 text-blue-300",
	"border-emerald-500 bg-emerald-900/40 text-emerald-300",
	"border-violet-500 bg-violet-900/40 text-violet-300",
	"border-amber-500 bg-amber-900/40 text-amber-300",
	"border-pink-500 bg-pink-900/40 text-pink-300",
	"border-teal-500 bg-teal-900/40 text-teal-300",
	"border-orange-500 bg-orange-900/40 text-orange-300",
	"border-cyan-500 bg-cyan-900/40 text-cyan-300",
];
const LABEL_COLORS = [
	"text-blue-400",
	"text-emerald-400",
	"text-violet-400",
	"text-amber-400",
	"text-pink-400",
	"text-teal-400",
	"text-orange-400",
	"text-cyan-400",
];

// The same stable name hash the view uses to pick a component's colour.
function compIndex(comp: string): number {
	let h = 0;
	for (let i = 0; i < comp.length; i++) h = (h * 31 + comp.charCodeAt(i)) >>> 0;
	return h % ACTIVE_PALETTE.length;
}

function entry(
	seq: number,
	fields: Partial<Omit<LogEntry, "seq">> = {},
): LogEntry {
	return {
		seq,
		ts: new Date(2026, 10, 29, 9, 5, 7, 42).toISOString(),
		level: "info",
		component: "server",
		msg: `message ${seq}`,
		...fields,
	};
}

let wrapper: VueWrapper | undefined;

function mountView() {
	wrapper = mount(LogsView, {
		global: {
			stubs: {
				AppLayout: AppLayoutStub,
				AppSelect: AppSelectStub,
				SystemSettingsLink: true,
			},
		},
	});
	return wrapper;
}

function rows(w: VueWrapper) {
	return w.findAll('[data-testid="log-row"]');
}

function chip(w: VueWrapper, comp: string) {
	const found = w.findAll("button").find((b) => b.text() === comp);
	if (!found) throw new Error(`no chip for ${comp}`);
	return found;
}

beforeEach(() => {
	logs = makeLogs();
	follow = makeFollow();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("log rows", () => {
	it("shows an empty state when there are no entries", () => {
		const w = mountView();
		expect(w.text()).toContain("No log entries yet.");
		expect(rows(w)).toHaveLength(0);
	});

	it("renders time, level, component and message with attrs", () => {
		logs.entries.value = [
			entry(1, {
				level: "warn",
				component: "agent",
				msg: "slow reply",
				attrs: { ms: "1200", model: "x" },
			}),
		];
		const w = mountView();
		const [row] = rows(w);
		const spans = row.findAll(":scope > span");
		expect(spans[0].text()).toBe("09:05:07.042");
		expect(spans[1].text()).toBe("warn");
		expect(spans[1].classes()).toContain("text-yellow-400");
		expect(spans[2].text()).toBe("agent");
		expect(spans[2].classes()).toContain(LABEL_COLORS[compIndex("agent")]);
		expect(spans[3].text()).toContain("slow reply");
		expect(spans[3].text()).toContain("ms=1200");
		expect(spans[3].text()).toContain("model=x");
		expect(w.text()).not.toContain("No log entries yet.");
	});

	it("shows tool before the message and the other attrs after it", () => {
		logs.entries.value = [
			entry(1, {
				component: "mcp",
				msg: "mcp: tool call",
				attrs: {
					source: "http",
					tool: "server_version_check",
					arguments: "{}",
				},
			}),
		];
		const w = mountView();
		const [row] = rows(w);
		const text = row.findAll(":scope > span")[3].text().replace(/\s+/g, " ");
		// Attr spans sit next to each other, spaced by margin only.
		expect(text).toBe(
			"tool=server_version_check mcp: tool call source=httparguments={}",
		);
		expect(row.findAll('[data-testid="log-priority-attr"]')).toHaveLength(1);
	});

	it("shows no tool placeholder when the entry has none", () => {
		logs.entries.value = [entry(1, { msg: "hello", attrs: { a: "1" } })];
		const w = mountView();
		const [row] = rows(w);
		expect(row.findAll('[data-testid="log-priority-attr"]')).toHaveLength(0);
		expect(row.findAll(":scope > span")[3].text().replace(/\s+/g, " ")).toBe(
			"hello a=1",
		);
	});

	it("colours each level and falls back for an unknown one", () => {
		logs.entries.value = [
			entry(1, { level: "debug" }),
			entry(2, { level: "info" }),
			entry(3, { level: "warn" }),
			entry(4, { level: "error" }),
			entry(5, { level: "trace" as LogLevel }),
		];
		const w = mountView();
		const levelClasses = rows(w).map((r) =>
			r.findAll(":scope > span")[1].classes(),
		);
		expect(levelClasses[0]).toContain("text-gray-500");
		expect(levelClasses[1]).toContain("text-blue-400");
		expect(levelClasses[2]).toContain("text-yellow-400");
		expect(levelClasses[3]).toContain("text-red-400");
		expect(levelClasses[4]).toContain("text-gray-400");
	});

	it("shows the error banner", () => {
		logs.error.value = "stream closed";
		const w = mountView();
		expect(w.text()).toContain("stream closed");
	});
});

describe("connection dot", () => {
	it("reads Live when connected and Reconnecting otherwise", async () => {
		const w = mountView();
		expect(w.find('[title="Live"]').classes()).toContain("bg-green-500");
		logs.connected.value = false;
		await w.vm.$nextTick();
		const dot = w.find('[title="Reconnecting…"]');
		expect(dot.classes()).toContain("animate-pulse");
	});
});

describe("filters", () => {
	it("toggles component chips between inactive and active colours", async () => {
		logs.allComponents.value = ["agent", "server"];
		logs.filterComponents.value = new Set(["server"]);
		const w = mountView();
		expect(chip(w, "server").classes().join(" ")).toContain(
			ACTIVE_PALETTE[compIndex("server")],
		);
		expect(chip(w, "agent").classes()).toContain("text-gray-500");

		await chip(w, "agent").trigger("click");
		expect(logs.toggleComponent).toHaveBeenCalledWith("agent");
		expect(chip(w, "agent").classes().join(" ")).toContain(
			ACTIVE_PALETTE[compIndex("agent")],
		);
	});

	it("binds the level select", async () => {
		const w = mountView();
		const select = w.find('select[aria-label="Log level"]');
		expect(select.findAll("option").map((o) => o.text())).toEqual([
			"DEBUG+",
			"INFO+",
			"WARN+",
			"ERROR",
		]);
		await select.setValue("warn");
		expect(logs.filterLevel.value).toBe("warn");
	});

	it("binds the text filter", async () => {
		const w = mountView();
		await w.find('input[type="search"]').setValue("boom");
		expect(logs.filterText.value).toBe("boom");
	});

	it("clears the logs", async () => {
		logs.entries.value = [entry(1)];
		const w = mountView();
		const clear = w.findAll("button").find((b) => b.text() === "Clear");
		await clear?.trigger("click");
		expect(logs.clearLogs).toHaveBeenCalled();
		expect(rows(w)).toHaveLength(0);
	});
});

describe("history", () => {
	it("loads previous lines while keeping the scroll position", async () => {
		logs.hasMore.value = true;
		const w = mountView();
		const button = w.findAll("button").find((b) => b.text().includes("Load"));
		expect(button?.text()).toBe("↑ Load previous 200 lines");
		await button?.trigger("click");
		expect(follow.keepPosition).toHaveBeenCalledWith(logs.loadPrevious);
		expect(logs.loadPrevious).toHaveBeenCalled();
	});

	it("disables the button while loading", () => {
		logs.hasMore.value = true;
		logs.loadingMore.value = true;
		const w = mountView();
		const button = w
			.findAll("button")
			.find((b) => b.text().includes("Loading…"));
		expect(button?.attributes("disabled")).toBeDefined();
	});
});

describe("long entries", () => {
	it("collapses past 2,000 characters and expands on demand", async () => {
		const msg = "a".repeat(1995);
		logs.entries.value = [entry(1, { msg, attrs: { key: "value" } })];
		// "a"*1995 + " key=value" is 2005 characters.
		const w = mountView();
		const text = () => rows(w)[0].findAll(":scope > span")[3].text();
		expect(text()).toContain("+5");
		expect(text()).toContain("bytes");
		expect(text()).not.toContain("key=value");

		const expand = rows(w)[0]
			.findAll("button")
			.find((b) => b.text().startsWith("+5"));
		await expand?.trigger("click");
		expect(text()).toContain("key=value");
		const collapse = rows(w)[0]
			.findAll("button")
			.find((b) => b.text() === "collapse");
		expect(collapse).toBeDefined();

		await collapse?.trigger("click");
		expect(text()).toContain("+5");
		expect(text()).not.toContain("collapse");
	});

	it("does not collapse an entry at the threshold", () => {
		logs.entries.value = [entry(1, { msg: "b".repeat(2000) })];
		const w = mountView();
		expect(rows(w)[0].findAll("button")).toHaveLength(0);
	});
});

describe("auto-follow", () => {
	it("forwards scroll events", async () => {
		const w = mountView();
		await w.find('[data-testid="logs-scroll"]').trigger("scroll");
		expect(follow.onScroll).toHaveBeenCalled();
	});

	it("shows the More-below pill with the new count and follows on click", async () => {
		const w = mountView();
		expect(w.find('[data-testid="logs-more-below"]').exists()).toBe(false);
		follow.showMore.value = true;
		follow.newCount.value = 3;
		await w.vm.$nextTick();
		const pill = w.find('[data-testid="logs-more-below"]');
		expect(pill.text()).toContain("3 new");
		await pill.trigger("click");
		expect(follow.scrollToBottom).toHaveBeenCalled();
	});
});
