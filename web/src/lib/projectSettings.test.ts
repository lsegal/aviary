import { describe, expect, it } from "vitest";
import { isListed, projectOwner, targetKey } from "./projectSettings";

describe("targetKey", () => {
	it("gives every spelling of one repository the same key", () => {
		const key = targetKey("acme/one");
		expect(key).not.toBe("");
		for (const spelling of [
			"https://github.com/acme/one",
			"https://github.com/acme/one/",
			"https://github.com/Acme/One.git",
			"ACME/ONE/",
			" acme/one ",
		])
			expect(targetKey(spelling), spelling).toBe(key);
	});

	it("keeps distinct boards of one repository apart", () => {
		const keys = [
			"acme/one",
			"https://github.com/acme/one/discussions",
			"https://github.com/acme/one/discussions/categories/q-a",
			"https://github.com/acme/one/projects/1",
			"https://github.com/orgs/acme/projects/1",
			"https://github.com/users/acme/projects/1",
		].map(targetKey);
		expect(keys.every(Boolean)).toBe(true);
		expect(new Set(keys).size).toBe(keys.length);
		expect(targetKey("https://github.com/orgs/Acme/projects/1/")).toBe(
			targetKey("https://github.com/orgs/acme/projects/1"),
		);
	});

	it("is empty for a value that is not a target", () => {
		for (const bad of [
			"not a valid target!!",
			"",
			"acme",
			"acme/one//",
			"http://github.com/acme/one",
			"https://example.com/acme/one",
			"https://github.com/acme/one?x=1",
			"https://github.com/acme/one?",
			"https://github.com/acme/one#readme",
			"https://github.com/acme/one#",
			"https://user@github.com/acme/one",
			"https://user:secret@github.com/acme/one",
			"https://:secret@github.com/acme/one",
			"https://github.com:8443/acme/one",
			"https://github.com/acme/one/issues",
		])
			expect(targetKey(bad), bad).toBe("");
	});
});

describe("isListed and projectOwner", () => {
	const config = {
		agents: [
			{ name: "bot", projects: [{ target: "acme/one" }] },
			{ name: "other", projects: [{ target: "odd target" }] },
		],
	};

	it("match a project however it is spelled", () => {
		expect(
			isListed(config.agents[0].projects, "https://github.com/acme/one"),
		).toBe(true);
		expect(isListed(config.agents[0].projects, "ACME/ONE/")).toBe(true);
		expect(isListed(config.agents[0].projects, "acme/two")).toBe(false);
		expect(
			projectOwner(config as never, "https://github.com/ACME/one.git"),
		).toBe("bot");
		expect(projectOwner(config as never, " Odd Target ")).toBe("other");
		expect(projectOwner(config as never, "acme/two")).toBe("");
	});
});
