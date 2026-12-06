// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";

const WIDTH_KEY = "aviary.detailsPanel.width";

// A controllable stand-in for the desktop media query, so tests can flip
// between the desktop and mobile layouts.
function fakeMediaQuery(matches: boolean) {
	const listeners: ((e: { matches: boolean }) => void)[] = [];
	const query = {
		matches,
		addEventListener: (_: string, fn: (e: { matches: boolean }) => void) => {
			listeners.push(fn);
		},
		change(next: boolean) {
			query.matches = next;
			for (const fn of listeners) fn({ matches: next });
		},
	};
	return query;
}

let media: ReturnType<typeof fakeMediaQuery>;

// The composable keeps module-level state read when the module loads, so
// each test imports a fresh copy.
async function load(opts: { desktop?: boolean; viewport?: number } = {}) {
	media = fakeMediaQuery(opts.desktop ?? true);
	vi.stubGlobal(
		"matchMedia",
		vi.fn(() => media),
	);
	setViewport(opts.viewport ?? 1600);
	vi.resetModules();
	return await import("./useDetailsPanelLayout");
}

function setViewport(width: number) {
	Object.defineProperty(window, "innerWidth", {
		configurable: true,
		value: width,
	});
}

function key(name: string) {
	return new KeyboardEvent("keydown", { key: name, cancelable: true });
}

function pointer(type: string, clientX: number) {
	return new PointerEvent(type, { clientX, cancelable: true });
}

beforeEach(() => {
	localStorage.clear();
	document.body.style.cursor = "";
	document.body.style.userSelect = "";
});

afterEach(() => {
	vi.unstubAllGlobals();
});

describe("width helpers", () => {
	it("caps the drawer at three quarters of the viewport but never below the minimum", async () => {
		const m = await load();
		expect(m.maxDetailsPanelWidth(1600)).toBe(1200);
		expect(m.maxDetailsPanelWidth(300)).toBe(m.DETAILS_PANEL_MIN_WIDTH);
		expect(m.clampDetailsPanelWidth(100, 1600)).toBe(384);
		expect(m.clampDetailsPanelWidth(5000, 1600)).toBe(1200);
		expect(m.clampDetailsPanelWidth(500.6, 1600)).toBe(501);
	});
});

describe("useDetailsPanelLayout", () => {
	it("defaults to the minimum width and restores a stored width", async () => {
		let layout = (await load()).useDetailsPanelLayout();
		expect(layout.width.value).toBe(384);

		localStorage.setItem(WIDTH_KEY, "700");
		layout = (await load()).useDetailsPanelLayout();
		expect(layout.width.value).toBe(700);
		expect(layout.maxWidth.value).toBe(1200);
	});

	it("clamps, persists, and resets the chosen width", async () => {
		const layout = (await load()).useDetailsPanelLayout();
		layout.setWidth(9000);
		expect(layout.width.value).toBe(1200);
		await nextTick();
		expect(localStorage.getItem(WIDTH_KEY)).toBe("1200");

		layout.resetWidth();
		expect(layout.width.value).toBe(384);
		await nextTick();
		expect(localStorage.getItem(WIDTH_KEY)).toBe("384");
	});

	it("shrinks with a narrower window and restores the choice when it widens", async () => {
		localStorage.setItem(WIDTH_KEY, "1000");
		const layout = (await load()).useDetailsPanelLayout();
		expect(layout.width.value).toBe(1000);

		setViewport(1000);
		window.dispatchEvent(new Event("resize"));
		expect(layout.width.value).toBe(750);
		expect(layout.maxWidth.value).toBe(750);

		setViewport(1600);
		window.dispatchEvent(new Event("resize"));
		expect(layout.width.value).toBe(1000);
	});

	it("applies the width as an inline style on desktop only", async () => {
		const layout = (await load({ desktop: false })).useDetailsPanelLayout();
		expect(layout.desktop.value).toBe(false);
		expect(layout.style.value).toEqual({});

		media.change(true);
		expect(layout.desktop.value).toBe(true);
		expect(layout.style.value).toEqual({ width: "384px" });

		media.change(false);
		expect(layout.style.value).toEqual({});
	});

	it("widens when the left edge is dragged left and stops on pointer up", async () => {
		const layout = (await load()).useDetailsPanelLayout();
		const down = pointer("pointerdown", 1000);
		layout.startResize(down);

		expect(down.defaultPrevented).toBe(true);
		expect(layout.resizing.value).toBe(true);
		expect(document.body.style.cursor).toBe("col-resize");
		expect(document.body.style.userSelect).toBe("none");

		window.dispatchEvent(pointer("pointermove", 800));
		expect(layout.width.value).toBe(584);
		window.dispatchEvent(pointer("pointermove", 1100));
		expect(layout.width.value).toBe(384);

		window.dispatchEvent(pointer("pointerup", 1100));
		expect(layout.resizing.value).toBe(false);
		expect(document.body.style.cursor).toBe("");
		expect(document.body.style.userSelect).toBe("");

		// Moves after the drag ended no longer resize the drawer.
		window.dispatchEvent(pointer("pointermove", 0));
		expect(layout.width.value).toBe(384);
	});

	it("moves the edge with arrow keys and jumps to the bounds with Home and End", async () => {
		const m = await load();
		const layout = m.useDetailsPanelLayout();
		const step = m.DETAILS_PANEL_KEY_STEP;

		const left = key("ArrowLeft");
		layout.resizeByKey(left);
		expect(left.defaultPrevented).toBe(true);
		expect(layout.width.value).toBe(384 + step);

		layout.resizeByKey(key("ArrowRight"));
		expect(layout.width.value).toBe(384);

		layout.resizeByKey(key("End"));
		expect(layout.width.value).toBe(1200);

		layout.resizeByKey(key("Home"));
		expect(layout.width.value).toBe(384);
	});

	it("ignores other keys", async () => {
		const layout = (await load()).useDetailsPanelLayout();
		const other = key("Enter");
		layout.resizeByKey(other);
		expect(other.defaultPrevented).toBe(false);
		expect(layout.width.value).toBe(384);
	});
});
