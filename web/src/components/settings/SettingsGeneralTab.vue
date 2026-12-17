<template>
				<section v-show="activeTab === 'general'" class="space-y-6 pb-8">
					<div class="rounded-xl border border-gray-200 bg-white p-5 dark:border-gray-800 dark:bg-gray-900">
						<h3 class="mb-4 text-sm font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400">Models</h3>
						<div class="grid gap-4 lg:grid-cols-2">
							<div>
								<label class="field-label">Default model</label>
								<ModelSelector v-model="draft.models.defaults.model" :options="availableModelOptions"
									placeholder="Select a model…" data-testid="default-model-selector" />
							</div>
							<div>
								<label class="field-label">Default fallbacks</label>
								<ModelSelector v-model="draft.models.defaults.fallbacks" :options="availableModelOptions" multiple
									placeholder="Add fallbacks…" data-testid="default-fallbacks-selector" />
							</div>
						</div>
					</div>

					<SettingsAgentList />

					<div class="rounded-xl border border-gray-200 bg-white p-5 dark:border-gray-800 dark:bg-gray-900" data-testid="approval-settings">
						<h3 class="mb-2 text-sm font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400">Approval</h3>
						<p class="mb-4 text-xs text-gray-500 dark:text-gray-400">How much CLI providers may do without asking. Each
							CLI launch translates the mode into that CLI's own permission flags; its settings files are never
							changed. Code Loop has its own override in Code Loop settings.</p>
						<div class="grid gap-4 lg:grid-cols-2">
							<div>
								<label class="field-label" for="approval-mode">Approval mode</label>
								<AppSelect id="approval-mode" v-model="draft.approval!.mode" data-testid="approval-mode"
									:options="[{ value: '', label: 'Auto (default)' }, ...approvalModes]" />
								<p class="mt-1 text-xs text-gray-500 dark:text-gray-400">Used everywhere without its own override.</p>
							</div>
							<div>
								<label class="field-label" for="approval-chat">Chat approval mode</label>
								<AppSelect id="approval-chat" v-model="draft.approval!.chat" data-testid="approval-chat"
									:options="[{ value: '', label: 'Same as approval mode' }, ...approvalModes]" />
								<p class="mt-1 text-xs text-gray-500 dark:text-gray-400">Override for CLI-backed chat, including the
									Code Loop prompt chat.</p>
							</div>
						</div>
					</div>

					<div class="rounded-xl border border-gray-200 bg-white p-5 dark:border-gray-800 dark:bg-gray-900">
						<h3 class="mb-4 text-sm font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400">Browser</h3>
						<div class="grid gap-4 lg:grid-cols-2">
							<div>
								<label class="field-label">Browser binary</label>
								<input v-model="draft.browser.binary" type="text" class="field-input" placeholder="/usr/bin/chromium" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" />
							</div>
							<div>
								<label class="field-label">CDP port</label>
								<input :value="cdpPortInput" type="text" inputmode="numeric" pattern="[0-9]*" class="field-input"
									:aria-invalid="generalFieldErrors.cdpPort ? 'true' : undefined" :aria-describedby="generalFieldErrors.cdpPort ? 'settings-cdp-port-error' : undefined"
									placeholder="9222" @input="updateCDPPortInput" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" />
								<p v-if="generalFieldErrors.cdpPort" id="settings-cdp-port-error" class="field-error" data-testid="cdp-port-error">{{ generalFieldErrors.cdpPort }}</p>
							</div>
						</div>
						<div class="mt-4 flex flex-wrap gap-6">
							<label class="flex cursor-pointer items-center gap-3">
								<input v-model="draft.browser.headless" type="checkbox"
									class="h-4 w-4 rounded border-gray-300 text-blue-600 focus:ring-blue-500 dark:border-gray-600 dark:bg-gray-800" autocomplete="off" />
								<span class="text-sm text-gray-700 dark:text-gray-300">
									Run headless
									<span class="block text-xs text-gray-500 dark:text-gray-400">No visible browser window</span>
								</span>
							</label>
							<label class="flex cursor-pointer items-center gap-3">
								<input v-model="draft.browser.reuse_tabs" type="checkbox"
									class="h-4 w-4 rounded border-gray-300 text-blue-600 focus:ring-blue-500 dark:border-gray-600 dark:bg-gray-800" autocomplete="off" />
								<span class="text-sm text-gray-700 dark:text-gray-300">
									Reuse matching tabs
									<span class="block text-xs text-gray-500 dark:text-gray-400">browser_open reuses an existing tab when the URL matches exactly</span>
								</span>
							</label>
						</div>
					</div>

					<div class="rounded-xl border border-gray-200 bg-white p-5 dark:border-gray-800 dark:bg-gray-900">
						<h3 class="mb-4 text-sm font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400">Scheduler</h3>
						<div class="grid gap-4 lg:grid-cols-2">
							<div>
								<label class="field-label">Concurrency</label>
								<input v-model="concurrencyInput" type="text" class="field-input" placeholder="auto or number"
									:aria-invalid="generalFieldErrors.concurrency ? 'true' : undefined" :aria-describedby="generalFieldErrors.concurrency ? 'settings-concurrency-error' : undefined"
									autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" />
								<p v-if="generalFieldErrors.concurrency" id="settings-concurrency-error" class="field-error" data-testid="concurrency-error">{{ generalFieldErrors.concurrency }}</p>
							</div>
						</div>
					</div>

					<div class="rounded-xl border border-gray-200 bg-white p-5 dark:border-gray-800 dark:bg-gray-900">
						<h3 class="mb-2 text-sm font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400">Web Search
						</h3>
						<p class="mb-4 text-xs text-gray-500 dark:text-gray-400">Select the stored secret that holds your Brave
							Search API key. This writes an <span class="font-mono">auth:&lt;name&gt;</span> reference into <span
								class="font-mono">aviary.yaml</span>.</p>
						<div class="w-full max-w-[50%] min-w-[280px]">
							<SecretSelect
								v-model="webSearchSecretRef"
								:secrets="webSearchSecretOptions"
								empty-label="Use browser fallback only"
								data-testid="web-search-secret"
								@add-secret="openWebSearchSecretModal"
							/>
						</div>
						<p v-if="!webSearchSecretOptions.length" class="mt-3 text-xs text-gray-400 dark:text-gray-500">No stored
							secrets available yet. Choose <span class="font-medium text-gray-500 dark:text-gray-400">Add new
								secret</span> to create one here.</p>
					</div>

					<div class="rounded-xl border border-gray-200 bg-white p-5 dark:border-gray-800 dark:bg-gray-900" data-testid="settings-server">
						<h3 class="mb-4 text-sm font-semibold uppercase tracking-wide text-gray-500 dark:text-gray-400">Server</h3>
						<div class="grid gap-4 lg:grid-cols-3">
							<div>
								<label class="field-label">Port</label>
								<input :value="serverPortInput" type="text" inputmode="numeric" pattern="[0-9]*" class="field-input"
									:aria-invalid="generalFieldErrors.serverPort ? 'true' : undefined" :aria-describedby="generalFieldErrors.serverPort ? 'settings-server-port-error' : undefined"
									placeholder="16677" @input="updateServerPortInput" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" />
								<p v-if="generalFieldErrors.serverPort" id="settings-server-port-error" class="field-error" data-testid="server-port-error">{{ generalFieldErrors.serverPort }}</p>
							</div>
							<div>
								<label class="field-label">TLS Cert</label>
								<input v-model="draft.server.tls.cert" type="text" class="field-input"
									placeholder="/path/to/cert.pem" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" />
							</div>
							<div>
								<label class="field-label">TLS Key</label>
								<input v-model="draft.server.tls.key" type="text" class="field-input" placeholder="/path/to/key.pem" autocomplete="off" data-1p-ignore data-lpignore="true" data-form-type="other" />
							</div>
						</div>
						<div class="mt-4 flex flex-wrap gap-6">
							<label class="flex cursor-pointer items-center gap-3">
								<input v-model="draft.server.external_access" type="checkbox"
									class="h-4 w-4 rounded border-gray-300 text-blue-600 focus:ring-blue-500 dark:border-gray-600 dark:bg-gray-800" autocomplete="off" />
								<span class="text-sm text-gray-700 dark:text-gray-300">
									Expose service externally
									<span class="ml-1 text-xs text-gray-400 dark:text-gray-500">(bind to 0.0.0.0 instead of
										127.0.0.1)</span>
								</span>
							</label>
							<label class="flex cursor-pointer items-center gap-3">
								<input v-model="draft.server.no_tls" type="checkbox"
									class="h-4 w-4 rounded border-gray-300 text-blue-600 focus:ring-blue-500 dark:border-gray-600 dark:bg-gray-800" autocomplete="off" />
								<span class="text-sm text-gray-700 dark:text-gray-300">
									Disable TLS
									<span class="ml-1 text-xs text-gray-400 dark:text-gray-500">(plain HTTP — not recommended)</span>
								</span>
							</label>
							<label class="flex cursor-pointer items-center gap-3">
								<input v-model="draft.server.auto_update" type="checkbox" data-testid="auto-update"
									class="h-4 w-4 rounded border-gray-300 text-blue-600 focus:ring-blue-500 dark:border-gray-600 dark:bg-gray-800" autocomplete="off" />
								<span class="text-sm text-gray-700 dark:text-gray-300">
									Update automatically
									<span class="ml-1 text-xs text-gray-400 dark:text-gray-500">(applies updates as soon as they are available)</span>
								</span>
							</label>
							<DisableTokenAuthToggle :model-value="!!draft.server.disable_token_auth"
								:external-access="draft.server.external_access" :no-tls="draft.server.no_tls"
								@update:model-value="(v: boolean) => { draft.server.disable_token_auth = v }" />
						</div>
						<p v-if="draft.server.external_access || draft.server.no_tls || draft.server.disable_token_auth"
							class="mt-3 rounded-lg bg-amber-50 px-3 py-2 text-xs text-amber-700 dark:bg-amber-950 dark:text-amber-300">
							Changing server settings will restart the service.
						</p>
					</div>
				</section>
</template>

<script lang="ts">
import { defineComponent, inject } from "vue";
import ModelSelector from "../ModelSelector.vue";
import SecretSelect from "../SecretSelect.vue";
import { AppSelect } from "../ui/select";
import { settingsViewContextKey } from "./context";
import DisableTokenAuthToggle from "./DisableTokenAuthToggle.vue";
import SettingsAgentList from "./SettingsAgentList.vue";

export default defineComponent({
	name: "SettingsGeneralTab",
	components: {
		AppSelect,
		DisableTokenAuthToggle,
		ModelSelector,
		SecretSelect,
		SettingsAgentList,
	},
	setup() {
		const settings = inject(settingsViewContextKey);
		if (!settings) {
			throw new Error("Settings view context is not available.");
		}
		return settings;
	},
});
</script>

