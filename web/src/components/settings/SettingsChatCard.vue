<template>
	<div :class="card" data-testid="display-chat">
		<h3 :class="heading">Chat</h3>
		<p :class="hint">
			Replies and reactions in every chat. These are saved to aviary.yaml's <code>chat</code> section, so they apply
			for everyone using this Aviary, the same as <code>aviary config chat.…</code>.
		</p>
		<div class="divide-y divide-gray-100 dark:divide-gray-800">
			<div class="flex items-start gap-4 py-3">
				<div class="min-w-0 flex-1">
					<p :class="rowLabel">Acknowledgement reactions</p>
					<p :class="rowHint">Agents can react to your message to acknowledge it, instead of or as well as replying.</p>
				</div>
				<ToggleSwitch data-testid="chat-ack-reactions" label="Acknowledgement reactions" :model-value="ackReactions"
					:disabled="busy" @update:model-value="save({ ack_reactions: $event })" />
			</div>
			<div class="flex items-start gap-4 py-3">
				<div class="min-w-0 flex-1">
					<label :class="rowLabel" for="chat-ack-emoji">Acknowledgement emoji</label>
					<p :class="rowHint">The emoji agents acknowledge with. Leave empty for {{ DEFAULT_ACK_EMOJI }}.</p>
				</div>
				<input id="chat-ack-emoji" v-model="emoji" data-testid="chat-ack-emoji" type="text"
					:placeholder="DEFAULT_ACK_EMOJI" :disabled="busy || !ackReactions" autocomplete="off" data-1p-ignore
					data-lpignore="true" data-form-type="other"
					class="w-20 rounded-lg border border-gray-300 bg-white px-2 py-1 text-center text-lg disabled:opacity-50 dark:border-gray-700 dark:bg-gray-800 dark:text-white"
					@change="saveEmoji" @keydown.enter.prevent="saveEmoji" />
			</div>
			<div class="flex items-start gap-4 py-3">
				<div class="min-w-0 flex-1">
					<p :class="rowLabel">Show reactions</p>
					<p :class="rowHint">Show emoji reactions under messages, and the reaction button.</p>
				</div>
				<ToggleSwitch data-testid="chat-show-reactions" label="Show reactions" :model-value="showReactions"
					:disabled="busy" @update:model-value="save({ show_reactions: $event })" />
			</div>
			<div class="flex items-start gap-4 py-3">
				<div class="min-w-0 flex-1">
					<p :class="rowLabel">Show reply quotes</p>
					<p :class="rowHint">Show the quoted message above a reply.</p>
				</div>
				<ToggleSwitch data-testid="chat-show-reply-quotes" label="Show reply quotes" :model-value="showReplyQuotes"
					:disabled="busy" @update:model-value="save({ show_reply_quotes: $event })" />
			</div>
		</div>
		<p v-if="error" role="alert" data-testid="chat-settings-error" class="mt-2 text-xs text-red-600 dark:text-red-400">
			{{ error }}
		</p>
	</div>
</template>

<script setup lang="ts">
// Settings → Display's Chat card (#2639): the chat section of aviary.yaml.
// Unlike the rest of the tab, which is the user's own look, these are
// server settings; like it, each change saves at once.
import { computed, onMounted, ref, watch } from "vue";
import {
	type ChatConfig,
	DEFAULT_ACK_EMOJI,
	useSettingsStore,
} from "../../stores/settings";
import ToggleSwitch from "../ui/ToggleSwitch.vue";

const emojiChar = /\p{Extended_Pictographic}|\p{Regional_Indicator}|\u20E3/u;

// isSingleEmoji reports whether value is one grapheme that is an emoji, so
// ZWJ sequences, flags, and keycaps count as one character (#2977). It
// matches config validation of chat.ack_emoji.
function isSingleEmoji(value: string): boolean {
	const segments = [
		...new Intl.Segmenter(undefined, { granularity: "grapheme" }).segment(
			value,
		),
	];
	return segments.length === 1 && emojiChar.test(value);
}

const store = useSettingsStore();
const chat = computed<ChatConfig>(() => store.config?.chat ?? {});
const ackReactions = computed(() => chat.value.ack_reactions !== false);
const showReactions = computed(() => chat.value.show_reactions !== false);
const showReplyQuotes = computed(() => chat.value.show_reply_quotes !== false);
const emoji = ref(chat.value.ack_emoji ?? "");
watch(
	() => chat.value.ack_emoji,
	(value) => {
		emoji.value = value ?? "";
	},
);
const busy = ref(false);
const error = ref("");

async function save(change: Partial<ChatConfig>) {
	busy.value = true;
	error.value = "";
	try {
		await store.saveChat(change);
	} catch (e) {
		error.value = e instanceof Error ? e.message : String(e);
	} finally {
		busy.value = false;
	}
}

function saveEmoji() {
	const value = emoji.value.trim();
	if (value && !isSingleEmoji(value)) {
		error.value = `Acknowledgement emoji must be a single emoji, such as ${DEFAULT_ACK_EMOJI}.`;
		return;
	}
	error.value = "";
	if (value === (chat.value.ack_emoji ?? "")) return;
	void save({ ack_emoji: value || undefined });
}

onMounted(() => {
	if (!store.config && !store.loading) void store.fetchConfig();
});

const card =
	"min-w-0 rounded-xl border border-gray-200 bg-white p-5 dark:border-gray-800 dark:bg-gray-900";
const heading =
	"text-sm font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400";
const hint = "mb-3 mt-1 text-xs text-gray-500 dark:text-gray-400";
const rowLabel = "text-sm font-medium text-gray-900 dark:text-gray-100";
const rowHint = "mt-0.5 text-xs text-gray-500 dark:text-gray-400";
</script>
