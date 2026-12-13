// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import DaemonsView from "./DaemonsView.vue";
import { AppLayoutStub } from "./viewTestStubs";

// #1793: System > Daemons lists running processes, restarts managed ones,
// tails their logs over SSE, and refreshes every five seconds.

vi.mock("../stores/auth", () => ({
	useAuthStore: () => ({ getToken: () => "tok" }),
}));

class FakeEventSource {
	static instances: FakeEventSource[] = [];
	url: string;
	closed = false;
	onmessage: ((ev: { data: string }) => void) | null = null;
	onerror: (() => void) | null = null;
	constructor(url: string) {
		this.url = url;
		FakeEventSource.instances.push(this);
	}
	close() {
		this.closed = true;
	}
	emit(data: string) {
		this.onmessage?.({ data });
	}
}

const GB = 1024 * 1024 * 1024;
const MB = 1024 * 1024;

const DAEMONS = [
	{
		name: "aviary",
		type: "server",
		pid: 42,
		addr: "127.0.0.1:16677",
		started: "2026-11-29T10:00:00Z",
		uptime: "1h",
		cpu_percent: 2.345,
		rss_bytes: 2 * GB,
		status: "running",
		managed: false,
	},
	{
		name: "bot/signal/+1555",
		type: "signal",
		pid: 7,
		started: "2026-11-29T10:00:00Z",
		uptime: "5m",
		cpu_percent: 0,
		rss_bytes: 1.2 * GB,
		status: "disk-wait",
		managed: true,
	},
	{
		name: "bot/slack/ ",
		type: "slack",
		started: "",
		uptime: "2m",
		cpu_percent: -1,
		rss_bytes: 300 * MB,
		status: "error",
		error: "token revoked",
		managed: false,
	},
	{
		name: "weird",
		type: "matrix",
		started: "",
		uptime: "1s",
		cpu_percent: -1,
		rss_bytes: 0,
		status: "",
		managed: false,
	},
	{
		name: "bot/discord/x",
		type: "discord",
		started: "",
		uptime: "1s",
		cpu_percent: -1,
		rss_bytes: 512 * 1024,
		status: "idle",
		managed: false,
	},
	{
		name: "z",
		type: "other",
		started: "",
		uptime: "1s",
		cpu_percent: -1,
		rss_bytes: 0,
		status: "stopped",
		managed: false,
	},
];

type Handler = (
	url: string,
	init?: RequestInit,
) => Response | Promise<Response>;

const fetchMock =
	vi.fn<(url: string, init?: RequestInit) => Promise<Response>>();
let wrapper: VueWrapper | null = null;

function json(body: unknown, status = 200) {
	return new Response(JSON.stringify(body), { status });
}

function route(handler: Handler) {
	fetchMock.mockImplementation(async (url, init) => handler(url, init));
}

function mountView() {
	wrapper = mount(DaemonsView, {
		global: {
			stubs: { AppLayout: AppLayoutStub, SystemSettingsLink: true },
		},
	});
	return wrapper;
}

function cards(w: VueWrapper) {
	return w.findAll("main .grid > div.rounded-xl");
}

beforeEach(() => {
	FakeEventSource.instances = [];
	vi.stubGlobal("fetch", fetchMock);
	vi.stubGlobal("EventSource", FakeEventSource);
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.useRealTimers();
	vi.unstubAllGlobals();
	fetchMock.mockReset();
});

describe("DaemonsView", () => {
	it("renders each daemon with names, icons, stats and status styling", async () => {
		route(() => json(DAEMONS));
		const w = mountView();
		await flushPromises();

		expect(fetchMock).toHaveBeenCalledWith("/api/daemons", {
			headers: { Authorization: "Bearer tok" },
		});
		expect(w.find("header").text()).toBe("6 processes");
		expect(w.find("nav").text()).toContain("Updated just now");
		expect(w.find("nav button").text()).toBe("Refresh");

		const c = cards(w);
		expect(c).toHaveLength(6);

		// Server card: display name, icon, stats, memory bar at 100%.
		const server = c[0];
		expect(server.text()).toContain("Aviary Server");
		expect(server.text()).toContain("⚙");
		expect(server.text()).toContain("Running · 1h uptime");
		expect(server.text()).toContain("PID42");
		expect(server.text()).toContain("Address127.0.0.1:16677");
		expect(server.text()).toContain("2.0 GB");
		expect(server.text()).toContain("2.3%");
		expect(server.find("dd.text-green-600").text()).toBe("running");
		const serverBar = server.find(".h-1\\.5.w-full > div");
		expect(serverBar.classes()).toContain("bg-red-500");
		expect(serverBar.attributes("style")).toContain("width: 100%");
		expect(server.find("button").attributes("title")).toBe("Restart Aviary");
		expect(server.find("button").attributes("disabled")).toBeUndefined();
		// Servers have no log tail.
		expect(server.text()).not.toContain("Logs");

		// Managed signal channel: "agent (type id)", yellow bar at 60%.
		const signal = c[1];
		expect(signal.text()).toContain("bot (signal +1555)");
		expect(signal.text()).toContain("📡");
		expect(signal.text()).toContain("managed");
		expect(signal.text()).toContain("Disk-wait");
		expect(signal.find(".rounded-full.bg-yellow-400").exists()).toBe(true);
		expect(signal.find(".text-yellow-600").exists()).toBe(true);
		expect(signal.find("dd.text-gray-600").text()).toBe("disk-wait");
		expect(signal.text()).toContain("0.0%");
		const signalBar = signal.find(".h-1\\.5.w-full > div");
		expect(signalBar.classes()).toContain("bg-yellow-400");
		expect(signalBar.attributes("style")).toContain("width: 60%");
		expect(signal.find("button").attributes("title")).toBe(
			"Restart bot (signal +1555)",
		);
		expect(signal.text()).toContain("Logs");

		// Slack with blank configured ID, error state, blue bar, kB-free MB.
		const slack = c[2];
		expect(slack.text()).toContain("bot (slack)");
		expect(slack.text()).toContain("💬");
		expect(slack.text()).toContain("300.0 MB");
		expect(slack.text()).toContain("token revoked");
		expect(slack.text()).toContain("Started—");
		expect(slack.text()).not.toContain("CPU");
		expect(slack.find(".text-red-500").exists()).toBe(true);
		expect(slack.find("dd.text-red-500").text()).toBe("error");
		expect(slack.find(".h-1\\.5.w-full > div").classes()).toContain(
			"bg-blue-500",
		);
		const slackBtn = slack.find("button");
		expect(slackBtn.attributes("disabled")).toBeDefined();
		expect(slackBtn.attributes("title")).toBe(
			"Only Aviary-managed daemons can be restarted here",
		);

		// Unknown type with no status or memory.
		const weird = c[3];
		expect(weird.text()).toContain("weird");
		expect(weird.text()).toContain("●");
		expect(weird.text()).toContain("Running · 1s uptime");
		expect(weird.text()).not.toContain("Memory");
		expect(weird.find("span.bg-gray-100").exists()).toBe(true);

		// Discord in kB with an unknown status: yellow dot, matching its text.
		const discord = c[4];
		expect(discord.text()).toContain("bot (discord x)");
		expect(discord.text()).toContain("🎮");
		expect(discord.text()).toContain("512 kB");
		expect(discord.text()).toContain("Idle");
		expect(discord.find(".rounded-full.bg-yellow-400").exists()).toBe(true);
		expect(discord.find(".rounded-full.bg-green-500").exists()).toBe(false);

		// Stopped status is red in the header but neutral in the stats grid.
		const stopped = c[5];
		expect(stopped.find(".rounded-full.bg-red-500").exists()).toBe(true);
		expect(stopped.find("dd.text-gray-600").text()).toBe("stopped");
	});

	it("formats a start time", async () => {
		route(() =>
			json([{ ...DAEMONS[3], started: "2026-11-29T10:00:00Z", name: "x" }]),
		);
		const w = mountView();
		await flushPromises();
		expect(w.find("header").text()).toBe("1 process");
		expect(w.text()).not.toContain("Started—");
		expect(w.text()).toMatch(/Started\S+/);
	});

	it("shows skeletons while loading and the empty state after", async () => {
		let resolve!: (r: Response) => void;
		fetchMock.mockReturnValue(
			new Promise<Response>((r) => {
				resolve = r;
			}),
		);
		const w = mountView();
		await flushPromises();
		expect(w.find("nav button").text()).toBe("Loading…");
		expect(w.find("nav button").attributes("disabled")).toBeDefined();
		expect(w.text()).not.toContain("No daemons running.");

		resolve(json([]));
		await flushPromises();
		expect(w.text()).toContain("No daemons running.");
		expect(w.find("header").text()).toBe("0 processes");
	});

	it("retries retryable statuses before succeeding", async () => {
		vi.useFakeTimers();
		const statuses = [503, 502];
		route(() => {
			const s = statuses.shift();
			return s ? new Response("", { status: s }) : json(DAEMONS.slice(0, 1));
		});
		const w = mountView();
		await vi.advanceTimersByTimeAsync(250 + 750);
		await flushPromises();
		expect(fetchMock).toHaveBeenCalledTimes(3);
		expect(cards(w)).toHaveLength(1);
		expect(w.text()).not.toContain("HTTP");
	});

	it("shows an error after exhausting retries or on a non-retryable status", async () => {
		vi.useFakeTimers();
		route(() => new Response("", { status: 500 }));
		const w = mountView();
		await vi.advanceTimersByTimeAsync(250 + 750 + 1500);
		await flushPromises();
		expect(fetchMock).toHaveBeenCalledTimes(4);
		expect(w.text()).toContain("Error: HTTP 500");

		route(() => new Response("", { status: 401 }));
		await w.find("nav button").trigger("click");
		await flushPromises();
		expect(fetchMock).toHaveBeenCalledTimes(5);
		expect(w.text()).toContain("Error: HTTP 401");
	});

	it("refreshes on an interval, reports elapsed time, and stops on unmount", async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date("2026-11-29T12:00:00Z"));
		route(() => json(DAEMONS.slice(0, 1)));
		const w = mountView();
		await flushPromises();
		expect(fetchMock).toHaveBeenCalledTimes(1);

		await vi.advanceTimersByTimeAsync(5000);
		expect(fetchMock).toHaveBeenCalledTimes(2);

		// Failed refreshes leave lastRefresh (12:00:05) in place, so it ages.
		route(() => new Response("", { status: 401 }));
		vi.setSystemTime(new Date("2026-11-29T12:00:25Z"));
		await vi.advanceTimersByTimeAsync(5000);
		expect(w.find("nav").text()).toContain("Updated 25s ago");

		vi.setSystemTime(new Date("2026-11-29T12:03:00Z"));
		await vi.advanceTimersByTimeAsync(5000);
		expect(w.find("nav").text()).toContain("Updated 3m ago");

		const calls = fetchMock.mock.calls.length;
		w.unmount();
		wrapper = null;
		await vi.advanceTimersByTimeAsync(20000);
		expect(fetchMock).toHaveBeenCalledTimes(calls);
	});

	it("restarts a managed daemon and refetches", async () => {
		let restartBody: string | undefined;
		route((url, init) => {
			if (url === "/api/daemons/restart") {
				restartBody = init?.body as string;
				expect(init?.method).toBe("POST");
				expect(init?.headers).toMatchObject({ Authorization: "Bearer tok" });
				return new Response("", { status: 200 });
			}
			return json(DAEMONS.slice(0, 2));
		});
		const w = mountView();
		await flushPromises();
		const btn = cards(w)[1].find("button");
		await btn.trigger("click");
		expect(cards(w)[1].find("button").text()).toBe("Restarting…");
		// A second click while restarting is ignored.
		await cards(w)[1].find("button").trigger("click");
		await flushPromises();

		expect(JSON.parse(restartBody ?? "")).toEqual({ key: "bot/signal/+1555" });
		const restartCalls = fetchMock.mock.calls.filter(
			([u]) => u === "/api/daemons/restart",
		);
		expect(restartCalls).toHaveLength(1);
		expect(fetchMock).toHaveBeenCalledTimes(3);
		expect(cards(w)[1].find("button").text()).toBe("Restart");
	});

	it("shows the server's message or status when a restart fails", async () => {
		let reply = new Response("cannot restart", { status: 409 });
		route((url) =>
			url === "/api/daemons/restart" ? reply : json(DAEMONS.slice(0, 1)),
		);
		const w = mountView();
		await flushPromises();
		await cards(w)[0].find("button").trigger("click");
		await flushPromises();
		expect(w.text()).toContain("cannot restart");

		reply = new Response("", { status: 500 });
		await cards(w)[0].find("button").trigger("click");
		await flushPromises();
		expect(w.text()).toContain("HTTP 500");

		fetchMock.mockImplementationOnce(() => Promise.reject("offline"));
		await cards(w)[0].find("button").trigger("click");
		await flushPromises();
		expect(w.text()).toContain("offline");
		expect(fetchMock).toHaveBeenCalledTimes(4);
	});

	it("ignores restart clicks on unmanaged daemons", async () => {
		route(() => json([DAEMONS[2]]));
		const w = mountView();
		await flushPromises();
		// Disabled buttons ignore trigger(), so call the handler directly.
		const btn = cards(w)[0].find("button");
		(btn.element as HTMLButtonElement).disabled = false;
		await btn.trigger("click");
		await flushPromises();
		expect(fetchMock).toHaveBeenCalledTimes(1);
	});

	it("streams, caps, and closes daemon logs", async () => {
		route(() => json([DAEMONS[1]]));
		const w = mountView();
		await flushPromises();

		const toggle = () => cards(w)[0].find(".mt-4 > button");
		expect(toggle().text()).toContain("▸");
		await toggle().trigger("click");
		expect(toggle().text()).toContain("▾");
		expect(w.text()).toContain("No output yet…");

		expect(FakeEventSource.instances).toHaveLength(1);
		const es = FakeEventSource.instances[0];
		expect(es.url).toBe(
			"/api/daemons/logs?key=bot%2Fsignal%2F%2B1555&token=tok",
		);

		es.emit(JSON.stringify("hello"));
		await flushPromises();
		expect(toggle().text()).toContain("1 line");
		expect(w.text()).toContain("hello");

		es.emit("not json");
		await flushPromises();
		expect(toggle().text()).toMatch(/1 line$/);

		for (let i = 0; i < 510; i++) es.emit(JSON.stringify(`l${i}`));
		await flushPromises();
		expect(toggle().text()).toContain("500 lines");
		expect(w.text()).not.toContain("hello");
		expect(w.text()).toContain("l509");

		// Closing the panel closes the stream; lines are kept.
		await toggle().trigger("click");
		expect(es.closed).toBe(true);
		expect(toggle().text()).toContain("▸");
		expect(toggle().text()).toContain("500 lines");

		// Reopening starts a new stream; an error closes it.
		await toggle().trigger("click");
		expect(FakeEventSource.instances).toHaveLength(2);
		const es2 = FakeEventSource.instances[1];
		es2.onerror?.();
		expect(es2.closed).toBe(true);

		// Unmount closes any open stream.
		await toggle().trigger("click");
		await toggle().trigger("click");
		const es3 = FakeEventSource.instances[2];
		w.unmount();
		wrapper = null;
		expect(es3.closed).toBe(true);
	});

	// #2760: Restart on a shared daemon reaches only the card's own channel,
	// so the tooltip names that agent and counts the others it leaves running.
	it("says Restart on a shared daemon keeps it running for the other agents", async () => {
		const shared = {
			...DAEMONS[1],
			name: "bot/signal/+1555",
			agents: ["bot", "bot2", "bot3"],
		};
		route(() => json([DAEMONS[0], shared]));
		const w = mountView();
		await flushPromises();

		expect(cards(w)[1].find("button").attributes("title")).toBe(
			"Restart bot's channel only; the shared daemon keeps running for 2 other agents",
		);
	});

	// #2750: a shared daemon lists every agent that uses it, and an open Logs
	// panel stays open across refreshes because the card's name is stable.
	it("shows every agent of a shared daemon and keeps its logs open on refresh", async () => {
		vi.useFakeTimers();
		const shared = {
			...DAEMONS[1],
			name: "bot/signal/+1555",
			agents: ["bot", "bot2"],
		};
		route(() => json([DAEMONS[0], shared]));
		const w = mountView();
		await flushPromises();

		const card = () => cards(w)[1];
		expect(card().text()).toContain("bot, bot2 (signal +1555)");
		expect(card().find("button").attributes("title")).toBe(
			"Restart bot's channel only; the shared daemon keeps running for 1 other agent",
		);

		await card().find(".mt-4 > button").trigger("click");
		expect(card().find(".mt-4 > button").text()).toContain("▾");

		await vi.advanceTimersByTimeAsync(5000);
		await flushPromises();
		expect(fetchMock).toHaveBeenCalledTimes(2);
		expect(card().find(".mt-4 > button").text()).toContain("▾");
		expect(FakeEventSource.instances).toHaveLength(1);
		expect(FakeEventSource.instances[0].closed).toBe(false);
	});
});
