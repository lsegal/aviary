// @vitest-environment happy-dom
import { enableAutoUnmount, flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createSSRApp, h } from "vue";
import { renderToString } from "vue/server-renderer";
import type { ProjectStatus } from "../../lib/projects";

// The filter editor's dry-run check and save are the only server calls.
const callTool = vi.fn();
vi.mock("../../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

import BoardHeaderInfo from "./BoardHeaderInfo.vue";

// #1570: the Code Loop header shows a tag for its instance ID and an info
// icon for its details in place of the badge and subtitle.

const STATUS = {
	instanceID: "7F3CA91B",
	issueFilter: "assignee:@me",
	issueFilters: {},
	customFilters: [],
	delivery: "poll",
	lastChecked: new Date().toISOString(),
	interval: "30s",
	stale: false,
	cachedAt: "",
} as unknown as ProjectStatus;

const render = (status: ProjectStatus) =>
	renderToString(
		createSSRApp({
			render: () =>
				h(BoardHeaderInfo, {
					status,
					manual: false,
					targets: ["o/r"],
					filterTarget: "o/r",
					now: Date.now(),
				}),
		}),
	);

it("renders a named tag and info icon that open dialogs", async () => {
	const html = await render(STATUS);
	expect(html).toContain('data-testid="instance-tag"');
	expect(html).toContain('aria-label="Instance ID"');
	expect(html).toContain('data-testid="board-info"');
	expect(html).toContain('aria-label="Board details"');
	expect(html.match(/aria-haspopup="dialog"/g)).toHaveLength(2);
	expect(html.match(/aria-expanded="false"/g)).toHaveLength(2);
	// The icon forms show neither the badge nor the summary.
	expect(html).not.toContain('data-testid="instance-badge"');
	expect(html).not.toContain('data-testid="board-meta"');
});

// #1584: where the header has room, the same popovers open from the inline
// badge and summary, named by their text, and hidden copies of both are
// always rendered for the header to measure.
it("renders the inline badge and summary as the popovers' triggers", async () => {
	const html = await renderToString(
		createSSRApp({
			render: () =>
				h(BoardHeaderInfo, {
					status: STATUS,
					manual: false,
					targets: ["o/r"],
					filterTarget: "o/r",
					now: Date.now(),
					instanceInline: true,
					infoInline: true,
				}),
		}),
	);
	expect(html).toContain('data-testid="instance-badge"');
	expect(html).toContain('data-testid="board-meta"');
	expect(html).not.toContain('aria-label="Instance ID"');
	expect(html).not.toContain('aria-label="Board details"');
	expect(html.match(/aria-haspopup="dialog"/g)).toHaveLength(2);
	expect(html).toContain("Issues matching assignee:@me · poll · every 30s");
	for (const id of [
		"instance-badge-measure",
		"board-meta-measure",
		"header-icon-measure",
	])
		expect(html).toContain(`data-testid="${id}"`);
});

it("has no tag without an instance ID", async () => {
	const html = await render({ ...STATUS, instanceID: "" });
	expect(html).not.toContain('data-testid="instance-tag"');
	expect(html).toContain('data-testid="board-info"');
});

// #1580, #1714: the agent models and quota live only in the details popover, and the
// closed icon warns, with a description, when one of them has a problem.
const CLIS = [
	{
		name: "claude",
		models: ["opus"],
		quota: "week 70% left",
		quotaState: "known" as const,
		signedIn: true,
	},
	{
		name: "gemini",
		models: [],
		quota: "signed out",
		quotaState: "known" as const,
		signedIn: false,
	},
];

it("marks the details icon when a CLI provider has a problem", async () => {
	const html = await render({ ...STATUS, clis: CLIS });
	expect(html).toContain('data-testid="board-info-alert"');
	expect(html).toMatch(/aria-describedby="[^"]+"/);
	expect(html).toContain("CLI provider needs attention: gemini signed out");
});

it("has no warning when every provider is fine", async () => {
	const fine = await render({ ...STATUS, clis: CLIS.slice(0, 1) });
	expect(fine).not.toContain("board-info-alert");
	expect(fine).not.toContain("aria-describedby");
});

describe("opened popovers", () => {
	enableAutoUnmount(afterEach);
	beforeEach(() => {
		callTool.mockReset();
		callTool.mockImplementation(async (name: string) =>
			name === "project_filter_check" ? '{"matches":1}' : "{}",
		);
	});
	afterEach(() => {
		vi.restoreAllMocks();
	});

	// The popovers render in a portal, outside the wrapper.
	const query = (id: string) =>
		document.body.querySelector<HTMLElement>(`[data-testid="${id}"]`);

	async function click(id: string) {
		const el = query(id);
		if (!el) throw new Error(`${id} not rendered`);
		el.click();
		await flushPromises();
	}

	function mountInfo(clis: ProjectStatus["clis"] = []) {
		return mount(BoardHeaderInfo, {
			props: {
				status: { ...STATUS, clis },
				manual: false,
				targets: ["o/r"],
				filterTarget: "o/r",
				now: Date.now(),
			},
			attachTo: document.body,
		});
	}

	/** Presses Esc on the popover itself, not the filter input, which handles its own. */
	async function pressEscape() {
		const event = new KeyboardEvent("keydown", {
			key: "Escape",
			bubbles: true,
			cancelable: true,
		});
		query("board-info-popover")?.dispatchEvent(event);
		await flushPromises();
		return event;
	}

	it("shows the board's details and re-emits saved from its filter", async () => {
		const wrapper = mountInfo();
		expect(query("board-subtitle")).toBeNull();

		await click("board-info");
		expect(query("issue-filter")?.textContent).toBe("assignee:@me");
		expect(query("board-interval")?.textContent).toBe("every 30s");

		await click("issue-filter-edit");
		expect(wrapper.emitted("saved")).toBeUndefined();
		await click("issue-filter-save");
		expect(callTool).toHaveBeenCalledWith("project_update", {
			target: "o/r",
			filter: "assignee:@me",
		});
		expect(wrapper.emitted("saved")).toEqual([[]]);
	});

	it("lists the CLI providers when there are any", async () => {
		mountInfo(CLIS);
		await click("board-info");

		const list = query("board-info-clis");
		expect(list?.querySelectorAll('[data-testid="cli-provider"]')).toHaveLength(
			2,
		);
		expect(list?.textContent).toContain("claude");
		expect(list?.textContent).toContain("gemini");
	});

	it("has no provider list without CLI providers", async () => {
		mountInfo();
		await click("board-info");

		expect(query("board-subtitle")).not.toBeNull();
		expect(query("board-info-clis")).toBeNull();
	});

	it("stays open on Esc only while the issue filter is being edited", async () => {
		mountInfo();
		await click("board-info");
		await click("issue-filter-edit");
		expect(query("issue-filter-editor")).not.toBeNull();

		expect((await pressEscape()).defaultPrevented).toBe(true);
		expect(query("board-info-popover")).not.toBeNull();

		await click("issue-filter-cancel");
		expect((await pressEscape()).defaultPrevented).toBe(false);
		expect(query("board-info-popover")).toBeNull();
	});

	it("copies the instance ID and reports it", async () => {
		const writeText = vi
			.spyOn(navigator.clipboard, "writeText")
			.mockResolvedValue();
		mountInfo();
		await click("instance-tag");
		expect(query("instance-id")?.textContent).toBe("7F3CA91B");
		expect(query("instance-id-copy-status")?.textContent).toBe("");

		await click("instance-id-copy");
		expect(writeText).toHaveBeenCalledExactlyOnceWith("7F3CA91B");
		expect(query("instance-id-copy-status")?.textContent).toBe("Copied");
	});
});
