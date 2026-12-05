// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";
import { useToasts } from "../../composables/useToasts";
import ToastStack from "./ToastStack.vue";

let wrapper: VueWrapper | undefined;

function mountStack() {
	wrapper = mount(ToastStack);
	return wrapper;
}

beforeEach(() => {
	vi.useFakeTimers();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	// The toast stack is module-level state shared by the whole app.
	const { toasts } = useToasts();
	toasts.value = [];
	vi.useRealTimers();
	vi.restoreAllMocks();
});

describe("ToastStack", () => {
	it("renders an empty polite live region when there are no toasts", () => {
		const w = mountStack();
		expect(w.get("[aria-live]").attributes("aria-live")).toBe("polite");
		expect(w.findAll("[data-testid='toast']")).toHaveLength(0);
	});

	it("shows a plain info toast as a status message", async () => {
		const w = mountStack();
		useToasts().show("Saved settings");
		await nextTick();

		const toast = w.get("[data-testid='toast']");
		expect(toast.attributes("role")).toBe("status");
		expect(toast.attributes("data-tone")).toBe("info");
		expect(toast.text()).toContain("Saved settings");
		expect(toast.classes()).toContain("bg-white");
		expect(toast.findAll("button")).toHaveLength(1);
	});

	it("shows an error toast as an alert with the error styling", async () => {
		const w = mountStack();
		useToasts().show("Could not save", "error");
		await nextTick();

		const toast = w.get("[data-testid='toast']");
		expect(toast.attributes("role")).toBe("alert");
		expect(toast.attributes("data-tone")).toBe("error");
		expect(toast.classes()).toContain("bg-red-50");
	});

	it("shows a title over its body and uses a custom test id", async () => {
		const w = mountStack();
		useToasts().show("fallback", "info", {
			title: "Job finished",
			body: "Agent completed the task",
			testId: "notification-toast",
		});
		await nextTick();

		const toast = w.get("[data-testid='notification-toast']");
		expect(toast.text()).toContain("Job finished");
		expect(toast.text()).toContain("Agent completed the task");
		expect(toast.text()).not.toContain("fallback");
	});

	it("shows a titled toast without a body", async () => {
		const w = mountStack();
		useToasts().show("fallback", "info", { title: "Only a title" });
		await nextTick();

		const toast = w.get("[data-testid='toast']");
		expect(toast.text()).toBe("Only a title");
	});

	it("runs a clickable toast's action and dismisses it", async () => {
		const onClick = vi.fn();
		const w = mountStack();
		useToasts().show("Open job", "info", {
			title: "Job failed",
			body: "See the log",
			onClick,
		});
		await nextTick();

		const buttons = w.get("[data-testid='toast']").findAll("button");
		expect(buttons).toHaveLength(2);
		expect(buttons[0].text()).toContain("Job failed");
		expect(buttons[0].text()).toContain("See the log");
		await buttons[0].trigger("click");

		expect(onClick).toHaveBeenCalledOnce();
		expect(w.findAll("[data-testid='toast']")).toHaveLength(0);
	});

	it("falls back to the message on a clickable toast without a title", async () => {
		const w = mountStack();
		useToasts().show("Open the board", "info", { onClick: () => {} });
		await nextTick();

		const action = w.get("[data-testid='toast']").findAll("button")[0];
		expect(action.text()).toBe("Open the board");
	});

	it("dismisses only the toast whose Dismiss button is clicked", async () => {
		const w = mountStack();
		const { show } = useToasts();
		show("First");
		show("Second");
		await nextTick();

		const toasts = w.findAll("[data-testid='toast']");
		expect(toasts).toHaveLength(2);
		await toasts[0].get("button[aria-label='Dismiss']").trigger("click");

		const remaining = w.findAll("[data-testid='toast']");
		expect(remaining).toHaveLength(1);
		expect(remaining[0].text()).toContain("Second");
	});

	it("removes a toast after its timeout", async () => {
		const w = mountStack();
		useToasts().show("Temporary");
		await nextTick();
		expect(w.findAll("[data-testid='toast']")).toHaveLength(1);

		vi.advanceTimersByTime(6_000);
		await nextTick();
		expect(w.findAll("[data-testid='toast']")).toHaveLength(0);
	});
});
