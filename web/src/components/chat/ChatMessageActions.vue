<template>
	<div data-testid="chat-message-actions"
		class="flex shrink-0 items-center gap-0.5 opacity-0 transition-opacity focus-within:opacity-100 group-hover/msg:opacity-100 [@media(hover:none)]:hidden"
		:class="open ? 'opacity-100' : ''">
		<button v-if="canReact" type="button" data-testid="chat-message-react" aria-label="Add reaction"
			title="Add reaction" :aria-expanded="open"
			class="rounded-full p-1 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-700 dark:text-gray-500 dark:hover:bg-gray-800 dark:hover:text-gray-200"
			@click="emit('toggle-picker')">
			<FaceSmileIcon aria-hidden="true" class="h-4 w-4" />
		</button>
		<button type="button" data-testid="chat-message-reply" aria-label="Reply" title="Reply"
			class="rounded-full p-1 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-700 dark:text-gray-500 dark:hover:bg-gray-800 dark:hover:text-gray-200"
			@click="emit('reply')">
			<ArrowUturnLeftIcon aria-hidden="true" class="h-4 w-4" />
		</button>
	</div>
</template>

<script setup lang="ts">
// A message's hover actions on desktop (#2639): react and reply. Phones,
// which cannot hover, react by holding a message and reply by swiping it.
import ArrowUturnLeftIcon from "@heroicons/vue/24/outline/ArrowUturnLeftIcon";
import FaceSmileIcon from "@heroicons/vue/24/outline/FaceSmileIcon";

defineProps<{
	canReact: boolean;
	/** The message's reaction picker is open. */
	open: boolean;
}>();
const emit = defineEmits<{
	"toggle-picker": [];
	reply: [];
}>();
</script>
