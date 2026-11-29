// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";

type Module = typeof import("./useTaskChatPanel");

const OPEN_KEY = "aviary.taskChat.open";
const HEIGHT_KEY = "aviary.taskChat.height";

// A controllable stand-in for the desktop media query, so tests can flip it.
function fakeMatchMedia(matches: boolean) {
	const listeners: ((e: { matches: boolean }) => void)[] = [];
	const query = {
		matches,
		addEventListener: vi.fn(
			(_type: string, cb: (e: { matches: boolean }) => void) => {
				listeners.push(cb);
			},
		),
		change(next: boolean) {
			query.matches = next;
			for (const cb of listeners) cb({ matches: next });
		},
	};
	return query;
}

let media: ReturnType<typeof fakeMatchMedia>;
let matchMedia: ReturnType<typeof vi.fn>;

function setViewport(height: number) {
	Object.defineProperty(window, "innerHeight", {
		configurable: true,
		value: height,
	});
}

// The module reads storage, viewport and media query when it loads, so each
// test sets those up and imports a fresh copy.
async function load(
	opts: {
		open?: string;
		height?: string;
		viewport?: number;
		desktop?: boolean;
	} = {},
): Promise<Module> {
	localStorage.clear();
	if (opts.open !== undefined) localStorage.setItem(OPEN_KEY, opts.open);
	if (opts.height !== undefined) localStorage.setItem(HEIGHT_KEY, opts.height);
	setViewport(opts.viewport ?? 1000);
	media = fakeMatchMedia(opts.desktop ?? true);
	matchMedia = vi.fn(() => media);
	vi.stubGlobal("matchMedia", matchMedia);
	vi.resetModules();
	return import("./useTaskChatPanel");
}

function pointer(type: string, clientY: number) {
	const e = new Event(type, { cancelable: true }) as PointerEvent;
	Object.defineProperty(e, "clientY", { value: clientY });
	return e;
}

function key(name: string) {
	return new KeyboardEvent("keydown", { key: name, cancelable: true });
}

let mod: Module;

beforeEach(async () => {
	mod = await load();
});

afterEach(() => {
	vi.unstubAllGlobals();
	localStorage.clear();
	document.body.style.cursor = "";
	document.body.style.userSelect = "";
});

describe("height bounds", () => {
	it("leaves the dashboard reserve but never goes below the minimum", () => {
		expect(mod.maxTaskChatHeight(1000)).toBe(
			1000 - mod.TASK_CHAT_DASHBOARD_RESERVE,
		);
		expect(mod.maxTaskChatHeight(200)).toBe(mod.TASK_CHAT_MIN_HEIGHT);
	});

	it("clamps and rounds heights to the viewport", () => {
		expect(mod.clampTaskChatHeight(10, 1000)).toBe(mod.TASK_CHAT_MIN_HEIGHT);
		expect(mod.clampTaskChatHeight(5000, 1000)).toBe(760);
		expect(mod.clampTaskChatHeight(400.6, 1000)).toBe(401);
	});
});

describe("stored state", () => {
	it("defaults to open at the default height", () => {
		const { open, height, maxHeight, desktop } = mod.useTaskChatPanel();
		expect(open.value).toBe(true);
		expect(height.value).toBe(mod.TASK_CHAT_DEFAULT_HEIGHT);
		expect(maxHeight.value).toBe(760);
		expect(desktop.value).toBe(true);
		expect(matchMedia).toHaveBeenCalledWith("(min-width: 768px)");
	});

	it("restores a stored closed flag and height", async () => {
		mod = await load({ open: "false", height: "500" });
		const { open, height } = mod.useTaskChatPanel();
		expect(open.value).toBe(false);
		expect(height.value).toBe(500);
	});

	it("treats any open value other than false as open", async () => {
		mod = await load({ open: "nope" });
		expect(mod.useTaskChatPanel().open.value).toBe(true);
	});

	it.each(["abc", "0", ""])(
		"falls back to the default for stored height %j",
		async (stored) => {
			mod = await load({ height: stored });
			expect(mod.useTaskChatPanel().height.value).toBe(
				mod.TASK_CHAT_DEFAULT_HEIGHT,
			);
		},
	);

	it("clamps a stored height to the current viewport", async () => {
		mod = await load({ height: "900", viewport: 800 });
		expect(mod.useTaskChatPanel().height.value).toBe(560);
	});

	it("starts in mobile mode when the desktop query does not match", async () => {
		mod = await load({ desktop: false });
		expect(mod.useTaskChatPanel().desktop.value).toBe(false);
	});
});

describe("persistence", () => {
	it("saves the open flag when it changes", async () => {
		const { open } = mod.useTaskChatPanel();
		open.value = false;
		await nextTick();
		expect(localStorage.getItem(OPEN_KEY)).toBe("false");
		open.value = true;
		await nextTick();
		expect(localStorage.getItem(OPEN_KEY)).toBe("true");
	});

	it("saves a clamped height when it is set", async () => {
		const { setHeight, height } = mod.useTaskChatPanel();
		setHeight(450);
		await nextTick();
		expect(height.value).toBe(450);
		expect(localStorage.getItem(HEIGHT_KEY)).toBe("450");
		setHeight(5);
		await nextTick();
		expect(localStorage.getItem(HEIGHT_KEY)).toBe(
			String(mod.TASK_CHAT_MIN_HEIGHT),
		);
	});
});

describe("viewport changes", () => {
	it("re-clamps on resize and restores the stored height when it grows", async () => {
		mod = await load({ height: "700" });
		const { height, maxHeight } = mod.useTaskChatPanel();
		expect(height.value).toBe(700);

		setViewport(600);
		window.dispatchEvent(new Event("resize"));
		expect(maxHeight.value).toBe(360);
		expect(height.value).toBe(360);

		setViewport(1200);
		window.dispatchEvent(new Event("resize"));
		expect(height.value).toBe(700);
	});

	it("follows the desktop media query", () => {
		const { desktop } = mod.useTaskChatPanel();
		media.change(false);
		expect(desktop.value).toBe(false);
		media.change(true);
		expect(desktop.value).toBe(true);
	});
});

describe("pointer resize", () => {
	it("grows when dragged up and cleans up on pointerup", () => {
		const { startResize, height } = mod.useTaskChatPanel();
		const down = pointer("pointerdown", 500);
		startResize(down);
		expect(down.defaultPrevented).toBe(true);
		expect(document.body.style.cursor).toBe("row-resize");
		expect(document.body.style.userSelect).toBe("none");

		window.dispatchEvent(pointer("pointermove", 400));
		expect(height.value).toBe(420);
		window.dispatchEvent(pointer("pointermove", 600));
		expect(height.value).toBe(220);
		window.dispatchEvent(pointer("pointermove", 0));
		expect(height.value).toBe(760);

		window.dispatchEvent(pointer("pointerup", 0));
		expect(document.body.style.cursor).toBe("");
		expect(document.body.style.userSelect).toBe("");

		// Moves after release no longer resize.
		window.dispatchEvent(pointer("pointermove", 500));
		expect(height.value).toBe(760);
	});
});

describe("keyboard resize", () => {
	it("steps with arrows and jumps with Home and End", () => {
		const { resizeByKey, height } = mod.useTaskChatPanel();
		const up = key("ArrowUp");
		resizeByKey(up);
		expect(up.defaultPrevented).toBe(true);
		expect(height.value).toBe(336);
		resizeByKey(key("ArrowDown"));
		resizeByKey(key("ArrowDown"));
		expect(height.value).toBe(304);
		resizeByKey(key("End"));
		expect(height.value).toBe(760);
		resizeByKey(key("Home"));
		expect(height.value).toBe(mod.TASK_CHAT_MIN_HEIGHT);
	});

	it("ignores other keys", () => {
		const { resizeByKey, height } = mod.useTaskChatPanel();
		const e = key("Enter");
		resizeByKey(e);
		expect(e.defaultPrevented).toBe(false);
		expect(height.value).toBe(mod.TASK_CHAT_DEFAULT_HEIGHT);
	});
});
