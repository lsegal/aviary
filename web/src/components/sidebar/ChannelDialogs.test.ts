// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { createPinia, setActivePinia } from "pinia";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import {
	type ChannelDialog,
	useChannelDialogs,
} from "../../composables/useChannelDialogs";
import { useSettingsStore } from "../../stores/settings";
import ChannelDialogs from "./ChannelDialogs.vue";

// #2082: the sidebar's add and remove channel dialogs. Radix parts and
// child dialogs are stubbed to plain elements so each test drives the
// component's own state; MCP calls and the settings store are faked.

const callTool = vi.hoisted(() => vi.fn());
vi.mock("../../composables/useMCP", () => ({
	useMCP: () => ({ callTool }),
}));

vi.mock("radix-vue", async () => {
	const { defineComponent, h } = await import("vue");
	const pass = (name: string, tag = "div") =>
		defineComponent({
			name,
			inheritAttrs: false,
			setup(_, { slots, attrs }) {
				return () => h(tag, attrs, slots.default?.());
			},
		});
	return {
		DialogRoot: defineComponent({
			name: "DialogRoot",
			props: { open: Boolean },
			emits: ["update:open"],
			setup(props, { slots, emit }) {
				return () =>
					props.open
						? h("div", { "data-testid": "dialog-root" }, [
								h("button", {
									type: "button",
									"data-testid": "dialog-dismiss",
									onClick: () => emit("update:open", false),
								}),
								slots.default?.(),
							])
						: null;
			},
		}),
		DialogPortal: pass("DialogPortal"),
		DialogOverlay: pass("DialogOverlay"),
		DialogContent: pass("DialogContent"),
		DialogTitle: pass("DialogTitle", "h2"),
		DialogDescription: pass("DialogDescription", "p"),
		DialogClose: pass("DialogClose", "span"),
	};
});

vi.mock("../ui/ConfirmDialog.vue", async () => {
	const { defineComponent, h, ref } = await import("vue");
	return {
		default: defineComponent({
			props: { open: Boolean, title: String, action: Function, testId: String },
			emits: ["update:open"],
			setup(props, { slots, emit }) {
				const error = ref("");
				return () =>
					props.open
						? h("div", { "data-testid": props.testId }, [
								h("h2", props.title),
								slots.default?.(),
								error.value ? h("p", { role: "alert" }, error.value) : null,
								h("button", {
									"data-testid": "confirm",
									onClick: async () => {
										try {
											await (props.action as () => Promise<void>)();
										} catch (e) {
											error.value = (e as Error).message;
										}
									},
								}),
								h("button", {
									"data-testid": "confirm-cancel",
									onClick: () => emit("update:open", false),
								}),
							])
						: null;
			},
		}),
	};
});

vi.mock("../ui/DeleteDataOption.vue", async () => {
	const { defineComponent, h } = await import("vue");
	return {
		default: defineComponent({
			props: {
				modelValue: Boolean,
				kind: String,
				agent: String,
				name: String,
				testId: String,
			},
			emits: ["update:modelValue"],
			setup(props, { emit }) {
				return () =>
					h("input", {
						type: "checkbox",
						"data-testid": props.testId,
						"data-kind": props.kind,
						"data-agent": props.agent,
						"data-name": props.name,
						checked: props.modelValue,
						onChange: (e: Event) =>
							emit("update:modelValue", (e.target as HTMLInputElement).checked),
					});
			},
		}),
	};
});

vi.mock("../ui/select", async () => {
	const { defineComponent, h } = await import("vue");
	return {
		AppSelect: defineComponent({
			name: "AppSelect",
			inheritAttrs: false,
			props: { modelValue: String, options: Array },
			emits: ["update:modelValue"],
			setup(props, { emit, attrs }) {
				return () =>
					h("input", {
						id: attrs.id,
						"data-options": JSON.stringify(props.options),
						value: props.modelValue,
						onInput: (e: Event) =>
							emit("update:modelValue", (e.target as HTMLInputElement).value),
					});
			},
		}),
	};
});

const dialogs = useChannelDialogs();
let wrapper: VueWrapper | undefined;
let router: Router;
let fetchConfig: ReturnType<typeof vi.fn>;

function w(): VueWrapper {
	if (!wrapper) throw new Error("not mounted");
	return wrapper;
}

async function mountDialogs() {
	wrapper = mount(ChannelDialogs, {
		global: { plugins: [router] },
		attachTo: document.body,
	});
	await flushPromises();
	return wrapper;
}

async function open(d: ChannelDialog) {
	dialogs.open(d);
	await flushPromises();
}

function nameInput() {
	return w().find<HTMLInputElement>("#channel-name");
}
function typeInput() {
	return w().find<HTMLInputElement>("#channel-type");
}
function createButton() {
	return w().find<HTMLButtonElement>("button[type=submit]");
}
function cancelButton() {
	return w()
		.findAll<HTMLButtonElement>("button[type=button]")
		.find((b) => b.text() === "Cancel");
}

async function fill(name: string, type?: string) {
	await nameInput().setValue(name);
	if (type !== undefined) await typeInput().setValue(type);
}

async function submit() {
	await w().find("form").trigger("submit");
	await flushPromises();
}

beforeEach(async () => {
	setActivePinia(createPinia());
	const settings = useSettingsStore();
	fetchConfig = vi.fn(async () => {});
	settings.fetchConfig = fetchConfig as typeof settings.fetchConfig;
	callTool.mockReset();
	callTool.mockResolvedValue({});
	router = createRouter({
		history: createMemoryHistory(),
		routes: [{ path: "/:any(.*)*", component: { render: () => null } }],
	});
	await router.push("/");
	await router.isReady();
});

afterEach(() => {
	dialogs.close();
	wrapper?.unmount();
	wrapper = undefined;
	vi.restoreAllMocks();
});

describe("ChannelDialogs", () => {
	it("renders nothing while no dialog is open", async () => {
		await mountDialogs();
		expect(w().find("[data-testid=dialog-root]").exists()).toBe(false);
		expect(w().find("[data-testid=channel-remove-dialog]").exists()).toBe(
			false,
		);
	});

	describe("create", () => {
		it("opens with an empty name, the slack type and every channel type", async () => {
			await mountDialogs();
			await open({ mode: "create", agent: "alice" });
			expect(w().find("h2").text()).toBe("Add channel");
			expect(nameInput().element.value).toBe("");
			expect(typeInput().element.value).toBe("slack");
			const options = JSON.parse(
				typeInput().attributes("data-options") ?? "[]",
			) as { value: string }[];
			expect(options.map((o) => o.value)).toEqual([
				"slack",
				"discord",
				"signal",
			]);
			expect(w().find("[data-testid=channel-remove-dialog]").exists()).toBe(
				false,
			);
		});

		it("requires a non-blank name", async () => {
			await mountDialogs();
			await open({ mode: "create", agent: "alice" });
			expect(createButton().element.disabled).toBe(true);
			await fill("   ");
			expect(createButton().element.disabled).toBe(true);
			await submit();
			expect(callTool).not.toHaveBeenCalled();
			await fill("Team");
			expect(createButton().element.disabled).toBe(false);
		});

		it("creates the trimmed channel with its type, refreshes config and opens its settings", async () => {
			await mountDialogs();
			await open({ mode: "create", agent: "al ice" });
			await fill("  Team Slack  ", "discord");
			await submit();
			expect(callTool).toHaveBeenCalledWith("channel_create", {
				agent: "al ice",
				name: "Team Slack",
				type: "discord",
			});
			expect(fetchConfig).toHaveBeenCalledTimes(1);
			expect(dialogs.dialog.value).toBeNull();
			expect(w().find("[data-testid=dialog-root]").exists()).toBe(false);
			expect(router.currentRoute.value.path).toBe(
				"/agents/al%20ice/channels/Team%20Slack/settings",
			);
		});

		it("shows the error, stays open and re-enables the form when creation fails", async () => {
			await mountDialogs();
			await open({ mode: "create", agent: "alice" });
			let reject: (e: unknown) => void = () => {};
			callTool.mockImplementationOnce(
				() =>
					new Promise((_, rej) => {
						reject = rej;
					}),
			);
			await fill("Team");
			await w().find("form").trigger("submit");
			await flushPromises();
			// Busy while the call is in flight: both buttons are disabled, and
			// dismissing the dialog does nothing.
			expect(createButton().element.disabled).toBe(true);
			expect(cancelButton()?.element.disabled).toBe(true);
			await w().find("[data-testid=dialog-dismiss]").trigger("click");
			expect(dialogs.dialog.value).not.toBeNull();

			reject(new Error("name taken"));
			await flushPromises();
			expect(w().find("[role=alert]").text()).toBe("name taken");
			expect(fetchConfig).not.toHaveBeenCalled();
			expect(dialogs.dialog.value).not.toBeNull();
			expect(router.currentRoute.value.path).toBe("/");
			expect(createButton().element.disabled).toBe(false);
			expect(cancelButton()?.element.disabled).toBe(false);
		});

		it("shows non-Error failures as text and clears the error on retry", async () => {
			await mountDialogs();
			await open({ mode: "create", agent: "alice" });
			callTool.mockRejectedValueOnce("server down");
			await fill("Team");
			await submit();
			expect(w().find("[role=alert]").text()).toBe("server down");
			await submit();
			expect(w().find("[role=alert]").exists()).toBe(false);
			expect(router.currentRoute.value.path).toBe(
				"/agents/alice/channels/Team/settings",
			);
		});

		it("reports a failed config refresh without navigating", async () => {
			await mountDialogs();
			await open({ mode: "create", agent: "alice" });
			fetchConfig.mockRejectedValueOnce(new Error("config failed"));
			await fill("Team");
			await submit();
			expect(w().find("[role=alert]").text()).toBe("config failed");
			expect(router.currentRoute.value.path).toBe("/");
		});

		it("closes when dismissed while idle", async () => {
			await mountDialogs();
			await open({ mode: "create", agent: "alice" });
			await w().find("[data-testid=dialog-dismiss]").trigger("click");
			await flushPromises();
			expect(dialogs.dialog.value).toBeNull();
			expect(w().find("[data-testid=dialog-root]").exists()).toBe(false);
		});

		it("resets the form and error whenever the dialog changes", async () => {
			await mountDialogs();
			await open({ mode: "create", agent: "alice" });
			callTool.mockRejectedValueOnce(new Error("boom"));
			await fill("Team", "signal");
			await submit();
			expect(w().find("[role=alert]").exists()).toBe(true);
			await open({ mode: "create", agent: "bob" });
			expect(nameInput().element.value).toBe("");
			expect(typeInput().element.value).toBe("slack");
			expect(w().find("[role=alert]").exists()).toBe(false);
		});

		it("does nothing when submitted after the dialog closed", async () => {
			await mountDialogs();
			await open({ mode: "create", agent: "alice" });
			await fill("Team");
			const form = w().find("form");
			dialogs.close();
			// Submit the detached form before Vue re-renders it away.
			await form.trigger("submit");
			await flushPromises();
			expect(callTool).not.toHaveBeenCalled();
		});
	});

	describe("remove", () => {
		function removeDialog() {
			return w().find("[data-testid=channel-remove-dialog]");
		}
		function deleteDataBox() {
			return w().find<HTMLInputElement>("[data-testid=channel-remove-data]");
		}
		async function confirm() {
			await w().find("[data-testid=confirm]").trigger("click");
			await flushPromises();
		}

		it("names the channel and passes it to the delete-data option", async () => {
			await mountDialogs();
			await open({ mode: "remove", agent: "alice", channel: "team" });
			expect(removeDialog().find("h2").text()).toBe("Remove channel?");
			expect(removeDialog().text()).toContain("This removes team");
			expect(deleteDataBox().attributes("data-kind")).toBe("channel");
			expect(deleteDataBox().attributes("data-agent")).toBe("alice");
			expect(deleteDataBox().attributes("data-name")).toBe("team");
			expect(deleteDataBox().element.checked).toBe(true);
			expect(w().find("[data-testid=dialog-root]").exists()).toBe(false);
		});

		it("removes the channel and deletes its data by default", async () => {
			await mountDialogs();
			await router.push("/agents/alice");
			await open({ mode: "remove", agent: "alice", channel: "team" });
			await confirm();
			expect(callTool).toHaveBeenCalledWith("channel_remove", {
				agent: "alice",
				channel: "team",
				delete_data: true,
			});
			expect(fetchConfig).toHaveBeenCalledTimes(1);
			expect(dialogs.dialog.value).toBeNull();
			expect(removeDialog().exists()).toBe(false);
			// Not on the removed channel's pages, so the route stays.
			expect(router.currentRoute.value.path).toBe("/agents/alice");
		});

		it("archives the channel's data when delete is unchecked", async () => {
			await mountDialogs();
			await open({ mode: "remove", agent: "alice", channel: "team" });
			await deleteDataBox().setValue(false);
			await confirm();
			expect(callTool).toHaveBeenCalledWith("channel_remove", {
				agent: "alice",
				channel: "team",
				delete_data: false,
			});
		});

		it("resets delete-data to checked when reopened", async () => {
			await mountDialogs();
			await open({ mode: "remove", agent: "alice", channel: "team" });
			await deleteDataBox().setValue(false);
			await open({ mode: "remove", agent: "alice", channel: "other" });
			expect(deleteDataBox().element.checked).toBe(true);
			expect(deleteDataBox().attributes("data-name")).toBe("other");
		});

		it("leaves the removed channel's page for the agent's channels", async () => {
			await mountDialogs();
			await router.push("/agents/al%20ice/channels/my%20team");
			await open({ mode: "remove", agent: "al ice", channel: "my team" });
			await confirm();
			expect(router.currentRoute.value.path).toBe("/agents/al%20ice/channels");
		});

		it("leaves the removed channel's subpages too", async () => {
			await mountDialogs();
			await router.push("/agents/alice/channels/team/settings");
			await open({ mode: "remove", agent: "alice", channel: "team" });
			await confirm();
			expect(router.currentRoute.value.path).toBe("/agents/alice/channels");
		});

		it("stays on a sibling channel whose name shares the prefix", async () => {
			await mountDialogs();
			await router.push("/agents/alice/channels/team-two");
			await open({ mode: "remove", agent: "alice", channel: "team" });
			await confirm();
			expect(router.currentRoute.value.path).toBe(
				"/agents/alice/channels/team-two",
			);
		});

		it("keeps the dialog open and shows the error when removal fails", async () => {
			await mountDialogs();
			await router.push("/agents/alice/channels/team");
			await open({ mode: "remove", agent: "alice", channel: "team" });
			callTool.mockRejectedValueOnce(new Error("in use"));
			await confirm();
			expect(removeDialog().find("[role=alert]").text()).toBe("in use");
			expect(fetchConfig).not.toHaveBeenCalled();
			expect(dialogs.dialog.value).not.toBeNull();
			expect(router.currentRoute.value.path).toBe(
				"/agents/alice/channels/team",
			);
		});

		it("does nothing without a channel", async () => {
			await mountDialogs();
			await open({ mode: "remove", agent: "alice" });
			expect(deleteDataBox().attributes("data-name")).toBe("");
			await confirm();
			expect(callTool).not.toHaveBeenCalled();
			expect(fetchConfig).not.toHaveBeenCalled();
		});

		it("closes when cancelled", async () => {
			await mountDialogs();
			await open({ mode: "remove", agent: "alice", channel: "team" });
			await w().find("[data-testid=confirm-cancel]").trigger("click");
			await flushPromises();
			expect(dialogs.dialog.value).toBeNull();
			expect(removeDialog().exists()).toBe(false);
		});
	});
});
