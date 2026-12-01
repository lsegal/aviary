<template>
	<div ref="root" class="pl-2" :class="listClass">
		<!-- A sidebar section's items, the first few then More. With a section
		     key the user can reorder them (#2102). -->
		<SortableList v-if="section" :items="shownRows" :list-class="listClass" indicator="line" alt-arrows
			@reorder="onReorder">
			<template #default="{ item: row, handle }">
				<slot :item="row.item" :order="rowOrder(row.key, handle)" />
			</template>
		</SortableList>
		<template v-else>
			<template v-for="item in shown" :key="itemKey(item)">
				<slot :item="item" />
			</template>
		</template>
		<button v-if="items.length > limit" type="button" :data-testid="moreTestid" :aria-expanded="showAll"
			class="block w-full rounded-lg px-3 py-2 text-left text-sm text-gray-500 transition-colors hover:bg-gray-100 hover:text-gray-900 dark:text-gray-400 dark:hover:bg-gray-800 dark:hover:text-white"
			@click="showAll = !showAll">
			{{ showAll ? "Less" : "More" }}
		</button>
		<p v-if="!items.length && empty" class="px-3 py-2 text-sm text-gray-400 dark:text-gray-500">{{ empty }}</p>
		<span v-if="section" role="status" aria-live="polite" class="sr-only" data-testid="sidebar-order-status">{{ announcement }}</span>
	</div>
</template>

<script setup lang="ts" generic="T">
import ArrowDownIcon from "@heroicons/vue/24/outline/ArrowDownIcon";
import ArrowUpIcon from "@heroicons/vue/24/outline/ArrowUpIcon";
import ArrowUturnLeftIcon from "@heroicons/vue/24/outline/ArrowUturnLeftIcon";
import { computed, nextTick, ref } from "vue";
import { useSidebarOrder } from "../../composables/useSidebarOrder";
import { moveKey } from "../../lib/navPrefs";
import SortableList from "../SortableList.vue";
import type { SidebarItemAction, SidebarRowOrder } from "./types";

const props = withDefaults(
	defineProps<{
		/** The items in the section's default order. */
		items: T[];
		itemKey: (item: T) => string;
		moreTestid: string;
		/** How many items show before More. */
		limit?: number;
		/** Shown when there are no items. */
		empty?: string;
		/** The section's key in the saved order; without one the items don't
		 * reorder. */
		section?: string;
		/** An item's name, for screen-reader announcements. */
		itemLabel?: (item: T) => string;
		/** The spacing between items. */
		listClass?: string;
	}>(),
	{
		limit: 5,
		empty: "",
		section: "",
		itemLabel: undefined,
		listClass: "space-y-0.5",
	},
);

defineSlots<{
	default(props: { item: T; order?: SidebarRowOrder }): unknown;
}>();

const sidebarOrder = useSidebarOrder();
const root = ref<HTMLElement | null>(null);
const showAll = ref(false);
const announcement = ref("");

const arranged = computed(() =>
	props.section
		? sidebarOrder.arrange(props.section, props.items, props.itemKey)
		: props.items,
);
const shown = computed(() =>
	showAll.value ? arranged.value : arranged.value.slice(0, props.limit),
);
const shownRows = computed(() =>
	shown.value.map((item) => ({ key: props.itemKey(item), item })),
);
const keys = computed(() => arranged.value.map(props.itemKey));

function labelOf(key: string): string {
	const item = arranged.value.find((i) => props.itemKey(i) === key);
	return item !== undefined && props.itemLabel ? props.itemLabel(item) : key;
}

/** Saves the section's new order, announces it and keeps the moved row
 * showing and focused. */
async function save(next: string[], moved: string, refocus: boolean) {
	sidebarOrder.save(props.section, next);
	const at = next.indexOf(moved);
	announcement.value = `${labelOf(moved)} moved to position ${at + 1} of ${next.length}`;
	if (at >= props.limit) showAll.value = true;
	if (!refocus) return;
	await nextTick();
	// After a menu closes and hands focus back to its button.
	setTimeout(() => {
		const row = [
			...(root.value?.querySelectorAll<HTMLElement>("li[data-key]") ?? []),
		].find((li) => li.dataset.key === moved);
		row?.querySelector<HTMLElement>("[data-sortable-handle]")?.focus();
	}, 0);
}

function onReorder(shownKeys: string[], moved: string) {
	// Only the shown rows move; the ones behind More keep their places. Focus
	// follows a row moved from the keyboard, not one dropped by the pointer.
	const rest = keys.value.slice(shownKeys.length);
	const fromKeyboard = !!root.value?.contains(document.activeElement);
	void save([...shownKeys, ...rest], moved, fromKeyboard);
}

function move(key: string, delta: number) {
	void save(moveKey(keys.value, key, delta), key, true);
}

function rowOrder(
	key: string,
	handle: Record<string, unknown>,
): SidebarRowOrder {
	const at = keys.value.indexOf(key);
	const actions: SidebarItemAction[] = [
		{
			key: "move-up",
			label: "Move up",
			icon: ArrowUpIcon,
			disabled: at <= 0,
			title: "Alt+↑",
		},
		{
			key: "move-down",
			label: "Move down",
			icon: ArrowDownIcon,
			disabled: at >= keys.value.length - 1,
			title: "Alt+↓",
		},
	];
	if (sidebarOrder.isCustomized(props.section))
		actions.push({
			key: "reset-order",
			label: "Reset order",
			icon: ArrowUturnLeftIcon,
		});
	return {
		handle: { ...handle, "aria-keyshortcuts": "Alt+ArrowUp Alt+ArrowDown" },
		actions,
		select(action: string) {
			if (action === "move-up") move(key, -1);
			else if (action === "move-down") move(key, 1);
			else if (action === "reset-order") {
				sidebarOrder.reset(props.section);
				announcement.value = "Order reset";
			} else return false;
			return true;
		},
	};
}
</script>
