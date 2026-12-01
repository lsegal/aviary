// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, ref } from "vue";
import FilePreviewSplit from "./FilePreviewSplit.vue";

const layout = vi.hoisted(() => ({
	width: undefined as unknown as import("vue").Ref<number>,
	open: undefined as unknown as import("vue").Ref<boolean>,
}));

vi.mock("../../composables/useFilePreviewLayout", async (importOriginal) => {
	const actual =
		await importOriginal<
			typeof import("../../composables/useFilePreviewLayout")
		>();
	return {
		...actual,
		useFilePreviewLayout: () => ({
			width: layout.width,
			open: layout.open,
			toggle: () => {
				layout.open.value = !layout.open.value;
			},
		}),
	};
});

const StubPreview = defineComponent({
	props: { content: { type: String, required: true } },
	setup: (props) => () =>
		h("pre", { "data-testid": "stub-preview" }, props.content),
});

vi.mock("./previewers", () => ({
	findFilePreviewer: (name: string) =>
		name.endsWith(".md")
			? {
					id: "stub",
					label: "Stub",
					extensions: ["md"],
					component: StubPreview,
				}
			: undefined,
}));

type ChangeListener = () => void;

interface FakeQuery {
	matches: boolean;
	listeners: Set<ChangeListener>;
	addEventListener: ReturnType<typeof vi.fn>;
	removeEventListener: ReturnType<typeof vi.fn>;
}

let query: FakeQuery;
let observerCallback:
	| ((entries: { contentRect: { width: number } }[]) => void)
	| undefined;
const observe = vi.fn();
const disconnect = vi.fn();
const wrappers: VueWrapper[] = [];

function stubMatchMedia(matches: boolean) {
	const listeners = new Set<ChangeListener>();
	query = {
		matches,
		listeners,
		addEventListener: vi.fn((_: string, fn: ChangeListener) =>
			listeners.add(fn),
		),
		removeEventListener: vi.fn((_: string, fn: ChangeListener) =>
			listeners.delete(fn),
		),
	};
	vi.stubGlobal(
		"matchMedia",
		vi.fn(() => query),
	);
}

function setContainerWidth(width: number) {
	observerCallback?.([{ contentRect: { width } }]);
}

function mountSplit(
	props: { fileName?: string; content?: string } = {},
): VueWrapper {
	const wrapper = mount(FilePreviewSplit, {
		props: { fileName: "notes.md", content: "# Hello", ...props },
		slots: { default: () => h("textarea", { "data-testid": "editor" }) },
		attachTo: document.body,
	});
	wrappers.push(wrapper);
	return wrapper;
}

beforeEach(() => {
	layout.width = ref(480);
	layout.open = ref(true);
	observerCallback = undefined;
	observe.mockClear();
	disconnect.mockClear();
	vi.stubGlobal(
		"ResizeObserver",
		class {
			constructor(cb: typeof observerCallback) {
				observerCallback = cb;
			}
			observe = observe;
			disconnect = disconnect;
			unobserve() {}
		},
	);
	stubMatchMedia(true);
});

afterEach(() => {
	for (const wrapper of wrappers.splice(0)) wrapper.unmount();
	vi.useRealTimers();
	vi.unstubAllGlobals();
	document.body.style.cursor = "";
	document.body.style.userSelect = "";
});

describe("FilePreviewSplit on narrow screens", () => {
	beforeEach(() => stubMatchMedia(false));

	it("switches between the Edit and Preview tabs", async () => {
		const wrapper = mountSplit();
		const edit = wrapper.get('[data-testid="file-preview-tab-edit"]');
		const preview = wrapper.get('[data-testid="file-preview-tab-preview"]');
		expect(edit.attributes("aria-selected")).toBe("true");
		expect(preview.attributes("aria-selected")).toBe("false");
		expect(
			wrapper.get('[data-testid="file-preview-editor-pane"]').isVisible(),
		).toBe(true);
		expect(wrapper.find('[data-testid="file-preview-pane"]').exists()).toBe(
			false,
		);

		await preview.trigger("click");
		expect(preview.attributes("aria-selected")).toBe("true");
		expect(
			wrapper.get('[data-testid="file-preview-editor-pane"]').isVisible(),
		).toBe(false);
		const pane = wrapper.get('[data-testid="file-preview-pane"]');
		expect(pane.classes()).toContain("flex-1");
		expect(pane.attributes("style")).toBeUndefined();
		expect(wrapper.find('[data-testid="file-preview-divider"]').exists()).toBe(
			false,
		);
		expect(
			wrapper.get('[data-testid="file-preview"]').attributes("aria-label"),
		).toBe("Stub preview");
		expect(wrapper.get('[data-testid="stub-preview"]').text()).toBe("# Hello");

		await edit.trigger("click");
		expect(
			wrapper.get('[data-testid="file-preview-editor-pane"]').isVisible(),
		).toBe(true);
		expect(wrapper.find('[data-testid="file-preview-pane"]').exists()).toBe(
			false,
		);
	});

	it("shows only the editor for files without a previewer", () => {
		const wrapper = mountSplit({ fileName: "main.go" });
		expect(wrapper.find('[data-testid="file-preview-tabs"]').exists()).toBe(
			false,
		);
		expect(
			wrapper.get('[data-testid="file-preview-editor-pane"]').isVisible(),
		).toBe(true);
		expect(wrapper.find('[data-testid="file-preview-pane"]').exists()).toBe(
			false,
		);
	});

	it("switches to the split layout when the viewport widens", async () => {
		const wrapper = mountSplit();
		expect(query.addEventListener).toHaveBeenCalledWith(
			"change",
			expect.any(Function),
		);
		query.matches = true;
		for (const fn of query.listeners) fn();
		await nextTick();
		expect(wrapper.find('[data-testid="file-preview-tabs"]').exists()).toBe(
			false,
		);
		expect(wrapper.find('[data-testid="file-preview-divider"]').exists()).toBe(
			true,
		);
	});
});

describe("FilePreviewSplit on wide screens", () => {
	it("shows the editor and an open preview side by side", async () => {
		const wrapper = mountSplit();
		// Until the observer reports a width, the preview keeps its minimum.
		expect(
			wrapper.get('[data-testid="file-preview-pane"]').attributes("style"),
		).toContain("width: 240px");
		setContainerWidth(1200);
		await nextTick();
		expect(wrapper.find('[data-testid="file-preview-tabs"]').exists()).toBe(
			false,
		);
		expect(
			wrapper.get('[data-testid="file-preview-editor-pane"]').isVisible(),
		).toBe(true);
		const pane = wrapper.get('[data-testid="file-preview-pane"]');
		expect(pane.classes()).toContain("shrink-0");
		expect(pane.attributes("style")).toContain("width: 480px");
		expect(observe).toHaveBeenCalledWith(
			wrapper.get('[data-testid="file-preview-split"]').element,
		);
	});

	it("hides the preview when the layout is closed", async () => {
		layout.open.value = false;
		const wrapper = mountSplit();
		expect(wrapper.find('[data-testid="file-preview-pane"]').exists()).toBe(
			false,
		);
		expect(
			wrapper.get('[data-testid="file-preview-editor-pane"]').isVisible(),
		).toBe(true);
		layout.open.value = true;
		await nextTick();
		expect(wrapper.find('[data-testid="file-preview-pane"]').exists()).toBe(
			true,
		);
	});

	it("clamps the preview width to the observed container width", async () => {
		layout.width.value = 900;
		const wrapper = mountSplit();
		setContainerWidth(1000);
		await nextTick();
		const divider = wrapper.get('[data-testid="file-preview-divider"]');
		// 1000 - EDITOR_MIN_WIDTH (280) leaves at most 720 for the preview.
		expect(divider.attributes("aria-valuemax")).toBe("720");
		expect(divider.attributes("aria-valuenow")).toBe("720");
		expect(divider.attributes("aria-valuemin")).toBe("240");
		expect(
			wrapper.get('[data-testid="file-preview-pane"]').attributes("style"),
		).toContain("width: 720px");
	});

	it("resets the width to the default on double-click", async () => {
		layout.width.value = 300;
		const wrapper = mountSplit();
		await wrapper
			.get('[data-testid="file-preview-divider"]')
			.trigger("dblclick");
		expect(layout.width.value).toBe(480);
	});
});

describe("FilePreviewSplit preview content", () => {
	it("debounces content edits by 150 ms", async () => {
		vi.useFakeTimers();
		const wrapper = mountSplit();
		const preview = () => wrapper.get('[data-testid="stub-preview"]').text();

		await wrapper.setProps({ content: "# Hello w" });
		await wrapper.setProps({ content: "# Hello world" });
		vi.advanceTimersByTime(149);
		await nextTick();
		expect(preview()).toBe("# Hello");

		vi.advanceTimersByTime(1);
		await nextTick();
		expect(preview()).toBe("# Hello world");
	});

	it("updates immediately when another file opens", async () => {
		vi.useFakeTimers();
		const wrapper = mountSplit();
		await wrapper.setProps({ content: "# Pending edit" });
		await wrapper.setProps({ fileName: "other.md", content: "# Other" });
		expect(wrapper.get('[data-testid="stub-preview"]').text()).toBe("# Other");

		// The pending debounce from the old file was cancelled.
		vi.advanceTimersByTime(500);
		await nextTick();
		expect(wrapper.get('[data-testid="stub-preview"]').text()).toBe("# Other");
	});
});

describe("FilePreviewSplit resizing", () => {
	function pointer(type: string, init: PointerEventInit) {
		return new PointerEvent(type, { bubbles: true, cancelable: true, ...init });
	}

	it("widens the preview while dragging left and restores the body on release", async () => {
		const wrapper = mountSplit();
		setContainerWidth(1200);
		await nextTick();
		const addSpy = vi.spyOn(window, "addEventListener");
		const removeSpy = vi.spyOn(window, "removeEventListener");
		const divider = wrapper.get('[data-testid="file-preview-divider"]');

		const down = pointer("pointerdown", { button: 0, clientX: 600 });
		divider.element.dispatchEvent(down);
		await nextTick();
		expect(down.defaultPrevented).toBe(true);
		expect(document.body.style.cursor).toBe("col-resize");
		expect(document.body.style.userSelect).toBe("none");
		expect(divider.classes()).toContain("bg-blue-500/40");
		expect(addSpy).toHaveBeenCalledWith("pointermove", expect.any(Function));
		expect(addSpy).toHaveBeenCalledWith("pointerup", expect.any(Function));

		window.dispatchEvent(pointer("pointermove", { clientX: 500 }));
		expect(layout.width.value).toBe(580);
		window.dispatchEvent(pointer("pointermove", { clientX: 900 }));
		// Clamped to PREVIEW_MIN_WIDTH.
		expect(layout.width.value).toBe(240);

		window.dispatchEvent(pointer("pointerup", {}));
		await nextTick();
		expect(document.body.style.cursor).toBe("");
		expect(document.body.style.userSelect).toBe("");
		expect(divider.classes()).not.toContain("bg-blue-500/40");
		expect(removeSpy).toHaveBeenCalledWith("pointermove", expect.any(Function));
		expect(removeSpy).toHaveBeenCalledWith("pointerup", expect.any(Function));

		// Further moves no longer resize.
		window.dispatchEvent(pointer("pointermove", { clientX: 100 }));
		expect(layout.width.value).toBe(240);
	});

	it("ignores non-left pointer buttons", async () => {
		const wrapper = mountSplit();
		const divider = wrapper.get('[data-testid="file-preview-divider"]');
		const down = pointer("pointerdown", { button: 2, clientX: 600 });
		divider.element.dispatchEvent(down);
		expect(down.defaultPrevented).toBe(false);
		expect(document.body.style.cursor).toBe("");
		window.dispatchEvent(pointer("pointermove", { clientX: 100 }));
		expect(layout.width.value).toBe(480);
	});

	it("resizes with the keyboard in clamped steps", async () => {
		const wrapper = mountSplit();
		setContainerWidth(1000);
		await nextTick();
		const divider = wrapper.get('[data-testid="file-preview-divider"]');

		await divider.trigger("keydown", { key: "ArrowLeft" });
		expect(layout.width.value).toBe(496);
		await divider.trigger("keydown", { key: "ArrowRight" });
		await divider.trigger("keydown", { key: "ArrowRight" });
		expect(layout.width.value).toBe(464);
		await divider.trigger("keydown", { key: "Home" });
		expect(layout.width.value).toBe(720);
		await divider.trigger("keydown", { key: "ArrowLeft" });
		expect(layout.width.value).toBe(720);
		await divider.trigger("keydown", { key: "End" });
		expect(layout.width.value).toBe(240);
		await divider.trigger("keydown", { key: "ArrowRight" });
		expect(layout.width.value).toBe(240);
	});

	it("leaves other keys alone", async () => {
		const wrapper = mountSplit();
		const divider = wrapper.get('[data-testid="file-preview-divider"]');
		const event = new KeyboardEvent("keydown", {
			key: "Enter",
			cancelable: true,
		});
		divider.element.dispatchEvent(event);
		expect(event.defaultPrevented).toBe(false);
		expect(layout.width.value).toBe(480);
	});
});

describe("FilePreviewSplit cleanup", () => {
	it("removes the media listener, observer and pending debounce on unmount", async () => {
		vi.useFakeTimers();
		const wrapper = mountSplit();
		await wrapper.setProps({ content: "# Pending" });
		const listener = query.addEventListener.mock.calls[0][1];
		wrappers.splice(wrappers.indexOf(wrapper), 1);
		wrapper.unmount();
		expect(query.removeEventListener).toHaveBeenCalledWith("change", listener);
		expect(query.listeners.size).toBe(0);
		expect(disconnect).toHaveBeenCalled();
		expect(vi.getTimerCount()).toBe(0);
	});
});
