<template>
	<div v-if="groups.length" data-testid="chat-message-reactions"
		class="absolute -bottom-3.5 z-[1] flex items-center gap-0.5 whitespace-nowrap rounded-full border border-gray-200 bg-white p-0.5 shadow-sm dark:border-gray-700 dark:bg-gray-900"
		:class="[align === 'end' ? 'right-0' : '-right-2', popPill ? 'chat-reaction-pop' : '']">
		<button v-for="g in groups" :key="g.emoji" type="button" data-testid="chat-reaction-chip"
			:data-emoji="g.emoji" :data-mine="g.mine ? 'true' : undefined" :data-agent="g.byAgent ? 'true' : undefined"
			:data-pop="popping.has(g.emoji) ? 'true' : undefined"
			:title="g.mine ? `${g.title} — click to remove yours` : g.title" :aria-pressed="g.mine"
			:aria-label="`${g.emoji} ${g.count}: ${g.title}`"
			class="inline-flex h-5 min-w-5 items-center justify-center gap-0.5 rounded-full px-1 text-sm leading-5 transition-colors"
			:class="[g.mine
				? 'bg-blue-100 text-blue-800 hover:bg-blue-200 dark:bg-blue-900 dark:text-blue-200 dark:hover:bg-blue-800'
				: 'text-gray-700 hover:bg-gray-100 dark:text-gray-200 dark:hover:bg-gray-800',
			popping.has(g.emoji) ? 'chat-reaction-pop' : '']"
			@click="emit('toggle', g.emoji, g.mine)">
			<span>{{ g.emoji }}</span>
			<span v-if="g.count > 1" class="text-xs tabular-nums">{{ g.count }}</span>
		</button>
	</div>
</template>

<script setup lang="ts">
// A message's reactions (#2639), as one pill tucked into the bubble's
// bottom-right corner and overlapping its edge (#2655). The parent bubble
// must be positioned. The pill overlays the bubble, so adding or removing a
// reaction never shifts the chat's layout. A reaction added while the
// message is on screen pops in; the ones it loaded with do not. A chip
// with the user's own reaction removes it on click; another adds the user's.
import { computed, reactive, ref, watch } from "vue";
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

/** The emoji present when the message was shown, or since popped in. */
const seen = new Set(groups.value.map((g) => g.emoji));
/** The emoji added since, which play the pop-in animation. */
const popping = reactive(new Set<string>());
/** The whole pill pops in when its first reaction arrives. */
const popPill = ref(false);

watch(groups, (now, before) => {
	const present = new Set(now.map((g) => g.emoji));
	for (const emoji of [...seen]) {
		if (!present.has(emoji)) {
			seen.delete(emoji);
			popping.delete(emoji);
		}
	}
	if (now.length && !before.length) popPill.value = true;
	if (!now.length) popPill.value = false;
	for (const emoji of present) {
		if (seen.has(emoji)) continue;
		seen.add(emoji);
		// The pill's own pop carries its first emoji.
		if (!popPill.value || before.length) popping.add(emoji);
	}
});
</script>

<style scoped>
.chat-reaction-pop {
	animation: chat-reaction-pop 320ms cubic-bezier(0.34, 1.56, 0.64, 1);
}

@keyframes chat-reaction-pop {
	0% {
		opacity: 0;
		transform: scale(0.3);
	}
	60% {
		opacity: 1;
		transform: scale(1.15);
	}
	100% {
		transform: scale(1);
	}
}

@media (prefers-reduced-motion: reduce) {
	.chat-reaction-pop {
		animation: none;
	}
}
</style>
