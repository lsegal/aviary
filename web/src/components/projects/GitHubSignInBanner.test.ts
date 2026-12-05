// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import type { GitHubSession } from "../../lib/projects";
import GitHubSignInBanner from "./GitHubSignInBanner.vue";

const session = (over: Partial<GitHubSession> = {}): GitHubSession => ({
	signedOut: true,
	signingIn: false,
	url: "",
	httpStatus: 0,
	since: "2026-12-05T00:00:00Z",
	windowUnavailable: "",
	lastError: "",
	...over,
});

let wrapper: VueWrapper | undefined;
const render = (over: Partial<GitHubSession> = {}, busy = false) => {
	wrapper = mount(GitHubSignInBanner, {
		props: { session: session(over), busy },
	});
	return wrapper;
};

const button = (w: VueWrapper, label: string) => {
	const found = w.findAll("button").find((b) => b.text() === label);
	if (!found) throw new Error(`no button ${label}`);
	return found;
};

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("GitHubSignInBanner", () => {
	it("renders nothing while the session is signed in", () => {
		const w = render({ signedOut: false });
		expect(w.find('[data-testid="github-signin-banner"]').exists()).toBe(false);
	});

	it("explains a signed-out session with its status and page", () => {
		const w = render({
			httpStatus: 404,
			url: "https://github.com/lsegal/aviary/issues",
		});
		const banner = w.get('[data-testid="github-signin-banner"]');
		expect(banner.attributes("role")).toBe("alert");
		expect(banner.text()).toContain("Signed out of GitHub in Aviary's browser");
		expect(banner.text()).toContain("GitHub answered 404");
		const link = banner.get("a");
		expect(link.attributes("href")).toBe(
			"https://github.com/lsegal/aviary/issues",
		);
		expect(link.attributes("target")).toBe("_blank");
		expect(w.find("form").exists()).toBe(false);
		expect(w.find('[data-testid="github-signin-no-window"]').exists()).toBe(
			false,
		);
	});

	it("falls back to a signed-out page without a status or url", () => {
		const w = render();
		expect(w.text()).toContain("GitHub served a signed-out page");
		expect(w.find("a").exists()).toBe(false);
	});

	it("shows the last sign-in error", () => {
		const w = render({ lastError: "sign-in timed out" });
		expect(w.text()).toContain("sign-in timed out");
	});

	it("emits signin and usePolling from its buttons", async () => {
		const w = render();
		await button(w, "Sign in to GitHub").trigger("click");
		await button(w, "Switch to gh polling").trigger("click");
		expect(w.emitted("signin")).toHaveLength(1);
		expect(w.emitted("usePolling")).toHaveLength(1);
	});

	it("disables its buttons while busy", () => {
		const w = render({}, true);
		expect(button(w, "Sign in to GitHub").attributes("disabled")).toBeDefined();
		expect(
			button(w, "Switch to gh polling").attributes("disabled"),
		).toBeDefined();
	});

	it("waits for the sign-in window without offering actions", () => {
		const w = render({
			signedOut: false,
			signingIn: true,
			windowUnavailable: "no display",
		});
		expect(w.text()).toContain("Waiting for you to sign in to GitHub");
		expect(w.text()).toContain("A sign-in window is open");
		expect(w.findAll("button")).toHaveLength(0);
		expect(w.find("form").exists()).toBe(false);
		expect(w.find('[data-testid="github-signin-no-window"]').exists()).toBe(
			false,
		);
	});

	describe("without a sign-in window", () => {
		it("explains why and offers a profile import instead", () => {
			const w = render({ windowUnavailable: "no display" });
			expect(w.get('[data-testid="github-signin-no-window"]').text()).toContain(
				"No window can open here (no display)",
			);
			expect(w.findAll("button").map((b) => b.text())).toEqual([
				"Switch to gh polling",
				"Import profile",
			]);
			expect(w.get("label").attributes("for")).toBe("github-profile-import");
		});

		it("keeps the import disabled until a profile is entered", async () => {
			const w = render({ windowUnavailable: "no display" });
			const submit = button(w, "Import profile");
			expect(submit.attributes("disabled")).toBeDefined();
			await w.get("input").setValue("   ");
			expect(submit.attributes("disabled")).toBeDefined();
			await w.get("form").trigger("submit");
			expect(w.emitted("import")).toBeUndefined();
		});

		it("emits the trimmed profile path on submit", async () => {
			const w = render({ windowUnavailable: "no display" });
			await w.get("input").setValue("  /home/me/aviary/browser  ");
			expect(
				button(w, "Import profile").attributes("disabled"),
			).toBeUndefined();
			await w.get("form").trigger("submit");
			expect(w.emitted("import")).toEqual([["/home/me/aviary/browser"]]);
		});

		it("disables the import while busy", async () => {
			const w = render({ windowUnavailable: "no display" }, true);
			await w.get("input").setValue("/p");
			expect(button(w, "Import profile").attributes("disabled")).toBeDefined();
		});
	});
});
