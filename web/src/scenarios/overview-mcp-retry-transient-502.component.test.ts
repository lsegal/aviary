import { declarePages } from "../component-test/routes";
import { mcpRetryScenario } from "./overview.fixtures";

// The pages this file renders (see component-test/routes.ts).
declarePages(() => import("../views/OverviewView.vue"));

// From overview.spec.ts. Its own file: it counts MCP initializes, and the
// MCP session is module state, so it needs a page that has not opened one.

mcpRetryScenario("retries a transient MCP 502 during overview load", {
	status: 502,
	body: "bad gateway",
	expectedInitializes: 1,
});
