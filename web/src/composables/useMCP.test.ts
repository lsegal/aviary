import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const mocks = vi.hoisted(() => ({
	getToken: vi.fn<() => string | null>(),
	logout: vi.fn(),
	push: vi.fn(),
	currentRoute: { value: { fullPath: "/system/logs?x=1" } },
}));

vi.mock("../stores/auth", () => ({
	useAuthStore: () => ({ getToken: mocks.getToken, logout: mocks.logout }),
}));

vi.mock("vue-router", () => ({
	useRouter: () => ({ push: mocks.push, currentRoute: mocks.currentRoute }),
}));

type UseMCP = typeof import("./useMCP").useMCP;

interface SentRequest {
	headers: Record<string, string>;
	body: {
		id?: number;
		method: string;
		params?: Record<string, unknown>;
	};
}

const fetchMock =
	vi.fn<(url: string, init: RequestInit) => Promise<Response>>();
let requests: SentRequest[] = [];
let useMCP: UseMCP;

function json(body: unknown, init: ResponseInit = {}): Response {
	return new Response(JSON.stringify(body), {
		status: 200,
		...init,
		headers: { "Content-Type": "application/json", ...init.headers },
	});
}

function status(code: number, statusText = ""): Response {
	return new Response(null, { status: code, statusText });
}

function sse(chunks: string[], init: ResponseInit = {}): Response {
	const encoder = new TextEncoder();
	const stream = new ReadableStream<Uint8Array>({
		start(controller) {
			for (const chunk of chunks) controller.enqueue(encoder.encode(chunk));
			controller.close();
		},
	});
	return new Response(stream, {
		status: 200,
		...init,
		headers: { "Content-Type": "text/event-stream", ...init.headers },
	});
}

function initOk(sessionId = "sess-1"): Response {
	return json(
		{ jsonrpc: "2.0", id: 1, result: {} },
		{ headers: { "Mcp-Session-Id": sessionId } },
	);
}

function notifyOk(): Response {
	return new Response("", { status: 202 });
}

function toolText(id: number, text: string, extra: object = {}): Response {
	return json({
		jsonrpc: "2.0",
		id,
		result: { content: [{ type: "text", text }], ...extra },
	});
}

/** Queue responses in order; each fetch call consumes the next one. */
function respond(...responses: Array<Response | Error>) {
	for (const r of responses) {
		fetchMock.mockImplementationOnce(async () => {
			if (r instanceof Error) throw r;
			return r;
		});
	}
}

beforeEach(async () => {
	vi.resetModules();
	mocks.getToken.mockReset().mockReturnValue(null);
	mocks.logout.mockReset();
	mocks.push.mockReset();
	requests = [];
	fetchMock.mockReset();
	fetchMock.mockImplementation(async () => {
		throw new Error("unexpected fetch");
	});
	vi.stubGlobal(
		"fetch",
		async (url: string, init: RequestInit): Promise<Response> => {
			requests.push({
				headers: init.headers as Record<string, string>,
				body: JSON.parse(init.body as string),
			});
			return fetchMock(url, init);
		},
	);
	({ useMCP } = await import("./useMCP"));
});

afterEach(() => {
	vi.useRealTimers();
	vi.unstubAllGlobals();
});

describe("useMCP callTool", () => {
	it("initializes a session once and reuses it for later calls", async () => {
		mocks.getToken.mockReturnValue("tok");
		respond(initOk(), notifyOk(), toolText(2, "hello"), toolText(3, "again"));
		const { callTool } = useMCP();

		await expect(callTool("agent_list", { a: 1 })).resolves.toBe("hello");
		await expect(useMCP().callTool("agent_list")).resolves.toBe("again");

		expect(requests.map((r) => r.body.method)).toEqual([
			"initialize",
			"notifications/initialized",
			"tools/call",
			"tools/call",
		]);
		expect(requests[0].headers.Authorization).toBe("Bearer tok");
		expect(requests[0].headers["Mcp-Session-Id"]).toBeUndefined();
		expect(requests[2].headers["Mcp-Session-Id"]).toBe("sess-1");
		expect(requests[2].body).toMatchObject({
			id: 2,
			params: { name: "agent_list", arguments: { a: 1 } },
		});
		expect(requests[3].body).toMatchObject({
			id: 3,
			params: { arguments: {} },
		});
	});

	it("omits auth and session headers when there is no token or session id", async () => {
		respond(
			json({ jsonrpc: "2.0", id: 1, result: {} }),
			notifyOk(),
			toolText(2, "ok"),
		);
		await useMCP().callTool("x");
		expect(requests[2].headers.Authorization).toBeUndefined();
		expect(requests[2].headers["Mcp-Session-Id"]).toBeUndefined();
	});

	it("sends the agent id header when given", async () => {
		respond(initOk(), notifyOk(), toolText(2, "ok"));
		await useMCP().callTool("x", {}, { agentId: "agent-7" });
		expect(requests[2].headers["X-Aviary-Agent-ID"]).toBe("agent-7");
	});

	it("joins only text content and tolerates missing text and content", async () => {
		respond(
			initOk(),
			notifyOk(),
			json({
				jsonrpc: "2.0",
				id: 2,
				result: {
					content: [
						{ type: "text", text: "a" },
						{ type: "image" },
						{ type: "text" },
						{ type: "text", text: "b" },
					],
				},
			}),
			json({ jsonrpc: "2.0", id: 3, result: {} }),
		);
		const { callTool } = useMCP();
		await expect(callTool("x")).resolves.toBe("ab");
		await expect(callTool("y")).resolves.toBe("");
	});

	it("throws the JSON-RPC error message", async () => {
		respond(
			initOk(),
			notifyOk(),
			json({ jsonrpc: "2.0", id: 2, error: { message: "bad args" } }),
		);
		await expect(useMCP().callTool("x")).rejects.toThrow("bad args");
	});

	it("throws the tool's text, or a default, when the result is an error", async () => {
		respond(
			initOk(),
			notifyOk(),
			toolText(2, "boom", { isError: true }),
			json({ jsonrpc: "2.0", id: 3, result: { isError: true } }),
		);
		const { callTool } = useMCP();
		await expect(callTool("x")).rejects.toThrow("boom");
		await expect(callTool("y")).rejects.toThrow("tool call failed");
	});

	it("throws a non-retryable HTTP error from tools/call", async () => {
		respond(initOk(), notifyOk(), status(400, "Bad Request"));
		await expect(useMCP().callTool("x")).rejects.toThrow(
			"MCP error: 400 Bad Request",
		);
	});

	it("logs out and redirects to login on 401, remembering the page", async () => {
		respond(status(401));
		await expect(useMCP().callTool("x")).rejects.toThrow("Unauthorized");
		expect(mocks.logout).toHaveBeenCalledOnce();
		// #3473: signing in again returns to the page the user was on.
		expect(mocks.push).toHaveBeenCalledWith({
			path: "/login",
			query: { redirect: "/system/logs?x=1" },
		});
	});

	it("re-initializes once when the session expires (404)", async () => {
		respond(
			initOk("old"),
			notifyOk(),
			status(404, "Not Found"),
			initOk("new"),
			notifyOk(),
			toolText(2, "recovered"),
		);
		await expect(useMCP().callTool("x")).resolves.toBe("recovered");
		expect(requests.map((r) => r.body.method)).toEqual([
			"initialize",
			"notifications/initialized",
			"tools/call",
			"initialize",
			"notifications/initialized",
			"tools/call",
		]);
		expect(requests[2].headers["Mcp-Session-Id"]).toBe("old");
		expect(requests[5].headers["Mcp-Session-Id"]).toBe("new");
		// Request ids restart after the session reset.
		expect(requests[2].body.id).toBe(2);
		expect(requests[5].body.id).toBe(2);
	});

	it("does not retry a second 404 in the same call", async () => {
		respond(
			initOk(),
			notifyOk(),
			status(404, "Not Found"),
			initOk(),
			notifyOk(),
			status(404, "Not Found"),
		);
		await expect(useMCP().callTool("x")).rejects.toThrow(
			"MCP error: 404 Not Found",
		);
	});

	it("retries transient 5xx and network errors with backoff", async () => {
		vi.useFakeTimers({ toFake: ["setTimeout"] });
		respond(
			initOk(),
			notifyOk(),
			status(503, "Unavailable"),
			new TypeError("Failed to fetch"),
			toolText(4, "finally"),
		);
		const promise = useMCP().callTool("x");
		await vi.advanceTimersByTimeAsync(250);
		await vi.advanceTimersByTimeAsync(750);
		await expect(promise).resolves.toBe("finally");
		expect(requests.filter((r) => r.body.method === "tools/call")).toHaveLength(
			3,
		);
	});

	it("gives up after the last transient retry", async () => {
		vi.useFakeTimers({ toFake: ["setTimeout"] });
		respond(
			initOk(),
			notifyOk(),
			...Array.from({ length: 5 }, () => status(502, "Bad Gateway")),
		);
		const promise = useMCP().callTool("x");
		const assertion = expect(promise).rejects.toThrow(
			"MCP error: 502 Bad Gateway",
		);
		await vi.advanceTimersByTimeAsync(250 + 750 + 1_500 + 3_000);
		await assertion;
		expect(requests.filter((r) => r.body.method === "tools/call")).toHaveLength(
			5,
		);
	});

	it("streams progress notifications from an SSE response", async () => {
		vi.stubGlobal("crypto", { randomUUID: () => "uuid-1" });
		respond(
			initOk(),
			notifyOk(),
			sse([
				'data: {"jsonrpc":"2.0","method":"notifications/progress","params":{"message":"step 1"}}\n\n',
				'data: {"jsonrpc":"2.0","method":"notifications/progress","params":{"message":""}}\n\n',
				'data: {"jsonrpc":"2.0","method":"notifications/other","params":{"message":"no"}}\n\n',
				"data: not json\n\n",
				"event: ping\ndata:\n\n",
				'data: {"jsonrpc":"2.0","method":"notifications/progress",',
				'"params":{"message":"step 2"}}\r\n\r\n',
				'data: {"jsonrpc":"2.0","id":99,"result":{"content":[{"type":"text","text":"other"}]}}\n\n',
				'data: {"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"done"}]}}\n\n',
			]),
		);
		const progress: string[] = [];
		await expect(
			useMCP().callTool("x", {}, { onProgress: (m) => progress.push(m) }),
		).resolves.toBe("done");
		expect(progress).toEqual(["step 1", "step 2"]);
		expect(requests[2].body.params).toMatchObject({
			_meta: { progressToken: "uuid-1" },
		});
	});

	it("joins multi-line SSE data and handles a trailing event without a blank line", async () => {
		respond(
			initOk(),
			notifyOk(),
			sse([
				'data: {"jsonrpc":"2.0","id":2,\ndata: "result":{"content":[{"type":"text","text":"tail"}]}}',
			]),
		);
		await expect(useMCP().callTool("x")).resolves.toBe("tail");
	});

	it("falls back to the last terminal SSE message when no id matches", async () => {
		respond(
			initOk(),
			notifyOk(),
			sse([
				'data: {"jsonrpc":"2.0","id":42,"result":{"content":[{"type":"text","text":"fallback"}]}}\n\n',
			]),
		);
		await expect(useMCP().callTool("x")).resolves.toBe("fallback");
	});

	it("throws when an SSE response carries no terminal message", async () => {
		respond(
			initOk(),
			notifyOk(),
			sse([
				'data: {"jsonrpc":"2.0","method":"notifications/progress","params":{}}\n\n',
			]),
		);
		await expect(useMCP().callTool("x")).rejects.toThrow(
			"No data in SSE response",
		);
	});

	it("throws when an SSE response has no body", async () => {
		respond(
			initOk(),
			notifyOk(),
			new Response(null, {
				status: 200,
				headers: { "Content-Type": "text/event-stream" },
			}),
		);
		await expect(useMCP().callTool("x")).rejects.toThrow("No response body");
	});

	it("uses a fallback progress token without crypto.randomUUID", async () => {
		vi.stubGlobal("crypto", {});
		respond(initOk(), notifyOk(), toolText(2, "ok"));
		await useMCP().callTool("x", {}, { onProgress: () => {} });
		const meta = requests[2].body.params?._meta as { progressToken: string };
		expect(meta.progressToken).toMatch(/^2-[a-z0-9]+$/);
	});
});

describe("useMCP initialization", () => {
	it("reads an SSE initialize response", async () => {
		respond(
			sse(['data: {"jsonrpc":"2.0","id":1,"result":{}}\n\n'], {
				headers: { "Mcp-Session-Id": "sse-sess" },
			}),
			notifyOk(),
			toolText(2, "ok"),
		);
		await expect(useMCP().callTool("x")).resolves.toBe("ok");
		expect(requests[2].headers["Mcp-Session-Id"]).toBe("sse-sess");
	});

	it("shares one initialization between concurrent calls", async () => {
		respond(initOk(), notifyOk(), toolText(2, "a"), toolText(3, "b"));
		const { callTool } = useMCP();
		await expect(Promise.all([callTool("x"), callTool("y")])).resolves.toEqual([
			"a",
			"b",
		]);
		expect(requests.filter((r) => r.body.method === "initialize")).toHaveLength(
			1,
		);
	});

	it("surfaces a failed initialize and retries it on the next call", async () => {
		respond(
			status(400, "Bad Request"),
			initOk(),
			notifyOk(),
			toolText(2, "ok"),
		);
		const { callTool } = useMCP();
		await expect(callTool("x")).rejects.toThrow(
			"MCP init failed: 400 Bad Request",
		);
		await expect(callTool("x")).resolves.toBe("ok");
	});

	it("surfaces a failed initialized notification and clears the session", async () => {
		respond(
			initOk("first"),
			status(400, "Bad Request"),
			json({ jsonrpc: "2.0", id: 1, result: {} }),
			notifyOk(),
			toolText(2, "ok"),
		);
		const { callTool } = useMCP();
		await expect(callTool("x")).rejects.toThrow(
			"MCP initialized notification failed: 400 Bad Request",
		);
		await expect(callTool("x")).resolves.toBe("ok");
		expect(requests[2].headers["Mcp-Session-Id"]).toBeUndefined();
	});

	it("ignores a failure draining the initialized notification body", async () => {
		const notify = notifyOk();
		vi.spyOn(notify, "text").mockRejectedValue(new Error("aborted"));
		respond(initOk(), notify, toolText(2, "ok"));
		await expect(useMCP().callTool("x")).resolves.toBe("ok");
	});

	it("parses a response without a Content-Type header as JSON", async () => {
		const noType = new Response(
			JSON.stringify({
				jsonrpc: "2.0",
				id: 2,
				result: { content: [{ type: "text", text: "plain" }] },
			}),
		);
		noType.headers.delete("Content-Type");
		respond(initOk(), notifyOk(), noType);
		await expect(useMCP().callTool("x")).resolves.toBe("plain");
	});
});

describe("useMCP listTools", () => {
	it("returns the tools from tools/list", async () => {
		const tools = [{ name: "agent_list", description: "List agents" }];
		respond(
			initOk(),
			notifyOk(),
			json({ jsonrpc: "2.0", id: 2, result: { tools } }),
		);
		await expect(useMCP().listTools()).resolves.toEqual(tools);
		expect(requests[2].body).toMatchObject({ id: 2, method: "tools/list" });
	});

	it("returns an empty list when the result has no tools", async () => {
		respond(initOk(), notifyOk(), json({ jsonrpc: "2.0", id: 2, result: {} }));
		await expect(useMCP().listTools()).resolves.toEqual([]);
	});

	it("throws HTTP and JSON-RPC errors", async () => {
		respond(
			initOk(),
			notifyOk(),
			status(403, "Forbidden"),
			json({ jsonrpc: "2.0", id: 3, error: { message: "nope" } }),
		);
		const { listTools } = useMCP();
		await expect(listTools()).rejects.toThrow("MCP error: 403 Forbidden");
		await expect(listTools()).rejects.toThrow("nope");
	});
});
