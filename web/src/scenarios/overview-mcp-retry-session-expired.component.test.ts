import { declarePages } from "../component-test/routes";
import { mcpRetryScenario } from "./overview.fixtures";

// The pages this file renders (see component-test/routes.ts).
declarePages(() => import("../views/OverviewView.vue"));

// From overview.spec.ts. Its own file: it counts MCP initializes, and the
// MCP session is module state, so it needs a page that has not opened one.

mcpRetryScenario("recovers when the MCP session expires", {
	status: 404,
	body: "session not found",
	expectedInitializes: 2,
});
