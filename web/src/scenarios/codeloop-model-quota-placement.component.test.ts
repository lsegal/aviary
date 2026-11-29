import { test } from "vitest";
import { declarePages } from "../component-test/routes";
import {
	expectOnlyInDetails,
	expectWarning,
	open,
	PROBLEMS,
	setup,
	WIDTHS,
} from "./codeloop-model-quota-placement.fixtures";
import { HEALTHY } from "./data/codeloop-model-quota-placement";

// The pages this file renders (see component-test/routes.ts).
declarePages(() => import("../views/ProjectsView.vue"));

// The Code Loop board's agent models and quota show only in the ⓘ Board
// details popover (or in "…" when the details moved there on a narrow phone),
// never as an inline row on the board, at every width (#1580, #1714). The
// closed trigger carries a warning dot while a provider is signed out, out of
// quota or failing. The `aviary watch` cases are in
// codeloop-model-quota-placement-watch.component.test.ts.
// Fixtures follow the payloads of project_status and project_job_list.

const BOARDS = [
	["a project board", "/agents/coder/projects/lsegal%2Faviary"],
	["the all-projects board", "/agents/coder/projects"],
] as const;

for (const [name, path] of BOARDS) {
	test(`${name} shows the models and quota only in the details popover at every width (#1714)`, async () => {
		setup(HEALTHY);
		for (const width of WIDTHS) {
			await open(path, width);
			await expectOnlyInDetails(width);
		}
	});

	for (const { problem, cli, description } of PROBLEMS) {
		test(`${name} marks the closed details when a provider is ${problem} (#1580, #1714)`, async () => {
			setup([...HEALTHY, cli]);
			for (const width of WIDTHS) {
				await open(path, width);
				await expectWarning(width, cli.quota, description);
			}
		});
	}
}
