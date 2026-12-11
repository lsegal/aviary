// A model setting is one model or a list of interchangeable primaries that
// work is balanced across (issue #2718). aviary.yaml and the config JSON
// hold it as a string, or a list whose entries are strings or
// { model, weight } objects; the pickers edit it as a list of names.

export interface ModelEntry {
	model: string;
	weight?: number;
}

export type ModelListValue = string | (string | ModelEntry)[];

export type ModelBalance = "round_robin" | "random";

/** model_balance's default, as config.ModelBalanceRoundRobin. */
export const DEFAULT_MODEL_BALANCE: ModelBalance = "round_robin";

export const MODEL_BALANCE_OPTIONS: { value: ModelBalance; label: string }[] = [
	{ value: "round_robin", label: "Round robin" },
	{ value: "random", label: "Random" },
];

/** The models a setting names, trimmed, in order, without empty ones. */
export function modelNames(value: unknown): string[] {
	const raw = Array.isArray(value) ? value : [value];
	const out: string[] = [];
	for (const item of raw) {
		const name =
			typeof item === "string"
				? item
				: item && typeof item === "object" && "model" in item
					? String((item as ModelEntry).model ?? "")
					: "";
		const trimmed = name.trim();
		if (trimmed && !out.includes(trimmed)) out.push(trimmed);
	}
	return out;
}

/** The first model a setting names, or "". */
export function primaryModel(value: unknown): string {
	return modelNames(value)[0] ?? "";
}

/** The setting for names, keeping the weights previous gave the models
 * still listed: "" for none, a string for one unweighted model, else a
 * list. */
export function modelListValue(
	names: readonly string[],
	previous?: unknown,
): ModelListValue {
	const weights = new Map<string, number>();
	if (Array.isArray(previous)) {
		for (const item of previous) {
			if (item && typeof item === "object" && "model" in item) {
				const entry = item as ModelEntry;
				if ((entry.weight ?? 1) > 1)
					weights.set(entry.model.trim(), entry.weight as number);
			}
		}
	}
	const list = modelNames([...names]).map((model) => {
		const weight = weights.get(model);
		return weight ? { model, weight } : model;
	});
	if (!list.length) return "";
	if (list.length === 1 && typeof list[0] === "string") return list[0];
	return list;
}

/** A setting as one line, such as "claude/opus, codex/gpt-5 ×2". */
export function modelListLabel(value: unknown): string {
	const raw = Array.isArray(value) ? value : [value];
	return raw
		.map((item) => {
			if (typeof item === "string") return item.trim();
			if (item && typeof item === "object" && "model" in item) {
				const entry = item as ModelEntry;
				return (entry.weight ?? 1) > 1
					? `${entry.model} ×${entry.weight}`
					: entry.model;
			}
			return "";
		})
		.filter(Boolean)
		.join(", ");
}

/** A model_balance value, round_robin when unset or unknown. */
export function modelBalance(value: unknown): ModelBalance {
	return value === "random" ? "random" : DEFAULT_MODEL_BALANCE;
}

/** A setting as a tool argument takes it: models separated by commas, each
 * weighted one followed by *<weight>, as config.ParseModelList reads it. */
export function modelListArg(value: unknown): string {
	const raw = Array.isArray(value) ? value : [value];
	return raw
		.map((item) => {
			if (typeof item === "string") return item.trim();
			if (item && typeof item === "object" && "model" in item) {
				const entry = item as ModelEntry;
				return (entry.weight ?? 1) > 1
					? `${entry.model.trim()}*${entry.weight}`
					: entry.model.trim();
			}
			return "";
		})
		.filter(Boolean)
		.join(",");
}

/** A setting with its models trimmed, as saving writes it: "" for none. */
export function normalizedModelList(value: unknown): ModelListValue {
	return modelListValue(modelNames(value), value);
}
