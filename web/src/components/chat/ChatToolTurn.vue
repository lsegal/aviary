<template>
	<details data-testid="chat-tool-turn" :data-state="state" class="max-w-full text-left"
		@toggle="open = ($event.target as HTMLDetailsElement).open">
		<summary data-testid="chat-tool-turn-summary" :aria-live="running ? 'polite' : undefined"
			class="inline-flex max-w-full cursor-pointer list-none items-center gap-1.5 rounded-full px-2.5 py-1 text-xs hover:bg-gray-100 dark:hover:bg-gray-800"
			:class="status.failed
				? 'border border-red-200 bg-red-50 text-red-600 dark:border-red-900 dark:bg-red-950/40 dark:text-red-400'
				: 'text-gray-500 dark:text-gray-400'">
			<ToolStateIcon :state="state" />
			<template v-if="running">
				<span class="relative inline-grid min-w-0">
					<Transition enter-active-class="transition-opacity duration-300 motion-reduce:transition-none"
						leave-active-class="absolute transition-opacity duration-300 motion-reduce:transition-none"
						enter-from-class="opacity-0" leave-to-class="opacity-0">
						<span :key="label" data-testid="chat-tool-turn-label"
							class="animate-pulse motion-reduce:animate-none">{{ label }}</span>
					</Transition>
				</span>
				<span v-if="clock" data-testid="chat-tool-turn-timer" class="tabular-nums">· {{ clock }}</span>
			</template>
			<span v-else data-testid="chat-tool-turn-label">{{ summary }}</span>
			<span v-if="status.failed" data-testid="chat-tool-turn-failed">· {{ status.failed }} failed</span>
			<span class="sr-only">({{ state }})</span>
			<ToolChevron :open="open" />
		</summary>
		<div data-testid="chat-tool-turn-calls" class="mt-1.5 space-y-1 border-l-2 border-gray-200 pl-3 dark:border-gray-700">
			<ChatToolGroup v-for="group in groups" :key="group[0].key" :calls="group" />
		</div>
	</details>
</template>

<script setup lang="ts">
// The compact tool-call display (#2720): all of a turn's tool calls behind
// one disclosure. While the turn runs it names what the turn is doing, from
// the running tool, with a live timer; once it finishes it reads "Thought
// for 42s · 12 tool calls". A failed call marks it with the error styling,
// so failures never hide. Expanding it lists the calls, grouped by tool.
import { computed, onUnmounted, ref, watch } from "vue";
import {
	formatClock,
	formatDuration,
	groupToolCalls,
	type ToolCallEntry,
	type ToolCallState,
	toolActivityLabel,
	toolCallsStatus,
} from "../../lib/toolCallGroups";
import ChatToolGroup from "./ChatToolGroup.vue";
import ToolChevron from "./ToolChevron.vue";
import ToolStateIcon from "./ToolStateIcon.vue";

const props = defineProps<{
	calls: ToolCallEntry[];
	/** Whether the turn is still running. */
	running: boolean;
	/** When the turn started, in epoch ms. */
	startedAt?: number;
	/** When the turn finished, in epoch ms. */
	finishedAt?: number;
}>();

const open = ref(false);
const now = ref(Date.now());
let timer: ReturnType<typeof setInterval> | undefined;

watch(
	() => props.running,
	(running) => {
		clearInterval(timer);
		timer = undefined;
		if (!running) return;
		now.value = Date.now();
		timer = setInterval(() => {
			now.value = Date.now();
		}, 1000);
	},
	{ immediate: true },
);
onUnmounted(() => clearInterval(timer));

const status = computed(() => toolCallsStatus(props.calls));
const groups = computed(() => groupToolCalls(props.calls));

const state = computed((): ToolCallState => {
	if (props.running) return "running";
	return status.value.failed ? "failed" : "succeeded";
});

const label = computed(() => {
	const runningCall = [...props.calls].reverse().find((c) => c.pending);
	return runningCall ? toolActivityLabel(runningCall.name) : "Thinking…";
});

const clock = computed(() =>
	props.startedAt === undefined
		? ""
		: formatClock((now.value - props.startedAt) / 1000),
);

const summary = computed(() => {
	const n = props.calls.length;
	const count = `${n} tool call${n === 1 ? "" : "s"}`;
	const { startedAt, finishedAt } = props;
	if (
		startedAt === undefined ||
		finishedAt === undefined ||
		finishedAt < startedAt
	)
		return count;
	return `Thought for ${formatDuration((finishedAt - startedAt) / 1000)} · ${count}`;
});
</script>
