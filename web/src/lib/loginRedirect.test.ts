import { describe, expect, it } from "vitest";
import { afterLogin, loginRoute, safeRedirect } from "./loginRedirect";

// #3473: signing in returns to the requested page, but only a path on
// this origin, so a crafted ?redirect= cannot send a user off-site.

describe("safeRedirect", () => {
	it.each([
		"/system/logs?x=1",
		"/agents/bot/tasks/t/runs/r",
		"/agents/a%2Fb/chat#bottom",
		"/",
	])("accepts the same-origin path %s", (path) => {
		expect(safeRedirect(path)).toBe(path);
	});

	it.each([
		["an absolute URL", "https://evil.example/"],
		["a protocol-relative URL", "//evil.example"],
		["a backslash host", "/\\evil.example"],
		["a javascript: URL", "javascript:alert(1)"],
		["a relative path", "system/logs"],
		["a control character", "/\t/evil.example"],
		["the login page", "/login"],
		["the login page with a query", "/login?redirect=/agents"],
		["an empty string", ""],
		["null", null],
		["undefined", undefined],
	])("rejects %s", (_name, value) => {
		expect(safeRedirect(value)).toBeNull();
	});

	it("uses the first value of a repeated query", () => {
		expect(safeRedirect(["/system/logs", "/agents"])).toBe("/system/logs");
		expect(safeRedirect(["//evil.example", "/agents"])).toBeNull();
	});
});

describe("afterLogin", () => {
	it("goes to the requested page", () => {
		expect(afterLogin("/system/logs?x=1")).toBe("/system/logs?x=1");
	});

	it("falls back to /agents for a missing or unsafe target", () => {
		expect(afterLogin(undefined)).toBe("/agents");
		expect(afterLogin("//evil.example")).toBe("/agents");
	});
});

describe("loginRoute", () => {
	it("carries the page in ?redirect=", () => {
		expect(loginRoute("/system/logs?x=1")).toEqual({
			path: "/login",
			query: { redirect: "/system/logs?x=1" },
		});
	});

	it("drops a target that could not be followed", () => {
		expect(loginRoute("/login")).toBe("/login");
	});
});
