<template>
	<component :is="props.agent ? 'div' : AppLayout" :class="props.agent ? 'relative h-full min-h-0' : undefined">
		<!-- Under a page breadcrumb, the chat fills what's left rather than
			the whole page, so its newest line and pill stay above the composer. -->
		<div class="flex h-full min-h-0 flex-1 flex-col">
			<!-- Chat picker: the sidebar's Chats list covers wide screens. A pinned
				session is the only chat, so it has none. -->
			<div v-if="selectedAgent && !props.session" data-testid="chat-picker"
				class="items-center gap-2 border-b border-gray-200 bg-gray-50 px-4 py-2 select-none dark:border-gray-800 dark:bg-gray-900/50"
				:class="props.agent ? 'flex' : 'flex lg:hidden'">
				<DropdownMenuRoot>
					<DropdownMenuTrigger asChild>
						<button type="button"
							class="min-w-0 flex-1 truncate rounded-md border border-gray-300 bg-white px-3 py-1.5 text-left text-sm text-gray-900 dark:border-gray-700 dark:bg-gray-800 dark:text-white">
							{{ selectedSessionName }}
						</button>
					</DropdownMenuTrigger>
					<DropdownMenuContent align="start" :side-offset="4"
						class="z-50 max-h-64 overflow-y-auto rounded-lg border border-gray-200 bg-white p-1 shadow-md dark:border-gray-700 dark:bg-gray-900">
						<DropdownMenuItem v-for="s in sessions" :key="s.id" @select="selectSession(s.id)"
							class="cursor-pointer rounded px-3 py-1.5 text-sm transition-colors"
							:class="selectedSessionId === s.id
								? 'font-semibold text-blue-700 bg-blue-50 dark:text-blue-400 dark:bg-blue-950/40'
								: 'text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-800'">
							{{ chatDisplayName(s) }}
						</DropdownMenuItem>
					</DropdownMenuContent>
				</DropdownMenuRoot>
				<button type="button" title="New chat" aria-label="New chat"
					class="shrink-0 rounded px-2 py-1 text-base leading-none text-gray-400 transition-colors hover:text-blue-600 dark:text-gray-500 dark:hover:text-blue-400"
					:disabled="sessionsLoading" @click="createSession">+</button>
				<span v-if="sessionsLoading" class="shrink-0 text-xs text-gray-400">Loading…</span>
			</div>

			<!-- Messages -->
			<div class="relative flex-1 overflow-hidden">
				<div ref="messagesEl" data-testid="chat-messages" class="h-full overflow-y-auto px-6 py-4 space-y-4" @scroll="onMessagesScroll">
					<div v-if="!selectedAgent" class="flex h-full items-center justify-center text-sm text-gray-400">
						Pick an agent in the sidebar to start chatting.
					</div>
					<div v-else-if="messagesLoading && messages.length === 0" data-testid="chat-messages-loading"
						role="status" aria-live="polite"
						class="flex h-full items-center justify-center gap-2 text-sm text-gray-400">
						<span aria-hidden="true"
							class="h-4 w-4 animate-spin rounded-full border-2 border-gray-300 border-t-blue-500 dark:border-gray-700 dark:border-t-blue-400" />
						Loading chat…
					</div>
					<template v-else>
						<template v-for="item in renderItems"
							:key="item.type === 'message' ? messageKey(item.msg, item.key) : item.key">
							<!-- Date divider -->
							<div v-if="item.type === 'date-divider'" class="flex justify-center my-4">
								<span class="text-xs font-medium text-gray-400 dark:text-gray-500 select-none">{{ item.label }}</span>
							</div>
							<!-- Tool calls: consecutive calls to one tool as one pill, or
								in compact mode the turn's calls behind one disclosure (#2720). -->
							<div v-else-if="item.type === 'tools'" class="my-0.5">
								<ChatToolGroup :calls="item.calls" />
							</div>
							<div v-else-if="item.type === 'tool-turn'" class="my-0.5">
								<ChatToolTurn :calls="item.calls" :running="item.running" :started-at="item.startedAt"
									:finished-at="item.finishedAt" />
							</div>
							<!-- Regular user / assistant messages -->
							<div v-else-if="item.type === 'message'" :id="messageAnchor(item.msg)"
								class="flex flex-col rounded-xl transition-colors duration-700"
								:class="[item.msg.role === 'user' ? 'items-end' : 'items-start', item.msg.id && item.msg.id === highlightedId ? 'bg-blue-50 dark:bg-blue-950/40' : '']"
								:data-testid="item.msg.role === 'user' ? 'chat-user-message' : 'chat-assistant-message'"
								:data-message-id="item.msg.id">
								<ChatReplyQuote v-if="showReplyQuotes && item.msg.replyTo" :reply="item.msg.replyTo"
									:label="replyLabel(item.msg)" :align="item.msg.role === 'user' ? 'end' : 'start'"
									@jump="jumpToMessage" />
								<div class="relative w-full">
									<span v-if="gestures.offset(messageKey(item.msg, item.key)) > 0" data-testid="chat-swipe-reply-icon"
										aria-hidden="true"
										class="absolute left-0 top-1/2 flex h-8 w-8 -translate-y-1/2 items-center justify-center rounded-full bg-gray-100 text-gray-600 dark:bg-gray-800 dark:text-gray-300"
										:style="{ opacity: Math.min(1, gestures.offset(messageKey(item.msg, item.key)) / SWIPE_REPLY_PX) }">
										<ArrowUturnLeftIcon class="h-4 w-4" />
									</span>
									<div data-testid="chat-message-row" class="group/msg flex w-full items-center gap-1 [touch-action:pan-y]"
										:class="[item.msg.role === 'user' ? 'flex-row-reverse' : '', gestures.offset(messageKey(item.msg, item.key)) > 0 ? '' : 'transition-transform', menuKey === messageKey(item.msg, item.key) ? 'pointer-events-none relative z-[45]' : '', gestures.holding(messageKey(item.msg, item.key)) ? '[-webkit-touch-callout:none]' : '']"
										:style="gestures.offset(messageKey(item.msg, item.key)) > 0 ? { transform: `translateX(${gestures.offset(messageKey(item.msg, item.key))}px)` } : undefined"
										:data-message-key="messageKey(item.msg, item.key)"
										v-bind="canReply(item.msg) ? gestures.bind(messageKey(item.msg, item.key)) : {}">
								<!-- A bubble with reactions keeps room at its bottom for their
									pill, so the pill never covers the footer's time and model (#2726). -->
								<div data-testid="chat-message-bubble"
									:class="[item.msg.role === 'user'
										? 'relative inline-flex max-w-[85%] flex-col items-start gap-1 rounded-xl bg-blue-600 px-4 py-2 text-base text-white'
										: item.msg.isError
											? 'relative inline-flex flex-col items-start gap-1 rounded-xl border border-red-200 bg-red-50 px-4 py-2 text-base text-red-700 max-w-[90%] dark:border-red-800 dark:bg-red-950 dark:text-red-300'
											: 'relative inline-flex flex-col items-start gap-1 rounded-xl bg-gray-100 px-4 py-2 text-base text-gray-900 max-w-[90%] dark:bg-gray-800 dark:text-gray-100',
									hasReactions(item.msg) ? 'pb-4' : '']">
									<template v-for="(mediaURL, mi) in item.msg.mediaURLs ?? []" :key="mi">
										<button v-if="isImageMedia(mediaURL)" type="button"
											class="cursor-zoom-in" @click="openExpandedImage(item.msg.mediaURLs ?? [], mediaURL)">
											<img :src="mediaURL" class="max-w-full rounded-lg" style="max-height:320px" />
										</button>
										<video v-else-if="isVideoMedia(mediaURL)" :src="mediaURL"
											controls class="max-w-full rounded-lg" style="max-height:320px" />
										<audio v-else-if="isAudioMedia(mediaURL)" :src="mediaURL"
											controls class="max-w-full" />
										<a v-else :href="mediaURL" target="_blank" rel="noopener noreferrer"
											:download="attachmentName(mediaURL) || undefined"
											class="text-sm underline underline-offset-2 opacity-90 hover:opacity-100">
											{{ attachmentName(mediaURL) || "Open attachment" }}
										</a>
									</template>
									<div v-if="item.msg.text && item.msg.role === 'user'" data-testid="chat-message-content"
										class="chat-markdown chat-markdown-user prose prose-invert max-w-full"
										v-html="renderUserMarkdown(item.msg.text)" />
									<span v-if="item.msg.text && item.msg.role === 'assistant' && item.msg.isError"
										class="max-w-full whitespace-pre-wrap [overflow-wrap:anywhere] font-mono text-sm [&_a]:underline" v-html="renderLinkedText(item.msg.text)" />
									<div v-if="item.msg.text && item.msg.role === 'assistant' && !item.msg.isError"
										data-testid="chat-message-content" class="chat-markdown prose dark:prose-invert max-w-full"
										v-html="renderMarkdown(item.msg.text)" />
									<span v-if="item.isLastInGroup && item.msg.timestamp" data-testid="chat-message-footer"
										:class="item.msg.role === 'user' ? 'text-xs opacity-60 self-end' : item.msg.isError ? 'text-xs text-red-400 dark:text-red-500 self-end' : 'text-xs text-gray-400 dark:text-gray-500 self-end'">
										{{ formatTime(item.msg.timestamp) }}{{ item.msg.model ? ' | ' + item.msg.model : '' }}
									</span>
									<ChatReactions v-if="showReactions" :reactions="item.msg.reactions" :agent-name="selectedAgent"
										:align="item.msg.role === 'user' ? 'end' : 'start'"
										@toggle="(emoji, mine) => reactTo(item.msg, emoji, mine)" />
								</div>
										<ChatMessageActions v-if="canReply(item.msg)"
											:active="activeKey === messageKey(item.msg, item.key)"
											:menu-open="menuKey === messageKey(item.msg, item.key)"
											@reply="startReply(item.msg)" @more="openMenu(messageKey(item.msg, item.key), $event)" />
									</div>
									<ChatMessageMenu v-if="menuKey === messageKey(item.msg, item.key)" :anchor="menuAnchor"
										:align="item.msg.role === 'user' ? 'end' : 'start'" :can-react="showReactions && !!item.msg.id"
										:can-copy="!!item.msg.text" :selected="userReactions(item.msg)"
										@react="reactTo(item.msg, $event)" @reply="startReply(item.msg)"
										@copy="copyMessage(item.msg)" @close="closeMenu" />
								</div>
								<!-- A channel message a workflow handled: the agent did not
									reply to it, and the workflow's run is one click away. -->
								<p v-if="item.msg.workflows?.length" data-testid="chat-message-workflows"
									class="mt-1 flex flex-wrap items-center justify-end gap-1 text-xs text-gray-500 dark:text-gray-400">
									<BoltIcon aria-hidden="true" class="h-3.5 w-3.5" />
									Handled by workflow
									<template v-for="(w, wi) in item.msg.workflows" :key="w.task_id">
										<router-link :to="workflowRunLink(w)" data-testid="chat-message-workflow-link"
											class="font-medium text-blue-600 hover:underline dark:text-blue-400">{{ w.name }}</router-link><span v-if="wi < item.msg.workflows.length - 1">,</span>
									</template>
								</p>
								<!-- A failed turn's error hangs off the bottom of its message,
									offset so it reads as part of that bubble. -->
								<div v-if="item.error" data-testid="chat-message-error"
									class="relative z-[1] -mt-2 mr-6 flex justify-end">
									<div
										class="inline-flex max-w-lg flex-col items-start gap-1 rounded-b-xl rounded-tl-xl border border-red-200 bg-red-50 px-3 py-1.5 text-left text-red-700 shadow-sm dark:border-red-800 dark:bg-red-950 dark:text-red-300">
										<span class="max-w-full whitespace-pre-wrap [overflow-wrap:anywhere] font-mono text-sm [&_a]:underline" v-html="renderLinkedText(item.error.text)" />
										<div class="flex items-center gap-1.5 self-end text-xs text-red-400 dark:text-red-500">
											<span v-if="item.error.timestamp">
												{{ formatTime(item.error.timestamp) }}{{ item.error.model ? ' | ' + item.error.model : '' }}
											</span>
											<button type="button" data-testid="chat-message-retry" aria-label="Retry"
												title="Retry this message"
												class="rounded-full p-0.5 text-red-500 transition-colors hover:bg-red-100 hover:text-red-700 dark:text-red-400 dark:hover:bg-red-900 dark:hover:text-red-200"
												@click="retryMessage(item.msg, item.error)">
												<ArrowPathIcon aria-hidden="true" class="h-3.5 w-3.5" />
											</button>
										</div>
									</div>
								</div>
							</div>
						</template>
						<div v-if="showThinking" data-testid="chat-typing" class="text-left">
							<ChatActivityIndicator />
						</div>
						<div v-if="messages.length === 0 && !currentSessionProcessing"
							class="text-center text-sm text-gray-400 mt-8">
							No messages yet — say something!
						</div>
					</template>
				</div>

				<MoreBelowPill v-if="showMore" :count="newCount" data-testid="chat-more-below"
					@click="scrollToBottom()" />
			</div>

			<!-- Input -->
			<div class="sticky bottom-0 z-10 bg-white px-6 pb-4 pt-2 dark:bg-gray-950">
				<ChatComposer ref="composerRef" v-model="input" v-model:attachments="attachments"
					:disabled="!selectedAgent || !selectedSessionId" :running="currentSessionProcessing"
					:history="userMessageHistory" :reply="replyPreview" @submit="send" @stop="stopSession"
					@cancel-reply="replyTarget = null" />
			</div>
		</div>
		<ImageLightbox v-model:index="expandedImageIndex" :images="expandedImages" />

	</component>
</template>

<script setup lang="ts">
import ArrowPathIcon from "@heroicons/vue/24/outline/ArrowPathIcon";
import ArrowUturnLeftIcon from "@heroicons/vue/24/outline/ArrowUturnLeftIcon";
import BoltIcon from "@heroicons/vue/24/outline/BoltIcon";
import {
	DropdownMenuContent,
	DropdownMenuItem,
	DropdownMenuRoot,
	DropdownMenuTrigger,
} from "radix-vue";
import { computed, nextTick, onMounted, onUnmounted, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import AppLayout from "../components/AppLayout.vue";
import {
	attachmentName,
	type ChatAttachment,
} from "../components/chat/attachments";
import ChatActivityIndicator from "../components/chat/ChatActivityIndicator.vue";
import ChatComposer from "../components/chat/ChatComposer.vue";
import ChatMessageActions from "../components/chat/ChatMessageActions.vue";
import ChatMessageMenu from "../components/chat/ChatMessageMenu.vue";
import ChatReactions from "../components/chat/ChatReactions.vue";
import ChatReplyQuote from "../components/chat/ChatReplyQuote.vue";
import ChatToolGroup from "../components/chat/ChatToolGroup.vue";
import ChatToolTurn from "../components/chat/ChatToolTurn.vue";
import {
	chatDraftKey,
	getChatDraft,
	setChatDraft,
} from "../components/chat/drafts";
import MoreBelowPill from "../components/MoreBelowPill.vue";
import ImageLightbox, {
	type LightboxImage,
} from "../components/ui/ImageLightbox.vue";
import { useAutoFollow } from "../composables/useAutoFollow";
import { useChatSettings } from "../composables/useChatSettings";
import { useDisplayPrefs } from "../composables/useDisplayPrefs";
import { useMCP } from "../composables/useMCP";
import { useMessageGestures } from "../composables/useMessageGestures";
import { useStream } from "../composables/useStream";
import {
	dedupeToolMessages,
	extractCompleteToolPayload,
	formatDateLabel,
	formatTime,
	isAudioMedia,
	isErrorMessage,
	isImageMedia,
	isVideoMedia,
	type Message,
	type MessageWorkflow,
	parseToolChunk,
	parseToolMessage,
	savedAudioURL,
	type ToolData,
	toolName,
} from "../lib/chatMessages";
import {
	applyUserReaction,
	firstLine,
	hasUserReaction,
	type MessageReaction,
	type MessageReply,
	SWIPE_REPLY_PX,
} from "../lib/chatReactions";
import {
	renderLinkedText,
	renderMarkdown,
	renderUserMarkdown,
} from "../lib/markdown";
import { type ToolCallEntry, timeMs, toolRuns } from "../lib/toolCallGroups";
import { useAgentsStore } from "../stores/agents";
import { useAuthStore } from "../stores/auth";
import {
	chatDisplayName,
	isMainChat,
	useChatSessionsStore,
} from "../stores/chatSessions";
import { taskRunPath, taskSessionPath } from "../stores/settings";

type MessageItem = {
	type: "message";
	key: string;
	msg: Message;
	isLastInGroup: boolean;
	/** The error of this user message's failed turn, shown on its bubble. */
	error?: Message;
};

type DisplayItem =
	| { type: "date-divider"; key: string; label: string }
	| MessageItem;

/** Consecutive calls to one tool (#2720). */
type ToolsItem = { type: "tools"; key: string; calls: ToolCallEntry[] };

/** A turn's tool calls in the compact display (#2720). */
type ToolTurnItem = {
	type: "tool-turn";
	key: string;
	calls: ToolCallEntry[];
	running: boolean;
	startedAt?: number;
	finishedAt?: number;
};

type RenderItem =
	| Exclude<DisplayItem, MessageItem>
	| MessageItem
	| ToolsItem
	| ToolTurnItem;

/** What a session's running turn has streamed so far, kept by the server so
 * any client that opens the chat mid-turn shows the same live state. */
interface ActiveTurn {
	agent_id?: string;
	session_id?: string;
	processing?: boolean;
	items?: Array<{ text?: string; media_url?: string; tool?: ToolData }>;
}

interface PersistedMessage {
	id?: string;
	session_id?: string;
	role: "user" | "assistant" | "system" | "tool";
	content: string;
	media_urls?: string[];
	model?: string;
	workflows?: MessageWorkflow[];
	sender?: { id?: string; name?: string };
	reply_to?: MessageReply;
	reactions?: MessageReaction[];
	/** "reaction" for the message that delivered a reaction to the agent. */
	event?: string;
	timestamp?: string;
}

const props = defineProps<{
	/** Pins the chat to this agent and embeds it without the app layout,
	 * agent tabs, or route changes, as the Code Loop board's side panel does. */
	agent?: string;
	/** The Code Loop board the embedded chat was opened from, sent with each
	 * prompt so the agent answers about that project. */
	project?: string;
	/** Pins the embedded chat to this one session, with no chat picker, as
	 * the Code Loop prompt chat does with its hidden session. */
	session?: string;
}>();
const emit = defineEmits<{
	/** A turn's reply stream ended, with or without an error, so whatever
	 * its tool calls changed can be reloaded now. */
	turnEnd: [];
	/** Whether the selected chat's messages are still loading for the first
	 * time, so a host can show its own pending state. */
	loading: [loading: boolean];
}>();

/** How many of a pinned session's latest messages are loaded, as the
 * `aviary watch` prompt chat does, so a long history opens quickly. */
const PINNED_HISTORY_LIMIT = 200;

/** A workflow's run, or the workflow's page when the run is unknown. */
function workflowRunLink(w: MessageWorkflow): string {
	const [agent, ...rest] = w.task_id.split("/");
	const task = rest.join("/") || w.name;
	return w.job_id
		? taskRunPath(agent, task, w.job_id)
		: taskSessionPath(agent, task);
}

const agentsStore = useAgentsStore();
const chatSessions = useChatSessionsStore();
const authStore = useAuthStore();
const route = useRoute();
const router = useRouter();
const { streamAgent } = useStream();
function chatPath(agent: string, sessionId?: string): string {
	const base = `/agents/${encodeURIComponent(agent)}/chat`;
	return sessionId ? `${base}/${sessionId}` : base;
}

const { callTool } = useMCP();

const selectedAgent = ref("");
const selectedSessionId = ref("");
const selectedSessionName = computed(() => {
	const s = sessions.value.find((x) => x.id === selectedSessionId.value);
	return s ? chatDisplayName(s) : "Select a chat";
});
const sessions = computed(() => chatSessions.sessions(selectedAgent.value));
const sessionsLoading = computed(
	() => chatSessions.loading[selectedAgent.value] === true,
);
const input = ref("");
const attachments = ref<ChatAttachment[]>([]);
// Each chat keeps its own unsent draft, so leaving a chat and coming back
// finds it as it was. Composers keep drafts rather than asking before leaving.
const draftKey = computed(() =>
	selectedAgent.value && selectedSessionId.value
		? chatDraftKey(selectedAgent.value, selectedSessionId.value)
		: "",
);
watch(
	draftKey,
	(key) => {
		const draft = getChatDraft(key);
		input.value = draft.text;
		attachments.value = draft.attachments;
	},
	// Swap drafts before anything else sees the new chat with the old text.
	{ flush: "sync" },
);
watch([input, attachments], ([text, atts]) => {
	if (draftKey.value) setChatDraft(draftKey.value, { text, attachments: atts });
});
const messages = ref<Message[]>([]);
// The chat whose messages last finished loading, as agent/session. Until the
// selected chat's first load finishes, the pane shows that it is loading
// instead of looking empty.
const loadedChatKey = ref("");
const messagesLoading = computed(
	() =>
		!!selectedAgent.value &&
		loadedChatKey.value !== `${selectedAgent.value}/${selectedSessionId.value}`,
);
watch(messagesLoading, (loading) => emit("loading", loading), {
	immediate: true,
});
// The selected session's running turn as the server reports it. A client
// streaming its own reply shows that stream instead.
const liveTurn = ref<ActiveTurn | null>(null);
watch(selectedSessionId, () => {
	liveTurn.value = null;
});
// Clearing this chat from the Chats list empties it here at once.
watch(
	() => chatSessions.lastCleared,
	({ key }) => {
		if (!key || key !== draftKey.value) return;
		loadMessagesSeq += 1;
		input.value = "";
		attachments.value = [];
		messages.value = [];
	},
);
const sessionProcessing = ref<Record<string, boolean>>({});
// Each send streams its own reply, and several can run at once.
const activeStreams = ref(0);
const isStreaming = computed(() => activeStreams.value > 0);
const hasInlineError = ref(false);
const expandedImages = ref<LightboxImage[]>([]);
const expandedImageIndex = ref<number | null>(null);
const messagesEl = ref<HTMLElement | null>(null);
const composerRef = ref<{ textarea: HTMLTextAreaElement | null } | null>(null);
const { showReactions, showReplyQuotes } = useChatSettings();

// ── Replies and reactions (#2639) ───────────────────────────────────────
const NO_REPLY = "NO_REPLY";

/** Messages kept out of the transcript: the prompt that delivered a
 * reaction to the agent, which shows as the reaction itself, and an agent
 * reply that chose not to answer. */
function isHiddenMessage(m: PersistedMessage): boolean {
	if (m.role === "user" && m.event === "reaction") return true;
	return m.role === "assistant" && m.content.trim() === NO_REPLY;
}

/** The message the next send replies to. */
const replyTarget = ref<Message | null>(null);
watch(selectedSessionId, () => {
	replyTarget.value = null;
	closeMenu();
	activeKey.value = "";
});

/** Who sent msg, as a reply names them. */
function senderLabel(msg: Pick<Message, "role" | "senderName">): string {
	if (msg.role === "assistant") return selectedAgent.value || "Agent";
	return msg.senderName || "You";
}

/** Whether msg can be quoted: any stored message, and the user's own
 * messages sent in this view, which have no id until the chat reloads. */
function canReply(msg: Message): boolean {
	return !!msg.id || (msg.role === "user" && !!msg.localKey && !msg.isError);
}

const replyPreview = computed(() =>
	replyTarget.value
		? {
				// "Replying to you" for the user's own messages (#2685).
				sender:
					replyTarget.value.role === "user" && !replyTarget.value.senderName
						? "you"
						: senderLabel(replyTarget.value),
				text: firstLine(replyTarget.value.text),
			}
		: null,
);

/** "You replied to <agent>", or whoever replied to whomever. */
function replyLabel(msg: Message): string {
	const reply = msg.replyTo;
	const who = senderLabel(msg);
	let whom = "you";
	if (reply?.role === "assistant") {
		whom = selectedAgent.value || "Agent";
	} else if (reply?.sender && reply.sender !== "user") {
		whom = reply.sender;
	} else if (who === "You") {
		whom = "yourself";
	}
	return `${who} replied to ${whom}`;
}

function startReply(msg: Message) {
	if (!canReply(msg)) return;
	dismissActions();
	replyTarget.value = msg;
	void nextTick(() => composerRef.value?.textarea?.focus());
}

// ── Message menu and actions (#2656) ────────────────────────────────────
/** The message whose menu is open, by its key, and what the menu opened
 * beside: the held message's row, or its "..." button. That row rises over
 * the menu's backdrop but lets presses through to it, so tapping the held
 * message or its "..." again closes the menu (#2686). */
const menuKey = ref("");
const menuAnchor = ref<HTMLElement | null>(null);
/** The message a mouse click selected, so its Reply and "..." show. */
const activeKey = ref("");

function openMenu(key: string, anchor: HTMLElement | null) {
	menuAnchor.value = anchor;
	menuKey.value = key;
}

function closeMenu() {
	menuKey.value = "";
	menuAnchor.value = null;
}

/** Closes the menu and the clicked message's actions, as a finished action
 * does. */
function dismissActions() {
	closeMenu();
	activeKey.value = "";
}

/** Clicking a message shows its actions; clicking it again hides them. */
function toggleActions(key: string) {
	activeKey.value = activeKey.value === key ? "" : key;
}

// A press outside the selected message, or Escape, hides its actions.
function onDocumentPointerdown(e: PointerEvent) {
	if (!activeKey.value || menuKey.value) return;
	const row =
		e.target instanceof Element
			? e.target.closest('[data-testid="chat-message-row"]')
			: null;
	if (!row || row.getAttribute("data-message-key") !== activeKey.value) {
		activeKey.value = "";
	}
}
function onDocumentKeydown(e: KeyboardEvent) {
	if (e.key === "Escape" && activeKey.value) activeKey.value = "";
}
watch(activeKey, (key) => {
	if (key) {
		document.addEventListener("pointerdown", onDocumentPointerdown, true);
		document.addEventListener("keydown", onDocumentKeydown);
	} else {
		document.removeEventListener("pointerdown", onDocumentPointerdown, true);
		document.removeEventListener("keydown", onDocumentKeydown);
	}
});
onUnmounted(() => {
	document.removeEventListener("pointerdown", onDocumentPointerdown, true);
	document.removeEventListener("keydown", onDocumentKeydown);
});

async function copyMessage(msg: Message) {
	dismissActions();
	try {
		await navigator.clipboard.writeText(msg.text);
	} catch (e) {
		console.error("Failed to copy message", e);
	}
}

function messageByKey(key: string): Message | undefined {
	return displayItems.value.find(
		(item): item is MessageItem =>
			item.type === "message" && messageKey(item.msg, item.key) === key,
	)?.msg;
}

const gestures = useMessageGestures({
	onSwipeReply(key) {
		const msg = messageByKey(key);
		if (msg) startReply(msg);
	},
	onLongPress(key, el) {
		activeKey.value = "";
		openMenu(key, el);
	},
	onClick: toggleActions,
});

function userReactions(msg: Message): string[] {
	return (msg.reactions ?? [])
		.filter((r) => r.by === "user")
		.map((r) => r.emoji);
}

function replaceMessage(id: string, change: Partial<Message>) {
	const index = messages.value.findIndex((m) => m.id === id);
	if (index !== -1) {
		messages.value.splice(index, 1, { ...messages.value[index], ...change });
	}
}

/** Whether msg shows a reactions pill on its bubble. */
function hasReactions(msg: Message): boolean {
	return showReactions.value && (msg.reactions?.length ?? 0) > 0;
}

/** Adds the user's emoji reaction to msg, or removes it when it is there. */
async function reactTo(msg: Message, emoji: string, remove?: boolean) {
	dismissActions();
	const id = msg.id;
	if (!id || !selectedAgent.value || !selectedSessionId.value) return;
	const removing = remove ?? hasUserReaction(msg.reactions, emoji);
	const before = msg.reactions;
	replaceMessage(id, {
		reactions: applyUserReaction(before, emoji, removing),
	});
	try {
		const raw = await callTool("message_react", {
			agent: selectedAgent.value,
			session_id: selectedSessionId.value,
			message_id: id,
			emoji,
			remove: removing || undefined,
		});
		const result = JSON.parse(raw) as { reactions?: MessageReaction[] };
		if (Array.isArray(result?.reactions)) {
			replaceMessage(id, { reactions: result.reactions });
		}
	} catch (e) {
		console.error("Failed to react to message", e);
		replaceMessage(id, { reactions: before });
	}
}

/** The message briefly highlighted after its quote was clicked. */
const highlightedId = ref("");
let highlightTimer: ReturnType<typeof setTimeout> | undefined;

function jumpToMessage(id: string) {
	const target = document.getElementById(`message-${id}`);
	if (!target || !messagesEl.value?.contains(target)) return;
	reveal(target);
	highlightedId.value = id;
	clearTimeout(highlightTimer);
	highlightTimer = setTimeout(() => {
		highlightedId.value = "";
	}, 1600);
}

let ws: WebSocket | null = null;
let wsReconnectTimer: ReturnType<typeof setTimeout> | undefined;
let unmounted = false;
let nextMessageKey = 0;
let loadMessagesSeq = 0;

/** The running turn's entries, minus tool calls already stored. */
const liveMessages = computed((): Message[] => {
	const items = liveTurn.value?.items;
	if (isStreaming.value || !items?.length) return [];
	const stored = new Set(
		messages.value.flatMap((m) =>
			m.role === "tool" && m.toolData?.id ? [m.toolData.id] : [],
		),
	);
	const out: Message[] = [];
	items.forEach((item, i) => {
		if (item.tool) {
			const id = item.tool.id;
			if (id && stored.has(id)) return;
			out.push({
				localKey: id ? `live-tool-${id}` : `live-${i}`,
				role: "tool",
				text: item.tool.name,
				toolData: item.tool,
				toolPending: !item.tool.done,
			});
		} else if (item.media_url) {
			out.push({
				localKey: `live-${i}`,
				role: "assistant",
				text: "",
				mediaURLs: [item.media_url],
			});
		} else if (item.text && item.text.trim() !== NO_REPLY) {
			out.push({ localKey: `live-${i}`, role: "assistant", text: item.text });
		}
	});
	return out;
});

const shownMessages = computed(() =>
	liveMessages.value.length
		? [...messages.value, ...liveMessages.value]
		: messages.value,
);

const {
	showMore,
	newCount,
	onScroll: onMessagesScroll,
	scrollToBottom,
	reveal,
} = useAutoFollow(messagesEl, { count: () => shownMessages.value.length });

/** A stored message's element id, the target of a #message-<id> link. */
function messageAnchor(msg: Message): string | undefined {
	return msg.id ? `message-${msg.id}` : undefined;
}

// A link to one message opens the chat at that message, once, instead of
// at the bottom.
let revealedHash = "";
async function revealDeepLink() {
	const hash = route.hash;
	if (!hash.startsWith("#message-") || hash === revealedHash) return;
	await nextTick();
	const target = document.getElementById(decodeURIComponent(hash.slice(1)));
	if (!target || !messagesEl.value?.contains(target)) return;
	revealedHash = hash;
	reveal(target);
}

const displayItems = computed((): DisplayItem[] => {
	const items: DisplayItem[] = [];
	const list = shownMessages.value;
	const userItems = new Map<string, MessageItem>();
	// An error with no recorded message belongs to the user message before
	// it, unless a reply came in between.
	let lastUserItem: MessageItem | undefined;
	let lastDateKey = "";
	for (let i = 0; i < list.length; i++) {
		const msg = list[i];
		if (msg.role === "assistant" && msg.isError) {
			const owner = msg.errorFor
				? userItems.get(msg.errorFor)
				: !lastUserItem?.error
					? lastUserItem
					: undefined;
			if (owner) {
				owner.error = msg;
				continue;
			}
		}
		// Insert date divider when the calendar day changes (skip tool messages)
		if (msg.timestamp && msg.role !== "tool") {
			const d = new Date(msg.timestamp);
			const dateKey = d.toDateString();
			if (dateKey !== lastDateKey) {
				lastDateKey = dateKey;
				items.push({
					type: "date-divider",
					key: `date-${i}`,
					label: formatDateLabel(d),
				});
			}
		}
		// A message is last-in-group when the next message has a different role
		const next = list[i + 1];
		const isLastInGroup =
			msg.role !== "tool" && (!next || next.role !== msg.role);
		const item: MessageItem = {
			type: "message",
			key: `msg-${i}`,
			msg,
			isLastInGroup,
		};
		items.push(item);
		if (msg.role === "user") {
			lastUserItem = item;
			const key = userMessageKey(msg);
			if (key) userItems.set(key, item);
		} else if (msg.role === "assistant") {
			lastUserItem = undefined;
		}
	}
	return items;
});

const display = useDisplayPrefs();

function toolEntry(msg: Message, fallback: string): ToolCallEntry {
	return {
		key: messageKey(msg, fallback),
		name: toolName(msg),
		args: msg.toolData?.args,
		result: msg.toolData?.result ?? (msg.toolData ? undefined : msg.text),
		error: msg.toolData?.error,
		pending: !!msg.toolPending,
		elapsed: toolElapsed(msg),
		anchor: messageAnchor(msg),
	};
}

function isToolItem(item: DisplayItem): item is MessageItem {
	return item.type === "message" && item.msg.role === "tool";
}

// What the transcript shows: tool calls grouped by tool (verbose), or each
// turn's tool calls behind one disclosure at its first call (compact), with
// the turn's other messages kept visible (#2720).
const renderItems = computed((): RenderItem[] => {
	const items = displayItems.value;
	if (display.prefs.value.toolCalls !== "compact")
		return toolRuns(items, (item) =>
			isToolItem(item) ? toolName(item.msg) : undefined,
		).map((run): RenderItem => {
			if (run.kind === "item") return run.item;
			const calls = run.items.map((item) =>
				toolEntry((item as MessageItem).msg, item.key),
			);
			return { type: "tools", key: `tools-${calls[0].key}`, calls };
		});
	const out: RenderItem[] = [];
	let turnStart: number | undefined;
	let turn: ToolTurnItem | undefined;
	for (const item of items) {
		if (item.type !== "message") {
			out.push(item);
			continue;
		}
		const msg = item.msg;
		if (msg.role === "user") {
			turn = undefined;
			turnStart = timeMs(msg.timestamp);
			out.push(item);
			continue;
		}
		const at = timeMs(msg.timestamp);
		if (msg.role !== "tool") {
			if (turn && at !== undefined) turn.finishedAt = at;
			out.push(item);
			continue;
		}
		const call = toolEntry(msg, item.key);
		if (!turn) {
			turn = {
				type: "tool-turn",
				key: `tools-${call.key}`,
				calls: [],
				running: false,
				startedAt: turnStart ?? msg.toolStartedAt ?? at,
			};
			out.push(turn);
		}
		turn.calls.push(call);
		const end = msg.toolFinishedAt ?? at;
		if (end !== undefined) turn.finishedAt = end;
	}
	// Only the last turn can still be running.
	if (turn && currentSessionProcessing.value) turn.running = true;
	return out;
});

function userMessageKey(msg: Message): string {
	return msg.localKey ?? msg.id ?? "";
}

function newMessageKey(): string {
	nextMessageKey += 1;
	return `local-${nextMessageKey}`;
}

function messageKey(msg: Message, fallback: string): string {
	return msg.id || msg.localKey || fallback;
}
const currentSessionProcessing = computed(() => {
	if (!selectedSessionId.value) return false;
	return sessionProcessing.value[selectedSessionId.value] === true;
});
// A running tool shows its elapsed time once it has taken this long.
const SLOW_TOOL_MS = 5000;
const activityNow = ref(Date.now());
let activityTimer: ReturnType<typeof setInterval> | undefined;

const hasRunningTool = computed(() =>
	shownMessages.value.some((msg) => msg.role === "tool" && msg.toolPending),
);

// The typing bubble shows while the turn thinks: not once reply text
// streams, and not while a tool runs, whose chip already shows that.
const showThinking = computed(() => {
	if (!currentSessionProcessing.value) return false;
	const list = shownMessages.value;
	const last = list[list.length - 1];
	if (last?.role === "assistant" && !last.isError) return false;
	// In compact mode the running turn's disclosure already says so.
	const lastItem = renderItems.value[renderItems.value.length - 1];
	if (lastItem?.type === "tool-turn" && lastItem.running) return false;
	return !hasRunningTool.value;
});

// Seconds a tool call has taken, counting up while it runs and kept once it
// finishes, shown only once it is slow.
function toolElapsed(msg: Message): number | undefined {
	if (!msg.toolStartedAt) return undefined;
	const end = msg.toolPending
		? activityNow.value
		: (msg.toolFinishedAt ?? msg.toolStartedAt);
	const ms = end - msg.toolStartedAt;
	return ms >= SLOW_TOOL_MS ? Math.floor(ms / 1000) : undefined;
}

watch(hasRunningTool, (running) => {
	clearInterval(activityTimer);
	activityTimer = undefined;
	if (!running) return;
	activityNow.value = Date.now();
	activityTimer = setInterval(() => {
		activityNow.value = Date.now();
	}, 1000);
});

const userMessageHistory = computed(() =>
	messages.value
		.filter(
			(message) => message.role === "user" && message.text.trim().length > 0,
		)
		.map((message) => message.text),
);

const onVisible = async () => {
	if (
		document.visibilityState === "visible" &&
		!isStreaming.value &&
		!hasInlineError.value
	) {
		await loadSessionMessages();
	}
};

let mounted: Promise<void> = Promise.resolve();
onMounted(async () => {
	let markMounted = () => {};
	mounted = new Promise((resolve) => {
		markMounted = resolve;
	});
	try {
		await mountChat();
	} finally {
		markMounted();
	}
});

async function mountChat() {
	if (props.agent) {
		// The pinned agent needs no lookup, so its chat loads alongside the
		// agent list instead of after it.
		selectedAgent.value = props.agent;
		if (props.session) selectedSessionId.value = props.session;
		await Promise.all([
			agentsStore.fetchAgents(),
			props.session ? loadSessionMessages() : loadSessions(),
		]);
	} else {
		await agentsStore.fetchAgents();
		await mountRouteChat();
	}
	document.addEventListener("visibilitychange", onVisible);
	connectSessionWS();
}

async function mountRouteChat() {
	const routeAgent =
		typeof route.params.agent === "string" ? route.params.agent : "";
	const routeSessionId =
		typeof route.params.sessionId === "string" ? route.params.sessionId : "";
	// The sidebar picks the agent: the route names it.
	const agentName =
		agentsStore.agents.find((a) => a.name === routeAgent)?.name ?? "";
	if (agentName) {
		selectedAgent.value = agentName;
		await loadSessions(routeSessionId);
		await loadSessionMessages();
		router.replace(chatPath(agentName, selectedSessionId.value));
	}
}

/** Sends text as if typed, once the chat has loaded its session. */
async function sendText(text: string) {
	await mounted;
	input.value = text;
	await send();
}

defineExpose({ sendText });

/** Keeps the address bar on the selected chat, unless embedded. */
function pushChatPath() {
	if (!props.agent)
		router.push(chatPath(selectedAgent.value, selectedSessionId.value));
}

onUnmounted(() => {
	unmounted = true;
	clearTimeout(sessionsRefreshTimer);
	clearTimeout(wsReconnectTimer);
	clearInterval(activityTimer);
	document.removeEventListener("visibilitychange", onVisible);
	if (ws) {
		ws.close();
		ws = null;
	}
});

// The preview steps through the clicked message's images.
function openExpandedImage(mediaURLs: string[], mediaURL: string) {
	const images = mediaURLs.filter(isImageMedia);
	expandedImages.value = images.map((src) => ({ src }));
	expandedImageIndex.value = images.indexOf(mediaURL);
}

function connectSessionWS(reconnect = false) {
	const protocol = location.protocol === "https:" ? "wss:" : "ws:";
	const tok = authStore.getToken();
	const qs = tok ? `?token=${encodeURIComponent(tok)}` : "";
	const socket = new WebSocket(`${protocol}//${location.host}/api/ws${qs}`);
	ws = socket;
	// Events missed while disconnected are caught up by reloading the chat.
	socket.onopen = () => {
		if (reconnect && !isStreaming.value && !hasInlineError.value)
			void loadSessionMessages();
	};
	socket.onclose = () => {
		if (unmounted || ws !== socket) return;
		ws = null;
		wsReconnectTimer = setTimeout(() => connectSessionWS(true), 2000);
	};
	// Events name agents by ID, which is the agent's name.
	const forSelectedAgent = (id?: string) =>
		!!selectedAgent.value &&
		(id === selectedAgent.value || id === `agent_${selectedAgent.value}`);
	socket.onmessage = async (e) => {
		try {
			const data = JSON.parse(e.data as string) as {
				type?: string;
				agent_id?: string;
				session_id?: string;
				is_processing?: boolean;
				turn?: ActiveTurn;
			};
			if (data.type === "session_turn" && data.turn) {
				if (!forSelectedAgent(data.agent_id)) return;
				await applyTurn(data.turn);
				return;
			}
			if (data.type === "session_processing" && data.session_id) {
				if (!forSelectedAgent(data.agent_id)) return;
				sessionProcessing.value = {
					...sessionProcessing.value,
					[data.session_id]: data.is_processing === true,
				};
				// Don't reload messages while streaming — send() manages its own
				// state and will reload on completion via refreshSessionProcessing.
				if (
					data.session_id === selectedSessionId.value &&
					data.is_processing === false &&
					!isStreaming.value &&
					!hasInlineError.value
				) {
					await loadSessionMessages();
				}
				return;
			}
			if (data.type === "session_removed" && data.session_id) {
				if (!forSelectedAgent(data.agent_id)) return;
				await leaveRemovedSession(data.session_id);
				return;
			}
			if (data.type !== "session_message") return;
			if (!forSelectedAgent(data.agent_id)) return;
			// New messages and titles change the Chats list.
			scheduleSessionsRefresh();
			if (!selectedSessionId.value) return;
			if (data.session_id !== selectedSessionId.value) return;
			// Skip WS-triggered reloads while streaming — ongoing chunks would be
			// lost if messages.value is replaced mid-stream.
			if (!isStreaming.value && !hasInlineError.value) {
				await loadSessionMessages();
			}
		} catch {
			// ignore malformed frames
		}
	};
}

/** Forgets a chat removed elsewhere, such as on System → Sessions, and
 * leaves it for Main Chat when it is the open one. */
async function leaveRemovedSession(sessionId: string) {
	chatSessions.forget(selectedAgent.value, sessionId);
	const { [sessionId]: _, ...rest } = sessionProcessing.value;
	sessionProcessing.value = rest;
	if (sessionId !== selectedSessionId.value) return;
	// A pinned chat is opened by name and comes back on its next message.
	if (props.session) {
		loadMessagesSeq += 1;
		messages.value = [];
		liveTurn.value = null;
		return;
	}
	hasInlineError.value = false;
	await loadSessions();
	if (!props.agent)
		router.replace(chatPath(selectedAgent.value, selectedSessionId.value));
}

async function loadSessions(preferredSessionId = "") {
	if (!selectedAgent.value) return;
	try {
		const listed = await chatSessions.load(selectedAgent.value);
		const nextProcessing: Record<string, boolean> = {};
		for (const sess of listed) {
			nextProcessing[sess.id] = sess.is_processing === true;
		}
		sessionProcessing.value = nextProcessing;
		// Prefer explicit session ID, then "main", then first.
		const preferred = preferredSessionId
			? listed.find((s) => s.id === preferredSessionId)
			: undefined;
		const main = listed.find(isMainChat);
		selectedSessionId.value = preferred?.id ?? main?.id ?? listed[0]?.id ?? "";
		await loadSessionMessages();
	} catch (e) {
		console.error("Failed to load sessions", e);
		// Don't wipe existing session state on transient errors.
		if (sessions.value.length === 0) {
			selectedSessionId.value = "";
			messages.value = [];
			sessionProcessing.value = {};
		}
	}
}

let sessionsRefreshTimer: ReturnType<typeof setTimeout> | undefined;
/** Reloads the Chats list once a burst of session events settles. */
function scheduleSessionsRefresh() {
	clearTimeout(sessionsRefreshTimer);
	sessionsRefreshTimer = setTimeout(() => {
		void refreshSessionProcessing();
	}, 300);
}

/** Switches to the agent the sidebar navigated to, keeping its session in the URL. */
async function selectAgent(name: string, sessionId = "") {
	if (selectedAgent.value === name) return;
	loadMessagesSeq += 1;
	selectedAgent.value = name;
	selectedSessionId.value = "";
	messages.value = [];
	scrollToBottom({ smooth: false });
	await loadSessions(sessionId);
	await loadSessionMessages();
	router.replace(chatPath(name, selectedSessionId.value));
}

// The sidebar's Chat links reuse this view, so follow the route's agent.
watch(
	() => route.params.agent,
	async (param) => {
		if (props.agent || typeof param !== "string") return;
		await mounted;
		const name = agentsStore.agents.find((a) => a.name === param)?.name;
		if (name) {
			const sessionId =
				typeof route.params.sessionId === "string"
					? route.params.sessionId
					: "";
			await selectAgent(name, sessionId);
		}
	},
);

async function selectSession(id: string, push = true) {
	if (selectedSessionId.value === id) return;
	loadMessagesSeq += 1;
	selectedSessionId.value = id;
	messages.value = [];
	scrollToBottom({ smooth: false });
	if (push) pushChatPath();
	await loadSessionMessages();
}

// The sidebar's Chats list links to each chat; a bare chat path is Main Chat.
watch(
	() => route.params.sessionId,
	async (param) => {
		if (props.agent || typeof route.params.agent !== "string") return;
		await mounted;
		if (route.params.agent !== selectedAgent.value) return;
		const id =
			typeof param === "string" && param
				? param
				: (sessions.value.find(isMainChat)?.id ?? "");
		if (!id || id === selectedSessionId.value) return;
		if (!sessions.value.some((s) => s.id === id)) {
			await loadSessions(id);
			return;
		}
		await selectSession(id, false);
	},
);

async function createSession() {
	if (!selectedAgent.value) return;
	try {
		const sess = await chatSessions.create(selectedAgent.value);
		selectedSessionId.value = sess.id;
		pushChatPath();
		loadMessagesSeq += 1;
		messages.value = [];
		// A new chat has nothing to load.
		loadedChatKey.value = `${selectedAgent.value}/${sess.id}`;
		scrollToBottom({ smooth: false });
	} catch (e) {
		console.error("Failed to create session", e);
	}
}

async function loadSessionMessages(force = false) {
	if (isStreaming.value && !force) return;
	if (!selectedSessionId.value) {
		loadMessagesSeq += 1;
		messages.value = [];
		loadedChatKey.value = `${selectedAgent.value}/`;
		return;
	}
	loadMessagesSeq += 1;
	const requestSeq = loadMessagesSeq;
	const requestSessionId = selectedSessionId.value;
	const requestAgent = selectedAgent.value;
	try {
		const [raw, turn] = await Promise.all([
			callTool(
				"session_messages",
				props.session
					? {
							session_id: requestSessionId,
							agent: requestAgent,
							order: "desc",
							limit: PINNED_HISTORY_LIMIT,
						}
					: { session_id: requestSessionId, agent: requestAgent },
			),
			fetchTurn(requestAgent, requestSessionId),
		]);
		if (
			requestSeq !== loadMessagesSeq ||
			requestSessionId !== selectedSessionId.value ||
			requestAgent !== selectedAgent.value ||
			(isStreaming.value && !force)
		) {
			return;
		}
		setTurn(requestSessionId, turn);
		const persisted = (JSON.parse(raw) as PersistedMessage[]) ?? [];
		// A pinned session's latest page arrives newest first.
		if (props.session) persisted.reverse();
		messages.value = dedupeToolMessages(
			persisted
				.filter((m) => !isHiddenMessage(m))
				.filter(
					(
						m,
					): m is PersistedMessage & { role: "user" | "assistant" | "tool" } =>
						m.role === "user" || m.role === "assistant" || m.role === "tool",
				)
				.map((m) => {
					if (m.role === "tool") {
						return {
							...parseToolMessage(
								`[tool] ${m.content}`,
								m.timestamp,
								m.model,
								m.id,
							),
						};
					}
					if (m.role === "assistant" && m.content.startsWith("[tool] ")) {
						return parseToolMessage(m.content, m.timestamp, m.model, m.id);
					}
					return {
						id: m.id,
						role: m.role,
						text: m.content,
						// Channel files saved on the server arrive as file:// URLs,
						// which the browser can't open; the message text names them.
						// Voice messages play through the server's media endpoint.
						mediaURLs: m.media_urls
							?.map((u) => savedAudioURL(u, authStore.getToken()))
							.filter((u) => !u.startsWith("file:")),
						timestamp: m.timestamp,
						model: m.model,
						workflows: m.workflows,
						senderName: m.sender?.name,
						replyTo: m.reply_to,
						reactions: m.reactions,
						isError: m.role === "assistant" && isErrorMessage(m.content),
					};
				}),
		);
		loadedChatKey.value = `${requestAgent}/${requestSessionId}`;
		await revealDeepLink();
	} catch (e) {
		console.error("Failed to load session messages", e);
		// Existing messages stay on transient errors, and a failed first load
		// stops showing that it is loading.
		if (requestSeq === loadMessagesSeq)
			loadedChatKey.value = `${requestAgent}/${requestSessionId}`;
	}
}

/** Reads the session's running turn, or null when the server has none. */
async function fetchTurn(
	agent: string,
	sessionId: string,
): Promise<ActiveTurn | null> {
	try {
		const raw = await callTool("session_turn", {
			agent,
			session_id: sessionId,
		});
		const turn = JSON.parse(raw) as ActiveTurn | null;
		return turn && typeof turn === "object" && !Array.isArray(turn)
			? turn
			: null;
	} catch {
		return null;
	}
}

/** Records a session's running turn: its busy flag, and for the selected
 * chat the tool calls and partial text it has streamed so far. */
function setTurn(sessionId: string, turn: ActiveTurn | null) {
	const processing = turn?.processing === true;
	if (turn || sessionProcessing.value[sessionId] !== processing) {
		sessionProcessing.value = {
			...sessionProcessing.value,
			[sessionId]: processing,
		};
	}
	if (sessionId === selectedSessionId.value) {
		liveTurn.value = processing ? turn : null;
	}
}

/** Applies a turn update pushed by the server. A finished turn's reply is
 * loaded before its live entries go, so the reply never blinks out. */
async function applyTurn(turn: ActiveTurn) {
	const sessionId = turn.session_id ?? "";
	if (!sessionId) return;
	if (
		!turn.processing &&
		sessionId === selectedSessionId.value &&
		liveTurn.value &&
		!isStreaming.value &&
		!hasInlineError.value
	) {
		await loadSessionMessages();
		return;
	}
	setTurn(sessionId, turn);
}

// send never waits for a running reply: each message is added and delivered
// at once, and its reply streams alongside any others still running.
async function send() {
	const text = input.value.trim();
	const mediaURLs = attachments.value.map((a) => a.dataURL);
	if (!text && mediaURLs.length === 0) return;
	if (!selectedAgent.value || !selectedSessionId.value) return;

	input.value = "";
	attachments.value = [];
	const target = replyTarget.value;
	replyTarget.value = null;
	const targetId = target ? await replyTargetId(target) : "";
	const replyTo: MessageReply | undefined =
		target && targetId
			? {
					id: targetId,
					role: target.role,
					sender: target.role === "assistant" ? "assistant" : target.senderName,
					content: target.text,
				}
			: undefined;
	const userKey = newMessageKey();
	messages.value.push({
		localKey: userKey,
		role: "user",
		text,
		mediaURLs: mediaURLs.length ? mediaURLs : undefined,
		replyTo,
		timestamp: new Date().toISOString(),
	});
	await runTurn(userKey, text, mediaURLs, false, replyTo?.id);
}

/** The id of the message a reply quotes. The user's own message sent in
 * this view has none until the chat reloads, so its stored copy is found
 * in the session: the latest user message with the same text. */
async function replyTargetId(target: Message): Promise<string> {
	if (target.id) return target.id;
	if (target.role !== "user") return "";
	try {
		const raw = await callTool("session_messages", {
			session_id: selectedSessionId.value,
			agent: selectedAgent.value,
		});
		const persisted = (JSON.parse(raw) as PersistedMessage[]) ?? [];
		const match = persisted.findLast(
			(m) => m.role === "user" && !m.event && m.content === target.text,
		);
		return match?.id ?? "";
	} catch {
		return "";
	}
}

// retryMessage runs a failed message's turn again. Its error leaves the
// bubble while the turn runs, and a new failure attaches there again.
async function retryMessage(msg: Message, error: Message) {
	if (!selectedAgent.value || !selectedSessionId.value) return;
	messages.value = messages.value.filter((m) => m !== error);
	let userKey = userMessageKey(msg);
	if (!userKey) {
		userKey = newMessageKey();
		const index = messages.value.indexOf(msg);
		if (index !== -1) {
			messages.value.splice(index, 1, { ...msg, localKey: userKey });
		}
	}
	await runTurn(userKey, msg.text, msg.mediaURLs ?? [], true);
}

// runTurn streams the reply to the user message keyed userKey. A retry
// re-runs that message on the server instead of storing it again.
async function runTurn(
	userKey: string,
	text: string,
	mediaURLs: string[],
	retry: boolean,
	replyTo?: string,
) {
	const now = new Date().toISOString();
	const agentModel = agentsStore.agents.find(
		(a) => a.name === selectedAgent.value,
	)?.model;
	const turnSessionId = selectedSessionId.value;
	sessionProcessing.value = {
		...sessionProcessing.value,
		[turnSessionId]: true,
	};
	// Count the stream before yielding so no reload replaces the new message.
	loadMessagesSeq += 1;
	activeStreams.value += 1;
	let streamError = false;
	hasInlineError.value = false;
	scrollToBottom();
	try {
		// Other sends can add messages while this reply streams, so the
		// reply's bubble is found by key rather than by position.
		let assistantKey = "";
		let pendingText = "";
		const appendAssistantText = (chunk: string) => {
			if (!chunk) return;
			let assistantIndex = assistantKey
				? messages.value.findIndex((m) => m.localKey === assistantKey)
				: -1;
			if (assistantIndex === -1) {
				assistantKey = newMessageKey();
				messages.value.push({
					localKey: assistantKey,
					role: "assistant",
					text: "",
					timestamp: now,
					model: agentModel,
				});
				assistantIndex = messages.value.length - 1;
			}
			const current = messages.value[assistantIndex];
			messages.value.splice(assistantIndex, 1, {
				...current,
				text: current.text + chunk,
			});
		};
		// Tool events are keyed by tool-use ID: a call and its result share
		// one block, and an event delivered again for a call already shown
		// updates that block instead of adding another (#740).
		const upsertToolMessage = (msg: Message, pending: boolean) => {
			const data = msg.toolData;
			const index = data?.id
				? messages.value.findLastIndex(
						(m) => m.role === "tool" && m.toolData?.id === data.id,
					)
				: -1;
			if (index !== -1 && data) {
				const current = messages.value[index];
				// A finished call stays finished if its start arrives again.
				const stillPending = !!current.toolPending && !data.done;
				messages.value.splice(index, 1, {
					...current,
					toolData: { ...current.toolData, ...data },
					toolPending: stillPending,
					toolFinishedAt:
						current.toolPending && !stillPending
							? Date.now()
							: current.toolFinishedAt,
				});
				return;
			}
			messages.value.push({
				...msg,
				toolPending: pending,
				toolStartedAt: pending ? Date.now() : undefined,
				localKey: newMessageKey(),
			});
			assistantKey = "";
		};
		const appendToolMessage = (payload: string) => {
			upsertToolMessage(
				parseToolMessage(`[tool] ${payload}`, now, agentModel),
				false,
			);
		};
		const appendToolChunk = (chunk: string) => {
			const msg = parseToolChunk(chunk, now);
			upsertToolMessage(msg, !!msg.toolData && !msg.toolData.done);
		};
		const flushPendingChunks = () => {
			while (pendingText) {
				const toolIndex = pendingText.indexOf("[tool] ");
				if (toolIndex === -1) {
					appendAssistantText(pendingText);
					pendingText = "";
					return;
				}
				if (toolIndex > 0) {
					appendAssistantText(pendingText.slice(0, toolIndex));
					pendingText = pendingText.slice(toolIndex);
				}
				const parsed = extractCompleteToolPayload(pendingText);
				if (!parsed) return;
				appendToolMessage(parsed.payload);
				pendingText = parsed.rest;
			}
		};
		await streamAgent(
			{
				agentName: selectedAgent.value,
				message: text,
				// A pinned session is opened by name, which creates it on first use.
				sessionID: props.session ? "" : selectedSessionId.value,
				mediaURLs,
				project: props.project,
				session: props.session,
				retry,
				replyTo,
			},
			(chunk, type) => {
				if (type === "media" && chunk) {
					messages.value.push({
						localKey: newMessageKey(),
						role: "assistant",
						text: "",
						mediaURLs: [chunk],
						timestamp: now,
						model: agentModel,
					});
				} else if (type === "tool" && chunk) {
					appendToolChunk(chunk);
				} else if (chunk) {
					pendingText += chunk;
					flushPendingChunks();
				}
			},
		);
		flushPendingChunks();
	} catch (e) {
		const msg = e instanceof Error ? e.message : String(e);
		const normalized = msg.toLowerCase();
		const stopped =
			normalized.includes("stopped") ||
			normalized.includes("canceled") ||
			normalized.includes("cancelled");
		if (!stopped) {
			streamError = true;
			hasInlineError.value = true;
			messages.value.push({
				localKey: newMessageKey(),
				role: "assistant",
				text: `Error: ${msg}`,
				isError: true,
				errorFor: userKey,
				timestamp: now,
				model: agentModel,
			});
		}
	} finally {
		activeStreams.value -= 1;
		// This client streamed the turn itself, so the server's copy of it
		// is stale and must not show once the stream is gone.
		if (activeStreams.value === 0) liveTurn.value = null;
		emit("turnEnd");
	}
	// The last reply to finish reloads the canonical messages; reloading
	// earlier would drop replies still streaming. Skip if we showed an inline
	// error so the error bubble stays visible.
	if (activeStreams.value > 0) return;
	// A failed send must not leave the chat looking busy, even when the
	// server never lists it again, such as a chat removed elsewhere.
	if (streamError) {
		sessionProcessing.value = {
			...sessionProcessing.value,
			[turnSessionId]: false,
		};
	}
	if (!streamError && !hasInlineError.value) {
		await loadSessionMessages(true);
	}
	await refreshSessionProcessing();
}

async function stopSession() {
	if (!selectedSessionId.value) return;
	const sessionID = selectedSessionId.value;
	try {
		await callTool("session_stop", {
			agent: selectedAgent.value,
			session_id: sessionID,
		});
		sessionProcessing.value = {
			...sessionProcessing.value,
			[sessionID]: false,
		};
		await loadSessionMessages();
	} catch (e) {
		console.error("Failed to stop session", e);
	} finally {
		await refreshSessionProcessing();
	}
}

async function refreshSessionProcessing() {
	if (!selectedAgent.value) return;
	try {
		const listed = await chatSessions.load(selectedAgent.value);
		const next = { ...sessionProcessing.value };
		for (const sess of listed) {
			next[sess.id] = sess.is_processing === true;
		}
		sessionProcessing.value = next;
	} catch {
		// Keep existing processing state on transient errors.
	}
}
</script>
