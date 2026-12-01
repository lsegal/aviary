<template>
	<div class="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-black/40 px-3 py-6 sm:py-16"
		@click.self="emit('close')" @keydown.esc="emit('close')">
		<div role="dialog" aria-modal="true" aria-labelledby="add-project-title"
			class="w-full max-w-xl overflow-hidden rounded-2xl bg-white shadow-xl dark:bg-gray-900">
			<form class="px-5 pt-5 sm:px-6" @submit.prevent="start" autocomplete="off">
				<h2 id="add-project-title" class="text-lg font-semibold text-gray-900 dark:text-white">Watch a repository</h2>
				<p class="mt-1 text-sm text-gray-600 dark:text-gray-400">
					{{ effectiveMode === "manual"
						? "Issues are never picked up on their own: jobs start only when you queue them, from scheduled tasks, or from agent tools."
						: "Open issues matching the issue filter (assigned to you by default) are claimed, fixed on their own branch, and opened as pull requests." }}
				</p>

				<label for="add-project-target" class="mt-5 block text-xs font-medium text-gray-700 dark:text-gray-300">
					Repository or project board
				</label>
				<input id="add-project-target" ref="input" v-model="target" type="text" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" spellcheck="false"
					placeholder="owner/repo"
					class="mt-1 w-full rounded-lg border border-gray-300 px-3 py-2 font-mono text-sm focus:border-blue-500 focus:outline-none focus:ring-2 focus:ring-blue-200 dark:border-gray-700 dark:bg-gray-950 dark:text-white" />

				<fieldset class="mt-4" data-testid="add-project-mode">
					<legend class="block text-xs font-medium text-gray-700 dark:text-gray-300">Issue discovery</legend>
					<div class="mt-1 grid gap-2 sm:grid-cols-2">
						<label v-for="option in PROJECT_MODES" :key="option.value" :data-testid="`add-project-mode-${option.value}`"
							class="flex cursor-pointer items-start gap-2 rounded-lg border px-3 py-2 text-sm"
							:class="effectiveMode === option.value ? 'border-blue-500 bg-blue-50 dark:border-blue-400 dark:bg-blue-950/40' : 'border-gray-300 dark:border-gray-700'">
							<input type="radio" name="add-project-mode" :value="option.value" class="mt-0.5"
								:checked="effectiveMode === option.value" @change="picked = option.value" autocomplete="off" />
							<span class="flex flex-col">
								<span class="font-medium text-gray-900 dark:text-white">{{ option.label }}</span>
								<span class="text-xs text-gray-500 dark:text-gray-400">{{ option.hint }}</span>
							</span>
						</label>
					</div>
				</fieldset>

				<section v-if="target.trim()" data-testid="add-project-checks" aria-live="polite"
					class="mt-4 rounded-xl border border-gray-200 bg-gray-50 px-4 py-3 dark:border-gray-800 dark:bg-gray-950">
					<p class="text-xs font-semibold uppercase tracking-wide text-gray-500">
						{{ checking ? "Checking…" : error ? "Can't watch this" : result?.ok ? "Ready to go" : "Needs attention" }}
					</p>
					<p v-if="error" class="mt-2 text-sm text-red-700 dark:text-red-300">{{ error }}</p>
					<ul v-else-if="result" class="mt-2 space-y-1.5 text-sm">
						<li v-for="c in result.checks" :key="c.name" :data-check="c.name" :data-status="c.status"
							class="flex items-start gap-2" :class="c.status === 'info' ? 'text-xs' : ''">
							<CheckIcon :status="c.status" />
							<span v-if="c.status === 'info'" class="text-gray-500 dark:text-gray-400">{{ c.message }}</span>
							<span v-else class="text-gray-700 dark:text-gray-200">
								<b v-if="c.name !== 'fork'" class="font-medium text-gray-900 dark:text-white">{{ checkLabel(c.name) }}:</b>
								{{ c.message }}
								<router-link v-if="c.name === 'skills'" to="/system/skills"
									class="text-blue-600 hover:underline dark:text-blue-400">Manage skills</router-link>
							</span>
						</li>
					</ul>
				</section>

				<p v-if="owner" data-testid="add-project-owned" class="mt-4 text-sm text-amber-700 dark:text-amber-400">
					{{ normalized }} already belongs to agent {{ owner }}.
				</p>

				<p class="mt-4 flex flex-wrap gap-x-4 gap-y-1 text-sm text-gray-600 dark:text-gray-400">
					<span>Up to <b class="text-gray-900 dark:text-white">{{ settings.concurrency }}</b> jobs at once</span>
					<span>{{ settings.merge ? "Merges when CI passes" : "Leaves pull requests for you to merge" }}</span>
					<span>Runs on <b class="text-gray-900 dark:text-white">{{ runsOn }}</b></span>
				</p>
				<p v-if="startError" class="mt-3 text-sm text-red-700 dark:text-red-300">{{ startError }}</p>

				<div class="-mx-5 mt-5 flex flex-wrap items-center gap-2 border-t border-gray-200 px-5 py-4 dark:border-gray-800 sm:-mx-6 sm:px-6">
					<button type="button" class="text-sm text-blue-600 hover:underline disabled:opacity-50 dark:text-blue-400"
						:disabled="!canStart" @click="changeSettings">Change settings first</button>
					<div class="ml-auto flex gap-2">
						<button type="button"
							class="rounded-lg border border-gray-300 px-4 py-2 text-sm text-gray-700 hover:bg-gray-50 dark:border-gray-700 dark:text-gray-200 dark:hover:bg-gray-800"
							@click="emit('close')">Cancel</button>
						<button type="submit" :disabled="!canStart || starting"
							class="rounded-lg bg-blue-600 px-4 py-2 text-sm font-medium text-white hover:bg-blue-700 disabled:opacity-50">
							{{ starting ? "Starting…" : result && !result.ok ? "Start anyway" : "Start watching" }}
						</button>
					</div>
				</div>
			</form>
			<footer class="border-t border-gray-200 bg-gray-50 px-5 py-3 text-xs text-gray-500 dark:border-gray-800 dark:bg-gray-950 dark:text-gray-400 sm:px-6">
				Same from a terminal:
				<code class="rounded border border-gray-200 bg-white px-1.5 py-0.5 font-mono text-gray-800 dark:border-gray-700 dark:bg-gray-900 dark:text-gray-200">aviary project add {{ normalized || "owner/repo" }} --agent {{ agent }}{{ mode === "inherit" ? "" : ` --mode ${mode}` }}</code>
				<p class="mt-1">The project is saved to {{ agent }}'s projects in aviary.yaml and managed in its settings.</p>
			</footer>
		</div>
	</div>
</template>

<script setup lang="ts">
import { computed, h, onMounted, ref } from "vue";
import { useRouter } from "vue-router";
import {
	useAddProject,
	useProjectCheck,
} from "../../composables/useProjectSettings";
import { useProviderStatus } from "../../composables/useProviderAuth";
import {
	type CheckStatus,
	checkLabel,
	globalProjectMode,
	jobModels,
	PROJECTS_SETTINGS_PATH,
	projectOwner,
	settingsFromSection,
} from "../../lib/projectSettings";
import {
	PROJECT_MODES,
	type ProjectMode,
	projectModeOverride,
} from "../../lib/projects";
import { useSettingsStore } from "../../stores/settings";

// agent owns the new project: the agent whose Code Loop board the dialog
// is opened from.
const props = defineProps<{ initial?: string; agent: string }>();
const emit = defineEmits<{
	close: [];
	added: [target: string, agent: string];
}>();

const router = useRouter();
const store = useSettingsStore();
// The CLI providers, so a model such as claude/opus shows as its own spec.
const cliStatus = useProviderStatus({ refreshOnMount: false });
const cliNames = computed(() =>
	(cliStatus.clis.value ?? []).map((cli) => cli.name),
);
// The probe is slow, so it runs here only when nothing is cached yet.
if (cliStatus.clis.value === null) void cliStatus.refresh();
const target = ref(props.initial ?? "");
// The picked mode starts as the global one. Picking the global mode stores
// no override, so the project keeps following it; picking the other mode
// stores that as the project's override (#1461).
const picked = ref<ProjectMode | null>(null);
const globalMode = computed(() => globalProjectMode(store.config));
const effectiveMode = computed(() => picked.value ?? globalMode.value);
const mode = computed(() =>
	projectModeOverride(effectiveMode.value, globalMode.value),
);
const input = ref<HTMLInputElement | null>(null);
// The owning agent's job models, once the config has loaded, pick which CLI
// providers need skills; a reloaded config re-runs the check.
const { result, checking, error } = useProjectCheck(target, () => ({
	agent: props.agent,
	models: store.config
		? jobModels(props.agent, store.config, cliNames.value).map((m) => m.model)
		: undefined,
	...(mode.value === "inherit" ? {} : { mode: mode.value }),
}));
const addProject = useAddProject();
const starting = ref(false);
const startError = ref("");

onMounted(async () => {
	input.value?.focus();
	if (!store.config) await store.fetchConfig();
});

const agent = computed(() => props.agent);

// The checks normalize the target (URLs become owner/repo).
const normalized = computed(() => result.value?.target || target.value.trim());
// The shared projects settings, and the models the owning agent's jobs run on.
const settings = computed(() => settingsFromSection(store.config?.projects));
const runsOn = computed(() => {
	const specs = jobModels(agent.value, store.config, cliNames.value).map(
		(m) => m.spec,
	);
	return specs.length
		? `${agent.value}: ${specs.join(", ")}`
		: `${agent.value} (no model)`;
});
// A project belongs to exactly one agent.
const owner = computed(() => projectOwner(store.config, normalized.value));
const canStart = computed(
	() =>
		!!target.value.trim() &&
		!owner.value &&
		!checking.value &&
		!error.value &&
		!!result.value,
);

async function start() {
	if (!canStart.value) return;
	starting.value = true;
	startError.value = "";
	try {
		await addProject(normalized.value, agent.value, mode.value);
		// The config watcher reloads the server; refresh the copy here so the
		// board shows the new project's agent.
		await store.fetchConfig();
		emit("added", normalized.value, agent.value);
	} catch (e) {
		startError.value = e instanceof Error ? e.message : String(e);
	} finally {
		starting.value = false;
	}
}

function changeSettings() {
	emit("close");
	void router.push(
		`${PROJECTS_SETTINGS_PATH}?${new URLSearchParams({ agent: agent.value, add: normalized.value })}`,
	);
}

const ICONS: Record<CheckStatus, { cls: string; d: string }> = {
	ok: { cls: "text-green-600", d: "M5 10.5l3.5 3.5L15 7" },
	warn: { cls: "text-amber-600", d: "M10 6v5m0 3h.01" },
	fail: { cls: "text-red-600", d: "M6.5 6.5l7 7m0-7l-7 7" },
	info: { cls: "text-gray-400", d: "M10 9v5m0-8h.01" },
};

function CheckIcon(p: { status: CheckStatus }) {
	const icon = ICONS[p.status];
	return h(
		"svg",
		{
			viewBox: "0 0 20 20",
			fill: "none",
			stroke: "currentColor",
			"stroke-width": 2,
			"stroke-linecap": "round",
			class: `mt-0.5 h-4 w-4 shrink-0 ${icon.cls}`,
			"aria-label": p.status,
		},
		[
			p.status === "ok"
				? null
				: h("circle", { cx: 10, cy: 10, r: 8, "stroke-width": 1.5 }),
			h("path", { d: icon.d }),
		],
	);
}
CheckIcon.props = ["status"];
</script>
