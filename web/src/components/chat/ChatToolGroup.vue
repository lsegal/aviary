<template>
	<div v-if="calls.length === 1" :id="calls[0].anchor" data-testid="chat-tool-call"
		:data-pending="calls[0].pending ? 'true' : undefined" class="text-left">
		<ChatToolCall v-bind="callProps(calls[0])" />
	</div>
	<details v-else data-testid="chat-tool-group" :data-state="status.state" class="max-w-full text-left"
		@toggle="open = ($event.target as HTMLDetailsElement).open">
		<summary data-testid="chat-tool-group-summary"
			class="inline-flex max-w-full cursor-pointer list-none items-center gap-1.5 rounded-full border px-2.5 py-1 text-xs hover:border-gray-300 hover:bg-gray-100 dark:hover:border-gray-600 dark:hover:bg-gray-800"
			:class="status.state === 'failed'
				? 'border-red-200 bg-red-50 text-red-600 dark:border-red-900 dark:bg-red-950/40 dark:text-red-400'
				: 'border-gray-200 bg-gray-50 text-gray-500 dark:border-gray-700 dark:bg-gray-900 dark:text-gray-400'">
			<ToolStateIcon :state="status.state" :aviary="aviary" />
			<PuzzlePieceIcon v-if="aviary" aria-hidden="true"
				class="h-3 w-3 shrink-0 text-violet-600 dark:text-violet-400" />
			<span data-testid="chat-tool-group-name" class="min-w-0 [overflow-wrap:anywhere]"
				:title="aviary ? name : undefined">{{ displayName }}</span>
			<span data-testid="chat-tool-group-count" class="tabular-nums">×{{ status.total }}</span>
			<span v-if="detail" data-testid="chat-tool-group-detail">· {{ detail }}</span>
			<span class="sr-only">({{ status.state }})</span>
			<ToolChevron :open="open" />
		</summary>
		<ol data-testid="chat-tool-group-calls"
			class="mt-1.5 space-y-1 border-l-2 border-gray-200 pl-3 dark:border-gray-700">
			<li v-for="call in calls" :key="call.key" :id="call.anchor" data-testid="chat-tool-call"
				:data-pending="call.pending ? 'true' : undefined">
				<ChatToolCall v-bind="callProps(call)" />
			</li>
		</ol>
	</details>
</template>

<script setup lang="ts">
// Consecutive calls to the same tool, shown as one pill with a count and an
// aggregate status (#2720): any call running shows the spinner, otherwise any
// failed shows the error styling and how many failed. Expanding it lists
// every call's own pill. A lone call shows as its own pill.
import PuzzlePieceIcon from "@heroicons/vue/16/solid/PuzzlePieceIcon";
import { computed, ref } from "vue";
import { isAviaryTool, toolDisplayName } from "../../lib/aviaryTools";
import {
	type ToolCallEntry,
	toolCallsStatus,
} from "../../lib/toolCallGroups";
import ChatToolCall from "./ChatToolCall.vue";
import ToolChevron from "./ToolChevron.vue";
import ToolStateIcon from "./ToolStateIcon.vue";

const props = defineProps<{ calls: ToolCallEntry[] }>();

const open = ref(false);
const name = computed(() => props.calls[0]?.name ?? "");
const aviary = computed(() => isAviaryTool(name.value));
const displayName = computed(() => toolDisplayName(name.value));
const status = computed(() => toolCallsStatus(props.calls));
const detail = computed(() => {
	if (status.value.state === "running") return "running";
	if (status.value.state === "failed") return `${status.value.failed} failed`;
	return "";
});

function callProps(call: ToolCallEntry) {
	return {
		name: call.name,
		args: call.args,
		result: call.result,
		error: call.error,
		images: call.images,
		pending: call.pending,
		elapsed: call.elapsed,
	};
}
</script>
