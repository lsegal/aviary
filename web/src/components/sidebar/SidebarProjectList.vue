<template>
	<SidebarItemList :items="projects" :item-key="(p) => p.key" :item-label="(p) => p.label"
		:section="sidebarSection('projects', agent)" :limit="Infinity" list-class="space-y-1"
		more-testid="sidebar-projects-more" data-testid="sidebar-agent-projects">
		<!-- An agent's Code Loop projects (#867), which the user can reorder
		     (#2102). Only the order actions sit in a project's "…" menu. -->
		<template #default="{ item: p, order }">
			<div class="group relative mt-1 flex items-center rounded-lg transition-colors" data-testid="project-row"
				:data-project="p.key"
				:class="isActive(p) ? 'bg-gray-100 dark:bg-gray-800' : 'hover:bg-gray-100 dark:hover:bg-gray-800'">
				<router-link :to="p.to" v-bind="order?.handle" draggable="false"
					class="flex min-w-0 flex-1 items-center gap-2 px-3 py-2 text-sm transition-colors"
					:class="isActive(p)
						? 'font-semibold text-gray-950 dark:text-white'
						: 'text-gray-500 group-hover:text-gray-900 dark:text-gray-400 dark:group-hover:text-white'">
					<span class="min-w-0 flex-1 truncate">{{ p.label }}</span>
					<ProjectManualBadge v-if="p.manual && !p.loading" />
					<ProjectLoadingBadge v-if="p.loading" />
					<ProjectRunningBadge v-else :running="p.running ?? 0" />
				</router-link>
				<SidebarItemMenu v-if="order" :label="p.label" :actions="order.actions" testid="project-menu-button"
					@select="(key) => order?.select(key)" />
			</div>
		</template>
	</SidebarItemList>
</template>

<script setup lang="ts">
import { sidebarSection } from "../../lib/sidebarOrder";
import ProjectLoadingBadge from "../projects/ProjectLoadingBadge.vue";
import ProjectManualBadge from "../projects/ProjectManualBadge.vue";
import ProjectRunningBadge from "../projects/ProjectRunningBadge.vue";
import SidebarItemList from "./SidebarItemList.vue";
import SidebarItemMenu from "./SidebarItemMenu.vue";

/** A project's sidebar link. */
export interface SidebarProject {
	key: string;
	label: string;
	to: string;
	running?: number;
	loading?: boolean;
	manual?: boolean;
}

defineProps<{
	agent: string;
	projects: SidebarProject[];
	isActive: (p: SidebarProject) => boolean;
}>();
</script>
