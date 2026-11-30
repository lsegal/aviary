// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import type { ConnectionStatus } from "../composables/useServerStatus";
import ConnectionIndicator from "./ConnectionIndicator.vue";

// #1886: the connection indicator names each state by shape, color, label
// and tooltip, and only retries when clicked while disconnected.

let wrapper: VueWrapper | null = null;

function mountIndicator(status: ConnectionStatus) {
	wrapper = mount(ConnectionIndicator, { props: { status } });
	return wrapper;
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("ConnectionIndicator", () => {
	it("shows a green WiFi icon when connected and ignores clicks", async () => {
		const w = mountIndicator("connected");
		const button = w.get('[data-testid="connection-status"]');
		expect(button.attributes("data-state")).toBe("connected");
		expect(button.attributes("aria-label")).toBe("Connected");
		expect(button.attributes("title")).toBe("Connected");
		expect(button.classes()).toContain("text-green-700");
		expect(button.classes()).toContain("cursor-default");
		expect(w.find("svg.animate-spin").exists()).toBe(false);
		await button.trigger("click");
		expect(w.emitted("retry")).toBeUndefined();
	});

	it("shows a red signal-slash icon when disconnected and retries on click", async () => {
		const w = mountIndicator("disconnected");
		const button = w.get('[data-testid="connection-status"]');
		expect(button.attributes("data-state")).toBe("disconnected");
		expect(button.attributes("aria-label")).toBe("Disconnected");
		expect(button.attributes("title")).toBe("Disconnected — click to retry");
		expect(button.classes()).toContain("text-red-600");
		expect(button.classes()).not.toContain("cursor-default");
		expect(w.find("svg.animate-spin").exists()).toBe(false);
		await button.trigger("click");
		await button.trigger("click");
		expect(w.emitted("retry")).toHaveLength(2);
	});

	it("shows an orange spinner while connecting and ignores clicks", async () => {
		const w = mountIndicator("connecting");
		const button = w.get('[data-testid="connection-status"]');
		expect(button.attributes("data-state")).toBe("connecting");
		expect(button.attributes("aria-label")).toBe("Connecting…");
		expect(button.attributes("title")).toBe("Connecting…");
		expect(button.classes()).toContain("text-orange-600");
		expect(button.classes()).toContain("cursor-default");
		expect(w.find("svg.animate-spin").exists()).toBe(true);
		await button.trigger("click");
		expect(w.emitted("retry")).toBeUndefined();
	});

	it("renders a distinct icon for each state", () => {
		const icons = (["connected", "disconnected", "connecting"] as const).map(
			(status) => {
				const w = mount(ConnectionIndicator, { props: { status } });
				const svg = w.get("svg").html();
				w.unmount();
				return svg;
			},
		);
		expect(new Set(icons).size).toBe(3);
	});

	it("switches state when the status prop changes", async () => {
		const w = mountIndicator("connecting");
		await w.setProps({ status: "disconnected" });
		const button = w.get('[data-testid="connection-status"]');
		expect(button.attributes("data-state")).toBe("disconnected");
		await button.trigger("click");
		expect(w.emitted("retry")).toHaveLength(1);
		await w.setProps({ status: "connected" });
		expect(button.attributes("aria-label")).toBe("Connected");
		await button.trigger("click");
		expect(w.emitted("retry")).toHaveLength(1);
	});
});
