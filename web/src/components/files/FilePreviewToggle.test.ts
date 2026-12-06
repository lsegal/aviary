// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { nextTick } from "vue";
import { useFilePreviewLayout } from "../../composables/useFilePreviewLayout";
import FilePreviewToggle from "./FilePreviewToggle.vue";

const { open } = useFilePreviewLayout();
let wrapper: VueWrapper | undefined;

function mountToggle(fileName: string) {
	wrapper = mount(FilePreviewToggle, { props: { fileName } });
	return wrapper;
}

beforeEach(() => {
	open.value = true;
});

afterEach(async () => {
	wrapper?.unmount();
	wrapper = undefined;
	// The open state is shared and persisted, so put both back.
	open.value = true;
	await nextTick();
	localStorage.clear();
});

describe("FilePreviewToggle", () => {
	it("renders a button only for files with a previewer", async () => {
		const view = mountToggle("notes.txt");
		expect(view.find("button").exists()).toBe(false);

		await view.setProps({ fileName: "notes.md" });
		expect(view.get("button").text()).toBe("Preview");

		await view.setProps({ fileName: "README" });
		expect(view.find("button").exists()).toBe(false);
	});

	it("hides and shows the preview when clicked", async () => {
		const button = mountToggle("notes.md").get("button");
		expect(button.attributes("aria-pressed")).toBe("true");
		expect(button.attributes("title")).toBe("Hide preview");

		await button.trigger("click");
		expect(open.value).toBe(false);
		expect(button.attributes("aria-pressed")).toBe("false");
		expect(button.attributes("title")).toBe("Show preview");

		await button.trigger("click");
		expect(open.value).toBe(true);
		expect(button.attributes("aria-pressed")).toBe("true");
		expect(button.attributes("title")).toBe("Hide preview");
	});
});
