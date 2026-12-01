<template>
	<input v-model="model" type="search" :name="name" :aria-label="label" autocomplete="off" autocorrect="off"
		autocapitalize="off" spellcheck="false" data-1p-ignore data-lpignore="true" data-bwignore data-form-type="other" />
</template>

<script setup lang="ts">
// A search or filter box that browsers and password managers leave alone.
// type="search" alone does not stop Chrome or Safari from autofilling the
// owner's name into it (#2060), and Chrome sometimes ignores
// autocomplete="off", so it also carries the 1Password, LastPass and
// Bitwarden opt-outs. Keep it out of a <form>, which invites autofill. The
// value is never saved, so an autofill could not be restored on a later load
// even if one got through.
withDefaults(defineProps<{ label: string; name?: string }>(), {
	name: "search",
});
const model = defineModel<string>({ required: true });
</script>
