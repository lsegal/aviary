// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { ref } from "vue";
import type { AppNotification } from "../../lib/notifications";

// #2204: the banner stack across the top of the page (#1215) for important
// notifications. The notifications store is the external boundary, so it is
// replaced with a stub whose banners list each test controls.

const store = vi.hoisted(() => ({
	banners: null as unknown as import("vue").Ref<AppNotification[]>,
	open: vi.fn(),
	pauseTask: vi.fn(),
	dismissBanner: vi.fn(),
}));

vi.mock("../../composables/useNotifications", () => ({
	useNotifications: () => store,
}));

import NotificationBanners from "./NotificationBanners.vue";

let wrapper: VueWrapper | null = null;

function notification(over: Partial<AppNotification> = {}): AppNotification {
	return {
		id: "n1",
		type: "job.failed",
		severity: "error",
		title: "Job failed",
		section: "jobs",
		time: "2026-12-02T00:00:00Z",
		read: false,
		count: 1,
		delivery: "banner",
		...over,
	} as AppNotification;
}

function mountBanners(list: AppNotification[]) {
	store.banners.value = list;
	wrapper = mount(NotificationBanners);
	return wrapper;
}

beforeEach(() => {
	store.banners = ref<AppNotification[]>([]);
	store.open.mockReset();
	store.pauseTask.mockReset();
	store.dismissBanner.mockReset();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("NotificationBanners", () => {
	it("renders no banners when there are none", () => {
		const w = mountBanners([]);
		expect(w.find('[aria-live="assertive"]').exists()).toBe(true);
		expect(w.findAll('[data-testid="notification-banner"]')).toHaveLength(0);
	});

	it("renders one alert per banner with its title, body and severity tone", () => {
		const w = mountBanners([
			notification({
				id: "a",
				severity: "error",
				title: "Build broke",
				body: "line 1\nline 2",
			}),
			notification({ id: "b", severity: "success", title: "Merged" }),
			notification({ id: "c", severity: "warning", title: "Slow" }),
			notification({ id: "d", severity: "info", title: "FYI" }),
		]);
		const banners = w.findAll('[data-testid="notification-banner"]');
		expect(banners).toHaveLength(4);
		expect(banners.map((b) => b.attributes("data-severity"))).toEqual([
			"error",
			"success",
			"warning",
			"info",
		]);
		expect(banners.every((b) => b.attributes("role") === "alert")).toBe(true);
		expect(banners[0].text()).toContain("Build broke");
		expect(banners[0].text()).toContain("line 1\nline 2");
		expect(banners[0].classes()).toContain("bg-red-50");
		expect(banners[1].classes()).toContain("bg-emerald-50");
		expect(banners[2].classes()).toContain("bg-amber-50");
		expect(banners[3].classes()).toContain("bg-blue-50");
		expect(banners[1].text()).not.toContain("×");
		// Every banner shows a severity icon next to the dismiss icon.
		expect(banners[0].findAll("svg")).toHaveLength(2);
	});

	it("falls back to the info tone and icon for an unknown severity", () => {
		const w = mountBanners([
			notification({ severity: "critical" as AppNotification["severity"] }),
		]);
		const banner = w.get('[data-testid="notification-banner"]');
		expect(banner.attributes("data-severity")).toBe("critical");
		expect(banner.classes()).toContain("bg-blue-50");
		expect(banner.findAll("svg")).toHaveLength(2);
	});

	it("shows the repeat count only when a notification repeated", () => {
		const w = mountBanners([notification({ count: 3, title: "Retrying" })]);
		const title = w.get('[data-testid="notification-banner"] button span');
		expect(title.text()).toBe("Retrying×3");
		expect(w.find('[data-testid="notification-banner"]').text()).not.toContain(
			"undefined",
		);
	});

	it("opens the notification when its text is clicked", async () => {
		const n = notification({ link: "/jobs/1" });
		const w = mountBanners([n]);
		await w.get('[data-testid="notification-banner"] button').trigger("click");
		expect(store.open).toHaveBeenCalledWith(n);
		expect(store.dismissBanner).not.toHaveBeenCalled();
	});

	it("offers Pause only for a notification with a pausable task", async () => {
		const plain = notification({ id: "plain" });
		const pausable = notification({ id: "pausable", pauseTask: "agent/task" });
		const w = mountBanners([plain, pausable]);
		const pauses = w.findAll('[data-testid="notification-banner-pause"]');
		expect(pauses).toHaveLength(1);
		expect(pauses[0].text()).toBe("Pause");
		await pauses[0].trigger("click");
		expect(store.pauseTask).toHaveBeenCalledWith(pausable);
		expect(store.open).not.toHaveBeenCalled();
	});

	it("dismisses a banner by ID", async () => {
		const w = mountBanners([
			notification({ id: "x1" }),
			notification({ id: "x2" }),
		]);
		const dismiss = w.findAll('button[aria-label="Dismiss"]');
		expect(dismiss).toHaveLength(2);
		await dismiss[1].trigger("click");
		expect(store.dismissBanner).toHaveBeenCalledWith("x2");
	});

	it("updates as banners are added and removed", async () => {
		const w = mountBanners([notification({ id: "first" })]);
		store.banners.value = [
			...store.banners.value,
			notification({ id: "second", title: "Second" }),
		];
		await w.vm.$nextTick();
		expect(w.findAll('[data-testid="notification-banner"]')).toHaveLength(2);
		store.banners.value = [];
		await w.vm.$nextTick();
		expect(w.findAll('[data-testid="notification-banner"]')).toHaveLength(0);
	});
});
