// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const store = vi.hoisted(() => ({
	agents: [] as { name: string; builtin?: boolean }[],
	error: null as string | null,
	fetchAgents: vi.fn(async () => {}),
}));

vi.mock("../stores/agents", () => ({
	useAgentsStore: () => store,
}));

// The module remembers a completed setup, so each test loads a fresh copy.
async function load() {
	vi.resetModules();
	return import("./onboarding");
}

describe("onboarding", () => {
	beforeEach(() => {
		sessionStorage.clear();
		store.agents = [];
		store.error = null;
		store.fetchAgents.mockReset();
		store.fetchAgents.mockResolvedValue(undefined);
	});

	afterEach(() => {
		sessionStorage.clear();
	});

	it("skipOnboarding marks the wizard skipped for the session", async () => {
		const { skipOnboarding } = await load();
		skipOnboarding();
		expect(sessionStorage.getItem("aviary_onboarding_skipped")).toBe("1");
	});

	it("needs onboarding when no agent exists", async () => {
		const { needsOnboarding } = await load();
		await expect(needsOnboarding()).resolves.toBe(true);
		expect(store.fetchAgents).toHaveBeenCalledTimes(1);
	});

	it("keeps asking the server while no agent exists", async () => {
		const { needsOnboarding } = await load();
		await needsOnboarding();
		await expect(needsOnboarding()).resolves.toBe(true);
		expect(store.fetchAgents).toHaveBeenCalledTimes(2);
	});

	it("needs onboarding when only a built-in agent exists", async () => {
		store.agents = [{ name: "projects", builtin: true }];
		const { needsOnboarding } = await load();
		await expect(needsOnboarding()).resolves.toBe(true);
	});

	it("does not need onboarding once a user agent exists beside a built-in one", async () => {
		store.agents = [{ name: "projects", builtin: true }, { name: "assistant" }];
		const { needsOnboarding } = await load();
		await expect(needsOnboarding()).resolves.toBe(false);
	});

	it("does not need onboarding after it is skipped", async () => {
		const { needsOnboarding, skipOnboarding } = await load();
		skipOnboarding();
		await expect(needsOnboarding()).resolves.toBe(false);
		expect(store.fetchAgents).not.toHaveBeenCalled();
	});

	it("stops asking the server once an agent exists", async () => {
		store.agents = [{ name: "assistant" }];
		const { needsOnboarding } = await load();
		await expect(needsOnboarding()).resolves.toBe(false);
		store.agents = [];
		await expect(needsOnboarding()).resolves.toBe(false);
		expect(store.fetchAgents).toHaveBeenCalledTimes(1);
	});

	it("skips the wizard and stops retrying when agents cannot be read", async () => {
		store.error = "unavailable";
		const { needsOnboarding } = await load();
		await expect(needsOnboarding()).resolves.toBe(false);
		await expect(needsOnboarding()).resolves.toBe(false);
		expect(store.fetchAgents).toHaveBeenCalledTimes(1);
	});
});
