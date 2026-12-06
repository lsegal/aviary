// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeAll, expect, it, vi } from "vitest";
import { createSSRApp, h, nextTick } from "vue";
import { renderToString } from "vue/server-renderer";
import type { BoardFilter } from "../../lib/projects";
import BoardStateFilter from "./BoardStateFilter.vue";

// #1490: the board's state filters render as one segmented control, or as
// a "Filters" button when the toolbar folds them.

// Records every observer the component creates, so tests can see which
// element it watches and fire its resize callback by hand.
class FakeResizeObserver {
	static instances: FakeResizeObserver[] = [];
	observed = new Set<Element>();
	disconnected = false;
	constructor(readonly callback: ResizeObserverCallback) {
		FakeResizeObserver.instances.push(this);
	}
	observe(el: Element) {
		this.observed.add(el);
	}
	unobserve(el: Element) {
		this.observed.delete(el);
	}
	disconnect() {
		this.observed.clear();
		this.disconnected = true;
	}
	fire() {
		this.callback([], this as unknown as ResizeObserver);
	}
}

beforeAll(() => {
	globalThis.ResizeObserver =
		FakeResizeObserver as unknown as typeof ResizeObserver;
});

const wrappers: VueWrapper[] = [];
afterEach(() => {
	for (const w of wrappers.splice(0)) w.unmount();
	FakeResizeObserver.instances = [];
	vi.restoreAllMocks();
});

const COUNTS: Record<BoardFilter, number | null> = {
	scheduled: 0,
	starting: 1,
	paused: 0,
	running: 2,
	done: 3,
	failed: 0,
};

const render = (filters: BoardFilter[], collapsed: boolean) =>
	renderToString(
		createSSRApp({
			render: () => h(BoardStateFilter, { filters, counts: COUNTS, collapsed }),
		}),
	);

it("renders one group of toggles with counts, tinting the selected ones", async () => {
	const html = await render(["running"], false);
	expect(html).toContain('role="group" aria-label="Job filter"');
	expect(html.match(/aria-pressed="true"/g)).toHaveLength(1);
	expect(html.match(/aria-pressed="false"/g)).toHaveLength(5);
	expect(html).toContain("bg-blue-100");
	// Empty, unselected states dim but stay buttons.
	expect(html.match(/opacity-60/g)).toHaveLength(3);
	expect(html).toContain(">Clear</button>");
	expect(html).not.toContain('data-testid="filter-toggle"');
});

it("hides Clear when nothing is selected", async () => {
	const html = await render([], false);
	expect(html).not.toContain(">Clear</button>");
	expect(html).not.toContain('aria-pressed="true"');
});

it("folds into a Filters button with the active count", async () => {
	const folded = await render(["running", "done"], true);
	expect(folded).toContain('data-testid="filter-toggle"');
	expect(folded).toContain("Filters · 2");
	expect(folded).toContain('aria-expanded="false"');
	// The panel stays closed until the button opens it.
	expect(folded).not.toContain('aria-label="Job filter"');
	expect(await render([], true)).toMatch(/>Filters<\/span>/);
});

type Props = {
	filters: BoardFilter[];
	counts?: Record<BoardFilter, number | null>;
	collapsed: boolean;
};

function mountFilter({ counts = COUNTS, ...rest }: Props) {
	const w = mount(BoardStateFilter, {
		props: { counts, ...rest },
		attachTo: document.body,
	});
	wrappers.push(w);
	return w;
}

const exposedWidth = (w: VueWrapper) =>
	(w.vm as unknown as { naturalWidth: number }).naturalWidth;

it("emits toggle and clear from the segmented control", async () => {
	const w = mountFilter({ filters: ["done"], collapsed: false });
	const buttons = w.findAll('[data-testid="state-filter-segments"] button');
	expect(buttons.map((b) => b.text())).toEqual([
		"Scheduled0",
		"Starting1",
		"Paused0",
		"Running2",
		"Done3",
		"Failed0",
	]);
	await buttons[3].trigger("click");
	await w.get("button:not([aria-pressed])").trigger("click");
	expect(w.emitted("toggle")).toEqual([["running"]]);
	expect(w.emitted("clear")).toHaveLength(1);
});

it("omits badges for states without a count", () => {
	const w = mountFilter({
		filters: [],
		counts: { ...COUNTS, running: null, done: null },
		collapsed: false,
	});
	const segs = w.findAll('[data-testid="state-filter-segments"] button');
	expect(segs[3].find("span").exists()).toBe(false);
	expect(segs[4].text()).toBe("Done");
	expect(segs[0].find("span").text()).toBe("0");
});

it("measures the segments plus room for Clear and re-measures on resize", async () => {
	const width = vi
		.spyOn(HTMLElement.prototype, "offsetWidth", "get")
		.mockReturnValue(300);
	const w = mountFilter({ filters: [], collapsed: false });
	const segments = w.get('[data-testid="state-filter-segments"]').element;
	const [observer] = FakeResizeObserver.instances;
	expect(observer.observed.has(segments)).toBe(true);
	expect(exposedWidth(w)).toBe(344);

	width.mockReturnValue(410);
	observer.fire();
	expect(exposedWidth(w)).toBe(454);
});

it("keeps the measured width while folded and re-observes when unfolded", async () => {
	const width = vi
		.spyOn(HTMLElement.prototype, "offsetWidth", "get")
		.mockReturnValue(250);
	const w = mountFilter({ filters: [], collapsed: false });
	const [observer] = FakeResizeObserver.instances;
	const first = w.get('[data-testid="state-filter-segments"]').element;

	await w.setProps({ collapsed: true });
	await flushPromises();
	expect(observer.observed.has(first)).toBe(false);
	expect(observer.observed.size).toBe(0);
	// Folded, a resize has nothing to measure and keeps the last width.
	width.mockReturnValue(999);
	observer.fire();
	expect(exposedWidth(w)).toBe(294);

	width.mockReturnValue(320);
	await w.setProps({ collapsed: false });
	await flushPromises();
	const again = w.get('[data-testid="state-filter-segments"]').element;
	expect(observer.observed.has(again)).toBe(true);
	expect(exposedWidth(w)).toBe(364);
});

it("opens the folded panel with checked rows and dims empty unselected states", async () => {
	const w = mountFilter({ filters: ["running", "paused"], collapsed: true });
	const toggle = w.get('[data-testid="filter-toggle"]');
	expect(toggle.classes()).toContain("border-blue-600");
	expect(w.get('[data-testid="filter-summary"]').text()).toBe("Filters · 2");

	await toggle.trigger("click");
	expect(toggle.attributes("aria-expanded")).toBe("true");
	const rows = w.findAll("#job-filter button[aria-pressed]");
	expect(rows).toHaveLength(6);
	const pressed = rows.filter((r) => r.attributes("aria-pressed") === "true");
	expect(pressed.map((r) => r.text())).toEqual(["Paused0", "Running2"]);
	// Selected rows show a check; others don't.
	expect(rows[2].findAll("svg")).toHaveLength(1);
	expect(rows[0].findAll("svg")).toHaveLength(0);
	// Scheduled is empty and unselected: dimmed. Paused is empty but on.
	expect(rows[0].classes()).toContain("text-gray-400");
	expect(rows[2].classes()).toContain("text-gray-700");
	expect(rows[1].classes()).toContain("text-gray-700");

	await rows[4].trigger("click");
	await w.get("#job-filter button:not([aria-pressed])").trigger("click");
	expect(w.emitted("toggle")).toEqual([["done"]]);
	expect(w.emitted("clear")).toHaveLength(1);

	await toggle.trigger("click");
	expect(w.find("#job-filter").exists()).toBe(false);
});

it("shows an idle Filters button without Clear or counts for null states", async () => {
	const w = mountFilter({
		filters: [],
		counts: { ...COUNTS, done: null },
		collapsed: true,
	});
	const toggle = w.get('[data-testid="filter-toggle"]');
	expect(toggle.classes()).toContain("border-gray-300");
	await toggle.trigger("click");
	expect(w.find("#job-filter button:not([aria-pressed])").exists()).toBe(false);
	expect(w.findAll("#job-filter button")[4].text()).toBe("Done");
});

it("closes on Escape and returns focus to the Filters button", async () => {
	const w = mountFilter({ filters: [], collapsed: true });
	const toggle = w.get('[data-testid="filter-toggle"]');
	// Escape while closed does nothing.
	await w.trigger("keydown", { key: "Escape" });
	expect(document.activeElement).not.toBe(toggle.element);

	await toggle.trigger("click");
	await w.get("#job-filter button").trigger("keydown", { key: "Escape" });
	expect(w.find("#job-filter").exists()).toBe(false);
	expect(document.activeElement).toBe(toggle.element);
});

it("closes on a pointerdown outside, not inside", async () => {
	const w = mountFilter({ filters: [], collapsed: true });
	await w.get('[data-testid="filter-toggle"]').trigger("click");

	w.get("#job-filter button").element.dispatchEvent(
		new Event("pointerdown", { bubbles: true }),
	);
	await nextTick();
	expect(w.find("#job-filter").exists()).toBe(true);

	const outside = document.createElement("div");
	document.body.append(outside);
	outside.dispatchEvent(new Event("pointerdown", { bubbles: true }));
	await nextTick();
	expect(w.find("#job-filter").exists()).toBe(false);
	// The toggle keeps focus only on Escape.
	expect(document.activeElement).not.toBe(
		w.get('[data-testid="filter-toggle"]').element,
	);
	outside.remove();
});

it("closes the panel when the control unfolds", async () => {
	const w = mountFilter({ filters: [], collapsed: true });
	await w.get('[data-testid="filter-toggle"]').trigger("click");
	await w.setProps({ collapsed: false });
	await w.setProps({ collapsed: true });
	expect(w.find("#job-filter").exists()).toBe(false);
	expect(
		w.get('[data-testid="filter-toggle"]').attributes("aria-expanded"),
	).toBe("false");
});

it("stops listening for outside pointers and disconnects on unmount", async () => {
	const remove = vi.spyOn(document, "removeEventListener");
	const w = mountFilter({ filters: [], collapsed: false });
	const [observer] = FakeResizeObserver.instances;
	wrappers.splice(wrappers.indexOf(w), 1);
	w.unmount();
	expect(remove).toHaveBeenCalledWith("pointerdown", expect.any(Function));
	expect(observer.disconnected).toBe(true);
});
