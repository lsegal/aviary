<template>
	<section class="flex max-w-full flex-wrap items-center gap-2 text-xs" :class="{ 'flex-col items-start': stacked }"
		aria-label="Models and quota" :data-testid="testid">
		<span class="font-medium text-gray-600 dark:text-gray-300">Models &amp; quota</span>
		<span v-for="cli in clis" :key="cli.name" data-testid="cli-provider"
			class="inline-flex max-w-full flex-wrap items-center gap-x-1.5 rounded-full border border-gray-200 px-2.5 py-1 dark:border-gray-700">
			<span class="h-1.5 w-1.5 rounded-full" :class="cli.signedIn ? 'bg-green-500' : 'bg-gray-400'" />
			<b class="text-gray-800 dark:text-gray-100">{{ cli.name }}</b>
			<span v-if="cli.models.length" class="text-gray-600 dark:text-gray-300">{{ cli.models.join(", ") }}</span>
			<span class="text-gray-500" data-testid="cli-quota" :data-quota-state="cli.quotaState">{{ cliQuotaText(cli) }}</span>
		</span>
		<div v-if="fallbackJobs?.length" data-testid="cli-fallback-jobs" class="flex max-w-full flex-col gap-0.5">
			<span class="font-medium text-gray-600 dark:text-gray-300">On fallback models</span>
			<span v-for="job in fallbackJobs" :key="`${job.target}#${job.number}`" data-testid="cli-fallback-job"
				class="max-w-full text-gray-600 [overflow-wrap:anywhere] dark:text-gray-300">
				<b class="text-gray-800 dark:text-gray-100">#{{ job.number }}</b> {{ job.quotaSwitch }}
			</span>
		</div>
	</section>
</template>

<script setup lang="ts">
// The Code Loop board's agent models and quota (#1582): each agent CLI's
// status dot, name, the models its jobs run on and its quota. It shows
// stacked in the header's details popover, or in "…" when the details moved
// there, at every width (#1580, #1714).
import {
	type CLIStatus,
	cliQuotaText,
	type FallbackJob,
} from "../../lib/projects";

defineProps<{
	clis: readonly CLIStatus[];
	/** Running jobs quota moved to a fallback model (#2132). */
	fallbackJobs?: readonly FallbackJob[];
	/** One provider per line, for the details popover and "…" menu. */
	stacked?: boolean;
	testid?: string;
}>();
</script>
