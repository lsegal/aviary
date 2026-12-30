import { defineStore } from "pinia";
import { ref } from "vue";
import type { RouteLocationNormalizedLoaded } from "vue-router";
import { useMCP } from "../composables/useMCP";
import type { AgentRename } from "../lib/agentRenames";
import type { DataOwner } from "../lib/deleteData";
import type { ModelListValue } from "../lib/modelList";
import type {
	AgentProjectsSection,
	ProjectsSection,
} from "../lib/projectSettings";
import type { PermissionsPreset } from "../lib/toolPermissions";

export interface TLSConfig {
	cert: string;
	key: string;
}

export interface ServerConfig {
	port: number;
	tls: TLSConfig;
	external_access: boolean;
	no_tls: boolean;
	disable_token_auth?: boolean;
	auto_update?: boolean;
}

export interface AllowFromEntry {
	enabled?: boolean;
	from: string;
	allowed_groups?: string;
	mention_prefixes?: string[];
	exclude_prefixes?: string[];
	respond_to_mentions?: boolean;
	mention_prefix_group_only?: boolean;
	restrict_tools?: string[];
	model?: string;
	fallbacks?: string[];
}

export interface AgentChannel {
	enabled?: boolean;
	type: string;
	token?: string;
	/** Stable key within the agent and type; the channel's session uses it. */
	id?: string;
	/** Display name, and the name delivery targets pick it by. */
	name?: string;
	/** The conversation the channel's own session sends to. */
	deliver_to?: string;
	url?: string;
	disabled_tools?: string[];
	allow_from?: AllowFromEntry[];
	show_typing?: boolean;
	separate_top_level_sessions?: boolean;
	reply_to_replies?: boolean;
	react_to_emoji?: boolean;
	send_read_receipts?: boolean;
	group_chat_history?: number;
	primary?: string;
	model?: string;
	fallbacks?: string[];
}

export interface AgentPermissions {
	preset?: PermissionsPreset;
	/** Lets a CLI-backed agent use the CLI's own built-in tools; full preset only. */
	cli_builtin_tools?: boolean;
	tools?: string[];
	disabled_tools?: string[];
	filesystem?: {
		allowed_paths?: string[];
	};
	exec?: {
		allowed_commands?: string[];
		shell_interpolate?: boolean;
		shell?: string;
	};
}

export interface AgentEntry {
	name: string;
	/** One model, or several prompts are balanced across by model_balance (#2718). */
	model: ModelListValue;
	model_balance?: string;
	verbose?: boolean;
	working_dir?: string;
	memory?: string;
	rules?: string;
	fallbacks: string[];
	permissions?: AgentPermissions;
	channels: AgentChannel[];
	tasks: AgentTask[];
	/** The GitHub projects this agent owns; their settings are AppConfig.projects. */
	projects?: AgentProjectsSection;
}

export type AgentTaskType = "prompt" | "script" | "project";

export interface AgentTask {
	enabled?: boolean;
	name: string;
	type?: AgentTaskType;
	prompt?: string;
	schedule?: string;
	start_at?: string;
	run_once?: boolean;
	/** once, interval, daily, weekly or cron; inferred from the other fields when empty. */
	trigger?: string;
	every?: string;
	at?: string;
	days?: string;
	timezone?: string;
	overlap?: "queue" | "skip";
	missed?: "skip" | "run_once";
	watch?: string;
	/** A workflow's channel (trigger "message"): the agent's channel whose messages run it. */
	channel?: string;
	/** The conversation on the channel a workflow watches; empty watches every conversation. */
	entry?: string;
	/** Case-insensitive wildcard a message must match to run a workflow; empty matches every message. */
	match?: string;
	target?: string;
	/** The project of this agent's that a "project" task runs its prompt against. */
	project?: string;
	/** Overrides the project agent's model for a "project" task's runs; empty
	 * uses the agent's own. Several are balanced per run by model_balance. */
	model?: ModelListValue;
	model_balance?: string;
	/** Whether a "project" task's or prompt workflow's runs try its compiled script before the model. */
	precompile?: boolean;
	/** The "project" task's or prompt workflow's compiled script, written by Aviary. */
	compiled?: string;
	/** What the compiled script was compiled from, written by Aviary. */
	compiled_key?: string;
	/** Whether the compiled script has completed a run since it was compiled, written by Aviary. */
	script_verified?: boolean;
	/** The compiled script's consecutive failed runs, written by Aviary. */
	script_failures?: number;
	/** The short cause of the compiled script's last failed run, written by Aviary. */
	script_last_error?: string;
	/** A model-written summary of the prompt, written by Aviary when the prompt is saved. */
	summary?: string;
	/** What prompt the summary was written from, written by Aviary. */
	summary_key?: string;
	/** How long a prompt run may go without output before it fails, e.g. "30m"; "0" disables it. */
	idle_timeout?: string;
	/** Whether a "project" task's finished runs notify: empty follows the codeloop.scheduled_done notification type, "always" or "never" overrides it. */
	notify_on_finish?: "" | "always" | "never";
	from_file?: boolean;
	file?: string;
}

export interface ProviderConfig {
	auth: string;
	base_uri?: string;
}

export interface ModelDefaults {
	model: ModelListValue;
	model_balance?: string;
	fallbacks: string[];
}

export interface ModelsConfig {
	providers: Record<string, ProviderConfig>;
	defaults: ModelDefaults;
	/** CLI definitions; the UI does not edit them, only keeps them. */
	cli_definitions?: Record<string, unknown>;
}

export interface BrowserConfig {
	binary: string;
	cdp_port: number;
	headless?: boolean;
	reuse_tabs?: boolean;
}

export interface WebSearchConfig {
	brave_api_key?: string;
}

export interface SearchConfig {
	web: WebSearchConfig;
}

export interface SchedulerConfig {
	concurrency: string | number;
	precompute_tasks?: boolean;
}

export interface SkillConfig {
	enabled?: boolean;
	settings?: Record<string, unknown>;
}

export interface CodingSkillsConfig {
	auto_update?: boolean;
	install_new_clis?: boolean;
}

/** An approval mode in Aviary's own terms; each CLI translates it at launch. */
export type ApprovalMode = "read-only" | "auto" | "full";

/** The approval: section: the general mode and the chat surface's override. Empty is unset. */
export interface ApprovalConfig {
	mode?: ApprovalMode | "";
	chat?: ApprovalMode | "";
}

/** Replies and reactions in chats (aviary.yaml's chat section, #2639).
 * Every setting is on when unset. */
export interface ChatConfig {
	ack_reactions?: boolean;
	ack_emoji?: string;
	show_reactions?: boolean;
	show_reply_quotes?: boolean;
}

/** The emoji agents acknowledge with when chat.ack_emoji is unset. */
export const DEFAULT_ACK_EMOJI = "👍";

export interface AppConfig {
	server: ServerConfig;
	agents: AgentEntry[];
	models: ModelsConfig;
	browser: BrowserConfig;
	search: SearchConfig;
	scheduler: SchedulerConfig;
	skills: Record<string, SkillConfig>;
	coding_skills?: CodingSkillsConfig;
	chat?: ChatConfig;
	approval?: ApprovalConfig;
	/** The shared projects settings of every agent's projects (non-default values only). */
	projects?: ProjectsSection;
}

/** The Tasks page of an agent, optionally opened on one task's settings. */
export function agentTaskPath(agent: string, task = "") {
	const path = `/agents/${encodeURIComponent(agent)}/tasks`;
	return task ? { path, query: { task } } : { path };
}

/** Whether task is a workflow: run by a matching channel message, not a schedule. */
export function isWorkflow(task: Pick<AgentTask, "trigger">): boolean {
	return (task.trigger ?? "").trim().toLowerCase() === "message";
}

/**
 * Whether task can be precompiled, keeping its prompt with its compiled
 * script beside it to fall back from: a prompt task, scheduled or a
 * workflow, or a project task. A script task has no prompt to compile. It
 * mirrors config.TaskConfig.PrecompilesBesidePrompt on the server.
 */
export function precompilesBesidePrompt(
	task: Pick<AgentTask, "type">,
): boolean {
	return agentTaskType(task.type) !== "script";
}

/** A task's session, which every run of the task shares. */
export function taskSessionPath(agent: string, task: string): string {
	return `/agents/${encodeURIComponent(agent)}/tasks/${encodeURIComponent(task)}`;
}

/** One run of a task, shown on its own page under the task's dashboard. */
export function taskRunPath(agent: string, task: string, run: string): string {
	return `${taskSessionPath(agent, task)}/runs/${encodeURIComponent(run)}`;
}

/**
 * The task whose dashboard, run or settings are showing for agent, or "":
 * its dashboard or one of its runs, or the Tasks page opened on its ?task.
 */
export function activeTaskName(
	route: Pick<RouteLocationNormalizedLoaded, "path" | "query">,
	agent: string,
): string {
	const base = `/agents/${encodeURIComponent(agent)}/tasks`;
	if (route.path === base || route.path === `${base}/`) {
		const q = route.query.task;
		return typeof q === "string" ? q : "";
	}
	if (!route.path.startsWith(`${base}/`)) return "";
	const rest = route.path.slice(base.length + 1).replace(/\/$/, "");
	const m = /^([^/]+)(?:\/runs\/[^/]+)?$/.exec(rest);
	return m ? decodeURIComponent(m[1]) : "";
}

/** Normalizes a task's type, which defaults to prompt. */
export function agentTaskType(type: string | undefined): AgentTaskType {
	return type === "script" || type === "project" ? type : "prompt";
}

function defaultConfig(): AppConfig {
	return {
		server: {
			port: 0,
			tls: { cert: "", key: "" },
			external_access: false,
			no_tls: false,
		},
		agents: [],
		models: { providers: {}, defaults: { model: "", fallbacks: [] } },
		browser: { binary: "", cdp_port: 0, reuse_tabs: true },
		search: { web: { brave_api_key: "" } },
		scheduler: { concurrency: "", precompute_tasks: true },
		skills: {},
	};
}

function parseConfigPayload(raw: string): Partial<AppConfig> {
	const trimmed = raw.trim();
	if (!trimmed) {
		return {};
	}
	try {
		const parsed = JSON.parse(trimmed) as Partial<AppConfig> | null;
		return parsed ?? {};
	} catch (error) {
		// Treat empty/truncated responses as an empty config so the UI remains usable.
		if (error instanceof SyntaxError) {
			return {};
		}
		throw error;
	}
}

export const useSettingsStore = defineStore("settings", () => {
	const config = ref<AppConfig | null>(null);
	const loading = ref(false);
	const saving = ref(false);
	const error = ref<string | null>(null);
	const { callTool } = useMCP();

	/** The saved config from the server, with absent keys defaulted. */
	async function readConfig(): Promise<AppConfig> {
		const parsed = parseConfigPayload(await callTool("config_get"));
		const base = defaultConfig();
		// Merge to ensure all keys exist even if absent in stored config.
		return {
			server: {
				...base.server,
				...parsed.server,
				tls: { ...base.server.tls, ...(parsed.server?.tls ?? {}) },
			},
			agents: (parsed.agents ?? []).map((agent) => ({
				...agent,
				channels: (agent.channels ?? []).map((ch) => ({
					...ch,
					enabled: ch.enabled !== false,
					// Default these to true when absent.
					show_typing: ch.show_typing !== false,
					reply_to_replies: ch.reply_to_replies !== false,
					react_to_emoji: ch.react_to_emoji !== false,
					send_read_receipts: ch.send_read_receipts !== false,
					allow_from: (ch.allow_from ?? []).map((entry) => ({
						...entry,
						enabled: entry.enabled !== false,
						// Absent means false, matching the server default (omitempty hides false).
						respond_to_mentions: entry.respond_to_mentions === true,
					})),
				})),
				tasks: (agent.tasks ?? []).map((task) => ({
					...task,
					enabled: task.enabled !== false,
					type: agentTaskType(task.type),
					prompt: task.prompt ?? "",
				})),
			})),
			models: {
				...parsed.models,
				providers: parsed.models?.providers ?? {},
				defaults: { ...base.models.defaults, ...parsed.models?.defaults },
			},
			browser: {
				...base.browser,
				...parsed.browser,
				reuse_tabs: parsed.browser?.reuse_tabs !== false,
			},
			search: {
				web: { ...base.search.web, ...(parsed.search?.web ?? {}) },
			},
			scheduler: { ...base.scheduler, ...parsed.scheduler },
			skills: parsed.skills ?? {},
			chat: parsed.chat,
			approval: parsed.approval,
			projects: parsed.projects,
		};
	}

	async function fetchConfig() {
		loading.value = true;
		error.value = null;
		try {
			config.value = await readConfig();
		} catch (e) {
			error.value = e instanceof Error ? e.message : String(e);
		} finally {
			loading.value = false;
		}
	}

	/**
	 * Saves updated. Tasks and agents it removes keep their data unless
	 * deleteData names them; agents renamedAgents names keep theirs under
	 * the new name.
	 */
	async function saveConfig(
		updated: AppConfig,
		deleteData: DataOwner[] = [],
		renamedAgents: AgentRename[] = [],
	): Promise<void> {
		saving.value = true;
		error.value = null;
		try {
			await callTool("config_save", {
				config: JSON.stringify(updated),
				...(deleteData.length ? { delete_data: deleteData } : {}),
				...(renamedAgents.length ? { renamed_agents: renamedAgents } : {}),
			});
			config.value = updated;
		} catch (e) {
			error.value = e instanceof Error ? e.message : String(e);
			throw e;
		} finally {
			saving.value = false;
		}
	}

	/** Saves the agent's tasks as update returns them, leaving the rest of the saved config as it is. */
	async function saveAgentTasks(
		agent: string,
		update: (tasks: AgentTask[]) => AgentTask[],
		deleteData: DataOwner[] = [],
	): Promise<void> {
		if (!config.value) await fetchConfig();
		if (!config.value) throw new Error("Settings are not loaded.");
		const next = JSON.parse(JSON.stringify(config.value)) as AppConfig;
		const entry = next.agents.find((a) => a.name === agent);
		if (!entry) throw new Error(`Agent ${agent} not found.`);
		entry.tasks = update(entry.tasks ?? []);
		await saveConfig(next, deleteData);
	}

	/** Saves a change to the chat settings straight away, leaving the rest
	 * of the saved config as it is. */
	async function saveChat(change: Partial<ChatConfig>): Promise<void> {
		// Start from the saved config rather than this page's copy, so a
		// change made elsewhere since it loaded (another tab, `aviary config`)
		// is kept (#2978). Only the chat section of this page's copy changes.
		saving.value = true;
		error.value = null;
		try {
			const next = await readConfig();
			next.chat = { ...(next.chat ?? {}), ...change };
			await callTool("config_save", { config: JSON.stringify(next) });
			config.value = config.value ? { ...config.value, chat: next.chat } : next;
		} catch (e) {
			error.value = e instanceof Error ? e.message : String(e);
			throw e;
		} finally {
			saving.value = false;
		}
	}

	/** Renames a task, moving its file when it has one. */
	async function renameTask(
		agent: string,
		from: string,
		to: string,
	): Promise<void> {
		await callTool("config_task_rename", {
			agent,
			task: from,
			new_name: to,
		});
		await fetchConfig();
	}

	return {
		config,
		loading,
		saving,
		error,
		fetchConfig,
		saveConfig,
		saveAgentTasks,
		saveChat,
		renameTask,
	};
});
