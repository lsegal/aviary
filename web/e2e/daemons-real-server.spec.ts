import { appendFile, mkdir, readFile } from "node:fs/promises";
import path from "node:path";
import { expect, type Locator, type Page } from "@playwright/test";
import { type AviaryServer, test } from "./helpers/aviaryServer";

// System → Daemons against a real server running real channel processes: a
// fake signal-cli (fixtures/signal-cli) on PATH. DaemonsView.test.ts and
// internal/server/daemons_test.go cover the page and the handlers with fakes.
//
// Tests marked test.fail reproduce open bugs, so they fail on purpose until
// the fix lands. The fix's PR removes the marker.

const SHARED = "+15550000001"; // managed, used by bot and beta
const FAILING = "+15550000099"; // managed; the fake refuses accounts ending in 99
const EXTERNAL = "+15550000003"; // an external daemon on a closed port

/** Senders only one of the two agents on SHARED accepts. */
const SENDER = { bot: "+15557770001", beta: "+15557770002" } as const;
type Agent = keyof typeof SENDER;

test.use({
	aviaryPath: [path.resolve("web/e2e/fixtures/signal-cli")],
	// Appended to bot, the server's one agent, then a second agent.
	aviaryYaml: `    channels:
      - type: signal
        id: "${SHARED}"
        allow_from:
          - from: "${SENDER.bot}"
      - type: signal
        id: "${FAILING}"
      - type: signal
        id: "${EXTERNAL}"
        url: "127.0.0.1:1"
  - name: beta
    model: vllm/test
    channels:
      - type: signal
        id: "${SHARED}"
        allow_from:
          - from: "${SENDER.beta}"
`,
});

interface Daemon {
	name: string;
	type: string;
	pid?: number;
	status: string;
	error?: string;
	managed: boolean;
}

interface Request {
	pid: number;
	method: string;
	params?: { recipient?: string[] };
}

const fakeDir = (aviary: AviaryServer) =>
	path.join(aviary.home, "fake-signal-cli");

async function daemons(page: Page, aviary: AviaryServer): Promise<Daemon[]> {
	const res = await page.request.get(`${aviary.url}/api/daemons`, {
		headers: { Authorization: `Bearer ${aviary.token}` },
	});
	expect(res.ok()).toBe(true);
	return res.json();
}

/** The listed entry for the daemon SHARED runs on. */
async function shared(page: Page, aviary: AviaryServer) {
	return (await daemons(page, aviary)).find((d) => d.name.endsWith(SHARED));
}

/** Waits for SHARED's signal-cli to run under a PID other than `not`. */
async function runningPID(page: Page, aviary: AviaryServer, not = 0) {
	let pid = 0;
	await expect
		.poll(
			async () => {
				const d = await shared(page, aviary);
				pid = d?.pid ?? 0;
				return (
					pid !== 0 && pid !== not && /running|sleeping/.test(d?.status ?? "")
				);
			},
			{ timeout: 15_000, message: `a running signal-cli other than ${not}` },
		)
		.toBe(true);
	return pid;
}

async function requests(aviary: AviaryServer): Promise<Request[]> {
	const text = await readFile(
		path.join(fakeDir(aviary), "requests.jsonl"),
		"utf8",
	).catch(() => "");
	return text
		.split("\n")
		.filter(Boolean)
		.map((line) => JSON.parse(line) as Request);
}

let sent = 0;

/**
 * Sends a direct message on SHARED that only `agent` accepts, and waits for
 * its typing indicator, which signal-cli `pid` has to get: proof the agent
 * received it through that process.
 */
async function expectReceives(aviary: AviaryServer, agent: Agent, pid: number) {
	const from = SENDER[agent];
	const timestamp = Date.now() * 10 + (sent++ % 10);
	await mkdir(fakeDir(aviary), { recursive: true });
	await appendFile(
		path.join(fakeDir(aviary), "inbox.jsonl"),
		`${JSON.stringify({
			source: from,
			sourceNumber: from,
			sourceName: "Tester",
			timestamp,
			dataMessage: { timestamp, message: `hello ${agent} ${timestamp}` },
		})}\n`,
	);
	await expect
		.poll(
			async () =>
				(await requests(aviary)).some(
					(r) =>
						r.pid === pid &&
						r.method === "sendTyping" &&
						r.params?.recipient?.includes(from),
				),
			{ timeout: 15_000, message: `${agent} got the message from ${from}` },
		)
		.toBe(true);
}

const cards = (page: Page) => page.getByTestId("daemon-card");
const card = (page: Page, text: string) =>
	cards(page).filter({
		has: page.getByTestId("daemon-title").filter({ hasText: text }),
	});
const restartButton = (c: Locator) =>
	c.getByRole("button", { name: /^Restart/ });

async function openDaemons(page: Page, aviary: AviaryServer) {
	await runningPID(page, aviary);
	await page.goto(`${aviary.url}/system/daemons`);
	await expect(card(page, "Aviary Server")).toBeVisible();
	await expect(card(page, SHARED)).toBeVisible();
}

/** Refetches the list, and lets the page render what it got. */
async function refresh(page: Page) {
	const fetched = page.waitForResponse(
		(r) => new URL(r.url()).pathname === "/api/daemons",
	);
	await page.getByRole("button", { name: "Refresh", exact: true }).click();
	await fetched;
	await page.evaluate(
		() =>
			new Promise((resolve) =>
				requestAnimationFrame(() => requestAnimationFrame(resolve)),
			),
	);
}

test("lists the server, managed and external daemons, and both agents receive messages", async ({
	page,
	aviary,
}) => {
	await openDaemons(page, aviary);
	const pid = await runningPID(page, aviary);

	const server = card(page, "Aviary Server");
	await expect(restartButton(server)).toBeEnabled();

	const managed = card(page, SHARED);
	await expect(managed).toHaveCount(1);
	await expect(managed).toContainText("managed");
	await expect(managed).toContainText(String(pid));
	await expect(managed).toContainText(/(Running|Sleeping) ·/);
	await expect(restartButton(managed)).toBeEnabled();

	await expect(card(page, FAILING)).toBeVisible();

	const external = card(page, EXTERNAL);
	await expect(external).toContainText("Unreachable ·");
	await expect(external).not.toContainText("managed");
	await expect(restartButton(external)).toBeDisabled();

	await expectReceives(aviary, "bot", pid);
	await expectReceives(aviary, "beta", pid);
});

test("the shared daemon's Logs panel shows its output and stays open across refreshes", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#2750: the shared daemon's card is keyed by a random agent");
	await openDaemons(page, aviary);
	await card(page, SHARED).getByRole("button", { name: /Logs/ }).click();
	const output = page.getByText(/Started JSON-RPC server on 127\.0\.0\.1:/);
	await expect(output).toBeVisible();
	await expect(page.getByText(`Account ${SHARED} is ready`)).toBeVisible();

	for (let i = 0; i < 10; i += 1) {
		await refresh(page);
		expect(
			await output.isVisible(),
			`Logs still open after refresh ${i + 1}`,
		).toBe(true);
	}
});

test("the cards keep their order and titles across refreshes", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#2750: /api/daemons lists channels in map order");
	await openDaemons(page, aviary);
	const titles = page.getByTestId("daemon-title");
	await expect(titles).toHaveCount(4);
	const first = await titles.allTextContents();
	expect(first[0]).toBe("Aviary Server");

	for (let i = 0; i < 10; i += 1) {
		await refresh(page);
		expect(await titles.allTextContents(), `after refresh ${i + 1}`).toEqual(
			first,
		);
	}
});

test("a managed daemon that exits at launch ends in an error with its reason", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#2749: it shows Starting forever");
	await openDaemons(page, aviary);
	const failing = card(page, FAILING);
	await expect(failing).toContainText("Error ·", { timeout: 15_000 });
	await expect(failing).not.toContainText("Starting");
	await expect(failing).toContainText(/not registered|exit/i);
	const entry = (await daemons(page, aviary)).find((d) =>
		d.name.endsWith(FAILING),
	);
	expect(entry).toMatchObject({ status: "error", error: expect.any(String) });
});

test("restarting one agent's shared channel relaunches signal-cli for both agents", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#2748: restarting the launching channel kills the daemon");
	await openDaemons(page, aviary);
	let pid = await runningPID(page, aviary);

	// Only the subscriber that launched the daemon shows the bug, and which one
	// that is varies, so both get restarted: the card's agent from the page,
	// then the other one through the API.
	const managed = card(page, SHARED);
	const shown = (await managed.getByTestId("daemon-title").textContent())
		?.split(" ")[0]
		?.trim() as Agent;
	expect(Object.keys(SENDER)).toContain(shown);
	const other: Agent = shown === "bot" ? "beta" : "bot";

	await restartButton(managed).click();
	pid = await runningPID(page, aviary, pid);
	await expect(card(page, SHARED)).toContainText(String(pid));
	await expectReceives(aviary, other, pid);
	await expectReceives(aviary, shown, pid);

	const res = await page.request.post(`${aviary.url}/api/daemons/restart`, {
		headers: { Authorization: `Bearer ${aviary.token}` },
		data: { key: `${other}/signal/${SHARED}` },
	});
	expect(res.status()).toBe(202);
	pid = await runningPID(page, aviary, pid);
	await expectReceives(aviary, shown, pid);
	await expectReceives(aviary, other, pid);
});

test("Restart on the Aviary Server card confirms or uses the safe restart", async ({
	page,
	aviary,
}) => {
	test.fail(true, "#2751: it hard-restarts the server at once");
	const hard: string[] = [];
	const safe: string[] = [];
	page.on("request", (r) => {
		const body = r.postData() ?? "";
		const url = new URL(r.url());
		if (url.pathname === "/api/daemons/restart" && body.includes('"aviary"'))
			hard.push(body);
		if (url.pathname.startsWith("/mcp") && body.includes("server_restart"))
			safe.push(body);
	});
	await openDaemons(page, aviary);

	await restartButton(card(page, "Aviary Server")).click();
	const confirm = page.getByRole("alertdialog").or(page.getByRole("dialog"));
	await expect
		.poll(async () => (await confirm.isVisible()) || safe.length > 0, {
			timeout: 5_000,
			message: "a confirmation or the safe restart",
		})
		.toBe(true);
	expect(hard).toEqual([]);
});

test("the daemon APIs reject unknown and external keys", async ({
	page,
	aviary,
}) => {
	await runningPID(page, aviary);
	const headers = { Authorization: `Bearer ${aviary.token}` };

	const logs = await page.request.get(
		`${aviary.url}/api/daemons/logs?key=${encodeURIComponent("bot/signal/+15559999999")}`,
		{ headers },
	);
	expect(logs.status()).toBe(404);

	for (const key of ["nobody/signal/+15559999999", `bot/signal/${EXTERNAL}`]) {
		const res = await page.request.post(`${aviary.url}/api/daemons/restart`, {
			headers,
			data: { key },
		});
		expect(res.status(), key).toBe(400);
	}
});
