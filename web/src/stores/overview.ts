import { defineStore } from "pinia";
import { computed, ref } from "vue";
import { useMCP } from "../composables/useMCP";
import type { Agent } from "./agents";

export interface Job {
	id: string;
	task_id: string;
	agent_id: string;
	status: string;
	attempts: number;
	created_at: string;
	updated_at: string;
}

export interface DoctorIssue {
	level: "ERROR" | "WARN";
	field: string;
	message: string;
}

/** A part of the overview page backed by its own tool call. */
export type OverviewSection = "agents" | "jobs" | "config";

const SECTION_TOOLS: Record<OverviewSection, string> = {
	agents: "agent_list",
	jobs: "job_list",
	config: "config_validate",
};

function errorMessage(e: unknown): string {
	return e instanceof Error ? e.message : String(e);
}

export const useOverviewStore = defineStore("overview", () => {
	const { callTool } = useMCP();

	const agents = ref<Agent[]>([]);
	const jobs = ref<Job[]>([]);
	const issues = ref<DoctorIssue[]>([]);
	const loading = ref(false);
	const checking = ref(false);
	const fetched = ref(false);
	// Each section's last failure, cleared when it next loads. A failed
	// section keeps no data the page could mistake for a good result.
	const errors = ref<Partial<Record<OverviewSection, string>>>({});
	const lastChecked = ref<Date | null>(null);

	// Every failure, one line per section, in page order.
	const errorMessages = computed(() =>
		(Object.keys(SECTION_TOOLS) as OverviewSection[]).flatMap((section) => {
			const message = errors.value[section];
			return message ? [`${SECTION_TOOLS[section]}: ${message}`] : [];
		}),
	);

	async function loadSection<T>(
		section: OverviewSection,
		assign: (value: T | null) => void,
	): Promise<boolean> {
		try {
			const value = JSON.parse(await callTool(SECTION_TOOLS[section])) as T;
			assign(value);
			const { [section]: _, ...rest } = errors.value;
			errors.value = rest;
			return true;
		} catch (e) {
			errors.value = { ...errors.value, [section]: errorMessage(e) };
			return false;
		}
	}

	async function loadConfig(): Promise<void> {
		const ok = await loadSection<DoctorIssue[]>("config", (value) => {
			issues.value = value ?? [];
			lastChecked.value = new Date();
		});
		if (!ok) issues.value = [];
	}

	async function fetchAll() {
		if (loading.value || checking.value) return;
		loading.value = true;
		try {
			// MCP streamable HTTP sessions are reliable here when tool calls are
			// issued in sequence; concurrent overview requests can leave the page
			// stuck on the initial spinner against the live server.
			await loadSection<Agent[]>("agents", (value) => {
				agents.value = value ?? [];
			});
			await loadSection<Job[]>("jobs", (value) => {
				jobs.value = value ?? [];
			});
			await loadConfig();
		} finally {
			loading.value = false;
			fetched.value = true;
		}
	}

	async function recheck() {
		if (loading.value || checking.value) return;
		checking.value = true;
		try {
			await loadConfig();
		} finally {
			checking.value = false;
		}
	}

	return {
		agents,
		jobs,
		issues,
		loading,
		checking,
		fetched,
		errors,
		errorMessages,
		lastChecked,
		fetchAll,
		recheck,
	};
});
