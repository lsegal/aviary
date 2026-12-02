// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { caretLine } from "./caretLine";

// happy-dom does no layout, so these tests give it a tiny one: monospace text
// in the mirror wraps at a fixed character width, and every line is 20px tall.
// A span's offsetTop is the line its first character lands on, the way a
// browser places an inline box.
const lineHeight = 20;
const charWidth = 8;
const zeroWidth = "​";

let mirrors: HTMLElement[] = [];

function layoutLine(span: HTMLElement): number {
	const mirror = span.parentElement as HTMLElement;
	if (!mirrors.includes(mirror)) mirrors.push(mirror);
	const cols = Math.floor(Number.parseFloat(mirror.style.width) / charWidth);
	let line = 0;
	let col = 0;
	const place = (ch: string) => {
		if (ch === zeroWidth) return;
		if (ch === "\n") {
			line++;
			col = 0;
			return;
		}
		if (col === cols) {
			line++;
			col = 0;
		}
		col++;
	};
	for (const node of mirror.childNodes) {
		if (node === span) break;
		for (const ch of node.textContent ?? "") place(ch);
	}
	const first = span.textContent?.[0];
	if (first && first !== zeroWidth && first !== "\n" && col === cols) line++;
	return line;
}

const offsetTop = Object.getOwnPropertyDescriptor(
	HTMLElement.prototype,
	"offsetTop",
);
const offsetHeight = Object.getOwnPropertyDescriptor(
	HTMLElement.prototype,
	"offsetHeight",
);

beforeEach(() => {
	mirrors = [];
	Object.defineProperty(HTMLElement.prototype, "offsetTop", {
		configurable: true,
		get(this: HTMLElement) {
			return layoutLine(this) * lineHeight;
		},
	});
	Object.defineProperty(HTMLElement.prototype, "offsetHeight", {
		configurable: true,
		get: () => lineHeight,
	});
});

afterEach(() => {
	if (offsetTop)
		Object.defineProperty(HTMLElement.prototype, "offsetTop", offsetTop);
	if (offsetHeight)
		Object.defineProperty(HTMLElement.prototype, "offsetHeight", offsetHeight);
	document.body.replaceChildren();
});

/** A textarea 10 characters wide inside 6px + 10px of horizontal padding. */
function textarea(value: string, caret: number): HTMLTextAreaElement {
	const el = document.createElement("textarea");
	el.style.paddingLeft = "6px";
	el.style.paddingRight = "10px";
	el.style.fontFamily = "monospace";
	el.style.fontSize = "13px";
	el.style.lineHeight = `${lineHeight}px`;
	Object.defineProperty(el, "clientWidth", {
		configurable: true,
		value: 10 * charWidth + 16,
	});
	el.value = value;
	el.setSelectionRange(caret, caret);
	document.body.append(el);
	return el;
}

describe("caretLine", () => {
	it("reports an empty textarea as both its first and last line", () => {
		expect(caretLine(textarea("", 0))).toEqual({ first: true, last: true });
	});

	it("reports a single short line as both first and last", () => {
		expect(caretLine(textarea("hello", 2))).toEqual({
			first: true,
			last: true,
		});
	});

	describe("across newlines", () => {
		const text = "one\ntwo\nthree";

		it("is on the first line before the first newline", () => {
			expect(caretLine(textarea(text, 2))).toEqual({
				first: true,
				last: false,
			});
		});

		it("is on neither end in a middle line", () => {
			expect(caretLine(textarea(text, 5))).toEqual({
				first: false,
				last: false,
			});
		});

		it("is on the last line after the last newline", () => {
			expect(caretLine(textarea(text, text.length))).toEqual({
				first: false,
				last: true,
			});
		});

		it("counts an empty line after a trailing newline as the last line", () => {
			expect(caretLine(textarea("one\n", 4))).toEqual({
				first: false,
				last: true,
			});
			expect(caretLine(textarea("one\n", 3))).toEqual({
				first: true,
				last: false,
			});
		});
	});

	describe("across soft wraps", () => {
		// 25 characters wrap onto three 10-character visual lines.
		const text = "abcdefghijklmnopqrstuvwxy";

		it("is on the first visual line of a wrapped paragraph", () => {
			expect(caretLine(textarea(text, 4))).toEqual({
				first: true,
				last: false,
			});
		});

		it("is on a middle visual line", () => {
			expect(caretLine(textarea(text, 14))).toEqual({
				first: false,
				last: false,
			});
		});

		it("is on the last visual line", () => {
			expect(caretLine(textarea(text, 23))).toEqual({
				first: false,
				last: true,
			});
		});

		it("places a caret at a wrap point on the line the next character starts", () => {
			expect(caretLine(textarea(text, 10))).toEqual({
				first: false,
				last: false,
			});
			expect(caretLine(textarea(text, 9))).toEqual({
				first: true,
				last: false,
			});
		});
	});

	it("lays the mirror out with the textarea's styles and content width", () => {
		const el = textarea("one\ntwo", 1);
		caretLine(el);

		expect(mirrors).toHaveLength(1);
		const mirror = mirrors[0];
		expect(mirror.style.paddingLeft).toBe("6px");
		expect(mirror.style.paddingRight).toBe("10px");
		expect(mirror.style.fontFamily).toBe("monospace");
		expect(mirror.style.fontSize).toBe("13px");
		expect(mirror.style.lineHeight).toBe(`${lineHeight}px`);
		// clientWidth minus horizontal padding.
		expect(mirror.style.width).toBe(`${10 * charWidth}px`);
		expect(mirror.style.position).toBe("absolute");
		expect(mirror.style.visibility).toBe("hidden");
		expect(mirror.style.whiteSpace).toBe("pre-wrap");
		expect(mirror.style.boxSizing).toBe("content-box");
		expect(mirror.textContent).toBe(`${zeroWidth}o${"ne\ntwo"}${zeroWidth}`);
	});

	it("removes the mirror after measuring", () => {
		const el = textarea("one\ntwo", 1);
		caretLine(el);
		expect(document.body.children).toHaveLength(1);
		expect(document.body.firstElementChild).toBe(el);
	});

	it("removes the mirror even when measuring throws", () => {
		const el = textarea("one", 1);
		Object.defineProperty(HTMLElement.prototype, "offsetHeight", {
			configurable: true,
			get() {
				throw new Error("layout failed");
			},
		});
		expect(() => caretLine(el)).toThrow("layout failed");
		expect(document.body.children).toHaveLength(1);
		expect(document.body.firstElementChild).toBe(el);
	});
});
