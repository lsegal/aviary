<template>
	<div data-testid="chat-message-menu-layer" class="contents select-none [-webkit-touch-callout:none]">
		<div data-testid="chat-message-menu-backdrop" aria-hidden="true"
			class="fixed inset-0 z-40 [@media(hover:none)]:bg-black/20" @pointerdown.prevent="pressed = true" @click="onBackdropClick"
			@contextmenu.prevent />
		<ChatReactionBar v-if="canReact" ref="bar" class="fixed z-50" :style="barStyle" :selected="selected"
			@react="emit('react', $event)" @resize="place" />
		<div ref="menu" role="menu" aria-label="Message actions" data-testid="chat-message-menu"
			class="fixed z-50 min-w-44 overflow-hidden rounded-xl border border-gray-200 bg-white py-1 shadow-lg dark:border-gray-700 dark:bg-gray-900"
			:style="menuStyle">
			<button ref="replyItem" type="button" role="menuitem" data-testid="chat-message-menu-reply" :class="itemClass"
				@click="emit('reply')">
				<span>Reply</span>
				<ArrowUturnLeftIcon aria-hidden="true" class="h-4 w-4" />
			</button>
			<button v-if="canCopy" type="button" role="menuitem" data-testid="chat-message-menu-copy" :class="itemClass"
				@click="emit('copy')">
				<span>Copy</span>
				<DocumentDuplicateIcon aria-hidden="true" class="h-4 w-4" />
			</button>
		</div>
	</div>
</template>

<script setup lang="ts">
// A message's menu (#2656), opened by holding the message or from its "..."
// button: a reaction bar above the message and its actions, led by Reply,
// below it. It sits over the page so the chat's scrolling never clips it,
// above a backdrop the message itself rises over (z-index 40), and closes on a press elsewhere, Escape, a scroll, or a chosen action.
// The backdrop closes on the click, not the press, so the whole tap lands on
// it and nothing under it (a link, a message, the composer) reacts (#2686).
// Only a click whose press began on it counts: the click that ends the hold
// that opened the menu is not a tap outside it.
import ArrowUturnLeftIcon from "@heroicons/vue/24/outline/ArrowUturnLeftIcon";
import DocumentDuplicateIcon from "@heroicons/vue/24/outline/DocumentDuplicateIcon";
import {
	type ComponentPublicInstance,
	nextTick,
	onMounted,
	onUnmounted,
	ref,
} from "vue";
import ChatReactionBar from "./ChatReactionBar.vue";

const props = withDefaults(
	defineProps<{
		/** What the menu opens beside: the held message or its "..." button. */
		anchor: HTMLElement | null;
		/** Which edge of the anchor the menu lines up with. */
		align?: "start" | "end";
		canReact?: boolean;
		canCopy?: boolean;
		/** The emoji the user already placed, shown pressed. */
		selected?: string[];
	}>(),
	{ align: "start", canReact: true, canCopy: true, selected: () => [] },
);
const emit = defineEmits<{
	react: [emoji: string];
	reply: [];
	copy: [];
	close: [];
}>();

const itemClass =
	"flex w-full items-center justify-between gap-6 px-4 py-2 text-left text-sm text-gray-800 hover:bg-gray-100 focus-visible:bg-gray-100 focus-visible:outline-none dark:text-gray-100 dark:hover:bg-gray-800 dark:focus-visible:bg-gray-800";

/** Space kept between the menu, the anchor, and the window's edges. */
const GAP = 8;

const bar = ref<ComponentPublicInstance | null>(null);
const menu = ref<HTMLElement | null>(null);
const replyItem = ref<HTMLButtonElement | null>(null);
const barStyle = ref<Record<string, string>>({ visibility: "hidden" });
const menuStyle = ref<Record<string, string>>({ visibility: "hidden" });

function horizontal(rect: DOMRect, width: number): Record<string, string> {
	const vw = window.innerWidth;
	let left = props.align === "end" ? rect.right - width : rect.left;
	left = Math.max(GAP, Math.min(left, vw - width - GAP));
	return { left: `${left}px` };
}

/** Puts the bar above the anchor and the actions below it, kept on screen. */
async function place() {
	await nextTick();
	const anchor = props.anchor;
	const menuEl = menu.value;
	if (!anchor || !menuEl) return;
	const rect = anchor.getBoundingClientRect();
	const vh = window.innerHeight;
	const barEl = bar.value?.$el as HTMLElement | undefined;
	const barH = barEl?.offsetHeight ?? 0;
	const menuH = menuEl.offsetHeight;

	let barTop = rect.top - barH - GAP;
	let menuTop = rect.bottom + GAP;
	if (barEl && barTop < GAP) barTop = GAP;
	const minMenuTop = barEl ? barTop + barH + GAP : GAP;
	menuTop = Math.max(minMenuTop, Math.min(menuTop, vh - menuH - GAP));

	if (barEl) {
		barStyle.value = {
			top: `${barTop}px`,
			...horizontal(rect, barEl.offsetWidth),
		};
	}
	menuStyle.value = {
		top: `${menuTop}px`,
		...horizontal(rect, menuEl.offsetWidth),
	};
}

/** A press began on the backdrop, so the click that follows closes. */
const pressed = ref(false);
function onBackdropClick() {
	if (!pressed.value) return;
	pressed.value = false;
	emit("close");
}

function onKeydown(e: KeyboardEvent) {
	if (e.key === "Escape") {
		e.preventDefault();
		emit("close");
	}
}
function onScroll(e: Event) {
	const root = menu.value?.parentElement;
	if (root && e.target instanceof Node && root.contains(e.target)) return;
	emit("close");
}
function onResize() {
	emit("close");
}

onMounted(async () => {
	document.addEventListener("keydown", onKeydown);
	window.addEventListener("scroll", onScroll, true);
	window.addEventListener("resize", onResize);
	await place();
	replyItem.value?.focus({ preventScroll: true });
});
onUnmounted(() => {
	document.removeEventListener("keydown", onKeydown);
	window.removeEventListener("scroll", onScroll, true);
	window.removeEventListener("resize", onResize);
});
</script>
