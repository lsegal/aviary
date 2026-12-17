// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { expect, it } from "vitest";
import { createSSRApp, h } from "vue";
import { renderToString } from "vue/server-renderer";
import type { UpcomingRun } from "../../lib/projects";
import UpNextStrip from "./UpNextStrip.vue";

// #1577: Up next shows only runs due within the next five minutes, one chip
// per task, and is hidden when nothing is due that soon.

const NOW = Date.parse("2026-11-27T10:00:00Z");
const due = (name: string, minutes: number): UpcomingRun => ({
	id: `a/${name}`,
	name,
	project: "o/r",
	at: new Date(NOW + minutes * 60_000).toISOString(),
});

const render = (runs: UpcomingRun[], now: number) =>
	renderToString(createSSRApp({ render: () => h(UpNextStrip, { runs, now }) }));

const chips = (html: string) =>
	html.match(/data-testid="up-next-run"/g)?.length ?? 0;

it("shows a run due in 3 minutes and not one due in 10", async () => {
	const html = await render([due("soon", 3), due("later", 10)], NOW);
	expect(html).toContain('data-testid="up-next"');
	expect(chips(html)).toBe(1);
	expect(html).toContain("soon");
	expect(html).not.toContain("later");
});

it("shows the 10-minute run once now moves it within the window", async () => {
	const runs = [due("later", 10)];
	expect(await render(runs, NOW)).not.toContain('data-testid="up-next"');
	const html = await render(runs, NOW + 6 * 60_000);
	expect(chips(html)).toBe(1);
	expect(html).toContain("later");
});

it("drops a run once it fires", async () => {
	const runs = [due("soon", 1)];
	expect(chips(await render(runs, NOW))).toBe(1);
	expect(await render(runs, NOW + 61_000)).not.toContain(
		'data-testid="up-next"',
	);
});

it("renders nothing when no run is due within the window", async () => {
	expect(await render([due("later", 10)], NOW)).not.toContain("Up next");
	expect(await render([], NOW)).not.toContain("Up next");
});

it("puts what the task does in the chip's tooltip (#1691)", async () => {
	const html = await render(
		[{ ...due("codecs", 2), summary: "Adds missing codecs." }],
		NOW,
	);
	expect(html).toMatch(/title="[^"]*\nAdds missing codecs\."/);
});

it("emits open with the run's id when its chip is clicked (#2874)", async () => {
	const wrapper = mount(UpNextStrip, {
		props: { runs: [due("soon", 3), due("next", 4)], now: NOW },
	});
	try {
		const runChips = wrapper.findAll('[data-testid="up-next-run"]');
		expect(runChips).toHaveLength(2);
		await runChips[1].trigger("click");
		expect(wrapper.emitted("open")).toEqual([["a/next"]]);
	} finally {
		wrapper.unmount();
	}
});

it("names the project in the tooltip when showProject is set", () => {
	const wrapper = mount(UpNextStrip, {
		props: { runs: [due("soon", 3)], now: NOW, showProject: true },
	});
	try {
		const title = wrapper
			.get('[data-testid="up-next-run"]')
			.attributes("title");
		expect(title).toMatch(/^o\/r · /);
	} finally {
		wrapper.unmount();
	}
});
