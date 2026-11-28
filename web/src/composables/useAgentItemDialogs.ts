import { ref } from "vue";
import type { AgentTask } from "../stores/settings";

/** The agent items the sidebar adds, edits and deletes through dialogs. */
export type AgentItemKind = "task" | "file";

export interface AgentItemDialog {
	kind: AgentItemKind;
	agent: string;
	mode: "create" | "edit" | "delete";
	/** The task or file being edited or deleted. */
	name?: string;
	/**
	 * Opens a new task with Target = Project on this watched project, run by
	 * agent. A project board's Schedule button opens the dialog with it set.
	 */
	project?: string;
	/**
	 * Opens the create form prefilled from this task of agent's, to save a
	 * copy of it: Duplicate in a task's menus (#1465).
	 */
	duplicate?: string;
	/**
	 * The task to prefill a duplicate from in place of duplicate's saved
	 * version, such as the task page's unsaved edits (#1692).
	 */
	source?: AgentTask;
	/**
	 * Called with the new task's agent and name in place of opening it on
	 * the Scheduled Tasks page.
	 */
	onCreated?: (agent: string, name: string) => void;
}

// One dialog at a time, opened from the sidebar's "+" and "…" buttons, or a
// project's "New schedule", and shown by AgentItemDialogs.
const dialog = ref<AgentItemDialog | null>(null);

export function useAgentItemDialogs() {
	return {
		dialog,
		open(next: AgentItemDialog) {
			dialog.value = next;
		},
		close() {
			dialog.value = null;
		},
	};
}
