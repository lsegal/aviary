<template>
	<!-- Rich content wraps to the pane; nothing in it scrolls sideways (#835). -->
	<ol class="space-y-3 [overflow-wrap:anywhere]" aria-label="Activity">
		<li v-if="!events.length" class="py-8 text-center text-sm text-gray-400">No activity yet.</li>
		<template v-for="row in rows" :key="row.key">
		<li v-if="row.kind === 'tools'" data-event="tool_call">
			<ChatToolGroup :calls="row.calls" />
		</li>
		<li v-else-if="row.kind === 'turn'" data-event="tool_turn">
			<ChatToolTurn :calls="row.calls" :running="row.running" :started-at="row.startedAt"
				:finished-at="row.finishedAt" />
		</li>
		<li v-else :data-event="row.e.kind">
			<div v-if="row.e.kind === 'message'"
				class="prose max-w-2xl rounded-xl bg-gray-100 px-4 py-2 prose-pre:overflow-x-hidden prose-pre:whitespace-pre-wrap prose-table:table-fixed text-gray-900 dark:prose-invert dark:bg-gray-800 dark:text-gray-100"
				v-html="renderMarkdown(row.e.text)" />

			<details v-else-if="row.e.kind === 'reasoning'" class="max-w-2xl text-sm text-gray-500 dark:text-gray-400">
				<summary class="cursor-pointer select-none italic">Thinking</summary>
				<p class="mt-1 whitespace-pre-wrap border-l-2 border-gray-200 pl-3 dark:border-gray-700">{{ row.e.text }}</p>
			</details>

			<JobCommandRow v-else-if="row.e.kind === 'command'" :command="row.e.command" :output="row.e.output" :exit-code="row.e.exitCode"
				:running="row.e.running" :failed="row.e.failed" />

			<details v-else-if="row.e.kind === 'file_change'" class="max-w-full">
				<summary class="flex cursor-pointer list-none items-baseline gap-2 font-mono text-xs text-gray-600 dark:text-gray-300">
					<span class="text-gray-400">✎</span>
					<span class="min-w-0 truncate">edit {{ row.e.path }}</span>
					<span class="text-green-600">+{{ diffStat(row.e.diff).added }}</span>
					<span class="text-red-600">-{{ diffStat(row.e.diff).removed }}</span>
				</summary>
				<pre class="mt-1.5 max-h-80 overflow-y-auto overflow-x-hidden whitespace-pre-wrap break-all rounded-lg border border-gray-200 font-mono text-xs dark:border-gray-800"><span
					v-for="(l, j) in diffLines(row.e.diff)" :key="j" class="block px-3" :class="DIFF_CLASS[l.kind]">{{ l.text || " " }}</span></pre>
			</details>

			<div v-else-if="row.e.kind === 'plan'" class="max-w-2xl rounded-xl border border-gray-200 px-4 py-3 text-sm dark:border-gray-800">
				<p class="mb-1 text-xs font-semibold uppercase tracking-wide text-gray-400">Plan</p>
				<ul class="space-y-0.5">
					<li v-for="(item, j) in row.e.items" :key="j" class="flex gap-2"
						:class="item.status === 'completed' ? 'text-gray-400 line-through' : 'text-gray-800 dark:text-gray-200'">
						<span aria-hidden="true">{{ item.status === "completed" ? "☑" : item.status === "in_progress" ? "▸" : "☐" }}</span>
						<span>{{ item.text }}</span>
					</li>
				</ul>
			</div>

			<p v-else-if="row.e.kind === 'usage'" class="text-center text-xs text-gray-400">
				{{ row.e.inputTokens.toLocaleString() }} in · {{ row.e.outputTokens.toLocaleString() }} out<template v-if="row.e.cost"> · ${{ row.e.cost.toFixed(2) }}</template>
			</p>

			<div v-else-if="row.e.kind === 'comment_relay'"
				class="max-w-2xl rounded-xl border border-gray-200 bg-white px-4 py-3 text-sm dark:border-gray-800 dark:bg-gray-900">
				<p v-if="row.e.source" class="text-gray-600 dark:text-gray-300" data-testid="job-output-relay">
					Output from <b class="text-gray-900 dark:text-white">{{ row.e.source }}</b>
					· sent to the job
					<router-link v-if="row.e.url" :to="row.e.url" class="text-blue-600 hover:underline">view run</router-link>
				</p>
				<p v-else class="text-gray-600 dark:text-gray-300">
					<b class="text-gray-900 dark:text-white">{{ row.e.author }}</b> commented
					· sent to the job
					<a v-if="row.e.url" :href="row.e.url" target="_blank" rel="noreferrer" class="text-blue-600 hover:underline">view</a>
				</p>
				<div class="prose prose-sm mt-1 max-w-none prose-pre:overflow-x-hidden prose-pre:whitespace-pre-wrap prose-table:table-fixed dark:prose-invert" v-html="renderMarkdown(row.e.body)" />
			</div>

			<p v-else-if="row.e.kind === 'system'" class="text-center text-xs text-gray-500 dark:text-gray-400">
				{{ row.e.text }}<template v-if="row.e.time"> · {{ formatTime(row.e.time) }}</template>
			</p>
		</li>
		</template>
	</ol>
</template>

<script setup lang="ts">
import { computed } from "vue";
import { useDisplayPrefs } from "../../composables/useDisplayPrefs";
import { renderMarkdown } from "../../lib/markdown";
import { diffLines, diffStat, type JobEvent } from "../../lib/projects";
import { type ToolCallEntry, timeMs, toolRuns } from "../../lib/toolCallGroups";
import ChatToolGroup from "../chat/ChatToolGroup.vue";
import ChatToolTurn from "../chat/ChatToolTurn.vue";
import JobCommandRow from "./JobCommandRow.vue";

const props = defineProps<{
	events: JobEvent[];
	/** Whether the job is still running, so its last turn is too. */
	running?: boolean;
}>();

type ToolCallEvent = Extract<JobEvent, { kind: "tool_call" }>;

type Row =
	| { kind: "event"; key: string; e: JobEvent }
	| { kind: "tools"; key: string; calls: ToolCallEntry[] }
	| {
			kind: "turn";
			key: string;
			calls: ToolCallEntry[];
			running: boolean;
			startedAt?: number;
			finishedAt?: number;
	  };

const display = useDisplayPrefs();

function toolEntry(e: ToolCallEvent, i: number): ToolCallEntry {
	return {
		key: e.callID || `call-${i}`,
		name: e.name,
		args: e.input,
		result: e.result?.output,
		error: e.result?.error ? e.result.output || "Error" : undefined,
		images: e.result?.images,
		pending: !e.result,
	};
}

// Tool calls grouped by tool (verbose), or each turn's tool calls behind one
// disclosure at its first call (compact), where a comment sent to the job
// starts a new turn (#2720).
const rows = computed((): Row[] => {
	const indexed = props.events.map((e, i) => ({ e, i }));
	if (display.prefs.value.toolCalls !== "compact")
		return toolRuns(indexed, ({ e }) =>
			e.kind === "tool_call" ? e.name : undefined,
		).map((run): Row => {
			if (run.kind === "item")
				return { kind: "event", key: `e-${run.item.i}`, e: run.item.e };
			const calls = run.items.map(({ e, i }) =>
				toolEntry(e as ToolCallEvent, i),
			);
			return { kind: "tools", key: `e-${run.items[0].i}`, calls };
		});
	const out: Row[] = [];
	let turnStart: number | undefined;
	let turn: Extract<Row, { kind: "turn" }> | undefined;
	for (const { e, i } of indexed) {
		const at = timeMs(e.time);
		if (e.kind === "comment_relay") {
			turn = undefined;
			turnStart = at;
		} else if (turnStart === undefined) turnStart = at;
		if (turn && at !== undefined) turn.finishedAt = at;
		if (e.kind !== "tool_call") {
			out.push({ kind: "event", key: `e-${i}`, e });
			continue;
		}
		if (!turn) {
			turn = {
				kind: "turn",
				key: `e-${i}`,
				calls: [],
				running: false,
				startedAt: turnStart,
				finishedAt: at,
			};
			out.push(turn);
		}
		turn.calls.push(toolEntry(e, i));
	}
	if (turn && props.running) turn.running = true;
	return out;
});

const DIFF_CLASS = {
	add: "bg-green-50 text-green-800 dark:bg-green-950/40 dark:text-green-300",
	del: "bg-red-50 text-red-800 dark:bg-red-950/40 dark:text-red-300",
	hunk: "bg-blue-50 text-blue-700 dark:bg-blue-950/40 dark:text-blue-300",
	ctx: "text-gray-600 dark:text-gray-400",
};

function formatTime(iso: string): string {
	const d = new Date(iso);
	return Number.isNaN(d.getTime())
		? ""
		: d.toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" });
}
</script>
