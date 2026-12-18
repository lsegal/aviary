// @vitest-environment happy-dom
import { describe, expect, it } from "vitest";
import {
	canStartPull,
	PULL_MAX,
	PULL_THRESHOLD,
	PullGesture,
	pullDistance,
} from "./pullToRefresh";

describe("pullDistance", () => {
	it("follows the finger with resistance up to a cap", () => {
		expect(pullDistance(-5)).toBe(0);
		expect(pullDistance(100)).toBe(50);
		expect(pullDistance(10_000)).toBe(PULL_MAX);
	});
});

describe("PullGesture", () => {
	it("refreshes when released past the threshold", () => {
		const g = new PullGesture();
		g.start(100, 100, true);
		expect(g.move(100, 105)).toBe(false);
		expect(g.move(102, 300)).toBe(true);
		expect(g.distance).toBeGreaterThanOrEqual(PULL_THRESHOLD);
		expect(g.end()).toBe(true);
		expect(g.phase).toBe("refreshing");
		g.start(100, 100, true);
		expect(g.phase).toBe("refreshing");
		g.done();
		expect(g.phase).toBe("idle");
		expect(g.distance).toBe(0);
	});

	it("snaps back below the threshold or when cancelled", () => {
		const g = new PullGesture();
		g.start(0, 0, true);
		g.move(0, 80);
		expect(g.phase).toBe("pulling");
		expect(g.end()).toBe(false);
		expect(g.phase).toBe("idle");
		expect(g.distance).toBe(0);
		g.start(0, 0, true);
		g.move(0, 400);
		expect(g.end(true)).toBe(false);
	});

	it("gives sideways and upward drags back to the page", () => {
		const g = new PullGesture();
		g.start(0, 0, true);
		expect(g.move(40, 20)).toBe(false);
		expect(g.move(40, 400)).toBe(false);
		expect(g.end()).toBe(false);
		g.start(0, 0, true);
		expect(g.move(0, -30)).toBe(false);
		expect(g.move(0, 400)).toBe(false);
	});

	it("ignores a release while already refreshing", () => {
		const g = new PullGesture();
		g.start(0, 0, true);
		g.move(0, 400);
		expect(g.end()).toBe(true);
		expect(g.end()).toBe(false);
		expect(g.phase).toBe("refreshing");
		expect(g.distance).toBe(PULL_THRESHOLD);
	});

	it("never pulls where the page may not", () => {
		const g = new PullGesture();
		g.start(0, 0, false);
		expect(g.move(0, 400)).toBe(false);
		expect(g.end()).toBe(false);
	});
});

describe("canStartPull", () => {
	function pane(html: string) {
		document.body.innerHTML = `<main id="root">${html}</main>`;
		return document.getElementById("root") as HTMLElement;
	}

	it("pulls with everything under the finger at its top", () => {
		const root = pane('<div id="list"><p id="row">row</p></div>');
		expect(canStartPull(document.getElementById("row"), root)).toBe(true);
	});

	it("does not pull mid-list", () => {
		const root = pane('<div id="list"><p id="row">row</p></div>');
		const list = document.getElementById("list") as HTMLElement;
		Object.defineProperty(list, "scrollTop", { value: 120 });
		expect(canStartPull(document.getElementById("row"), root)).toBe(false);
	});

	it("does not pull in dialogs, popovers, or fields", () => {
		const root = pane(
			'<div role="dialog"><p id="d">x</p></div><div data-radix-popper-content-wrapper><p id="p">x</p></div><textarea id="t"></textarea><div data-no-pull-refresh><p id="n">x</p></div>',
		);
		for (const id of ["d", "p", "t", "n"])
			expect(canStartPull(document.getElementById(id), root)).toBe(false);
	});

	it("does not pull with a field focused or text selected", () => {
		const root = pane('<input id="i" /><p id="row">some text</p>');
		const input = document.getElementById("i") as HTMLInputElement;
		input.focus();
		expect(canStartPull(document.getElementById("row"), root)).toBe(false);
		input.blur();
		const range = document.createRange();
		range.selectNodeContents(document.getElementById("row") as HTMLElement);
		document.getSelection()?.addRange(range);
		expect(canStartPull(document.getElementById("row"), root)).toBe(false);
		document.getSelection()?.removeAllRanges();
		expect(canStartPull(document.getElementById("row"), root)).toBe(true);
	});

	it("does not pull outside the pane", () => {
		const root = pane("");
		const outside = document.createElement("p");
		document.body.append(outside);
		expect(canStartPull(outside, root)).toBe(false);
	});

	it("does not pull when the walk up never reaches the pane", () => {
		pane('<p id="row">row</p>');
		const detached = document.createElement("main");
		detached.contains = () => true;
		expect(canStartPull(document.getElementById("row"), detached)).toBe(false);
	});
});
