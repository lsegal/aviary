import { createServer, type IncomingMessage, type Server } from "node:http";
import type { AddressInfo } from "node:net";

// A stand-in model for real-server specs: a local OpenAI-compatible endpoint
// that streams a reply naming the prompt it answers, so a spec can tell runs
// apart by their logs. Point a provider's base_uri at it, such as
// `models.providers.vllm.base_uri` for the fixture's vllm/test agent.

/** A prompt containing this waits before its reply, so runs overlap. */
export const SLOW_MARKER = "[slow]";

/** A prompt containing this gets an error, so its run fails. */
export const FAIL_MARKER = "[fail]";

/** The reply the stand-in streams for prompt. */
export const replyTo = (prompt: string) => `reply to ${prompt}`;

export interface StandInModel {
	/** The endpoint's base URI, for a provider's base_uri. */
	url: string;
	/**
	 * Lets every reply waiting on SLOW_MARKER finish, and stops holding later
	 * ones, so a request that arrives after the call is not held either.
	 */
	release: () => void;
	close: () => Promise<void>;
}

interface ChatMessage {
	role: string;
	content?: string | { type: string; text?: string }[] | null;
}

const text = (m: ChatMessage) =>
	typeof m.content === "string"
		? m.content
		: (m.content ?? []).map((part) => part.text ?? "").join("");

async function readBody(req: IncomingMessage): Promise<string> {
	let body = "";
	for await (const chunk of req) body += chunk;
	return body;
}

/**
 * Starts the stand-in. A prompt with SLOW_MARKER is held until release is
 * called, or slowMs passes, whichever comes first. /v1/models lists models,
 * and so does Ollama's native /api/tags, so it can stand in for Ollama too.
 */
export async function startStandInModel(
	slowMs = 60_000,
	models: string[] = ["test"],
): Promise<StandInModel> {
	let releaseAll: () => void = () => {};
	const released = new Promise<void>((resolve) => {
		releaseAll = resolve;
	});
	const server: Server = createServer(async (req, res) => {
		const url = req.url ?? "";
		if (req.method === "GET" && url.startsWith("/v1/models")) {
			res.setHeader("Content-Type", "application/json");
			res.end(
				JSON.stringify({
					object: "list",
					data: models.map((id) => ({ id, object: "model" })),
				}),
			);
			return;
		}
		if (req.method === "GET" && url.startsWith("/api/tags")) {
			res.setHeader("Content-Type", "application/json");
			res.end(JSON.stringify({ models: models.map((name) => ({ name })) }));
			return;
		}
		if (req.method !== "POST" || !url.startsWith("/v1/chat/completions")) {
			res.statusCode = 404;
			res.end();
			return;
		}
		const { messages = [] } = JSON.parse(await readBody(req)) as {
			messages?: ChatMessage[];
		};
		const prompt = text(
			[...messages].reverse().find((m) => m.role === "user") ?? {
				role: "user",
			},
		).trim();
		if (prompt.includes(FAIL_MARKER)) {
			res.statusCode = 400;
			res.setHeader("Content-Type", "application/json");
			res.end(
				JSON.stringify({
					error: { message: "stand-in model refused", type: "invalid_request" },
				}),
			);
			return;
		}
		if (prompt.includes(SLOW_MARKER))
			await Promise.race([
				released,
				new Promise((resolve) => setTimeout(resolve, slowMs)),
			]);
		res.setHeader("Content-Type", "text/event-stream");
		const send = (data: unknown) =>
			res.write(`data: ${JSON.stringify(data)}\n\n`);
		const base = { id: "chatcmpl-e2e", object: "chat.completion.chunk" };
		send({
			...base,
			choices: [
				{ index: 0, delta: { role: "assistant", content: replyTo(prompt) } },
			],
		});
		send({
			...base,
			choices: [{ index: 0, delta: {}, finish_reason: "stop" }],
		});
		send({
			...base,
			choices: [],
			usage: { prompt_tokens: 10, completion_tokens: 5, total_tokens: 15 },
		});
		res.end("data: [DONE]\n\n");
	});
	await new Promise<void>((resolve) =>
		server.listen(0, "127.0.0.1", () => resolve()),
	);
	const { port } = server.address() as AddressInfo;
	return {
		url: `http://127.0.0.1:${port}`,
		release: () => releaseAll(),
		close: () =>
			new Promise<void>((resolve) => {
				releaseAll();
				server.closeAllConnections();
				server.close(() => resolve());
			}),
	};
}
