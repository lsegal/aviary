// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import { type LogEntry, useLogs } from "./useLogs";

const mocks = vi.hoisted(() => ({
	getToken: vi.fn<() => string | null>(),
}));

vi.mock("../stores/auth", () => ({
	useAuthStore: () => ({ getToken: mocks.getToken }),
}));

class FakeEventSource {
	static instances: FakeEventSource[] = [];
	onopen: (() => void) | null = null;
	onmessage: ((e: MessageEvent) => void) | null = null;
	onerror: (() => void) | null = null;
	close = vi.fn();
	constructor(public url: string) {
		FakeEventSource.instances.push(this);
	}
	open() {
		this.onopen?.();
	}
	send(entry: Partial<LogEntry>) {
		this.raw(JSON.stringify(entry));
	}
	raw(data: string) {
		this.onmessage?.({ data } as MessageEvent);
	}
	fail() {
		this.onerror?.();
	}
}

function latest() {
	const es = FakeEventSource.instances.at(-1);
	if (!es) throw new Error("no event source");
	return es;
}

function entry(
	seq: number,
	over: Partial<LogEntry> = {},
): Partial<LogEntry> & { seq: number } {
	return {
		seq,
		ts: "2026-12-01T00:00:00Z",
		level: "info",
		component: "server",
		msg: `line ${seq}`,
		...over,
	};
}

type Logs = ReturnType<typeof useLogs>;
let wrapper: VueWrapper | null = null;

function mountLogs(): Logs {
	let logs: Logs | undefined;
	wrapper = mount(
		defineComponent({
			setup() {
				logs = useLogs();
				return () => h("div");
			},
		}),
	);
	if (!logs) throw new Error("useLogs not set up");
	return logs;
}

async function flush() {
	await vi.advanceTimersByTimeAsync(32);
}

function historyResponse(body: unknown, ok = true) {
	return { ok, json: async () => body } as Response;
}

const fetchMock = vi.fn<typeof fetch>();

beforeEach(() => {
	vi.useFakeTimers();
	FakeEventSource.instances = [];
	mocks.getToken.mockReset().mockReturnValue(null);
	fetchMock.mockReset();
	vi.stubGlobal("EventSource", FakeEventSource);
	vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.useRealTimers();
	vi.unstubAllGlobals();
});

describe("useLogs streaming", () => {
	it("connects with the tail size and the auth token", () => {
		mocks.getToken.mockReturnValue("secret");
		mountLogs();
		const url = new URL(latest().url, "http://x");
		expect(url.pathname).toBe("/api/logs");
		expect(url.searchParams.get("tail")).toBe("200");
		expect(url.searchParams.get("token")).toBe("secret");
	});

	it("omits the token when signed out", () => {
		mountLogs();
		expect(latest().url).toBe("/api/logs?tail=200");
	});

	it("marks the stream connected and batches messages into entries", async () => {
		const logs = mountLogs();
		const es = latest();
		es.open();
		expect(logs.connected.value).toBe(true);
		expect(logs.hasMore.value).toBe(true);
		es.send(entry(1));
		es.raw("not json");
		es.send(entry(2));
		expect(logs.entries.value).toEqual([]);
		await flush();
		expect(logs.entries.value.map((e) => e.seq)).toEqual([1, 2]);
		es.send(entry(3));
		await flush();
		expect(logs.entries.value.map((e) => e.seq)).toEqual([1, 2, 3]);
	});

	it("drops pending lines when a reconnect opens before they flush", async () => {
		const logs = mountLogs();
		latest().open();
		latest().send(entry(1));
		await flush();
		latest().send(entry(2));
		latest().open();
		await flush();
		expect(logs.entries.value.map((e) => e.seq)).toEqual([1]);
	});

	it("replaces shown entries with the re-sent tail after reconnecting", async () => {
		const logs = mountLogs();
		latest().open();
		latest().send(entry(1));
		latest().send(entry(2));
		await flush();

		latest().fail();
		expect(logs.connected.value).toBe(false);
		expect(logs.error.value).toMatch(/reconnecting/);
		await vi.advanceTimersByTimeAsync(1_000);
		expect(FakeEventSource.instances).toHaveLength(2);

		latest().open();
		expect(logs.error.value).toBeNull();
		latest().send(entry(1, { msg: "fresh" }));
		await flush();
		expect(logs.entries.value.map((e) => e.msg)).toEqual(["fresh"]);
	});

	it("backs off reconnects and resets the delay once connected", async () => {
		mountLogs();
		latest().fail();
		await vi.advanceTimersByTimeAsync(1_000);
		expect(FakeEventSource.instances).toHaveLength(2);
		latest().fail();
		await vi.advanceTimersByTimeAsync(1_999);
		expect(FakeEventSource.instances).toHaveLength(2);
		await vi.advanceTimersByTimeAsync(1);
		expect(FakeEventSource.instances).toHaveLength(3);
		latest().open();
		latest().fail();
		await vi.advanceTimersByTimeAsync(1_000);
		expect(FakeEventSource.instances).toHaveLength(4);
	});

	it("trims to the cap when live lines exceed it", async () => {
		const logs = mountLogs();
		latest().open();
		for (let i = 0; i < 2001; i++) latest().send(entry(i));
		await flush();
		expect(logs.entries.value).toHaveLength(1800);
		expect(logs.entries.value[0].seq).toBe(201);
	});

	it("closes the stream and cancels timers on unmount", async () => {
		const logs = mountLogs();
		const first = latest();
		first.open();
		first.send(entry(1));
		first.fail();
		expect(first.close).toHaveBeenCalled();
		wrapper?.unmount();
		wrapper = null;
		await vi.advanceTimersByTimeAsync(60_000);
		expect(FakeEventSource.instances).toHaveLength(1);
		expect(logs.entries.value).toEqual([]);
	});

	it("stops reconnecting after unmount even if an error arrives", async () => {
		const logs = mountLogs();
		const es = latest();
		es.open();
		es.send(entry(1));
		wrapper?.unmount();
		wrapper = null;
		expect(es.close).toHaveBeenCalled();
		es.fail();
		expect(logs.error.value).toBeNull();
		await vi.advanceTimersByTimeAsync(60_000);
		expect(FakeEventSource.instances).toHaveLength(1);
		expect(logs.entries.value).toEqual([]);
	});
});

describe("useLogs filtering", () => {
	async function seeded() {
		const logs = mountLogs();
		latest().open();
		latest().send(entry(1, { level: "debug", component: "db", msg: "query" }));
		latest().send(
			entry(2, { level: "info", component: "server", msg: "boot" }),
		);
		latest().send(
			entry(3, {
				level: "warn",
				component: "agent",
				msg: "slow",
				attrs: { job: "J42" },
			}),
		);
		latest().send(
			entry(4, { level: "error", component: "server", msg: "boom" }),
		);
		await flush();
		return logs;
	}

	it("lists unique components sorted", async () => {
		const logs = await seeded();
		expect(logs.allComponents.value).toEqual(["agent", "db", "server"]);
	});

	it("filters by minimum level", async () => {
		const logs = await seeded();
		expect(logs.filtered.value.map((e) => e.seq)).toEqual([2, 3, 4]);
		logs.filterLevel.value = "debug";
		expect(logs.filtered.value.map((e) => e.seq)).toEqual([1, 2, 3, 4]);
		logs.filterLevel.value = "error";
		expect(logs.filtered.value.map((e) => e.seq)).toEqual([4]);
	});

	it("toggles component filters on and off", async () => {
		const logs = await seeded();
		logs.toggleComponent("server");
		expect(logs.filterComponents.value.has("server")).toBe(true);
		expect(logs.filtered.value.map((e) => e.seq)).toEqual([2, 4]);
		logs.toggleComponent("agent");
		expect(logs.filtered.value.map((e) => e.seq)).toEqual([2, 3, 4]);
		logs.toggleComponent("server");
		expect(logs.filtered.value.map((e) => e.seq)).toEqual([3]);
		logs.toggleComponent("agent");
		expect(logs.filtered.value.map((e) => e.seq)).toEqual([2, 3, 4]);
	});

	it("matches text against component, message and attributes", async () => {
		const logs = await seeded();
		logs.filterText.value = "  BOOM ";
		expect(logs.filtered.value.map((e) => e.seq)).toEqual([4]);
		logs.filterText.value = "job=j42";
		expect(logs.filtered.value.map((e) => e.seq)).toEqual([3]);
		logs.filterText.value = "agent";
		expect(logs.filtered.value.map((e) => e.seq)).toEqual([3]);
		logs.filterText.value = "nothing";
		expect(logs.filtered.value).toEqual([]);
	});
});

describe("useLogs history", () => {
	async function connectedWith(lines: Partial<LogEntry>[]) {
		const logs = mountLogs();
		latest().open();
		for (const l of lines) latest().send(l);
		await flush();
		return logs;
	}

	it("pages back from the oldest shown offset and prepends history", async () => {
		mocks.getToken.mockReturnValue("tok");
		const logs = await connectedWith([
			entry(1, { off: 500 }),
			entry(2, { off: 600 }),
		]);
		fetchMock.mockResolvedValue(
			historyResponse({
				entries: [entry(10, { msg: "old a" }), entry(11, { msg: "old b" })],
				hasMore: false,
			}),
		);
		await logs.loadPrevious();
		const url = new URL(String(fetchMock.mock.calls[0][0]), "http://x");
		expect(url.pathname).toBe("/api/logs/history");
		expect(url.searchParams.get("before")).toBe("500");
		expect(url.searchParams.get("limit")).toBe(String(logs.historyPageSize));
		expect(url.searchParams.get("token")).toBe("tok");
		expect(logs.entries.value.map((e) => [e.seq, e.msg])).toEqual([
			[-2, "old a"],
			[-1, "old b"],
			[1, "line 1"],
			[2, "line 2"],
		]);
		expect(logs.hasMore.value).toBe(false);
		expect(logs.loadingMore.value).toBe(false);
	});

	it("reports no more history when nothing shown has an offset", async () => {
		const logs = await connectedWith([entry(1)]);
		await logs.loadPrevious();
		expect(fetchMock).not.toHaveBeenCalled();
		expect(logs.hasMore.value).toBe(false);
	});

	it("ignores a second request while one is loading", async () => {
		const logs = await connectedWith([entry(1, { off: 10 })]);
		let resolve: (r: Response) => void = () => {};
		fetchMock.mockReturnValue(
			new Promise<Response>((r) => {
				resolve = r;
			}),
		);
		const first = logs.loadPrevious();
		expect(logs.loadingMore.value).toBe(true);
		await logs.loadPrevious();
		expect(fetchMock).toHaveBeenCalledTimes(1);
		resolve(historyResponse({ entries: [], hasMore: true }));
		await first;
		expect(logs.loadingMore.value).toBe(false);
		expect(logs.hasMore.value).toBe(true);
		expect(logs.entries.value).toHaveLength(1);
	});

	it("leaves entries alone on an error response or a network failure", async () => {
		const logs = await connectedWith([entry(1, { off: 10 })]);
		fetchMock.mockResolvedValueOnce(historyResponse({}, false));
		await logs.loadPrevious();
		fetchMock.mockRejectedValueOnce(new Error("offline"));
		await logs.loadPrevious();
		expect(logs.entries.value.map((e) => e.seq)).toEqual([1]);
		expect(logs.hasMore.value).toBe(true);
		expect(logs.loadingMore.value).toBe(false);
	});

	it("pages from the cleared position and keeps loaded history from trimming", async () => {
		const logs = await connectedWith([entry(1, { off: 900 })]);
		logs.clearLogs();
		expect(logs.entries.value).toEqual([]);
		expect(logs.hasMore.value).toBe(true);

		const page = Array.from({ length: 2000 }, (_, i) => entry(i));
		fetchMock.mockResolvedValue(
			historyResponse({ entries: page, hasMore: true }),
		);
		await logs.loadPrevious();
		const url = new URL(String(fetchMock.mock.calls[0][0]), "http://x");
		expect(url.searchParams.get("before")).toBe("900");
		expect(url.searchParams.has("token")).toBe(false);
		expect(logs.entries.value).toHaveLength(2000);
		expect(logs.entries.value[0].seq).toBe(-2000);

		// A live line fits within the raised cap instead of trimming history.
		latest().send(entry(5000));
		await flush();
		expect(logs.entries.value).toHaveLength(2001);
		await flushPromises();
	});
});
