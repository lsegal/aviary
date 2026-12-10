<template>
	<div role="menu" aria-label="React to message" data-testid="chat-reaction-bar"
		class="rounded-3xl border border-gray-200 bg-white p-1 shadow-lg dark:border-gray-700 dark:bg-gray-900">
		<div v-if="!expanded" class="flex items-center gap-0.5">
			<button v-for="emoji in REACTION_EMOJIS" :key="emoji" type="button" role="menuitem"
				:aria-label="`React with ${emoji}`" :title="`React with ${emoji}`" data-testid="chat-reaction-option"
				:data-emoji="emoji" :aria-pressed="selected.includes(emoji)" :class="optionClass(emoji)"
				@click="emit('react', emoji)">{{ emoji }}</button>
			<button type="button" role="menuitem" data-testid="chat-reaction-more" aria-label="More reactions"
				title="More reactions" :aria-expanded="false"
				class="flex h-8 w-8 items-center justify-center rounded-full bg-gray-100 text-gray-600 transition hover:bg-gray-200 hover:text-gray-900 dark:bg-gray-800 dark:text-gray-300 dark:hover:bg-gray-700 dark:hover:text-white"
				@click="expand">
				<PlusIcon aria-hidden="true" class="h-4 w-4" />
			</button>
		</div>
		<div v-else data-testid="chat-reaction-picker" class="grid max-h-56 grid-cols-8 gap-0.5 overflow-y-auto">
			<button v-for="emoji in ALL_REACTION_EMOJIS" :key="emoji" type="button" role="menuitem"
				:aria-label="`React with ${emoji}`" :title="`React with ${emoji}`" data-testid="chat-reaction-option"
				:data-emoji="emoji" :aria-pressed="selected.includes(emoji)" :class="optionClass(emoji)"
				@click="emit('react', emoji)">{{ emoji }}</button>
		</div>
	</div>
</template>

<script setup lang="ts">
// The reaction bar over a message's menu (#2639, #2656): the quick emoji
// and a "+" that opens the full emoji picker in its place.
import PlusIcon from "@heroicons/vue/24/outline/PlusIcon";
import { ref } from "vue";
import { ALL_REACTION_EMOJIS, REACTION_EMOJIS } from "../../lib/chatReactions";

const props = withDefaults(
	defineProps<{
		/** The emoji the user already placed, shown pressed. */
		selected?: string[];
	}>(),
	{ selected: () => [] },
);
const emit = defineEmits<{
	react: [emoji: string];
	/** The bar changed size, so whatever places it can place it again. */
	resize: [];
}>();

const expanded = ref(false);

function expand() {
	expanded.value = true;
	emit("resize");
}

function optionClass(emoji: string): string {
	return `flex h-8 w-8 items-center justify-center rounded-full text-lg leading-none transition hover:scale-110 hover:bg-gray-100 dark:hover:bg-gray-800 ${
		props.selected.includes(emoji) ? "bg-blue-100 dark:bg-blue-950" : ""
	}`;
}
</script>
