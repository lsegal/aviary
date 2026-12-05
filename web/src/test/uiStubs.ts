/**
 * Shared stand-ins for the app's own UI components in component and view
 * tests (#2334), so each test file does not paste its own copy.
 *
 * The `*Stub()` factories return a whole module for `vi.mock`. `vi.mock` is
 * hoisted above imports, so load this module inside the factory:
 *
 *   vi.mock("../ui/ConfirmDialog.vue", async () => {
 *     const { confirmDialogStub } = await import("../../test/uiStubs");
 *     return confirmDialogStub();
 *   });
 *
 * `AppSelectStub` is a component for `global.stubs` and can be imported
 * normally.
 */
import { type Component, defineComponent, h, ref } from "vue";

/**
 * ConfirmDialog: renders only while `open`, with the title and default slot.
 * A `confirm` button runs `action` and shows a thrown error as
 * `role="alert"`; a `confirm-cancel` button emits `update:open` false.
 */
export function confirmDialogStub(): { default: Component } {
	return {
		default: defineComponent({
			props: {
				open: Boolean,
				title: String,
				action: Function,
				testId: String,
			},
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
}

/**
 * DeleteDataOption: a checkbox bound to `modelValue` that exposes its
 * props as `data-testid`, `data-kind`, `data-agent` and `data-name`.
 */
export function deleteDataOptionStub(): { default: Component } {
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
}

function inputSelect(name: string): Component {
	return defineComponent({
		name,
		inheritAttrs: false,
		props: { modelValue: String, options: Array, disabled: Boolean },
		emits: ["update:modelValue"],
		setup(props, { emit, attrs }) {
			return () =>
				h("input", {
					id: attrs.id,
					"data-testid": attrs["data-testid"] ?? attrs.id,
					"data-options": JSON.stringify(props.options),
					disabled: props.disabled,
					value: props.modelValue,
					onInput: (e: Event) =>
						emit("update:modelValue", (e.target as HTMLInputElement).value),
				});
		},
	});
}

/**
 * The `ui/select` module: `AppSelect` and `AppCombobox` as plain inputs with
 * the passed `id`, a `data-testid` (falling back to the `id`), the options
 * as JSON in `data-options`, and `disabled`. Typing emits
 * `update:modelValue`.
 */
export function selectStubs(): Record<"AppSelect" | "AppCombobox", Component> {
	return {
		AppSelect: inputSelect("AppSelect"),
		AppCombobox: inputSelect("AppCombobox"),
	};
}

/** A native select element standing in for the radix AppSelect. */
export const AppSelectStub = defineComponent({
	name: "AppSelect",
	props: {
		modelValue: { type: String, default: "" },
		options: { type: Array as () => { value: string; label: string }[] },
		ariaLabel: String,
		disabled: Boolean,
	},
	emits: ["update:modelValue"],
	setup(props, { emit }) {
		return () =>
			h(
				"select",
				{
					"aria-label": props.ariaLabel,
					disabled: props.disabled,
					value: props.modelValue,
					onChange: (e: Event) =>
						emit("update:modelValue", (e.target as HTMLSelectElement).value),
				},
				(props.options ?? []).map((o) =>
					h("option", { value: o.value }, o.label),
				),
			);
	},
});
