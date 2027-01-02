import { type AviaryServer, authHeaders } from "./aviaryServer";

// A minimal MCP client for specs that check what a real server's tools
// return, outside the page.

interface Message {
	id?: number;
	result?: {
		content?: { type: string; text?: string }[];
		isError?: boolean;
		tools?: { name: string }[];
	};
	error?: { message: string };
}

/** The JSON-RPC message answering id, from a JSON or SSE response. */
async function answer(res: Response, id: number): Promise<Message> {
	const body = await res.text();
	if (!(res.headers.get("Content-Type") ?? "").includes("text/event-stream"))
		return JSON.parse(body) as Message;
	for (const event of body.split(/\r?\n\r?\n/)) {
		const data = event
			.split(/\r?\n/)
			.filter((line) => line.startsWith("data:"))
			.map((line) => line.slice(5).trimStart())
			.join("\n");
		if (!data) continue;
		const msg = JSON.parse(data) as Message;
		if (msg.id === id) return msg;
	}
	throw new Error(`no answer to request ${id}: ${body}`);
}

export class MCPClient {
	private session = "";
	private nextId = 1;

	constructor(private readonly aviary: AviaryServer) {}

	private async post(message: object): Promise<Response> {
		const res = await fetch(`${this.aviary.url}/mcp`, {
			method: "POST",
			headers: {
				...authHeaders(this.aviary),
				Accept: "application/json, text/event-stream",
				"Content-Type": "application/json",
				...(this.session ? { "Mcp-Session-Id": this.session } : {}),
			},
			body: JSON.stringify(message),
		});
		if (!res.ok) throw new Error(`MCP ${res.status}: ${await res.text()}`);
		return res;
	}

	private async request(method: string, params: object): Promise<Message> {
		if (!this.session) await this.initialize();
		const id = this.nextId++;
		const msg = await answer(
			await this.post({ jsonrpc: "2.0", id, method, params }),
			id,
		);
		if (msg.error) throw new Error(msg.error.message);
		return msg;
	}

	private async initialize() {
		const id = this.nextId++;
		const res = await this.post({
			jsonrpc: "2.0",
			id,
			method: "initialize",
			params: {
				protocolVersion: "2024-11-05",
				capabilities: {},
				clientInfo: { name: "aviary-e2e", version: "0" },
			},
		});
		this.session = res.headers.get("Mcp-Session-Id") ?? "";
		await answer(res, id);
		await (
			await this.post({ jsonrpc: "2.0", method: "notifications/initialized" })
		).text();
	}

	/** The text a tool returns; throws when the call fails. */
	async callTool(name: string, args: object = {}): Promise<string> {
		const { result } = await this.request("tools/call", {
			name,
			arguments: args,
		});
		const text = (result?.content ?? [])
			.filter((c) => c.type === "text")
			.map((c) => c.text ?? "")
			.join("");
		if (result?.isError) throw new Error(text || `${name} failed`);
		return text;
	}

	/** What a tool returns, parsed as JSON; null for an empty result. */
	async callJSON<T>(name: string, args: object = {}): Promise<T> {
		return JSON.parse((await this.callTool(name, args)) || "null") as T;
	}

	/** The names of the tools the server lists now. */
	async toolNames(): Promise<string[]> {
		const { result } = await this.request("tools/list", {});
		return (result?.tools ?? []).map((t) => t.name);
	}
}
