// @vitest-environment happy-dom
import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import PrimaryModelSelector from "./PrimaryModelSelector.vue";

const ModelSelectorStub = {
	name: "ModelSelector",
	props: ["modelValue"],
	template: `<div class="picker" :data-value="JSON.stringify(modelValue)"></div>`,
};
const AppSelectStub = {
	name: "AppSelect",
	props: ["modelValue"],
	template: `<div class="balance" :data-value="modelValue"></div>`,
};

function mountSelector(props: { modelValue: unknown; balance?: string }) {
	return mount(PrimaryModelSelector, {
		props,
		attrs: { "data-field": "model" },
		global: {
			stubs: { ModelSelector: ModelSelectorStub, AppSelect: AppSelectStub },
		},
	});
}

// #2718: several primaries show the balance strategy picker.
describe("PrimaryModelSelector", () => {
	it("edits one model without a strategy", async () => {
		const w = mountSelector({ modelValue: "claude/opus" });
		const picker = w.findComponent(ModelSelectorStub);
		expect(picker.attributes("data-value")).toBe('["claude/opus"]');
		expect(picker.attributes("data-field")).toBe("model");
		expect(w.find('[data-testid="model-balance"]').exists()).toBe(false);
		picker.vm.$emit("update:modelValue", ["claude/opus", "codex/gpt-5"]);
		expect(w.emitted("update:modelValue")?.[0]).toEqual([
			["claude/opus", "codex/gpt-5"],
		]);
		picker.vm.$emit("update:modelValue", []);
		expect(w.emitted("update:modelValue")?.[1]).toEqual([""]);
	});

	it("shows the strategy for a list and keeps weights", async () => {
		const w = mountSelector({
			modelValue: [{ model: "codex/gpt-5", weight: 3 }, "claude/opus"],
			balance: "random",
		});
		expect(w.find(".balance").attributes("data-value")).toBe("random");
		w.findComponent(AppSelectStub).vm.$emit("update:modelValue", "round_robin");
		expect(w.emitted("update:balance")?.[0]).toEqual(["round_robin"]);
		w.findComponent(ModelSelectorStub).vm.$emit("update:modelValue", [
			"codex/gpt-5",
			"gemini/flash",
		]);
		expect(w.emitted("update:modelValue")?.[0]).toEqual([
			[{ model: "codex/gpt-5", weight: 3 }, "gemini/flash"],
		]);
	});
});
