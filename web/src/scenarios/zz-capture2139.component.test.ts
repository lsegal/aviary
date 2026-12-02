import { test } from "vitest";
import { page } from "vitest/browser";
import { renderApp } from "../component-test/app";
import { declarePages } from "../component-test/routes";
import {
	BOARD,
	expectTexts,
	ISSUE_JOB,
	minutesFromNow,
	SCHEDULED_ENTRY,
	schedule,
	setup,
} from "./project-schedules-fixtures";

declarePages(() => import("../views/ProjectsView.vue"));

const timed = (name: string, minutes: number) =>
	schedule({ id: `assistant/${name}`, name, prompt: `Run ${name}.`, enabled: true, every: "1d", next_run: minutesFromNow(minutes) });

test("capture", async () => {
	await page.viewport(1400, 900);
	setup({
		tasks: [timed("aviary-exploratory-ui-test", 300), timed("aviary-security", 420), timed("zvidlib-reduce-tech-debt", 540), timed("nightly-triage", 1440)],
		jobs: [{ ...ISSUE_JOB, key: "lsegal/aviary#7", number: 7, started: minutesFromNow(-5) }],
		entries: [{ ...SCHEDULED_ENTRY, started: minutesFromNow(-1) }],
	});
	await renderApp(BOARD);
	await expectTexts(page.getByRole("region", { name: "Jobs" }).locator("article h3"), [
		"nightly-triage", "#7 Fix the parser", "aviary-exploratory-ui-test", "aviary-security", "zvidlib-reduce-tech-debt",
	]);
	await new Promise((r) => setTimeout(r, 800));
	await page.screenshot({ path: "/tmp/cap2139/board.png" });
});
