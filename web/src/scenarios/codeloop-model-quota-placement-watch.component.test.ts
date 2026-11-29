import { test } from "vitest";
import { declarePages } from "../component-test/routes";
import {
	expectOnlyInDetails,
	expectWarning,
	open,
	PROBLEMS,
	setup,
	WATCH_HEALTH,
	WIDTHS,
} from "./codeloop-model-quota-placement.fixtures";
import { HEALTHY } from "./data/codeloop-model-quota-placement";

// The pages this file renders (see component-test/routes.ts).
declarePages(() => import("../views/ProjectsView.vue"));

// The `aviary watch` cases of codeloop-model-quota-placement (#1714), in
// their own file: the signed-out health check they load is module state that
// would carry into other tests.

const BOARDS = [
	["a watch session's project board", "/agents/coder/projects/lsegal%2Faviary"],
	["a watch session's all-projects board", "/agents/coder/projects"],
] as const;

for (const [name, path] of BOARDS) {
	test(`${name} shows the models and quota only in the details popover at every width (#1714)`, async () => {
		setup(HEALTHY, WATCH_HEALTH);
		for (const width of WIDTHS) {
			await open(path, width, true);
			await expectOnlyInDetails(width);
		}
	});

	for (const { problem, cli, description } of PROBLEMS) {
		test(`${name} marks the closed details when a provider is ${problem} (#1580, #1714)`, async () => {
			setup([...HEALTHY, cli], WATCH_HEALTH);
			for (const width of WIDTHS) {
				await open(path, width, true);
				await expectWarning(width, cli.quota, description);
			}
		});
	}
}
