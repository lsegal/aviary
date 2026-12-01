// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, onMounted, reactive } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import App from "./App.vue";
import { pageKey, remountPage } from "./lib/pageRefresh";

// #2004: App is the root shell. It shows a full-screen notice while the
// server is unreachable, renders the routed page keyed by pageKey so
// pull-to-refresh remounts it (#1821), and hosts the unsaved-changes dialog.

const m = vi.hoisted(() => ({
	auth: null as unknown as { serverUnavailable: boolean },
}));

vi.mock("./stores/auth", () => ({
	useAuthStore: () => m.auth,
}));
vi.mock("./components/UnsavedChangesDialog.vue", () => ({
	default: { name: "UnsavedChangesDialog", render: () => null },
}));

let mounts = 0;
const HomePage = defineComponent({
	setup() {
		onMounted(() => {
			mounts += 1;
		});
		return () => h("main", { "data-testid": "home-page" }, "Home");
	},
});
const OtherPage = defineComponent({
	render: () => h("main", { "data-testid": "other-page" }, "Other"),
});

let wrapper: VueWrapper | null = null;
let router: Router;

async function mountApp(path = "/") {
	router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/", component: HomePage },
			{ path: "/other", component: OtherPage },
		],
	});
	await router.push(path);
	await router.isReady();
	wrapper = mount(App, { global: { plugins: [router] } });
	await flushPromises();
	return wrapper;
}

beforeEach(() => {
	m.auth = reactive({ serverUnavailable: false });
	pageKey.value = 0;
	mounts = 0;
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("App", () => {
	it("renders the routed page without the unavailable notice", async () => {
		const w = await mountApp();
		expect(w.find('[data-testid="home-page"]').exists()).toBe(true);
		expect(w.find('[data-testid="server-unavailable"]').exists()).toBe(false);
		expect(w.findComponent({ name: "UnsavedChangesDialog" }).exists()).toBe(
			true,
		);
	});

	it("shows the unavailable notice only while the server is unreachable", async () => {
		const w = await mountApp();
		m.auth.serverUnavailable = true;
		await nextTick();
		const notice = w.find('[data-testid="server-unavailable"]');
		expect(notice.exists()).toBe(true);
		expect(notice.attributes("role")).toBe("status");
		expect(notice.text()).toContain("Server unavailable, reconnecting…");
		// The routed page stays mounted underneath.
		expect(w.find('[data-testid="home-page"]').exists()).toBe(true);

		m.auth.serverUnavailable = false;
		await nextTick();
		expect(w.find('[data-testid="server-unavailable"]').exists()).toBe(false);
	});

	it("renders the page for the current route", async () => {
		const w = await mountApp("/other");
		expect(w.find('[data-testid="other-page"]').exists()).toBe(true);
		await router.push("/");
		await flushPromises();
		expect(w.find('[data-testid="home-page"]').exists()).toBe(true);
		expect(w.find('[data-testid="other-page"]').exists()).toBe(false);
	});

	it("remounts the page when pageKey changes", async () => {
		const w = await mountApp();
		expect(mounts).toBe(1);
		const first = w.find('[data-testid="home-page"]').element;

		remountPage();
		await flushPromises();
		expect(mounts).toBe(2);
		expect(w.find('[data-testid="home-page"]').element).not.toBe(first);
	});
});
