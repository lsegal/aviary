<template>
	<div ref="root" role="menu" aria-label="React to message" data-testid="chat-reaction-bar"
		class="z-20 flex items-center gap-0.5 rounded-full border border-gray-200 bg-white p-1 shadow-lg dark:border-gray-700 dark:bg-gray-900">
		<button v-for="emoji in REACTION_EMOJIS" :key="emoji" type="button" role="menuitem"
			:aria-label="`React with ${emoji}`" :title="`React with ${emoji}`" data-testid="chat-reaction-option"
			:data-emoji="emoji" :aria-pressed="selected.includes(emoji)"
			class="flex h-8 w-8 items-center justify-center rounded-full text-lg leading-none transition hover:scale-110 hover:bg-gray-100 dark:hover:bg-gray-800"
			:class="selected.includes(emoji) ? 'bg-blue-100 dark:bg-blue-950' : ''"
			@click="emit('react', emoji)">{{ emoji }}</button>
		<button v-if="showReply" type="button" role="menuitem" data-testid="chat-reaction-bar-reply"
			aria-label="Reply" title="Reply"
			class="ml-0.5 flex h-8 items-center gap-1 rounded-full px-2 text-sm text-gray-600 hover:bg-gray-100 hover:text-gray-900 dark:text-gray-300 dark:hover:bg-gray-800 dark:hover:text-white"
			@click="emit('reply')">
			<ArrowUturnLeftIcon aria-hidden="true" class="h-4 w-4" />
			Reply
		</button>
	</div>
</template>

<script setup lang="ts">
// The emoji a message can be reacted with (#2639): opened from a message's
// hover actions on desktop, or by holding the message on a phone, where it
// also offers Reply. It closes on a pick, a click elsewhere, or Escape.
import ArrowUturnLeftIcon from "@heroicons/vue/24/outline/ArrowUturnLeftIcon";
import { onMounted, onUnmounted, ref } from "vue";
import { REACTION_EMOJIS } from "../../lib/chatReactions";

withDefaults(
	defineProps<{
		/** The emoji the user already placed, shown pressed. */
		selected?: string[];
		showReply?: boolean;
	}>(),
	{ selected: () => [], showReply: false },
);
const emit = defineEmits<{
	react: [emoji: string];
	reply: [];
	close: [];
}>();

const root = ref<HTMLElement | null>(null);

function onPointerDown(e: PointerEvent) {
	if (root.value && !root.value.contains(e.target as Node)) emit("close");
}
function onKeydown(e: KeyboardEvent) {
	if (e.key === "Escape") emit("close");
}

onMounted(() => {
	// The press that opened the bar must not close it again.
	setTimeout(() => {
		document.addEventListener("pointerdown", onPointerDown, true);
	});
	document.addEventListener("keydown", onKeydown);
});
onUnmounted(() => {
	document.removeEventListener("pointerdown", onPointerDown, true);
	document.removeEventListener("keydown", onKeydown);
});
</script>
