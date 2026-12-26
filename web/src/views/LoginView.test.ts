// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { LoginResult } from "../stores/auth";
import LoginView from "./LoginView.vue";

// #1969: the login page trims the token, sends it to the auth store, and
// either routes to /agents (or the page in ?redirect=, #3473) or shows an
// error.

const login = vi.fn<(token: string) => Promise<LoginResult>>();

vi.mock("../stores/auth", () => ({
	useAuthStore: () => ({ login }),
}));

let wrapper: VueWrapper | undefined;
let router: Router;

async function mountView(at = "/login") {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/login", component: { template: "<div />" } },
			{ path: "/agents", component: { template: "<div />" } },
			{ path: "/system/logs", component: { template: "<div />" } },
		],
	});
	await router.push(at);
	await router.isReady();
	wrapper = mount(LoginView, { global: { plugins: [router] } });
	return wrapper;
}

async function submitToken(w: VueWrapper, token: string) {
	await w.get("#token").setValue(token);
	await w.get("form").trigger("submit");
}

beforeEach(() => {
	login.mockReset();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("LoginView", () => {
	it("renders the token form with no error", async () => {
		const w = await mountView();
		expect(w.get("h1").text()).toBe("Aviary");
		expect(w.get("#token").attributes("type")).toBe("password");
		expect(w.get("button[type=submit]").text()).toBe("Log in");
		expect(w.get("button[type=submit]").attributes("disabled")).toBeUndefined();
		expect(w.text()).not.toContain("Invalid token");
	});

	it("logs in with the trimmed token and routes to /agents", async () => {
		login.mockResolvedValue("ok");
		const w = await mountView();
		await submitToken(w, "  aviary_secret \n");
		await flushPromises();
		expect(login).toHaveBeenCalledExactlyOnceWith("aviary_secret");
		expect(router.currentRoute.value.path).toBe("/agents");
		expect(w.text()).not.toContain("Invalid token");
	});

	it("returns to the page named in ?redirect= after signing in", async () => {
		login.mockResolvedValue("ok");
		const w = await mountView("/login?redirect=%2Fsystem%2Flogs%3Fx%3D1");
		await submitToken(w, "tok");
		await flushPromises();
		expect(router.currentRoute.value.fullPath).toBe("/system/logs?x=1");
	});

	it.each(["https://evil.example/", "//evil.example", "/\\evil.example"])(
		"ignores the off-site redirect %s",
		async (target) => {
			login.mockResolvedValue("ok");
			const w = await mountView(
				`/login?redirect=${encodeURIComponent(target)}`,
			);
			await submitToken(w, "tok");
			await flushPromises();
			expect(router.currentRoute.value.path).toBe("/agents");
		},
	);

	it("shows an invalid-token error and stays on the page for a 401", async () => {
		login.mockResolvedValue("invalid");
		const w = await mountView();
		await submitToken(w, "wrong");
		await flushPromises();
		expect(login).toHaveBeenCalledWith("wrong");
		expect(router.currentRoute.value.path).toBe("/login");
		expect(w.text()).toContain("Invalid token. Please try again.");
		expect(w.get("button[type=submit]").text()).toBe("Log in");
		expect(w.get("button[type=submit]").attributes("disabled")).toBeUndefined();
	});

	it("disables the button while login is pending", async () => {
		let resolve!: (result: LoginResult) => void;
		login.mockReturnValue(
			new Promise<LoginResult>((r) => {
				resolve = r;
			}),
		);
		const w = await mountView();
		await submitToken(w, "tok");
		const button = w.get("button[type=submit]");
		expect(button.attributes("disabled")).toBeDefined();
		expect(button.text()).toBe("Logging in…");

		resolve("invalid");
		await flushPromises();
		expect(button.attributes("disabled")).toBeUndefined();
		expect(button.text()).toBe("Log in");
	});

	it("clears the previous error on the next submit", async () => {
		login.mockResolvedValueOnce("invalid");
		const w = await mountView();
		await submitToken(w, "wrong");
		await flushPromises();
		expect(w.text()).toContain("Invalid token. Please try again.");

		let resolve!: (result: LoginResult) => void;
		login.mockReturnValueOnce(
			new Promise<LoginResult>((r) => {
				resolve = r;
			}),
		);
		await submitToken(w, "right");
		expect(w.text()).not.toContain("Invalid token");

		resolve("ok");
		await flushPromises();
		expect(router.currentRoute.value.path).toBe("/agents");
		expect(w.text()).not.toContain("Invalid token");
	});
	// #3472: server errors and network failures are not a bad token, and the
	// button comes back either way.
	it.each([
		["error", "The server returned an error. Try again."],
		["unreachable", "Can't reach the server. Try again."],
	] as const)(
		"shows a %s message instead of an invalid token",
		async (result, message) => {
			login.mockResolvedValue(result);
			const w = await mountView();
			await submitToken(w, "right");
			await flushPromises();
			expect(router.currentRoute.value.path).toBe("/login");
			expect(w.text()).toContain(message);
			expect(w.text()).not.toContain("Invalid token");
			expect(w.get("button[type=submit]").text()).toBe("Log in");
			expect(
				w.get("button[type=submit]").attributes("disabled"),
			).toBeUndefined();
		},
	);

	it("re-enables the button when login throws", async () => {
		login.mockRejectedValue(new Error("boom"));
		const w = await mountView();
		await submitToken(w, "tok");
		await flushPromises();
		expect(w.text()).toContain("The server returned an error. Try again.");
		expect(w.get("button[type=submit]").text()).toBe("Log in");
		expect(w.get("button[type=submit]").attributes("disabled")).toBeUndefined();
	});
});
