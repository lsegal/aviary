// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { ChatAttachment } from "./attachments";

const STORAGE_KEY = "aviary.chatDrafts";
const NOW = new Date("2026-01-31T12:00:00Z").getTime();
const SAVE_DELAY_MS = 250;
const MAX_AGE_MS = 30 * 24 * 60 * 60 * 1000;

let stored: string | null;
const getItem = vi.fn<(key: string) => string | null>();
const setItem = vi.fn<(key: string, value: string) => void>();
let addListener: ReturnType<typeof vi.spyOn>;

function attachment(id: string): ChatAttachment {
	return { id, name: `${id}.png`, kind: "image", dataURL: "data:image/png," };
}

/** Loads a fresh copy of the module, as a page load would. */
function loadModule() {
	vi.resetModules();
	return import("./drafts");
}

function savedDrafts() {
	return JSON.parse(stored ?? "null");
}

beforeEach(() => {
	stored = null;
	getItem
		.mockReset()
		.mockImplementation((key) => (key === STORAGE_KEY ? stored : null));
	setItem.mockReset().mockImplementation((key, value) => {
		if (key === STORAGE_KEY) stored = value;
	});
	vi.useFakeTimers({ now: NOW });
	vi.stubGlobal("localStorage", { getItem, setItem });
	addListener = vi.spyOn(window, "addEventListener");
});

afterEach(() => {
	// Each loaded copy saves on pagehide; stop it reaching into later tests.
	for (const [type, listener] of addListener.mock.calls as [
		string,
		EventListener,
	][])
		window.removeEventListener(type, listener);
	vi.restoreAllMocks();
	vi.unstubAllGlobals();
	vi.useRealTimers();
});

describe("loading drafts", () => {
	it("restores valid drafts and drops malformed and expired ones", async () => {
		const valid = { text: "hi", attachments: [attachment("a")], updated: NOW };
		const oldest = {
			text: "oldest kept",
			attachments: [],
			updated: NOW - MAX_AGE_MS,
		};
		stored = JSON.stringify({
			valid,
			oldest,
			expired: { ...valid, updated: NOW - MAX_AGE_MS - 1 },
			missing: null,
			badText: { ...valid, text: 1 },
			badAttachments: { ...valid, attachments: "a" },
			badUpdated: { ...valid, updated: "today" },
		});

		const { DRAFT_MAX_AGE_MS, getChatDraft } = await loadModule();

		expect(DRAFT_MAX_AGE_MS).toBe(MAX_AGE_MS);
		expect(getChatDraft("valid")).toEqual({
			text: "hi",
			attachments: [attachment("a")],
		});
		expect(getChatDraft("oldest").text).toBe("oldest kept");
		for (const key of [
			"expired",
			"missing",
			"badText",
			"badAttachments",
			"badUpdated",
		])
			expect(getChatDraft(key), key).toEqual({ text: "", attachments: [] });
		// The pruned drafts are gone from storage too.
		expect(savedDrafts()).toEqual({ valid, oldest });
	});

	it("loads invalid JSON as no drafts", async () => {
		stored = "{not json";
		const { getChatDraft } = await loadModule();
		expect(getChatDraft("a/1")).toEqual({ text: "", attachments: [] });
		expect(savedDrafts()).toEqual({});
	});
});

describe("saving drafts", () => {
	it("saves once typing pauses and removes an emptied draft", async () => {
		const { chatDraftKey, setChatDraft } = await loadModule();
		const key = chatDraftKey("bot", "s1");
		setItem.mockClear();

		setChatDraft(key, { text: "h", attachments: [] });
		vi.advanceTimersByTime(SAVE_DELAY_MS - 1);
		setChatDraft(key, { text: "hi", attachments: [] });
		vi.advanceTimersByTime(SAVE_DELAY_MS - 1);
		expect(setItem).not.toHaveBeenCalled();
		vi.advanceTimersByTime(1);
		expect(setItem).toHaveBeenCalledTimes(1);
		expect(savedDrafts()["bot/s1"].text).toBe("hi");

		setChatDraft(key, { text: "", attachments: [] });
		vi.advanceTimersByTime(SAVE_DELAY_MS);
		expect(savedDrafts()).toEqual({});
	});

	it("saves a pending draft when the page goes away", async () => {
		const { setChatDraft } = await loadModule();
		setChatDraft("a/1", { text: "pending", attachments: [] });
		window.dispatchEvent(new Event("pagehide"));
		expect(savedDrafts()["a/1"].text).toBe("pending");
	});

	it("saves the text without attachments past the storage quota", async () => {
		const { getChatDraft, setChatDraft } = await loadModule();
		setItem.mockImplementation((_key, value) => {
			if (value.includes("big.png"))
				throw new DOMException("full", "QuotaExceededError");
			stored = value;
		});

		setChatDraft("a/1", { text: "look", attachments: [attachment("big")] });
		vi.advanceTimersByTime(SAVE_DELAY_MS);

		expect(savedDrafts()).toEqual({
			"a/1": { text: "look", attachments: [], updated: NOW },
		});
		// The open page still has the attachment.
		expect(getChatDraft("a/1").attachments).toEqual([attachment("big")]);
	});

	it("keeps drafts in memory when storage is unavailable", async () => {
		const unavailable = () => {
			throw new DOMException("denied", "SecurityError");
		};
		getItem.mockImplementation(unavailable);
		setItem.mockImplementation(unavailable);

		const { getChatDraft, setChatDraft } = await loadModule();
		const draft = { text: "hi", attachments: [attachment("a")] };
		setChatDraft("a/1", draft);
		vi.advanceTimersByTime(SAVE_DELAY_MS);

		expect(getChatDraft("a/1")).toEqual(draft);
		expect(stored).toBeNull();
	});

	it("does not write an unchanged draft again", async () => {
		const { setChatDraft } = await loadModule();
		const save = (text: string, ...ids: string[]) => {
			setItem.mockClear();
			setChatDraft("a/1", { text, attachments: ids.map(attachment) });
			vi.advanceTimersByTime(SAVE_DELAY_MS);
			return setItem.mock.calls.length;
		};

		expect(save("")).toBe(0);
		expect(save("hi", "a")).toBe(1);
		expect(save("hi", "a")).toBe(0);
		expect(save("hi", "b")).toBe(1);
	});
});
