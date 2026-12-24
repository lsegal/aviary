import { computed, onBeforeUnmount, type Ref, ref, watch } from "vue";
import { compiledStatus, type TaskCompileAttempt } from "../lib/compiledStatus";
import { parseToolJSON } from "../lib/projects";
import type { AgentTask } from "../stores/settings";
import { useMCP } from "./useMCP";

/** How often a list checks again while a task still compiles, and for how long. */
export const COMPILE_POLL_MS = 5000;
export const COMPILE_POLL_LIMIT = 24;

interface CompileRecord extends TaskCompileAttempt {
	task_name?: string;
}

/**
 * The compile attempts of an agent's tasks that a list shows as compiling, so
 * their chips can tell a compile that failed from one still running (#3307).
 * A failed compile leaves the task's config as it was, so without its attempts
 * a list would show "Compiling…" forever. The attempts load only while some
 * task is compiling, in one task_compile_query for the agent, and load again
 * every few seconds until each of them has an answer.
 */
export function useListCompileAttempts(
	agent: Ref<string>,
	tasks: Ref<AgentTask[]>,
) {
	const { callTool } = useMCP();
	const byTask = ref<Record<string, TaskCompileAttempt[]>>({});

	/** An attempt describes a task only when it compiled the task's prompt as it is now. */
	function attemptsOf(
		task: AgentTask,
		from = byTask.value,
	): TaskCompileAttempt[] | undefined {
		const list = from[task.name.toLowerCase()];
		if (!list) return undefined;
		const prompt = (task.prompt ?? "").trim();
		return list.filter((a) => a.prompt == null || a.prompt.trim() === prompt);
	}

	const compiling = computed(() =>
		tasks.value.filter((t) => compiledStatus(t)?.state === "compiling"),
	);
	/** Changes when another task starts compiling or a compiling task's prompt changes. */
	const key = computed(() =>
		compiling.value.length
			? [
					agent.value,
					...compiling.value.map((t) => `${t.name}\0${t.prompt}`),
				].join("\n")
			: "",
	);

	let poll: ReturnType<typeof setTimeout> | undefined;
	let polls = 0;
	let generation = 0;
	onBeforeUnmount(() => {
		generation++;
		clearTimeout(poll);
	});

	async function load(gen: number) {
		const a = agent.value;
		let records: CompileRecord[];
		try {
			records = (parseToolJSON(
				await callTool("task_compile_query", { agent: a }),
			) ?? []) as CompileRecord[];
		} catch {
			return;
		}
		if (gen !== generation || a !== agent.value) return;
		const next: Record<string, TaskCompileAttempt[]> = {};
		for (const r of Array.isArray(records) ? records : []) {
			const name = (r.task_name ?? "").toLowerCase();
			if (!name) continue;
			next[name] = [...(next[name] ?? []), r];
		}
		for (const list of Object.values(next))
			list.sort((x, y) => y.created_at.localeCompare(x.created_at));
		byTask.value = next;
		// Keep checking while a compiling task has no attempt that settles it.
		const waiting = compiling.value.some(
			(t) =>
				compiledStatus(t, { attempts: attemptsOf(t, next) })?.state ===
				"compiling",
		);
		if (waiting && ++polls < COMPILE_POLL_LIMIT)
			poll = setTimeout(() => void load(gen), COMPILE_POLL_MS);
	}

	// Another agent's attempts never describe this one's tasks.
	watch(agent, () => {
		byTask.value = {};
	});

	watch(
		key,
		(k) => {
			const gen = ++generation;
			clearTimeout(poll);
			polls = 0;
			if (k) void load(gen);
		},
		{ immediate: true },
	);

	return { attemptsOf };
}
