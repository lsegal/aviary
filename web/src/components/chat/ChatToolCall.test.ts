// @vitest-environment happy-dom
// Unit tests for the chat tool-call chip (#2386).

import PuzzlePieceIcon from "@heroicons/vue/16/solid/PuzzlePieceIcon";
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import ChatToolCall from "./ChatToolCall.vue";

type Props = InstanceType<typeof ChatToolCall>["$props"];

function render(props: Partial<Props> = {}) {
	return mount(ChatToolCall, { props: { name: "file_read", ...props } });
}

function section(wrapper: ReturnType<typeof render>, label: string) {
	const heading = wrapper.findAll("p").find((p) => p.text() === label);
	return heading?.element.parentElement ?? null;
}

describe("ChatToolCall", () => {
	it("shows a spinner and Running… while the call is pending", () => {
		const wrapper = render();
		const summary = wrapper.get("summary");
		expect(summary.attributes("data-state")).toBe("running");
		expect(summary.attributes("title")).toBeUndefined();
		expect(summary.text()).toContain("file_read");
		expect(summary.text()).toContain("(running)");
		expect(wrapper.find('[data-testid="tool-call-spinner"]').exists()).toBe(
			true,
		);
		expect(wrapper.find('[data-testid="tool-call-elapsed"]').exists()).toBe(
			false,
		);
		expect(wrapper.text()).toContain("Running…");
		expect(wrapper.find("details").attributes("open")).toBeUndefined();
	});

	it("shows a check and No output when the call finished without output", () => {
		const wrapper = render({ pending: false });
		expect(wrapper.get("summary").attributes("data-state")).toBe("succeeded");
		expect(wrapper.find('[data-testid="tool-call-check"]').exists()).toBe(true);
		expect(wrapper.text()).toContain("No output");
		expect(wrapper.text()).not.toContain("Arguments");
	});

	it("renders the elapsed seconds once the call is slow", () => {
		const wrapper = render({ elapsed: 12 });
		expect(wrapper.get('[data-testid="tool-call-elapsed"]').text()).toBe(
			"· 12s",
		);
	});

	it("opens the details when open is set", () => {
		const wrapper = render({ open: true });
		expect(wrapper.find("details").attributes("open")).toBeDefined();
	});

	it("pretty-prints object arguments and shows the result", () => {
		const wrapper = render({
			args: { path: "/tmp/a.txt", lines: 3 },
			result: "hello",
			pending: false,
		});
		expect(wrapper.get("pre").text()).toBe(
			JSON.stringify({ path: "/tmp/a.txt", lines: 3 }, null, 2),
		);
		const result = section(wrapper, "Result");
		expect(result?.textContent).toContain("hello");
		expect(result?.className).toContain("mt-2");
		expect(wrapper.text()).not.toContain("No output");
	});

	it("shows string arguments verbatim", () => {
		const wrapper = render({ args: "ls -la" });
		expect(
			section(wrapper, "Arguments")?.querySelector("pre")?.textContent,
		).toBe("ls -la");
	});

	it("pretty-prints non-object, non-string arguments", () => {
		const wrapper = render({ args: 42 });
		expect(
			section(wrapper, "Arguments")?.querySelector("pre")?.textContent,
		).toBe("42");
	});

	it.each([
		["undefined", undefined],
		["null", null],
		["an empty string", ""],
		["an empty object", {}],
		["an empty array", []],
	])("hides the Arguments section for %s", (_label, args) => {
		const wrapper = render({ args, result: "out" });
		expect(wrapper.text()).not.toContain("Arguments");
		expect(section(wrapper, "Result")?.className).not.toContain("mt-2");
	});

	it("marks a failed call with a warning, error styling and the error text", () => {
		const wrapper = render({
			args: { q: 1 },
			error: "permission denied",
		});
		const summary = wrapper.get("summary");
		expect(summary.attributes("data-state")).toBe("failed");
		expect(summary.attributes("title")).toBe("permission denied");
		expect(summary.classes()).toContain("text-red-600");
		expect(summary.text()).toContain("(failed)");
		expect(wrapper.find('[data-testid="tool-call-warning"]').exists()).toBe(
			true,
		);
		expect(wrapper.find('[data-testid="tool-call-spinner"]').exists()).toBe(
			false,
		);
		const error = section(wrapper, "Error");
		expect(error?.textContent).toContain("permission denied");
		expect(error?.className).toContain("mt-2");
		expect(wrapper.text()).not.toContain("Running…");
	});

	it("renders error without arguments with no top margin", () => {
		const wrapper = render({ error: "boom", pending: false });
		expect(section(wrapper, "Error")?.className).not.toContain("mt-2");
		expect(wrapper.get("summary").classes()).not.toContain("text-gray-500");
	});

	it("renders result images instead of the empty-state text", () => {
		const wrapper = render({
			images: ["data:image/png;base64,AAA", "https://example.test/b.png"],
			pending: false,
		});
		const imgs = wrapper.findAll("img");
		expect(imgs.map((i) => i.attributes("src"))).toEqual([
			"data:image/png;base64,AAA",
			"https://example.test/b.png",
		]);
		expect(imgs[0].attributes("alt")).toBe("Tool result image");
		expect(wrapper.text()).not.toContain("No output");
	});

	it("treats an empty images list as no output", () => {
		const wrapper = render({ images: [], pending: false });
		expect(wrapper.find("img").exists()).toBe(false);
		expect(wrapper.text()).toContain("No output");
	});

	// Aviary's own MCP tools drop their prefix and get their own icon and
	// success color (#2637).
	it("shows an Aviary MCP call by its bare name with a violet check", () => {
		const wrapper = render({
			name: "mcp__aviary__project_pr_checks",
			pending: false,
		});
		const name = wrapper.get('[data-testid="tool-call-name"]');
		expect(name.text()).toBe("project_pr_checks");
		expect(name.attributes("title")).toBe("mcp__aviary__project_pr_checks");
		expect(wrapper.get('[data-testid="tool-call-full-name"]').text()).toBe(
			"mcp__aviary__project_pr_checks",
		);
		expect(wrapper.findComponent(PuzzlePieceIcon).exists()).toBe(true);
		const check = wrapper.get('[data-testid="tool-call-check"]');
		expect(check.classes()).toContain("text-violet-600");
		expect(check.classes()).not.toContain("text-green-600");
	});

	it("keeps the error style on a failed Aviary MCP call", () => {
		const wrapper = render({
			name: "mcp__aviary__project_pr_read",
			error: "denied",
			pending: false,
		});
		expect(wrapper.get("summary").attributes("data-state")).toBe("failed");
		expect(wrapper.get("summary").classes()).toContain("text-red-600");
		expect(wrapper.find('[data-testid="tool-call-warning"]').exists()).toBe(
			true,
		);
		expect(wrapper.get('[data-testid="tool-call-name"]').text()).toBe(
			"project_pr_read",
		);
	});

	it("leaves other tools, including other MCP servers, unchanged", () => {
		for (const toolName of ["file_read", "mcp__github__get_issue"]) {
			const wrapper = render({ name: toolName, pending: false });
			const name = wrapper.get('[data-testid="tool-call-name"]');
			expect(name.text()).toBe(toolName);
			expect(name.attributes("title")).toBeUndefined();
			expect(wrapper.find('[data-testid="tool-call-full-name"]').exists()).toBe(
				false,
			);
			expect(wrapper.findComponent(PuzzlePieceIcon).exists()).toBe(false);
			expect(
				wrapper.get('[data-testid="tool-call-check"]').classes(),
			).toContain("text-green-600");
		}
	});
});
