// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import TranscriptionStatusCard from "./TranscriptionStatusCard.vue";

// #2202: the transcription card reads /api/transcription on mount, lists
// the whisper-cli, model and ffmpeg prerequisites, and installs missing ones.

const auth = vi.hoisted(() => ({ token: "tok" as string | null }));

vi.mock("../stores/auth", () => ({
	useAuthStore: () => ({ getToken: () => auth.token }),
}));

interface StatusOverrides {
	enabled?: boolean;
	ready?: boolean;
	language?: string;
	error?: string;
	whisper?: boolean;
	ffmpeg?: boolean;
	model?: boolean;
}

function statusBody(o: StatusOverrides = {}) {
	return {
		enabled: o.enabled ?? true,
		engine: "whisper.cpp",
		language: o.language ?? "en",
		ready: o.ready ?? true,
		...(o.error ? { error: o.error } : {}),
		status: {
			whisper: {
				name: "whisper-cli",
				installed: o.whisper ?? true,
				path: "/usr/bin/whisper-cli",
			},
			ffmpeg: { name: "ffmpeg", installed: o.ffmpeg ?? true },
			model: {
				name: "base.en",
				downloaded: o.model ?? true,
				path: "/models/ggml-base.en.bin",
			},
		},
	};
}

function jsonResponse(body: unknown) {
	return { ok: true, status: 200, statusText: "OK", json: async () => body };
}

function errorResponse(status: number, statusText: string) {
	return { ok: false, status, statusText, json: async () => ({}) };
}

const fetchMock = vi.fn();
let wrapper: VueWrapper | null = null;

async function mountCard() {
	wrapper = mount(TranscriptionStatusCard);
	await flushPromises();
	return wrapper;
}

beforeEach(() => {
	auth.token = "tok";
	fetchMock.mockReset();
	vi.stubGlobal("fetch", fetchMock);
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.unstubAllGlobals();
});

describe("TranscriptionStatusCard", () => {
	it("loads status with the auth token and shows every prerequisite as ready", async () => {
		fetchMock.mockResolvedValueOnce(jsonResponse(statusBody()));
		const w = await mountCard();

		expect(fetchMock).toHaveBeenCalledWith("/api/transcription", {
			method: "GET",
			headers: { Authorization: "Bearer tok" },
		});
		expect(w.text()).toContain("Language: en.");
		expect(w.find('[data-testid="transcription-install"]').exists()).toBe(
			false,
		);
		expect(w.find('[role="alert"]').exists()).toBe(false);

		const engine = w.find('[data-testid="transcription-engine"]');
		expect(engine.text()).toContain("whisper-cli");
		expect(engine.text()).toContain("Installed");
		expect(engine.find("p").attributes("title")).toBe("/usr/bin/whisper-cli");

		const model = w.find('[data-testid="transcription-model"]');
		expect(model.text()).toContain("Model base.en");
		expect(model.text()).toContain("Downloaded");
		expect(model.text()).toContain("/models/ggml-base.en.bin");

		const ffmpeg = w.find('[data-testid="transcription-ffmpeg"]');
		expect(ffmpeg.text()).toContain("Installed");
		expect(ffmpeg.find("p").exists()).toBe(false);
		expect(ffmpeg.find(".bg-green-500").exists()).toBe(true);
	});

	it("omits the Authorization header when signed out", async () => {
		auth.token = null;
		fetchMock.mockResolvedValueOnce(jsonResponse(statusBody()));
		await mountCard();

		expect(fetchMock).toHaveBeenCalledWith("/api/transcription", {
			method: "GET",
			headers: {},
		});
	});

	it("says transcription is turned off and shows the server's error", async () => {
		fetchMock.mockResolvedValueOnce(
			jsonResponse(
				statusBody({ enabled: false, error: "model checksum mismatch" }),
			),
		);
		const w = await mountCard();

		expect(w.text()).toContain("Turned off in aviary.yaml.");
		expect(w.text()).not.toContain("Language:");
		expect(w.find('[role="alert"]').text()).toBe("model checksum mismatch");
	});

	it("reports a failed status read without rendering prerequisites", async () => {
		fetchMock.mockResolvedValueOnce(errorResponse(503, "Service Unavailable"));
		const w = await mountCard();

		expect(w.find('[role="alert"]').text()).toBe(
			"Couldn't read transcription status: 503 Service Unavailable",
		);
		expect(w.find("ul").exists()).toBe(false);
		expect(w.find('[data-testid="transcription-install"]').exists()).toBe(
			false,
		);
	});

	it("reports a non-Error rejection while reading status", async () => {
		fetchMock.mockRejectedValueOnce("offline");
		const w = await mountCard();

		expect(w.find('[role="alert"]').text()).toBe(
			"Couldn't read transcription status: offline",
		);
	});

	it("installs missing prerequisites and shows the refreshed status", async () => {
		fetchMock.mockResolvedValueOnce(
			jsonResponse(
				statusBody({
					ready: false,
					whisper: false,
					ffmpeg: false,
					model: false,
				}),
			),
		);
		const w = await mountCard();

		for (const key of ["engine", "model", "ffmpeg"]) {
			const row = w.find(`[data-testid="transcription-${key}"]`);
			expect(row.text()).toContain("Missing");
			expect(row.find(".bg-red-500").exists()).toBe(true);
		}

		let resolveInstall: (value: unknown) => void = () => {};
		fetchMock.mockReturnValueOnce(
			new Promise((resolve) => {
				resolveInstall = resolve;
			}),
		);
		const button = w.find('[data-testid="transcription-install"]');
		expect(button.text()).toBe("Install");
		await button.trigger("click");

		expect(fetchMock).toHaveBeenLastCalledWith("/api/transcription", {
			method: "POST",
			headers: { Authorization: "Bearer tok" },
		});
		expect(button.text()).toBe("Installing…");
		expect(button.attributes("disabled")).toBeDefined();

		resolveInstall(jsonResponse(statusBody()));
		await flushPromises();

		expect(w.find('[data-testid="transcription-install"]').exists()).toBe(
			false,
		);
		expect(w.find('[data-testid="transcription-engine"]').text()).toContain(
			"Installed",
		);
		expect(w.find('[role="alert"]').exists()).toBe(false);
	});

	it("reports a failed install and re-enables the button", async () => {
		fetchMock.mockResolvedValueOnce(
			jsonResponse(statusBody({ ready: false, error: "whisper-cli missing" })),
		);
		const w = await mountCard();
		expect(w.find('[role="alert"]').text()).toBe("whisper-cli missing");

		fetchMock.mockResolvedValueOnce(
			errorResponse(500, "Internal Server Error"),
		);
		const button = w.find('[data-testid="transcription-install"]');
		await button.trigger("click");
		await flushPromises();

		expect(w.find('[role="alert"]').text()).toBe(
			"Install failed: 500 Internal Server Error",
		);
		expect(button.text()).toBe("Install");
		expect(button.attributes("disabled")).toBeUndefined();
	});

	it("reports a non-Error install rejection", async () => {
		fetchMock.mockResolvedValueOnce(jsonResponse(statusBody({ ready: false })));
		const w = await mountCard();

		fetchMock.mockRejectedValueOnce("connection reset");
		await w.find('[data-testid="transcription-install"]').trigger("click");
		await flushPromises();

		expect(w.find('[role="alert"]').text()).toBe(
			"Install failed: connection reset",
		);
	});
});
