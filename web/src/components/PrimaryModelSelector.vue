<template>
	<div class="space-y-2" data-testid="primary-model-selector">
		<ModelSelector v-bind="$attrs" :model-value="names" :options="options" multiple :placeholder="placeholder"
			:empty-text="emptyText" @update:model-value="update" />
		<label v-if="names.length > 1" class="flex flex-wrap items-center gap-2 text-xs text-gray-600 dark:text-gray-300"
			data-testid="model-balance">
			<span>Balance across them</span>
			<AppSelect class="w-40" :model-value="modelBalance(balance)" :options="MODEL_BALANCE_OPTIONS"
				aria-label="Model balance" @update:model-value="emit('update:balance', String($event))" />
		</label>
	</div>
</template>

<script setup lang="ts">
// Picks a model setting's primaries (issue #2718): one model, or several
// interchangeable ones that work is balanced across by the strategy shown
// once more than one is picked.
import { computed } from "vue";
import {
	MODEL_BALANCE_OPTIONS,
	type ModelListValue,
	modelBalance,
	modelListValue,
	modelNames,
} from "../lib/modelList";
import ModelSelector from "./ModelSelector.vue";
import { AppSelect } from "./ui/select";

// Attributes such as data-field go to the picker itself.
defineOptions({ inheritAttrs: false });

const props = defineProps<{
	modelValue: unknown;
	balance?: string;
	options?: string[];
	placeholder?: string;
	emptyText?: string;
}>();

const emit = defineEmits<{
	"update:modelValue": [value: ModelListValue];
	"update:balance": [value: string];
}>();

const names = computed(() => modelNames(props.modelValue));

function update(value: string | string[]) {
	const picked = Array.isArray(value) ? value : value ? [value] : [];
	emit("update:modelValue", modelListValue(picked, props.modelValue));
}
</script>
