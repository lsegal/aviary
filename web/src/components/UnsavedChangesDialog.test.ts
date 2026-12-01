// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { leavePrompt } from "../composables/useUnsavedChanges";
import UnsavedChangesDialog from "./UnsavedChangesDialog.vue";

// #1976: the dialog opens while a navigation waits on leavePrompt and answers
// it: Leave resolves true, while Stay, Escape or closing resolve false.

let wrapper: VueWrapper | undefined;

function dialog(): HTMLElement | null {
	return document.body.querySelector('[data-testid="unsaved-changes-dialog"]');
}

function button(label: string): HTMLButtonElement {
	const found = [...document.body.querySelectorAll("button")].find(
		(b) => b.textContent?.trim() === label,
	);
	if (!found) throw new Error(`no ${label} button`);
	return found;
}

/** Mounts the dialog with a pending prompt and returns its resolver. */
async function openWithPrompt() {
	const resolve = vi.fn<(leave: boolean) => void>();
	wrapper = mount(UnsavedChangesDialog, { attachTo: document.body });
	leavePrompt.value = resolve;
	await flushPromises();
	return resolve;
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	leavePrompt.value = null;
	document.body.innerHTML = "";
});

describe("UnsavedChangesDialog", () => {
	it("stays closed while no navigation is waiting", async () => {
		wrapper = mount(UnsavedChangesDialog, { attachTo: document.body });
		await flushPromises();

		expect(dialog()).toBeNull();
		expect(document.body.textContent).not.toContain("unsaved changes");
	});

	it("asks before leaving when a navigation is waiting", async () => {
		await openWithPrompt();

		const content = dialog();
		expect(content).not.toBeNull();
		expect(content?.textContent).toContain("Unsaved changes");
		expect(content?.textContent).toContain(
			"You have unsaved changes. Leave this page?",
		);
		expect(button("Stay")).toBeTruthy();
		expect(button("Leave")).toBeTruthy();
	});

	it("leaves when Leave is clicked", async () => {
		const resolve = await openWithPrompt();

		button("Leave").click();
		await flushPromises();

		expect(resolve).toHaveBeenCalledOnce();
		expect(resolve).toHaveBeenCalledWith(true);
		expect(leavePrompt.value).toBeNull();
		expect(dialog()).toBeNull();
	});

	it("stays when Stay is clicked", async () => {
		const resolve = await openWithPrompt();

		button("Stay").click();
		await flushPromises();

		expect(resolve).toHaveBeenCalledOnce();
		expect(resolve).toHaveBeenCalledWith(false);
		expect(leavePrompt.value).toBeNull();
		expect(dialog()).toBeNull();
	});

	it("stays when Escape closes the dialog", async () => {
		const resolve = await openWithPrompt();

		dialog()?.dispatchEvent(
			new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
		);
		await flushPromises();

		expect(resolve).toHaveBeenCalledOnce();
		expect(resolve).toHaveBeenCalledWith(false);
		expect(leavePrompt.value).toBeNull();
		expect(dialog()).toBeNull();
	});

	it("closes without answering again when the prompt is cleared elsewhere", async () => {
		const resolve = await openWithPrompt();

		leavePrompt.value = null;
		await flushPromises();

		expect(dialog()).toBeNull();
		expect(resolve).not.toHaveBeenCalled();
	});
});
