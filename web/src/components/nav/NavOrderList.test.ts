// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick, ref } from "vue";
import type { NavEditItem } from "../../lib/navEditGroups";
import {
	emptyNavPrefs,
	type NavList,
	type NavPrefs,
	withOrder,
} from "../../lib/navPrefs";

// The preferences store is the external boundary: keep it in memory and
// record what the list asks it to save.
const prefs = ref<NavPrefs>(emptyNavPrefs());
const setOrder = vi.fn((list: NavList, shown: string[]) => {
	prefs.value = {
		...prefs.value,
		order: {
			...prefs.value.order,
			[list]: withOrder(prefs.value.order[list], shown),
		},
	};
});
const setHidden = vi.fn((list: NavList, key: string, hide: boolean) => {
	const rest = (prefs.value.hidden[list] ?? []).filter((k) => k !== key);
	prefs.value = {
		...prefs.value,
		hidden: { ...prefs.value.hidden, [list]: hide ? [...rest, key] : rest },
	};
});

vi.mock("../../composables/useNavPrefs", () => ({
	useNavPrefs: () => ({
		prefs,
		setOrder,
		setHidden,
		isHidden: (list: NavList, key: string) =>
			prefs.value.hidden[list]?.includes(key) ?? false,
	}),
}));

import NavOrderList from "./NavOrderList.vue";

const items: NavEditItem[] = [
	{ key: "chat", label: "Chat" },
	{ key: "tasks", label: "Tasks" },
	{ key: "logs", label: "Logs" },
];

let wrapper: VueWrapper | undefined;

function mountList() {
	wrapper = mount(NavOrderList, {
		props: { list: "agentPages", title: "Agent pages", items },
		attachTo: document.body,
	});
	return wrapper;
}

function labels(w: VueWrapper): string[] {
	return w
		.findAll('[data-testid="nav-edit-row"]')
		.map((row) => row.find("span").text());
}

function row(w: VueWrapper, key: string) {
	return w.get(`[data-testid="nav-edit-row"][data-key="${key}"]`);
}

beforeEach(() => {
	prefs.value = emptyNavPrefs();
	setOrder.mockClear();
	setHidden.mockClear();
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	document.body.innerHTML = "";
});

describe("NavOrderList", () => {
	it("renders the title and one row per item in default order", () => {
		const w = mountList();
		expect(w.find('[data-testid="nav-edit-agentPages"]').exists()).toBe(true);
		expect(w.get("h4").text()).toBe("Agent pages");
		expect(labels(w)).toEqual(["Chat", "Tasks", "Logs"]);
		expect(
			w.get('[data-testid="nav-edit-handle"]').attributes("aria-label"),
		).toBe("Drag Chat");
	});

	it("follows the saved order", () => {
		prefs.value = {
			...prefs.value,
			order: { ...prefs.value.order, agentPages: ["logs", "chat", "tasks"] },
		};
		expect(labels(mountList())).toEqual(["Logs", "Chat", "Tasks"]);
	});

	it("disables moving the first row up and the last row down", () => {
		const w = mountList();
		const ups = w.findAll('[data-testid="nav-edit-up"]');
		const downs = w.findAll('[data-testid="nav-edit-down"]');
		expect(ups[0].attributes("disabled")).toBeDefined();
		expect(ups[1].attributes("disabled")).toBeUndefined();
		expect(downs[2].attributes("disabled")).toBeDefined();
		expect(downs[1].attributes("disabled")).toBeUndefined();
	});

	it("moves a row down and keeps focus on its down button", async () => {
		const w = mountList();
		await row(w, "chat").get('[data-testid="nav-edit-down"]').trigger("click");
		await nextTick();
		expect(setOrder).toHaveBeenCalledWith("agentPages", [
			"tasks",
			"chat",
			"logs",
		]);
		expect(labels(w)).toEqual(["Tasks", "Chat", "Logs"]);
		expect(document.activeElement).toBe(
			row(w, "chat").get('[data-testid="nav-edit-down"]').element,
		);
	});

	it("moves a row up and keeps focus on its up button", async () => {
		const w = mountList();
		await row(w, "logs").get('[data-testid="nav-edit-up"]').trigger("click");
		await nextTick();
		expect(setOrder).toHaveBeenCalledWith("agentPages", [
			"chat",
			"logs",
			"tasks",
		]);
		expect(labels(w)).toEqual(["Chat", "Logs", "Tasks"]);
		expect(document.activeElement).toBe(
			row(w, "logs").get('[data-testid="nav-edit-up"]').element,
		);
	});

	it("saves the order when a handle is moved with the arrow keys", async () => {
		const w = mountList();
		await row(w, "tasks")
			.get('[data-testid="nav-edit-handle"]')
			.trigger("keydown", { key: "ArrowUp" });
		expect(setOrder).toHaveBeenCalledWith("agentPages", [
			"tasks",
			"chat",
			"logs",
		]);
		expect(labels(w)).toEqual(["Tasks", "Chat", "Logs"]);
	});

	it("hides a row and shows it again", async () => {
		const w = mountList();
		const toggle = () =>
			row(w, "tasks").get('[data-testid="nav-edit-visibility"]');

		expect(toggle().attributes("aria-label")).toBe("Hide Tasks");
		expect(toggle().attributes("aria-pressed")).toBe("true");
		expect(row(w, "tasks").attributes("data-hidden")).toBeUndefined();

		await toggle().trigger("click");
		expect(setHidden).toHaveBeenLastCalledWith("agentPages", "tasks", true);
		expect(toggle().attributes("aria-label")).toBe("Show Tasks");
		expect(toggle().attributes("title")).toBe("Show");
		expect(toggle().attributes("aria-pressed")).toBe("false");
		expect(row(w, "tasks").attributes("data-hidden")).toBe("true");
		expect(row(w, "tasks").classes()).toContain("opacity-60");
		expect(row(w, "tasks").get("span").classes()).toContain("line-through");
		// Hidden rows stay listed so they can be shown again.
		expect(labels(w)).toEqual(["Chat", "Tasks", "Logs"]);

		await toggle().trigger("click");
		expect(setHidden).toHaveBeenLastCalledWith("agentPages", "tasks", false);
		expect(toggle().attributes("aria-label")).toBe("Hide Tasks");
		expect(row(w, "tasks").attributes("data-hidden")).toBeUndefined();
		expect(row(w, "tasks").classes()).not.toContain("opacity-60");
	});
});
