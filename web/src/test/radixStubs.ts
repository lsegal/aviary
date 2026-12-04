/**
 * Shared radix-vue stand-ins for component tests (#2317), so each test file
 * does not paste its own `vi.mock("radix-vue", ...)` factory.
 *
 * `vi.mock` is hoisted above imports, so load this module inside the factory:
 *
 *   vi.mock("radix-vue", async () => {
 *     const { radixDialogParts } = await import("../../test/radixStubs");
 *     return radixDialogParts("AlertDialog");
 *   });
 *
 * File-local behavior goes on top as overrides of the returned part map.
 */
import {
	type Component,
	defineComponent,
	h,
	type InjectionKey,
	inject,
	provide,
} from "vue";

type Attrs = Record<string, unknown>;

/** Injected by the parts under an open-gated root to close it. */
const dismissKey: InjectionKey<() => void> = Symbol("radix-stub-dismiss");

/** Renders a plain element with the part's attributes and default slot. */
export function passPart(name: string, tag = "div"): Component {
	return defineComponent({
		name,
		inheritAttrs: false,
		setup(_, { slots, attrs }) {
			return () => h(tag, attrs, slots.default?.());
		},
	});
}

export interface RootPartOptions {
	/**
	 * Also render a `data-testid="dialog-dismiss"` button that closes the
	 * root, standing in for an outside click or Escape.
	 */
	dismissButton?: boolean;
}

/**
 * An open-gated root: renders its slot only while `open`, and provides a
 * dismiss callback that emits `update:open` false.
 */
export function rootPart(
	name: string,
	options: RootPartOptions = {},
): Component {
	return defineComponent({
		name,
		props: { open: Boolean },
		emits: ["update:open"],
		setup(props, { slots, emit }) {
			const dismiss = () => emit("update:open", false);
			provide(dismissKey, dismiss);
			return () => {
				if (!props.open) return null;
				const children = slots.default?.() ?? [];
				return h(
					"div",
					{ "data-testid": "dialog-root", "data-dialog-root": name },
					[
						options.dismissButton
							? h("button", {
									type: "button",
									"data-testid": "dialog-dismiss",
									onClick: dismiss,
								})
							: null,
						...children,
					],
				);
			};
		},
	});
}

/** Calls the enclosing root's dismiss callback, if any. */
export function useStubDismiss(): () => void {
	const dismiss = inject(dismissKey, undefined);
	return () => dismiss?.();
}

/**
 * A close part (DialogClose, AlertDialogCancel) that dismisses the enclosing
 * root on click. Rendered as a span with `data-testid="<name>-wrap"` unless
 * `attrs` overrides it.
 */
export function closePart(
	name: string,
	attrs: Attrs = {},
	tag = "span",
): Component {
	return defineComponent({
		name,
		props: { asChild: Boolean },
		setup(_, { slots }) {
			const dismiss = useStubDismiss();
			return () =>
				h(
					tag,
					{ "data-testid": `${name}-wrap`, ...attrs, onClick: dismiss },
					slots.default?.(),
				);
		},
	});
}

/**
 * A menu item that emits `select` on click unless disabled, and marks
 * itself `data-disabled` when disabled. `attrs` sets defaults such as a
 * test ID; the item's own attributes win over them.
 */
export function menuItemPart(name: string, attrs: Attrs = {}): Component {
	return defineComponent({
		name,
		inheritAttrs: false,
		props: { disabled: Boolean },
		emits: ["select"],
		setup(props, { slots, emit, attrs: own }) {
			return () =>
				h(
					"div",
					{
						role: "menuitem",
						...attrs,
						...own,
						"data-disabled": props.disabled ? "" : undefined,
						onClick: () => {
							if (!props.disabled) emit("select");
						},
					},
					slots.default?.(),
				);
		},
	});
}

export interface DialogPartsOptions extends RootPartOptions {
	/** Attributes for the close part (DialogClose or AlertDialogCancel). */
	closeAttrs?: Attrs;
}

/**
 * The parts of a radix Dialog or AlertDialog: an open-gated root, a close
 * part (DialogClose or AlertDialogCancel) wired to it, and passthroughs for
 * the rest.
 */
export function radixDialogParts(
	prefix: "Dialog" | "AlertDialog",
	options: DialogPartsOptions = {},
): Record<string, Component> {
	const close = prefix === "Dialog" ? "DialogClose" : "AlertDialogCancel";
	return {
		[`${prefix}Root`]: rootPart(`${prefix}Root`, options),
		[`${prefix}Portal`]: passPart(`${prefix}Portal`),
		[`${prefix}Overlay`]: passPart(`${prefix}Overlay`),
		[`${prefix}Content`]: passPart(`${prefix}Content`),
		[`${prefix}Title`]: passPart(`${prefix}Title`, "h2"),
		[`${prefix}Description`]: passPart(
			`${prefix}Description`,
			prefix === "Dialog" ? "p" : "div",
		),
		[close]: closePart(close, options.closeAttrs),
	};
}

export interface MenuPartsOptions {
	/** Default attributes for every menu item, such as a test ID. */
	itemAttrs?: Attrs;
}

/**
 * The parts of a radix DropdownMenu (or another menu with the same part
 * names): passthroughs for the structure and a select-emitting item.
 */
export function radixMenuParts(
	prefix = "DropdownMenu",
	options: MenuPartsOptions = {},
): Record<string, Component> {
	const parts: Record<string, Component> = {};
	for (const part of [
		"Root",
		"Trigger",
		"Portal",
		"Content",
		"Label",
		"Group",
		"Separator",
	]) {
		parts[`${prefix}${part}`] = passPart(`${prefix}${part}`);
	}
	parts[`${prefix}Item`] = menuItemPart(`${prefix}Item`, options.itemAttrs);
	return parts;
}
