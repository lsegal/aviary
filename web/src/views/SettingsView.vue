<template>
	<AppLayout :crumbs="isAgentFilesPage ? undefined : pageHeader.crumbs"
		:back="isAgentFilesPage ? undefined : pageHeader.back">
		<template v-if="isAgentFilesPage && agentFileSelected" #header-status>
			<span v-if="isProtectedAgentFile(agentFileSelected)" data-testid="agent-file-builtin"
				class="shrink-0 rounded bg-gray-200 px-1.5 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-gray-700 dark:bg-gray-700 dark:text-gray-200">Built-in</span>
		</template>
		<template v-if="isAgentFilesPage" #header>
			<p data-testid="agent-file-hint" class="truncate" :title="AGENT_FILE_HINT">{{ AGENT_FILE_HINT }}</p>
		</template>
		<template #header-actions>
			<AgentFileActions v-if="isAgentFilesPage" :agent="draft.agents[selectedAgentIdx]?.name ?? ''" />
			<template v-else>
			<transition name="save-indicator">
				<div v-if="saveSuccessVisible" class="flex items-center gap-1.5 text-emerald-600 dark:text-emerald-400"
					:aria-label="headerNoticeText" :title="headerNoticeText">
					<CheckCircleIcon aria-hidden="true" class="h-5 w-5" />
					<span class="text-xs font-medium">{{ headerNoticeText }}</span>
				</div>
			</transition>
			<button v-if="tasksRoot && draft.agents[selectedAgentIdx]?.name" type="button" data-testid="new-task-button"
				:class="HEADER_ACTION_CLS" @click="openNewTask">
				<PlusIcon aria-hidden="true" class="h-4 w-4" />
				New task
			</button>
			<template v-if="!tasksRoot && activeTab !== 'display' && activeTab !== 'notifications' && activeTab !== 'sessions'">
			<!-- On phones Revert, Reload and Duplicate show only their icons,
				so the actions fit one row (#1347), and move into "…" when even
				that does not fit (#1576, #1692). -->
			<HeaderOverflow :collapsed="secondaryCollapsed" label="More settings actions">
			<TaskDuplicateButton v-if="duplicateSource" :agent="duplicateSource.agent" :name="duplicateSource.name"
				:saved="duplicateSource.saved" :edited="duplicateSource.edited" :disabled="loading || saving || reverting" />
			<button v-if="revertAvailable" type="button" :class="HEADER_COLLAPSE_CLS"
				:disabled="loading || saving || reverting" :aria-label="revertLabel" :title="revertLabel"
				@click="revertToLatestBackup"><ArrowUturnLeftIcon aria-hidden="true" :class="HEADER_COLLAPSE_ICON_CLS" /><span :class="HEADER_COLLAPSE_LABEL_CLS">{{ revertLabel }}</span></button>
			<button type="button" :class="HEADER_COLLAPSE_CLS"
				:disabled="loading || saving || reverting" :aria-label="reloadLabel" :title="reloadLabel"
				@click="loadConfig"><ArrowPathIcon aria-hidden="true" :class="HEADER_COLLAPSE_ICON_CLS" /><span :class="HEADER_COLLAPSE_LABEL_CLS">{{ reloadLabel }}</span></button>
			</HeaderOverflow>
			<button ref="saveButton" type="button" :class="HEADER_ACTION_CLS"
				:disabled="saving || reverting" @click="saveAll()"><ArrowDownTrayIcon aria-hidden="true" class="h-4 w-4" />{{ saving ? "Saving…" : "Save Changes" }}</button>
			</template>
			<SystemSettingsLink v-if="activeTab === 'sessions' || activeTab === 'skills'" />
			</template>
		</template>
		<div ref="scrollRoot" data-testid="settings-scroll" :class="isAgentFilesPage ? 'flex min-h-0 flex-1 flex-col overflow-hidden' : 'min-h-0 flex-1 overflow-y-auto'">
			<div :class="isAgentFilesPage ? 'flex min-h-0 flex-1 flex-col' : 'mx-auto max-w-7xl px-4 py-6 sm:px-6'">
				<div v-if="errorMessage" :class="isAgentFilesPage ? 'mx-4 mt-4 sm:mx-6' : 'mb-4'"
					class="rounded-lg bg-red-50 px-4 py-3 text-sm text-red-700 dark:bg-red-950 dark:text-red-300">
					{{ errorMessage }}
				</div>
				<div v-if="okMessage" :class="isAgentFilesPage ? 'mx-4 mt-4 sm:mx-6' : 'mb-4'"
					class="rounded-lg bg-green-50 px-4 py-3 text-sm text-green-700 dark:bg-green-950 dark:text-green-300">
					{{ okMessage }}
				</div>

				<div
					v-if="loading"
					data-testid="settings-loading"
					class="rounded-2xl border border-gray-200 bg-white p-5 dark:border-gray-800 dark:bg-gray-900"
				>
					<div class="mb-6 flex items-center gap-3">
						<Skeleton class="h-4 w-16" />
						<Skeleton class="h-4 w-20" />
						<Skeleton class="h-4 w-16" />
					</div>
					<div class="space-y-5 rounded-xl border border-gray-200 p-5 dark:border-gray-800">
						<div class="grid gap-4 lg:grid-cols-[1fr_1fr_1.5fr]">
							<div class="space-y-2">
								<Skeleton class="h-4 w-14" />
								<Skeleton class="h-10 w-full rounded-lg" />
							</div>
							<div class="space-y-2">
								<Skeleton class="h-4 w-14" />
								<Skeleton class="h-10 w-full rounded-lg" />
							</div>
							<div class="space-y-2">
								<Skeleton class="h-4 w-20" />
								<Skeleton class="h-10 w-full rounded-lg" />
							</div>
						</div>
						<div class="space-y-2">
							<Skeleton class="h-4 w-28" />
							<Skeleton class="h-10 w-full rounded-lg" />
						</div>
						<div class="flex items-center gap-3">
							<Skeleton class="h-4 w-4 rounded-sm" />
							<Skeleton class="h-4 w-72" />
						</div>
						<div class="rounded-xl border border-gray-200 p-4 dark:border-gray-800">
							<div class="mb-4 flex items-center justify-between">
								<Skeleton class="h-4 w-10" />
								<div class="flex gap-2">
									<Skeleton class="h-8 w-16 rounded-lg" />
									<Skeleton class="h-8 w-14 rounded-lg" />
								</div>
							</div>
							<div class="grid grid-cols-[180px_minmax(0,1fr)] gap-3">
								<Skeleton class="h-72 w-full rounded-xl" />
								<Skeleton class="h-72 w-full rounded-xl" />
							</div>
						</div>
					</div>
				</div>
				<template v-else>
					<nav v-if="settingsTabActive" role="tablist" aria-label="Settings" data-testid="settings-tabs"
						class="scrollbar-none mb-6 flex gap-1 overflow-x-auto border-b border-gray-200 dark:border-gray-800">
						<RouterLink v-for="tab in settingsTabs" :key="tab.key" :to="tab.to" role="tab"
							:aria-selected="activeTab === tab.key" :data-testid="`settings-tab-${tab.key}`"
							class="-mb-px shrink-0 whitespace-nowrap border-b-2 px-3 py-2 text-sm font-medium transition-colors"
							:class="activeTab === tab.key
								? 'border-blue-600 text-gray-950 dark:border-blue-400 dark:text-white'
								: 'border-transparent text-gray-500 hover:border-gray-300 hover:text-gray-900 dark:text-gray-400 dark:hover:border-gray-600 dark:hover:text-white'">
							{{ tab.label }}
						</RouterLink>
					</nav>
					<SettingsGeneralTab />
					<SettingsAgentsTab />
					<SettingsSkillsTab />
					<SettingsSessionsTab />
					<SettingsProvidersTab />
					<SettingsProjectsTab />
					<SettingsDisplayTab v-if="activeTab === 'display'" />
					<SettingsNotificationsTab v-if="activeTab === 'notifications'" />
				</template>


			</div>
		</div>

		<div v-if="toolInspectionModal" class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 px-4 py-6"
			@click.self="closeToolInspectionModal">
			<div
				class="flex max-h-[85vh] w-full max-w-3xl flex-col overflow-hidden rounded-xl border border-gray-200 bg-white shadow-2xl dark:border-gray-800 dark:bg-gray-900">
				<div class="flex items-start justify-between gap-4 border-b border-gray-200 px-5 py-4 dark:border-gray-800">
					<div>
						<h3 class="text-sm font-semibold text-gray-900 dark:text-white">Inspect Tool Permissions</h3>
						<p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ toolInspectionModal.title }}</p>
					</div>
					<button type="button"
						class="rounded-lg border border-gray-200 px-3 py-1.5 text-xs text-gray-700 hover:bg-gray-100 dark:border-gray-700 dark:text-gray-300 dark:hover:bg-gray-800"
						@click="closeToolInspectionModal">Close</button>
				</div>
				<div class="space-y-4 overflow-y-auto p-5">
					<p class="text-xs leading-5 text-gray-500 dark:text-gray-400">
						Resolution order: preset accessibility, then restrict-tools allow list, then disabled-tools exclusions.
					</p>
					<div class="grid gap-3 sm:grid-cols-4">
						<div class="rounded-lg border border-gray-200 px-3 py-2 dark:border-gray-800">
							<div class="text-[11px] uppercase tracking-wide text-gray-400 dark:text-gray-500">Preset</div>
							<div class="mt-1 text-sm font-semibold text-gray-800 dark:text-gray-200">
								{{ toolInspectionModal.resolution.preset }}
							</div>
						</div>
						<div class="rounded-lg border border-gray-200 px-3 py-2 dark:border-gray-800">
							<div class="text-[11px] uppercase tracking-wide text-gray-400 dark:text-gray-500">Accessible</div>
							<div class="mt-1 text-sm font-semibold text-gray-800 dark:text-gray-200">
								{{ toolInspectionModal.resolution.presetAccessibleTools.length }}
							</div>
						</div>
						<div class="rounded-lg border border-gray-200 px-3 py-2 dark:border-gray-800">
							<div class="text-[11px] uppercase tracking-wide text-gray-400 dark:text-gray-500">Disabled</div>
							<div class="mt-1 text-sm font-semibold text-gray-800 dark:text-gray-200">
								{{ toolInspectionModal.resolution.effectiveDisabledTools.length }}
							</div>
						</div>
						<div class="rounded-lg border border-gray-200 px-3 py-2 dark:border-gray-800">
							<div class="text-[11px] uppercase tracking-wide text-gray-400 dark:text-gray-500">Final</div>
							<div class="mt-1 text-sm font-semibold text-gray-800 dark:text-gray-200">
								{{ toolInspectionModal.resolution.finalTools.length }}
							</div>
						</div>
					</div>
					<pre data-testid="tool-permissions-inspector-output"
						class="max-h-[50vh] overflow-auto rounded-lg bg-gray-950 px-4 py-3 text-xs leading-5 text-gray-100">
					{{ toolInspectionOutput }}
					</pre>
				</div>
			</div>
		</div>
	</AppLayout>

	<ConfirmDialog v-model:open="removeAgentOpen" title="Remove agent?" :action="confirmRemoveAgent"
		confirm-label="Remove" test-id="remove-agent-dialog">
		<p>
			This will remove
			<span
				class="font-medium text-gray-900 dark:text-white">{{ removeAgentTarget !== null ? (savedAgentName(removeAgentTarget) || draft?.agents[removeAgentTarget]?.name || 'this agent') : '' }}</span>
			from the configuration. This cannot be undone.
		</p>
		<DeleteDataOption v-model="removeAgentData" kind="agent"
			:name="removeAgentOpen && removeAgentTarget !== null ? (savedAgentName(removeAgentTarget) || (draft?.agents[removeAgentTarget]?.name ?? '')) : ''"
			test-id="remove-agent-data" />
	</ConfirmDialog>

	<ConfirmDialog v-model:open="removeTargetOpen"
		:title="removeKind === 'clear' ? `Clear ${removeTarget ? chatDisplayName(removeTarget) : ''}?` : 'Remove session?'"
		:action="confirmRemoveSession" :confirm-label="removeKind === 'clear' ? 'Clear' : 'Remove'"
		:busy-label="removeKind === 'clear' ? 'Clearing…' : 'Removing…'" test-id="remove-session-dialog">
		<p v-if="removeKind === 'clear'">
			This removes all messages in this chat. The chat itself stays. This cannot be undone.
		</p>
		<p v-else>
			This will permanently delete
			<span
				class="break-all font-medium text-gray-900 dark:text-white">{{ removeTarget ? chatDisplayName(removeTarget) : '' }}</span>
			and all its messages. This cannot be undone.
		</p>
	</ConfirmDialog>

	<Teleport to="body">
		<div
			v-if="webSearchSecretModalOpen"
			class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 px-4 py-6"
			@click.self="closeWebSearchSecretModal"
		>
			<form
				class="w-full max-w-md rounded-xl border border-gray-200 bg-white p-6 shadow-2xl dark:border-gray-800 dark:bg-gray-900"
				@submit.prevent="saveWebSearchSecret" autocomplete="off"
			>
				<div class="flex items-start justify-between gap-4">
					<div>
						<h3 class="text-base font-bold text-gray-900 dark:text-white">{{ secretModalTitle }}</h3>
						<p class="mt-1 text-sm text-gray-500 dark:text-gray-400">
							{{ secretModalDescription }}
						</p>
					</div>
					<button
						type="button"
						class="rounded-lg border border-gray-200 px-3 py-1.5 text-xs text-gray-600 hover:bg-gray-50 dark:border-gray-700 dark:text-gray-400 dark:hover:bg-gray-800"
						@click="closeWebSearchSecretModal"
					>
						Cancel
					</button>
				</div>
				<div class="mt-5 space-y-4">
					<div>
						<label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">Secret name</label>
						<input
							v-model="webSearchSecretModalName"
							type="text"
							class="field-input font-mono text-sm"
							:placeholder="secretModalNamePlaceholder" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other"
						/>
					</div>
					<div>
						<label class="mb-1 block text-xs font-medium text-gray-600 dark:text-gray-400">{{ secretModalValueLabel }}</label>
						<input
							v-model="webSearchSecretModalValue"
							type="password"
							class="field-input text-sm"
							:placeholder="secretModalValuePlaceholder" autocomplete="new-password"
						/>
					</div>
				</div>
				<p v-if="webSearchSecretModalError" class="mt-3 text-xs text-red-500 dark:text-red-400">
					{{ webSearchSecretModalError }}
				</p>
				<div class="mt-6 flex justify-end gap-3">
					<button
						type="button"
						class="rounded-lg border border-gray-200 px-4 py-2 text-sm text-gray-600 hover:bg-gray-50 dark:border-gray-700 dark:text-gray-400 dark:hover:bg-gray-800"
						@click="closeWebSearchSecretModal"
					>
						Cancel
					</button>
					<button
						type="submit"
						class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-semibold text-white hover:bg-blue-500 disabled:opacity-50"
						:disabled="webSearchSecretModalSaving || !webSearchSecretModalName.trim() || !webSearchSecretModalValue.trim()"
					>
						{{ webSearchSecretModalSaving ? "Saving..." : "Save Secret" }}
					</button>
				</div>
			</form>
		</div>
	</Teleport>

	<ConfirmDialog :open="!!discardPrompt" title="Discard unsaved changes?" confirm-label="Discard and reload"
		busy-label="Reloading…" cancel-label="Keep editing" test-id="discard-file-dialog" :action="discardAndReload"
		@cancel="keepEditsAndReload" @update:open="(v) => { if (!v) discardPrompt = null }">
		<p>
			Discard unsaved changes to <b class="font-mono font-medium text-gray-900 dark:text-white">{{ discardPrompt?.file }}</b>
			and reload it from disk?
		</p>
	</ConfirmDialog>

	<ConfirmDialog :open="!!overwritePrompt" title="File changed on disk" confirm-label="Overwrite"
		busy-label="Saving…" cancel-label="Keep editing" test-id="overwrite-file-dialog" :action="overwriteAgentFile"
		alternate-label="Discard and reload" :alternate-action="reloadChangedFile"
		@update:open="(v) => { if (!v) overwritePrompt = null }">
		<p>
			<b class="font-mono font-medium text-gray-900 dark:text-white">{{ overwritePrompt?.file }}</b>
			was changed or deleted since you opened it. Overwrite it with your version, or discard your edits and reload it
			from disk?
		</p>
	</ConfirmDialog>
</template>

<script setup lang="ts">
import ArrowDownTrayIcon from "@heroicons/vue/24/outline/ArrowDownTrayIcon";
import ArrowPathIcon from "@heroicons/vue/24/outline/ArrowPathIcon";
import ArrowUturnLeftIcon from "@heroicons/vue/24/outline/ArrowUturnLeftIcon";
import CheckCircleIcon from "@heroicons/vue/24/outline/CheckCircleIcon";
import PlusIcon from "@heroicons/vue/24/outline/PlusIcon";
import {
	computed,
	nextTick,
	onMounted,
	onUnmounted,
	provide,
	proxyRefs,
	reactive,
	ref,
	watch,
} from "vue";
import { useRoute, useRouter } from "vue-router";
import AppLayout from "../components/AppLayout.vue";
import AgentFileActions from "../components/files/AgentFileActions.vue";
import SystemSettingsLink from "../components/SystemSettingsLink.vue";
import { settingsViewContextKey } from "../components/settings/context";
import SettingsAgentsTab from "../components/settings/SettingsAgentsTab.vue";
import SettingsDisplayTab from "../components/settings/SettingsDisplayTab.vue";
import SettingsGeneralTab from "../components/settings/SettingsGeneralTab.vue";
import SettingsNotificationsTab from "../components/settings/SettingsNotificationsTab.vue";
import type { SettingsCrumb } from "../components/settings/SettingsPageHeader.vue";
import SettingsProjectsTab from "../components/settings/SettingsProjectsTab.vue";
import SettingsProvidersTab from "../components/settings/SettingsProvidersTab.vue";
import SettingsSessionsTab from "../components/settings/SettingsSessionsTab.vue";
import SettingsSkillsTab from "../components/settings/SettingsSkillsTab.vue";
import TaskDuplicateButton from "../components/tasks/TaskDuplicateButton.vue";
import ConfirmDialog from "../components/ui/ConfirmDialog.vue";
import DeleteDataOption from "../components/ui/DeleteDataOption.vue";
import HeaderOverflow from "../components/ui/HeaderOverflow.vue";
import { Skeleton } from "../components/ui/skeleton";
import { useAgentItemDialogs } from "../composables/useAgentItemDialogs";
import { useAgentNav } from "../composables/useAgentNav";
import { useAvailableModels } from "../composables/useAvailableModels";
import { type MCPToolInfo, useMCP } from "../composables/useMCP";
import {
	KNOWN_PROVIDERS,
	useProviderAuth,
} from "../composables/useProviderAuth";
import {
	isProviderCredentialKey,
	type OAuthStatus,
	PROVIDER_CREDENTIAL_KEYS,
	useOAuthStatuses,
} from "../composables/useProviderCredentials";
import { useRowOverflow } from "../composables/useRowOverflow";
import { useTriggerPreview } from "../composables/useTriggerPreview";
import {
	type KeepsEdits,
	useUnsavedChanges,
} from "../composables/useUnsavedChanges";
import { agentPagePath } from "../lib/agentPages";
import {
	firstAgentPermissionsError,
	toolRestrictionError,
} from "../lib/agentPermissionsValidation";
import { type AgentRename, agentRenames } from "../lib/agentRenames";
import { APPROVAL_MODES } from "../lib/approval";
import {
	allowFromError,
	firstChannelFieldError,
	groupChatHistoryError,
} from "../lib/channelSettingsValidation";
import {
	channelName,
	channelPath,
	channelTarget,
	channelTargetName,
} from "../lib/channels";
import type { DataOwner } from "../lib/deleteData";
import {
	firstGeneralFieldError,
	generalFieldErrors as validateGeneralFields,
} from "../lib/generalSettingsValidation";
import {
	HEADER_ACTION_CLS,
	HEADER_COLLAPSE_CLS,
	HEADER_COLLAPSE_ICON_CLS,
	HEADER_COLLAPSE_LABEL_CLS,
} from "../lib/headerActions";
import { normalizedModelList } from "../lib/modelList";
import { projectSaveNotice } from "../lib/projectSaveNotice";
import { projectTargets } from "../lib/projectSettings";
import { projectPath } from "../lib/projects";
import { providerBaseURIError } from "../lib/providerBaseURI";
import { SETTINGS_TABS } from "../lib/systemNav";
import {
	CODELOOP_TARGET_PREFIX,
	isCodeLoopTarget,
	isNotifyTarget,
	NOTIFY_TARGET_OPTIONS,
} from "../lib/taskTargets";
import {
	clampToolNamesForPreset,
	groupTools,
	isToolAccessibleForPreset,
	isToolGroupAccessibleForPreset,
	normalizePermissionsPreset,
	type PermissionsPreset,
	type ResolvedToolPermissions,
	resolveToolPermissions,
	toolCategory,
	toolCategoryLabel,
} from "../lib/toolPermissions";
import {
	applyTaskTrigger,
	type TriggerFields,
	taskTriggerFields,
} from "../lib/trigger";
import {
	agentFilePath,
	isNotTextError,
	isProtectedAgentFile,
	useAgentFilesStore,
} from "../stores/agentFiles";
import { useAuthStore } from "../stores/auth";
import { chatDisplayName, useChatSessionsStore } from "../stores/chatSessions";
import {
	type AgentChannel,
	type AgentEntry,
	type AgentTask,
	type AllowFromEntry,
	type AppConfig,
	agentTaskPath,
	agentTaskType,
	isWorkflow,
	type ProviderConfig,
	type SkillConfig,
	taskSessionPath,
	useSettingsStore,
} from "../stores/settings";

type Tab =
	| "general"
	| "agents"
	| "projects"
	| "skills"
	| "sessions"
	| "providers"
	| "display"
	| "notifications";

interface SessionRow {
	id: string;
	name: string;
	title?: string;
	created_at?: string;
	/** Changes only when the session is created or cleared. */
	updated_at?: string;
	/** Time of the latest message, when the session has any. */
	last_message_at?: string;
	is_processing?: boolean;
	/** False for Main Chat and other chats that can only be cleared. */
	deletable?: boolean;
}

interface RuntimeAgent {
	name: string;
	model?: string;
	fallbacks?: string[];
}

interface InstalledSkill {
	name: string;
	description: string;
	content: string;
	path: string;
	installed: boolean;
	enabled: boolean;
	source: string;
	error?: string;
	warnings?: string[];
	settings_schema?: SkillSettingsSchema;
}

interface SkillSettingSchema {
	type?: string;
	title?: string;
	description?: string;
	placeholder?: string;
	items?: SkillSettingSchema;
}

interface SkillSettingsSchema {
	type?: string;
	properties?: Record<string, SkillSettingSchema>;
}

interface TaskChannelOption {
	value: string;
	label: string;
}

interface SlackWorkspaceChannelOption {
	id: string;
	name: string;
	name_normalized?: string;
	is_private?: boolean;
	is_member?: boolean;
	is_archived?: boolean;
	num_members?: number;
}

interface SlackWorkspaceBrowseResult {
	team_id?: string;
	team_name?: string;
	bot_user_id?: string;
	channels: SlackWorkspaceChannelOption[];
}

interface ToolInspectionModalState {
	title: string;
	resolution: ResolvedToolPermissions;
}

function safeJsonParse<T>(raw: string, fallback: T): T {
	const trimmed = raw.trim();
	if (!trimmed) {
		return fallback;
	}
	try {
		const parsed = JSON.parse(trimmed) as T | null;
		return parsed ?? fallback;
	} catch (error) {
		if (error instanceof SyntaxError) {
			return fallback;
		}
		throw error;
	}
}

const route = useRoute();
const router = useRouter();

// System pages map to their tab. Settings, opened from the sidebar's gear,
// has General, Providers & Authentication and Display tabs.
const systemTabs: Record<string, Tab> = {
	settings: "general",
	providers: "providers",
	display: "display",
	notifications: "notifications",
	sessions: "sessions",
	skills: "skills",
};

function routeToActiveTab(): Tab {
	if (route.path === "/agents" || route.path.startsWith("/agents/"))
		return "agents";
	if (route.path === "/projects/settings") return "projects";
	return systemTabs[route.params.tab as string] ?? "general";
}

const activeTab = ref<Tab>(routeToActiveTab());
const settingsTabActive = computed(() =>
	SETTINGS_TABS.some((t) => t.key === activeTab.value),
);
// A watch session's Settings is Display and Notifications (#991, #1093,
// #1215).
const settingsTabs = computed(() =>
	authStore.minimal
		? SETTINGS_TABS.filter(
				(t) => t.key === "display" || t.key === "notifications",
			)
		: SETTINGS_TABS,
);

watch(
	() => route.path,
	() => {
		activeTab.value = routeToActiveTab();
		if (activeTab.value === "sessions") {
			if (!sessionAgent.value && draft.value.agents.length > 0) {
				sessionAgent.value = draft.value.agents[0].name;
			} else if (sessionAgent.value) {
				loadSessions();
			}
		}
	},
);

const store = useSettingsStore();
const agentFilesStore = useAgentFilesStore();
const { callTool, listTools } = useMCP();
const chatSessions = useChatSessionsStore();
const { availableModelOptions, credentials, refreshCredentials } =
	useAvailableModels();
const { oauthStatuses } = useOAuthStatuses(credentials, callTool);
const authStore = useAuthStore();
const { agentHome } = useAgentNav();
const { open: openItemDialog } = useAgentItemDialogs();

// Rename state for tasks
const editingTaskOriginalName = ref<string | null>(null);
const renamingTask = ref(false);
const renameTaskError = ref<string | null>(null);

let settingsWs: WebSocket | null = null;
let wsReconnectTimer: ReturnType<typeof setTimeout> | undefined;

function reloadVisibleSessions() {
	if (activeTab.value === "sessions" && sessionAgent.value) {
		return loadSessions();
	}
}

function connectWs(reconnect = false) {
	const protocol = location.protocol === "https:" ? "wss:" : "ws:";
	const tok = authStore.getToken();
	const qs = tok ? `?token=${encodeURIComponent(tok)}` : "";
	const socket = new WebSocket(`${protocol}//${location.host}/api/ws${qs}`);
	settingsWs = socket;
	// Events missed while disconnected are caught up by reloading the list.
	socket.onopen = () => {
		if (reconnect) void reloadVisibleSessions();
	};
	socket.onmessage = async (e) => {
		try {
			const data = JSON.parse(e.data as string) as {
				type?: string;
				session_id?: string;
				goos?: string;
			};
			if (data.goos) {
				hostGoos.value = data.goos;
			}
			if (
				data.type === "session_message" ||
				data.type === "session_processing" ||
				data.type === "session_removed"
			) {
				await reloadVisibleSessions();
			}
		} catch {
			// ignore malformed frames
		}
	};
	socket.onclose = () => {
		// The page closed it on leaving.
		if (settingsWs !== socket) return;
		settingsWs = null;
		wsReconnectTimer = setTimeout(() => connectWs(true), 2000);
	};
}

const loading = ref(true);
// The tab bar scrolls sideways on a phone, so keep the open tab in view.
watch(
	() => [activeTab.value, loading.value] as const,
	async ([tab]) => {
		await nextTick();
		const tabEl = document.querySelector<HTMLElement>(
			`[data-testid="settings-tab-${tab}"]`,
		);
		const bar = tabEl?.parentElement;
		if (!tabEl || !bar) return;
		// Only sideways, so the page keeps its own scroll position.
		const tabBox = tabEl.getBoundingClientRect();
		const barBox = bar.getBoundingClientRect();
		if (tabBox.left < barBox.left) bar.scrollLeft -= barBox.left - tabBox.left;
		else if (tabBox.right > barBox.right)
			bar.scrollLeft += tabBox.right - barBox.right;
	},
	{ immediate: true },
);
const saving = ref(false);
const reverting = ref(false);
const revertLabel = computed(() => (reverting.value ? "Reverting…" : "Revert"));
const reloadLabel = computed(() => (loading.value ? "Loading…" : "Reload"));
const errorMessage = ref("");
const okMessage = ref("");
const slackWorkspaceBrowsers = ref<
	Record<
		string,
		{
			loading: boolean;
			error: string;
			result: SlackWorkspaceBrowseResult | null;
			// The bot token the result or error was loaded with.
			token: string;
		}
	>
>({});

function slackWorkspaceKey(agentIndex: number, channelIndex: number): string {
	return `${agentIndex}:${channelIndex}`;
}

function slackWorkspaceState(agentIndex: number, channelIndex: number) {
	const key = slackWorkspaceKey(agentIndex, channelIndex);
	if (!slackWorkspaceBrowsers.value[key]) {
		slackWorkspaceBrowsers.value[key] = {
			loading: false,
			error: "",
			result: null,
			token: "",
		};
	}
	return slackWorkspaceBrowsers.value[key];
}

const hostGoos = ref("");
const saveSuccessVisible = ref(false);
const headerNoticeText = ref("Settings saved");
const revertAvailable = ref(false);

const draft = ref<AppConfig>(emptyConfig());

// A channel's Browse Channels result or error belongs to the bot token it was
// loaded with; changing the token clears it.
watch(
	() =>
		(draft.value.agents ?? []).map((agent) =>
			(agent.channels ?? []).map((ch) => ch.token ?? ""),
		),
	(tokens) => {
		for (const [key, state] of Object.entries(slackWorkspaceBrowsers.value)) {
			const [agentIndex, channelIndex] = key.split(":").map(Number);
			if (tokens[agentIndex]?.[channelIndex] === state.token) continue;
			state.result = null;
			state.error = "";
		}
	},
	{ deep: true },
);

// System → Skills' provider panel saves its own setting straight away; keep
// the draft's copy current so Save Changes does not write the old value back.
watch(
	() => store.config?.coding_skills,
	(codingSkills) => {
		draft.value.coding_skills = codingSkills;
		// It is saved already, so it is no unsaved change of the draft's.
		if (!lastSavedSnapshot.value) return;
		const saved = JSON.parse(lastSavedSnapshot.value) as AppConfig;
		saved.coding_skills = codingSkills;
		lastSavedSnapshot.value = JSON.stringify(saved);
	},
);

// Settings → Display's Chat card saves straight away too.
watch(
	() => store.config?.chat,
	(chat) => {
		draft.value.chat = chat;
		if (!lastSavedSnapshot.value) return;
		const saved = JSON.parse(lastSavedSnapshot.value) as AppConfig;
		saved.chat = chat;
		lastSavedSnapshot.value = JSON.stringify(saved);
	},
);

// An agent's pages: its Agent Settings page's General and Permissions
// sections, one channel's settings (opened from the Channels sidebar
// section), then Files and Tasks. Code Loop is the agent's board, with its
// settings in Code Loop settings.
const agentSubtabs = [
	"general",
	"permissions",
	"channels",
	"files",
	"tasks",
] as const;
type AgentSubtab = (typeof agentSubtabs)[number];

// Returns the URL segment for an agent: its name, or "_<index>" if unnamed.
function agentRouteId(idx: number): string {
	return draft.value.agents[idx]?.name || `_${idx}`;
}

// Resolves a URL segment back to an agent index.
function agentIdxFromParam(param: string): number {
	if (param.startsWith("_")) {
		const n = parseInt(param.slice(1), 10);
		return Number.isNaN(n) ? 0 : n;
	}
	const idx = draft.value.agents.findIndex((a) => a.name === param);
	return idx >= 0 ? idx : 0;
}

const settingsSections: readonly AgentSubtab[] = ["general", "permissions"];

/** The URL tail of a subtab: settings, settings/permissions, files, … */
function subtabPath(subtab: AgentSubtab): string {
	if (subtab === "general") return "settings";
	if (subtab === "channels") {
		// The route's channel wins until the selection catches up with it.
		const ch = selectedChannel.value;
		const name =
			typeof route.params.channel === "string"
				? route.params.channel
				: ch
					? channelName(ch)
					: "";
		return name ? `channels/${encodeURIComponent(name)}/settings` : "channels";
	}
	return settingsSections.includes(subtab) ? `settings/${subtab}` : subtab;
}

/**
 * The subtab a route names, or null when it names none. A settings route
 * names its section in the path or in a ?tab= or ?section= query.
 */
function routeSubtab(): AgentSubtab | null {
	if (typeof route.params.channel === "string") return "channels";
	const subtab = route.params.subtab as string | undefined;
	if (!subtab) return null;
	if (subtab !== "settings") return subtab as AgentSubtab;
	const section = [
		route.params.section,
		route.query.tab,
		route.query.section,
	].find((s): s is AgentSubtab => settingsSections.includes(s as AgentSubtab));
	return section ?? "general";
}

function agentRoutePath(idx: number, subtab: AgentSubtab): string {
	return `/agents/${agentRouteId(idx)}/${subtabPath(subtab)}`;
}

const selectedAgentSubtab = ref<AgentSubtab>(routeSubtab() ?? "general");
const onAgentSettingsPage = computed(() =>
	settingsSections.includes(selectedAgentSubtab.value),
);
const selectedAgentIdx = ref(
	route.params.agent ? agentIdxFromParam(route.params.agent as string) : 0,
);

// Selected task index for the currently-open agent (null when none selected)
const selectedTaskIdx = ref<number | null>(
	draft.value.agents[selectedAgentIdx.value]?.tasks?.length ? 0 : null,
);

/** The selected agent's projects, which its "project" tasks run against. */
const watchedProjectTargets = computed((): string[] => [
	...new Set(
		projectTargets(draft.value.agents[selectedAgentIdx.value]?.projects),
	),
]);

/**
 * The projects a task's editor offers: its agent's, plus the task's own
 * project when the agent no longer owns it, so opening the editor keeps it.
 */
function projectTargetOptions(task: AgentTask): string[] {
	const current = (task.project ?? "").trim();
	const targets = watchedProjectTargets.value;
	return current && !targets.includes(current)
		? [...targets, current]
		: targets;
}

/**
 * The Scheduled Tasks root page: the overview of the agent's tasks, with no
 * task open. A task opens for editing with its ?task.
 */
/** The Scheduled Tasks page's "+ New task": the sidebar's Add task dialog. */
function openNewTask() {
	const agent = draft.value.agents[selectedAgentIdx.value]?.name;
	if (agent) openItemDialog({ kind: "task", agent, mode: "create" });
}

const tasksRoot = computed(
	() =>
		activeTab.value === "agents" &&
		selectedAgentSubtab.value === "tasks" &&
		!(typeof route.query.task === "string" && route.query.task),
);

// The task page's Duplicate (#1692) copies the task as saved, or with the
// page's unsaved edits; both in the form Save Changes writes.
const duplicateSource = computed(() => {
	const task = selectedTask.value;
	const agent = draft.value.agents[selectedAgentIdx.value];
	if (selectedAgentSubtab.value !== "tasks" || !task || !agent?.name)
		return null;
	const idx = agent.tasks.indexOf(task);
	const edited =
		normalizedDraftConfig().agents[selectedAgentIdx.value]?.tasks?.[idx];
	if (!edited?.name) return null;
	const saved = lastSavedSnapshot.value
		? (JSON.parse(lastSavedSnapshot.value) as AppConfig).agents
				.find((a) => a.name === agent.name)
				?.tasks?.find((t) => t.name === edited.name)
		: undefined;
	return { agent: agent.name, name: edited.name, saved, edited };
});
const saveButton = ref<HTMLElement | null>(null);
const secondaryCollapsed = useRowOverflow(saveButton);

const selectedTask = computed((): AgentTask | null => {
	if (tasksRoot.value) return null;
	const agent = draft.value.agents[selectedAgentIdx.value];
	if (!agent?.tasks?.length) return null;
	const idx = selectedTaskIdx.value ?? 0;
	if (idx < 0 || idx >= agent.tasks.length) return agent.tasks[0] ?? null;
	return agent.tasks[idx] ?? null;
});

// The trigger editor's fields per task, so switching trigger tabs keeps the
// other tabs' inputs while only the selected trigger is written to the task.
const taskTriggerDrafts = reactive(new WeakMap<AgentTask, TriggerFields>());

function taskTrigger(task: AgentTask): TriggerFields {
	let fields = taskTriggerDrafts.get(task);
	if (!fields) {
		fields = taskTriggerFields(task);
		taskTriggerDrafts.set(task, fields);
	}
	return fields;
}

function setTaskTrigger(task: AgentTask, fields: TriggerFields) {
	taskTriggerDrafts.set(task, fields);
	applyTaskTrigger(task, fields);
}

const previewTrigger = useTriggerPreview();

const selectedChannelIdx = ref<number | null>(
	draft.value.agents[selectedAgentIdx.value]?.channels?.length ? 0 : null,
);

const selectedChannel = computed((): AgentChannel | null => {
	const agent = draft.value.agents[selectedAgentIdx.value];
	if (!agent?.channels?.length) return null;
	const idx = selectedChannelIdx.value ?? 0;
	if (idx < 0 || idx >= agent.channels.length) return agent.channels[0] ?? null;
	return agent.channels[idx] ?? null;
});

// A channel's settings page names its channel in the path. Whether it names
// one is decided when the route or the channel list changes, not while the
// form edits the channel.
const channelNotFound = ref(false);
watch(
	() => [
		route.params.channel,
		selectedAgentIdx.value,
		draft.value.agents[selectedAgentIdx.value]?.channels?.length,
	],
	() => {
		const name = route.params.channel;
		if (typeof name !== "string") return;
		const idx = (
			draft.value.agents[selectedAgentIdx.value]?.channels ?? []
		).findIndex((c) => channelName(c).toLowerCase() === name.toLowerCase());
		channelNotFound.value = idx < 0;
		if (idx >= 0) selectedChannelIdx.value = idx;
	},
	{ immediate: true, flush: "post" },
);

// A channel without a name of its own is named by its ID, so editing the ID
// renames it; the address follows.
watch(
	() => (selectedChannel.value ? channelName(selectedChannel.value) : ""),
	(name, prev) => {
		if (!name || !prev || name === prev) return;
		if (selectedAgentSubtab.value !== "channels" || channelNotFound.value)
			return;
		const current = route.params.channel;
		if (
			typeof current !== "string" ||
			current.toLowerCase() !== prev.toLowerCase()
		)
			return;
		void router.replace(
			`/agents/${agentRouteId(selectedAgentIdx.value)}/channels/${encodeURIComponent(name)}/settings`,
		);
	},
);

// Agent tab click → push new route (also resets subtab) and reset selectedTaskIdx for the new agent.
watch(selectedAgentIdx, (idx) => {
	const target = agentRoutePath(idx, selectedAgentSubtab.value);
	if (route.path !== target) void router.push(target);
	// Reset selectedTaskIdx for the newly-selected agent so a task is shown if available.
	const tasks = draft.value.agents[idx]?.tasks ?? [];
	selectedTaskIdx.value = tasks.length ? 0 : null;
	const channels = draft.value.agents[idx]?.channels ?? [];
	selectedChannelIdx.value = channels.length ? 0 : null;
});

// Subtab click → replace current URL segment.
watch(selectedAgentSubtab, (subtab) => {
	if (!route.path.startsWith("/agents/")) return;
	const target = agentRoutePath(selectedAgentIdx.value, subtab);
	if (route.path !== target) void router.replace(target);
});

// Agent rename (or new agent getting a name) → replace URL in place.
watch(
	() => draft.value.agents[selectedAgentIdx.value]?.name,
	() => {
		if (!route.path.startsWith("/agents/")) return;
		const target = agentRoutePath(
			selectedAgentIdx.value,
			selectedAgentSubtab.value,
		);
		if (route.path !== target) void router.replace(target);
	},
);

// Ensure selectedTaskIdx is set when tasks are loaded or changed (e.g., importAgents).
watch(
	() => draft.value.agents[selectedAgentIdx.value]?.tasks?.length,
	(len) => {
		if (
			len &&
			(selectedTaskIdx.value === null || selectedTaskIdx.value === undefined)
		) {
			selectedTaskIdx.value = 0;
		} else if (!len) {
			selectedTaskIdx.value = null;
		}
	},
);

/** The task the Tasks page names in its ?task, or -1. */
function routeTaskIdx(): number {
	const q = route.query.task;
	if (selectedAgentSubtab.value !== "tasks" || typeof q !== "string" || !q)
		return -1;
	const tasks = draft.value.agents[selectedAgentIdx.value]?.tasks ?? [];
	return tasks.findIndex((t) => t.name === q);
}

watch(
	() => [
		route.query.task,
		draft.value.agents[selectedAgentIdx.value]?.tasks
			?.map((t) => t.name)
			.join("\n"),
	],
	() => {
		const idx = routeTaskIdx();
		if (idx >= 0 && idx !== selectedTaskIdx.value) selectedTaskIdx.value = idx;
	},
	{ immediate: true },
);

// The sidebar saves tasks straight away; take them into the draft so Save
// Changes does not write the old list back. A task the save left as it was
// keeps its unsaved edits, such as the task a duplicate was made of (#1692).
watch(
	() =>
		JSON.stringify((store.config?.agents ?? []).map((a) => [a.name, a.tasks])),
	(_, before) => {
		if (!store.config || !lastSavedSnapshot.value) return;
		const previous = new Map(
			before ? (JSON.parse(before) as [string, AgentTask[] | undefined][]) : [],
		);
		const saved = hydrateDraftConfig(store.config);
		const raw = new Map(store.config.agents.map((a) => [a.name, a.tasks]));
		const edits = new Map<AgentEntry, AgentTask[]>();
		for (const agent of saved.agents) {
			const entry = draft.value.agents.find((a) => a.name === agent.name);
			if (!entry) continue;
			if (JSON.stringify(entry.tasks) === JSON.stringify(agent.tasks)) continue;
			const was = previous.get(agent.name) ?? [];
			const now = raw.get(agent.name) ?? [];
			edits.set(
				entry,
				agent.tasks.map((task, i) => {
					const old = was.find((t) => t.name === task.name);
					const unchanged =
						!!old && JSON.stringify(old) === JSON.stringify(now[i]);
					return (
						(unchanged && entry.tasks.find((t) => t.name === task.name)) || task
					);
				}),
			);
			entry.tasks = agent.tasks;
		}
		if (!edits.size) return;
		// They are saved already, so they are no unsaved change of the draft's.
		const snapshot = JSON.parse(lastSavedSnapshot.value) as AppConfig;
		const normalized = normalizedDraftConfig();
		for (const agent of snapshot.agents) {
			const next = normalized.agents.find((a) => a.name === agent.name);
			if (next) agent.tasks = next.tasks;
		}
		lastSavedSnapshot.value = JSON.stringify(snapshot);
		for (const [entry, tasks] of edits) entry.tasks = tasks;
	},
);

watch(
	() => draft.value.agents[selectedAgentIdx.value]?.channels?.length,
	(len) => {
		if (
			len &&
			(selectedChannelIdx.value === null ||
				selectedChannelIdx.value === undefined)
		) {
			selectedChannelIdx.value = 0;
		} else if (!len) {
			selectedChannelIdx.value = null;
		} else if ((selectedChannelIdx.value ?? 0) >= len) {
			selectedChannelIdx.value = len - 1;
		}
	},
);

// Browser back/forward or direct URL navigation → sync index and subtab.
watch(
	() => route.params.agent as string | undefined,
	(param) => {
		if (!param || !draft.value.agents.length) return;
		const idx = agentIdxFromParam(param);
		if (idx !== selectedAgentIdx.value) selectedAgentIdx.value = idx;
	},
);
watch(
	() => [
		route.params.channel,
		route.params.subtab,
		route.params.section,
		route.query.tab,
		route.query.section,
	],
	() => {
		const subtab = routeSubtab();
		if (subtab) selectedAgentSubtab.value = subtab;
	},
);

// A settings URL naming a section opens the page scrolled to it; the bare
// settings URL opens it at the top.
const scrollRoot = ref<HTMLElement>();
watch(
	() => [route.fullPath, loading.value, draft.value.agents.length],
	() => {
		if (loading.value || !onAgentSettingsPage.value) return;
		if (selectedAgentSubtab.value === "general") {
			scrollRoot.value?.scrollTo({ top: 0 });
			return;
		}
		document
			.getElementById(`agent-settings-${selectedAgentSubtab.value}`)
			?.scrollIntoView({ block: "start" });
	},
	{ flush: "post" },
);

// /agents alone opens the first agent's chat, or adds an agent with ?add
// (System → Settings' + Add agent). With no agents it shows the empty state.
function resolveAgentsIndex() {
	if (loading.value || activeTab.value !== "agents") return;
	// /agents/NAME alone opens that agent's chat.
	if (route.params.agent && !route.params.subtab && !route.params.channel) {
		void router.replace(`/agents/${route.params.agent}/chat`);
		return;
	}
	// An index segment (/agents/_0/…, as /system/jobs redirects to) names a
	// named agent by its name.
	const param = route.params.agent as string | undefined;
	if (param?.startsWith("_") && route.params.subtab) {
		const name = draft.value.agents[agentIdxFromParam(param)]?.name;
		if (name) {
			void router.replace({
				path: route.path.replace(
					`/agents/${param}`,
					`/agents/${encodeURIComponent(name)}`,
				),
				query: route.query,
			});
			return;
		}
	}
	if (route.path !== "/agents") return;
	if (route.query.add !== undefined) {
		addAgent();
		return;
	}
	const first = draft.value.agents[0]?.name;
	if (first) void router.replace(`/agents/${encodeURIComponent(first)}/chat`);
}
watch(() => route.fullPath, resolveAgentsIndex);

const agentSubtabLabels: Record<AgentSubtab, string> = {
	general: "Agent Settings",
	permissions: "Agent Settings",
	channels: "Channel Settings",
	files: "Files",
	tasks: "Scheduled Tasks",
};
const systemTabLabels: Record<Exclude<Tab, "agents">, string> = {
	general: "Settings",
	projects: "Code Loop Settings",
	providers: "Settings",
	display: "Settings",
	notifications: "Settings",
	sessions: "Sessions",
	skills: "Skills",
};

/** A route link's path segment for the selected agent, as the URL names it. */
function selectedAgentRouteId(): string {
	const param = route.params.agent;
	return typeof param === "string" && param && !param.startsWith("_")
		? param
		: agentRouteId(selectedAgentIdx.value);
}

/**
 * The page header: its breadcrumb, ending with the page, and the parent page
 * its back link returns to. A page with one crumb has a plain title.
 */
const pageHeader = computed(
	(): {
		crumbs: SettingsCrumb[];
		back: { label: string; to: string } | null;
	} => {
		const header = (
			crumbs: SettingsCrumb[],
		): {
			crumbs: SettingsCrumb[];
			back: { label: string; to: string } | null;
		} => {
			const parent = crumbs.at(-2);
			return {
				crumbs,
				back:
					typeof parent?.to === "string"
						? { label: parent.label, to: parent.to }
						: null,
			};
		};
		if (
			activeTab.value === "general" ||
			activeTab.value === "providers" ||
			activeTab.value === "display" ||
			activeTab.value === "notifications"
		)
			return header([
				{ label: "System", to: "/system/overview" },
				{ label: "Settings" },
			]);
		if (activeTab.value === "projects") {
			const agent =
				(typeof route.query.agent === "string" && route.query.agent) ||
				draft.value.agents[0]?.name ||
				"";
			const project =
				typeof route.query.project === "string" ? route.query.project : "";
			const crumbs: SettingsCrumb[] = agent
				? [
						{
							label: "Code Loop",
							to: `/agents/${encodeURIComponent(agent)}/projects`,
						},
					]
				: [{ label: "Code Loop" }];
			if (agent && project)
				crumbs.push({ label: project, to: projectPath(agent, project) });
			return header([...crumbs, { label: "Settings" }]);
		}
		if (activeTab.value !== "agents")
			return header([
				{ label: "System", to: "/system/overview" },
				{ label: systemTabLabels[activeTab.value] },
			]);
		const agent = draft.value.agents[selectedAgentIdx.value];
		if (!agent || route.path === "/agents")
			return header([{ label: "Agents" }]);
		const name = agent.name || "New agent";
		const agentCrumb: SettingsCrumb = agent.name
			? {
					label: name,
					to: agentHome(selectedAgentRouteId()),
				}
			: { label: name };
		if (tasksRoot.value)
			return header([agentCrumb, { label: "Scheduled Tasks" }]);
		if (selectedAgentSubtab.value === "channels" && selectedChannel.value) {
			const param = route.params.channel;
			const channel =
				typeof param === "string" ? param : channelName(selectedChannel.value);
			return header([
				agentCrumb,
				{
					label: "Channels",
					to: agentPagePath(selectedAgentRouteId(), "channels"),
				},
				{
					label: channelName(selectedChannel.value),
					to: channelPath(selectedAgentRouteId(), channel),
				},
				{ label: "Settings" },
			]);
		}
		if (selectedAgentSubtab.value === "tasks" && selectedTask.value) {
			const task =
				typeof route.query.task === "string"
					? route.query.task
					: selectedTask.value.name;
			return header([
				agentCrumb,
				{
					label: "Scheduled Tasks",
					to: agentPagePath(selectedAgentRouteId(), "tasks"),
				},
				{
					label: selectedTask.value.name || task,
					to: taskSessionPath(selectedAgentRouteId(), task),
				},
				{ label: "Settings" },
			]);
		}
		// A section of Agent Settings sits under the page it scrolls in.
		if (selectedAgentSubtab.value === "permissions")
			return header([
				agentCrumb,
				{
					label: "Agent Settings",
					to: agentPagePath(selectedAgentRouteId(), "settings"),
				},
				{ label: "Permissions" },
			]);
		return header([
			agentCrumb,
			{ label: agentSubtabLabels[selectedAgentSubtab.value] },
		]);
	},
);

/**
 * The Files page is a full-page editor below the shared page header, which
 * names the open file from the route and switches between files (#1063).
 */
const isAgentFilesPage = computed(
	() =>
		activeTab.value === "agents" &&
		selectedAgentSubtab.value === "files" &&
		selectedAgentIdx.value < draft.value.agents.length,
);
// The open file, read without creating the agent's editor state.
const agentFileSelected = computed(
	() =>
		agentFileEditorState.value[
			draft.value.agents[selectedAgentIdx.value]?.name ?? ""
		]?.selectedFile ?? "",
);
const AGENT_FILE_HINT =
	"Files at the agent's root. AGENTS.md, SYSTEM.md, MEMORY.md, and RULES.md are built in and cannot be renamed or deleted.";

const selectedAgentAsSingletonList = computed(() =>
	selectedAgentIdx.value < draft.value.agents.length
		? [
				{
					agent: draft.value.agents[selectedAgentIdx.value],
					i: selectedAgentIdx.value,
				},
			]
		: [],
);

const concurrencyInput = ref("");
const serverPortInput = ref("");
const cdpPortInput = ref("");
// Invalid numeric input is reported inline and blocks Save instead of being
// saved as the default (#2915).
const generalFieldErrors = computed(() =>
	validateGeneralFields({
		concurrency: concurrencyInput.value,
		serverPort: serverPortInput.value,
		cdpPort: cdpPortInput.value,
	}),
);
let saveSuccessTimer: ReturnType<typeof setTimeout> | null = null;
// The draft as last loaded or saved; reactive so the dirty flag follows saves.
const lastSavedSnapshot = ref("");

const execShellPlaceholder = computed(() => {
	switch (hostGoos.value) {
		case "windows":
			return "powershell.exe -NoProfile -Command";
		case "darwin":
			return "/bin/zsh -lc";
		case "linux":
			return "/bin/bash -lc";
		default:
			return "/bin/sh -lc";
	}
});

const sessionAgent = ref("");
const sessions = ref<SessionRow[]>([]);
const sessionLoading = ref(false);

watch(sessionAgent, (val) => {
	if (val) loadSessions();
	else sessions.value = [];
});
const removeTarget = ref<SessionRow | null>(null);
// Chats the server will not delete, such as Main Chat, are cleared instead.
const removeKind = ref<"remove" | "clear">("remove");
const removeTargetOpen = ref(false);
function askRemoveSession(s: SessionRow) {
	removeKind.value = s.deletable ? "remove" : "clear";
	removeTarget.value = s;
	removeTargetOpen.value = true;
}

const {
	oauthBusy,
	anthropicUrl,
	anthropicCode,
	openAIUrl,
	openAICallbackUrl,
	openAIRemainingSeconds,
	openAITimedOut,
	geminiUrl,
	geminiCallbackUrl,
	geminiRemainingSeconds,
	geminiTimedOut,
	copilotUserCode,
	copilotVerifyUrl,
	clearOAuthState,
	startAnthropic: authStartAnthropic,
	completeAnthropic: authCompleteAnthropic,
	startOpenAI: authStartOpenAI,
	completeOpenAI: authCompleteOpenAI,
	startGemini: authStartGemini,
	completeGemini: authCompleteGemini,
	startCopilot: authStartCopilot,
	completeCopilot: authCompleteCopilot,
} = useProviderAuth(callTool);
const providerAddSelection = ref("");
const providerApiKeyValue = ref("");
const providerBaseURIValue = ref("");
const providerRemoveToken = ref(false);
const secretName = ref("");
const secretValue = ref("");

const configuredProviders = computed(() => {
	const entries: Array<{
		key: string;
		provider: string;
		providerLabel: string;
		authType: "oauth" | "apikey" | "endpoint";
		baseURI?: string;
		hasAPIKey?: boolean;
		oauthStatus?: OAuthStatus;
	}> = [];
	for (const p of KNOWN_PROVIDERS) {
		const hasOAuth = credentials.value.includes(`${p.authId}:oauth`);
		const hasAPIKey = credentials.value.includes(`${p.authId}:default`);
		const providerConfig = draft.value.models.providers?.[p.id];
		const baseURI = providerConfig?.base_uri?.trim() ?? "";
		if (p.requiresBaseURI && providerConfig) {
			entries.push({
				key: `${p.id}:endpoint`,
				provider: p.id,
				providerLabel: p.label,
				authType: "endpoint",
				baseURI,
				hasAPIKey,
			});
			continue;
		}
		if (p.hasOAuth && hasOAuth) {
			entries.push({
				key: `${p.authId}:oauth`,
				provider: p.id,
				providerLabel: p.label,
				authType: "oauth",
				oauthStatus: oauthStatuses.value[`${p.authId}:oauth`] ?? "unknown",
			});
		}
		if (p.hasApiKey && hasAPIKey) {
			entries.push({
				key: `${p.authId}:default`,
				provider: p.id,
				providerLabel: p.label,
				authType: "apikey",
			});
		}
	}
	return entries;
});

const availableProviderOptions = computed(() => {
	const options: Array<{ key: string; label: string; provider: string }> = [];
	for (const p of KNOWN_PROVIDERS) {
		if (p.requiresBaseURI) {
			options.push({
				key: `${p.id}:endpoint`,
				label: `${p.label} (Endpoint)`,
				provider: p.id,
			});
			continue;
		}
		if (p.hasOAuth && !credentials.value.includes(`${p.authId}:oauth`)) {
			options.push({
				key: `${p.authId}:oauth`,
				label: `${p.label} (OAuth)`,
				provider: p.id,
			});
		}
		if (p.hasApiKey && !credentials.value.includes(`${p.authId}:default`)) {
			options.push({
				key: `${p.authId}:apikey`,
				label: `${p.label} (API Key)`,
				provider: p.id,
			});
		}
	}
	return options;
});

watch(providerAddSelection, (selection) => {
	const provider = selection.replace(/:(apikey|oauth|endpoint)$/, "");
	const meta = KNOWN_PROVIDERS.find(
		(p) => p.id === provider || p.authId === provider,
	);
	providerApiKeyValue.value = "";
	providerRemoveToken.value = false;
	if (!selection.endsWith(":endpoint") || !meta) {
		providerBaseURIValue.value = "";
		return;
	}
	providerBaseURIValue.value =
		draft.value.models.providers?.[meta.id]?.base_uri?.trim() ??
		meta.baseURIPlaceholder ??
		"";
});

const extraSecrets = computed(() =>
	credentials.value.filter((cred) => !PROVIDER_CREDENTIAL_KEYS.has(cred)),
);

const webSearchSecretOptions = computed(() =>
	extraSecrets.value.filter((cred) => !cred.endsWith(":oauth")),
);

const webSearchSecretModalOpen = ref(false);
const webSearchSecretModalName = ref("");
const webSearchSecretModalValue = ref("");
const webSearchSecretModalError = ref("");
const webSearchSecretModalSaving = ref(false);
const secretModalTitle = ref("Add New Secret");
const secretModalDescription = ref(
	"Store a Brave Search API key and select it for web search.",
);
const secretModalNamePlaceholder = ref("brave_search_api_key");
const secretModalValueLabel = ref("API key");
const secretModalValuePlaceholder = ref("BSA...");
let secretModalOnSave: ((name: string) => void) | null = null;

function generatedWebSearchSecretName(): string {
	const base = "brave_search_api_key";
	const existing = new Set(webSearchSecretOptions.value);
	if (!existing.has(base)) {
		return base;
	}
	let suffix = 2;
	while (existing.has(`${base}_${suffix}`)) {
		suffix += 1;
	}
	return `${base}_${suffix}`;
}

function generatedChannelSecretName(
	channelType: string,
	field: "token" | "url",
): string {
	const base =
		channelType === "slack"
			? field === "url"
				? "slack_app_token"
				: "slack_bot_token"
			: "discord_bot_token";
	const existing = new Set(webSearchSecretOptions.value);
	if (!existing.has(base)) {
		return base;
	}
	let suffix = 2;
	while (existing.has(`${base}_${suffix}`)) {
		suffix += 1;
	}
	return `${base}_${suffix}`;
}

function openSecretModal(options: {
	name: string;
	title: string;
	description: string;
	valueLabel: string;
	valuePlaceholder: string;
	onSave: (name: string) => void;
}) {
	webSearchSecretModalName.value = options.name;
	webSearchSecretModalValue.value = "";
	webSearchSecretModalError.value = "";
	secretModalTitle.value = options.title;
	secretModalDescription.value = options.description;
	secretModalNamePlaceholder.value = options.name;
	secretModalValueLabel.value = options.valueLabel;
	secretModalValuePlaceholder.value = options.valuePlaceholder;
	secretModalOnSave = options.onSave;
	webSearchSecretModalOpen.value = true;
}

function openWebSearchSecretModal() {
	openSecretModal({
		name: generatedWebSearchSecretName(),
		title: "Add New Secret",
		description: "Store a Brave Search API key and select it for web search.",
		valueLabel: "API key",
		valuePlaceholder: "BSA...",
		onSave: (name: string) => {
			webSearchSecretRef.value = `auth:${name}`;
		},
	});
}

function closeWebSearchSecretModal() {
	webSearchSecretModalOpen.value = false;
	webSearchSecretModalValue.value = "";
	webSearchSecretModalError.value = "";
	secretModalOnSave = null;
}

const webSearchSecretRef = computed({
	get(): string {
		return draft.value.search.web.brave_api_key?.trim() ?? "";
	},
	set(value: string) {
		draft.value.search.web.brave_api_key = value;
	},
});

function openChannelTokenSecretModal(
	channel: AgentChannel,
	field: "token" | "url",
) {
	const isSlackAppToken = channel.type === "slack" && field === "url";
	const isSlackBotToken = channel.type === "slack" && field === "token";
	openSecretModal({
		name: generatedChannelSecretName(channel.type, field),
		title: "Add New Secret",
		description: isSlackAppToken
			? "Store a Slack app-level Socket Mode token and select it for this channel."
			: isSlackBotToken
				? "Store a Slack bot token and select it for this channel."
				: "Store a Discord bot token and select it for this channel.",
		valueLabel: isSlackAppToken ? "App-level token" : "Bot token",
		valuePlaceholder: isSlackAppToken
			? "xapp-..."
			: channel.type === "slack"
				? "xoxb-..."
				: "Discord bot token",
		onSave: (name: string) => {
			if (field === "url") {
				channel.url = `auth:${name}`;
				return;
			}
			channel.token = `auth:${name}`;
		},
	});
}

const availableTools = ref<MCPToolInfo[]>([]);
const installedSkills = ref<InstalledSkill[]>([]);
const skillsLoading = ref(false);
const toolInspectionModal = ref<ToolInspectionModalState | null>(null);

const toolGroupEntries = computed((): [string, MCPToolInfo[]][] => {
	return groupTools(availableTools.value);
});

const availableToolNames = computed(() =>
	availableTools.value
		.map((tool) => tool.name)
		.sort((a, b) => a.localeCompare(b)),
);
const hasDraftChanges = computed(() => {
	if (loading.value) return false;
	return normalizedDraftSnapshot() !== lastSavedSnapshot.value;
});

const PERMISSION_PRESET_OPTIONS: Array<{
	value: PermissionsPreset;
	label: string;
	description: string;
}> = [
	{
		value: "full",
		label: "Full",
		description: "No preset cap. Any tool group may be enabled.",
	},
	{
		value: "standard",
		label: "Standard",
		description: "Blocks agent, auth, exec, file, and server tool groups.",
	},
	{
		value: "minimal",
		label: "Minimal",
		description: "Also blocks browser, skills, and usage on top of standard.",
	},
];

function agentPermissionsPreset(agent: AgentEntry): PermissionsPreset {
	return normalizePermissionsPreset(agent.permissions?.preset);
}

function sanitizeAgentToolSelections(agent: AgentEntry) {
	const preset = agentPermissionsPreset(agent);
	if (agent.permissions) {
		agent.permissions.preset =
			preset === "standard" ? undefined : agentPermissionsPreset(agent);
		// Only clamp a set restriction; an unset one stays unrestricted.
		if (agent.permissions.tools) {
			agent.permissions.tools = clampToolNamesForPreset(
				preset,
				agent.permissions.tools,
			);
		}
		agent.permissions.disabled_tools = clampToolNamesForPreset(
			preset,
			agent.permissions.disabled_tools,
		);
		// The CLI's built-in tools require the full preset (#3596).
		if (preset !== "full") agent.permissions.cli_builtin_tools = undefined;
	}
	for (const channel of agent.channels ?? []) {
		channel.disabled_tools = clampToolNamesForPreset(
			preset,
			channel.disabled_tools,
		);
		for (const entry of channel.allow_from ?? []) {
			// An empty restriction means "no tools", so only clamp a set one
			// and never turn an unset one into an empty (restricted) list.
			if (entry.restrict_tools) {
				entry.restrict_tools = clampToolNamesForPreset(
					preset,
					entry.restrict_tools,
				);
			}
		}
	}
}

function updateAgentPermissionsPreset(agent: AgentEntry, value: unknown) {
	const preset = normalizePermissionsPreset(
		typeof value === "string" ? value : undefined,
	);
	agent.permissions = {
		...(agent.permissions ?? {}),
		preset: preset === "standard" ? undefined : preset,
	};
	sanitizeAgentToolSelections(agent);
}

function setAgentCLIBuiltinTools(agent: AgentEntry, enabled: boolean) {
	agent.permissions = {
		...(agent.permissions ?? {}),
		cli_builtin_tools:
			enabled && agentPermissionsPreset(agent) === "full" ? true : undefined,
	};
}

function isAgentToolAccessible(agent: AgentEntry, toolName: string): boolean {
	return isToolAccessibleForPreset(agentPermissionsPreset(agent), toolName);
}

function isAgentCategoryAccessible(
	agent: AgentEntry,
	category: string,
): boolean {
	return isToolGroupAccessibleForPreset(
		agentPermissionsPreset(agent),
		category,
	);
}

function availableToolsForAgent(agent: AgentEntry): MCPToolInfo[] {
	return availableTools.value.filter((tool) =>
		isAgentToolAccessible(agent, tool.name),
	);
}

function availableToolNamesForAgent(agent: AgentEntry): string[] {
	return availableToolNames.value.filter((name) =>
		isAgentToolAccessible(agent, name),
	);
}

function availableToolNamesForResolution(): string[] {
	return availableTools.value.map((tool) => tool.name);
}

function agentToolResolution(agent: AgentEntry): ResolvedToolPermissions {
	return resolveToolPermissions({
		preset: agentPermissionsPreset(agent),
		availableTools: availableToolNamesForResolution(),
		agentTools: agent.permissions?.tools,
		agentDisabledTools: agent.permissions?.disabled_tools,
	});
}

function channelToolResolution(
	agent: AgentEntry,
	channel: AgentChannel,
): ResolvedToolPermissions {
	return resolveToolPermissions({
		preset: agentPermissionsPreset(agent),
		availableTools: availableToolNamesForResolution(),
		agentTools: agent.permissions?.tools,
		agentDisabledTools: agent.permissions?.disabled_tools,
		overrideDisabledTools: channel.disabled_tools,
	});
}

function entryToolResolution(
	agent: AgentEntry,
	channel: AgentChannel,
	entry: AllowFromEntry,
): ResolvedToolPermissions {
	return resolveToolPermissions({
		preset: agentPermissionsPreset(agent),
		availableTools: availableToolNamesForResolution(),
		agentTools: agent.permissions?.tools,
		agentDisabledTools: agent.permissions?.disabled_tools,
		overrideRestrictTools: entry.restrict_tools,
		overrideDisabledTools: channel.disabled_tools,
	});
}

function agentInspectionTitle(agent: AgentEntry, agentIndex: number): string {
	return `Agent: ${agent.name || `Agent ${agentIndex + 1}`}`;
}

function channelInspectionTitle(
	agent: AgentEntry,
	agentIndex: number,
	channel: AgentChannel,
	channelIndex: number,
): string {
	return `${agentInspectionTitle(agent, agentIndex)} / ${channel.type} ${channelIndex + 1}`;
}

function entryInspectionTitle(
	agent: AgentEntry,
	agentIndex: number,
	channel: AgentChannel,
	channelIndex: number,
	entry: AllowFromEntry,
	entryIndex: number,
): string {
	return `${channelInspectionTitle(agent, agentIndex, channel, channelIndex)} / ${entry.from || `Entry ${entryIndex + 1}`}`;
}

function openToolInspectionModal(
	title: string,
	resolution: ResolvedToolPermissions,
) {
	toolInspectionModal.value = { title, resolution };
}

function closeToolInspectionModal() {
	toolInspectionModal.value = null;
}

const toolInspectionOutput = computed(() =>
	toolInspectionModal.value
		? JSON.stringify(toolInspectionModal.value.resolution, null, 2)
		: "",
);
watch(activeTab, (tab) => {
	if (tab === "agents") {
		void preloadAgentFiles();
	}
	if (tab === "skills" && !installedSkills.value.length) {
		void loadInstalledSkills();
	}
	if (tab === "sessions" && sessionAgent.value) {
		void loadSessions();
	}
});

interface AgentFileEditorState {
	files: string[];
	selectedFile: string;
	/** The file being read from disk, if any. */
	opening: string;
	content: string;
	/** The open file's content as last read from or saved to disk. */
	savedContent: string;
	/** The open file is not UTF-8 text, so it is neither shown nor saved. */
	notText: boolean;
	loaded: boolean;
	loading: boolean;
	saving: boolean;
	syncing: boolean;
	saveFlash: boolean;
	error: string;
}
const agentFileEditorState = ref<Record<string, AgentFileEditorState>>({});
const agentFileSaveTimers: Record<string, ReturnType<typeof setTimeout>> = {};

// Every Settings page shares this view, which keeps the draft and each
// agent's open file across them, so only leaving the view asks about unsaved
// settings, and only leaving the view or opening another of the agent's files
// asks about an edited file.
// The Scheduled Tasks root page has no Save, so going there from a task's
// editor leaves its edits.
const staysInSettings: KeepsEdits = (to, from) =>
	to.meta.view === "settings" &&
	from.meta.view === "settings" &&
	!(to.params.subtab === "tasks" && !to.query.task);
useUnsavedChanges(hasDraftChanges, { keeps: staysInSettings });
function agentFileDirty(state: AgentFileEditorState): boolean {
	return !!state.selectedFile && state.content !== state.savedContent;
}
useUnsavedChanges(
	() => Object.values(agentFileEditorState.value).some(agentFileDirty),
	{
		keeps: (to, from) => {
			if (!staysInSettings(to, from)) return false;
			const file = to.query.file;
			if (to.params.subtab !== "files" || typeof file !== "string") return true;
			const state = agentFileEditorState.value[String(to.params.agent)];
			return !state || !agentFileDirty(state) || state.selectedFile === file;
		},
	},
);

function getAgentFileState(agentName: string): AgentFileEditorState {
	if (!agentFileEditorState.value[agentName]) {
		agentFileEditorState.value[agentName] = {
			files: [],
			selectedFile: "",
			opening: "",
			content: "",
			savedContent: "",
			notText: false,
			loaded: false,
			loading: false,
			saving: false,
			syncing: false,
			saveFlash: false,
			error: "",
		};
	}
	return agentFileEditorState.value[agentName];
}

function flashAgentFileSave(agentName: string) {
	const state = getAgentFileState(agentName);
	state.saveFlash = true;
	if (agentFileSaveTimers[agentName])
		clearTimeout(agentFileSaveTimers[agentName]);
	agentFileSaveTimers[agentName] = setTimeout(() => {
		state.saveFlash = false;
		delete agentFileSaveTimers[agentName];
	}, 3200);
}

/** Empties the editor, so Save has no file to write to. */
function closeAgentFile(state: AgentFileEditorState) {
	state.selectedFile = "";
	state.opening = "";
	state.content = "";
	state.savedContent = "";
	state.notText = false;
}

/**
 * Reads a file into the editor. The previous file closes first, so its content
 * never sits under this file's name, and a read that another one replaced is
 * dropped.
 */
async function readAgentFile(agentName: string, file: string) {
	const state = getAgentFileState(agentName);
	state.error = "";
	if (file !== state.selectedFile) closeAgentFile(state);
	state.opening = file;
	try {
		const content = await callTool("agent_file_read", {
			agent: agentName,
			file,
		});
		if (state.opening !== file) return;
		state.content = content;
		state.savedContent = content;
		state.notText = false;
		state.selectedFile = file;
		state.opening = "";
	} catch (e) {
		if (state.opening !== file) return;
		closeAgentFile(state);
		if (!isNotTextError(e)) throw e;
		state.selectedFile = file;
		state.notText = true;
	}
}

/** The file the Files page names in its ?file, if it shows this agent. */
function routeAgentFile(agentName: string): string {
	const q = route.query.file;
	return selectedAgentSubtab.value === "files" &&
		draft.value.agents[selectedAgentIdx.value]?.name?.trim() === agentName &&
		typeof q === "string"
		? q
		: "";
}

/** The routed file when the agent's loaded list does not have it. */
const missingAgentFile = computed(() => {
	const agentName =
		draft.value.agents[selectedAgentIdx.value]?.name?.trim() ?? "";
	const state = agentFileEditorState.value[agentName];
	const wanted = routeAgentFile(agentName);
	return state?.loaded && !state.loading && !state.files.includes(wanted)
		? wanted
		: "";
});

/**
 * Opens the routed file, else keeps the open one, else opens the first on the
 * first load. A routed file that does not exist, or an open one that goes away
 * (renamed or deleted), leaves the editor empty rather than jumping to another
 * file.
 */
async function openAgentFile(agentName: string, reread = false) {
	const state = getAgentFileState(agentName);
	const wanted = routeAgentFile(agentName);
	const file = [
		wanted || state.selectedFile,
		wanted || state.loaded ? "" : state.files[0],
	].find((f) => f && state.files.includes(f));
	if (!file) {
		closeAgentFile(state);
		return;
	}
	if (!reread && state.loaded && file === state.selectedFile) return;
	const first = !state.loaded && !wanted && file !== state.selectedFile;
	await readAgentFile(agentName, file);
	// Name the default file in the URL so the sidebar marks it open.
	const path = agentFilePath(agentName, file);
	if (first && route.path === path.path && !route.query.file)
		void router.replace(path);
}

/** Loads the agent's file list; `reread` also re-reads the open file. */
async function loadAgentFiles(agentName: string, reread = false) {
	if (!agentName) return;
	const state = getAgentFileState(agentName);
	state.loading = true;
	state.error = "";
	try {
		state.files = await agentFilesStore.load(agentName);
		try {
			await openAgentFile(agentName, reread);
		} finally {
			state.loaded = true;
		}
	} catch (e) {
		state.error = e instanceof Error ? e.message : String(e);
	} finally {
		state.loading = false;
	}
}

// The sidebar adds, renames and deletes files; follow its list.
watch(
	() => {
		const name = draft.value.agents[selectedAgentIdx.value]?.name?.trim() ?? "";
		return [name, agentFilesStore.files(name).join("\n")] as const;
	},
	([agentName]) => {
		if (!agentName) return;
		const state = getAgentFileState(agentName);
		const listed = agentFilesStore.files(agentName);
		if (listed.join("\n") === state.files.join("\n")) return;
		state.files = [...listed];
		if (state.loaded && !state.loading) void openAgentFile(agentName);
	},
);

// Picking a file in the sidebar routes to it. A routed file the list lacks may
// be new on disk, so the list reloads before the page calls it missing.
watch(
	() => {
		const name = draft.value.agents[selectedAgentIdx.value]?.name?.trim() ?? "";
		return [name, routeAgentFile(name)] as const;
	},
	([agentName, wanted]) => {
		if (!agentName || !wanted) return;
		const state = getAgentFileState(agentName);
		// The first list load opens the routed file itself.
		if (!state.loaded && !state.files.length) return;
		if (wanted === state.selectedFile || wanted === state.opening) return;
		if (state.files.includes(wanted)) {
			void selectAgentFile(agentName, wanted);
			return;
		}
		closeAgentFile(state);
		void loadAgentFiles(agentName);
	},
);

function moveAgentFileState(previousName: string, nextName: string) {
	if (!previousName || !nextName || previousName === nextName) return;
	const previousState = agentFileEditorState.value[previousName];
	if (!previousState || agentFileEditorState.value[nextName]) return;
	agentFileEditorState.value[nextName] = {
		...previousState,
		loaded: false,
	};
	delete agentFileEditorState.value[previousName];
}

async function ensureSelectedAgentFilesLoaded() {
	if (activeTab.value !== "agents" || selectedAgentSubtab.value !== "files") {
		return;
	}
	const agentName =
		draft.value.agents[selectedAgentIdx.value]?.name?.trim() ?? "";
	if (!agentName) return;
	const state = getAgentFileState(agentName);
	if (state.loading || state.loaded) return;
	await loadAgentFiles(agentName);
}

watch(
	() => draft.value.agents.map((agent) => agent.name),
	(nextNames, previousNames = []) => {
		for (let i = 0; i < nextNames.length; i += 1) {
			const nextName = nextNames[i]?.trim() ?? "";
			const previousName = previousNames[i]?.trim() ?? "";
			if (nextName && previousName && nextName !== previousName) {
				moveAgentFileState(previousName, nextName);
			}
		}
	},
);

watch(
	[
		activeTab,
		selectedAgentSubtab,
		selectedAgentIdx,
		() => draft.value.agents[selectedAgentIdx.value]?.name,
	],
	() => {
		void ensureSelectedAgentFilesLoaded();
	},
);

async function selectAgentFile(agentName: string, file: string) {
	if (!agentName) return;
	const state = getAgentFileState(agentName);
	state.loading = true;
	state.error = "";
	try {
		await readAgentFile(agentName, file);
	} catch (e) {
		state.error = e instanceof Error ? e.message : String(e);
	} finally {
		state.loading = false;
	}
}

async function saveAgentFile(agentName: string) {
	if (!agentName) return;
	const state = getAgentFileState(agentName);
	if (!state.selectedFile || state.notText || state.saving) return;
	const file = state.selectedFile;
	state.error = "";
	try {
		await writeOpenAgentFile(agentName, state.savedContent);
	} catch (e) {
		const message = e instanceof Error ? e.message : String(e);
		// The prompt acts on the open file, so it is only for this one.
		if (
			state.selectedFile === file &&
			message.includes("changed since it was last read")
		)
			overwritePrompt.value = { agent: agentName, file };
		else state.error = message;
	}
}

/** Writes the open file; with `previous`, only if the file still holds it. */
async function writeOpenAgentFile(agentName: string, previous?: string) {
	const state = getAgentFileState(agentName);
	const { selectedFile: file, content } = state;
	state.saving = true;
	try {
		await callTool("agent_file_write", {
			agent: agentName,
			file,
			content,
			...(previous === undefined ? {} : { previous }),
		});
		// Edits typed, or another file opened, during the save are not saved.
		if (state.selectedFile === file) state.savedContent = content;
		flashAgentFileSave(agentName);
	} finally {
		state.saving = false;
	}
}

/** Save's question when the open file changed on disk since it was loaded. */
const overwritePrompt = ref<{ agent: string; file: string } | null>(null);

async function overwriteAgentFile() {
	if (overwritePrompt.value)
		await writeOpenAgentFile(overwritePrompt.value.agent);
}

async function reloadChangedFile() {
	if (overwritePrompt.value)
		await loadAgentFiles(overwritePrompt.value.agent, true);
}

async function syncAgentTemplates(agentName: string) {
	if (!agentName) return;
	const state = getAgentFileState(agentName);
	state.syncing = true;
	state.error = "";
	try {
		await agentFilesStore.syncTemplates(agentName);
		await loadAgentFiles(agentName);
		flashHeaderNotice(`Templates synced for ${agentName}`);
	} catch (e) {
		state.error = e instanceof Error ? e.message : String(e);
	} finally {
		state.syncing = false;
	}
}

/** Refresh's question before it replaces unsaved edits to an agent's file. */
const discardPrompt = ref<{ agent: string; file: string } | null>(null);

/** The file bar's Refresh: reloads the list and the open file from disk,
 * asking before it replaces unsaved edits. Declining keeps the edits and
 * reloads only the list. */
async function refreshAgentFiles(agentName: string) {
	const state = getAgentFileState(agentName);
	if (agentFileDirty(state)) {
		discardPrompt.value = { agent: agentName, file: state.selectedFile };
		return;
	}
	await loadAgentFiles(agentName, true);
}

async function discardAndReload() {
	if (discardPrompt.value)
		await loadAgentFiles(discardPrompt.value.agent, true);
}

async function keepEditsAndReload() {
	const prompt = discardPrompt.value;
	discardPrompt.value = null;
	if (prompt) await loadAgentFiles(prompt.agent, false);
}

async function preloadAgentFiles() {
	await Promise.all(
		(draft.value.agents ?? [])
			.map((agent) => agent.name.trim())
			.filter(Boolean)
			.map((agentName) => loadAgentFiles(agentName)),
	);
}

onMounted(async () => {
	connectWs();
	window.addEventListener("keydown", onWindowKeydown);
	// Credentials (and the provider probing behind them) load beside the
	// config, not after it, so neither waits on the other (#897).
	await Promise.all([loadConfig(), refreshCredentials()]);
	if (
		activeTab.value === "sessions" &&
		!sessionAgent.value &&
		draft.value.agents.length > 0
	) {
		sessionAgent.value = draft.value.agents[0].name;
	}
});

onUnmounted(() => {
	clearTimeout(wsReconnectTimer);
	const socket = settingsWs;
	settingsWs = null;
	socket?.close();
	window.removeEventListener("keydown", onWindowKeydown);
	if (saveSuccessTimer) {
		clearTimeout(saveSuccessTimer);
		saveSuccessTimer = null;
	}
});

function onWindowKeydown(event: KeyboardEvent) {
	if (event.key === "Escape") {
		if (toolInspectionModal.value) {
			closeToolInspectionModal();
		}
		return;
	}
	if (!(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== "s") {
		return;
	}
	event.preventDefault();
	if (
		loading.value ||
		saving.value ||
		reverting.value ||
		!hasDraftChanges.value
	) {
		return;
	}
	void saveAll();
}

function emptyConfig(): AppConfig {
	return {
		server: {
			port: 0,
			tls: { cert: "", key: "" },
			external_access: false,
			no_tls: false,
			auto_update: true,
		},
		agents: [],
		models: { providers: {}, defaults: { model: "", fallbacks: [] } },
		browser: { binary: "", cdp_port: 0, reuse_tabs: true },
		search: { web: { brave_api_key: "" } },
		scheduler: { concurrency: "", precompute_tasks: true },
		skills: {},
	};
}

function hydrateDraftConfig(config: AppConfig): AppConfig {
	const hydrated = JSON.parse(JSON.stringify(config)) as AppConfig;
	if (hydrated.scheduler.precompute_tasks === undefined) {
		hydrated.scheduler.precompute_tasks = true;
	}
	if (hydrated.browser.reuse_tabs === undefined) {
		hydrated.browser.reuse_tabs = true;
	}
	// Unset means on, as on the server.
	if (hydrated.server.auto_update === undefined) {
		hydrated.server.auto_update = true;
	}
	hydrated.approval = {
		mode: hydrated.approval?.mode ?? "",
		chat: hydrated.approval?.chat ?? "",
	};
	hydrated.agents.forEach((agent) => {
		sanitizeAgentToolSelections(agent);
		(agent.channels ?? []).forEach((ch) => {
			if (ch.enabled === undefined) ch.enabled = true;
			if (ch.show_typing === undefined) ch.show_typing = true;
			if (ch.reply_to_replies === undefined) ch.reply_to_replies = true;
			if (ch.react_to_emoji === undefined) ch.react_to_emoji = true;
			if (ch.send_read_receipts === undefined) ch.send_read_receipts = true;
			(ch.allow_from ?? []).forEach((entry) => {
				if (entry.enabled === undefined) entry.enabled = true;
				// Absent means false, matching the server default.
				if (entry.respond_to_mentions === undefined) {
					entry.respond_to_mentions = false;
				}
			});
		});
		(agent.tasks ?? []).forEach((task) => {
			if (task.enabled === undefined) task.enabled = true;
			if (!task.target) task.target = "";
		});
	});
	return hydrated;
}

function digitsOnly(value: string): string {
	return value.replace(/\D+/g, "");
}

function normalizePortValue(value: string): number {
	if (!value) return 0;
	const parsed = Number.parseInt(value, 10);
	if (Number.isNaN(parsed) || parsed < 1 || parsed > 65535) return 0;
	return parsed;
}

function updateServerPortInput(event: Event) {
	const input = event.target as HTMLInputElement;
	const nextValue = digitsOnly(input.value);
	serverPortInput.value = nextValue;
	draft.value.server.port = normalizePortValue(nextValue);
	if (input.value !== nextValue) {
		input.value = nextValue;
	}
}

function updateCDPPortInput(event: Event) {
	const input = event.target as HTMLInputElement;
	const nextValue = digitsOnly(input.value);
	cdpPortInput.value = nextValue;
	draft.value.browser.cdp_port = normalizePortValue(nextValue);
	if (input.value !== nextValue) {
		input.value = nextValue;
	}
}

// loadConfig gates the page on the config alone: the tool list and
// installed skills load beside it, and agent files after it, each with its
// own loading state, so the forms appear as soon as the config does (#897).
async function loadConfig() {
	loading.value = true;
	errorMessage.value = "";
	okMessage.value = "";
	// Fetch the available tool list once so the permissions UI can render.
	if (!availableTools.value.length) {
		void listTools()
			.catch(() => [])
			.then((tools) => {
				availableTools.value = tools;
			});
	}
	void loadInstalledSkills();
	try {
		await store.fetchConfig();
		const cfg = hydrateDraftConfig(store.config ?? emptyConfig());
		draft.value = cfg;
		slackWorkspaceBrowsers.value = {};
		serverPortInput.value = cfg.server.port > 0 ? String(cfg.server.port) : "";
		cdpPortInput.value =
			cfg.browser.cdp_port > 0 ? String(cfg.browser.cdp_port) : "";
		concurrencyInput.value = cfg.scheduler.concurrency
			? String(cfg.scheduler.concurrency)
			: "";

		if (!draft.value.agents.length) {
			await importAgents();
		}

		// Re-resolve agent index now that agents are loaded from config.
		if (route.params.agent) {
			selectedAgentIdx.value = agentIdxFromParam(route.params.agent as string);
		}

		if (!sessionAgent.value && draft.value.agents.length) {
			sessionAgent.value = draft.value.agents[0].name;
		}
		if (activeTab.value === "agents") {
			void preloadAgentFiles();
		}
		lastSavedSnapshot.value = normalizedDraftSnapshot();
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	} finally {
		loading.value = false;
		resolveAgentsIndex();
	}
}

async function loadInstalledSkills() {
	skillsLoading.value = true;
	try {
		const raw = await callTool("skills_list");
		installedSkills.value = safeJsonParse<InstalledSkill[]>(raw, []);
	} catch {
		installedSkills.value = [];
	} finally {
		skillsLoading.value = false;
	}
}

function skillConfig(name: string): SkillConfig {
	if (!draft.value.skills[name]) {
		draft.value.skills[name] = { settings: {} };
	}
	if (!draft.value.skills[name].settings) {
		draft.value.skills[name].settings = {};
	}
	return draft.value.skills[name];
}

function skillSettingEntries(
	skill: InstalledSkill,
): Array<[string, SkillSettingSchema]> {
	return Object.entries(skill.settings_schema?.properties ?? {});
}

function skillSettingInputKind(schema: SkillSettingSchema): "string" | "array" {
	return schema.type === "array" ? "array" : "string";
}

function skillSettingLabel(key: string, schema: SkillSettingSchema): string {
	return schema.title || key.replaceAll("_", " ");
}

function skillSettingPlaceholder(schema: SkillSettingSchema): string {
	return schema.placeholder || "";
}

function skillStringSetting(name: string, key: string): string {
	const value = skillConfig(name).settings?.[key];
	return typeof value === "string" ? value : "";
}

function setSkillStringSetting(name: string, key: string, event: Event) {
	const value = (event.target as HTMLInputElement).value.trim();
	const settings = { ...(skillConfig(name).settings ?? {}) };
	if (value) {
		settings[key] = value;
	} else {
		delete settings[key];
	}
	skillConfig(name).settings = settings;
}

function skillArraySetting(name: string, key: string): string {
	const value = skillConfig(name).settings?.[key];
	return Array.isArray(value)
		? value
				.filter((item): item is string => typeof item === "string")
				.join(", ")
		: "";
}

function setSkillArraySetting(name: string, key: string, event: Event) {
	const values = (event.target as HTMLInputElement).value
		.split(",")
		.map((value) => value.trim())
		.filter(Boolean);
	const settings = { ...(skillConfig(name).settings ?? {}) };
	if (values.length) {
		settings[key] = values;
	} else {
		delete settings[key];
	}
	skillConfig(name).settings = settings;
}

function addAgent() {
	const agent: AgentEntry = {
		name: "",
		model: "",
		memory: "",
		rules: "",
		fallbacks: [],
		channels: [],
		tasks: [],
	};
	draft.value.agents.push(agent);
	selectedAgentSubtab.value = "general";
	selectedAgentIdx.value = draft.value.agents.length - 1;
	void router.replace(agentRoutePath(selectedAgentIdx.value, "general"));
}

const removeAgentTarget = ref<number | null>(null);
const removeAgentOpen = ref(false);
const removeAgentData = ref(true);

function removeAgent(index: number) {
	removeAgentTarget.value = index;
	removeAgentData.value = true;
	removeAgentOpen.value = true;
}

// Removing an agent saves straight away, so deleting its data happens with
// it; an agent that was never saved only leaves the draft.
async function confirmRemoveAgent() {
	const index = removeAgentTarget.value;
	if (index === null) return;
	await deleteAgentEntry(index, removeAgentData.value);
	removeAgentTarget.value = null;
	if (!draft.value.agents.length) {
		void router.replace("/agents");
		return;
	}
	const next = Math.min(
		selectedAgentIdx.value,
		Math.max(0, draft.value.agents.length - 1),
	);
	if (next !== selectedAgentIdx.value) {
		selectedAgentIdx.value = next;
	} else {
		// Index unchanged but the agent at this slot may have changed; update URL.
		void router.replace(agentRoutePath(next, selectedAgentSubtab.value));
	}
}

// The saved agent a draft entry stands for, as its index in the saved
// config, or -1 for an agent that was never saved. A draft entry whose name
// was edited but not saved (#3620) keeps its place: the draft lists the saved
// agents in their saved order, with new agents after them, so it is the saved
// agent at the same index, unless that agent's name is still in the draft.
function savedAgentIndex(saved: AppConfig, index: number): number {
	const name = draft.value.agents[index]?.name;
	const byName = name ? saved.agents.findIndex((a) => a.name === name) : -1;
	if (byName >= 0) return byName;
	const atIndex = saved.agents[index];
	if (!atIndex) return -1;
	return draft.value.agents.some((a) => a.name === atIndex.name) ? -1 : index;
}

/** The saved name of the agent at index in the draft, or "" if never saved. */
function savedAgentName(index: number): string {
	if (!lastSavedSnapshot.value) return "";
	const saved = JSON.parse(lastSavedSnapshot.value) as AppConfig;
	return saved.agents[savedAgentIndex(saved, index)]?.name ?? "";
}

// System → Settings' Agents list renames and deletes an agent straight away.
// Only that change is saved; other unsaved edits stay in the draft. An agent
// that was never saved only changes in the draft.
async function saveAgentListChange(
	index: number,
	change: (agents: AgentEntry[], idx: number) => void,
	deleteData: (savedName: string) => DataOwner[] = () => [],
	renamedAgents: (savedName: string) => AgentRename[] = () => [],
) {
	const saved = JSON.parse(lastSavedSnapshot.value) as AppConfig;
	const idx = savedAgentIndex(saved, index);
	if (idx < 0) return;
	const savedName = saved.agents[idx].name;
	change(saved.agents, idx);
	await store.saveConfig(
		saved,
		deleteData(savedName),
		renamedAgents(savedName),
	);
	lastSavedSnapshot.value = JSON.stringify(saved);
}

async function renameAgentEntry(index: number, name: string) {
	const entry = draft.value.agents[index];
	if (!entry) return;
	// Name the rename so the agent's data moves with it (#3619).
	await saveAgentListChange(
		index,
		(agents, idx) => {
			agents[idx].name = name;
		},
		() => [],
		(savedName) => (savedName ? [{ from: savedName, to: name }] : []),
	);
	entry.name = name;
}

/** Deletes an agent, and its data directory when deleteData is set. */
async function deleteAgentEntry(index: number, deleteData = false) {
	const entry = draft.value.agents[index];
	if (!entry) return;
	await saveAgentListChange(
		index,
		(agents, idx) => {
			agents.splice(idx, 1);
		},
		(savedName) =>
			deleteData && savedName ? [{ kind: "agent", name: savedName }] : [],
	);
	draft.value.agents.splice(index, 1);
}

function onAgentNameChange(agentEntry: AgentEntry) {
	if (agentEntry.name) {
		void loadAgentFiles(agentEntry.name);
	}
}

function onTaskNameFocus() {
	editingTaskOriginalName.value = selectedTask?.value?.name ?? null;
	renameTaskError.value = null;
}

async function onTaskNameBlur() {
	if (!editingTaskOriginalName.value) return;
	const oldName = editingTaskOriginalName.value;
	editingTaskOriginalName.value = null;
	const newName = selectedTask?.value?.name ?? "";
	if (newName === oldName) return;
	renamingTask.value = true;
	try {
		const agentName = draft.value.agents[selectedAgentIdx.value]?.name ?? "";
		if (!agentName) throw new Error("agent name required to rename task");
		await callTool("config_task_rename", {
			agent: agentName,
			task: oldName,
			new_name: newName,
		});
		await loadConfig();
		if (route.query.task === oldName)
			await router.replace(agentTaskPath(agentName, newName));
	} catch (e) {
		renameTaskError.value = e instanceof Error ? e.message : String(e);
		// revert on error
		if (selectedTask?.value) selectedTask.value.name = oldName;
	} finally {
		renamingTask.value = false;
	}
}

async function moveTaskToFile(
	agentIndex: number,
	taskIndex: number,
	agentName: string,
	taskName: string,
) {
	errorMessage.value = "";
	okMessage.value = "";
	try {
		const result = await callTool("config_task_move_to_file", {
			agent: agentName,
			task: taskName,
		});
		// Keep the task visible in the UI but mark it as coming from a file so
		// it renders as `tasks/<name>.md` instead of disappearing until reload.
		const taskObj = draft.value?.agents?.[agentIndex]?.tasks?.[taskIndex];
		if (taskObj) {
			// Try to parse a returned path (e.g. "tasks/foo.md") from the tool result.
			let parsed: string | null = null;
			if (typeof result === "string") {
				const m = result.match(/tasks\/[^\s]+\.md/);
				if (m?.[0]) parsed = m[0];
			}
			if (parsed) {
				taskObj.file = parsed;
			} else {
				// Fallback: sanitize the taskName or task.name and guess a filename.
				const src = (taskName || taskObj.name || "task").toLowerCase();
				const base = src
					.replace(/[^a-z0-9-_]+/g, "-")
					.replace(/-+/g, "-")
					.replace(/(^-|-$)/g, "");
				taskObj.file = `tasks/${base || "task"}.md`;
			}
			taskObj.from_file = true;
		}
		okMessage.value = result;
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

function channelPrimaryLabel(ch: AgentChannel): string {
	switch (ch.type) {
		case "slack":
			return "Primary Slack Sender ID (optional)";
		case "signal":
			return "Primary Signal Sender ID (optional)";
		case "discord":
			return "Primary Discord Sender ID (optional)";
		default:
			return "Primary Sender ID (optional)";
	}
}

function channelPrimaryPlaceholder(ch: AgentChannel): string {
	switch (ch.type) {
		case "slack":
			return "e.g. U0123456789";
		case "signal":
			return "e.g. +15551234567";
		case "discord":
			return "e.g. 123456789012345678";
		default:
			return "Enter a user ID";
	}
}

function channelPrimaryHelp(ch: AgentChannel): string {
	switch (ch.type) {
		case "slack":
			return "Messages from this Slack sender ID will be marked as coming from the primary person in history/context.";
		case "signal":
			return "Messages from this Signal sender ID will be marked as coming from the primary person in history/context.";
		case "discord":
			return "Messages from this Discord sender ID will be marked as coming from the primary person in history/context.";
		default:
			return "Messages from this sender ID will be marked as coming from the primary person in history/context.";
	}
}

function selectedTaskTarget(task: AgentTask): string {
	return parseTaskChannelValue(task.target).target;
}

function setSelectedTaskTarget(task: AgentTask, value: string) {
	const selection = parseTaskChannelValue(task.target).selection;
	if (selection === "session") task.target = `session:${value.trim()}`;
	else if (selection === "codeloop") task.target = value.trim();
}

function slackVisibleChannels(
	agentIndex: number,
	channelIndex: number,
): SlackWorkspaceChannelOption[] {
	return (
		slackWorkspaceState(agentIndex, channelIndex).result?.channels ?? []
	).filter((channel) => !channel.is_archived);
}

/**
 * Where a task's output can go besides nowhere: a session, or one of the
 * agent's channels by name, which delivers into that channel's session.
 */
function configuredTaskChannelOptions(agent: AgentEntry): TaskChannelOption[] {
	return [
		{ value: "session", label: "Session" },
		{ value: "codeloop", label: "Code Loop job" },
		...NOTIFY_TARGET_OPTIONS,
		...(agent.channels ?? [])
			.filter((ch) => !!ch.type && !!ch.id)
			.map((ch) => ({
				value: channelTarget(channelName(ch)),
				label: `Channel: ${channelName(ch)}`,
			})),
	];
}

/** A task target's picker selection, and the session it names if any. */
function parseTaskChannelValue(target?: string): {
	selection: string;
	target: string;
} {
	const raw = (target ?? "").trim();
	if (raw.startsWith("session:"))
		return { selection: "session", target: raw.slice("session:".length) };
	if (isCodeLoopTarget(raw)) return { selection: "codeloop", target: raw };
	if (isNotifyTarget(raw)) return { selection: raw.toLowerCase(), target: "" };
	const name = channelTargetName(raw);
	if (name) return { selection: channelTarget(name), target: "" };
	return { selection: "", target: "" };
}

function taskChannelSelection(task: AgentTask): string {
	return parseTaskChannelValue(task.target).selection;
}

function isChannelEnabled(channel: AgentChannel): boolean {
	return channel.enabled !== false;
}

function isAllowFromEnabled(entry: AllowFromEntry): boolean {
	return entry.enabled !== false;
}

function isTaskEnabled(task: AgentTask): boolean {
	return task.enabled !== false;
}

// Toggle the currently-selected task's enabled state. Using selectedAgentIdx/selectedTaskIdx
// ensures we mutate the task object directly on the reactive draft structure.

function setSelectedTaskEnabled(val: boolean) {
	const agent = draft.value.agents[selectedAgentIdx.value];
	const idx = selectedTaskIdx.value ?? -1;
	if (!agent || idx < 0 || idx >= (agent.tasks?.length ?? 0)) return;
	const task = agent.tasks[idx];
	task.enabled = val;
}

function setChannelEnabled(channel: AgentChannel, val: boolean) {
	channel.enabled = val;
}

function setAllowFromEnabled(entry: AllowFromEntry, val: boolean) {
	entry.enabled = val;
}

function taskDefinedIn(task: AgentTask | null): string {
	if (!task) return "";
	if (task.file && String(task.file).trim()) return String(task.file);
	// If task is marked as coming from a file but no explicit file path is present,
	// try to infer from the task name; otherwise it's in aviary.yaml
	if (task.from_file) {
		const name = (task.name || "").trim();
		if (name) return `tasks/${name.replace(/[^a-z0-9-_]+/gi, "-")}.md`;
		return "tasks/*.md";
	}
	return "aviary.yaml";
}

function statusBadgeClass(enabled: boolean): string {
	return enabled
		? "rounded-full bg-emerald-100 px-2 py-1 text-[11px] font-semibold uppercase tracking-wide text-emerald-700 dark:bg-emerald-950 dark:text-emerald-300"
		: "rounded-full bg-gray-200 px-2 py-1 text-[11px] font-semibold uppercase tracking-wide text-gray-600 dark:bg-gray-800 dark:text-gray-300";
}

function channelTypeLabel(channel: AgentChannel): string {
	switch ((channel.type || "").toLowerCase()) {
		case "slack":
			return "Slack";
		case "discord":
			return "Discord";
		case "signal":
			return "Signal";
		default:
			return channel.type || "Channel";
	}
}

function channelTypeIconClass(channel: AgentChannel, selected = false): string {
	const enabled = isChannelEnabled(channel);
	if (selected) {
		return enabled
			? "inline-flex items-center justify-center text-white dark:text-white"
			: "inline-flex items-center justify-center text-gray-500 dark:text-gray-400";
	}
	return enabled
		? "inline-flex items-center justify-center text-blue-700 dark:text-blue-300"
		: "inline-flex items-center justify-center text-gray-500 dark:text-gray-400";
}

function channelListButtonClass(
	channel: AgentChannel,
	selected: boolean,
): string {
	if (selected) {
		return isChannelEnabled(channel)
			? "bg-gray-900 text-white dark:bg-gray-700 dark:text-white"
			: "bg-gray-100 text-gray-500 ring-1 ring-inset ring-gray-300 dark:bg-gray-900 dark:text-gray-400 dark:ring-gray-700";
	}
	return isChannelEnabled(channel)
		? "text-gray-700 hover:bg-gray-100 dark:text-gray-300 dark:hover:bg-gray-800"
		: "text-gray-400 hover:bg-gray-50 dark:text-gray-500 dark:hover:bg-gray-900";
}

function channelCardClass(channel: AgentChannel): string {
	return isChannelEnabled(channel)
		? "border-gray-200 bg-white dark:border-gray-700 dark:bg-gray-900"
		: "border-gray-300 bg-gray-50 opacity-75 dark:border-gray-700 dark:bg-gray-950";
}

function allowFromCardClass(entry: AllowFromEntry): string {
	return isAllowFromEnabled(entry)
		? "border-gray-100 bg-white dark:border-gray-800 dark:bg-gray-900"
		: "border-gray-200 bg-gray-50 opacity-75 dark:border-gray-800 dark:bg-gray-950";
}

function setTaskChannelSelection(task: AgentTask, selection: string) {
	const parsed = parseTaskChannelValue(task.target);
	if (selection === "session") task.target = `session:${parsed.target}`;
	else if (selection === "codeloop")
		task.target =
			parsed.selection === "codeloop" ? parsed.target : CODELOOP_TARGET_PREFIX;
	else task.target = selection;
}

async function browseSlackChannels(
	agentIndex: number,
	channelIndex: number,
	channel: AgentChannel,
) {
	const state = slackWorkspaceState(agentIndex, channelIndex);
	const token = channel.token ?? "";
	state.loading = true;
	state.error = "";
	state.token = token;
	try {
		const raw = await callTool("slack_channels_list", { bot_token: token });
		if (state.token !== token || (channel.token ?? "") !== token) return;
		state.result = safeJsonParse<SlackWorkspaceBrowseResult>(raw, {
			channels: [],
		});
		if (!Array.isArray(state.result.channels)) {
			state.result.channels = [];
		}
	} catch (error) {
		if (state.token !== token || (channel.token ?? "") !== token) return;
		state.result = null;
		state.error = error instanceof Error ? error.message : String(error);
	} finally {
		state.loading = false;
	}
}

function addAllowFrom(agentIndex: number, chIndex: number) {
	const ch = draft.value.agents[agentIndex].channels[chIndex];
	if (!Array.isArray(ch.allow_from)) {
		ch.allow_from = [];
	}
	ch.allow_from.push({ enabled: true, from: "", respond_to_mentions: true });
}

function removeAllowFrom(
	agentIndex: number,
	chIndex: number,
	entryIndex: number,
) {
	draft.value.agents[agentIndex].channels[chIndex].allow_from?.splice(
		entryIndex,
		1,
	);
}

function entryMentionPrefixes(entry: AllowFromEntry): string {
	return (entry.mention_prefixes ?? []).join(", ");
}

function setEntryMentionPrefixes(entry: AllowFromEntry, event: Event) {
	entry.mention_prefixes = (event.target as HTMLInputElement).value
		.split(",")
		.map((v) => v.trim())
		.filter(Boolean);
}

function entryExcludePrefixes(entry: AllowFromEntry): string {
	return (entry.exclude_prefixes ?? []).join(", ");
}

function setEntryExcludePrefixes(entry: AllowFromEntry, event: Event) {
	entry.exclude_prefixes = (event.target as HTMLInputElement).value
		.split(",")
		.map((v) => v.trim())
		.filter(Boolean);
}

// An entry is restricted whenever restrict_tools is set, including when it is
// empty: an empty restriction allows no tools rather than every tool.
function hasEntryToolRestriction(entry: AllowFromEntry): boolean {
	return Array.isArray(entry.restrict_tools);
}

function setEntryToolRestriction(entry: AllowFromEntry, restricted: boolean) {
	if (restricted) {
		const agent = draft.value.agents.find((candidate) =>
			candidate.channels?.some((channel) =>
				channel.allow_from?.includes(entry),
			),
		);
		entry.restrict_tools = agent
			? availableToolsForAgent(agent).map((t) => t.name)
			: availableTools.value.map((t) => t.name);
	} else {
		entry.restrict_tools = undefined;
	}
}

function isEntryToolEnabled(entry: AllowFromEntry, toolName: string): boolean {
	if (!hasEntryToolRestriction(entry)) return true;
	const agent = draft.value.agents.find((candidate) =>
		candidate.channels?.some((channel) => channel.allow_from?.includes(entry)),
	);
	if (agent && !isAgentToolAccessible(agent, toolName)) return false;
	return entry.restrict_tools?.includes(toolName) ?? false;
}

function toggleEntryTool(
	entry: AllowFromEntry,
	toolName: string,
	enabled: boolean,
) {
	const agent = draft.value.agents.find((candidate) =>
		candidate.channels?.some((channel) => channel.allow_from?.includes(entry)),
	);
	if (agent && !isAgentToolAccessible(agent, toolName)) return;
	if (!entry.restrict_tools) entry.restrict_tools = [];
	const idx = entry.restrict_tools.indexOf(toolName);
	if (enabled && idx === -1) {
		entry.restrict_tools.push(toolName);
	} else if (!enabled && idx !== -1) {
		entry.restrict_tools.splice(idx, 1);
	}
}

function isEntryCategoryFullyEnabled(
	entry: AllowFromEntry,
	cat: string,
): boolean {
	const catTools = availableTools.value.filter(
		(t) => toolCategory(t.name) === cat,
	);
	const agent = draft.value.agents.find((candidate) =>
		candidate.channels?.some((channel) => channel.allow_from?.includes(entry)),
	);
	const accessibleTools = agent
		? catTools.filter((tool) => isAgentToolAccessible(agent, tool.name))
		: catTools;
	if (!accessibleTools.length) return false;
	return accessibleTools.every((t) => isEntryToolEnabled(entry, t.name));
}

function isEntryCategoryPartiallyEnabled(
	entry: AllowFromEntry,
	cat: string,
): boolean {
	const catTools = availableTools.value.filter(
		(t) => toolCategory(t.name) === cat,
	);
	const agent = draft.value.agents.find((candidate) =>
		candidate.channels?.some((channel) => channel.allow_from?.includes(entry)),
	);
	const accessibleTools = agent
		? catTools.filter((tool) => isAgentToolAccessible(agent, tool.name))
		: catTools;
	const enabledCount = accessibleTools.filter((t) =>
		isEntryToolEnabled(entry, t.name),
	).length;
	return enabledCount > 0 && enabledCount < accessibleTools.length;
}

function toggleEntryCategory(
	entry: AllowFromEntry,
	cat: string,
	enabled: boolean,
) {
	const catTools = availableTools.value.filter(
		(t) => toolCategory(t.name) === cat,
	);
	const agent = draft.value.agents.find((candidate) =>
		candidate.channels?.some((channel) => channel.allow_from?.includes(entry)),
	);
	for (const t of catTools) {
		if (agent && !isAgentToolAccessible(agent, t.name)) continue;
		toggleEntryTool(entry, t.name, enabled);
	}
}

// An agent is restricted whenever its tools list is set, including when it is
// empty, so deselecting the last tool keeps Restrict tools on instead of
// silently granting every tool (#3597). Save is blocked until a tool is chosen.
function hasToolRestriction(agent: AgentEntry): boolean {
	return Array.isArray(agent.permissions?.tools);
}

function agentToolRestrictionError(agent: AgentEntry): string | null {
	return toolRestrictionError(agent.permissions);
}

function agentFilesystemAllowedPaths(agent: AgentEntry): string {
	return (agent.permissions?.filesystem?.allowed_paths ?? []).join("\n");
}

function setAgentFilesystemAllowedPaths(agent: AgentEntry, event: Event) {
	const value = (event.target as HTMLTextAreaElement).value;
	const allowed_paths = value
		.split(/\r?\n/)
		.map((v) => v.trim())
		.filter(Boolean);
	agent.permissions = {
		...(agent.permissions ?? {}),
		filesystem: allowed_paths.length ? { allowed_paths } : undefined,
	};
}

function agentExecAllowedCommands(agent: AgentEntry): string {
	return (agent.permissions?.exec?.allowed_commands ?? []).join("\n");
}

function setAgentExecAllowedCommands(agent: AgentEntry, event: Event) {
	const value = (event.target as HTMLTextAreaElement).value;
	const allowed_commands = value
		.split(/\r?\n/)
		.map((v) => v.trim())
		.filter(Boolean);
	const currentExec = agent.permissions?.exec;
	const nextExec =
		allowed_commands.length ||
		currentExec?.shell_interpolate ||
		(currentExec?.shell ?? "").trim()
			? {
					allowed_commands: allowed_commands.length
						? allowed_commands
						: undefined,
					shell_interpolate: currentExec?.shell_interpolate ? true : undefined,
					shell: (currentExec?.shell ?? "").trim() || undefined,
				}
			: undefined;
	agent.permissions = {
		...(agent.permissions ?? {}),
		exec: nextExec,
	};
}

function setAgentExecShellInterpolate(agent: AgentEntry, enabled: boolean) {
	const currentExec = agent.permissions?.exec;
	const nextExec =
		(currentExec?.allowed_commands?.length ?? 0) > 0 ||
		enabled ||
		(currentExec?.shell ?? "").trim()
			? {
					allowed_commands: currentExec?.allowed_commands,
					shell_interpolate: enabled ? true : undefined,
					shell: (currentExec?.shell ?? "").trim() || undefined,
				}
			: undefined;
	agent.permissions = {
		...(agent.permissions ?? {}),
		exec: nextExec,
	};
}

function setAgentExecShell(agent: AgentEntry, event: Event) {
	const shell = (event.target as HTMLInputElement).value.trim();
	const currentExec = agent.permissions?.exec;
	const nextExec =
		(currentExec?.allowed_commands?.length ?? 0) > 0 ||
		currentExec?.shell_interpolate ||
		shell
			? {
					allowed_commands: currentExec?.allowed_commands,
					shell_interpolate: currentExec?.shell_interpolate ? true : undefined,
					shell: shell || undefined,
				}
			: undefined;
	agent.permissions = {
		...(agent.permissions ?? {}),
		exec: nextExec,
	};
}

function setToolRestriction(agent: AgentEntry, restricted: boolean) {
	if (restricted) {
		// Start with all tools selected so nothing breaks immediately.
		agent.permissions = {
			...(agent.permissions ?? {}),
			tools: availableToolsForAgent(agent).map((t) => t.name),
		};
	} else {
		if (!agent.permissions) return;
		agent.permissions = {
			...agent.permissions,
			tools: undefined,
		};
	}
}

function isToolEnabled(agent: AgentEntry, toolName: string): boolean {
	if (!hasToolRestriction(agent)) return true;
	if (!isAgentToolAccessible(agent, toolName)) return false;
	return agent.permissions?.tools?.includes(toolName) ?? false;
}

function toggleTool(agent: AgentEntry, toolName: string, enabled: boolean) {
	if (!isAgentToolAccessible(agent, toolName)) return;
	if (!agent.permissions) agent.permissions = { tools: [] };
	if (!agent.permissions.tools) agent.permissions.tools = [];
	const idx = agent.permissions.tools.indexOf(toolName);
	if (enabled && idx === -1) {
		agent.permissions.tools.push(toolName);
	} else if (!enabled && idx !== -1) {
		agent.permissions.tools.splice(idx, 1);
	}
}

function isCategoryFullyEnabled(agent: AgentEntry, cat: string): boolean {
	const catTools = availableTools.value.filter(
		(t) => toolCategory(t.name) === cat,
	);
	const accessibleTools = catTools.filter((tool) =>
		isAgentToolAccessible(agent, tool.name),
	);
	if (!accessibleTools.length) return false;
	return accessibleTools.every((t) => isToolEnabled(agent, t.name));
}

function isCategoryPartiallyEnabled(agent: AgentEntry, cat: string): boolean {
	const catTools = availableTools.value.filter(
		(t) => toolCategory(t.name) === cat,
	);
	const accessibleTools = catTools.filter((tool) =>
		isAgentToolAccessible(agent, tool.name),
	);
	const enabledCount = accessibleTools.filter((t) =>
		isToolEnabled(agent, t.name),
	).length;
	return enabledCount > 0 && enabledCount < accessibleTools.length;
}

function toggleCategory(agent: AgentEntry, cat: string, enabled: boolean) {
	const catTools = availableTools.value.filter(
		(t) => toolCategory(t.name) === cat,
	);
	for (const t of catTools) {
		if (!isAgentToolAccessible(agent, t.name)) continue;
		toggleTool(agent, t.name, enabled);
	}
}

async function importAgents() {
	try {
		const raw = await callTool("agent_list");
		const agents = safeJsonParse<RuntimeAgent[]>(raw, []);
		if (!agents.length) return;
		draft.value.agents = agents.map((agent) => ({
			name: agent.name ?? "",
			model: agent.model ?? "",
			memory: "",
			fallbacks: agent.fallbacks ?? [],
			channels: [],
			tasks: [],
		}));
		if (!sessionAgent.value && draft.value.agents.length) {
			sessionAgent.value = draft.value.agents[0].name;
		}
	} catch {
		// best-effort import
	}
}

function normalizedDraftConfig(): AppConfig {
	const normalized = JSON.parse(JSON.stringify(draft.value)) as AppConfig;

	const conc = concurrencyInput.value.trim();
	if (!conc || conc.toLowerCase() === "auto") {
		normalized.scheduler.concurrency = "";
	} else {
		// Invalid input stays as typed so the server rejects it rather than
		// saving it as "auto"; saveAll blocks it before then.
		normalized.scheduler.concurrency = /^\d+$/.test(conc) ? Number(conc) : conc;
	}
	normalized.scheduler.precompute_tasks =
		normalized.scheduler.precompute_tasks === false ? false : undefined;
	normalized.browser.reuse_tabs =
		normalized.browser.reuse_tabs === false ? false : undefined;
	normalized.server.auto_update =
		normalized.server.auto_update === false ? false : undefined;
	normalized.server.disable_token_auth =
		normalized.server.disable_token_auth === true ? true : undefined;
	const approval = {
		mode: normalized.approval?.mode || undefined,
		chat: normalized.approval?.chat || undefined,
	};
	normalized.approval = approval.mode || approval.chat ? approval : undefined;
	normalized.projects =
		normalized.projects && Object.keys(normalized.projects).length
			? normalized.projects
			: undefined;

	normalized.search = {
		web: {
			brave_api_key:
				(normalized.search?.web?.brave_api_key ?? "").trim() || undefined,
		},
	};

	for (const agent of normalized.agents ?? []) {
		sanitizeAgentToolSelections(agent);
	}

	normalized.agents = (normalized.agents ?? []).map((agent) => ({
		...agent,
		name: (agent.name ?? "").trim(),
		model: normalizedModelList(agent.model),
		memory: (agent.memory ?? "").trim(),
		rules: (agent.rules ?? "").trim() || undefined,
		fallbacks: (agent.fallbacks ?? []).map((v) => v.trim()).filter(Boolean),
		channels: (agent.channels ?? []).map((ch) => ({
			...ch,
			enabled: ch.enabled === false ? false : undefined,
			type: (ch.type ?? "").trim(),
			token: (ch.token ?? "").trim() || undefined,
			id: (ch.id ?? "").trim() || undefined,
			url: (ch.url ?? "").trim() || undefined,
			deliver_to: (ch.deliver_to ?? "").trim() || undefined,
			model: (ch.model ?? "").trim() || undefined,
			fallbacks: (ch.fallbacks ?? []).map((v) => v.trim()).filter(Boolean),
			disabled_tools: (ch.disabled_tools ?? [])
				.map((v) => v.trim())
				.filter(Boolean),
			show_typing: ch.show_typing === false ? false : undefined,
			separate_top_level_sessions:
				ch.separate_top_level_sessions === true ? true : undefined,
			reply_to_replies: ch.reply_to_replies === false ? false : undefined,
			react_to_emoji: ch.react_to_emoji === false ? false : undefined,
			send_read_receipts: ch.send_read_receipts === false ? false : undefined,
			group_chat_history:
				ch.group_chat_history && ch.group_chat_history !== 0
					? ch.group_chat_history
					: undefined,
			allow_from: (ch.allow_from ?? []).map((entry) => ({
				...entry,
				enabled: entry.enabled === false ? false : undefined,
				from: (entry.from ?? "").trim(),
				allowed_groups: (entry.allowed_groups ?? "").trim() || undefined,
				model: (entry.model ?? "").trim() || undefined,
				fallbacks: (entry.fallbacks ?? []).map((v) => v.trim()).filter(Boolean),
				mention_prefixes: (entry.mention_prefixes ?? [])
					.map((v) => v.trim())
					.filter(Boolean),
				exclude_prefixes: (entry.exclude_prefixes ?? [])
					.map((v) => v.trim())
					.filter(Boolean),
				restrict_tools: entry.restrict_tools
					?.map((v) => v.trim())
					.filter(Boolean),
				mention_prefix_group_only:
					entry.mention_prefix_group_only === false ? false : undefined,
			})),
		})),
		tasks: (agent.tasks ?? []).map((task) => ({
			...task,
			enabled: task.enabled === false ? false : undefined,
			name: (task.name ?? "").trim(),
			type: agentTaskType(task.type),
			prompt: task.prompt ?? "",
			// project belongs to project tasks only, model to them and workflows.
			project:
				agentTaskType(task.type) === "project"
					? (task.project ?? "").trim() || undefined
					: undefined,
			model:
				agentTaskType(task.type) === "project" || isWorkflow(task)
					? normalizedModelList(task.model) || undefined
					: undefined,
			schedule: (task.schedule ?? "").trim(),
			watch: (task.watch ?? "").trim(),
			start_at: (task.start_at ?? "").trim(),
			target: (task.target ?? "").trim(),
			run_once: Boolean(task.run_once),
		})),
		projects: agent.projects?.length ? agent.projects : undefined,
		permissions:
			agent.permissions?.cli_builtin_tools === true ||
			(agent.permissions?.tools?.length ?? 0) > 0 ||
			(agent.permissions?.disabled_tools?.length ?? 0) > 0 ||
			(agent.permissions?.filesystem?.allowed_paths?.length ?? 0) > 0 ||
			(agent.permissions?.exec?.allowed_commands?.length ?? 0) > 0 ||
			agent.permissions?.exec?.shell_interpolate ||
			(agent.permissions?.exec?.shell ?? "").trim() ||
			agentPermissionsPreset(agent) !== "standard"
				? {
						preset:
							agentPermissionsPreset(agent) === "standard"
								? undefined
								: agentPermissionsPreset(agent),
						cli_builtin_tools:
							agent.permissions?.cli_builtin_tools === true ? true : undefined,
						tools: hasToolRestriction(agent)
							? (agent.permissions?.tools ?? []).filter(Boolean)
							: undefined,
						disabled_tools: (agent.permissions?.disabled_tools ?? [])
							.map((v) => v.trim())
							.filter(Boolean),
						filesystem:
							(agent.permissions?.filesystem?.allowed_paths?.length ?? 0) > 0
								? {
										allowed_paths: (
											agent.permissions?.filesystem?.allowed_paths ?? []
										)
											.map((v) => v.trim())
											.filter(Boolean),
									}
								: undefined,
						exec:
							(agent.permissions?.exec?.allowed_commands?.length ?? 0) > 0 ||
							agent.permissions?.exec?.shell_interpolate ||
							(agent.permissions?.exec?.shell ?? "").trim()
								? {
										allowed_commands: (
											agent.permissions?.exec?.allowed_commands ?? []
										)
											.map((v) => v.trim())
											.filter(Boolean),
										shell_interpolate:
											agent.permissions?.exec?.shell_interpolate === true
												? true
												: undefined,
										shell:
											(agent.permissions?.exec?.shell ?? "").trim() ||
											undefined,
									}
								: undefined,
					}
				: undefined,
	}));
	const normalizedSkills: Record<string, SkillConfig> = {};
	for (const [name, skill] of Object.entries(normalized.skills ?? {}) as Array<
		[string, SkillConfig]
	>) {
		const nextSkill: SkillConfig = {
			enabled: Boolean(skill?.enabled),
			settings: Object.fromEntries(
				Object.entries(skill?.settings ?? {}).flatMap(([key, value]) => {
					if (typeof value === "string") {
						const trimmed = value.trim();
						return trimmed ? [[key, trimmed]] : [];
					}
					if (Array.isArray(value)) {
						const normalizedValues = value
							.filter((item): item is string => typeof item === "string")
							.map((item) => item.trim())
							.filter(Boolean);
						return normalizedValues.length ? [[key, normalizedValues]] : [];
					}
					return value == null ? [] : [[key, value]];
				}),
			),
		};
		if (nextSkill.enabled || Object.keys(nextSkill.settings ?? {}).length > 0) {
			normalizedSkills[name] = nextSkill;
		}
	}
	normalized.skills = normalizedSkills;
	return normalized;
}

function normalizedDraftSnapshot(): string {
	return JSON.stringify(normalizedDraftConfig());
}

function flashHeaderNotice(message: string) {
	headerNoticeText.value = message;
	saveSuccessVisible.value = true;
	if (saveSuccessTimer) {
		clearTimeout(saveSuccessTimer);
	}
	saveSuccessTimer = setTimeout(() => {
		saveSuccessVisible.value = false;
		saveSuccessTimer = null;
	}, 3200);
}
async function saveAll() {
	okMessage.value = "";
	const fieldError =
		firstGeneralFieldError(generalFieldErrors.value) ??
		firstChannelFieldError(draft.value.agents ?? []) ??
		firstAgentPermissionsError(draft.value.agents ?? []);
	if (fieldError) {
		errorMessage.value = `Settings not saved. ${fieldError}`;
		return;
	}
	saving.value = true;
	errorMessage.value = "";
	try {
		await persistDraftConfig();
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	} finally {
		saving.value = false;
	}
}

async function persistDraftConfig() {
	const normalized = normalizedDraftConfig();
	const snapshot = JSON.stringify(normalized);
	if (snapshot === lastSavedSnapshot.value) {
		okMessage.value = "Settings already up to date.";
		return;
	}

	// Name renamed agents so their data moves even when other settings
	// changed in the same save (#3619).
	const renames = lastSavedSnapshot.value
		? agentRenames(
				(JSON.parse(lastSavedSnapshot.value) as AppConfig).agents ?? [],
				normalized.agents ?? [],
			)
		: [];
	await store.saveConfig(normalized, [], renames);
	// The notice names the projects whose own settings changed (#2104).
	const notice = projectSaveNotice(
		lastSavedSnapshot.value ? JSON.parse(lastSavedSnapshot.value) : null,
		normalized,
	);
	lastSavedSnapshot.value = snapshot;
	draft.value = hydrateDraftConfig(normalized);
	serverPortInput.value =
		draft.value.server.port > 0 ? String(draft.value.server.port) : "";
	cdpPortInput.value =
		draft.value.browser.cdp_port > 0
			? String(draft.value.browser.cdp_port)
			: "";
	concurrencyInput.value = draft.value.scheduler.concurrency
		? String(draft.value.scheduler.concurrency)
		: "";
	revertAvailable.value = true;
	flashHeaderNotice(notice);
}

async function revertToLatestBackup() {
	if (loading.value || saving.value || reverting.value) return;
	reverting.value = true;
	errorMessage.value = "";
	okMessage.value = "";
	try {
		await callTool("config_restore_latest_backup");
		revertAvailable.value = false;
		await loadConfig();
		okMessage.value = "Settings reverted from latest backup.";
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	} finally {
		reverting.value = false;
	}
}

// Each loadSessions call takes the next number; only the latest call's
// response is shown, so a slow list for an agent switched away from cannot
// overwrite the current agent's sessions (#1673).
let sessionLoadSeq = 0;

async function loadSessions() {
	if (!sessionAgent.value) return;
	const seq = ++sessionLoadSeq;
	sessionLoading.value = true;
	errorMessage.value = "";
	try {
		const raw = await callTool("session_list", { agent: sessionAgent.value });
		if (seq !== sessionLoadSeq) return;
		sessions.value = safeJsonParse<SessionRow[]>(raw, []);
	} catch (e) {
		if (seq !== sessionLoadSeq) return;
		errorMessage.value = e instanceof Error ? e.message : String(e);
		sessions.value = [];
	} finally {
		if (seq === sessionLoadSeq) sessionLoading.value = false;
	}
}

async function createSession() {
	if (!sessionAgent.value) return;
	try {
		await callTool("session_create", { agent: sessionAgent.value });
		await loadSessions();
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

async function stopSession(sessionID: string) {
	try {
		await callTool("session_stop", {
			agent: sessionAgent.value,
			session_id: sessionID,
		});
		await loadSessions();
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

async function confirmRemoveSession() {
	const sess = removeTarget.value;
	if (!sess) return;
	try {
		if (removeKind.value === "clear") {
			await chatSessions.clear(sessionAgent.value, sess.id);
		} else {
			await callTool("session_remove", {
				agent: sessionAgent.value,
				session_id: sess.id,
			});
		}
	} finally {
		// Also after a failure, so a session already gone leaves the list.
		await loadSessions();
	}
}

function formatDate(value: string): string {
	if (!value) return "—";
	const date = new Date(value);
	if (Number.isNaN(date.getTime())) return value;
	return date.toLocaleString();
}

/** The latest of a session's message, clear, and creation times (#1669). */
function sessionActivityAt(s: SessionRow): string {
	let latest = "";
	let latestMs = Number.NEGATIVE_INFINITY;
	for (const value of [s.last_message_at, s.updated_at, s.created_at]) {
		const ms = value ? Date.parse(value) : Number.NaN;
		if (!Number.isNaN(ms) && ms > latestMs) {
			latest = value as string;
			latestMs = ms;
		}
	}
	return latest;
}

function formatCountdown(seconds: number | null): string {
	if (seconds == null) return "";
	const mins = Math.floor(seconds / 60);
	const secs = seconds % 60;
	return `${mins}:${String(secs).padStart(2, "0")}`;
}

async function addProviderApiKey() {
	const provider = providerAddSelection.value.replace(/:apikey$/, "");
	const key = `${provider}:default`;
	const val = providerApiKeyValue.value.trim();
	if (!provider || !val) return;
	errorMessage.value = "";
	try {
		await callTool("auth_set", { name: key, value: val });
		providerApiKeyValue.value = "";
		providerAddSelection.value = "";
		await refreshCredentials();
		okMessage.value = `${provider} API key stored.`;
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

// Providers & Authentication's endpoint Save and Remove save straight away.
// Only models.providers.<provider> is saved, on top of the last saved
// config; the same change is applied to the draft so other unsaved edits
// (such as the General tab's) stay pending.
async function saveProviderChange(
	provider: string,
	change: (current: ProviderConfig | undefined) => ProviderConfig | undefined,
) {
	const saved = (
		lastSavedSnapshot.value
			? JSON.parse(lastSavedSnapshot.value)
			: normalizedDraftConfig()
	) as AppConfig;
	saved.models.providers ??= {};
	const entry = change(saved.models.providers[provider]);
	if (entry) saved.models.providers[provider] = entry;
	else delete saved.models.providers[provider];
	await store.saveConfig(saved);
	lastSavedSnapshot.value = JSON.stringify(saved);
	draft.value.models.providers ??= {};
	if (entry) {
		draft.value.models.providers[provider] = JSON.parse(JSON.stringify(entry));
	} else {
		delete draft.value.models.providers[provider];
	}
}

async function addProviderEndpoint() {
	const provider = providerAddSelection.value.replace(/:endpoint$/, "");
	const meta = KNOWN_PROVIDERS.find(
		(p) => p.id === provider && p.requiresBaseURI,
	);
	const baseURI = providerBaseURIValue.value.trim();
	const token = providerApiKeyValue.value.trim();
	if (!meta) return;
	// A blank token field keeps the stored token; only the explicit
	// "Remove token" control deletes it.
	const keepToken =
		!token &&
		!providerRemoveToken.value &&
		!!meta.apiAuthKey &&
		credentials.value.includes(meta.apiAuthKey);
	errorMessage.value = "";
	const baseURIError = baseURI ? providerBaseURIError(baseURI) : null;
	if (baseURIError) {
		okMessage.value = "";
		errorMessage.value = baseURIError;
		return;
	}
	try {
		await saveProviderChange(provider, (current) => {
			if (!baseURI && !token && !keepToken) return undefined;
			let auth = "";
			if (keepToken) {
				auth = current?.auth || `auth:${meta.apiAuthKey}`;
			} else if (token && meta.apiAuthKey) {
				auth = `auth:${meta.apiAuthKey}`;
			}
			return {
				...(current ?? { auth: "" }),
				auth,
				base_uri: baseURI || undefined,
			};
		});
		if (meta.apiAuthKey && !keepToken) {
			if (token) {
				await callTool("auth_set", {
					name: meta.apiAuthKey,
					value: token,
				});
			} else {
				try {
					await callTool("auth_delete", { name: meta.apiAuthKey });
				} catch {
					// best effort; endpoint config still saved
				}
			}
		}
		const removedToken =
			!token &&
			providerRemoveToken.value &&
			!!meta.apiAuthKey &&
			credentials.value.includes(meta.apiAuthKey);
		providerAddSelection.value = "";
		providerApiKeyValue.value = "";
		providerBaseURIValue.value = "";
		providerRemoveToken.value = false;
		await refreshCredentials();
		okMessage.value = removedToken
			? `${meta.label} endpoint settings saved; bearer token removed.`
			: `${meta.label} endpoint settings saved.`;
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

async function addProviderOAuth() {
	if (!providerAddSelection.value) return;
	const authId = providerAddSelection.value.replace(/:oauth$/, "");
	const p = KNOWN_PROVIDERS.find((p) => p.authId === authId && p.hasOAuth);
	if (!p) return;
	oauthBusy.value = true;
	errorMessage.value = "";
	okMessage.value = "";
	try {
		if (p.id === "anthropic") {
			await startAnthropic();
			okMessage.value =
				"Anthropic authorization started. Open the link below, then paste the code to complete it.";
		} else if (p.id === "openai-codex") {
			await loginOpenAI();
			okMessage.value =
				"OpenAI Codex authorization started. Complete it using the URL shown below, then click Complete.";
		} else if (p.id === "google") {
			await loginGemini();
			okMessage.value =
				"Gemini authorization started. Complete it using the URL shown below, then click Complete. Google sign-in needs a Gemini Code Assist Enterprise account; with a personal Google account, use an API key or the agy CLI instead.";
		} else if (p.id === "github-copilot") {
			await startCopilot();
			return;
		}
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	} finally {
		oauthBusy.value = false;
	}
}

async function reauthorizeProvider(provider: string) {
	errorMessage.value = "";
	okMessage.value = "";
	oauthBusy.value = true;
	try {
		if (provider === "anthropic") {
			await startAnthropic();
			okMessage.value =
				"Anthropic re-authorization started. Open the link below, then paste the code to complete it.";
		} else if (provider === "openai" || provider === "openai-codex") {
			await loginOpenAI();
			okMessage.value =
				"OpenAI Codex re-authorization started. Complete it using the URL shown below, then click Complete.";
		} else if (provider === "google") {
			await loginGemini();
			okMessage.value =
				"Gemini re-authorization started. Complete it using the URL shown below, then click Complete.";
		} else if (provider === "github-copilot") {
			await startCopilot();
			return;
		}
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	} finally {
		oauthBusy.value = false;
	}
}

async function deleteProviderCredential(key: string) {
	errorMessage.value = "";
	try {
		// Clear any provider auth reference to this credential first, so the
		// saved config never points at a credential that no longer exists.
		const ref = `auth:${key}`;
		const next = JSON.parse(JSON.stringify(draft.value)) as AppConfig;
		const providers = next.models.providers ?? {};
		const referencing = Object.keys(providers).filter(
			(id) => providers[id]?.auth?.trim() === ref,
		);
		if (referencing.length > 0) {
			for (const id of referencing) {
				if (providers[id].base_uri?.trim()) {
					providers[id].auth = "";
				} else {
					delete providers[id];
				}
			}
			await store.saveConfig(next);
			draft.value = hydrateDraftConfig(next);
			lastSavedSnapshot.value = normalizedDraftSnapshot();
		}
		await callTool("auth_delete", { name: key });
		await refreshCredentials();
		okMessage.value = "Provider credential removed.";
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

async function deleteProviderConnection(provider: string) {
	errorMessage.value = "";
	try {
		const meta = KNOWN_PROVIDERS.find((p) => p.id === provider);
		await saveProviderChange(provider, () => undefined);
		if (meta?.apiAuthKey && credentials.value.includes(meta.apiAuthKey)) {
			try {
				await callTool("auth_delete", { name: meta.apiAuthKey });
			} catch {
				// best effort; config removal is the primary action
			}
		}
		await refreshCredentials();
		okMessage.value = "Provider connection removed.";
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

// Extra Secrets must not touch provider credentials: those names belong to
// the Providers table, where + Add provider stores them.
function reservedSecretError(name: string): string {
	return isProviderCredentialKey(name)
		? `"${name}" is reserved for provider credentials. Use + Add provider instead.`
		: "";
}

// Set while the confirm-overwrite dialog is open for an existing secret.
const secretOverwriteName = ref("");

async function addSecret() {
	const name = secretName.value
		.trim()
		.replace(/^auth:/, "")
		.trim();
	if (!name) return;
	errorMessage.value = reservedSecretError(name);
	if (errorMessage.value) return;
	if (credentials.value.includes(name)) {
		secretOverwriteName.value = name;
		return;
	}
	try {
		await storeSecret(name);
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

// Runs from the overwrite dialog, which shows a failure itself.
async function confirmOverwriteSecret() {
	await storeSecret(secretOverwriteName.value);
}

async function storeSecret(name: string) {
	errorMessage.value = "";
	await callTool("auth_set", { name, value: secretValue.value });
	secretName.value = "";
	secretValue.value = "";
	await refreshCredentials();
	okMessage.value = `Secret stored: ${name}`;
}

async function saveWebSearchSecret() {
	const name = webSearchSecretModalName.value
		.trim()
		.replace(/^auth:/, "")
		.trim();
	const value = webSearchSecretModalValue.value.trim();
	if (!name || !value) return;
	const reserved = credentials.value.includes(name)
		? `A secret named "${name}" already exists. Choose it from the list instead.`
		: reservedSecretError(name);
	if (reserved) {
		webSearchSecretModalError.value = reserved;
		return;
	}
	webSearchSecretModalSaving.value = true;
	webSearchSecretModalError.value = "";
	errorMessage.value = "";
	try {
		await callTool("auth_set", { name, value });
		await refreshCredentials();
		secretModalOnSave?.(name);
		closeWebSearchSecretModal();
		okMessage.value = `Secret stored: ${name}`;
	} catch (e) {
		const message = e instanceof Error ? e.message : String(e);
		webSearchSecretModalError.value = message;
		errorMessage.value = message;
	} finally {
		webSearchSecretModalSaving.value = false;
	}
}

async function deleteSecret(name: string) {
	errorMessage.value = "";
	try {
		await callTool("auth_delete", { name });
		await refreshCredentials();
		okMessage.value = `Secret deleted: ${name}`;
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

async function loginOpenAI() {
	errorMessage.value = "";
	okMessage.value = "";
	try {
		const parsed = await authStartOpenAI();
		okMessage.value = parsed.browser_opened
			? "OpenAI Codex authorization page opened. This callback stays available for 2 minutes."
			: parsed.browser_open_error ||
				"OpenAI Codex authorization started. This callback stays available for 2 minutes.";
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

async function loginGemini() {
	errorMessage.value = "";
	okMessage.value = "";
	try {
		const parsed = await authStartGemini();
		okMessage.value = parsed.browser_opened
			? "Gemini authorization page opened. This callback stays available for 2 minutes."
			: parsed.browser_open_error ||
				"Gemini authorization started. This callback stays available for 2 minutes.";
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

async function completeOpenAI() {
	errorMessage.value = "";
	okMessage.value = "";
	try {
		const text = await authCompleteOpenAI();
		clearOAuthState();
		providerAddSelection.value = "";
		okMessage.value = text || "OpenAI Codex OAuth completed.";
		await refreshCredentials();
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

async function completeGemini() {
	errorMessage.value = "";
	okMessage.value = "";
	try {
		const text = await authCompleteGemini();
		clearOAuthState();
		providerAddSelection.value = "";
		okMessage.value = text || "Gemini OAuth completed.";
		await refreshCredentials();
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

async function startCopilot() {
	errorMessage.value = "";
	okMessage.value = "";
	try {
		await authStartCopilot();
		okMessage.value =
			"GitHub Copilot step 2 is ready below. Open GitHub's device page, enter the one-time code there, then come back and click Complete.";
		await nextTick();
		document
			.getElementById("copilot-device-flow")
			?.scrollIntoView({ behavior: "smooth", block: "nearest" });
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

async function completeCopilot() {
	errorMessage.value = "";
	okMessage.value = "";
	try {
		const text = await authCompleteCopilot();
		copilotUserCode.value = "";
		copilotVerifyUrl.value = "";
		providerAddSelection.value = "";
		okMessage.value = text || "GitHub Copilot login completed.";
		await refreshCredentials();
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

async function startAnthropic() {
	errorMessage.value = "";
	okMessage.value = "";
	try {
		okMessage.value = await authStartAnthropic();
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

async function completeAnthropic() {
	if (!anthropicCode.value.trim()) return;
	errorMessage.value = "";
	okMessage.value = "";
	try {
		const text = await authCompleteAnthropic();
		anthropicCode.value = "";
		anthropicUrl.value = "";
		providerAddSelection.value = "";
		okMessage.value = text || "Anthropic OAuth completed.";
		await refreshCredentials();
	} catch (e) {
		errorMessage.value = e instanceof Error ? e.message : String(e);
	}
}

const settingsContext = proxyRefs({
	activeTab,
	approvalModes: APPROVAL_MODES,
	addAgent,
	deleteAgentEntry,
	renameAgentEntry,
	addAllowFrom,
	allowFromError,
	addProviderApiKey,
	addProviderEndpoint,
	addProviderOAuth,
	addSecret,
	confirmOverwriteSecret,
	secretOverwriteName,
	agentExecAllowedCommands,
	agentFileEditorState,
	agentFilesystemAllowedPaths,
	agentInspectionTitle,
	agentPermissionsPreset,
	agentToolResolution,
	allowFromCardClass,
	anthropicCode,
	anthropicUrl,
	availableModelOptions,
	availableProviderOptions,
	availableToolNamesForAgent,
	availableToolsForAgent,
	browseSlackChannels,
	cdpPortInput,
	channelCardClass,
	channelListButtonClass,
	channelInspectionTitle,
	channelPrimaryHelp,
	channelPrimaryLabel,
	channelPrimaryPlaceholder,
	channelTypeIconClass,
	channelTypeLabel,
	channelToolResolution,
	completeAnthropic,
	copilotUserCode,
	copilotVerifyUrl,
	completeGemini,
	completeOpenAI,
	completeCopilot,
	concurrencyInput,
	generalFieldErrors,
	groupChatHistoryError,
	configuredProviders,
	chatDisplayName,
	configuredTaskChannelOptions,
	createSession,
	previewTrigger,
	setTaskTrigger,
	taskTrigger,
	deleteProviderCredential,
	deleteProviderConnection,
	deleteSecret,
	draft,
	entryExcludePrefixes,
	entryInspectionTitle,
	entryMentionPrefixes,
	entryToolResolution,
	execShellPlaceholder,
	extraSecrets,
	geminiCallbackUrl,
	geminiUrl,
	geminiRemainingSeconds,
	geminiTimedOut,
	formatDate,
	formatCountdown,
	sessionActivityAt,
	getAgentFileState,
	missingAgentFile,
	hasEntryToolRestriction,
	hasToolRestriction,
	agentToolRestrictionError,
	installedSkills,
	isAgentCategoryAccessible,
	isAgentToolAccessible,
	isAllowFromEnabled,
	isCategoryFullyEnabled,
	isCategoryPartiallyEnabled,
	isChannelEnabled,
	isEntryCategoryFullyEnabled,
	isEntryCategoryPartiallyEnabled,
	isEntryToolEnabled,
	isAgentFilesPage,
	isProtectedAgentFile,
	isTaskEnabled,
	isToolEnabled,
	refreshAgentFiles,
	loadInstalledSkills,
	loadSessions,
	moveTaskToFile,
	oauthBusy,
	openAICallbackUrl,
	openAIUrl,
	openAIRemainingSeconds,
	openAITimedOut,
	onAgentNameChange,
	onTaskNameBlur,
	onTaskNameFocus,
	openToolInspectionModal,
	PERMISSION_PRESET_OPTIONS,
	providerAddSelection,
	providerApiKeyValue,
	providerBaseURIValue,
	providerRemoveToken,
	projectTargetOptions,
	reauthorizeProvider,
	refreshCredentials,
	removeAgent,
	removeAllowFrom,
	removeTarget,
	removeKind,
	removeTargetOpen,
	askRemoveSession,
	renamingTask,
	saveAgentFile,
	secretName,
	secretValue,
	selectAgentFile,
	selectedAgentAsSingletonList,
	selectedAgentIdx,
	selectedAgentSubtab,
	onAgentSettingsPage,
	selectedChannel,
	selectedChannelIdx,
	channelNotFound,
	selectedTask,
	selectedTaskIdx,
	tasksRoot,
	openNewTask,
	selectedTaskTarget,
	serverPortInput,
	sessionAgent,
	sessionLoading,
	sessions,
	setAgentExecAllowedCommands,
	setAgentExecShell,
	setAgentCLIBuiltinTools,
	setAgentExecShellInterpolate,
	setAgentFilesystemAllowedPaths,
	setAllowFromEnabled,
	setChannelEnabled,
	setEntryExcludePrefixes,
	setEntryMentionPrefixes,
	setEntryToolRestriction,
	setSelectedTaskEnabled,
	setSelectedTaskTarget,
	setSkillArraySetting,
	setSkillStringSetting,
	setTaskChannelSelection,
	setToolRestriction,
	skillArraySetting,
	skillConfig,
	skillSettingEntries,
	skillSettingInputKind,
	skillSettingLabel,
	skillSettingPlaceholder,
	skillsLoading,
	skillStringSetting,
	slackVisibleChannels,
	slackWorkspaceState,
	startAnthropic,
	statusBadgeClass,
	stopSession,
	syncAgentTemplates,
	taskChannelSelection,
	taskDefinedIn,
	toggleCategory,
	toggleEntryCategory,
	toggleEntryTool,
	toggleTool,
	toolCategoryLabel,
	toolGroupEntries,
	updateAgentPermissionsPreset,
	updateCDPPortInput,
	updateServerPortInput,
	closeWebSearchSecretModal,
	openChannelTokenSecretModal,
	openWebSearchSecretModal,
	saveWebSearchSecret,
	webSearchSecretModalError,
	webSearchSecretModalName,
	webSearchSecretModalOpen,
	webSearchSecretModalSaving,
	webSearchSecretModalValue,
	webSearchSecretOptions,
	webSearchSecretRef,
	secretModalDescription,
	secretModalNamePlaceholder,
	secretModalTitle,
	secretModalValueLabel,
	secretModalValuePlaceholder,
	startCopilot,
});

provide(settingsViewContextKey, settingsContext);
</script>

<style scoped>
@reference "../style.css";

.save-indicator-enter-active,
.save-indicator-leave-active {
	transition:
		opacity 180ms ease,
		transform 180ms ease;
}

.save-indicator-enter-from,
.save-indicator-leave-to {
	opacity: 0;
	transform: translateY(-4px);
}
</style>
