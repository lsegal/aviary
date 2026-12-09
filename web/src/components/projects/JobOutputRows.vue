<template>
	<ol class="min-w-0 space-y-1.5 text-xs" aria-label="Job output" data-testid="job-rich-output">
		<template v-for="row in rows" :key="row.key">
			<li v-if="row.kind === 'message'" data-row="message"
				class="prose prose-sm prose-invert min-w-0 max-w-none text-slate-200 [overflow-wrap:anywhere] prose-pre:overflow-x-hidden prose-pre:whitespace-pre-wrap prose-table:table-fixed [&_p]:my-1"
				v-html="renderMarkdown(row.text)" />
			<li v-else-if="row.kind === 'note'" data-row="note"
				class="min-w-0 whitespace-pre-line text-slate-400 [overflow-wrap:anywhere]">{{ row.text }}</li>
			<li v-else data-row="tool" :data-call-id="row.callID || undefined" :data-status="row.status"
				class="flex min-w-0 gap-2 rounded-md bg-slate-800/60 px-2 py-1"
				:class="row.wrap ? 'items-start' : 'items-center'">
				<component :is="row.icon" aria-hidden="true" class="h-3.5 w-3.5 shrink-0"
					:data-testid="row.aviary ? 'aviary-tool-icon' : undefined"
					:class="[row.wrap ? 'mt-0.5' : '', row.aviary ? 'text-violet-300' : 'text-slate-400']" />
				<!-- Tool calls and commands stay on one line; a relayed comment is
					prose, so it wraps, clamped to keep the card short (#1823). -->
				<span v-if="row.wrap" data-testid="tool-text"
					class="line-clamp-3 min-w-0 flex-1 whitespace-pre-line text-slate-200 [overflow-wrap:anywhere]"
					:title="row.text">{{ row.text }}</span>
				<span v-else data-testid="tool-text" class="min-w-0 flex-1 truncate font-mono text-slate-200"
					:title="row.title ?? row.text">{{ row.text }}</span>
				<span v-if="row.status === 'running'" data-testid="tool-status"
					class="flex shrink-0 items-center gap-1 rounded-full bg-amber-950/60 px-1.5 py-0.5 font-medium text-amber-300">
					<ArrowPathIcon aria-hidden="true" class="h-3 w-3 animate-spin" />running
				</span>
				<span v-else-if="row.status === 'error'" data-testid="tool-status" :title="row.error"
					class="shrink-0 rounded-full bg-red-950/60 px-1.5 py-0.5 font-medium text-red-300">
					✕ {{ row.badge || "error" }}
				</span>
				<span v-else data-testid="tool-status"
					class="shrink-0 rounded-full px-1.5 py-0.5 font-medium"
					:class="row.aviary ? 'bg-violet-950/60 text-violet-300' : 'bg-green-950/60 text-green-300'">
					✓ {{ row.badge || "ok" }}
				</span>
			</li>
		</template>
	</ol>
</template>

<script setup lang="ts">
import ArrowPathIcon from "@heroicons/vue/24/outline/ArrowPathIcon";
import ChatBubbleLeftEllipsisIcon from "@heroicons/vue/24/outline/ChatBubbleLeftEllipsisIcon";
import CommandLineIcon from "@heroicons/vue/24/outline/CommandLineIcon";
import PencilSquareIcon from "@heroicons/vue/24/outline/PencilSquareIcon";
import PuzzlePieceIcon from "@heroicons/vue/24/outline/PuzzlePieceIcon";
import WrenchScrewdriverIcon from "@heroicons/vue/24/outline/WrenchScrewdriverIcon";
import { type Component, computed } from "vue";
import { isAviaryTool, toolDisplayName } from "../../lib/aviaryTools";
import { renderMarkdown } from "../../lib/markdown";
import { diffStat, type JobEvent, toolCallSummary } from "../../lib/projects";

const props = defineProps<{ events: JobEvent[] }>();

type Row =
	| { kind: "message"; key: string; text: string }
	| { kind: "note"; key: string; text: string }
	| {
			kind: "tool";
			key: string;
			callID: string;
			icon: Component;
			text: string;
			/** Tooltip when it differs from text, such as an Aviary tool's full name. */
			title?: string;
			/** A call to Aviary's own MCP tools, drawn with its own icon and color (#2637). */
			aviary?: boolean;
			status: "running" | "ok" | "error";
			badge?: string;
			error?: string;
			/** Prose, such as a relayed comment, that wraps instead of truncating. */
			wrap?: boolean;
	  };

// Board cards draw these rows on the raw view's terminal surface
// (bg-slate-950) in both app themes, so their colors are fixed for a dark
// background.
//
// Prose (messages, notes such as status lines and plans, relayed comments)
// wraps; tool calls, commands and file edits stay on one truncated line,
// where wrapping would hurt reading them (#1823).
//
// The card shows what the agent says and does. Reasoning and token usage
// stay in the run view's timeline.
const rows = computed(() =>
	props.events.flatMap((e, i): Row[] => {
		const key = String(i);
		switch (e.kind) {
			case "message":
				return e.text.trim() ? [{ kind: "message", key, text: e.text }] : [];
			case "tool_call": {
				const aviary = isAviaryTool(e.name);
				const text = toolCallSummary(toolDisplayName(e.name), e.input);
				return [
					{
						kind: "tool",
						// normalizeEvents folds each result into its call, so a
						// call keyed by its ID updates in place.
						key: e.callID ? `call:${e.callID}` : key,
						callID: e.callID,
						icon: aviary ? PuzzlePieceIcon : WrenchScrewdriverIcon,
						text,
						title: aviary ? toolCallSummary(e.name, e.input) : undefined,
						aviary,
						status: !e.result ? "running" : e.result.error ? "error" : "ok",
						error: e.result?.error ? e.result.output : undefined,
					},
				];
			}
			case "command":
				return [
					{
						kind: "tool",
						key,
						callID: "",
						icon: CommandLineIcon,
						text: e.command,
						status: e.running
							? "running"
							: e.exitCode !== null && e.exitCode !== 0
								? "error"
								: "ok",
						badge: !e.running && e.exitCode ? `exit ${e.exitCode}` : undefined,
					},
				];
			case "file_change": {
				const stat = diffStat(e.diff);
				return [
					{
						kind: "tool",
						key,
						callID: "",
						icon: PencilSquareIcon,
						text: `edit ${e.path}`,
						status: "ok",
						badge: `+${stat.added} −${stat.removed}`,
					},
				];
			}
			case "comment_relay":
				return [
					{
						kind: "tool",
						key,
						callID: "",
						icon: ChatBubbleLeftEllipsisIcon,
						text: e.source
							? `output from ${e.source}: ${e.body}`
							: `${e.author}: ${e.body}`,
						status: "ok",
						badge: "relayed",
						wrap: true,
					},
				];
			case "plan": {
				const done = e.items.filter((p) => p.status === "completed").length;
				const current = e.items.find((p) => p.status === "in_progress");
				return [
					{
						kind: "note",
						key,
						text: `Plan ${done}/${e.items.length}${current ? ` · ${current.text}` : ""}`,
					},
				];
			}
			case "system":
				return [{ kind: "note", key, text: e.text }];
			default:
				return [];
		}
	}),
);
</script>
