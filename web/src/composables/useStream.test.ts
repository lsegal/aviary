import { beforeEach, describe, expect, it, vi } from "vitest";
import { useStream } from "./useStream";

type ProgressOptions = { onProgress?: (chunk: string) => void };
type CallTool = (
	name: string,
	args: Record<string, unknown>,
	options?: ProgressOptions,
) => Promise<string>;

const callTool = vi.fn<CallTool>();

vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool }) }));

beforeEach(() => {
	callTool.mockReset();
});

describe("useStream", () => {
	it("starts idle with no error", () => {
		const { streaming, error } = useStream();
		expect(streaming.value).toBe(false);
		expect(error.value).toBeNull();
	});

	it("sends agent_run with defaults and omits optional arguments", async () => {
		callTool.mockResolvedValue("");
		const { streamAgent } = useStream();

		await streamAgent({ agentName: "bot", message: "hi" }, vi.fn());

		expect(callTool).toHaveBeenCalledTimes(1);
		const [name, args, options] = callTool.mock.calls[0];
		expect(name).toBe("agent_run");
		expect(args).toEqual({
			name: "bot",
			message: "hi",
			session_id: undefined,
			session: "main",
			include_tool_progress: true,
		});
		expect(args).not.toHaveProperty("media_urls");
		expect(args).not.toHaveProperty("project");
		expect(args).not.toHaveProperty("retry");
		expect(args).not.toHaveProperty("reply_to");
		expect(typeof options?.onProgress).toBe("function");
	});

	it("passes session ID, session name, media, project and retry when given", async () => {
		callTool.mockResolvedValue("");
		const { streamAgent } = useStream();

		await streamAgent(
			{
				agentName: "bot",
				message: "hi",
				sessionID: "s-1",
				session: "side",
				mediaURLs: ["https://example.test/a.png"],
				project: "proj",
				retry: true,
				replyTo: "msg_1",
			},
			vi.fn(),
		);

		expect(callTool.mock.calls[0][1]).toEqual({
			name: "bot",
			message: "hi",
			session_id: "s-1",
			session: "side",
			include_tool_progress: true,
			media_urls: ["https://example.test/a.png"],
			project: "proj",
			retry: true,
			reply_to: "msg_1",
		});
	});

	it("omits media and retry when the media list is empty and retry is false", async () => {
		callTool.mockResolvedValue("");
		const { streamAgent } = useStream();

		await streamAgent(
			{
				agentName: "bot",
				message: "hi",
				mediaURLs: [],
				retry: false,
				project: "",
			},
			vi.fn(),
		);

		const args = callTool.mock.calls[0][1];
		expect(args).not.toHaveProperty("media_urls");
		expect(args).not.toHaveProperty("retry");
		expect(args).not.toHaveProperty("project");
	});

	it("routes media, tool and text progress chunks and skips the final text", async () => {
		callTool.mockImplementation(async (_name, _args, options) => {
			options?.onProgress?.("[media]https://example.test/img.png");
			options?.onProgress?.("[tool]search");
			options?.onProgress?.("hello");
			return "final reply";
		});
		const onChunk = vi.fn();
		const { streamAgent } = useStream();

		await streamAgent({ agentName: "bot", message: "hi" }, onChunk);

		expect(onChunk.mock.calls).toEqual([
			["https://example.test/img.png", "media"],
			["search", "tool"],
			["hello", "text"],
		]);
	});

	it("emits the final text when no progress arrived", async () => {
		callTool.mockResolvedValue("final reply");
		const onChunk = vi.fn();
		const { streamAgent } = useStream();

		await streamAgent({ agentName: "bot", message: "hi" }, onChunk);

		expect(onChunk).toHaveBeenCalledExactlyOnceWith("final reply", "text");
	});

	it("emits nothing when there is neither progress nor final text", async () => {
		callTool.mockResolvedValue("");
		const onChunk = vi.fn();
		const { streamAgent } = useStream();

		await streamAgent({ agentName: "bot", message: "hi" }, onChunk);

		expect(onChunk).not.toHaveBeenCalled();
	});

	it("toggles streaming on during the call and off afterwards", async () => {
		let resolve: (value: string) => void = () => {};
		callTool.mockImplementation(
			() =>
				new Promise<string>((r) => {
					resolve = r;
				}),
		);
		const { streaming, streamAgent } = useStream();

		const run = streamAgent({ agentName: "bot", message: "hi" }, vi.fn());
		expect(streaming.value).toBe(true);

		resolve("");
		await run;
		expect(streaming.value).toBe(false);
	});

	it("sets error from an Error, rethrows it, and stops streaming", async () => {
		const failure = new Error("agent offline");
		callTool.mockRejectedValue(failure);
		const { streaming, error, streamAgent } = useStream();

		await expect(
			streamAgent({ agentName: "bot", message: "hi" }, vi.fn()),
		).rejects.toBe(failure);

		expect(error.value).toBe("agent offline");
		expect(streaming.value).toBe(false);
	});

	it("stringifies a non-Error rejection into error and rethrows it", async () => {
		callTool.mockRejectedValue("boom");
		const { error, streamAgent } = useStream();

		await expect(
			streamAgent({ agentName: "bot", message: "hi" }, vi.fn()),
		).rejects.toBe("boom");

		expect(error.value).toBe("boom");
	});

	it("clears a previous error when a new run starts", async () => {
		callTool.mockRejectedValueOnce(new Error("first"));
		const { error, streamAgent } = useStream();
		await expect(
			streamAgent({ agentName: "bot", message: "hi" }, vi.fn()),
		).rejects.toThrow("first");
		expect(error.value).toBe("first");

		let errorDuringCall: string | null = "unset";
		callTool.mockImplementationOnce(async () => {
			errorDuringCall = error.value;
			return "";
		});
		await streamAgent({ agentName: "bot", message: "again" }, vi.fn());

		expect(errorDuringCall).toBeNull();
		expect(error.value).toBeNull();
	});
});
