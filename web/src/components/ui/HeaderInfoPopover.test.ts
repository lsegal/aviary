// @vitest-environment happy-dom
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { h } from "vue";
import { HOVER_CLOSE_MS } from "../../composables/useHoverPopover";
import { ALERT_DOT_CLS } from "../../lib/headerActions";
import HeaderInfoPopover from "./HeaderInfoPopover.vue";

enableAutoUnmount(afterEach);
afterEach(() => {
	vi.useRealTimers();
});

type Props = {
	alert?: string;
	label: string;
	testid: string;
	popoverTestid?: string;
	inline?: boolean;
};

function mountPopover(props: Partial<Props> = {}) {
	return mount(HeaderInfoPopover, {
		props: { label: "Instance details", testid: "info", ...props },
		slots: {
			icon: () => h("svg", { "data-testid": "slot-icon" }),
			// A focusable control, as the real popovers hold, gives Radix's
			// auto-focus a target inside the popover.
			default: () => h("button", { "data-testid": "slot-body" }, "Details"),
		},
		attachTo: document.body,
	});
}

const byTestId = (id: string) =>
	document.body.querySelector<HTMLElement>(`[data-testid="${id}"]`);

function trigger() {
	const el = byTestId("info");
	if (!el) throw new Error("trigger not rendered");
	return el;
}

// Fake only the hover-close timer: a faked clock would stamp events before
// Vue attached the popover's listeners, and Vue drops such events.
function useCloseTimers() {
	vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] });
}

function pointer(el: Element, type: string, pointerType = "mouse") {
	const event = new PointerEvent(type, { bubbles: true, pointerType });
	el.dispatchEvent(event);
}

describe("HeaderInfoPopover", () => {
	it("renders an icon trigger named by its label, with the popover closed", () => {
		mountPopover();

		const button = trigger();
		expect(button.tagName).toBe("BUTTON");
		expect(button.getAttribute("type")).toBe("button");
		expect(button.getAttribute("aria-label")).toBe("Instance details");
		expect(button.getAttribute("aria-describedby")).toBeNull();
		expect(button.classList.contains("h-6")).toBe(true);
		expect(button.classList.contains("w-6")).toBe(true);
		expect(button.querySelector('[data-testid="slot-icon"]')).not.toBeNull();
		expect(byTestId("info-alert")).toBeNull();
		expect(byTestId("info-popover")).toBeNull();
	});

	it("names an inline trigger by its text rather than the label", () => {
		mountPopover({ inline: true });

		const button = trigger();
		expect(button.getAttribute("aria-label")).toBeNull();
		expect(button.classList.contains("whitespace-nowrap")).toBe(true);
		expect(button.classList.contains("h-6")).toBe(false);
	});

	it("marks an alert with a dot and reads it as the trigger's description", () => {
		mountPopover({ alert: "Watch is offline" });

		const button = trigger();
		const dot = byTestId("info-alert");
		expect(dot).not.toBeNull();
		expect(dot?.getAttribute("aria-hidden")).toBe("true");
		for (const cls of ALERT_DOT_CLS.split(/\s+/).filter(Boolean))
			expect(dot?.classList.contains(cls)).toBe(true);
		const describedBy = button.getAttribute("aria-describedby");
		expect(describedBy).toBeTruthy();
		const description = document.getElementById(describedBy as string);
		expect(description?.textContent).toBe("Watch is offline");
		expect(description?.classList.contains("sr-only")).toBe(true);
	});

	it("opens a labelled popover with the slot's contents on click", async () => {
		mountPopover();

		trigger().click();
		await flushPromises();

		const popover = byTestId("info-popover");
		expect(popover).not.toBeNull();
		expect(popover?.getAttribute("aria-label")).toBe("Instance details");
		expect(
			popover?.querySelector('[data-testid="slot-body"]')?.textContent,
		).toBe("Details");
		expect(trigger().getAttribute("aria-expanded")).toBe("true");

		trigger().click();
		await flushPromises();
		expect(byTestId("info-popover")).toBeNull();
	});

	it("uses a custom popover test ID when given", async () => {
		mountPopover({ popoverTestid: "custom-popover" });

		trigger().click();
		await flushPromises();

		expect(byTestId("custom-popover")).not.toBeNull();
		expect(byTestId("info-popover")).toBeNull();
	});

	it("emits escapeKeyDown and closes on Esc", async () => {
		const wrapper = mountPopover();
		trigger().click();
		await flushPromises();

		const popover = byTestId("info-popover") as HTMLElement;
		popover.dispatchEvent(
			new KeyboardEvent("keydown", {
				key: "Escape",
				bubbles: true,
				cancelable: true,
			}),
		);
		await flushPromises();

		const emitted = wrapper.emitted<[KeyboardEvent]>("escapeKeyDown") ?? [];
		expect(emitted).toHaveLength(1);
		expect(emitted[0]?.[0]?.key).toBe("Escape");
		expect(byTestId("info-popover")).toBeNull();
	});

	it("stays open on Esc when the listener prevents the default", async () => {
		mount(HeaderInfoPopover, {
			props: {
				label: "Instance details",
				testid: "info",
				onEscapeKeyDown: (e: KeyboardEvent) => e.preventDefault(),
			},
			slots: { default: () => h("button", "Details") },
			attachTo: document.body,
		});
		trigger().click();
		await flushPromises();

		(byTestId("info-popover") as HTMLElement).dispatchEvent(
			new KeyboardEvent("keydown", {
				key: "Escape",
				bubbles: true,
				cancelable: true,
			}),
		);
		await flushPromises();

		expect(byTestId("info-popover")).not.toBeNull();
	});

	it("shows the popover as a tooltip while a mouse hovers the trigger", async () => {
		useCloseTimers();
		mountPopover();

		pointer(trigger(), "pointerenter");
		await flushPromises();
		expect(byTestId("info-popover")).not.toBeNull();
		expect(trigger().getAttribute("aria-expanded")).toBe("true");

		pointer(trigger(), "pointerleave");
		await flushPromises();
		expect(byTestId("info-popover")).not.toBeNull();

		vi.advanceTimersByTime(HOVER_CLOSE_MS);
		await flushPromises();
		expect(byTestId("info-popover")).toBeNull();
	});

	it("does not open on a touch pointer entering the trigger", async () => {
		mountPopover();

		pointer(trigger(), "pointerenter", "touch");
		await flushPromises();

		expect(byTestId("info-popover")).toBeNull();
	});

	it("keeps the tooltip open while the pointer moves into the popover", async () => {
		useCloseTimers();
		mountPopover();
		pointer(trigger(), "pointerenter");
		await flushPromises();

		pointer(trigger(), "pointerleave");
		pointer(byTestId("info-popover") as HTMLElement, "pointerenter");
		vi.advanceTimersByTime(HOVER_CLOSE_MS);
		await flushPromises();
		expect(byTestId("info-popover")).not.toBeNull();

		pointer(byTestId("info-popover") as HTMLElement, "pointerleave");
		vi.advanceTimersByTime(HOVER_CLOSE_MS);
		await flushPromises();
		expect(byTestId("info-popover")).toBeNull();
	});

	it("pins a hovered popover open once the pointer presses inside it", async () => {
		useCloseTimers();
		mountPopover();
		pointer(trigger(), "pointerenter");
		await flushPromises();

		const popover = byTestId("info-popover") as HTMLElement;
		pointer(popover, "pointerdown");
		pointer(popover, "pointerleave");
		vi.advanceTimersByTime(HOVER_CLOSE_MS * 2);
		await flushPromises();

		expect(byTestId("info-popover")).not.toBeNull();
	});

	it("pins a hovered tooltip open when the trigger is clicked", async () => {
		useCloseTimers();
		mountPopover();
		pointer(trigger(), "pointerenter");
		await flushPromises();

		pointer(trigger(), "pointerdown");
		trigger().click();
		await flushPromises();
		expect(byTestId("info-popover")).not.toBeNull();

		pointer(trigger(), "pointerleave");
		vi.advanceTimersByTime(HOVER_CLOSE_MS * 2);
		await flushPromises();
		expect(byTestId("info-popover")).not.toBeNull();
	});
});
