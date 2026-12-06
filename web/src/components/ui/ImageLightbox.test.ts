// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";
import ImageLightbox, { type LightboxImage } from "./ImageLightbox.vue";

const images: LightboxImage[] = [
	{ src: "/a.png", alt: "First" },
	{ src: "/b.png", alt: "Second" },
	{ src: "/c.png", alt: "Third" },
];

let wrapper: VueWrapper | undefined;
let opener: HTMLButtonElement | undefined;

/** Mounts a v-model-style lightbox that feeds update:index back into its props. */
function mountLightbox(list: LightboxImage[], index: number | null) {
	const w = mount(ImageLightbox, {
		attachTo: document.body,
		props: {
			images: list,
			index,
			"onUpdate:index": (value: number | null) => {
				void w.setProps({ index: value });
			},
		},
	});
	wrapper = w;
	return w;
}

function emitted(w: VueWrapper) {
	return (w.emitted("update:index") ?? []).map(([value]) => value);
}

function dialog() {
	return document.querySelector<HTMLElement>("[data-testid='image-preview']");
}

function button(label: string) {
	const el = document.querySelector<HTMLButtonElement>(
		`button[aria-label='${label}']`,
	);
	if (!el) throw new Error(`no ${label} button`);
	return el;
}

function press(key: string, init: KeyboardEventInit = {}) {
	const event = new KeyboardEvent("keydown", {
		key,
		bubbles: true,
		cancelable: true,
		...init,
	});
	window.dispatchEvent(event);
	return event;
}

async function settle() {
	await nextTick();
	await nextTick();
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	opener?.remove();
	opener = undefined;
	document.body.innerHTML = "";
	vi.restoreAllMocks();
});

describe("ImageLightbox", () => {
	it("stays closed when index is null", () => {
		mountLightbox(images, null);
		expect(dialog()).toBeNull();
		expect(press("Escape").defaultPrevented).toBe(false);
	});

	it("shows the selected image with its position and focuses Close", async () => {
		mountLightbox(images, 1);
		await settle();
		const img = document.querySelector<HTMLImageElement>(
			"[data-testid='image-preview-img']",
		);
		expect(img?.getAttribute("src")).toBe("/b.png");
		expect(img?.getAttribute("alt")).toBe("Second");
		expect(
			document.querySelector("[data-testid='image-preview-position']")
				?.textContent,
		).toContain("2 / 3");
		expect(document.activeElement).toBe(button("Close image"));
	});

	it("hides navigation for a single image and ignores arrow keys", async () => {
		const w = mountLightbox([images[0]], 0);
		await settle();
		expect(document.querySelector("[aria-label='Next image']")).toBeNull();
		expect(
			document.querySelector("[data-testid='image-preview-position']"),
		).toBeNull();
		expect(press("ArrowRight").defaultPrevented).toBe(true);
		press("ArrowLeft");
		expect(emitted(w)).toEqual([]);
	});

	it("steps forward and backward with the buttons, wrapping around", async () => {
		const w = mountLightbox(images, 2);
		await settle();
		button("Next image").click();
		await settle();
		expect(emitted(w)).toEqual([0]);
		button("Previous image").click();
		await settle();
		expect(emitted(w)).toEqual([0, 2]);
		button("Previous image").click();
		await settle();
		expect(emitted(w)).toEqual([0, 2, 1]);
		expect(dialog()).not.toBeNull();
	});

	it("steps with the arrow keys", async () => {
		const w = mountLightbox(images, 0);
		await settle();
		expect(press("ArrowLeft").defaultPrevented).toBe(true);
		await settle();
		expect(press("ArrowRight").defaultPrevented).toBe(true);
		await settle();
		expect(emitted(w)).toEqual([2, 0]);
	});

	it("ignores unrelated keys", async () => {
		const w = mountLightbox(images, 0);
		await settle();
		expect(press("Enter").defaultPrevented).toBe(false);
		expect(emitted(w)).toEqual([]);
	});

	it("closes on Escape without letting the key reach other listeners", async () => {
		const w = mountLightbox(images, 0);
		await settle();
		const outer = vi.fn();
		document.addEventListener("keydown", outer);
		const event = press("Escape");
		document.removeEventListener("keydown", outer);
		expect(event.defaultPrevented).toBe(true);
		expect(outer).not.toHaveBeenCalled();
		await settle();
		expect(emitted(w)).toEqual([null]);
		expect(dialog()).toBeNull();
		// Closed: the key listener is gone.
		expect(press("Escape").defaultPrevented).toBe(false);
	});

	it("closes from the Close button and from the backdrop, but not the image", async () => {
		const w = mountLightbox(images, 0);
		await settle();
		document
			.querySelector<HTMLElement>("[data-testid='image-preview-img']")
			?.click();
		expect(emitted(w)).toEqual([]);
		button("Close image").click();
		await settle();
		expect(emitted(w)).toEqual([null]);

		await w.setProps({ index: 1 });
		await settle();
		dialog()?.click();
		await settle();
		expect(emitted(w)).toEqual([null, null]);
		expect(dialog()).toBeNull();
	});

	it("traps Tab focus within its own buttons in both directions", async () => {
		mountLightbox(images, 0);
		await settle();
		const close = button("Close image");
		const prev = button("Previous image");
		const next = button("Next image");
		expect(document.activeElement).toBe(close);

		expect(press("Tab").defaultPrevented).toBe(true);
		expect(document.activeElement).toBe(prev);
		press("Tab");
		expect(document.activeElement).toBe(next);
		press("Tab");
		expect(document.activeElement).toBe(close);

		press("Tab", { shiftKey: true });
		expect(document.activeElement).toBe(next);
		press("Tab", { shiftKey: true });
		expect(document.activeElement).toBe(prev);
		press("Tab", { shiftKey: true });
		expect(document.activeElement).toBe(close);
	});

	it("moves focus into the preview when Tab starts outside it", async () => {
		mountLightbox(images, 0);
		await settle();
		opener = document.createElement("button");
		document.body.append(opener);
		opener.focus();
		press("Tab");
		expect(document.activeElement).toBe(button("Close image"));
		opener.focus();
		press("Tab", { shiftKey: true });
		expect(document.activeElement).toBe(button("Next image"));
	});

	it("returns focus to the element that opened it", async () => {
		opener = document.createElement("button");
		document.body.append(opener);
		opener.focus();
		const w = mountLightbox(images, null);
		await w.setProps({ index: 0 });
		await settle();
		expect(document.activeElement).toBe(button("Close image"));
		press("Escape");
		await settle();
		expect(dialog()).toBeNull();
		expect(document.activeElement).toBe(opener);
	});

	it("closes when the shown image disappears from the list", async () => {
		const w = mountLightbox(images, 2);
		await settle();
		await w.setProps({ images: images.slice(0, 2) });
		await settle();
		expect(emitted(w)).toEqual([null]);
		expect(dialog()).toBeNull();
	});

	it("removes its key listener when unmounted while open", async () => {
		const w = mountLightbox(images, 0);
		await settle();
		const remove = vi.spyOn(window, "removeEventListener");
		w.unmount();
		wrapper = undefined;
		expect(remove).toHaveBeenCalledWith("keydown", expect.any(Function), true);
		expect(press("Escape").defaultPrevented).toBe(false);
	});
});
