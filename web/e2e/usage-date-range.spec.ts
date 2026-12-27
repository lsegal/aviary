import { type ChildProcess, spawn } from "node:child_process";
import { existsSync } from "node:fs";
import { mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import path from "node:path";
import { expect, type Page, test } from "@playwright/test";

// The Usage page's date range against a live server, in browser time zones
// that differ from the server's (#2326). Usage records are seeded near local
// day boundaries, and every figure on the page must count the same local
// calendar days the date pickers show (#2323), including after a blank or
// inverted range (#2324). Other specs mock MCP; this one starts its own
// `aviary serve` in a temporary home, so it needs a built binary: CI's
// ./aviary, or AVIARY_E2E_BINARY.

const BINARY = path.resolve(process.env.AVIARY_E2E_BINARY ?? "aviary");
const ZONES = ["America/Los_Angeles", "Asia/Tokyo"] as const;
// Days before the browser's "today" that get a record at 03:00 and 20:00
// local time: inside and just outside Today, 7d and 30d.
const DAYS_AGO = [0, 1, 2, 6, 7, 8, 29, 30, 31];
const HOURS = [3, 20];

interface Seed {
	at: Date;
	tokens: number;
}

// ── Time zone arithmetic ─────────────────────────────────────────────────────

function parts(zone: string, at: Date) {
	const fmt = new Intl.DateTimeFormat("en-US", {
		timeZone: zone,
		hourCycle: "h23",
		year: "numeric",
		month: "2-digit",
		day: "2-digit",
		hour: "2-digit",
		minute: "2-digit",
		second: "2-digit",
		weekday: "short",
	});
	const p = Object.fromEntries(
		fmt.formatToParts(at).map((x) => [x.type, x.value]),
	);
	return {
		date: `${p.year}-${p.month}-${p.day}`,
		hour: Number(p.hour),
		weekday: ["Sun", "Mon", "Tue", "Wed", "Thu", "Fri", "Sat"].indexOf(
			p.weekday,
		),
		wall: Date.UTC(
			Number(p.year),
			Number(p.month) - 1,
			Number(p.day),
			Number(p.hour),
			Number(p.minute),
			Number(p.second),
		),
	};
}

/** The zone's UTC offset in minutes at an instant. */
function offsetMinutes(zone: string, at: Date) {
	return Math.round((parts(zone, at).wall - at.getTime()) / 60_000);
}

/** The instant a wall-clock date and hour in zone falls on. */
function zoned(zone: string, date: string, hour: number, minute = 0) {
	const [y, m, d] = date.split("-").map(Number);
	const wall = Date.UTC(y, m - 1, d, hour, minute);
	let at = new Date(wall - offsetMinutes(zone, new Date(wall)) * 60_000);
	at = new Date(wall - offsetMinutes(zone, at) * 60_000);
	return at;
}

function addDays(date: string, days: number) {
	const d = new Date(`${date}T00:00:00Z`);
	d.setUTCDate(d.getUTCDate() + days);
	return d.toISOString().slice(0, 10);
}

/** RFC 3339 with the zone's own offset, as Aviary stamps records. */
function stamp(zone: string, at: Date) {
	const off = offsetMinutes(zone, at);
	const local = new Date(at.getTime() + off * 60_000).toISOString();
	const sign = off < 0 ? "-" : "+";
	const abs = Math.abs(off);
	const hh = String(Math.floor(abs / 60)).padStart(2, "0");
	const mm = String(abs % 60).padStart(2, "0");
	return `${local.slice(0, 19)}${sign}${hh}:${mm}`;
}

// The browser's "today" in each zone is the real yesterday there, so every
// seeded record is in the past for the server, whose own clock is real.
function browserToday(zone: string) {
	return addDays(parts(zone, new Date()).date, -1);
}

// ── Live server ──────────────────────────────────────────────────────────────

function freePort() {
	return new Promise<number>((resolve, reject) => {
		const srv = createServer();
		srv.on("error", reject);
		srv.listen(0, "127.0.0.1", () => {
			const addr = srv.address();
			srv.close(() =>
				typeof addr === "object" && addr
					? resolve(addr.port)
					: reject(new Error("no port")),
			);
		});
	});
}

let server: ChildProcess | undefined;
let home = "";
let baseURL = "";
const seeds: Seed[] = [];

test.beforeAll(async () => {
	test.skip(
		!existsSync(BINARY) && !process.env.CI,
		`needs a built aviary binary at ${BINARY} (set AVIARY_E2E_BINARY)`,
	);
	home = await mkdtemp(path.join(tmpdir(), "aviary-usage-e2e-"));
	const dataDir = path.join(home, "data");
	await mkdir(path.join(dataDir, "usage"), { recursive: true });

	// Records stamped in each test zone's offset, every other one in UTC, the
	// way a server in another zone would write the same instant.
	const lines: string[] = [];
	let n = 0;
	for (const zone of ZONES) {
		const today = browserToday(zone);
		for (const ago of DAYS_AGO) {
			for (const hour of HOURS) {
				n++;
				const at = zoned(zone, addDays(today, -ago), hour);
				const tokens = n;
				seeds.push({ at, tokens });
				lines.push(
					JSON.stringify({
						timestamp: n % 2 ? stamp(zone, at) : at.toISOString(),
						session_id: `usage-e2e-${n}`,
						agent_id: "main",
						model: "claude/opus",
						provider: "claude",
						input_tokens: tokens - (tokens % 2),
						output_tokens: tokens % 2,
					}),
				);
			}
		}
	}
	await writeFile(
		path.join(dataDir, "usage", "usage.jsonl"),
		`${lines.join("\n")}\n`,
	);

	const port = await freePort();
	const config = path.join(home, "aviary.yaml");
	await writeFile(
		config,
		[
			"server:",
			`  port: ${port}`,
			"  no_tls: true",
			"  disable_token_auth: true",
			"  auto_update: false",
			// An agent, so the app opens the page instead of the setup wizard.
			"agents:",
			"  - name: bot",
			"    model: vllm/test",
			"",
		].join("\n"),
	);
	baseURL = `http://127.0.0.1:${port}`;
	server = spawn(BINARY, ["serve", "--config", config, "--data-dir", dataDir], {
		cwd: home,
		// A clean environment: the server runs in UTC, unlike the browser,
		// and nothing points it at the real config, data or checkout.
		env: {
			PATH: process.env.PATH ?? "",
			HOME: home,
			XDG_CONFIG_HOME: home,
			TZ: "UTC",
		},
		stdio: "ignore",
	});
	const deadline = Date.now() + 30_000;
	for (;;) {
		try {
			const res = await fetch(`${baseURL}/api/health`);
			if (res.ok) break;
		} catch {
			// not listening yet
		}
		if (server.exitCode !== null)
			throw new Error(`aviary serve exited with ${server.exitCode}`);
		if (Date.now() > deadline) throw new Error("aviary serve never answered");
		await new Promise((r) => setTimeout(r, 200));
	}
});

test.afterAll(async () => {
	if (server && server.exitCode === null) {
		const exited = new Promise((r) => server?.once("exit", r));
		server.kill("SIGTERM");
		await Promise.race([exited, new Promise((r) => setTimeout(r, 10_000))]);
		if (server.exitCode === null) server.kill("SIGKILL");
	}
	if (home) await rm(home, { recursive: true, force: true });
});

// ── Page readers ─────────────────────────────────────────────────────────────

interface Shown {
	start: string;
	end: string;
	header: string;
	activity: string;
	days: { date: string; tokens: number }[];
	hours: number[];
	weekdays: number[];
}

async function shown(page: Page): Promise<Shown> {
	const read = (id: string, key: string) =>
		page.getByTestId(id).evaluateAll(
			(els, k) =>
				els.map((el) => ({
					key: el.getAttribute(`data-${k}`) ?? "",
					tokens: Number(el.getAttribute("data-tokens")),
				})),
			key,
		);
	const text = async (id: string) =>
		((await page.getByTestId(id).textContent()) ?? "")
			.replace(/\s+/g, " ")
			.trim();
	const [days, hours, weekdays] = await Promise.all([
		read("usage-day", "date"),
		read("usage-hour", "hour"),
		read("usage-weekday", "day"),
	]);
	return {
		start: await page.getByLabel("Start date").inputValue(),
		end: await page.getByLabel("End date").inputValue(),
		header: await text("usage-total-tokens"),
		activity: await text("usage-activity-total"),
		days: days.map((d) => ({ date: d.key, tokens: d.tokens })),
		hours: hours.map((h) => h.tokens),
		weekdays: weekdays.map((w) => w.tokens),
	};
}

/** What the page should show for the local days from start to end. */
function expected(zone: string, start: string, end: string) {
	const days: { date: string; tokens: number }[] = [];
	for (let d = start; d <= end; d = addDays(d, 1))
		days.push({ date: d, tokens: 0 });
	const hours = Array(24).fill(0) as number[];
	const weekdays = Array(7).fill(0) as number[];
	let total = 0;
	for (const s of seeds) {
		const local = parts(zone, s.at);
		if (local.date < start || local.date > end) continue;
		total += s.tokens;
		hours[local.hour] += s.tokens;
		weekdays[local.weekday] += s.tokens;
		const day = days.find((x) => x.date === local.date);
		if (day) day.tokens += s.tokens;
	}
	return { total, days, hours, weekdays };
}

/**
 * Waits until every card agrees with the date pickers: the header counts the
 * records on those local days, the Daily Token Usage chart has a bar for each
 * of those days holding exactly its records, and Activity by Time places the
 * same tokens in their local hour and weekday.
 */
async function expectConsistent(page: Page, zone: string) {
	await expect(async () => {
		const s = await shown(page);
		expect(s.start, "start date").toMatch(/^\d{4}-\d{2}-\d{2}$/);
		expect(s.end, "end date").toMatch(/^\d{4}-\d{2}-\d{2}$/);
		const want = expected(zone, s.start, s.end);
		expect(s.header, "header total").toBe(`${want.total} tokens`);
		expect(s.activity, "Activity by Time total").toBe(`${want.total} tokens`);
		expect(s.days, "Daily Token Usage bars").toEqual(want.days);
		expect(s.hours, "Activity by Time hours").toEqual(want.hours);
		expect(s.weekdays, "Activity by Time weekdays").toEqual(want.weekdays);
	}).toPass({ timeout: 10_000 });
}

/** The cards agree with each other, whatever range they show. */
async function expectCardsAgree(page: Page) {
	await expect(async () => {
		const s = await shown(page);
		const sum = (xs: number[]) => xs.reduce((t, x) => t + x, 0);
		const daily = sum(s.days.map((d) => d.tokens));
		expect(s.header, "daily bars sum to the header").toBe(`${daily} tokens`);
		expect(s.activity).toBe(s.header);
		expect(sum(s.hours), "hours sum to the daily bars").toBe(daily);
		expect(sum(s.weekdays), "weekdays sum to the daily bars").toBe(daily);
	}).toPass({ timeout: 10_000 });
}

async function setDate(page: Page, label: string, value: string) {
	const input = page.getByLabel(label);
	await input.fill(value);
	await input.dispatchEvent("change");
}

// ── Specs ────────────────────────────────────────────────────────────────────

const CLOCKS = [
	{ name: "morning", hour: 4, minute: 0 },
	{ name: "evening", hour: 21, minute: 30 },
];

for (const zone of ZONES) {
	test.describe(`Usage date range in ${zone}`, () => {
		test.use({ timezoneId: zone });

		for (const clock of CLOCKS) {
			test(`${clock.name}: Today, 7d, 30d and a custom range count local days`, async ({
				page,
			}) => {
				const today = browserToday(zone);
				await page.clock.install({
					time: zoned(zone, today, clock.hour, clock.minute),
				});
				await page.goto(`${baseURL}/system/usage`);
				await expect(page.getByTestId("usage-total-tokens")).toBeVisible();

				const presets = [
					{ label: "Today", starts: [today] },
					{ label: "7d", starts: [addDays(today, -6), addDays(today, -7)] },
					{
						label: "30d",
						starts: [addDays(today, -29), addDays(today, -30)],
					},
				];
				for (const preset of presets) {
					await test.step(preset.label, async () => {
						await page
							.getByRole("button", { name: preset.label, exact: true })
							.click();
						await expect(page.getByLabel("End date")).toHaveValue(today);
						expect(preset.starts).toContain(
							await page.getByLabel("Start date").inputValue(),
						);
						await expectConsistent(page, zone);
					});
				}

				await test.step("custom range", async () => {
					const start = addDays(today, -8);
					const end = addDays(today, -1);
					await setDate(page, "Start date", start);
					await setDate(page, "End date", end);
					await expect(page.getByLabel("Start date")).toHaveValue(start);
					await expect(page.getByLabel("End date")).toHaveValue(end);
					await expectConsistent(page, zone);
				});
			});
		}

		test("a blank start date and an inverted range stay consistent and explain themselves", async ({
			page,
		}) => {
			const today = browserToday(zone);
			await page.clock.install({ time: zoned(zone, today, 21, 30) });
			await page.goto(`${baseURL}/system/usage`);
			await expect(page.getByTestId("usage-total-tokens")).toBeVisible();
			const message = page
				.getByRole("alert")
				.or(page.getByText(/before the start|after the end|invalid date/i));

			await test.step("blank start date", async () => {
				await setDate(page, "Start date", "");
				// Either the start date is refused (a real date comes back) or
				// the page says what range it is showing.
				const start = await page.getByLabel("Start date").inputValue();
				if (start) await expectConsistent(page, zone);
				else {
					await expect(message.first()).toBeVisible();
					await expectCardsAgree(page);
				}
			});

			await test.step("inverted range", async () => {
				await setDate(page, "End date", today);
				await setDate(page, "Start date", addDays(today, 6));
				await setDate(page, "End date", addDays(today, -3));
				const start = await page.getByLabel("Start date").inputValue();
				const end = await page.getByLabel("End date").inputValue();
				// Either the dates are swapped into order, or a message says
				// the range is backwards.
				if (!start || !end || start > end)
					await expect(message.first()).toBeVisible();
				if (start && end && start <= end) await expectConsistent(page, zone);
				else await expectCardsAgree(page);
			});
		});
	});
}
