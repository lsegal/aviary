<template>
	<div data-testid="chat-reply-quote" class="mb-1 flex max-w-[85%] flex-col gap-0.5"
		:class="align === 'end' ? 'items-end' : 'items-start'">
		<span data-testid="chat-reply-quote-label" class="flex items-center gap-1 text-xs text-gray-500 dark:text-gray-400">
			<ArrowUturnLeftIcon aria-hidden="true" class="h-3 w-3" />
			{{ label }}
		</span>
		<button type="button" data-testid="chat-reply-quote-jump" :title="`Show the message ${label.toLowerCase()}`"
			class="max-w-full truncate rounded-lg border-l-2 border-gray-300 bg-gray-50 px-3 py-1 text-left text-sm text-gray-600 transition-colors hover:bg-gray-100 dark:border-gray-600 dark:bg-gray-900 dark:text-gray-300 dark:hover:bg-gray-800"
			@click="emit('jump', reply.id)">
			{{ firstLine(reply.content) || "(attachment)" }}
		</button>
	</div>
</template>

<script setup lang="ts">
// The compact quote above a reply (#2639): who replied to whom, and the
// first line of the quoted message, which it scrolls to on click.
import ArrowUturnLeftIcon from "@heroicons/vue/24/outline/ArrowUturnLeftIcon";
import { firstLine, type MessageReply } from "../../lib/chatReactions";

defineProps<{
	reply: MessageReply;
	/** For example "You replied to Aviary". */
	label: string;
	align: "start" | "end";
}>();
const emit = defineEmits<{
	jump: [id: string];
}>();
</script>
