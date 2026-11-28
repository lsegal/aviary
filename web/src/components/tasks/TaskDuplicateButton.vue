<template>
	<button type="button" data-testid="task-settings-duplicate" :class="HEADER_COLLAPSE_CLS" :disabled="disabled || busy"
		aria-label="Duplicate" title="Duplicate this task" @click="start">
		<DocumentDuplicateIcon aria-hidden="true" :class="HEADER_COLLAPSE_ICON_CLS" />
		<span :class="HEADER_COLLAPSE_LABEL_CLS">Duplicate</span>
	</button>
	<AlertDialogRoot :open="asking" @update:open="(v) => { if (!v) asking = false }">
		<AlertDialogPortal>
			<AlertDialogOverlay class="fixed inset-0 z-50 bg-black/50" />
			<AlertDialogContent data-testid="task-duplicate-version-dialog"
				class="fixed left-1/2 top-1/2 z-50 max-h-[calc(100dvh-1.5rem)] w-[calc(100%-1.5rem)] max-w-md -translate-x-1/2 -translate-y-1/2 overflow-y-auto rounded-xl bg-white p-6 shadow-2xl dark:bg-gray-900">
				<AlertDialogTitle class="break-words text-base font-bold text-gray-900 dark:text-white">
					Duplicate which version?
				</AlertDialogTitle>
				<AlertDialogDescription as="div" class="mt-2 space-y-2 text-sm text-gray-600 dark:text-gray-400">
					<p>
						<b class="font-mono font-medium text-gray-900 dark:text-white">{{ name }}</b> has unsaved changes.
						Copy it as last saved, or with your edits? Your edits stay on this page either way.
					</p>
				</AlertDialogDescription>
				<p v-if="error" role="alert" data-testid="task-duplicate-version-error"
					class="mt-3 text-sm text-red-600 dark:text-red-400">{{ error }}</p>
				<div class="mt-6 flex flex-wrap justify-end gap-3">
					<AlertDialogCancel data-testid="task-duplicate-version-cancel" :class="SECONDARY_CLS">Cancel</AlertDialogCancel>
					<button type="button" data-testid="task-duplicate-saved" :disabled="busy" :class="SECONDARY_CLS"
						@click="choose(saved)">Saved version</button>
					<button type="button" data-testid="task-duplicate-edited" :disabled="busy"
						class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-semibold text-white hover:bg-blue-500 disabled:opacity-50"
						@click="choose(edited)">With my edits</button>
				</div>
			</AlertDialogContent>
		</AlertDialogPortal>
	</AlertDialogRoot>
</template>

<script setup lang="ts">
// The task settings page's Duplicate (#1692): the same copy the Scheduled
// Tasks list's Duplicate makes (#1465), opened from the task being edited.
// With unsaved edits on the page it first asks which version to copy, so
// the edits are never silently dropped. A workflow, whose message trigger
// the create form cannot edit, is copied straight away and opened.
import DocumentDuplicateIcon from "@heroicons/vue/24/outline/DocumentDuplicateIcon";
import {
	AlertDialogCancel,
	AlertDialogContent,
	AlertDialogDescription,
	AlertDialogOverlay,
	AlertDialogPortal,
	AlertDialogRoot,
	AlertDialogTitle,
} from "radix-vue";
import { ref } from "vue";
import { useRouter } from "vue-router";
import { useAgentItemDialogs } from "../../composables/useAgentItemDialogs";
import {
	HEADER_COLLAPSE_CLS,
	HEADER_COLLAPSE_ICON_CLS,
	HEADER_COLLAPSE_LABEL_CLS,
} from "../../lib/headerActions";
import { nextTaskName, taskCopy } from "../../lib/taskDuplicate";
import {
	type AgentTask,
	agentTaskPath,
	isWorkflow,
	useSettingsStore,
} from "../../stores/settings";

const props = defineProps<{
	agent: string;
	/** The task's saved name, the one its copy is named after. */
	name: string;
	/** The task as last saved, or undefined when it never was. */
	saved?: AgentTask;
	/** The task with the page's unsaved edits. */
	edited: AgentTask;
	disabled?: boolean;
}>();

const SECONDARY_CLS =
	"rounded-lg border border-gray-200 px-4 py-2 text-sm text-gray-600 hover:bg-gray-50 disabled:opacity-50 dark:border-gray-700 dark:text-gray-400 dark:hover:bg-gray-800";

const settings = useSettingsStore();
const router = useRouter();
const { open: openItemDialog } = useAgentItemDialogs();
const asking = ref(false);
const busy = ref(false);
const error = ref("");

function start() {
	error.value = "";
	const saved = props.saved;
	if (saved && JSON.stringify(saved) !== JSON.stringify(props.edited))
		asking.value = true;
	else void duplicate(saved ?? props.edited);
}

async function choose(task: AgentTask | undefined) {
	await duplicate(task ?? props.edited);
	if (!error.value) asking.value = false;
}

async function duplicate(task: AgentTask) {
	if (!isWorkflow(task)) {
		// The create form opens prefilled and opens the copy once saved.
		openItemDialog({
			kind: "task",
			agent: props.agent,
			mode: "create",
			duplicate: props.name,
			...(task === props.saved ? {} : { source: task }),
		});
		return;
	}
	busy.value = true;
	try {
		const taken = (
			settings.config?.agents.find((a) => a.name === props.agent)?.tasks ?? []
		).map((t) => t.name);
		const name = nextTaskName(props.name, taken);
		await settings.saveAgentTasks(props.agent, (tasks) => [
			...tasks,
			taskCopy(task, name),
		]);
		await router.push(agentTaskPath(props.agent, name));
	} catch (e) {
		error.value = e instanceof Error ? e.message : String(e);
	} finally {
		busy.value = false;
	}
}
</script>
