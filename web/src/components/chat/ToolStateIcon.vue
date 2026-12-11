<template>
	<svg v-if="state === 'running'" data-testid="tool-call-spinner" xmlns="http://www.w3.org/2000/svg"
		viewBox="0 0 16 16" fill="none" class="h-3 w-3 shrink-0 animate-spin text-blue-500 motion-reduce:animate-none dark:text-blue-400"
		aria-hidden="true">
		<circle cx="8" cy="8" r="6" stroke="currentColor" stroke-opacity="0.25" stroke-width="2" />
		<path d="M14 8a6 6 0 0 0-6-6" stroke="currentColor" stroke-width="2" stroke-linecap="round" />
	</svg>
	<svg v-else-if="state === 'failed'" data-testid="tool-call-warning" xmlns="http://www.w3.org/2000/svg"
		viewBox="0 0 16 16" fill="currentColor" class="h-3 w-3 shrink-0" aria-hidden="true">
		<path fill-rule="evenodd"
			d="M6.701 2.25c.577-1 2.02-1 2.598 0l5.196 9a1.5 1.5 0 0 1-1.299 2.25H2.804a1.5 1.5 0 0 1-1.3-2.25l5.197-9ZM8 5a.75.75 0 0 1 .75.75v2.5a.75.75 0 0 1-1.5 0v-2.5A.75.75 0 0 1 8 5Zm0 6.5a1 1 0 1 0 0-2 1 1 0 0 0 0 2Z"
			clip-rule="evenodd" />
	</svg>
	<svg v-else data-testid="tool-call-check" xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"
		fill="currentColor" class="h-3 w-3 shrink-0" aria-hidden="true"
		:class="aviary ? 'text-violet-600 dark:text-violet-400' : 'text-green-600 dark:text-green-400'">
		<path fill-rule="evenodd"
			d="M12.416 3.376a.75.75 0 0 1 .208 1.04l-5 7.5a.75.75 0 0 1-1.154.114l-3-3a.75.75 0 0 1 1.06-1.06l2.353 2.353 4.493-6.74a.75.75 0 0 1 1.04-.207Z"
			clip-rule="evenodd" />
	</svg>
</template>

<script setup lang="ts">
// A tool call's status icon (#2720): a spinner while it runs, a warning when
// it failed, and a check (violet for Aviary's own tools) when it succeeded.
// The spinner stands still when the user asks for reduced motion.
import type { ToolCallState } from "../../lib/toolCallGroups";

defineProps<{ state: ToolCallState; aviary?: boolean }>();
</script>
