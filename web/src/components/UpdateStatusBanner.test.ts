// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import type { RestartJob, RestartStatus } from "../composables/useServerStatus";
import UpdateStatusBanner from "./UpdateStatusBanner.vue";

// #2288: the banner reports a pending or in-progress restart or upgrade,
// the jobs or MCP calls it waits on, and lets the user cancel it.

let wrapper: VueWrapper | null = null;

function job(id: string): RestartJob {
	return { source: "task", id, title: `Job ${id}` };
}

function status(overrides: Partial<RestartStatus>): RestartStatus {
	return { phase: "idle", jobs: [], held: false, ...overrides };
}

function mountBanner(restart: RestartStatus | null) {
	wrapper = mount(UpdateStatusBanner, { props: { restart } });
	return wrapper;
}

function banner(w: VueWrapper) {
	return w.find('[data-testid="update-status"]');
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("UpdateStatusBanner", () => {
	it("renders nothing without a restart status", () => {
		expect(banner(mountBanner(null)).exists()).toBe(false);
	});

	it("renders nothing while idle without an error", () => {
		expect(banner(mountBanner(status({}))).exists()).toBe(false);
	});

	it("shows a failed restart even when idle", () => {
		const b = banner(mountBanner(status({ error: "boom" })));
		expect(b.attributes("role")).toBe("status");
		expect(b.text()).toBe("Restart failed: boom");
		expect(b.classes()).toContain("border-red-300");
		expect(b.find("button").exists()).toBe(false);
	});

	it("names the version in a failed upgrade", () => {
		const b = banner(
			mountBanner(
				status({
					phase: "updating",
					upgrade: true,
					version: "v1.2.3",
					error: "no disk",
				}),
			),
		);
		expect(b.text()).toBe("Upgrade to v1.2.3 failed: no disk");
	});

	it("shows a restart in progress", () => {
		const b = banner(mountBanner(status({ phase: "updating" })));
		expect(b.classes()).toContain("border-blue-300");
		expect(b.text()).toContain("Restarting…");
		expect(b.text()).toContain("Running jobs resume after the restart.");
		expect(b.find("button").exists()).toBe(false);
	});

	it("shows an upgrade in progress with its version", () => {
		const b = banner(
			mountBanner(
				status({ phase: "updating", upgrade: true, version: "v2.0.0" }),
			),
		);
		expect(b.text()).toContain("Updating to v2.0.0…");
	});

	it.each([
		[undefined, "0 MCP calls"],
		[1, "1 MCP call"],
		[3, "3 MCP calls"],
	])("counts %s in-flight MCP calls while draining", (mcpCalls, expected) => {
		const b = banner(mountBanner(status({ phase: "draining", mcpCalls })));
		expect(b.text()).toContain(`Restart pending: waiting on ${expected}.`);
		expect(b.text()).toContain("It starts as soon as they finish.");
	});

	it.each([
		[[], "0 running jobs"],
		[[job("a")], "1 running job"],
		[[job("a"), job("b")], "2 running jobs"],
	])("counts running jobs while waiting (%#)", (jobs, expected) => {
		const b = banner(
			mountBanner(
				status({ phase: "waiting", jobs, upgrade: true, version: "v3.1.0" }),
			),
		);
		expect(b.text()).toContain(`Upgrade to v3.1.0 waits for ${expected}.`);
		expect(b.text()).toContain("New jobs are held until it's done.");
	});

	it.each(["draining", "waiting"] as const)(
		"emits cancel from the %s banner",
		async (phase) => {
			const w = mountBanner(status({ phase, jobs: [job("a")] }));
			await w.get("button").trigger("click");
			expect(w.emitted("cancel")).toHaveLength(1);
		},
	);

	it("updates when the restart status changes", async () => {
		const w = mountBanner(status({ phase: "waiting", jobs: [job("a")] }));
		expect(banner(w).text()).toContain("Restart waits for 1 running job.");
		await w.setProps({ restart: status({ phase: "updating" }) });
		expect(banner(w).text()).toContain("Restarting…");
		await w.setProps({ restart: status({}) });
		expect(banner(w).exists()).toBe(false);
	});
});
