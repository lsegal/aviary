// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, ref } from "vue";
import type { ChatAttachment } from "./attachments";
import ChatComposer from "./ChatComposer.vue";
import type { CaretLine } from "./caretLine";

// Hoisted state the mocks below share with the tests.
const mocks = vi.hoisted(() => ({
	caret: { first: true, last: true } as { first: boolean; last: boolean },
	auth: { minimal: false, getToken: (): string | null => "tok" },
	voiceOptions: null as null | {
		transcribe: (audio: Blob) => Promise<unknown>;
		onTranscript: (text: string) => void;
	},
	voice: null as null | Record<string, unknown>,
	transcribeRecording: (_audio: Blob, _token: string | null) =>
		Promise.resolve({ text: "" }),
	readAttachment: (
		_file: File,
	): Promise<{ attachment: unknown } | { error: string }> =>
		Promise.resolve({ error: "unset" }),
}));

// caretLine measures layout, which happy-dom does not do.
vi.mock("./caretLine", () => ({
	caretLine: (): CaretLine => mocks.caret as CaretLine,
}));

vi.mock("../../stores/auth", () => ({ useAuthStore: () => mocks.auth }));

vi.mock("./attachments", () => ({
	readAttachment: (file: File) => mocks.readAttachment(file),
}));

vi.mock("./voiceInput", async () => {
	const { insertAtCaret } =
		await vi.importActual<typeof import("./voiceInput")>("./voiceInput");
	return {
		insertAtCaret: vi.fn(insertAtCaret),
		transcribeRecording: (audio: Blob, token: string | null) =>
			mocks.transcribeRecording(audio, token),
		useVoiceInput: (options: NonNullable<typeof mocks.voiceOptions>) => {
			mocks.voiceOptions = options;
			return mocks.voice;
		},
	};
});

function makeVoice() {
	return {
		state: ref<"idle" | "recording" | "transcribing">("idle"),
		busy: ref(false),
		elapsed: ref("0:00"),
		error: ref(""),
		unsupportedReason: ref(""),
		level: ref<number | null>(null),
		micWarning: ref(""),
		devices: ref<{ id: string; label: string }[]>([]),
		deviceId: ref(""),
		deviceLabel: ref(""),
		switchDevice: vi.fn(),
		toggle: vi.fn(),
		stop: vi.fn(),
		cancel: vi.fn(),
		dismiss: vi.fn(),
	};
}

let voice = makeVoice();

// AppSelect is a radix-vue listbox; the composer only feeds it props and
// listens for update:modelValue, so a plain stub shows what it receives.
const AppSelectStub = defineComponent({
	name: "AppSelect",
	props: { modelValue: { type: String, default: "" }, options: Array },
	emits: ["update:modelValue"],
	setup(props, { emit, attrs }) {
		return () =>
			h(
				"select",
				{
					...attrs,
					value: props.modelValue,
					"data-options": JSON.stringify(props.options),
					onChange: (e: Event) =>
						emit("update:modelValue", (e.target as HTMLSelectElement).value),
				},
				(props.options as { value: string; label: string }[]).map((o) =>
					h("option", { value: o.value }, o.label),
				),
			);
	},
});

const img = (id: string, name = `${id}.png`): ChatAttachment => ({
	id,
	name,
	kind: "image",
	dataURL: `data:image/png;base64,${id}`,
});
const txt = (id: string, name = `${id}.txt`): ChatAttachment => ({
	id,
	name,
	kind: "text",
	dataURL: `data:text/plain;base64,${id}`,
});

let wrapper: VueWrapper | null = null;

type Props = {
	modelValue?: string;
	attachments?: ChatAttachment[];
	disabled?: boolean;
	running?: boolean;
	placeholder?: string;
	history?: string[];
	reply?: { sender: string; text: string } | null;
};

function mountComposer(props: Props = {}) {
	wrapper = mount(ChatComposer, {
		props: { modelValue: "", attachments: [], ...props },
		attachTo: document.body,
		global: { stubs: { AppSelect: AppSelectStub } },
	});
	return wrapper;
}

function textarea(w: VueWrapper): HTMLTextAreaElement {
	return w.find("textarea").element as HTMLTextAreaElement;
}

function lastEmitted<T>(w: VueWrapper, name: string): T | undefined {
	const all = w.emitted(name) ?? [];
	return all[all.length - 1]?.[0] as T | undefined;
}

function file(name: string, type = "text/plain"): File {
	return new File(["x"], name, { type });
}

// happy-dom's DataTransfer and ClipboardEvent do not carry files, so events
// get a plain object with the fields the composer reads.
function fireWith(
	target: Element,
	type: string,
	field: "dataTransfer" | "clipboardData",
	data: { files?: File[]; types?: string[] },
) {
	const event = new Event(type, { bubbles: true, cancelable: true });
	Object.defineProperty(event, field, {
		value: { files: data.files ?? [], types: data.types ?? [] },
	});
	target.dispatchEvent(event);
	return event;
}

beforeEach(() => {
	voice = makeVoice();
	mocks.voice = voice;
	mocks.voiceOptions = null;
	mocks.caret = { first: true, last: true };
	mocks.auth = { minimal: false, getToken: () => "tok" };
	let n = 0;
	mocks.readAttachment = async (f: File) => {
		if (f.name.endsWith(".bin"))
			return { error: `${f.name} can't be attached.` };
		n += 1;
		return {
			attachment: {
				id: `new-${n}`,
				name: f.name,
				kind: f.type.startsWith("image/") ? "image" : "text",
				dataURL: `data:${f.type};base64,${n}`,
			},
		};
	};
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	document.body.innerHTML = "";
});

describe("ChatComposer send and stop", () => {
	it("disables Send while the composer is empty", () => {
		const w = mountComposer();
		const send = w.get('button[aria-label="Send message"]');
		expect(send.attributes("disabled")).toBeDefined();
		expect(w.find('button[aria-label="Stop response"]').exists()).toBe(false);
		expect(textarea(w).placeholder).toBe("Describe a task or ask a question");
	});

	it("submits the form when there is text", async () => {
		const w = mountComposer({ modelValue: "hello" });
		const send = w.get('button[aria-label="Send message"]');
		expect(send.attributes("disabled")).toBeUndefined();
		await w.get("form").trigger("submit");
		expect(w.emitted("submit")).toHaveLength(1);
	});

	it("submits with only an attachment", async () => {
		const w = mountComposer({ attachments: [txt("a")] });
		await w.get("form").trigger("submit");
		expect(w.emitted("submit")).toHaveLength(1);
	});

	it("ignores whitespace-only text", async () => {
		const w = mountComposer({ modelValue: "   " });
		await w.get("form").trigger("submit");
		expect(w.emitted("submit")).toBeUndefined();
	});

	it("does not submit while disabled", async () => {
		const w = mountComposer({ modelValue: "hi", disabled: true });
		expect(w.get("form").classes()).toContain("opacity-50");
		await w.get("form").trigger("submit");
		expect(w.emitted("submit")).toBeUndefined();
	});

	it("does not submit while voice input is busy", async () => {
		voice.busy.value = true;
		const w = mountComposer({ modelValue: "hi" });
		expect(
			w.get('button[aria-label="Send message"]').attributes("disabled"),
		).toBeDefined();
		await w.get("form").trigger("submit");
		expect(w.emitted("submit")).toBeUndefined();
	});

	it("sends on Enter from the textarea", async () => {
		const w = mountComposer({ modelValue: "hi" });
		await w.get("textarea").trigger("keydown", { key: "Enter" });
		expect(w.emitted("submit")).toHaveLength(1);
	});

	it("offers Stop instead of Send while running with an empty composer", async () => {
		const w = mountComposer({ running: true });
		expect(w.find('button[aria-label="Send message"]').exists()).toBe(false);
		await w.get('button[aria-label="Stop response"]').trigger("click");
		expect(w.emitted("stop")).toHaveLength(1);
	});

	it("turns Stop back into Send when typing during a reply", async () => {
		const w = mountComposer({ running: true, modelValue: "follow-up" });
		expect(w.find('button[aria-label="Stop response"]').exists()).toBe(false);
		expect(w.find('button[aria-label="Send message"]').exists()).toBe(true);
	});

	it("disables Stop while disabled", () => {
		const w = mountComposer({ running: true, disabled: true });
		expect(
			w.get('button[aria-label="Stop response"]').attributes("disabled"),
		).toBeDefined();
	});

	it("clears a rejected-file notice when submitting", async () => {
		const w = mountComposer({ modelValue: "hi" });
		fireWith(w.get("textarea").element, "paste", "clipboardData", {
			files: [file("blob.bin")],
		});
		await flushPromises();
		expect(w.get('p[role="alert"]').text()).toContain("blob.bin");
		await w.get("form").trigger("submit");
		expect(w.find('p[role="alert"]').exists()).toBe(false);
	});
});

describe("ChatComposer text input", () => {
	it("forwards typing as update:modelValue", async () => {
		const w = mountComposer({ placeholder: "Ask" });
		expect(textarea(w).placeholder).toBe("Ask");
		await w.get("textarea").setValue("typed");
		expect(lastEmitted(w, "update:modelValue")).toBe("typed");
	});

	it("recalls history with Up and Down", async () => {
		const w = mountComposer({ history: ["first", "second"] });
		await w.get("textarea").trigger("keydown", { key: "ArrowUp" });
		expect(lastEmitted(w, "update:modelValue")).toBe("second");
		await w.setProps({ modelValue: "second" });
		await w.get("textarea").trigger("keydown", { key: "ArrowUp" });
		expect(lastEmitted(w, "update:modelValue")).toBe("first");
		await w.setProps({ modelValue: "first" });
		await w.get("textarea").trigger("keydown", { key: "ArrowDown" });
		expect(lastEmitted(w, "update:modelValue")).toBe("second");
	});

	it("exposes the textarea", () => {
		const w = mountComposer();
		const exposed = w.vm as unknown as { textarea: HTMLTextAreaElement };
		expect(exposed.textarea).toBe(textarea(w));
	});
});

describe("ChatComposer attachments", () => {
	it("opens the file picker from the attach button", async () => {
		const w = mountComposer();
		const input = w.get('[data-testid="chat-file-input"]')
			.element as HTMLInputElement;
		const click = vi.spyOn(input, "click").mockImplementation(() => {});
		await w.get('button[aria-label="Attach files"]').trigger("click");
		expect(click).toHaveBeenCalledOnce();
	});

	it("adds picked files, resets the input and focuses the textarea", async () => {
		const existing = txt("old");
		const w = mountComposer({ attachments: [existing] });
		const input = w.get('[data-testid="chat-file-input"]')
			.element as HTMLInputElement;
		const picked = [file("a.txt"), file("b.png", "image/png")];
		Object.defineProperty(input, "files", {
			value: picked,
			configurable: true,
		});
		await w.get('[data-testid="chat-file-input"]').trigger("change");
		await flushPromises();
		const next = lastEmitted<ChatAttachment[]>(w, "update:attachments");
		expect(next?.map((a) => a.name)).toEqual(["old.txt", "a.txt", "b.png"]);
		expect(next?.map((a) => a.kind)).toEqual(["text", "text", "image"]);
		expect(input.value).toBe("");
		expect(document.activeElement).toBe(textarea(w));
		expect(w.find('p[role="alert"]').exists()).toBe(false);
	});

	it("shows a notice and adds nothing when every picked file is rejected", async () => {
		const w = mountComposer();
		const input = w.get('[data-testid="chat-file-input"]')
			.element as HTMLInputElement;
		Object.defineProperty(input, "files", {
			value: [file("one.bin"), file("two.bin")],
			configurable: true,
		});
		await w.get('[data-testid="chat-file-input"]').trigger("change");
		await flushPromises();
		expect(w.emitted("update:attachments")).toBeUndefined();
		expect(w.get('p[role="alert"]').text()).toBe(
			"one.bin can't be attached. two.bin can't be attached.",
		);
	});

	it("treats a missing file list as no files", async () => {
		const w = mountComposer();
		const input = w.get('[data-testid="chat-file-input"]')
			.element as HTMLInputElement;
		Object.defineProperty(input, "files", { value: null, configurable: true });
		await w.get('[data-testid="chat-file-input"]').trigger("change");
		await flushPromises();
		expect(w.emitted("update:attachments")).toBeUndefined();
	});

	it("attaches pasted files and blocks the default paste", async () => {
		const w = mountComposer();
		const event = fireWith(
			w.get("textarea").element,
			"paste",
			"clipboardData",
			{
				files: [file("shot.png", "image/png"), file("junk.bin")],
			},
		);
		expect(event.defaultPrevented).toBe(true);
		await flushPromises();
		const next = lastEmitted<ChatAttachment[]>(w, "update:attachments");
		expect(next?.map((a) => a.name)).toEqual(["shot.png"]);
		expect(w.get('p[role="alert"]').text()).toBe("junk.bin can't be attached.");
	});

	it("leaves a text-only paste to the textarea", async () => {
		const w = mountComposer();
		const event = fireWith(
			w.get("textarea").element,
			"paste",
			"clipboardData",
			{
				files: [],
			},
		);
		expect(event.defaultPrevented).toBe(false);
		await flushPromises();
		expect(w.emitted("update:attachments")).toBeUndefined();
	});

	it("highlights while files are dragged over and clears on leave", async () => {
		const w = mountComposer();
		const form = w.get("form");
		fireWith(form.element, "dragover", "dataTransfer", { types: ["Files"] });
		await nextTick();
		expect(form.classes()).toContain("border-blue-500");
		await form.trigger("dragleave");
		expect(form.classes()).not.toContain("border-blue-500");
	});

	it("does not highlight when dragging text or while disabled", async () => {
		const w = mountComposer();
		const form = w.get("form");
		fireWith(form.element, "dragover", "dataTransfer", {
			types: ["text/plain"],
		});
		await nextTick();
		expect(form.classes()).not.toContain("border-blue-500");
		await w.setProps({ disabled: true });
		fireWith(form.element, "dragover", "dataTransfer", { types: ["Files"] });
		await nextTick();
		expect(form.classes()).not.toContain("border-blue-500");
	});

	it("attaches dropped files and clears the drag state", async () => {
		const w = mountComposer({ attachments: [img("keep")] });
		const form = w.get("form");
		fireWith(form.element, "dragover", "dataTransfer", { types: ["Files"] });
		await nextTick();
		fireWith(form.element, "drop", "dataTransfer", {
			files: [file("notes.md"), file("bad.bin")],
			types: ["Files"],
		});
		await flushPromises();
		expect(form.classes()).not.toContain("border-blue-500");
		const next = lastEmitted<ChatAttachment[]>(w, "update:attachments");
		expect(next?.map((a) => a.name)).toEqual(["keep.png", "notes.md"]);
		expect(w.get('p[role="alert"]').text()).toBe("bad.bin can't be attached.");
	});

	it("ignores drops while disabled", async () => {
		const w = mountComposer({ disabled: true });
		fireWith(w.get("form").element, "drop", "dataTransfer", {
			files: [file("notes.md")],
		});
		await flushPromises();
		expect(w.emitted("update:attachments")).toBeUndefined();
	});

	it("renders image thumbnails and text chips", () => {
		const w = mountComposer({ attachments: [img("p"), txt("t", "log.txt")] });
		const list = w.get('ul[aria-label="Attachments"]');
		expect(list.findAll("li")).toHaveLength(2);
		const thumb = w.get('[data-testid="attachment-image"] img');
		expect(thumb.attributes("src")).toBe("data:image/png;base64,p");
		expect(thumb.attributes("alt")).toBe("p.png");
		expect(w.get('[data-testid="attachment-text"]').text()).toContain(
			"log.txt",
		);
	});

	it("removes an attachment and refocuses the textarea", async () => {
		const w = mountComposer({ attachments: [img("p"), txt("t")] });
		await w.get('button[aria-label="Remove p.png"]').trigger("click");
		expect(lastEmitted<ChatAttachment[]>(w, "update:attachments")).toEqual([
			txt("t"),
		]);
		expect(document.activeElement).toBe(textarea(w));
	});

	it("opens the image preview at the clicked image", async () => {
		const w = mountComposer({
			attachments: [img("a"), txt("t"), img("b")],
		});
		expect(document.querySelector('[data-testid="image-preview"]')).toBeNull();
		await w.get('button[aria-label="Preview b.png"]').trigger("click");
		await nextTick();
		const preview = document.querySelector<HTMLImageElement>(
			'[data-testid="image-preview-img"]',
		);
		expect(preview?.getAttribute("src")).toBe("data:image/png;base64,b");
		expect(
			document.querySelector('[data-testid="image-preview-position"]')
				?.textContent,
		).toContain("2 / 2");
	});
});

describe("ChatComposer voice input", () => {
	it("hides the mic in minimal mode", () => {
		mocks.auth.minimal = true;
		const w = mountComposer();
		expect(w.find('[data-testid="voice-button"]').exists()).toBe(false);
	});

	it("toggles recording from the mic button", async () => {
		const w = mountComposer();
		const mic = w.get('[data-testid="voice-button"]');
		expect(mic.attributes("aria-label")).toBe("Record voice message");
		expect(mic.attributes("title")).toBe("Record a voice message");
		expect(mic.attributes("aria-pressed")).toBe("false");
		expect(mic.attributes("aria-disabled")).toBeUndefined();
		await mic.trigger("click");
		expect(voice.toggle).toHaveBeenCalledOnce();
	});

	it("explains why the mic is unavailable", () => {
		voice.unsupportedReason.value = "Needs HTTPS";
		const w = mountComposer();
		const mic = w.get('[data-testid="voice-button"]');
		expect(mic.attributes("title")).toBe("Needs HTTPS");
		expect(mic.attributes("aria-disabled")).toBe("true");
		expect(mic.classes()).toContain("cursor-not-allowed");
	});

	it("shows the recording bar with elapsed time, level and cancel", async () => {
		voice.state.value = "recording";
		voice.elapsed.value = "0:07";
		voice.level.value = 0.1;
		const w = mountComposer();
		const mic = w.get('[data-testid="voice-button"]');
		expect(mic.attributes("aria-label")).toBe("Stop recording");
		expect(mic.attributes("title")).toBe("Stop recording and transcribe");
		expect(mic.attributes("aria-pressed")).toBe("true");
		expect(w.get('[data-testid="voice-elapsed"]').text()).toBe("0:07");
		// 0.1 is -20 dBFS, two thirds of the way up the -60..0 dBFS meter.
		expect(
			w.get('[data-testid="voice-level"]').attributes("aria-valuenow"),
		).toBe("67");
		expect(w.find('[data-testid="voice-device"]').exists()).toBe(false);
		await w.get('[data-testid="voice-recording"] button').trigger("click");
		expect(voice.cancel).toHaveBeenCalledOnce();
	});

	it("clamps the level meter", async () => {
		voice.state.value = "recording";
		voice.level.value = 0;
		const w = mountComposer();
		const meter = () =>
			w.get('[data-testid="voice-level"]').attributes("aria-valuenow");
		expect(meter()).toBe("0");
		voice.level.value = 1e-6;
		await nextTick();
		expect(meter()).toBe("0");
		voice.level.value = 4;
		await nextTick();
		expect(meter()).toBe("100");
	});

	it("hides the level meter without a reading", () => {
		voice.state.value = "recording";
		const w = mountComposer();
		expect(w.find('[data-testid="voice-level"]').exists()).toBe(false);
	});

	it("selects the chosen microphone and switches devices", async () => {
		voice.state.value = "recording";
		voice.devices.value = [
			{ id: "default", label: "Built-in" },
			{ id: "usb", label: "USB Mic" },
		];
		voice.deviceId.value = "usb";
		const w = mountComposer();
		const select = w.get('[data-testid="voice-device"]');
		expect((select.element as HTMLSelectElement).value).toBe("usb");
		expect(JSON.parse(select.attributes("data-options") ?? "[]")).toEqual([
			{ value: "default", label: "Built-in" },
			{ value: "usb", label: "USB Mic" },
		]);
		await select.setValue("default");
		expect(voice.switchDevice).toHaveBeenCalledWith("default");
	});

	it("matches the recording track's label to a concrete device", () => {
		voice.state.value = "recording";
		voice.devices.value = [
			{ id: "default", label: "Built-in" },
			{ id: "builtin", label: "Built-in" },
		];
		voice.deviceLabel.value = "Built-in";
		const w = mountComposer();
		expect(
			(w.get('[data-testid="voice-device"]').element as HTMLSelectElement)
				.value,
		).toBe("builtin");
	});

	it("falls back to the default device or none", async () => {
		voice.state.value = "recording";
		voice.devices.value = [{ id: "default", label: "Built-in" }];
		voice.deviceLabel.value = "Built-in";
		const w = mountComposer();
		const select = () =>
			w.get('[data-testid="voice-device"]').element as HTMLSelectElement;
		expect(select().value).toBe("default");
		voice.deviceLabel.value = "Unknown";
		await nextTick();
		expect(select().value).toBe("");
	});

	it("shows a microphone warning", () => {
		voice.state.value = "recording";
		voice.micWarning.value = "Mic is silent";
		const w = mountComposer();
		expect(w.get('[data-testid="voice-mic-warning"]').text()).toBe(
			"Mic is silent",
		);
	});

	it("shows transcribing status and disables the mic", () => {
		voice.state.value = "transcribing";
		const w = mountComposer();
		expect(w.get('[data-testid="voice-transcribing"]').text()).toContain(
			"Transcribing",
		);
		const mic = w.get('[data-testid="voice-button"]');
		expect(mic.attributes("disabled")).toBeDefined();
		expect(mic.attributes("title")).toBe("Transcribing…");
	});

	it("shows and dismisses voice errors", async () => {
		voice.error.value = "No speech detected";
		const w = mountComposer();
		expect(w.get('[data-testid="voice-error"]').text()).toContain(
			"No speech detected",
		);
		await w.get('[data-testid="voice-error"] button').trigger("click");
		expect(voice.dismiss).toHaveBeenCalledOnce();
	});

	it("transcribes with the auth token", async () => {
		const transcribe = vi.fn(async () => ({ text: "ok" }));
		mocks.transcribeRecording = transcribe;
		mountComposer();
		const audio = new Blob(["a"], { type: "audio/wav" });
		await mocks.voiceOptions?.transcribe(audio);
		expect(transcribe).toHaveBeenCalledWith(audio, "tok");
	});

	it("inserts a transcript at the caret and places the caret after it", async () => {
		const w = mountComposer({ modelValue: "hello world" });
		const el = textarea(w);
		el.focus();
		el.setSelectionRange(5, 5);
		mocks.voiceOptions?.onTranscript("there");
		const value = lastEmitted<string>(w, "update:modelValue");
		expect(value).toBe("hello there world");
		await w.setProps({ modelValue: value });
		await nextTick();
		expect(document.activeElement).toBe(el);
		expect(el.selectionStart).toBe(el.selectionEnd);
		expect(el.selectionStart).toBe("hello there".length);
	});
});

describe("ChatComposer reply preview", () => {
	it("shows no preview without a pending reply", () => {
		const w = mountComposer();
		expect(w.find('[data-testid="chat-reply-preview"]').exists()).toBe(false);
	});

	it("previews the replied-to sender and first line, and cancels on ✕", async () => {
		const w = mountComposer({ reply: { sender: "bot", text: "Plan:" } });
		expect(w.get('[data-testid="chat-reply-preview-sender"]').text()).toBe(
			"Replying to bot",
		);
		expect(w.get('[data-testid="chat-reply-preview-text"]').text()).toBe(
			"Plan:",
		);
		await w.get('[data-testid="chat-reply-cancel"]').trigger("click");
		expect(w.emitted("cancelReply")).toHaveLength(1);
	});

	it("cancels the reply on Escape, keeping the typed text", async () => {
		const w = mountComposer({
			modelValue: "draft",
			reply: { sender: "You", text: "" },
		});
		expect(w.get('[data-testid="chat-reply-preview-text"]').text()).toBe(
			"(attachment)",
		);
		await w.find("textarea").trigger("keydown", { key: "Escape" });
		expect(w.emitted("cancelReply")).toHaveLength(1);
		expect(w.emitted("update:modelValue")).toBeUndefined();
	});

	it("ignores Escape without a pending reply", async () => {
		const w = mountComposer();
		await w.find("textarea").trigger("keydown", { key: "Escape" });
		expect(w.emitted("cancelReply")).toBeUndefined();
	});
});
