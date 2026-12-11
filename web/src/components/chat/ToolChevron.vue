<template>
	<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" fill="currentColor"
		class="h-2.5 w-2.5 shrink-0 transition-transform motion-reduce:transition-none" :class="open ? 'rotate-180' : ''"
		aria-hidden="true">
		<path fill-rule="evenodd"
			d="M4.22 6.22a.75.75 0 0 1 1.06 0L8 8.94l2.72-2.72a.75.75 0 1 1 1.06 1.06l-3.25 3.25a.75.75 0 0 1-1.06 0L4.22 7.28a.75.75 0 0 1 0-1.06Z"
			clip-rule="evenodd" />
	</svg>
</template>

<script setup lang="ts">
// The disclosure chevron on tool-call pills, flipped while open.
defineProps<{ open?: boolean }>();
</script>
