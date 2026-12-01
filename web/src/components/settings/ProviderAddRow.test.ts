// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import ProviderAddRow from "./ProviderAddRow.vue";

const options = [
	{ key: "anthropic", label: "Anthropic (API Key)" },
	{ key: "openai", label: "OpenAI (OAuth)" },
	{ key: "ollama", label: "Ollama" },
	{ key: "gemini", label: "Gemini (API Key)" },
	{ key: "copilot", label: "GitHub Copilot (OAuth)" },
];

let wrapper: VueWrapper | null = null;

function mountRow() {
	wrapper = mount(ProviderAddRow, {
		props: { options },
		attachTo: document.body,
	});
	return wrapper;
}

async function openRow() {
	const w = mountRow();
	await w.get('[data-testid="provider-add-row"]').trigger("click");
	await flushPromises();
	return w;
}

function tiles(w: VueWrapper) {
	return w.findAll("[data-kind]");
}

function focusedKind() {
	return (document.activeElement as HTMLElement | null)?.dataset.kind;
}

function stubColumns(count: number) {
	vi.spyOn(window, "getComputedStyle").mockReturnValue({
		gridTemplateColumns: Array(count).fill("100px").join(" "),
	} as CSSStyleDeclaration);
}

async function press(w: VueWrapper, key: string) {
	const event = new KeyboardEvent("keydown", {
		key,
		bubbles: true,
		cancelable: true,
	});
	(document.activeElement ?? w.element).dispatchEvent(event);
	await flushPromises();
	return event;
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	vi.restoreAllMocks();
	document.body.innerHTML = "";
});

describe("ProviderAddRow", () => {
	it("starts collapsed with only the add button", () => {
		const w = mountRow();
		const toggle = w.get('[data-testid="provider-add-row"]');
		expect(toggle.text()).toBe("+ Add provider");
		expect(toggle.attributes("aria-expanded")).toBe("false");
		expect(w.find("#provider-add-kinds").exists()).toBe(false);
	});

	it("expands into tiles that split 'Name (kind)' labels and focuses the first tile", async () => {
		const w = await openRow();
		expect(w.find('[data-testid="provider-add-row"]').exists()).toBe(false);
		const rendered = tiles(w).map((tile) =>
			tile.findAll("span").map((span) => span.text()),
		);
		expect(rendered).toEqual([
			["Anthropic", "API Key"],
			["OpenAI", "OAuth"],
			["Ollama"],
			["Gemini", "API Key"],
			["GitHub Copilot", "OAuth"],
		]);
		expect(tiles(w).map((tile) => tile.attributes("data-kind"))).toEqual(
			options.map((opt) => opt.key),
		);
		expect(focusedKind()).toBe("anthropic");
	});

	it("emits select and collapses without restoring focus when a tile is chosen", async () => {
		const w = await openRow();
		await tiles(w)[1].trigger("click");
		await flushPromises();
		expect(w.emitted("select")).toEqual([["openai"]]);
		const toggle = w.get('[data-testid="provider-add-row"]');
		expect(document.activeElement).not.toBe(toggle.element);
	});

	it("collapses and refocuses the toggle on Cancel", async () => {
		const w = await openRow();
		await w.get('[data-testid="provider-add-close"]').trigger("click");
		await flushPromises();
		const toggle = w.get('[data-testid="provider-add-row"]');
		expect(document.activeElement).toBe(toggle.element);
		expect(w.emitted("select")).toBeUndefined();
	});

	it("collapses and refocuses the toggle on Escape", async () => {
		const w = await openRow();
		const event = await press(w, "Escape");
		expect(event.defaultPrevented).toBe(true);
		const toggle = w.get('[data-testid="provider-add-row"]');
		expect(document.activeElement).toBe(toggle.element);
	});

	it("moves by one tile with Left/Right and stops at the ends", async () => {
		const w = await openRow();
		const right = await press(w, "ArrowRight");
		expect(right.defaultPrevented).toBe(true);
		expect(focusedKind()).toBe("openai");
		await press(w, "ArrowLeft");
		expect(focusedKind()).toBe("anthropic");
		await press(w, "ArrowLeft");
		expect(focusedKind()).toBe("anthropic");
	});

	it("moves by the grid column count with Up/Down and clamps to bounds", async () => {
		const w = await openRow();
		stubColumns(3);
		await press(w, "ArrowDown");
		expect(focusedKind()).toBe("gemini");
		await press(w, "ArrowDown");
		expect(focusedKind()).toBe("copilot");
		await press(w, "ArrowUp");
		expect(focusedKind()).toBe("openai");
		await press(w, "ArrowUp");
		expect(focusedKind()).toBe("anthropic");
		expect(window.getComputedStyle).toHaveBeenCalled();
	});

	it("jumps to the first and last tile with Home/End", async () => {
		const w = await openRow();
		await press(w, "End");
		expect(focusedKind()).toBe("copilot");
		await press(w, "Home");
		expect(focusedKind()).toBe("anthropic");
	});

	it("ignores unrelated keys and keys pressed off the tiles", async () => {
		const w = await openRow();
		const other = await press(w, "a");
		expect(other.defaultPrevented).toBe(false);
		expect(focusedKind()).toBe("anthropic");

		const cancel = w.get('[data-testid="provider-add-close"]')
			.element as HTMLButtonElement;
		cancel.focus();
		const arrow = await press(w, "ArrowRight");
		expect(arrow.defaultPrevented).toBe(false);
		expect(document.activeElement).toBe(cancel);
	});

	it("collapses on a pointerdown outside but not inside", async () => {
		const w = await openRow();
		tiles(w)[0].element.dispatchEvent(
			new Event("pointerdown", { bubbles: true }),
		);
		await flushPromises();
		expect(w.find("#provider-add-kinds").exists()).toBe(true);

		const outside = document.createElement("div");
		document.body.appendChild(outside);
		outside.dispatchEvent(new Event("pointerdown", { bubbles: true }));
		await flushPromises();
		expect(w.find("#provider-add-kinds").exists()).toBe(false);
		expect(w.find('[data-testid="provider-add-row"]').exists()).toBe(true);
		expect(w.emitted("select")).toBeUndefined();
	});

	it("stops listening for outside clicks after unmount", async () => {
		const remove = vi.spyOn(document, "removeEventListener");
		const w = mountRow();
		w.unmount();
		wrapper = null;
		expect(remove).toHaveBeenCalledWith("pointerdown", expect.any(Function));
	});
});
