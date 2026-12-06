// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import MarkdownPreview from "./MarkdownPreview.vue";

let wrapper: VueWrapper | undefined;

function mountPreview(content: string) {
	wrapper = mount(MarkdownPreview, { props: { content } });
	return wrapper;
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("MarkdownPreview", () => {
	it("renders the content as Markdown", () => {
		const preview = mountPreview("# Title\n\nSome *emphasized* text");

		expect(preview.get("h1").text()).toBe("Title");
		expect(preview.get("p").text()).toBe("Some emphasized text");
		expect(preview.get("p em").text()).toBe("emphasized");
	});

	it("shows raw HTML as text instead of rendering it", () => {
		const raw = 'Hi <img src="x" onerror="alert(1)"> <b>bold</b>';
		const preview = mountPreview(raw);

		expect(preview.find("img").exists()).toBe(false);
		expect(preview.find("b").exists()).toBe(false);
		expect(preview.text()).toContain("<b>bold</b>");
		expect(preview.text()).toContain("<img src=");
	});

	it("renders again when the content changes", async () => {
		const preview = mountPreview("# Before");

		await preview.setProps({ content: "## After" });

		expect(preview.find("h1").exists()).toBe(false);
		expect(preview.get("h2").text()).toBe("After");
	});
});
