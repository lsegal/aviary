import { computed } from "vue";
import { useSettingsStore } from "../stores/settings";

// The chat settings of aviary.yaml (#2639) that change what chats show:
// reactions and reply quotes, both shown unless turned off.
export function useChatSettings() {
	const store = useSettingsStore();
	if (!store.config && !store.loading) void store.fetchConfig();
	const chat = computed(() => store.config?.chat ?? {});
	return {
		showReactions: computed(() => chat.value.show_reactions !== false),
		showReplyQuotes: computed(() => chat.value.show_reply_quotes !== false),
	};
}
