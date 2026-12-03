// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { nextTick } from "vue";
import ProjectLogsPanel from "./ProjectLogsPanel.vue";

const HEIGHT_KEY = "aviary.projects.logsHeight";

let wrapper: VueWrapper | undefined;

function mountPanel(lines: string[] = []) {
	wrapper = mount(ProjectLogsPanel, {
		props: { lines },
		attachTo: document.body,
	});
	return wrapper;
}

function entries(w: VueWrapper) {
	return w
		.findAll('[data-testid="project-logs-entry"]')
		.map((entry) => entry.findAll("span").map((span) => span.text()));
}

function panelHeight(w: VueWrapper) {
	return (w.get('[data-testid="project-logs"]').element as HTMLElement).style
		.height;
}

function pointer(type: string, clientY: number, target: EventTarget = window) {
	target.dispatchEvent(
		new PointerEvent(type, { clientY, bubbles: true, cancelable: true }),
	);
}

// happy-dom does no layout, so the scroller's geometry is set by hand.
function setGeometry(el: HTMLElement, scrollHeight: number, height: number) {
	let top = 0;
	Object.defineProperty(el, "scrollHeight", {
		configurable: true,
		get: () => scrollHeight,
	});
	Object.defineProperty(el, "clientHeight", {
		configurable: true,
		get: () => height,
	});
	Object.defineProperty(el, "scrollTop", {
		configurable: true,
		get: () => top,
		set: (value: number) => {
			top = Math.max(0, Math.min(value, scrollHeight - height));
		},
	});
	Object.defineProperty(el, "scrollTo", {
		configurable: true,
		value: ({ top: value }: { top: number }) => {
			el.scrollTop = value;
		},
	});
}

beforeEach(() => {
	localStorage.clear();
	window.innerHeight = 768;
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	localStorage.clear();
});

describe("ProjectLogsPanel", () => {
	it("shows an empty state when there are no lines", () => {
		const w = mountPanel();
		expect(w.find('[data-testid="project-logs-entry"]').exists()).toBe(false);
		expect(w.text()).toContain("No log lines yet.");
	});

	it("splits each line into its time and text", () => {
		const w = mountPanel([
			"12:01:02 started",
			"2026-12-02 09:15:30.125 dated entry",
			"2026-12-02T09:15:31 iso entry",
		]);
		expect(entries(w)).toEqual([
			["12:01:02", "started"],
			["2026-12-02 09:15:30.125", "dated entry"],
			["2026-12-02T09:15:31", "iso entry"],
		]);
		expect(w.text()).not.toContain("No log lines yet.");
	});

	it("joins untimed lines onto the entry before them", () => {
		const w = mountPanel([
			"leading line without time",
			"10:00:00 first",
			"  continued",
			"  again",
			"10:00:05 second",
		]);
		const rows = w.findAll('[data-testid="project-logs-entry"]');
		expect(rows).toHaveLength(3);
		// An untimed first line stands alone, with no time column.
		expect(rows[0].findAll("span")).toHaveLength(1);
		expect(rows[0].text()).toBe("leading line without time");
		const texts = rows.map(
			(row) => row.find("span:last-child").element.textContent,
		);
		expect(texts[1]).toBe("first\n  continued\n  again");
		expect(texts[2]).toBe("second");
	});

	it("updates the entries when new lines arrive", async () => {
		const w = mountPanel(["10:00:00 one"]);
		await w.setProps({ lines: ["10:00:00 one", "10:00:01 two"] });
		expect(entries(w)).toEqual([
			["10:00:00", "one"],
			["10:00:01", "two"],
		]);
	});

	it("emits close from the close button", async () => {
		const w = mountPanel();
		await w.get('button[aria-label="Close logs"]').trigger("click");
		expect(w.emitted("close")).toHaveLength(1);
	});

	describe("height", () => {
		it("defaults to 224px", () => {
			expect(panelHeight(mountPanel())).toBe("224px");
		});

		it("restores the saved height", () => {
			localStorage.setItem(HEIGHT_KEY, "300");
			expect(panelHeight(mountPanel())).toBe("300px");
		});

		it("clamps a saved height to the minimum", () => {
			localStorage.setItem(HEIGHT_KEY, "10");
			expect(panelHeight(mountPanel())).toBe("96px");
		});

		it("clamps a saved height to the window", () => {
			localStorage.setItem(HEIGHT_KEY, "5000");
			expect(panelHeight(mountPanel())).toBe(`${768 - 240}px`);
		});

		it("never goes below the minimum in a short window", () => {
			window.innerHeight = 200;
			expect(panelHeight(mountPanel())).toBe("96px");
		});

		it("falls back to the default for an unreadable saved height", () => {
			localStorage.setItem(HEIGHT_KEY, "tall");
			expect(panelHeight(mountPanel())).toBe("224px");
		});
	});

	describe("resizing", () => {
		it("drags the top edge to resize and saves the height on release", async () => {
			const w = mountPanel();
			const handle = w.get('[data-testid="project-logs-resize"]').element;
			const down = new PointerEvent("pointerdown", {
				clientY: 500,
				bubbles: true,
				cancelable: true,
			});
			handle.dispatchEvent(down);
			expect(down.defaultPrevented).toBe(true);

			// Dragging up grows the panel.
			pointer("pointermove", 400);
			await nextTick();
			expect(panelHeight(w)).toBe("324px");
			expect(localStorage.getItem(HEIGHT_KEY)).toBeNull();

			// Dragging far down stops at the minimum.
			pointer("pointermove", 900);
			await nextTick();
			expect(panelHeight(w)).toBe("96px");

			// Dragging far up stops at the window limit.
			pointer("pointermove", -2000);
			await nextTick();
			expect(panelHeight(w)).toBe("528px");

			pointer("pointerup", -2000);
			expect(localStorage.getItem(HEIGHT_KEY)).toBe("528");

			// After release, moves no longer resize.
			pointer("pointermove", 500);
			await nextTick();
			expect(panelHeight(w)).toBe("528px");
		});
	});

	describe("auto-follow", () => {
		it("shows the More below pill when scrolled up and counts new entries", async () => {
			const w = mountPanel(["10:00:00 one", "10:00:01 two"]);
			const body = w.get('[data-testid="project-logs-lines"]');
			const el = body.element as HTMLElement;
			setGeometry(el, 1000, 200);
			el.scrollTop = 800;
			await body.trigger("scroll");
			expect(w.find('[data-testid="project-logs-more-below"]').exists()).toBe(
				false,
			);

			// Scrolling up stops following.
			el.scrollTop = 100;
			await body.trigger("scroll");
			const pill = w.get('[data-testid="project-logs-more-below"]');
			expect(pill.text()).toBe("More below ↓");

			await w.setProps({
				lines: ["10:00:00 one", "10:00:01 two", "10:00:02 three", "  more"],
			});
			expect(w.get('[data-testid="project-logs-more-below"]').text()).toBe(
				"1 new · More below ↓",
			);

			// The pill jumps back to the bottom and follows again.
			await w.get('[data-testid="project-logs-more-below"]').trigger("click");
			expect(el.scrollTop).toBe(800);
			expect(w.find('[data-testid="project-logs-more-below"]').exists()).toBe(
				false,
			);
		});
	});
});
