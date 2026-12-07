// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, type Ref, ref } from "vue";
import { useHeaderCollapse } from "./useHeaderCollapse";

// The composable in a mounted header: what it measures on mount and on
// resize, what it watches, and how the title counts on a single line.

class FakeResizeObserver {
	static instances: FakeResizeObserver[] = [];
	watched: Element[] = [];
	observe = vi.fn((el: Element) => void this.watched.push(el));
	disconnect = vi.fn(() => {
		this.watched = [];
	});
	constructor(readonly resize: () => void) {
		FakeResizeObserver.instances.push(this);
	}
}

let wrapper: VueWrapper | undefined;

beforeEach(() => {
	FakeResizeObserver.instances = [];
	vi.stubGlobal("ResizeObserver", FakeResizeObserver);
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	vi.unstubAllGlobals();
});

/**
 * Mounts a header whose chips (100px), actions (100px) and the 8px gap
 * between them take 208px, and whose title takes 150px: 358px on a single
 * line, plus the gap beside the title.
 */
async function mountHeader(available: number, titleGap?: string) {
	const sizes: Record<string, number> = {
		"title-row": available,
		"settings-title": 150,
		"settings-status": 100,
		"settings-actions": 100,
		chat: 40,
	};
	const single = ref(true);
	let taken!: Readonly<Ref<ReadonlySet<string>>>;
	const box = (id: string, style = {}, children: unknown[] = []) =>
		h(
			"div",
			{
				"data-testid": id,
				style,
				onVnodeBeforeMount: ({ el }) => {
					for (const key of ["scrollWidth", "clientWidth"])
						Object.defineProperty(el, key, { get: () => sizes[id] });
				},
			},
			children as [],
		);
	const Host = defineComponent(() => {
		const anchor = ref<HTMLElement | null>(null);
		taken = useHeaderCollapse(anchor, () => [{ id: "chat" }], {
			singleLine: () => single.value,
			title: "title",
		});
		return () =>
			box("title-row", { columnGap: "8px" }, [
				h("div", { style: titleGap ? { columnGap: titleGap } : {} }, [
					box("settings-title"),
					box("settings-status"),
				]),
				box("settings-actions", {}, [h("span", { ref: anchor }), box("chat")]),
			]);
	});
	wrapper = mount(Host, { attachTo: document.body });
	await settle();
	const observer = FakeResizeObserver.instances[0];
	const watchedIds = () =>
		observer.watched.map((el) => el.getAttribute("data-testid"));
	return { sizes, single, observer, watchedIds, ids: () => [...taken.value] };
}

async function settle() {
	await nextTick();
	await nextTick();
}

it("measures on mount", async () => {
	const { ids } = await mountHeader(340);
	expect(ids()).toEqual(["chat"]);
});

it("measures again when the header resizes", async () => {
	const { sizes, observer, ids } = await mountHeader(500);
	expect(ids()).toEqual([]);

	sizes["title-row"] = 340;
	observer.resize();
	expect(ids()).toEqual(["chat"]);
});

it("watches the header and registers again only when its elements change", async () => {
	const { single, observer, watchedIds } = await mountHeader(500);
	const all = ["settings-actions", "title-row", "settings-status"];
	expect(watchedIds()).toEqual(all);
	expect(observer.observe).toHaveBeenCalledTimes(3);

	observer.resize();
	expect(observer.observe).toHaveBeenCalledTimes(3);

	// Off a single line the chips do not count, so they are not watched.
	single.value = false;
	await settle();
	expect(watchedIds()).toEqual(["settings-actions", "title-row"]);
	expect(observer.observe).toHaveBeenCalledTimes(5);
});

it("stops watching on unmount", async () => {
	const { observer, watchedIds } = await mountHeader(500);
	observer.disconnect.mockClear();
	wrapper?.unmount();
	wrapper = undefined;
	expect(observer.disconnect).toHaveBeenCalledOnce();
	expect(watchedIds()).toEqual([]);
});

it.each([
	{ name: "a missing gap as 0", gap: undefined, fits: 358 },
	{ name: "the gap beside it", gap: "12px", fits: 370 },
])(
	"counts the title's width and $name on a single line",
	async ({ gap, fits }) => {
		const { sizes, observer, ids } = await mountHeader(fits, gap);
		expect(ids()).toEqual([]);

		sizes["title-row"] = fits - 1;
		observer.resize();
		expect(ids()).toEqual(["chat"]);
	},
);
