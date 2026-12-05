// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick } from "vue";
import ProjectChatPanel from "./ProjectChatPanel.vue";

const WIDTH_KEY = "aviary.projects.chatWidth";

const sendText = vi.fn<(text: string) => Promise<void>>();

// ChatView talks to the server over MCP; the panel only needs its props,
// its turn-end event and its exposed sendText, so it is replaced by a stub.
const ChatViewStub = defineComponent({
	name: "ChatView",
	props: { agent: String, session: String, project: String },
	emits: ["turn-end"],
	setup(props, { emit, expose }) {
		expose({ sendText });
		return () =>
			h("button", {
				"data-testid": "chat-stub",
				"data-agent": props.agent,
				"data-session": props.session,
				"data-project": props.project,
				onClick: () => emit("turn-end"),
			});
	},
});

type ChangeListener = (e: MediaQueryListEvent) => void;

let listeners: Set<ChangeListener>;
let matches: boolean;
let wrapper: VueWrapper | undefined;

function mountPanel(project = "lsegal/aviary") {
	wrapper = mount(ProjectChatPanel, {
		props: { project },
		attachTo: document.body,
		global: { stubs: { ChatView: ChatViewStub } },
	});
	return wrapper;
}

function panelWidth(w: VueWrapper) {
	return (w.get('[data-testid="project-chat"]').element as HTMLElement).style
		.width;
}

function pointer(type: string, clientX: number, target: EventTarget = window) {
	const event = new PointerEvent(type, {
		clientX,
		bubbles: true,
		cancelable: true,
	});
	target.dispatchEvent(event);
	return event;
}

function changeMedia(next: boolean) {
	matches = next;
	for (const listener of listeners) {
		listener({ matches: next } as MediaQueryListEvent);
	}
}

beforeEach(() => {
	localStorage.clear();
	sendText.mockReset();
	sendText.mockResolvedValue(undefined);
	listeners = new Set();
	matches = true;
	Object.defineProperty(window, "innerWidth", {
		configurable: true,
		value: 1600,
	});
	vi.spyOn(window, "matchMedia").mockImplementation(
		(query: string) =>
			({
				media: query,
				get matches() {
					return matches;
				},
				addEventListener: (_: string, fn: ChangeListener) => listeners.add(fn),
				removeEventListener: (_: string, fn: ChangeListener) =>
					listeners.delete(fn),
			}) as unknown as MediaQueryList,
	);
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	vi.restoreAllMocks();
	localStorage.clear();
});

describe("ProjectChatPanel", () => {
	it("renders the projects agent chat for the board's project", () => {
		const w = mountPanel("lsegal/aviary");

		expect(w.text()).toContain("Ask the projects agent about lsegal/aviary.");
		const chat = w.get('[data-testid="chat-stub"]');
		expect(chat.attributes("data-agent")).toBe("projects");
		expect(chat.attributes("data-session")).toBe("projects-chat");
		expect(chat.attributes("data-project")).toBe("lsegal/aviary");
	});

	it("names every project when the board has no single project", () => {
		const w = mountPanel("");

		expect(w.text()).toContain("Ask the projects agent about every project.");
	});

	it("emits close from the close button and turnEnd from the chat", async () => {
		const w = mountPanel();

		await w.get('button[aria-label="Close prompt chat"]').trigger("click");
		await w.get('[data-testid="chat-stub"]').trigger("click");

		expect(w.emitted("close")).toHaveLength(1);
		expect(w.emitted("turnEnd")).toHaveLength(1);
	});

	it("uses the default width on desktop and no inline width on mobile", async () => {
		const w = mountPanel();
		expect(panelWidth(w)).toBe("420px");

		changeMedia(false);
		await nextTick();
		expect(panelWidth(w)).toBe("");

		changeMedia(true);
		await nextTick();
		expect(panelWidth(w)).toBe("420px");
	});

	it("starts on mobile without an inline width", () => {
		matches = false;
		const w = mountPanel();

		expect(panelWidth(w)).toBe("");
	});

	it("restores a saved width, clamped to the window", () => {
		localStorage.setItem(WIDTH_KEY, "600");
		expect(panelWidth(mountPanel())).toBe("600px");
		wrapper?.unmount();

		localStorage.setItem(WIDTH_KEY, "100");
		expect(panelWidth(mountPanel())).toBe("320px");
		wrapper?.unmount();

		localStorage.setItem(WIDTH_KEY, "5000");
		expect(panelWidth(mountPanel())).toBe("1280px");
	});

	it("resizes by dragging the left edge and saves the width on release", async () => {
		const w = mountPanel();
		const handle = w.get('[data-testid="project-chat-resize"]').element;

		const down = pointer("pointerdown", 1000, handle);
		expect(down.defaultPrevented).toBe(true);

		pointer("pointermove", 900);
		await nextTick();
		expect(panelWidth(w)).toBe("520px");

		pointer("pointermove", 2000);
		await nextTick();
		expect(panelWidth(w)).toBe("320px");

		pointer("pointermove", 850);
		pointer("pointerup", 850);
		await nextTick();
		expect(panelWidth(w)).toBe("570px");
		expect(localStorage.getItem(WIDTH_KEY)).toBe("570");

		pointer("pointermove", 500);
		await nextTick();
		expect(panelWidth(w)).toBe("570px");
	});

	it("stops following media changes once unmounted", () => {
		const w = mountPanel();
		expect(listeners.size).toBe(1);

		w.unmount();
		wrapper = undefined;

		expect(listeners.size).toBe(0);
	});

	it("sends a prompt through the chat", async () => {
		const w = mountPanel();

		await (w.vm as unknown as { send: (text: string) => Promise<void> }).send(
			"Summarize job 7",
		);

		expect(sendText).toHaveBeenCalledWith("Summarize job 7");
	});
});
