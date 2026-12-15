// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick, ref } from "vue";
import { formatTokenCount, MODEL_CATALOG } from "../constants/models";
import type { CLIProvider } from "../lib/cliProviders";
import SystemModelsView from "./SystemModelsView.vue";
import { AppLayoutStub } from "./viewTestStubs";

// #1841: System > Models lists the built-in catalog plus every installed CLI
// provider's models, with provider filter chips and a search box.

const clis = ref<CLIProvider[] | null>(null);

vi.mock("../composables/useProviderAuth", () => ({
	useProviderStatus: () => ({ clis }),
}));

// #2826: configured Ollama/vLLM endpoints' models come from config_get and
// models_list, the same calls the model pickers make.
const callTool = vi.fn();
vi.mock("../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

function serveEndpoints(
	providers: Record<string, { base_uri?: string }>,
	models: Record<string, string[]>,
) {
	callTool.mockImplementation(
		async (name: string, args?: { provider?: string }) => {
			if (name === "config_get") {
				return JSON.stringify({ models: { providers } });
			}
			if (name === "models_list") {
				return JSON.stringify(models[args?.provider ?? ""] ?? []);
			}
			return "";
		},
	);
}

function cli(over: Partial<CLIProvider>): CLIProvider {
	return {
		name: "cli",
		installed: true,
		models: [],
		modelNote: "",
		...over,
	} as CLIProvider;
}

const catalogProviders = [
	...new Set(MODEL_CATALOG.map((e) => e.id.slice(0, e.id.indexOf("/")))),
];
const textOnly = MODEL_CATALOG.filter((e) => !e.supports_image_input);
const catalogId = MODEL_CATALOG[0].id;

let wrapper: VueWrapper | undefined;

function mountView() {
	wrapper = mount(SystemModelsView, {
		global: {
			stubs: { AppLayout: AppLayoutStub, SystemSettingsLink: true },
		},
	});
	return wrapper;
}

const cards = (w: VueWrapper) =>
	w.findAll("[data-model]").map((c) => c.attributes("data-model"));

async function searchFor(w: VueWrapper, term: string) {
	await w.find('input[type="search"]').setValue(term);
}

beforeEach(() => {
	clis.value = null;
	callTool.mockReset();
	callTool.mockResolvedValue("");
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("SystemModelsView", () => {
	it("lists the catalog with model, provider and multimodal counts", () => {
		const w = mountView();
		expect(w.find('[data-testid="models-count"]').text()).toBe(
			String(MODEL_CATALOG.length),
		);
		expect(w.find('[data-testid="providers-count"]').text()).toBe(
			String(catalogProviders.length),
		);
		const multimodal = MODEL_CATALOG.filter(
			(e) => e.supports_image_input,
		).length;
		expect(w.text()).toContain(`Text + Image${multimodal}`);
		expect(cards(w)).toEqual(MODEL_CATALOG.map((e) => e.id));
		expect(w.text()).toContain(`Showing ${MODEL_CATALOG.length} models`);

		const first = w.get(`[data-model="${catalogId}"]`);
		expect(first.text()).toContain(
			formatTokenCount(MODEL_CATALOG[0].input_tokens),
		);
		expect(first.text()).toContain(
			formatTokenCount(MODEL_CATALOG[0].output_tokens),
		);
		expect(first.text()).toContain(
			`Model name: ${catalogId.slice(catalogId.indexOf("/") + 1)}`,
		);
		expect(first.text()).not.toContain("text only");
		expect(first.text()).not.toContain("via CLI");

		for (const entry of textOnly) {
			expect(w.get(`[data-model="${entry.id}"]`).text()).toContain("text only");
		}

		const chips = w
			.findAll("[data-provider-filter]")
			.map((b) => b.attributes("data-provider-filter"));
		expect(chips).toEqual(["all", ...catalogProviders]);
		expect(w.get('[data-provider-filter="all"]').classes()).toContain(
			"bg-sky-600",
		);
	});

	it("adds installed CLI models, falling back to the CLI name and de-duplicating catalog IDs", () => {
		clis.value = [
			cli({
				name: "claude",
				models: ["sonnet", catalogId],
				modelNote: "default model",
			}),
			cli({ name: "vendorcli", models: ["acme/rocket-1"], modelNote: "" }),
			cli({ name: "absent", installed: false, models: ["absent/model"] }),
		];
		const w = mountView();

		expect(cards(w)).toEqual([
			...MODEL_CATALOG.map((e) => e.id),
			"sonnet",
			"acme/rocket-1",
		]);
		expect(w.find('[data-testid="models-count"]').text()).toBe(
			String(MODEL_CATALOG.length + 2),
		);
		expect(w.find('[data-testid="providers-count"]').text()).toBe(
			String(catalogProviders.length + 2),
		);

		const sonnet = w.get('[data-model="sonnet"]');
		expect(sonnet.text()).toContain("claude");
		expect(sonnet.text()).toContain("via CLI");
		expect(sonnet.text()).toContain("Model name: sonnet");
		expect(sonnet.text()).toContain(
			"Reached through the installed claude CLI (default model).",
		);
		expect(sonnet.find("dl").exists()).toBe(false);

		const rocket = w.get('[data-model="acme/rocket-1"]');
		expect(rocket.text()).toContain("acme");
		expect(rocket.text()).toContain("Model name: rocket-1");
		expect(rocket.text()).toContain("Reached through the installed acme CLI.");

		// The duplicate keeps its catalog card, not a CLI one.
		const dup = w.get(`[data-model="${catalogId}"]`);
		expect(dup.text()).not.toContain("via CLI");
		expect(dup.find("dl").exists()).toBe(true);
		expect(w.find('[data-model="absent/model"]').exists()).toBe(false);
	});

	it("filters by provider chip", async () => {
		clis.value = [cli({ name: "claude", models: ["sonnet"] })];
		const w = mountView();
		const provider = catalogProviders[0];

		await w.get(`[data-provider-filter="${provider}"]`).trigger("click");
		const expected = MODEL_CATALOG.filter((e) =>
			e.id.startsWith(`${provider}/`),
		).map((e) => e.id);
		expect(cards(w)).toEqual(expected);
		expect(w.text()).toContain(`Showing ${expected.length} models`);
		expect(w.get(`[data-provider-filter="${provider}"]`).classes()).toContain(
			"bg-sky-600",
		);
		expect(w.get('[data-provider-filter="all"]').classes()).not.toContain(
			"bg-sky-600",
		);

		await w.get('[data-provider-filter="claude"]').trigger("click");
		expect(cards(w)).toEqual(["sonnet"]);

		await w.get('[data-provider-filter="all"]').trigger("click");
		expect(cards(w)).toHaveLength(MODEL_CATALOG.length + 1);
	});

	it("searches ids, providers, model names, token labels and badges", async () => {
		clis.value = [cli({ name: "zetacli", models: ["sonnet"] })];
		const w = mountView();

		await searchFor(w, `  ${catalogId.toUpperCase()}  `);
		expect(cards(w)).toContain(catalogId);
		expect(cards(w).every((id) => id?.toLowerCase().includes(catalogId))).toBe(
			true,
		);

		// Provider: the CLI model's id lacks the provider name.
		await searchFor(w, "zetacli");
		expect(cards(w)).toEqual(["sonnet"]);

		// Model name alone.
		await searchFor(w, "sonnet");
		expect(cards(w)).toContain("sonnet");

		const label = formatTokenCount(MODEL_CATALOG[0].output_tokens);
		await searchFor(w, label);
		expect(cards(w)).toContain(catalogId);

		await searchFor(w, "via cli");
		expect(cards(w)).toEqual(["sonnet"]);

		await searchFor(w, "text only");
		expect(cards(w)).toEqual(textOnly.map((e) => e.id));

		await searchFor(w, "");
		expect(cards(w)).toHaveLength(MODEL_CATALOG.length + 1);
	});

	// #2827: badge text matched backwards, so any substring of "via cli" or
	// "text only" matched every badged model.
	it("matches badges only by whole words, not by substrings", async () => {
		clis.value = [cli({ name: "zebu", models: ["zebu-9"] })];
		const w = mountView();

		for (const term of ["v", "c", "i", "a", "cl", "vi"]) {
			await searchFor(w, term);
			const expected = MODEL_CATALOG.filter((e) =>
				e.id.toLowerCase().includes(term),
			).map((e) => e.id);
			expect(cards(w).filter((id) => id !== "zebu-9")).toEqual(expected);
			expect(cards(w)).not.toContain("zebu-9");
		}

		for (const term of ["x", "t", "on", "ext"]) {
			await searchFor(w, term);
			expect(cards(w)).toEqual(
				MODEL_CATALOG.filter((e) => e.id.toLowerCase().includes(term)).map(
					(e) => e.id,
				),
			);
		}

		await searchFor(w, "cli");
		expect(cards(w)).toContain("zebu-9");
		await searchFor(w, "via cli");
		expect(cards(w)).toEqual(["zebu-9"]);
		await searchFor(w, "VIA");
		expect(cards(w)).toContain("zebu-9");
		await searchFor(w, "only");
		expect(cards(w)).toEqual(expect.arrayContaining(textOnly.map((e) => e.id)));
	});

	it("pluralizes the result counter", async () => {
		clis.value = [cli({ name: "zebu", models: ["zebu-9"] })];
		const w = mountView();
		await searchFor(w, "zebu");
		expect(cards(w)).toEqual(["zebu-9"]);
		expect(w.text()).toContain("Showing 1 model");
		expect(w.text()).not.toContain("Showing 1 models");
	});

	it("combines search with the provider filter and shows the empty state", async () => {
		const w = mountView();
		await searchFor(w, "no-such-model-anywhere");
		expect(cards(w)).toEqual([]);
		expect(w.text()).toContain("No models match the current filters.");
		expect(w.text()).toContain("Showing 0 models");
		expect(w.find("section").exists()).toBe(false);

		await searchFor(w, catalogId);
		await nextTick();
		expect(cards(w)).toContain(catalogId);
		const other = catalogProviders.find((p) => !catalogId.startsWith(`${p}/`));
		await w.get(`[data-provider-filter="${other}"]`).trigger("click");
		expect(cards(w)).not.toContain(catalogId);
	});

	it("lists configured Ollama and vLLM endpoint models with filters and counts (#2826)", async () => {
		serveEndpoints(
			{
				ollama: { base_uri: "http://127.0.0.1:11434" },
				vllm: { base_uri: "http://127.0.0.1:8000" },
			},
			{
				ollama: ["ollama/llama3:latest", "ollama/qwen3:8b"],
				vllm: ["vllm/mistral-7b"],
			},
		);
		const w = mountView();
		await flushPromises();

		expect(callTool).toHaveBeenCalledWith("models_list", {
			provider: "ollama",
			base_uri: "http://127.0.0.1:11434",
			auth: undefined,
		});
		const endpointIds = [
			"ollama/llama3:latest",
			"ollama/qwen3:8b",
			"vllm/mistral-7b",
		];
		const newProviders = ["ollama", "vllm"].filter(
			(p) => !catalogProviders.includes(p),
		);
		expect(cards(w)).toEqual([
			...MODEL_CATALOG.map((e) => e.id),
			...endpointIds,
		]);
		expect(w.find('[data-testid="models-count"]').text()).toBe(
			String(MODEL_CATALOG.length + endpointIds.length),
		);
		expect(w.find('[data-testid="providers-count"]').text()).toBe(
			String(catalogProviders.length + newProviders.length),
		);

		const qwen = w.get('[data-model="ollama/qwen3:8b"]');
		expect(qwen.text()).toContain("via endpoint");
		expect(qwen.text()).toContain("Model name: qwen3:8b");
		expect(qwen.text()).toContain("Listed by the configured ollama endpoint.");
		expect(qwen.text()).not.toContain("text only");
		expect(qwen.find("dl").exists()).toBe(false);

		await searchFor(w, "qwen3");
		expect(cards(w)).toEqual(["ollama/qwen3:8b"]);
		await searchFor(w, "via endpoint");
		expect(cards(w)).toEqual(endpointIds);
		await searchFor(w, "");

		await w.get('[data-provider-filter="ollama"]').trigger("click");
		expect(cards(w)).toEqual(["ollama/llama3:latest", "ollama/qwen3:8b"]);
		await w.get('[data-provider-filter="vllm"]').trigger("click");
		expect(cards(w)).toEqual(["vllm/mistral-7b"]);
	});

	it("skips endpoints without a base URI and survives a failing config read (#2826)", async () => {
		serveEndpoints({ ollama: {} }, { ollama: ["ollama/llama3:latest"] });
		let w = mountView();
		await flushPromises();
		expect(callTool).not.toHaveBeenCalledWith("models_list", expect.anything());
		expect(cards(w)).toEqual(MODEL_CATALOG.map((e) => e.id));
		w.unmount();

		callTool.mockRejectedValue(new Error("offline"));
		w = mountView();
		await flushPromises();
		expect(cards(w)).toEqual(MODEL_CATALOG.map((e) => e.id));
		expect(w.find('[data-testid="models-count"]').text()).toBe(
			String(MODEL_CATALOG.length),
		);
	});
});
