// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it, vi } from "vitest";
import { reactive } from "vue";
import { AppSelect } from "../ui/select";
import { settingsViewContextKey } from "./context";
import SettingsSessionsTab from "./SettingsSessionsTab.vue";

interface Session {
	id: string;
	name: string;
	is_processing?: boolean;
	deletable?: boolean;
	updated_at: string;
}

let wrapper: VueWrapper | null = null;

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

function makeContext(
	over: Partial<{
		activeTab: string;
		sessionAgent: string;
		sessionLoading: boolean;
		sessions: Session[];
	}> = {},
) {
	return reactive({
		activeTab: "sessions",
		draft: { agents: [{ name: "alpha" }, { name: "beta" }] },
		sessionAgent: "alpha",
		sessionLoading: false,
		sessions: [] as Session[],
		loadSessions: vi.fn(),
		createSession: vi.fn(),
		stopSession: vi.fn(),
		askRemoveSession: vi.fn(),
		chatDisplayName: (s: Session) => `name:${s.name}`,
		sessionActivityAt: (s: Session) => s.updated_at,
		formatDate: (v: string) => `date:${v}`,
		...over,
	});
}

function mountTab(context: ReturnType<typeof makeContext>) {
	wrapper = mount(SettingsSessionsTab, {
		global: {
			provide: { [settingsViewContextKey as symbol]: context },
			stubs: { AppSelect: true },
		},
	});
	return wrapper;
}

function button(w: VueWrapper, label: string) {
	const found = w.findAll("button").find((b) => b.text().includes(label));
	if (!found) throw new Error(`no button ${label}`);
	return found;
}

const session = (over: Partial<Session> = {}): Session => ({
	id: "s1",
	name: "first",
	updated_at: "2026-01-01",
	...over,
});

describe("SettingsSessionsTab", () => {
	it("throws when mounted without the settings view context", () => {
		vi.spyOn(console, "warn").mockImplementation(() => {});
		expect(() => mount(SettingsSessionsTab)).toThrow(
			"Settings view context is not available.",
		);
	});

	it("is hidden on other tabs", () => {
		const w = mountTab(makeContext({ activeTab: "general" }));
		expect(w.find("section").attributes("style")).toContain("display: none");
	});

	it("offers each agent and binds the selected agent", async () => {
		const ctx = makeContext({ sessionAgent: "" });
		const w = mountTab(ctx);
		// AppSelect is generic, so its wrapper's props type is too narrow to read.
		const select = w.findComponent(AppSelect) as unknown as {
			props(key: string): unknown;
			vm: { $emit(event: string, value: unknown): void };
		};
		expect(select.props("options")).toEqual([
			{ value: "alpha", label: "alpha" },
			{ value: "beta", label: "beta" },
		]);
		expect(button(w, "Refresh Sessions").attributes("disabled")).toBeDefined();
		expect(button(w, "Create Session").attributes("disabled")).toBeDefined();

		select.vm.$emit("update:modelValue", "beta");
		await w.vm.$nextTick();
		expect(ctx.sessionAgent).toBe("beta");
		expect(
			button(w, "Refresh Sessions").attributes("disabled"),
		).toBeUndefined();
	});

	it("shows the empty state when there are no sessions", () => {
		const w = mountTab(makeContext());
		expect(w.find("table").exists()).toBe(false);
		expect(w.text()).toContain("No sessions found.");
	});

	it("refreshes and creates sessions", async () => {
		const ctx = makeContext();
		const w = mountTab(ctx);
		await button(w, "Refresh Sessions").trigger("click");
		await button(w, "Create Session").trigger("click");
		expect(ctx.loadSessions).toHaveBeenCalledTimes(1);
		expect(ctx.createSession).toHaveBeenCalledTimes(1);
	});

	it("disables both actions and shows progress while loading", () => {
		const w = mountTab(makeContext({ sessionLoading: true }));
		expect(button(w, "Loading…").attributes("disabled")).toBeDefined();
		expect(button(w, "Create Session").attributes("disabled")).toBeDefined();
	});

	it("lists sessions with stop and remove or clear actions", async () => {
		const busy = session({
			id: "s1",
			name: "busy",
			is_processing: true,
			deletable: true,
		});
		const idle = session({ id: "s2", name: "idle", updated_at: "2026-02-02" });
		const ctx = makeContext({ sessions: [busy, idle] });
		const w = mountTab(ctx);

		const rows = w.findAll("tbody tr");
		expect(rows).toHaveLength(2);
		expect(rows[0].text()).toContain("name:busy");
		expect(rows[1].find('[data-testid="session-updated"]').text()).toBe(
			"date:2026-02-02",
		);

		const [busyStop, busyRemove] = rows[0].findAll("button");
		const [idleStop, idleRemove] = rows[1].findAll("button");
		expect(busyStop.attributes("disabled")).toBeUndefined();
		expect(busyStop.classes()).not.toContain("opacity-40");
		expect(idleStop.attributes("disabled")).toBeDefined();
		expect(idleStop.classes()).toContain("opacity-40");
		expect(busyRemove.text()).toBe("Remove");
		expect(idleRemove.text()).toBe("Clear");

		await busyStop.trigger("click");
		expect(ctx.stopSession).toHaveBeenCalledWith("s1");
		await idleRemove.trigger("click");
		expect(ctx.askRemoveSession).toHaveBeenCalledWith(
			expect.objectContaining({ id: "s2" }),
		);
	});
});
