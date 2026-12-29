import { type ChildProcess, execFile, spawn } from "node:child_process";
import { existsSync } from "node:fs";
import { mkdir, mkdtemp, readFile, rm, writeFile } from "node:fs/promises";
import { createServer } from "node:net";
import { tmpdir } from "node:os";
import path from "node:path";
import {
	test as base,
	expect,
	type Locator,
	type Page,
	type Route,
} from "@playwright/test";

// A real `aviary serve` with its own config home, for specs that check what
// the app does to files on disk. Everything else mocks the server (mockMCP).
//
// Specs talk to the server through the helpers here rather than their own
// copies: api and apiJSON for REST calls, authHeaders for page.request,
// readAviaryYaml for the config on disk (helpers/config.ts reads it as the
// server loads it), enter for a Settings field, saveSucceeds and saveRefused
// for a Settings page's Save Changes, and helpers/mcpClient.ts for MCP.

/** The binary CI builds before the specs, with the web UI embedded. */
const BINARY = path.resolve("aviary");

/** An isolated server with one agent, bot, unless aviaryNoAgents is set. */
export interface AviaryServer {
	url: string;
	token: string;
	/** The server's HOME, a temp dir. */
	home: string;
	/** The config dir, holding aviary.yaml. */
	dataDir: string;
	/** bot's data directory, whose files the Files page edits. */
	agentDir: string;
	/** Everything the server printed so far. */
	output: () => string;
	/**
	 * Runs an aviary CLI command against this server's config; resolves with
	 * its output, or rejects with an error whose message includes it.
	 */
	cli: (...args: string[]) => Promise<string>;
}

/** The headers that authenticate a request to the server, for page.request. */
export function authHeaders(aviary: AviaryServer): Record<string, string> {
	return { Authorization: `Bearer ${aviary.token}` };
}

/** A REST response's status and raw body. */
export interface APIResponse {
	status: number;
	text: string;
}

/**
 * Calls the server's REST API with its token. A body other than undefined is
 * sent as JSON.
 */
export async function api(
	aviary: AviaryServer,
	method: string,
	pathname: string,
	body?: unknown,
): Promise<APIResponse> {
	const res = await fetch(`${aviary.url}${pathname}`, {
		method,
		headers: { ...authHeaders(aviary), "Content-Type": "application/json" },
		body: body === undefined ? undefined : JSON.stringify(body),
	});
	return { status: res.status, text: await res.text() };
}

/** Calls the server's REST API like api, expecting a 2xx; returns the parsed JSON. */
export async function apiJSON<T = unknown>(
	aviary: AviaryServer,
	method: string,
	pathname: string,
	body?: unknown,
): Promise<T> {
	const res = await api(aviary, method, pathname, body);
	if (res.status < 200 || res.status >= 300)
		throw new Error(`${method} ${pathname}: ${res.status} ${res.text}`);
	return JSON.parse(res.text) as T;
}

/** The server's aviary.yaml as it is on disk. */
export function readAviaryYaml(aviary: AviaryServer): Promise<string> {
	return readFile(path.join(aviary.dataDir, "aviary.yaml"), "utf8");
}

/** Types value into a Settings field and commits it with Tab. */
export async function enter(field: Locator, value: string) {
	await field.fill(value);
	await field.press("Tab");
}

/**
 * A scalar key's raw text inside a top-level aviary.yaml section, or
 * undefined. For checks on the file itself, such as a key a save removed;
 * helpers/config.ts reads values as the server loads them.
 */
export function yamlValue(
	yaml: string,
	section: string,
	key: string,
): string | undefined {
	const block = new RegExp(`^${section}:\\n((?:[ \\t]+.*\\n?)*)`, "m").exec(
		yaml,
	)?.[1];
	return new RegExp(`^[ \\t]+${key}:[ \\t]*(.*)$`, "m")
		.exec(block ?? "")?.[1]
		.trim();
}

const isConfigSave = (body: string) => body.includes('"config_save"');

const savedNotice = (page: Page, text: string | RegExp = "Settings saved") =>
	page.getByText(text, { exact: true });
const refusedNotice = (page: Page) => page.getByText(/^Settings not saved\./);

/**
 * Clicks a Settings page's Save Changes and expects the server to save the
 * config, and the page to confirm it with notice.
 */
export async function saveSucceeds(
	page: Page,
	notice: string | RegExp = "Settings saved",
) {
	// The response body, read through a route: the browser may discard it
	// before waitForResponse could read it.
	let saved: (r: { status: number; body: string }) => void = () => {};
	const result = new Promise<{ status: number; body: string }>((resolve) => {
		saved = resolve;
	});
	const handler = async (route: Route) => {
		if (!isConfigSave(route.request().postData() ?? ""))
			return route.fallback();
		const res = await route.fetch();
		saved({ status: res.status(), body: await res.text() });
		await route.fulfill({ response: res });
	};
	await page.route("**/mcp", handler);
	try {
		await page.getByRole("button", { name: "Save Changes" }).click();
		const res = await result;
		expect(res.status).toBe(200);
		expect(res.body).toContain("config saved");
	} finally {
		await page.unroute("**/mcp", handler);
	}
	await expect(savedNotice(page, notice)).toBeVisible();
	await expect(refusedNotice(page)).toHaveCount(0);
}

/**
 * Clicks a Settings page's Save Changes and expects it refused before
 * reaching the server, leaving aviary.yaml unchanged.
 */
export async function saveRefused(page: Page, aviary: AviaryServer) {
	const before = await readAviaryYaml(aviary);
	const sent: string[] = [];
	page.on("request", (req) => {
		if (isConfigSave(req.postData() ?? "")) sent.push(req.url());
	});
	await page.getByRole("button", { name: "Save Changes" }).click();
	await expect(refusedNotice(page)).toBeVisible();
	expect(sent).toEqual([]);
	expect(await readAviaryYaml(aviary)).toBe(before);
}

/**
 * Clicks a Settings page's Save Changes for a change that may be either
 * saved or refused, by the page or by config_save, and returns which.
 */
export async function saveSettles(page: Page): Promise<"saved" | "refused"> {
	const never = () => new Promise<never>(() => {});
	const outcome = Promise.race([
		page
			.waitForResponse(
				(res) =>
					res.url().endsWith("/mcp") &&
					isConfigSave(res.request().postData() ?? ""),
			)
			.then(async (res) =>
				res.ok() && (await res.text()).includes("config saved")
					? ("saved" as const)
					: ("refused" as const),
			)
			.catch(never),
		refusedNotice(page)
			.waitFor()
			.then(() => "refused" as const)
			.catch(never),
	]);
	await page.getByRole("button", { name: "Save Changes" }).click();
	const result = await outcome;
	if (result === "saved") await expect(savedNotice(page)).toBeVisible();
	return result;
}

/** Options a spec sets with test.use. */
export interface AviaryServerOptions {
	/** YAML appended to the server's aviary.yaml. */
	aviaryYaml: string;
	/** Directories put ahead of PATH, for fake binaries such as signal-cli. */
	aviaryPath: string[];
	/**
	 * Gives the server only aviaryPath, node and the system directories on
	 * PATH, so CLIs installed on the machine stay out of what it probes.
	 */
	aviaryPathOnly: boolean;
	/**
	 * Leaves bot out of aviary.yaml, so the server starts like a fresh
	 * install with no agents configured.
	 */
	aviaryNoAgents: boolean;
}

/** The directories an aviaryPathOnly server keeps on PATH after aviaryPath. */
const SYSTEM_PATH = [path.dirname(process.execPath), "/usr/bin", "/bin"];

/**
 * Listens on port on 127.0.0.1, port 0 for any free one, and closes again.
 * Resolves to the port it listened on, or null when port is taken.
 */
export function probePort(port = 0): Promise<number | null> {
	return new Promise((resolve) => {
		const probe = createServer();
		probe.once("error", () => resolve(null));
		probe.listen(port, "127.0.0.1", () => {
			const address = probe.address();
			const bound =
				typeof address === "object" && address ? address.port : null;
			probe.close(() => resolve(bound));
		});
	});
}

/** A local port nothing listens on, from the OS, for a server to take. */
export async function unusedPort(): Promise<number> {
	const port = await probePort();
	if (port === null) throw new Error("no free local port");
	return port;
}

/**
 * A free port for a worker's server. It is below the range the OS hands to
 * outgoing connections, and each worker has its own block, so nothing is
 * likely to take it before the server listens.
 */
async function freePort(worker: number): Promise<number> {
	const block = 20_000 + (worker % 100) * 100;
	const start = Math.floor(Math.random() * 100);
	for (let i = 0; i < 100; i += 1) {
		const port = block + ((start + i) % 100);
		if ((await probePort(port)) !== null) return port;
	}
	throw new Error(`no free port from ${block} to ${block + 99}`);
}

/** This process's environment without anything that names the real config. */
function isolatedEnv(
	home: string,
	extraPath: string[],
	pathOnly: boolean,
): NodeJS.ProcessEnv {
	const env = Object.fromEntries(
		Object.entries(process.env).filter(([key]) => !key.startsWith("AVIARY_")),
	);
	const PATH = [
		...extraPath,
		...(pathOnly ? SYSTEM_PATH : [env.PATH ?? ""]),
	].join(path.delimiter);
	return {
		...env,
		PATH,
		HOME: home,
		XDG_CONFIG_HOME: path.join(home, "config"),
	};
}

async function waitUntilReady(
	server: ChildProcess,
	url: string,
	output: () => string,
) {
	const deadline = Date.now() + 20_000;
	while (Date.now() < deadline) {
		if (server.exitCode !== null || server.signalCode !== null)
			throw new Error(`aviary serve exited early:\n${output()}`);
		const ok = await fetch(`${url}/api/health`).then(
			(res) => res.ok,
			() => false,
		);
		if (ok) return;
		await new Promise((resolve) => setTimeout(resolve, 100));
	}
	throw new Error(`aviary serve did not start:\n${output()}`);
}

async function stop(server: ChildProcess) {
	if (server.exitCode !== null || server.signalCode !== null) return;
	const exited = new Promise((resolve) => server.once("exit", resolve));
	server.kill("SIGKILL");
	await exited;
}

/** `test` with a running server, and the page signed in to it. */
export const test = base.extend<{ aviary: AviaryServer } & AviaryServerOptions>(
	{
		aviaryYaml: ["", { option: true }],
		aviaryPath: [[], { option: true }],
		aviaryPathOnly: [false, { option: true }],
		aviaryNoAgents: [false, { option: true }],
		aviary: [
			async (
				{ page, aviaryYaml, aviaryPath, aviaryPathOnly, aviaryNoAgents },
				use,
				testInfo,
			) => {
				base.skip(
					!process.env.CI && !existsSync(BINARY),
					"needs ./aviary: pnpm build:web && node scripts/build-go.mjs --output aviary",
				);
				const home = await mkdtemp(path.join(tmpdir(), "aviary-e2e-"));
				const dataDir = path.join(home, "config", "aviary");
				const agentDir = path.join(dataDir, "agents", "bot");
				const port = await freePort(testInfo.parallelIndex);
				const url = `http://localhost:${port}`;
				await mkdir(agentDir, { recursive: true });
				await writeFile(
					path.join(dataDir, "aviary.yaml"),
					`server:
  port: ${port}
  no_tls: true
  auto_update: false
${aviaryNoAgents ? "" : "agents:\n  - name: bot\n    model: vllm/test\n"}${aviaryYaml}`,
				);
				// Marks the first launch done, or the server installs coding skills.
				await writeFile(path.join(dataDir, ".coding-skills-installed"), "");

				let output = "";
				const env = isolatedEnv(home, aviaryPath, aviaryPathOnly);
				const server = spawn(BINARY, ["serve"], {
					env,
					stdio: ["ignore", "pipe", "pipe"],
				});
				const collect = (chunk: Buffer) => {
					output += chunk.toString();
				};
				server.stdout.on("data", collect);
				server.stderr.on("data", collect);
				// A failed spawn never sets an exit code, so it is reported by the
				// readiness timeout.
				server.on("error", (err) => {
					output += String(err);
				});
				try {
					await waitUntilReady(server, url, () => output);
					const token = (
						await readFile(path.join(dataDir, "token"), "utf8")
					).trim();
					await page.addInitScript(
						(value) => localStorage.setItem("aviary_token", value),
						token,
					);
					await use({
						url,
						token,
						home,
						dataDir,
						agentDir,
						output: () => output,
						cli: (...args) =>
							new Promise((resolve, reject) =>
								execFile(BINARY, args, { env }, (err, stdout, stderr) =>
									err
										? reject(
												new Error(
													`aviary ${args.join(" ")}: ${err.message}\n${stdout}${stderr}`,
												),
											)
										: resolve(stdout + stderr),
								),
							),
					});
				} finally {
					if (server.pid) await stop(server);
					await rm(home, { recursive: true, force: true, maxRetries: 5 });
				}
			},
			{ timeout: 60_000 },
		],
	},
);
