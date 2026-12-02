// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import DisableTokenAuthToggle from "./DisableTokenAuthToggle.vue";

let wrapper: VueWrapper | null = null;

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
});

function mountToggle(props: {
	modelValue: boolean;
	externalAccess?: boolean;
	noTls?: boolean;
}) {
	wrapper = mount(DisableTokenAuthToggle, {
		props,
		attachTo: document.body,
	});
	return wrapper;
}

function checkbox(w: VueWrapper) {
	return w.get<HTMLInputElement>('[data-testid="disable-token-auth"]');
}

function modal() {
	return document.querySelector<HTMLElement>(
		'[data-testid="disable-token-auth-modal"]',
	);
}

function extraRisk() {
	return document.querySelector<HTMLElement>(
		'[data-testid="disable-token-auth-extra-risk"]',
	);
}

async function openModal(w: VueWrapper) {
	await checkbox(w).trigger("click");
	await flushPromises();
}

describe("DisableTokenAuthToggle", () => {
	it("renders the checkbox reflecting modelValue with the modal closed", () => {
		const off = mountToggle({ modelValue: false });
		expect(checkbox(off).element.checked).toBe(false);
		expect(off.text()).toContain("Disable token authentication");
		expect(modal()).toBeNull();
		off.unmount();

		const on = mountToggle({ modelValue: true });
		expect(checkbox(on).element.checked).toBe(true);
	});

	it("asks for confirmation before disabling token authentication", async () => {
		const w = mountToggle({ modelValue: false });
		await openModal(w);

		expect(checkbox(w).element.checked).toBe(false);
		expect(w.emitted("update:modelValue")).toBeUndefined();
		const dialog = modal();
		expect(dialog).not.toBeNull();
		expect(dialog?.textContent).toContain("Disable token authentication?");
		expect(dialog?.textContent).toContain(
			"anyone who can reach the service can use it without a token",
		);
		expect(extraRisk()).toBeNull();
	});

	it("emits true and closes the modal on confirm", async () => {
		const w = mountToggle({ modelValue: false });
		await openModal(w);

		document
			.querySelector<HTMLButtonElement>(
				'[data-testid="disable-token-auth-modal-confirm"]',
			)
			?.click();
		await flushPromises();

		expect(w.emitted("update:modelValue")).toEqual([[true]]);
		expect(modal()).toBeNull();
	});

	it("emits nothing and closes the modal on cancel", async () => {
		const w = mountToggle({ modelValue: false });
		await openModal(w);

		document
			.querySelector<HTMLButtonElement>(
				'[data-testid="disable-token-auth-modal-cancel"]',
			)
			?.click();
		await flushPromises();

		expect(w.emitted("update:modelValue")).toBeUndefined();
		expect(modal()).toBeNull();
		expect(checkbox(w).element.checked).toBe(false);
	});

	it("re-enables token authentication immediately without a modal", async () => {
		const w = mountToggle({ modelValue: true });
		await openModal(w);

		expect(w.emitted("update:modelValue")).toEqual([[false]]);
		expect(modal()).toBeNull();
	});

	it.each([
		{
			externalAccess: true,
			noTls: true,
			text: "This server is exposed externally and serves plain HTTP.",
		},
		{
			externalAccess: true,
			noTls: false,
			text: "This server is exposed externally.",
		},
		{
			externalAccess: false,
			noTls: true,
			text: "This server serves plain HTTP.",
		},
	])(
		"warns about extra risk (externalAccess=$externalAccess, noTls=$noTls)",
		async ({ externalAccess, noTls, text }) => {
			const w = mountToggle({ modelValue: false, externalAccess, noTls });
			await openModal(w);

			expect(extraRisk()?.textContent?.trim()).toBe(text);
		},
	);
});
