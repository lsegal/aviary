// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import type { ChatSession } from "../stores/chatSessions";
import SessionSelect from "./SessionSelect.vue";

// #1875: SessionSelect lists an agent's sessions by display name, loads them
// on mount and on agent changes, and labels a saved target it cannot match.

const callTool = vi.fn<(name: string, args: unknown) => Promise<string>>();

vi.mock("../composables/useMCP", () => ({
	useMCP: () => ({ callTool }),
}));

type Option = { value: string; label: string };

/** Stands in for AppCombobox and exposes its props for assertions. */
const ComboboxStub = defineComponent({
	name: "AppCombobox",
	props: {
		modelValue: { type: [String, Number], default: "" },
		options: { type: Array, default: () => [] },
		placeholder: { type: String, default: "" },
		ariaLabel: { type: String, default: undefined },
		emptyText: { type: String, default: "" },
	},
	emits: ["update:modelValue"],
	setup(props) {
		return () => h("div", { "data-testid": "combobox" }, props.placeholder);
	},
});

function session(over: Partial<ChatSession>): ChatSession {
	return {
		id: "sess_x",
		agent_id: "bot",
		name: "x",
		created_at: "2026-11-29T00:00:00Z",
		...over,
	};
}

const SESSIONS: ChatSession[] = [
	session({ id: "sess_a", name: "alpha", title: "Alpha chat" }),
	session({ id: "sess_main", name: "main" }),
	session({ id: "sess_b", name: "beta" }),
];

let wrappers: VueWrapper[] = [];

function mountSelect(props: {
	agent: string;
	modelValue: string;
	ariaLabel?: string;
}) {
	const wrapper = mount(SessionSelect, {
		props,
		global: { stubs: { AppCombobox: ComboboxStub } },
	});
	wrappers.push(wrapper);
	return wrapper;
}

function combobox(wrapper: VueWrapper) {
	return wrapper.findComponent(ComboboxStub);
}

function options(wrapper: VueWrapper): Option[] {
	return combobox(wrapper).props("options") as Option[];
}

beforeEach(() => {
	setActivePinia(createPinia());
	callTool.mockReset();
	callTool.mockResolvedValue(JSON.stringify(SESSIONS));
});

afterEach(() => {
	for (const w of wrappers) w.unmount();
	wrappers = [];
});

describe("SessionSelect", () => {
	it("loads the agent's sessions on mount and lists Main Chat first", async () => {
		const wrapper = mountSelect({
			agent: "bot",
			modelValue: "",
			ariaLabel: "Target session",
		});
		expect(callTool).toHaveBeenCalledWith("session_list", { agent: "bot" });
		expect(combobox(wrapper).props("placeholder")).toBe("Loading sessions…");
		expect(combobox(wrapper).props("ariaLabel")).toBe("Target session");
		expect(combobox(wrapper).props("emptyText")).toBe("No matching sessions");

		await flushPromises();

		expect(combobox(wrapper).props("placeholder")).toBe("Choose a session…");
		expect(options(wrapper)).toEqual([
			{ value: "sess_main", label: "Main Chat" },
			{ value: "sess_a", label: "Alpha chat" },
			{ value: "sess_b", label: "beta" },
		]);
		expect(combobox(wrapper).props("modelValue")).toBe("");
		expect(wrapper.attributes("data-testid")).toBe("session-select");
	});

	it("skips loading when no agent is set", async () => {
		const wrapper = mountSelect({ agent: "", modelValue: "" });
		await flushPromises();
		expect(callTool).not.toHaveBeenCalled();
		expect(options(wrapper)).toEqual([]);
	});

	it("reloads when the agent changes", async () => {
		const wrapper = mountSelect({ agent: "bot", modelValue: "" });
		await flushPromises();
		callTool.mockResolvedValueOnce(
			JSON.stringify([session({ id: "sess_o", agent_id: "other", name: "o" })]),
		);
		await wrapper.setProps({ agent: "other" });
		await flushPromises();
		expect(callTool).toHaveBeenLastCalledWith("session_list", {
			agent: "other",
		});
		expect(options(wrapper)).toEqual([{ value: "sess_o", label: "o" }]);
	});

	it("swallows a rejected load and keeps showing the loading label", async () => {
		callTool.mockRejectedValueOnce(new Error("offline"));
		const wrapper = mountSelect({ agent: "bot", modelValue: "sess_a" });
		await flushPromises();
		expect(combobox(wrapper).props("placeholder")).toBe("Choose a session…");
		expect(options(wrapper)).toEqual([
			{ value: "sess_a", label: "Loading sessions…" },
		]);
	});

	it("matches the saved target by session ID", async () => {
		const wrapper = mountSelect({ agent: "bot", modelValue: "sess_b" });
		await flushPromises();
		expect(combobox(wrapper).props("modelValue")).toBe("sess_b");
		expect(options(wrapper)).toHaveLength(3);
	});

	it("matches the saved target by session name and selects its ID", async () => {
		const wrapper = mountSelect({ agent: "bot", modelValue: " alpha " });
		await flushPromises();
		expect(combobox(wrapper).props("modelValue")).toBe("sess_a");
		expect(options(wrapper)).toHaveLength(3);
	});

	it.each([
		["main", "Main Chat"],
		["sess_gone", "Deleted session (no longer exists)"],
		["standup", "standup (created on first delivery)"],
	])("labels an unmatched target %s as %s", async (value, label) => {
		callTool.mockResolvedValue("[]");
		const wrapper = mountSelect({ agent: "bot", modelValue: value });
		await flushPromises();
		expect(combobox(wrapper).props("modelValue")).toBe(value);
		expect(options(wrapper)).toEqual([{ value, label }]);
	});

	it("emits the chosen option's value as a string", async () => {
		const wrapper = mountSelect({ agent: "bot", modelValue: "" });
		await flushPromises();
		combobox(wrapper).vm.$emit("update:modelValue", "sess_a");
		combobox(wrapper).vm.$emit("update:modelValue", 42);
		expect(wrapper.emitted("update:modelValue")).toEqual([["sess_a"], ["42"]]);
	});
});
