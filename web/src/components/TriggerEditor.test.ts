// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h } from "vue";
import type { TriggerFields } from "../lib/trigger";
import TriggerEditor from "./TriggerEditor.vue";

// #2205: TriggerEditor switches trigger kinds, edits each kind's inputs,
// emits the whole updated value, and previews the next runs after a debounce.

type Option = { value: string; label: string };

/** Stands in for AppSelect/AppCombobox and exposes props for assertions. */
function selectStub(name: string) {
	return defineComponent({
		name,
		props: {
			modelValue: { type: [String, Number], default: "" },
			name: { type: String, default: "" },
			options: { type: Array, default: () => [] },
			placeholder: { type: String, default: "" },
		},
		emits: ["update:modelValue"],
		setup(props) {
			return () =>
				h("div", { "data-testid": `${name}-${props.name}` }, props.placeholder);
		},
	});
}
const stubs = {
	AppSelect: selectStub("AppSelect"),
	AppCombobox: selectStub("AppCombobox"),
};

function fields(over: Partial<TriggerFields> = {}): TriggerFields {
	return {
		trigger: "daily",
		schedule: "",
		every: "",
		at: "09:00",
		days: "",
		startAt: "",
		timezone: "",
		overlap: "queue",
		missed: "skip",
		...over,
	};
}

let wrapper: VueWrapper | undefined;
let preview: ReturnType<typeof vi.fn<(s: TriggerFields) => Promise<string[]>>>;

function mountEditor(
	modelValue: TriggerFields,
	extra: { optional?: boolean } = {},
) {
	wrapper = mount(TriggerEditor, {
		props: {
			modelValue,
			preview,
			...extra,
			"onUpdate:modelValue": (v: TriggerFields) =>
				wrapper?.setProps({ modelValue: v }),
		},
		global: { stubs },
	});
	return wrapper;
}

function lastEmitted(w: VueWrapper): TriggerFields {
	const events = w.emitted<[TriggerFields]>("update:modelValue") ?? [];
	const last = events.at(-1);
	if (!last) throw new Error("no update:modelValue emitted");
	return last[0];
}

beforeEach(() => {
	vi.useFakeTimers();
	preview = vi.fn<(s: TriggerFields) => Promise<string[]>>(async () => []);
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
	vi.useRealTimers();
	vi.restoreAllMocks();
});

describe("TriggerEditor", () => {
	it("lists the trigger kinds and marks the selected one", () => {
		const w = mountEditor(fields({ trigger: "interval" }));
		const radios = w.findAll('[role="radio"]');
		expect(radios.map((r) => r.text())).toEqual([
			"Once",
			"Interval",
			"Daily",
			"Weekly",
			"Cron",
		]);
		expect(radios.map((r) => r.attributes("aria-checked"))).toEqual([
			"false",
			"true",
			"false",
			"false",
			"false",
		]);
	});

	it("offers a None tab when optional and explains an empty trigger", async () => {
		const w = mountEditor(fields({ trigger: "" }), { optional: true });
		const radios = w.findAll('[role="radio"]');
		expect(radios[0].text()).toBe("None");
		expect(radios[0].attributes("aria-checked")).toBe("true");
		expect(w.text()).toContain("Runs only when triggered manually");
		expect(w.find('[data-testid="trigger-preview"]').exists()).toBe(false);

		await radios[5].trigger("click");
		expect(lastEmitted(w)).toEqual(fields({ trigger: "cron" }));
		expect(w.find('input[name="schedule"]').exists()).toBe(true);
	});

	it("edits the interval, daily and cron inputs", async () => {
		const w = mountEditor(fields({ trigger: "interval" }));
		await w.find('input[name="every"]').setValue("2h");
		expect(lastEmitted(w).every).toBe("2h");
		expect(w.find('input[name="at"]').exists()).toBe(false);

		await w.findAll('[role="radio"]')[2].trigger("click");
		await w.find('input[name="at"]').setValue("17:30");
		expect(lastEmitted(w)).toMatchObject({ trigger: "daily", at: "17:30" });

		await w.findAll('[role="radio"]')[4].trigger("click");
		await w.find('input[name="schedule"]').setValue("0 9 * * 1-5");
		expect(lastEmitted(w)).toMatchObject({
			trigger: "cron",
			schedule: "0 9 * * 1-5",
		});
	});

	it("toggles weekly days and keeps them in week order", async () => {
		const w = mountEditor(fields({ trigger: "weekly", days: " Fri, mon " }));
		const dayButton = (d: string) =>
			w.findAll("button[aria-pressed]").find((b) => b.text() === d);
		expect(
			w
				.findAll("button[aria-pressed]")
				.filter((b) => b.attributes("aria-pressed") === "true")
				.map((b) => b.text()),
		).toEqual(["mon", "fri"]);

		await dayButton("wed")?.trigger("click");
		expect(lastEmitted(w).days).toBe("mon,wed,fri");

		await dayButton("mon")?.trigger("click");
		expect(lastEmitted(w).days).toBe("wed,fri");
		expect(dayButton("mon")?.attributes("aria-pressed")).toBe("false");
	});

	it("shows a once start time in local time and saves it as RFC 3339", async () => {
		const start = new Date(2026, 11, 3, 9, 30);
		const w = mountEditor(
			fields({ trigger: "once", startAt: start.toISOString() }),
		);
		const input = w.find<HTMLInputElement>('input[name="start_at"]');
		expect(input.element.value).toBe("2026-12-03T09:30");

		await input.setValue("2026-12-04T18:15");
		expect(lastEmitted(w).startAt).toBe(
			new Date(2026, 11, 4, 18, 15).toISOString(),
		);

		await input.setValue("");
		expect(lastEmitted(w).startAt).toBe("");
		expect(input.element.value).toBe("");
	});

	it("forwards timezone, overlap and missed choices", async () => {
		const w = mountEditor(fields({ timezone: "Mars/Olympus_Mons" }));
		const tz = w.findComponent({ name: "AppCombobox" });
		const zoneValues = (tz.props("options") as Option[]).map((o) => o.value);
		expect(zoneValues[0]).toBe("Mars/Olympus_Mons");
		expect(tz.props("placeholder")).toMatch(/^Local time \(/);

		tz.vm.$emit("update:modelValue", "Europe/Paris");
		expect(lastEmitted(w).timezone).toBe("Europe/Paris");
		await flushPromises();
		const listed = (
			w.findComponent({ name: "AppCombobox" }).props("options") as Option[]
		).map((o) => o.value);
		expect(listed).not.toContain("Mars/Olympus_Mons");

		const [overlap, missed] = w.findAllComponents({ name: "AppSelect" });
		expect((overlap.props("options") as Option[]).map((o) => o.value)).toEqual([
			"queue",
			"skip",
		]);
		overlap.vm.$emit("update:modelValue", "skip");
		expect(lastEmitted(w).overlap).toBe("skip");
		missed.vm.$emit("update:modelValue", "run_once");
		expect(lastEmitted(w).missed).toBe("run_once");
	});

	it("previews the next runs after a debounce", async () => {
		preview.mockResolvedValue(["2026-12-03T09:00:00Z", "not-a-date"]);
		const w = mountEditor(fields());
		expect(preview).not.toHaveBeenCalled();
		expect(w.text()).toContain("No upcoming runs.");

		await vi.advanceTimersByTimeAsync(250);
		await flushPromises();
		expect(preview).toHaveBeenCalledTimes(1);
		expect(preview).toHaveBeenCalledWith(fields());
		const items = w.findAll('[data-testid="trigger-preview"] li');
		expect(items).toHaveLength(2);
		expect(items[1].text()).toBe("not-a-date");
	});

	it("restarts the debounce on edits and ignores fields that don't schedule", async () => {
		const w = mountEditor(fields({ trigger: "interval", every: "1h" }));
		await vi.advanceTimersByTimeAsync(200);
		await w.find('input[name="every"]').setValue("2h");
		await vi.advanceTimersByTimeAsync(200);
		expect(preview).not.toHaveBeenCalled();
		await vi.advanceTimersByTimeAsync(50);
		expect(preview).toHaveBeenCalledTimes(1);
		expect(preview.mock.calls[0][0].every).toBe("2h");

		w.findAllComponents({ name: "AppSelect" })[0].vm.$emit(
			"update:modelValue",
			"skip",
		);
		await vi.advanceTimersByTimeAsync(500);
		expect(preview).toHaveBeenCalledTimes(1);
	});

	it("shows preview errors and clears them on success", async () => {
		preview
			.mockRejectedValueOnce(new Error("bad cron"))
			.mockRejectedValueOnce("plain failure")
			.mockResolvedValueOnce([]);
		const w = mountEditor(fields({ trigger: "cron", schedule: "x" }));
		const box = () => w.find('[data-testid="trigger-preview"]');

		await vi.advanceTimersByTimeAsync(250);
		await flushPromises();
		expect(box().text()).toContain("bad cron");

		await w.find('input[name="schedule"]').setValue("y");
		await vi.advanceTimersByTimeAsync(250);
		await flushPromises();
		expect(box().text()).toContain("plain failure");

		await w.find('input[name="schedule"]').setValue("0 9 * * *");
		await vi.advanceTimersByTimeAsync(250);
		await flushPromises();
		expect(box().text()).not.toContain("plain failure");
		expect(box().text()).toContain("No upcoming runs.");
	});

	it("cancels a pending preview on unmount", async () => {
		const w = mountEditor(fields());
		w.unmount();
		wrapper = undefined;
		await vi.advanceTimersByTimeAsync(500);
		expect(preview).not.toHaveBeenCalled();
	});
});
