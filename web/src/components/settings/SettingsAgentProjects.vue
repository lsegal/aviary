<template>
	<div class="space-y-5 p-4" data-testid="agent-projects">
		<section :class="CARD" data-testid="agent-project-list">
			<h3 :class="CARD_HEAD">
				Projects <span :class="CARD_NOTE">GitHub projects {{ agentLabel }} owns. Their jobs run on {{ agentLabel }}'s model and fallbacks</span>
			</h3>
			<div class="space-y-4 p-4">
				<p v-if="!targets.length" class="rounded-lg border border-dashed border-gray-300 px-3 py-2 text-xs text-gray-500 dark:border-gray-700 dark:text-gray-400">
					{{ agentLabel }} owns no projects yet.
				</p>
				<ul v-else class="divide-y divide-gray-200 rounded-lg border border-gray-200 dark:divide-gray-800 dark:border-gray-800">
					<li v-for="t in orderedTargets" :key="t" data-testid="agent-project" :data-target="t"
						class="flex items-center gap-2 px-3 py-2" :class="t === selected ? 'bg-blue-50 dark:bg-blue-950/30' : ''">
						<button type="button" class="min-w-0 flex-1 truncate text-left font-mono text-sm text-gray-900 dark:text-white"
							:aria-pressed="t === selected" @click="selectProject(t)">{{ t }}</button>
						<router-link :to="projectPath(agent.name, t)" class="text-xs text-blue-600 hover:underline dark:text-blue-400">Board</router-link>
						<button v-if="savedTargets.includes(t)" type="button" :class="ICON_BTN" :aria-label="`Delete ${t}`"
							title="Delete project" @click="deleting = t">✕</button>
						<button v-else type="button" :class="ICON_BTN" :aria-label="`Remove ${t}`"
							title="Not saved yet" @click="removeProject(t)">✕</button>
					</li>
				</ul>
				<form class="space-y-2" @submit.prevent="addProject" autocomplete="off">
					<label class="block">
						<span :class="LABEL">Add a repository or project board</span>
						<div class="flex gap-2">
							<input ref="newTargetInput" v-model="newTarget" type="text" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" spellcheck="false" placeholder="owner/repo"
								:class="[INPUT, 'font-mono']" data-field="new_project" />
							<button type="submit" :disabled="!canAdd"
								class="shrink-0 rounded-lg bg-blue-600 px-3 py-1.5 text-sm font-medium text-white hover:bg-blue-700 disabled:opacity-50">Add</button>
						</div>
					</label>
					<p v-if="newTarget.trim()" data-testid="new-project-check" class="text-xs"
						:class="checkError || (checkResult && !checkResult.ok) ? 'text-amber-700 dark:text-amber-400' : 'text-gray-500'">
						{{ checkNote }}
					</p>
				</form>
				<p class="text-xs text-gray-500 dark:text-gray-400">Save Changes writes the projects to {{ agentLabel }} in aviary.yaml; the running watch picks them up right away.
					Every project runs under the shared settings below.
					<router-link :to="`/agents/${encodeURIComponent(agent.name)}/projects`" data-testid="agent-board-link" class="text-blue-600 hover:underline dark:text-blue-400">Open {{ agentLabel }}'s board</router-link>.</p>
			</div>
		</section>

		<section :class="CARD" data-testid="agent-project-job-chain">
			<h3 :class="CARD_HEAD">Jobs run on <ProjectScopeChip v-if="selected" :target="selected" /> <span :class="CARD_NOTE" data-testid="job-models-source">{{ modelsSourceNote }}, then down its fallbacks when quota runs out</span></h3>
			<div class="space-y-2 p-4">
				<p v-if="!models.length" class="text-sm text-red-600 dark:text-red-400" data-testid="agent-problem">
					{{ agentLabel }} has no model a job can run on. Set one on its Settings page.
				</p>
				<ol v-else class="space-y-2" data-testid="job-models">
					<li v-for="(m, i) in models" :key="m.spec" :data-spec="m.spec"
						class="flex flex-wrap items-center gap-x-3 gap-y-1 rounded-xl border border-gray-200 px-4 py-2 dark:border-gray-800">
						<span class="w-4 text-sm text-gray-500">{{ i + 1 }}</span>
						<b class="font-mono text-sm text-gray-900 dark:text-white">{{ m.spec }}</b>
						<span class="text-xs text-gray-500">{{ i === 0 ? "model" : "fallback" }}<template v-if="m.spec.startsWith('aviary/')"> · runs on the agent itself</template></span>
					</li>
				</ol>
			</div>
		</section>

		<section v-if="selected" :class="CARD" data-testid="project-scope-panel" :data-target="selected">
			<h3 :class="CARD_HEAD">Project settings <span :class="CARD_NOTE">Each project's own settings, one tab per project</span></h3>
			<ProjectSettingsTabs :model-value="selected" :targets="orderedTargets" @update:model-value="selectProject" />
			<p class="flex flex-wrap items-center gap-2 px-4 pt-3 text-xs text-gray-600 dark:text-gray-300" data-testid="project-scope-line">
				<ProjectScopeChip :target="selected" />
				<span>Changes on this tab apply to {{ selected }} only. What it doesn't override comes from {{ agentLabel }} and the shared settings below.</span>
			</p>
			<div class="space-y-5 p-2 sm:p-4">
		<section :class="CARD" data-testid="agent-project-models">
			<h3 :class="CARD_HEAD">Job models <ProjectScopeChip :target="selected" /> <span :class="CARD_NOTE">The provider and model {{ selected }}'s jobs run on</span></h3>
			<div class="space-y-3 p-4">
				<div :class="scopeClass(!!selectedModels.model)" :data-overridden="!!selectedModels.model" data-testid="project-models-scope" class="space-y-3">
				<div class="flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400" data-testid="project-models-source">
					<span :class="pillClass(!!selectedModels.model)">{{ selectedModels.model ? "Overridden" : "Inherited" }}</span>
					<template v-if="!selectedModels.model">Inherited from {{ inheritedFrom }}
						<button v-if="inheritedModel" type="button" data-testid="project-models-override" :class="LINK_BTN"
							@click="setModels(inheritedModel, inheritedFallbacks)">Override for this project</button>
					</template>
					<template v-else>Overridden for this project. Clear the model to go back to {{ inheritedFrom }}.
						<button type="button" data-testid="project-models-reset" :class="LINK_BTN" @click="setModels('', [])">Reset to inherited</button>
					</template>
				</div>
				<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
					<label class="block">
						<span :class="LABEL">Model</span>
						<PrimaryModelSelector :model-value="selectedModels.models" :balance="selectedBalance" :options="cliModelOptions" data-field="project_model"
							:placeholder="inheritedModel || 'No model'" empty-text="No installed, signed-in CLI provider has this model"
							@update:model-value="setModels(modelNames($event), selectedModels.fallbacks)" @update:balance="setBalance" />
					</label>
					<label class="block">
						<span :class="LABEL">Fallbacks</span>
						<ModelSelector :model-value="selectedModels.fallbacks" :options="cliModelOptions" multiple data-field="project_fallbacks"
							:placeholder="selectedModels.model ? 'Add fallbacks…' : 'Pick a model first'"
							@update:model-value="setModels(selectedModels.model, Array.isArray($event) ? $event : [])" />
					</label>
				</div>
				</div>
				<p class="text-xs text-gray-500 dark:text-gray-400">Models of installed CLI providers. Pick several models to
					balance new jobs across them; fallbacks are tried in order once every model is out of quota or its
					provider fails. Leave the model empty to inherit. New jobs and retries use them; running jobs keep the
					model they started on.</p>
				<div v-for="row in kindRows" :key="row.kind" class="border-t border-gray-200 pt-3 dark:border-gray-800"
					:data-testid="`project-${row.kind}-models`">
					<div :class="scopeClass(!!row.models.model)" :data-overridden="!!row.models.model">
					<div class="mb-2 flex flex-wrap items-center gap-2">
						<span class="text-sm font-medium text-gray-700 dark:text-gray-300">{{ row.title }}</span>
						<span :class="pillClass(!!row.models.model)">{{ row.models.model ? "Overridden" : "Inherited" }}</span>
						<span class="text-xs text-gray-500 dark:text-gray-400" :data-testid="`project-${row.kind}-models-source`">
							{{ row.models.model ? "Overridden for these jobs." : `Inherited from ${row.inheritedFrom}` }}
						</span>
						<button v-if="row.models.model" type="button" :data-testid="`project-${row.kind}-models-reset`" :class="LINK_BTN"
							@click="setModels('', [], row.kind)">Reset to inherited</button>
						<button v-else-if="row.inheritedSpec" type="button" :data-testid="`project-${row.kind}-models-override`" :class="LINK_BTN"
							@click="setModels(row.inheritedSpec, [], row.kind)">Override for this project</button>
					</div>
					<div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
						<label class="block">
							<span :class="LABEL">Model</span>
							<PrimaryModelSelector :model-value="row.models.models" :balance="selectedBalance" :options="cliModelOptions" :data-field="`project_${row.kind}_model`"
								:placeholder="row.placeholder" empty-text="No installed, signed-in CLI provider has this model"
								@update:model-value="setModels(modelNames($event), row.models.fallbacks, row.kind)" @update:balance="setBalance" />
						</label>
						<label v-if="row.kind !== 'unblock'" class="block">
							<span :class="LABEL">Fallbacks</span>
							<ModelSelector :model-value="row.models.fallbacks" :options="cliModelOptions" multiple
								:data-field="`project_${row.kind}_fallbacks`"
								:placeholder="row.models.model ? 'Add fallbacks…' : 'Pick a model first'"
								@update:model-value="setModels(row.models.model, Array.isArray($event) ? $event : [], row.kind)" />
						</label>
					</div>
					</div>
				</div>
			</div>
		</section>

		<section :class="CARD" data-testid="agent-project-mode">
			<h3 :class="CARD_HEAD">Issue discovery <ProjectScopeChip :target="selected" /> <span :class="CARD_NOTE">How work reaches {{ selected }}</span></h3>
			<div class="space-y-2 p-4">
				<div class="flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400" data-testid="project-mode-source">
					<span :class="pillClass(modeOverridden)">{{ modeOverridden ? "Overridden" : "Inherited" }}</span>
					<template v-if="!modeOverridden">Follows the shared setting: {{ globalModeLabel }}</template>
					<template v-else>Set for this project (shared: {{ globalModeLabel }})
						<button type="button" data-testid="project-mode-reset" :class="LINK_BTN"
							@click="store(withMode(section, selected, 'inherit'))">Reset to inherited</button>
					</template>
				</div>
				<div :class="scopeClass(modeOverridden)" :data-overridden="modeOverridden" class="grid grid-cols-1 gap-2 sm:grid-cols-2">
					<label v-for="option in PROJECT_MODES" :key="option.value" :data-testid="`project-mode-option-${option.value}`"
						class="flex cursor-pointer items-start gap-2 rounded-lg border px-3 py-2 text-sm"
						:class="selectedMode === option.value ? 'border-blue-500 bg-blue-50 dark:border-blue-400 dark:bg-blue-950/40' : 'border-gray-300 dark:border-gray-700'">
						<input type="radio" name="project-mode" data-field="mode" :value="option.value" class="mt-0.5"
							:checked="selectedMode === option.value" @change="store(withMode(section, selected, projectModeOverride(option.value, globalMode)))" autocomplete="off" />
						<span class="flex flex-col">
							<span class="font-medium text-gray-900 dark:text-white">{{ option.label }}</span>
							<span class="text-xs text-gray-500 dark:text-gray-400">{{ option.hint }}</span>
						</span>
					</label>
				</div>
			</div>
		</section>

		<section :class="CARD" data-testid="agent-project-finished-ttl">
			<h3 :class="CARD_HEAD">Finished jobs <ProjectScopeChip :target="selected" /> <span :class="CARD_NOTE">How long {{ selected }}'s done and failed jobs are kept</span></h3>
			<div class="space-y-2 p-4">
				<div class="flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400" data-testid="project-finished-ttl-source">
					<span :class="pillClass(!!selectedTTL)">{{ selectedTTL ? "Overridden" : "Inherited" }}</span>
					<template v-if="!selectedTTL">Inherited from the global setting: {{ globalTTL }}
						<button type="button" data-testid="project-finished-ttl-override" :class="LINK_BTN"
							@click="setTTL(globalTTL)">Override for this project</button>
					</template>
					<template v-else>
						Overridden for this project: {{ selectedTTL }} (global: {{ globalTTL }})
						<button type="button" data-testid="project-finished-ttl-reset" :class="LINK_BTN"
							@click="setTTL('')">Reset to inherited</button>
					</template>
				</div>
				<label class="block max-w-xs" :class="scopeClass(!!selectedTTL)" :data-overridden="!!selectedTTL">
					<span :class="LABEL">Keep done and failed jobs for</span>
					<input :value="selectedTTL" type="text" data-field="finished_ttl" :class="INPUT"
						:placeholder="`Inherit (global: ${globalTTL})`" @change="setTTL(($event.target as HTMLInputElement).value)" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" />
					<span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">Such as 336h, 14d or 2w; 0 keeps them
						until cleared. Empty follows the global setting.</span>
				</label>
			</div>
		</section>

		<section :class="CARD" data-testid="agent-project-concurrency">
			<h3 :class="CARD_HEAD">Concurrency <ProjectScopeChip :target="selected" /> <span :class="CARD_NOTE">How many of {{ selected }}'s jobs run at once</span></h3>
			<div class="space-y-2 p-4">
				<div class="flex flex-wrap items-center gap-2 text-xs text-gray-500 dark:text-gray-400" data-testid="project-concurrency-source">
					<span :class="pillClass(selectedConcurrency !== undefined)">{{ selectedConcurrency !== undefined ? "Overridden" : "Inherited" }}</span>
					<template v-if="selectedConcurrency === undefined">Uses the shared limit: {{ globalLimit }}</template>
					<template v-else>
						Limited for this project: {{ selectedConcurrency }} (shared: {{ globalLimit }})
						<button type="button" data-testid="project-concurrency-reset" :class="LINK_BTN"
							@click="setConcurrency('')">Reset to inherited</button>
					</template>
				</div>
				<label class="block max-w-xs" :class="scopeClass(selectedConcurrency !== undefined)" :data-overridden="selectedConcurrency !== undefined">
					<span :class="LABEL">Max running jobs</span>
					<input :key="`${selected}:${selectedConcurrency ?? ''}`" :value="selectedConcurrency ?? ''" type="number" min="1" step="1" inputmode="numeric"
						data-field="project_concurrency" :class="INPUT" :placeholder="`Inherit (shared: ${globalLimit})`"
						@change="setConcurrency(($event.target as HTMLInputElement).value)" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" />
					<span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">Caps how many of this project's jobs run
						at once, under the shared Concurrency, which stays the ceiling across all projects (a value above it acts
						as it). Fix, merge, discuss and scheduled-task runs all count. Empty uses the shared limit.</span>
				</label>
				<p v-if="concurrencyError" data-testid="project-concurrency-error" class="text-sm text-amber-700 dark:text-amber-400">{{ concurrencyError }}</p>
				<label class="block max-w-xs" :class="scopeClass(selectedReserve !== undefined)" :data-overridden="selectedReserve !== undefined">
					<span :class="LABEL">Reserved slots</span>
					<input :key="`${selected}:reserve:${selectedReserve ?? ''}`" :value="selectedReserve ?? ''" type="number" min="1" step="1" inputmode="numeric"
						data-field="project_reserve" :class="INPUT" placeholder="None"
						@change="setReserve(($event.target as HTMLInputElement).value)" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" />
					<span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">Keeps this many of the shared slots for this
						project alone, so it starts work as soon as it has some, even while other projects fill every other slot.
						Other projects never take them, even while it is idle. At most Max running jobs; every project's reserve
						together fits under the shared Concurrency ({{ reservedOthers }} reserved by other projects). Empty reserves
						none.</span>
				</label>
				<p v-if="reserveError" data-testid="project-reserve-error" class="text-sm text-amber-700 dark:text-amber-400">{{ reserveError }}</p>
			</div>
		</section>

		<section :class="CARD" data-testid="agent-project-reports">
			<h3 :class="CARD_HEAD">Reports <ProjectScopeChip :target="selected" /> <span :class="CARD_NOTE">Send {{ selected }}'s job events through an Aviary agent's channels</span></h3>
			<div class="space-y-4 p-4">
				<label class="flex cursor-pointer items-center gap-3 text-sm text-gray-800 dark:text-gray-200">
					<SwitchRoot :checked="reports.enabled" aria-label="Send job reports" data-field="reports"
						class="relative inline-flex h-6 w-11 shrink-0 items-center rounded-full transition-colors focus:outline-none"
						:class="reports.enabled ? 'bg-blue-600' : 'bg-gray-200 dark:bg-gray-700'"
						@update:checked="setReports">
						<SwitchThumb class="inline-block h-5 w-5 transform rounded-full bg-white shadow transition-transform"
							:class="reports.enabled ? 'translate-x-[110%]' : 'translate-x-[10%]'" />
					</SwitchRoot>
					Send job reports
				</label>
				<template v-if="reports.enabled">
					<label class="block max-w-xs">
						<span :class="LABEL">Aviary agent</span>
						<AppSelect :model-value="reports.agent" data-field="reports_agent" class="mt-1"
							placeholder="Choose an agent…" :options="reportAgentOptions.map((a) => ({ value: a, label: a }))"
							@update:model-value="updateReports({ agent: $event })" />
					</label>
					<div>
						<span :class="LABEL">Targets</span>
						<ul class="space-y-2">
							<li v-for="(t, i) in reportTargets" :key="i" data-testid="report-target" class="flex flex-wrap items-center gap-2">
								<AppSelect :model-value="t.channel" class="w-44 shrink-0" :aria-label="`Target ${i + 1} channel`"
									placeholder="Send to…" :options="reportChannels(t.channel)"
									@update:model-value="setReportTarget(i, $event, t.id)" />
								<div v-if="t.channel === 'session'" class="min-w-0 flex-1">
									<SessionSelect :agent="reports.agent" :model-value="t.id"
										:aria-label="`Target ${i + 1} session`"
										@update:model-value="setReportTarget(i, t.channel, $event)" />
								</div>
								<button type="button" :class="ICON_BTN" :aria-label="`Remove target ${i + 1}`" @click="removeReportTarget(i)">✕</button>
							</li>
						</ul>
						<button type="button" class="mt-2 rounded-md px-2 py-0.5 text-xs text-blue-600 hover:bg-blue-50 dark:text-blue-400 dark:hover:bg-blue-950/40"
							@click="updateReports({ targets: [...reports.targets, ''] })">Add a target</button>
					</div>
					<fieldset>
						<legend :class="LABEL">Report when a job is</legend>
						<div class="flex flex-wrap gap-4">
							<label v-for="e in REPORT_EVENTS" :key="e.key" class="flex items-center gap-2 text-sm text-gray-800 dark:text-gray-200">
								<input type="checkbox" :checked="reports.events.includes(e.key)" :data-field="`report_${e.key}`"
									@change="toggleReportEvent(e.key)" autocomplete="off" />
								{{ e.label }}
							</label>
						</div>
					</fieldset>
					<p v-if="reportsProblem" data-testid="reports-error" class="text-sm text-amber-700 dark:text-amber-400">{{ reportsProblem }} Reports are not saved until this is fixed.</p>
				</template>
			</div>
		</section>
			</div>
		</section>

		<section :class="CARD">
			<h3 :class="CARD_HEAD">YAML <span :class="CARD_NOTE">Only what differs from defaults ends up in aviary.yaml</span></h3>
			<pre data-testid="agent-project-yaml"
				class="overflow-x-auto rounded-b-xl bg-gray-50 px-4 py-3 font-mono text-xs text-gray-800 dark:bg-gray-900 dark:text-gray-200">{{ yaml || "# Every setting is a default, so nothing is written." }}</pre>
		</section>

		<DeleteProjectDialog :target="deleting" @close="deleting = ''" @deleted="onDeleted" />
	</div>
</template>

<script setup lang="ts">
import { SwitchRoot, SwitchThumb } from "radix-vue";
import { computed, nextTick, ref, watch } from "vue";
import { useRoute, useRouter } from "vue-router";
import { useProjectCheck } from "../../composables/useProjectSettings";
import { useProviderStatus } from "../../composables/useProviderAuth";
import { useSidebarOrder } from "../../composables/useSidebarOrder";
import { channelName, channelTarget } from "../../lib/channels";
import { modelBalance, modelNames } from "../../lib/modelList";
import {
	type AgentProjectsSection,
	agentProjectsYAML,
	globalConcurrency,
	globalFinishedTTL,
	globalProjectMode,
	isListed,
	type JobModelKind,
	type JobModelsConfig,
	jobModelOverride,
	jobModels,
	jobModelsSource,
	joinReportTarget,
	type ProjectReports,
	parseProjectConcurrency,
	parseProjectReserve,
	projectConcurrency,
	projectFinishedTTL,
	projectJobModels,
	projectMode,
	projectOwner,
	projectReserve,
	projectTargets,
	REPORT_EVENTS,
	reportsError,
	reportsFromSection,
	reservedByOthers,
	sharedUnblockModel,
	splitReportTarget,
	withConcurrency,
	withFinishedTTL,
	withJobModels,
	withMode,
	withoutProject,
	withProject,
	withReports,
	withReserve,
} from "../../lib/projectSettings";
import {
	PROJECT_MODES,
	projectModeOverride,
	projectPath,
} from "../../lib/projects";
import { sidebarSection } from "../../lib/sidebarOrder";
import { type AgentEntry, useSettingsStore } from "../../stores/settings";
import ModelSelector from "../ModelSelector.vue";
import PrimaryModelSelector from "../PrimaryModelSelector.vue";
import DeleteProjectDialog from "../projects/DeleteProjectDialog.vue";
import SessionSelect from "../SessionSelect.vue";
import { AppSelect } from "../ui/select";
import ProjectScopeChip from "./ProjectScopeChip.vue";
import ProjectSettingsTabs from "./ProjectSettingsTabs.vue";

const props = defineProps<{
	/** The agent whose projects are edited; its projects field is updated in place. */
	agent: AgentEntry;
	/** The draft config, for models.defaults, the other agents and their channels. */
	config: Omit<JobModelsConfig, "agents"> & { agents: AgentEntry[] };
}>();

const CARD =
	"rounded-xl border border-gray-200 bg-white dark:border-gray-800 dark:bg-gray-950";
const CARD_HEAD =
	"flex flex-wrap items-baseline gap-x-2 border-b border-gray-200 px-4 py-3 text-sm font-semibold text-gray-900 dark:border-gray-800 dark:text-white";
const CARD_NOTE = "text-xs font-normal text-gray-500 dark:text-gray-400";
const LABEL =
	"mb-1 flex items-center gap-2 text-xs font-medium text-gray-700 dark:text-gray-300";
const INPUT =
	"w-full rounded-lg border border-gray-300 px-3 py-2 text-sm focus:border-blue-500 focus:outline-none dark:border-gray-700 dark:bg-gray-900 dark:text-white";
const LINK_BTN =
	"text-xs font-medium text-blue-600 hover:underline dark:text-blue-400";
// A project's own override has an accent rule and an inherited value a
// muted one, so the two read differently at a glance (#2104).
const scopeClass = (overridden: boolean) =>
	overridden
		? "border-l-4 border-blue-500 pl-3 dark:border-blue-400"
		: "border-l-4 border-gray-200 pl-3 opacity-80 dark:border-gray-700";
const pillClass = (overridden: boolean) =>
	overridden
		? "rounded-full bg-blue-600 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-white dark:bg-blue-500"
		: "rounded-full bg-gray-100 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-wide text-gray-500 dark:bg-gray-800 dark:text-gray-400";
const ICON_BTN =
	"rounded-md px-1.5 text-sm text-gray-500 hover:bg-gray-100 disabled:opacity-30 dark:hover:bg-gray-800";

const route = useRoute();
// The CLI providers, so a model such as claude/opus shows as its own spec.
const cliStatus = useProviderStatus({ refreshOnMount: false });
const cliNames = computed(() =>
	(cliStatus.clis.value ?? []).map((cli) => cli.name),
);
// The probe is slow, so it runs here only when nothing is cached yet.
if (cliStatus.clis.value === null) void cliStatus.refresh();

const agentLabel = computed(() => props.agent.name || "This agent");
// The shared job model, when set, replaces every agent's for its projects.
const overridden = computed(
	() => jobModelOverride(props.config, cliNames.value).length > 0,
);
const section = computed<AgentProjectsSection>(
	() => props.agent.projects ?? [],
);
const targets = computed(() => projectTargets(section.value));

/** Stores the agent's projects, dropping them once there are none. */
function store(next: AgentProjectsSection) {
	props.agent.projects = next.length ? next : undefined;
}

// ── Projects ────────────────────────────────────────────────────────────────

const queryTarget = (key: string) =>
	typeof route.query[key] === "string" ? route.query[key].trim() : "";
// The projects in the user's sidebar order (#2102), which the tabs follow.
const sidebarOrder = useSidebarOrder();
const orderedTargets = computed(() =>
	sidebarOrder.arrange(
		sidebarSection("projects", props.agent.name),
		targets.value,
		(t) => t,
	),
);
const selected = ref(queryTarget("project") || orderedTargets.value[0] || "");
watch(orderedTargets, (list) => {
	if (!list.includes(selected.value)) selected.value = list[0] ?? "";
});
// Choosing a project is deep-linkable as ?project=owner/repo (#2104).
const router = useRouter();
function selectProject(target: string) {
	selected.value = target;
	void router.replace({ query: { ...route.query, project: target } });
}

const newTarget = ref("");
// The sidebar's + Add project opens this page with ?new to focus the input.
const newTargetInput = ref<HTMLInputElement | null>(null);
watch(
	() => route.query.new,
	async (v) => {
		if (v === undefined) return;
		await nextTick();
		newTargetInput.value?.focus();
	},
	{ immediate: true },
);
const check = useProjectCheck(newTarget, () => ({
	agent: props.agent.name,
	models: jobModels(props.agent.name, props.config, cliNames.value).map(
		(m) => m.model,
	),
}));
const checkResult = check.result;
const checkError = check.error;
// The checks normalize the target (URLs become owner/repo).
const normalized = computed(
	() => checkResult.value?.target || newTarget.value.trim(),
);
const otherOwner = computed(() => {
	const owner = projectOwner(props.config, normalized.value);
	return owner && owner !== props.agent.name ? owner : "";
});
const canAdd = computed(
	() =>
		!!newTarget.value.trim() &&
		!check.checking.value &&
		!checkError.value &&
		!!checkResult.value &&
		!otherOwner.value &&
		!isListed(section.value, normalized.value),
);
const checkNote = computed(() => {
	if (check.checking.value) return "Checking…";
	if (checkError.value) return `Can't watch this: ${checkError.value}`;
	if (otherOwner.value)
		return `${normalized.value} already belongs to agent ${otherOwner.value}. A project has exactly one agent.`;
	if (isListed(section.value, normalized.value))
		return `${agentLabel.value} already owns ${normalized.value}.`;
	if (!checkResult.value) return "";
	const problems = checkResult.value.checks.filter(
		(c) => c.status === "warn" || c.status === "fail",
	);
	return problems.length
		? problems.map((c) => c.message).join(" ")
		: "Ready to go.";
});

function addProject() {
	if (!canAdd.value) return;
	const target = normalized.value;
	store(withProject(section.value, target));
	selected.value = target;
	newTarget.value = "";
}

function removeProject(target: string) {
	store(withoutProject(section.value, target));
}

// The agent's projects as last saved. One added here but not saved yet is
// dropped from the draft; a saved one is deleted with project_remove, which
// stops its jobs and rewrites aviary.yaml itself.
const settingsStore = useSettingsStore();
const savedTargets = computed(() =>
	projectTargets(
		settingsStore.config?.agents.find((a) => a.name === props.agent.name)
			?.projects,
	),
);

// The saved project whose ✕ opened the delete confirmation.
const deleting = ref("");

async function onDeleted(target: string) {
	deleting.value = "";
	removeProject(target);
	await settingsStore.fetchConfig();
}

// A project handed over from the board's Add project dialog goes through
// the Add form: it is checked and normalized like a typed one and listed
// once the check passes, or left in the field with the reason it can't be.
const handedOver = queryTarget("add");
if (handedOver) {
	newTarget.value = handedOver;
	const stop = watch(check.checking, (busy) => {
		if (busy) return;
		stop();
		if (newTarget.value.trim() === handedOver) addProject();
	});
}

// The selected project's job models: its own override (#1905), else the
// shared job model, else the agent's.
const models = computed(() =>
	jobModels(props.agent.name, props.config, cliNames.value, selected.value),
);
const modelsSource = computed(() =>
	jobModelsSource(
		props.agent.name,
		props.config,
		cliNames.value,
		selected.value,
	),
);
const modelsSourceNote = computed(() => {
	if (modelsSource.value === "project")
		return `${selected.value}'s own model in place of ${agentLabel.value}'s`;
	if (modelsSource.value === "shared")
		return `The shared job model (project override) in place of ${agentLabel.value}'s`;
	return `${agentLabel.value}'s model`;
});
const selectedModels = computed(() =>
	projectJobModels(section.value, selected.value),
);
// What the selected project would run on without its own override.
const inheritedModel = computed(
	() =>
		jobModels(props.agent.name, props.config, cliNames.value)[0]?.spec ?? "",
);
const inheritedFallbacks = computed(() =>
	jobModels(props.agent.name, props.config, cliNames.value)
		.slice(1)
		.map((m) => m.spec),
);
const inheritedFrom = computed(() =>
	overridden.value
		? `the shared job model: ${inheritedModel.value}`
		: `${agentLabel.value}: ${inheritedModel.value || "no model"}`,
);
// Installed, signed-in CLI providers' models, which project jobs can run on.
const cliModelOptions = computed(() =>
	(cliStatus.clis.value ?? [])
		.filter((cli) => cli.installed && cli.auth !== "signed out")
		.flatMap((cli) => cli.models),
);
function setModels(
	model: string | readonly string[],
	fallbacks: readonly string[],
	kind: JobModelKind = "",
) {
	// An inherited list, such as the shared unblock models, arrives as one
	// comma-separated line.
	const list = typeof model === "string" ? model.split(/,\s*/) : model;
	store(withJobModels(section.value, selected.value, list, fallbacks, kind));
}
// How the selected project's model lists balance new jobs (#2718); one
// setting covers its job, merge, discuss and unblock models.
const selectedBalance = computed(() =>
	modelBalance(
		(section.value ?? []).find(
			(p) => p.target.trim().toLowerCase() === selected.value.toLowerCase(),
		)?.model_balance,
	),
);
function setBalance(value: string) {
	store(
		(section.value ?? []).map((p) => {
			if (p.target.trim().toLowerCase() !== selected.value.toLowerCase())
				return p;
			const rest = { ...p };
			if (modelBalance(value) === "round_robin") delete rest.model_balance;
			else rest.model_balance = value;
			return rest;
		}),
	);
}
// The selected project's own merge, discuss and unblock models (#1909): an
// empty model inherits the project's job model, or for unblock the shared
// unblock settings.
const kindRows = computed(() => {
	const jobModel = selectedModels.value.model || inheritedModel.value;
	const jobFrom = selectedModels.value.model
		? `this project's model: ${jobModel}`
		: inheritedFrom.value;
	const unblock = sharedUnblockModel(props.config);
	const rows: {
		kind: Exclude<JobModelKind, "">;
		title: string;
		inheritedFrom: string;
		/** The model Override for this project starts from, if any. */
		inheritedSpec: string;
		placeholder: string;
	}[] = [
		{
			kind: "merge",
			title: "Merge jobs (gh-safe-merge)",
			inheritedFrom: jobFrom,
			inheritedSpec: jobModel,
			placeholder: jobModel || "No model",
		},
		{
			kind: "discuss",
			title: "Discuss jobs (gh-discuss)",
			inheritedFrom: jobFrom,
			inheritedSpec: jobModel,
			placeholder: jobModel || "No model",
		},
		{
			kind: "unblock",
			title: "Stuck-job watchdog",
			inheritedFrom: unblock
				? `the shared unblock setting: ${unblock}`
				: "the coding agent",
			inheritedSpec: unblock,
			placeholder: unblock || "The coding agent",
		},
	];
	return rows.map((row) => ({
		...row,
		models: projectJobModels(section.value, selected.value, row.kind),
	}));
});

// The selected project's effective mode (#1307). Picking the global mode
// removes the project's override and picking the other stores it (#1461).
const globalMode = computed(() => globalProjectMode(props.config));
const selectedMode = computed(() =>
	projectMode(section.value, selected.value, globalMode.value),
);

// Picking the global mode removes the override, so a project overrides the
// mode exactly when its effective mode differs.
const modeOverridden = computed(() => selectedMode.value !== globalMode.value);
const globalModeLabel = computed(
	() =>
		PROJECT_MODES.find((m) => m.value === globalMode.value)?.label ??
		globalMode.value,
);

// The selected project's finished_ttl override (#1460), empty to follow the
// shared value.
const selectedTTL = computed(() =>
	projectFinishedTTL(section.value, selected.value),
);
const globalTTL = computed(() => globalFinishedTTL(props.config));
function setTTL(ttl: string) {
	store(withFinishedTTL(section.value, selected.value, ttl));
}

// The selected project's own concurrency limit (#2696), undefined to use
// only the shared one. An invalid entry, or one below the project's reserved
// slots (#3574), is reported and not saved.
const selectedConcurrency = computed(() =>
	projectConcurrency(section.value, selected.value),
);
const globalLimit = computed(() => globalConcurrency(props.config));
const concurrencyError = ref("");
watch(selected, () => {
	concurrencyError.value = "";
});
function setConcurrency(raw: string) {
	const parsed = parseProjectConcurrency(raw, selectedReserve.value);
	if ("error" in parsed) {
		concurrencyError.value = parsed.error;
		return;
	}
	concurrencyError.value = "";
	store(withConcurrency(section.value, selected.value, parsed.value));
}

// The selected project's reserved slots (#2698), undefined for none.
const selectedReserve = computed(() =>
	projectReserve(section.value, selected.value),
);
const reservedOthers = computed(() =>
	reservedByOthers(props.config, selected.value),
);
const reserveError = ref("");
watch(selected, () => {
	reserveError.value = "";
});
function setReserve(raw: string) {
	const parsed = parseProjectReserve(raw, {
		own: selectedConcurrency.value,
		global: globalLimit.value,
		others: reservedOthers.value,
	});
	if ("error" in parsed) {
		reserveError.value = parsed.error;
		return;
	}
	reserveError.value = "";
	store(withReserve(section.value, selected.value, parsed.value));
}

// ── Reports ─────────────────────────────────────────────────────────────────

// The selected project's reports form. It is written back to the section
// only while it is valid, so a half-filled form never reaches aviary.yaml.
const reports = ref<ProjectReports>(
	reportsFromSection(section.value, selected.value),
);
watch(selected, (target) => {
	reports.value = reportsFromSection(section.value, target);
});

function updateReports(patch: Partial<ProjectReports>) {
	reports.value = { ...reports.value, ...patch };
}

const agentNames = computed(() =>
	props.config.agents.map((a) => a.name).filter(Boolean),
);
// Keep a saved agent that is no longer configured selectable, so the error
// below explains it instead of the picker silently showing nothing.
const reportAgentOptions = computed(() => {
	const cur = reports.value.agent;
	return cur && !agentNames.value.includes(cur)
		? [...agentNames.value, cur]
		: agentNames.value;
});
const reportTargets = computed(() =>
	reports.value.targets.map(splitReportTarget),
);
const reportsProblem = computed(() =>
	reportsError(reports.value, agentNames.value),
);
watch(
	reports,
	(r) => {
		if (!selected.value || reportsProblem.value) return;
		const next = withReports(section.value, selected.value, r);
		if (JSON.stringify(next) !== JSON.stringify(section.value)) store(next);
	},
	{ deep: true },
);

/** The reporting agent's channels by name as target choices, plus session. */
function reportChannels(current: string) {
	const agent = props.config.agents.find((a) => a.name === reports.value.agent);
	const options = [
		{ value: "session", label: "Session" },
		...(agent?.channels ?? [])
			.filter((ch) => ch.type && ch.id)
			.map((ch) => ({
				value: channelTarget(channelName(ch)),
				label: `Channel: ${channelName(ch)}`,
			})),
	];
	if (current && !options.some((o) => o.value === current))
		options.push({ value: current, label: current });
	return options;
}

function setReports(on: boolean) {
	const r = reports.value;
	updateReports({
		enabled: on,
		// Reports go through this agent's channels unless another is chosen.
		agent: r.agent || (on ? props.agent.name : ""),
		targets: on && !r.targets.length ? [""] : r.targets,
	});
}

// A target is a channel by name, or a session row; a session row with no
// session yet is kept as "session:" so it stays on screen while being filled in.
function setReportTarget(i: number, channel: string, id: string) {
	const list = [...reports.value.targets];
	list[i] = joinReportTarget(channel, id) || (channel ? `${channel}:` : "");
	updateReports({ targets: list });
}

function removeReportTarget(i: number) {
	updateReports({ targets: reports.value.targets.filter((_, j) => j !== i) });
}

function toggleReportEvent(key: string) {
	const events = reports.value.events;
	updateReports({
		events: events.includes(key)
			? events.filter((e) => e !== key)
			: REPORT_EVENTS.map((e) => e.key).filter(
					(e) => e === key || events.includes(e),
				),
	});
}

const yaml = computed(() =>
	agentProjectsYAML(props.agent.name || "agent", section.value),
);
</script>
