// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick, ref } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import type { AppNotification } from "../../lib/notifications";

// #2248: the notification center bell (#1215). The notifications store is the
// external boundary, so it is replaced with a stub whose history and unread
// count each test controls. The radix popover and router are real.

const store = vi.hoisted(() => ({
	history: null as unknown as import("vue").Ref<AppNotification[]>,
	unread: null as unknown as import("vue").Ref<number>,
	refresh: vi.fn(),
	open: vi.fn(),
	markRead: vi.fn(),
	clear: vi.fn(),
	pauseTask: vi.fn(),
}));

vi.mock("../../composables/useNotifications", () => ({
	useNotifications: () => store,
}));

import NotificationBell from "./NotificationBell.vue";

let wrapper: VueWrapper | null = null;
let router: Router;

function notification(over: Partial<AppNotification> = {}): AppNotification {
	return {
		id: "n1",
		type: "job.failed",
		severity: "error",
		title: "Job failed",
		section: "jobs",
		time: new Date(Date.now() - 5 * 60_000).toISOString(),
		read: false,
		count: 1,
		delivery: "small",
		...over,
	};
}

async function mountBell(props: Record<string, unknown> = {}) {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/", component: { template: "<div />" } },
			{ path: "/system/notifications", component: { template: "<div />" } },
		],
	});
	await router.push("/");
	await router.isReady();
	wrapper = mount(NotificationBell, {
		props,
		attachTo: document.body,
		global: { plugins: [router] },
	});
	return wrapper;
}

function bell() {
	return document.querySelector<HTMLButtonElement>(
		'[data-testid="notification-bell"]',
	) as HTMLButtonElement;
}

function center() {
	return document.querySelector<HTMLElement>(
		'[data-testid="notification-center"]',
	);
}

function all(testid: string) {
	return Array.from(
		document.querySelectorAll<HTMLElement>(`[data-testid="${testid}"]`),
	);
}

async function openCenter() {
	bell().click();
	await flushPromises();
	await nextTick();
	expect(center()).not.toBeNull();
}

beforeEach(() => {
	store.history = ref<AppNotification[]>([]);
	store.unread = ref(0);
	for (const fn of [
		store.refresh,
		store.open,
		store.markRead,
		store.clear,
		store.pauseTask,
	])
		fn.mockReset();
	store.refresh.mockResolvedValue(undefined);
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
});

describe("NotificationBell", () => {
	it("renders a closed bell with no unread badge", async () => {
		await mountBell();
		expect(bell().getAttribute("aria-label")).toBe("Notifications");
		expect(bell().getAttribute("title")).toBe("Notifications");
		expect(bell().className).toContain("h-8 w-8");
		expect(bell().className).toContain("text-gray-500");
		expect(all("notification-unread")).toHaveLength(0);
		expect(center()).toBeNull();
		expect(store.refresh).not.toHaveBeenCalled();
	});

	it("shows the unread count in the badge and label, capped at 99+", async () => {
		store.unread.value = 3;
		await mountBell();
		expect(all("notification-unread")[0]?.textContent?.trim()).toBe("3");
		expect(bell().getAttribute("aria-label")).toBe(
			"Notifications, 3 unread",
		);

		store.unread.value = 150;
		await nextTick();
		expect(all("notification-unread")[0]?.textContent?.trim()).toBe("99+");
		expect(bell().getAttribute("title")).toBe("Notifications, 150 unread");
	});

	it("uses rail sizing when rail is set", async () => {
		await mountBell({ rail: true });
		expect(bell().className).toContain("h-10 w-10");
	});

	it("opens to an empty list, refreshes, and disables both actions", async () => {
		await mountBell();
		// With only disabled buttons and a link to focus, radix's auto-focus
		// lands outside the content in happy-dom and dismisses it on the next
		// task, so assert the open state right after it renders.
		bell().click();
		await nextTick();
		expect(center()).not.toBeNull();
		expect(store.refresh).toHaveBeenCalledTimes(1);
		expect(bell().className).toContain("bg-white");
		expect(all("notification-empty")).toHaveLength(1);
		expect(all("notification-list")).toHaveLength(0);
		const markAll = all("notification-mark-all-read")[0] as HTMLButtonElement;
		const clear = all("notification-clear")[0] as HTMLButtonElement;
		expect(markAll.disabled).toBe(true);
		expect(clear.disabled).toBe(true);
	});

	it("lists notifications with read state, severity, count and body", async () => {
		store.unread.value = 1;
		store.history.value = [
			notification({
				id: "a",
				title: "Build broke",
				body: "line 1",
				count: 4,
			}),
			notification({
				id: "b",
				type: "job.done",
				severity: "success",
				title: "Merged",
				read: true,
			}),
			notification({
				id: "c",
				severity: "bogus" as AppNotification["severity"],
				title: "Odd",
			}),
		];
		await mountBell();
		await openCenter();

		const items = all("notification-item");
		expect(items).toHaveLength(3);
		expect(items.map((i) => i.dataset.read)).toEqual([
			"false",
			"true",
			"false",
		]);
		expect(items.map((i) => i.dataset.type)).toEqual([
			"job.failed",
			"job.done",
			"job.failed",
		]);
		expect(items[0]?.textContent).toContain("Build broke");
		expect(items[0]?.textContent).toContain("×4");
		expect(items[0]?.textContent).toContain("line 1");
		expect(items[0]?.textContent).toContain("5m");
		expect(items[1]?.textContent).not.toContain("×");

		const dot = (i: number) => items[i]?.querySelector("span") as HTMLElement;
		expect(dot(0).className).toContain("bg-red-500");
		expect(dot(1).className).toContain("bg-transparent");
		expect(dot(2).className).toContain("bg-blue-500");
		expect(
			items[0]?.querySelector(".font-semibold")?.textContent?.trim(),
		).toBe("Build broke");
		expect(items[1]?.querySelector(".font-semibold")).toBeNull();
	});

	it("marks all read and clears through the store", async () => {
		store.unread.value = 1;
		store.history.value = [notification()];
		await mountBell();
		await openCenter();

		const markAll = all("notification-mark-all-read")[0] as HTMLButtonElement;
		const clear = all("notification-clear")[0] as HTMLButtonElement;
		expect(markAll.disabled).toBe(false);
		expect(clear.disabled).toBe(false);
		markAll.click();
		clear.click();
		expect(store.markRead).toHaveBeenCalledWith();
		expect(store.clear).toHaveBeenCalledWith();
	});

	it("opens a clicked notification and closes the center", async () => {
		const n = notification({ id: "x", link: "/jobs/1" });
		store.history.value = [n];
		await mountBell();
		await openCenter();

		all("notification-item")[0]?.click();
		await flushPromises();
		expect(store.open).toHaveBeenCalledTimes(1);
		expect(store.open.mock.calls[0]?.[0]).toMatchObject({ id: "x" });
		expect(center()).toBeNull();
		expect(bell().className).toContain("text-gray-500");
	});

	it("offers a pause action for repeatedly failing tasks", async () => {
		store.history.value = [
			notification({ id: "p", pauseTask: "bot/nightly" }),
			notification({ id: "q" }),
		];
		await mountBell();
		await openCenter();

		const pauses = all("notification-pause");
		expect(pauses).toHaveLength(1);
		expect(pauses[0]?.textContent?.trim()).toBe("Pause bot/nightly");
		pauses[0]?.click();
		expect(store.pauseTask).toHaveBeenCalledTimes(1);
		expect(store.pauseTask.mock.calls[0]?.[0]).toMatchObject({
			id: "p",
			pauseTask: "bot/nightly",
		});
	});

	it("navigates to notification settings and closes the center", async () => {
		store.history.value = [notification()];
		await mountBell();
		await openCenter();

		const link = all("notification-settings-link")[0] as HTMLAnchorElement;
		expect(link.getAttribute("href")).toBe("/system/notifications");
		link.click();
		await flushPromises();
		expect(router.currentRoute.value.path).toBe("/system/notifications");
		expect(center()).toBeNull();
	});

	it("does not refresh again when closing", async () => {
		store.history.value = [notification()];
		await mountBell();
		await openCenter();
		bell().click();
		await flushPromises();
		expect(center()).toBeNull();
		expect(store.refresh).toHaveBeenCalledTimes(1);
	});
});
