<template>
	<div v-if="groups.length" data-testid="chat-message-reactions" class="mt-1 flex flex-wrap gap-1"
		:class="align === 'end' ? 'justify-end' : 'justify-start'">
		<button v-for="g in groups" :key="g.emoji" type="button" data-testid="chat-reaction-chip"
			:data-emoji="g.emoji" :data-mine="g.mine ? 'true' : undefined" :data-agent="g.byAgent ? 'true' : undefined"
			:title="g.mine ? `${g.title} — click to remove yours` : g.title" :aria-pressed="g.mine"
			:aria-label="`${g.emoji} ${g.count}: ${g.title}`"
			class="inline-flex items-center gap-1 rounded-full border px-2 py-0.5 text-sm leading-5 transition-colors"
			:class="g.mine
				? 'border-blue-300 bg-blue-50 text-blue-800 hover:bg-blue-100 dark:border-blue-700 dark:bg-blue-950 dark:text-blue-200 dark:hover:bg-blue-900'
				: 'border-gray-200 bg-white text-gray-700 hover:bg-gray-50 dark:border-gray-700 dark:bg-gray-900 dark:text-gray-200 dark:hover:bg-gray-800'"
			@click="emit('toggle', g.emoji, g.mine)">
			<span>{{ g.emoji }}</span>
			<span v-if="g.count > 1" class="text-xs tabular-nums">{{ g.count }}</span>
		</button>
	</div>
</template>

<script setup lang="ts">
// The reactions under a message (#2639), one chip per emoji. A chip with
// the user's own reaction removes it on click; another adds the user's.
import { computed } from "vue";
import { groupReactions, type MessageReaction } from "../../lib/chatReactions";

const props = defineProps<{
	reactions?: MessageReaction[];
	agentName: string;
	align: "start" | "end";
}>();
const emit = defineEmits<{
	toggle: [emoji: string, mine: boolean];
}>();

const groups = computed(() => groupReactions(props.reactions, props.agentName));
</script>
