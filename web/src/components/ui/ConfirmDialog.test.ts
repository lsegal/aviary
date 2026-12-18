// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import ConfirmDialog from "./ConfirmDialog.vue";

// radix-vue's AlertDialog parts are replaced with plain elements. The root
// renders only while open and provides a dismiss callback that emits
// update:open false, the way radix-vue does for Cancel clicks and Escape.
// The content stub exposes an Escape trigger that lets its
// escape-key-down listener veto the dismissal with preventDefault.
vi.mock("radix-vue", async () => {
	const { defineComponent, h } = await import("vue");
	const { radixDialogParts, useStubDismiss } = await import(
		"../../test/radixStubs"
	);
	return {
		...radixDialogParts("AlertDialog"),
		// Offers a press-escape button so tests can veto Escape.
		AlertDialogContent: defineComponent({
			name: "AlertDialogContent",
			inheritAttrs: false,
			emits: ["escapeKeyDown"],
			setup(_, { slots, attrs, emit }) {
				const dismiss = useStubDismiss();
				const pressEscape = () => {
					const event = new KeyboardEvent("keydown", {
						key: "Escape",
						cancelable: true,
					});
					emit("escapeKeyDown", event);
					if (!event.defaultPrevented) dismiss();
				};
				return () =>
					h("div", attrs, [
						h("button", {
							type: "button",
							"data-testid": "press-escape",
							onClick: pressEscape,
						}),
						slots.default?.(),
					]);
			},
		}),
	};
});

let wrapper: VueWrapper | undefined;

type Props = Partial<InstanceType<typeof ConfirmDialog>["$props"]>;

function mountDialog(
	props: Props = {},
	description = "This cannot be undone.",
) {
	wrapper = mount(ConfirmDialog, {
		props: {
			open: true,
			title: "Delete agent?",
			action: () => undefined,
			...props,
		},
		slots: { default: description },
	});
	return wrapper;
}

function deferred() {
	let resolve!: () => void;
	let reject!: (e: unknown) => void;
	const promise = new Promise<void>((res, rej) => {
		resolve = res;
		reject = rej;
	});
	return { promise, resolve, reject };
}

const buttons = (w: VueWrapper) => {
	const all = w
		.findAll("button")
		.filter((b) => b.attributes("data-testid") !== "press-escape");
	return { cancel: all[0], confirm: all[1] };
};

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("ConfirmDialog", () => {
	it("renders nothing while closed", () => {
		const w = mountDialog({ open: false });
		expect(w.find('[data-testid="dialog-root"]').exists()).toBe(false);
		expect(w.text()).toBe("");
	});

	it("renders the title, description slot and default labels", () => {
		const w = mountDialog();
		expect(w.get("h2").text()).toBe("Delete agent?");
		expect(w.text()).toContain("This cannot be undone.");
		const { cancel, confirm } = buttons(w);
		expect(cancel.text()).toBe("Cancel");
		expect(confirm.text()).toBe("Confirm");
		expect(confirm.attributes("disabled")).toBeUndefined();
		expect(confirm.attributes("aria-busy")).toBe("false");
		expect(w.find('[role="alert"]').exists()).toBe(false);
	});

	it("uses the red danger style by default and blue when danger is false", async () => {
		const w = mountDialog();
		expect(buttons(w).confirm.classes()).toContain("bg-red-600");
		expect(buttons(w).confirm.classes()).not.toContain("bg-blue-600");
		await w.setProps({ danger: false });
		expect(buttons(w).confirm.classes()).toContain("bg-blue-600");
		expect(buttons(w).confirm.classes()).not.toContain("bg-red-600");
	});

	it("renders custom labels and derives test IDs from testId", () => {
		const w = mountDialog({
			testId: "delete-agent",
			confirmLabel: "Delete",
			cancelLabel: "Keep",
		});
		expect(w.find('[data-testid="delete-agent"]').exists()).toBe(true);
		expect(w.get('[data-testid="delete-agent-confirm"]').text()).toBe("Delete");
		expect(w.get('[data-testid="delete-agent-cancel"]').text()).toBe("Keep");
	});

	it("omits derived test IDs when testId is not set", () => {
		const w = mountDialog();
		const { cancel, confirm } = buttons(w);
		expect(cancel.attributes("data-testid")).toBeUndefined();
		expect(confirm.attributes("data-testid")).toBeUndefined();
	});

	it("runs action and closes once it resolves, showing busyLabel while pending", async () => {
		const pending = deferred();
		const action = vi.fn(() => pending.promise);
		const w = mountDialog({ action, testId: "dlg", busyLabel: "Deleting…" });

		await w.get('[data-testid="dlg-confirm"]').trigger("click");
		expect(action).toHaveBeenCalledTimes(1);
		const confirm = w.get('[data-testid="dlg-confirm"]');
		expect(confirm.text()).toBe("Deleting…");
		expect(confirm.attributes("disabled")).toBeDefined();
		expect(confirm.attributes("aria-busy")).toBe("true");
		expect(
			w.get('[data-testid="dlg-cancel"]').attributes("disabled"),
		).toBeDefined();
		expect(w.emitted("update:open")).toBeUndefined();

		pending.resolve();
		await flushPromises();
		expect(w.emitted("update:open")).toEqual([[false]]);
		expect(w.emitted("cancel")).toBeUndefined();
		expect(w.get('[data-testid="dlg-confirm"]').text()).toBe("Confirm");
		expect(
			w.get('[data-testid="dlg-confirm"]').attributes("disabled"),
		).toBeUndefined();
	});

	it("shows the default busy label while action is pending", async () => {
		const pending = deferred();
		const w = mountDialog({ action: () => pending.promise });
		await buttons(w).confirm.trigger("click");
		expect(buttons(w).confirm.text()).toBe("Working…");
		pending.resolve();
		await flushPromises();
	});

	it("shows a rejected action's error and stays open", async () => {
		const w = mountDialog({
			testId: "dlg",
			action: () => Promise.reject(new Error("permission denied")),
		});
		await w.get('[data-testid="dlg-confirm"]').trigger("click");
		await flushPromises();

		const alert = w.get('[role="alert"]');
		expect(alert.text()).toBe("permission denied");
		expect(alert.attributes("data-testid")).toBe("dlg-error");
		expect(w.emitted("update:open")).toBeUndefined();
		expect(w.get('[data-testid="dlg-confirm"]').text()).toBe("Confirm");
		expect(
			w.get('[data-testid="dlg-confirm"]').attributes("disabled"),
		).toBeUndefined();
	});

	it("stringifies a non-Error thrown by action", async () => {
		const w = mountDialog({
			action: () => {
				throw "quota exceeded";
			},
		});
		await buttons(w).confirm.trigger("click");
		await flushPromises();
		expect(w.get('[role="alert"]').text()).toBe("quota exceeded");
		expect(w.get('[role="alert"]').attributes("data-testid")).toBeUndefined();
	});

	it("clears a previous error when confirming again", async () => {
		const action = vi
			.fn<() => Promise<void>>()
			.mockRejectedValueOnce(new Error("first try failed"))
			.mockResolvedValueOnce(undefined);
		const w = mountDialog({ action });
		await buttons(w).confirm.trigger("click");
		await flushPromises();
		expect(w.find('[role="alert"]').exists()).toBe(true);

		await buttons(w).confirm.trigger("click");
		expect(w.find('[role="alert"]').exists()).toBe(false);
		await flushPromises();
		expect(w.emitted("update:open")).toEqual([[false]]);
	});

	it("emits update:open false and cancel when cancelled", async () => {
		const action = vi.fn();
		const w = mountDialog({ action, testId: "dlg" });
		await w.get('[data-testid="dlg-cancel"]').trigger("click");
		expect(w.emitted("update:open")).toEqual([[false]]);
		expect(w.emitted("cancel")).toEqual([[]]);
		expect(action).not.toHaveBeenCalled();
	});

	it("closes on Escape when idle", async () => {
		const w = mountDialog();
		await w.get('[data-testid="press-escape"]').trigger("click");
		expect(w.emitted("update:open")).toEqual([[false]]);
		expect(w.emitted("cancel")).toEqual([[]]);
	});

	it("ignores Escape and dismissal while the action is pending", async () => {
		const pending = deferred();
		const w = mountDialog({ action: () => pending.promise, testId: "dlg" });
		await w.get('[data-testid="dlg-confirm"]').trigger("click");

		await w.get('[data-testid="press-escape"]').trigger("click");
		expect(w.emitted("update:open")).toBeUndefined();
		expect(w.emitted("cancel")).toBeUndefined();

		// A dismissal that bypasses the disabled Cancel button is still ignored.
		w.findComponent({ name: "AlertDialogRoot" }).vm.$emit("update:open", false);
		expect(w.emitted("update:open")).toBeUndefined();
		expect(w.emitted("cancel")).toBeUndefined();

		pending.resolve();
		await flushPromises();
		expect(w.emitted("update:open")).toEqual([[false]]);
		expect(w.emitted("cancel")).toBeUndefined();
	});

	it("ignores the root opening itself", async () => {
		const w = mountDialog();
		w.findComponent({ name: "AlertDialogRoot" }).vm.$emit("update:open", true);
		expect(w.emitted("update:open")).toBeUndefined();
		expect(w.emitted("cancel")).toBeUndefined();
	});

	it("renders no alternate button without alternateAction", () => {
		const w = mountDialog({ testId: "dlg", alternateLabel: "Archive" });
		expect(w.find('[data-testid="dlg-alternate"]').exists()).toBe(false);
		expect(w.text()).not.toContain("Archive");
	});

	it("runs alternateAction instead of action and closes once it resolves", async () => {
		const pending = deferred();
		const action = vi.fn();
		const alternateAction = vi.fn(() => pending.promise);
		const w = mountDialog({
			action,
			alternateAction,
			alternateLabel: "Archive",
			busyLabel: "Archiving…",
			testId: "dlg",
		});
		const alternate = w.get('[data-testid="dlg-alternate"]');
		expect(alternate.text()).toBe("Archive");
		expect(alternate.attributes("disabled")).toBeUndefined();

		await alternate.trigger("click");
		expect(alternateAction).toHaveBeenCalledTimes(1);
		expect(action).not.toHaveBeenCalled();
		expect(
			w.get('[data-testid="dlg-alternate"]').attributes("disabled"),
		).toBeDefined();
		expect(w.get('[data-testid="dlg-confirm"]').text()).toBe("Archiving…");
		expect(w.emitted("update:open")).toBeUndefined();

		pending.resolve();
		await flushPromises();
		expect(w.emitted("update:open")).toEqual([[false]]);
		expect(w.emitted("cancel")).toBeUndefined();
		expect(
			w.get('[data-testid="dlg-alternate"]').attributes("disabled"),
		).toBeUndefined();
	});

	it("shows a failed alternateAction's error and stays open", async () => {
		const w = mountDialog({
			alternateAction: () => Promise.reject(new Error("archive failed")),
			alternateLabel: "Archive",
		});
		const alternate = w.findAll("button").find((b) => b.text() === "Archive");
		expect(alternate?.attributes("data-testid")).toBeUndefined();
		await alternate?.trigger("click");
		await flushPromises();
		expect(w.get('[role="alert"]').text()).toBe("archive failed");
		expect(w.emitted("update:open")).toBeUndefined();
	});

	it("clears the error when the dialog reopens", async () => {
		const w = mountDialog({
			action: () => Promise.reject(new Error("network down")),
		});
		await buttons(w).confirm.trigger("click");
		await flushPromises();
		expect(w.get('[role="alert"]').text()).toBe("network down");

		await w.setProps({ open: false });
		expect(w.find('[role="alert"]').exists()).toBe(false);
		await w.setProps({ open: true });
		expect(w.find('[role="alert"]').exists()).toBe(false);
		expect(buttons(w).confirm.text()).toBe("Confirm");
	});
});
