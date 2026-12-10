<template>
	<div data-testid="chat-message-actions"
		class="flex shrink-0 items-center gap-0.5 opacity-0 transition-opacity focus-within:opacity-100 [@media(hover:none)]:hidden"
		:class="active ? 'opacity-100' : 'pointer-events-none focus-within:pointer-events-auto'"
		:data-active="active ? 'true' : undefined">
		<button type="button" data-testid="chat-message-reply" aria-label="Reply" title="Reply" :class="buttonClass"
			@click="emit('reply')">
			<ArrowUturnLeftIcon aria-hidden="true" class="h-4 w-4" />
		</button>
		<button type="button" data-testid="chat-message-more" aria-label="More actions" title="More actions"
			aria-haspopup="menu" :aria-expanded="menuOpen" :class="buttonClass"
			@click="emit('more', $event.currentTarget as HTMLElement)">
			<EllipsisHorizontalIcon aria-hidden="true" class="h-4 w-4" />
		</button>
	</div>
</template>

<script setup lang="ts">
// A message's actions on desktop (#2656): clicking the message shows Reply
// and a "..." that opens the message menu, with reactions and the rest.
// Phones, which hold a message for its menu, never show them.
import ArrowUturnLeftIcon from "@heroicons/vue/24/outline/ArrowUturnLeftIcon";
import EllipsisHorizontalIcon from "@heroicons/vue/24/outline/EllipsisHorizontalIcon";

defineProps<{
	/** The message was clicked, so its actions show. */
	active: boolean;
	/** The message's menu is open. */
	menuOpen: boolean;
}>();
const emit = defineEmits<{
	reply: [];
	more: [button: HTMLElement];
}>();

const buttonClass =
	"rounded-full p-1 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-700 dark:text-gray-500 dark:hover:bg-gray-800 dark:hover:text-gray-200";
</script>
