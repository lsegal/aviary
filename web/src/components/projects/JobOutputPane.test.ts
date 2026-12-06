// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it } from "vitest";
import { nextTick } from "vue";
import { useJobOutputMode } from "../../composables/useJobOutput";
import type { JobEvent } from "../../lib/projects";
import JobOutputPane from "./JobOutputPane.vue";

const T = "2026-12-06T12:00:00Z";

function systemEvent(text: string): JobEvent {
	return { kind: "system", time: T, text };
}

const mode = useJobOutputMode();
let wrapper: VueWrapper | undefined;

beforeEach(() => {
	mode.value = "rich";
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	mode.value = "rich";
});

function mountPane(
	job: { events: JobEvent[]; output: string[] },
	testid?: string,
) {
	wrapper = mount(JobOutputPane, {
		props: testid ? { job, testid } : { job },
		attachTo: document.body,
	});
	return wrapper;
}

// Gives the scroller a fixed geometry, since happy-dom does no layout.
function setGeometry(el: HTMLElement, scrollHeight: number) {
	Object.defineProperty(el, "scrollHeight", {
		configurable: true,
		get: () => scrollHeight,
	});
	Object.defineProperty(el, "clientHeight", {
		configurable: true,
		get: () => 100,
	});
}

// Scrolls the pane up far enough to stop following, so the pill shows.
async function scrollUp(el: HTMLElement) {
	setGeometry(el, 500);
	el.scrollTop = 400;
	await el.dispatchEvent(new Event("scroll"));
	el.scrollTop = 50;
	await el.dispatchEvent(new Event("scroll"));
	await nextTick();
}

describe("JobOutputPane", () => {
	it("shows a placeholder for a job with no output", () => {
		const pane = mountPane({ events: [], output: [] });
		expect(pane.get('[data-testid="job-output"]').text()).toBe(
			"No output yet.",
		);
		expect(pane.find('[data-testid="job-output-rich"]').exists()).toBe(false);
	});

	it("shows only the last 12 scrollback lines in raw mode", () => {
		mode.value = "raw";
		const output = Array.from({ length: 15 }, (_, i) => `line ${i + 1}`);
		const pane = mountPane({ events: [systemEvent("ignored")], output });
		const text = pane.get('[data-testid="job-output"]').text();
		expect(text.startsWith("line 4")).toBe(true);
		expect(text.endsWith("line 15")).toBe(true);
		expect(text).not.toContain("line 3\n");
		expect(pane.find('[data-testid="job-output-rich"]').exists()).toBe(false);
	});

	it("renders the rich transcript under a custom test id", () => {
		const pane = mountPane(
			{ events: [systemEvent("Cloning the repository")], output: ["raw"] },
			"card-output",
		);
		const rich = pane.get('[data-testid="card-output-rich"]');
		expect(rich.text()).toContain("Cloning the repository");
		expect(pane.find('[data-testid="card-output"]').exists()).toBe(false);
	});

	it("falls back to the scrollback in rich mode when there are no events", () => {
		const pane = mountPane({ events: [], output: ["$ go test ./..."] });
		expect(pane.get('[data-testid="job-output"]').text()).toBe(
			"$ go test ./...",
		);
	});

	it("counts new events on the pill after scrolling up the rich pane", async () => {
		const events = [systemEvent("first")];
		const pane = mountPane({ events, output: ["a", "b", "c"] });
		const el = pane.get('[data-testid="job-output-rich"]')
			.element as HTMLElement;
		await scrollUp(el);

		const pill = pane.get('[data-testid="job-output-more-below"]');
		expect(pill.text()).toBe("More below ↓");

		await pane.setProps({
			job: {
				events: [...events, systemEvent("second"), systemEvent("third")],
				output: ["a", "b", "c"],
			},
		});
		expect(pane.get('[data-testid="job-output-more-below"]').text()).toBe(
			"2 new · More below ↓",
		);

		await pane.get('[data-testid="job-output-more-below"]').trigger("click");
		expect(pane.find('[data-testid="job-output-more-below"]').exists()).toBe(
			false,
		);
	});

	it("counts new scrollback lines on the pill in raw mode", async () => {
		mode.value = "raw";
		const pane = mountPane({ events: [systemEvent("x")], output: ["a"] });
		const el = pane.get('[data-testid="job-output"]').element as HTMLElement;
		await scrollUp(el);

		await pane.setProps({
			job: { events: [systemEvent("x")], output: ["a", "b", "c", "d"] },
		});
		expect(pane.get('[data-testid="job-output-more-below"]').text()).toBe(
			"3 new · More below ↓",
		);
	});
});
