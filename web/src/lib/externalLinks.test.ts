// @vitest-environment happy-dom
import {
	afterAll,
	afterEach,
	beforeAll,
	beforeEach,
	describe,
	expect,
	it,
	vi,
} from "vitest";
import { openExternalLinksOutsideApp } from "./externalLinks";

// The listener added by openExternalLinksOutsideApp cannot be removed, so it
// is installed once. A window listener runs after it (window is the last
// bubbling target), records whether it prevented the click, and then
// prevents the click itself so happy-dom never navigates.
let prevented: boolean | undefined;
const recordAndStop = (event: Event) => {
	prevented = event.defaultPrevented;
	event.preventDefault();
};

beforeAll(() => {
	(
		window as unknown as { happyDOM: { setURL(url: string): void } }
	).happyDOM.setURL("https://aviary.test/projects");
	openExternalLinksOutsideApp();
	window.addEventListener("click", recordAndStop);
});

afterAll(() => {
	window.removeEventListener("click", recordAndStop);
});

let open: ReturnType<typeof vi.spyOn>;

beforeEach(() => {
	prevented = undefined;
	open = vi.spyOn(window, "open").mockImplementation(() => null);
});

afterEach(() => {
	open.mockRestore();
	document.body.innerHTML = "";
});

function anchor(attrs: Record<string, string>, text = "link") {
	const a = document.createElement("a");
	for (const [name, value] of Object.entries(attrs))
		a.setAttribute(name, value);
	a.textContent = text;
	document.body.append(a);
	return a;
}

function click(target: Element, init: MouseEventInit = {}) {
	target.dispatchEvent(
		new MouseEvent("click", {
			bubbles: true,
			cancelable: true,
			button: 0,
			...init,
		}),
	);
}

describe("openExternalLinksOutsideApp", () => {
	it("opens a cross-origin https link in a new browsing context", () => {
		click(anchor({ href: "https://github.com/lsegal/aviary" }));
		expect(prevented).toBe(true);
		expect(open).toHaveBeenCalledOnce();
		expect(open).toHaveBeenCalledWith(
			"https://github.com/lsegal/aviary",
			"_blank",
			"noopener,noreferrer",
		);
	});

	it("opens a cross-origin http link", () => {
		click(anchor({ href: "http://example.com/docs" }));
		expect(prevented).toBe(true);
		expect(open).toHaveBeenCalledWith(
			"http://example.com/docs",
			"_blank",
			"noopener,noreferrer",
		);
	});

	it("handles a click on an element inside the link", () => {
		const a = anchor({ href: "https://example.com/" }, "");
		const icon = document.createElement("span");
		a.append(icon);
		// happy-dom runs a MouseEvent's link activation as the click bubbles
		// through the anchor, before document listeners see it, unlike a
		// browser. A plain Event with button 0 reaches the document first.
		const event = new Event("click", { bubbles: true, cancelable: true });
		Object.defineProperty(event, "button", { value: 0 });
		icon.dispatchEvent(event);
		expect(prevented).toBe(true);
		expect(open).toHaveBeenCalledWith(
			"https://example.com/",
			"_blank",
			"noopener,noreferrer",
		);
	});

	it.each([
		["a relative same-origin link", { href: "/settings" }],
		["an absolute same-origin link", { href: "https://aviary.test/logs" }],
		["a mailto link", { href: "mailto:someone@example.com" }],
		["a tel link", { href: "tel:+15555550100" }],
		["a link with a target", { href: "https://example.com/", target: "_self" }],
		["a download link", { href: "https://example.com/f.zip", download: "" }],
	])("leaves %s alone", (_name, attrs) => {
		click(anchor(attrs));
		expect(prevented).toBe(false);
		expect(open).not.toHaveBeenCalled();
	});

	it("leaves an anchor without href alone", () => {
		click(anchor({ name: "section" }));
		expect(prevented).toBe(false);
		expect(open).not.toHaveBeenCalled();
	});

	it("leaves non-primary button clicks alone", () => {
		const a = anchor({ href: "https://example.com/" });
		click(a, { button: 1 });
		click(a, { button: 2 });
		expect(prevented).toBe(false);
		expect(open).not.toHaveBeenCalled();
	});

	it("leaves an already-prevented click alone", () => {
		const a = anchor({ href: "https://example.com/" });
		a.addEventListener("click", (event) => event.preventDefault());
		click(a);
		expect(prevented).toBe(true);
		expect(open).not.toHaveBeenCalled();
	});

	it("leaves clicks outside any link alone", () => {
		const button = document.createElement("button");
		document.body.append(button);
		click(button);
		click(document.body);
		expect(prevented).toBe(false);
		expect(open).not.toHaveBeenCalled();
	});

	it("ignores clicks whose target has no closest()", () => {
		document.dispatchEvent(
			new MouseEvent("click", { bubbles: true, cancelable: true }),
		);
		expect(prevented).toBe(false);
		expect(open).not.toHaveBeenCalled();
	});
});
