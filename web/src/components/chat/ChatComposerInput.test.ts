// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";
import ChatComposerInput from "./ChatComposerInput.vue";
import type { CaretLine } from "./caretLine";

// caretLine measures layout, which happy-dom does not do, so each test picks
// the visual line the caret is on.
const caret = vi.hoisted(() => ({
	line: { first: true, last: true } as CaretLine,
}));
vi.mock("./caretLine", () => ({ caretLine: () => caret.line }));

let wrapper: VueWrapper | null = null;

function mountInput(props: { modelValue?: string; history?: string[] } = {}) {
	wrapper = mount(ChatComposerInput, {
		props: { modelValue: "", ...props },
		attachTo: document.body,
	});
	return wrapper;
}

function textarea(w: VueWrapper): HTMLTextAreaElement {
	return w.find("textarea").element as HTMLTextAreaElement;
}

async function key(
	w: VueWrapper,
	k: string,
	init: KeyboardEventInit & { keyCode?: number } = {},
) {
	const event = new KeyboardEvent("keydown", {
		key: k,
		bubbles: true,
		cancelable: true,
		...init,
	});
	if (init.keyCode !== undefined)
		Object.defineProperty(event, "keyCode", { value: init.keyCode });
	textarea(w).dispatchEvent(event);
	await nextTick();
	return event;
}

function updates(w: VueWrapper): string[] {
	return (w.emitted("update:modelValue") ?? []).map(
		(args) => args[0] as string,
	);
}

// Mirrors v-model: feeds the last emitted value back in as the prop.
async function applyLastUpdate(w: VueWrapper) {
	const values = updates(w);
	await w.setProps({ modelValue: values[values.length - 1] });
}

beforeEach(() => {
	caret.line = { first: true, last: true };
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("ChatComposerInput", () => {
	it("renders a one-row textarea showing the model value", () => {
		const w = mountInput({ modelValue: "hello" });
		expect(textarea(w).getAttribute("rows")).toBe("1");
		expect(textarea(w).value).toBe("hello");
	});

	it("exposes the textarea element", () => {
		const w = mountInput();
		const exposed = (w.vm as unknown as { textarea: HTMLTextAreaElement })
			.textarea;
		expect(exposed).toBe(textarea(w));
	});

	describe("Enter", () => {
		it("sends and suppresses the newline on plain Enter", async () => {
			const w = mountInput({ modelValue: "hi" });
			const event = await key(w, "Enter");
			expect(w.emitted("send")).toHaveLength(1);
			expect(event.defaultPrevented).toBe(true);
		});

		it("leaves Shift+Enter to insert a newline", async () => {
			const w = mountInput({ modelValue: "hi" });
			const event = await key(w, "Enter", { shiftKey: true });
			expect(w.emitted("send")).toBeUndefined();
			expect(event.defaultPrevented).toBe(false);
		});

		it("does not send while an IME composition owns the key", async () => {
			const w = mountInput({ modelValue: "hi" });
			const composing = await key(w, "Enter", { isComposing: true });
			const legacy = await key(w, "Enter", { keyCode: 229 });
			expect(w.emitted("send")).toBeUndefined();
			expect(composing.defaultPrevented).toBe(false);
			expect(legacy.defaultPrevented).toBe(false);
		});

		it("ignores other keys", async () => {
			const w = mountInput({ modelValue: "hi" });
			const event = await key(w, "a");
			expect(w.emitted("send")).toBeUndefined();
			expect(event.defaultPrevented).toBe(false);
		});
	});

	describe("input", () => {
		it("emits the typed value", async () => {
			const w = mountInput();
			await w.find("textarea").setValue("typed");
			expect(updates(w)).toEqual(["typed"]);
		});
	});

	describe("history", () => {
		const history = ["first", "second", "third"];

		it("steps back through history from newest to oldest and stops at the oldest", async () => {
			const w = mountInput({ modelValue: "draft", history });
			const event = await key(w, "ArrowUp");
			expect(event.defaultPrevented).toBe(true);
			await applyLastUpdate(w);
			await key(w, "ArrowUp");
			await applyLastUpdate(w);
			await key(w, "ArrowUp");
			await applyLastUpdate(w);
			await key(w, "ArrowUp");
			expect(updates(w)).toEqual(["third", "second", "first", "first"]);
		});

		it("steps forward again and restores the draft", async () => {
			const w = mountInput({ modelValue: "draft", history });
			await key(w, "ArrowUp");
			await applyLastUpdate(w);
			await key(w, "ArrowUp");
			await applyLastUpdate(w);
			const down = await key(w, "ArrowDown");
			expect(down.defaultPrevented).toBe(true);
			await applyLastUpdate(w);
			await key(w, "ArrowDown");
			await applyLastUpdate(w);
			expect(updates(w)).toEqual(["third", "second", "third", "draft"]);

			// Back at the draft, Down does nothing.
			const idle = await key(w, "ArrowDown");
			expect(idle.defaultPrevented).toBe(false);
			expect(updates(w)).toHaveLength(4);
		});

		it("puts the caret at the end of a recalled entry", async () => {
			const w = mountInput({ modelValue: "", history: ["recalled"] });
			await key(w, "ArrowUp");
			await applyLastUpdate(w);
			await nextTick();
			expect(textarea(w).selectionStart).toBe("recalled".length);
			expect(textarea(w).selectionEnd).toBe("recalled".length);
		});

		it("skips the caret update after unmounting", async () => {
			const w = mountInput({ modelValue: "", history: ["recalled"] });
			const el = textarea(w);
			const spy = vi.spyOn(el, "setSelectionRange");
			// Unmount before the caret update's nextTick runs.
			el.dispatchEvent(
				new KeyboardEvent("keydown", { key: "ArrowUp", cancelable: true }),
			);
			w.unmount();
			wrapper = null;
			await nextTick();
			expect(spy).not.toHaveBeenCalled();
		});

		it("moves between lines instead of history away from the first or last line", async () => {
			const w = mountInput({ modelValue: "a\nb", history });
			caret.line = { first: false, last: true };
			const up = await key(w, "ArrowUp");
			expect(up.defaultPrevented).toBe(false);
			expect(updates(w)).toEqual([]);

			caret.line = { first: true, last: false };
			await key(w, "ArrowUp");
			await applyLastUpdate(w);
			const down = await key(w, "ArrowDown");
			expect(down.defaultPrevented).toBe(false);
			expect(updates(w)).toEqual(["third"]);
		});

		it("ignores arrows with modifiers, during composition, or with a selection", async () => {
			const w = mountInput({ modelValue: "draft", history });
			for (const mod of ["shiftKey", "altKey", "ctrlKey", "metaKey"]) {
				const event = await key(w, "ArrowUp", { [mod]: true });
				expect(event.defaultPrevented).toBe(false);
			}
			await key(w, "ArrowUp", { isComposing: true });
			await key(w, "ArrowUp", { keyCode: 229 });

			textarea(w).setSelectionRange(0, 3);
			const selected = await key(w, "ArrowUp");
			expect(selected.defaultPrevented).toBe(false);
			expect(updates(w)).toEqual([]);
		});

		it("does nothing without history", async () => {
			const w = mountInput({ modelValue: "draft" });
			const event = await key(w, "ArrowUp");
			expect(event.defaultPrevented).toBe(false);
			expect(updates(w)).toEqual([]);
		});

		it("makes an edited recalled entry the new draft", async () => {
			const w = mountInput({ modelValue: "draft", history });
			await key(w, "ArrowUp");
			await applyLastUpdate(w);
			await w.find("textarea").setValue("third edited");
			await applyLastUpdate(w);
			// Browsing restarts from the newest entry, and Down has nothing to undo.
			const down = await key(w, "ArrowDown");
			expect(down.defaultPrevented).toBe(false);
			await key(w, "ArrowUp");
			expect(updates(w)).toEqual(["third", "third edited", "third"]);
		});

		it("restarts from the draft when the history changes", async () => {
			const w = mountInput({ modelValue: "draft", history });
			await key(w, "ArrowUp");
			await applyLastUpdate(w);
			await key(w, "ArrowUp");
			await applyLastUpdate(w);
			await w.setProps({ history: [...history, "fourth"] });
			await key(w, "ArrowUp");
			expect(updates(w).at(-1)).toBe("fourth");
			const down = await (async () => {
				await applyLastUpdate(w);
				return key(w, "ArrowDown");
			})();
			// Down from the newest entry returns to the draft, which is now the
			// value shown when the history changed.
			expect(down.defaultPrevented).toBe(true);
			expect(updates(w).at(-1)).toBe("second");
		});

		it("keeps the browsing position when the history is replaced by an equal copy", async () => {
			const w = mountInput({ modelValue: "draft", history });
			await key(w, "ArrowUp");
			await applyLastUpdate(w);
			await w.setProps({ history: [...history] });
			await key(w, "ArrowUp");
			expect(updates(w)).toEqual(["third", "second"]);
		});
	});

	describe("resize", () => {
		function layout(el: HTMLTextAreaElement, scroll: number) {
			Object.defineProperty(el, "scrollHeight", {
				configurable: true,
				get: () => scroll,
			});
			Object.defineProperty(el, "offsetHeight", {
				configurable: true,
				value: 30,
			});
			Object.defineProperty(el, "clientHeight", {
				configurable: true,
				value: 26,
			});
		}

		it("grows to fit its content, including borders, when the value changes", async () => {
			const w = mountInput({ modelValue: "" });
			const el = textarea(w);
			layout(el, 80);
			await w.setProps({ modelValue: "a\nb\nc" });
			await nextTick();
			expect(el.style.height).toBe("84px");
		});

		it("sizes itself on mount", () => {
			const w = mountInput({ modelValue: "" });
			expect(textarea(w).style.height).toMatch(/px$/);
		});

		it("skips resizing after unmounting", async () => {
			const w = mountInput({ modelValue: "" });
			const el = textarea(w);
			el.style.height = "12px";
			await w.setProps({ modelValue: "changed" });
			w.unmount();
			wrapper = null;
			await nextTick();
			expect(el.style.height).toBe("12px");
		});
	});
});
