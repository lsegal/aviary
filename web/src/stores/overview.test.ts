import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const callTool = vi.fn<(name: string) => Promise<string>>();
vi.mock("../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

import type { Agent } from "./agents";
import { type DoctorIssue, type Job, useOverviewStore } from "./overview";

const agent: Agent = {
	id: "a1",
	name: "Aviary",
	model: "claude/opus",
	fallbacks: [],
	state: "idle",
};
const job: Job = {
	id: "j1",
	task_id: "t1",
	agent_id: "Aviary",
	status: "completed",
	attempts: 1,
	created_at: "2026-11-29T10:00:00Z",
	updated_at: "2026-11-29T10:01:00Z",
};
const issue: DoctorIssue = {
	level: "WARN",
	field: "agents[0].model",
	message: "model is not set",
};

// Responds to each tool by name; a function value can throw or delay.
function respond(
	answers: Record<string, unknown | (() => Promise<string>)>,
): void {
	callTool.mockImplementation(async (name: string) => {
		const answer = answers[name];
		if (typeof answer === "function") {
			return (answer as () => Promise<string>)();
		}
		return JSON.stringify(answer);
	});
}

describe("overview store", () => {
	const now = new Date("2026-11-29T12:00:00Z");

	beforeEach(() => {
		setActivePinia(createPinia());
		callTool.mockReset();
		vi.useFakeTimers({ toFake: ["Date"] });
		vi.setSystemTime(now);
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	it("starts empty and unfetched", () => {
		const store = useOverviewStore();
		expect(store.agents).toEqual([]);
		expect(store.jobs).toEqual([]);
		expect(store.issues).toEqual([]);
		expect(store.loading).toBe(false);
		expect(store.fetched).toBe(false);
		expect(store.error).toBeNull();
		expect(store.lastChecked).toBeNull();
	});

	it("fetchAll loads agents, jobs and config issues in sequence", async () => {
		const order: string[] = [];
		let inFlight = 0;
		callTool.mockImplementation(async (name: string) => {
			inFlight++;
			// Sequential calls never overlap (concurrent ones stall the page).
			expect(inFlight).toBe(1);
			order.push(name);
			await Promise.resolve();
			inFlight--;
			return JSON.stringify(
				{ agent_list: [agent], job_list: [job], config_validate: [issue] }[
					name
				],
			);
		});
		const store = useOverviewStore();

		await store.fetchAll();

		expect(order).toEqual(["agent_list", "job_list", "config_validate"]);
		expect(store.agents).toEqual([agent]);
		expect(store.jobs).toEqual([job]);
		expect(store.issues).toEqual([issue]);
		expect(store.error).toBeNull();
		expect(store.lastChecked).toEqual(now);
	});

	it("fetchAll sets loading while running and fetched when done", async () => {
		let release: (value: string) => void = () => {};
		respond({
			agent_list: () =>
				new Promise<string>((resolve) => {
					release = resolve;
				}),
			job_list: [],
			config_validate: [],
		});
		const store = useOverviewStore();

		const pending = store.fetchAll();
		expect(store.loading).toBe(true);
		expect(store.fetched).toBe(false);

		release("[]");
		await pending;
		expect(store.loading).toBe(false);
		expect(store.fetched).toBe(true);
	});

	it("fetchAll treats null results as empty lists", async () => {
		respond({ agent_list: null, job_list: null, config_validate: null });
		const store = useOverviewStore();
		store.agents = [agent];
		store.jobs = [job];
		store.issues = [issue];

		await store.fetchAll();

		expect(store.agents).toEqual([]);
		expect(store.jobs).toEqual([]);
		expect(store.issues).toEqual([]);
		expect(store.error).toBeNull();
		expect(store.lastChecked).toEqual(now);
	});

	it("fetchAll keeps loading other sections when one fails", async () => {
		respond({
			agent_list: [agent],
			job_list: () => Promise.reject(new Error("job store offline")),
			config_validate: [issue],
		});
		const store = useOverviewStore();

		await store.fetchAll();

		expect(store.error).toBe("job store offline");
		expect(store.agents).toEqual([agent]);
		expect(store.jobs).toEqual([]);
		expect(store.issues).toEqual([issue]);
		expect(store.lastChecked).toEqual(now);
		expect(store.loading).toBe(false);
		expect(store.fetched).toBe(true);
	});

	it("fetchAll reports non-Error failures and invalid JSON", async () => {
		respond({
			agent_list: () => Promise.reject("socket closed"),
			job_list: [job],
			config_validate: () => Promise.resolve("not json"),
		});
		const store = useOverviewStore();

		await store.fetchAll();

		// The last failing section's message wins.
		expect(store.error).toMatch(/JSON/);
		expect(store.agents).toEqual([]);
		expect(store.jobs).toEqual([job]);
		expect(store.lastChecked).toBeNull();

		respond({
			agent_list: () => Promise.reject("socket closed"),
			job_list: [],
			config_validate: [],
		});
		await store.fetchAll();
		expect(store.error).toBe("socket closed");
	});

	it("fetchAll clears an earlier error", async () => {
		respond({
			agent_list: () => Promise.reject(new Error("boom")),
			job_list: [],
			config_validate: [],
		});
		const store = useOverviewStore();
		await store.fetchAll();
		expect(store.error).toBe("boom");

		respond({ agent_list: [agent], job_list: [], config_validate: [] });
		await store.fetchAll();
		expect(store.error).toBeNull();
		expect(store.agents).toEqual([agent]);
	});

	it("recheck reloads config issues and updates lastChecked", async () => {
		respond({ config_validate: [issue] });
		const store = useOverviewStore();

		await store.recheck();

		expect(callTool).toHaveBeenCalledTimes(1);
		expect(callTool).toHaveBeenCalledWith("config_validate");
		expect(store.issues).toEqual([issue]);
		expect(store.lastChecked).toEqual(now);
		expect(store.error).toBeNull();

		respond({ config_validate: null });
		const later = new Date("2026-11-29T12:05:00Z");
		vi.setSystemTime(later);
		await store.recheck();
		expect(store.issues).toEqual([]);
		expect(store.lastChecked).toEqual(later);
	});

	it("recheck sets error and keeps previous issues on failure", async () => {
		respond({ config_validate: [issue] });
		const store = useOverviewStore();
		await store.recheck();

		respond({
			config_validate: () => Promise.reject(new Error("validate failed")),
		});
		vi.setSystemTime(new Date("2026-11-29T12:05:00Z"));
		await store.recheck();

		expect(store.error).toBe("validate failed");
		expect(store.issues).toEqual([issue]);
		expect(store.lastChecked).toEqual(now);

		respond({ config_validate: () => Promise.reject(42) });
		await store.recheck();
		expect(store.error).toBe("42");
	});
});
