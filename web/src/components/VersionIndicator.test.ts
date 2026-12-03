// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import type { ConnectionStatus } from "../composables/useServerStatus";
import VersionIndicator from "./VersionIndicator.vue";

// #2203: the version indicator shows the running version (linked to release
// notes for release builds), a placeholder while it is unknown, and an update
// button that emits upgrade when a newer version exists.

let wrapper: VueWrapper | null = null;

type Props = {
	version?: string;
	latestVersion?: string;
	status?: ConnectionStatus;
	upgradeAvailable?: boolean;
	disabled?: boolean;
};

function mountIndicator(props: Props = {}) {
	wrapper = mount(VersionIndicator, {
		props: {
			version: "",
			latestVersion: "",
			status: "connected",
			upgradeAvailable: false,
			...props,
		},
	});
	return wrapper;
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("VersionIndicator", () => {
	it("links a release version to its release notes", () => {
		const w = mountIndicator({ version: "v1.2.3" });
		const link = w.get('[data-testid="server-version"]');
		expect(link.element.tagName).toBe("A");
		expect(link.text()).toBe("v1.2.3");
		expect(link.attributes("href")).toBe(
			"https://github.com/lsegal/aviary/releases/tag/v1.2.3",
		);
		expect(link.attributes("target")).toBe("_blank");
		expect(link.attributes("rel")).toBe("noopener noreferrer");
		expect(link.attributes("aria-label")).toBe("Release notes for v1.2.3");
		expect(link.attributes("title")).toBe("Release notes for v1.2.3");
	});

	it("shows a dev build's commit SHA shortened as plain text", () => {
		const sha = "0123456789abcdef0123456789abcdef01234567";
		const w = mountIndicator({ version: sha });
		const label = w.get('[data-testid="server-version"]');
		expect(label.element.tagName).toBe("SPAN");
		expect(label.text()).toBe("0123456");
		expect(label.attributes("title")).toBe("Version 0123456");
		expect(label.attributes("href")).toBeUndefined();
	});

	it("shows an ellipsis while the version is still loading", () => {
		const w = mountIndicator({ status: "connecting" });
		const label = w.get('[data-testid="server-version"]');
		expect(label.element.tagName).toBe("SPAN");
		expect(label.text()).toBe("…");
		expect(label.attributes("title")).toBe("Version …");
	});

	it("shows a dash when disconnected with no known version", () => {
		const w = mountIndicator({ status: "disconnected" });
		expect(w.get('[data-testid="server-version"]').text()).toBe("—");
	});

	it("hides the update button when no upgrade is available", () => {
		const w = mountIndicator({ version: "v1.2.3", latestVersion: "v1.3.0" });
		expect(w.find('[data-testid="update-icon"]').exists()).toBe(false);
	});

	it("names the latest version on the update button and emits upgrade on click", async () => {
		const w = mountIndicator({
			version: "v1.2.3",
			latestVersion: "v1.3.0",
			upgradeAvailable: true,
		});
		const button = w.get('[data-testid="update-icon"]');
		expect(button.attributes("aria-label")).toBe("Update available: v1.3.0");
		expect(button.attributes("title")).toBe("Update available: v1.3.0");
		expect(button.attributes("disabled")).toBeUndefined();
		await button.trigger("click");
		expect(w.emitted("upgrade")).toEqual([[]]);
	});

	it("labels the update button generically without a latest version", () => {
		const w = mountIndicator({ version: "v1.2.3", upgradeAvailable: true });
		const button = w.get('[data-testid="update-icon"]');
		expect(button.attributes("aria-label")).toBe("Update available");
		expect(button.attributes("title")).toBe("Update available");
	});

	it("disables the update button and ignores clicks when disabled", async () => {
		const w = mountIndicator({
			version: "v1.2.3",
			latestVersion: "v1.3.0",
			upgradeAvailable: true,
			disabled: true,
		});
		const button = w.get('[data-testid="update-icon"]');
		expect(button.attributes("disabled")).toBeDefined();
		await button.trigger("click");
		expect(w.emitted("upgrade")).toBeUndefined();
	});
});
