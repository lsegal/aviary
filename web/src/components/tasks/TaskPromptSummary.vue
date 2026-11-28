<template>
	<!-- What the task does (#1691): its prompt's summary, wrapping under the
		title on narrow screens, and the full prompt read-only behind an
		expander that starts collapsed. A script task shows its leading
		comment, or nothing; its Lua source stays in the editor. -->
	<section v-if="summary.text || hasPrompt" data-testid="task-summary" aria-label="What it does"
		class="space-y-2 rounded-xl border border-gray-200 bg-white px-4 py-3 dark:border-gray-800 dark:bg-gray-900">
		<p v-if="summary.text" data-testid="task-summary-text" :data-generated="summary.generated ? 'true' : 'false'"
			class="whitespace-normal break-words text-sm text-gray-800 dark:text-gray-100">{{ summary.text }}</p>
		<details v-if="hasPrompt" data-testid="task-full-prompt" class="group text-sm" :open="open" @toggle="open = ($event.target as HTMLDetailsElement).open">
			<summary data-testid="task-full-prompt-toggle"
				class="inline-flex cursor-pointer select-none items-center gap-1 text-xs font-medium text-blue-600 hover:underline dark:text-blue-400">
				<ChevronRightIcon aria-hidden="true" class="h-3.5 w-3.5 transition-transform group-open:rotate-90" />
				{{ open ? "Hide full prompt" : "Show full prompt" }}
			</summary>
			<div class="mt-2 rounded-lg border border-gray-200 dark:border-gray-800">
				<div class="flex items-center justify-end gap-2 border-b border-gray-100 px-2 py-1 dark:border-gray-800">
					<button type="button" data-testid="task-full-prompt-copy"
						class="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-800"
						@click="copy">
						<ClipboardDocumentIcon aria-hidden="true" class="h-3.5 w-3.5" /> {{ copied ? "Copied" : "Copy" }}
					</button>
					<router-link :to="editTo" data-testid="task-full-prompt-edit"
						class="inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-xs text-gray-600 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-800">
						<PencilSquareIcon aria-hidden="true" class="h-3.5 w-3.5" /> Edit
					</router-link>
				</div>
				<div data-testid="task-full-prompt-body"
					class="prose prose-sm max-h-96 max-w-none overflow-auto px-3 py-2 prose-pre:whitespace-pre-wrap dark:prose-invert"
					v-html="html" />
			</div>
		</details>
	</section>
</template>

<script setup lang="ts">
import ChevronRightIcon from "@heroicons/vue/24/outline/ChevronRightIcon";
import ClipboardDocumentIcon from "@heroicons/vue/24/outline/ClipboardDocumentIcon";
import PencilSquareIcon from "@heroicons/vue/24/outline/PencilSquareIcon";
import { computed, ref, watch } from "vue";
import type { RouteLocationRaw } from "vue-router";
import { renderMarkdown } from "../../lib/markdown";
import { type SummarizedTask, taskSummary } from "../../lib/taskSummary";

const props = defineProps<{
	task: SummarizedTask & { name: string };
	/** The task's editor, which the Edit link opens. */
	editTo: RouteLocationRaw;
}>();

const summary = computed(() => taskSummary(props.task));
const prompt = computed(() => props.task.prompt?.trim() ?? "");
const hasPrompt = computed(
	() => props.task.type !== "script" && prompt.value !== "",
);
const html = computed(() => renderMarkdown(prompt.value));

const open = ref(false);
const copied = ref(false);
let copiedTimer: ReturnType<typeof setTimeout> | undefined;
watch(
	() => props.task.name,
	() => {
		open.value = false;
		copied.value = false;
	},
);
async function copy() {
	try {
		await navigator.clipboard.writeText(prompt.value);
		copied.value = true;
		clearTimeout(copiedTimer);
		copiedTimer = setTimeout(() => {
			copied.value = false;
		}, 1500);
	} catch (e) {
		console.error("copy prompt", e);
	}
}
</script>
