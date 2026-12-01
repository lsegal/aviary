// Vue forwards attributes a component does not declare to its root element.
// TypeScript 7's Vue content mapper reports every undeclared prop, so declare
// the plain HTML attributes and listeners this app passes through components
// (its own and radix-vue's primitives). Keep the list narrow: wider DOM
// attributes such as onSelect or hidden clash with components' own props.
import type {
	ButtonHTMLAttributes,
	HTMLAttributes,
	InputHTMLAttributes,
} from "vue";

type ForwardedAttributes = Pick<
	HTMLAttributes,
	| "id"
	| "title"
	| "tabindex"
	| "onClick"
	| "onFocus"
	| "onKeydown"
	| "onMousedown"
	| "onPaste"
	| "onPointerdown"
	| "onPointerenter"
	| "onPointerleave"
> &
	Pick<InputHTMLAttributes, "placeholder" | "autocomplete"> &
	Pick<ButtonHTMLAttributes, "disabled">;

declare module "vue" {
	interface ComponentCustomProps extends ForwardedAttributes {}
}
