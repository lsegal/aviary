<template>
	<!-- One tab per project an agent owns, in the sidebar's order (#2104).
	     Tabs scroll sideways when they overflow; narrow screens get a picker. -->
	<div data-testid="project-tabs-bar">
		<label class="block px-4 pt-3 sm:hidden">
			<span class="sr-only">Project</span>
			<select :value="modelValue" data-testid="project-tab-picker" aria-label="Project"
				class="w-full rounded-lg border border-blue-300 bg-white px-3 py-2 font-mono text-sm font-semibold text-blue-700 focus:border-blue-500 focus:outline-none dark:border-blue-800 dark:bg-gray-900 dark:text-blue-300"
				@change="emit('update:modelValue', ($event.target as HTMLSelectElement).value)">
				<option v-for="t in targets" :key="t" :value="t">{{ t }}</option>
			</select>
		</label>
		<nav role="tablist" aria-label="Project" data-testid="project-tabs"
			class="hidden overflow-x-auto border-b border-gray-200 px-4 dark:border-gray-800 sm:flex">
			<button v-for="t in targets" :key="t" type="button" role="tab" data-testid="project-tab" :data-target="t"
				:aria-selected="t === modelValue" :tabindex="t === modelValue ? 0 : -1"
				class="-mb-px shrink-0 whitespace-nowrap border-b-2 px-3 py-2 font-mono text-sm"
				:class="t === modelValue
					? 'border-blue-600 font-semibold text-blue-700 dark:border-blue-400 dark:text-blue-300'
					: 'border-transparent text-gray-500 hover:text-gray-800 dark:text-gray-400 dark:hover:text-gray-200'"
				@click="emit('update:modelValue', t)" @keydown="onKey($event, t)">{{ t }}</button>
		</nav>
	</div>
</template>

<script setup lang="ts">
const props = defineProps<{
	/** The projects, in the user's sidebar order. */
	targets: string[];
	/** The selected project. */
	modelValue: string;
}>();
const emit = defineEmits<{ "update:modelValue": [target: string] }>();

/** Arrow keys, Home and End move between tabs, as a tablist does. */
function onKey(e: KeyboardEvent, current: string) {
	const list = props.targets;
	const at = list.indexOf(current);
	const next =
		e.key === "ArrowRight"
			? list[(at + 1) % list.length]
			: e.key === "ArrowLeft"
				? list[(at - 1 + list.length) % list.length]
				: e.key === "Home"
					? list[0]
					: e.key === "End"
						? list.at(-1)
						: undefined;
	if (next === undefined) return;
	e.preventDefault();
	emit("update:modelValue", next);
	const nav = (e.currentTarget as HTMLElement).parentElement;
	requestAnimationFrame(() =>
		nav
			?.querySelector<HTMLElement>(`[data-target="${CSS.escape(next)}"]`)
			?.focus(),
	);
}
</script>
