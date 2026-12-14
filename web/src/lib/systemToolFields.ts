import type { MCPToolInfo } from "../composables/useMCP";

// Pure helpers behind the System > Tools "Run Tool" modal: they turn an MCP
// tool's JSON input schema into form fields, parse the entered values back
// into tool arguments, and remember each tool's last run in sessionStorage.

export interface ToolFieldOption {
	label: string;
	value: string;
}

export interface ToolField {
	name: string;
	kind: "text" | "boolean" | "enum" | "json";
	placeholder: string;
	helpText: string;
	required: boolean;
	enumOptions: ToolFieldOption[];
	schema: Record<string, unknown>;
}

// BlankValueMode says what an empty field sends: nothing ("unset"), an empty
// string, or null. It lets an optional field clear a value on purpose.
export type BlankValueMode = "unset" | "empty" | "null";

export interface StoredToolRunState {
	values?: Record<string, string>;
	blankModes?: Record<string, BlankValueMode>;
	output?: string;
}

export const TOOL_RUN_STORAGE_PREFIX = "aviary:system-tools:runner:";

export function toolSchemaProperties(
	tool: MCPToolInfo,
): Record<string, Record<string, unknown>> {
	const properties = tool.inputSchema?.properties;
	return properties && typeof properties === "object" ? properties : {};
}

// schemaTypes lists a schema's declared types without "null", so an
// optional `["integer", "null"]` reads as an integer.
function schemaTypes(schema: Record<string, unknown>): string[] {
	const rawType = schema.type;
	const types = Array.isArray(rawType) ? rawType : rawType ? [rawType] : [];
	return types.filter(
		(value): value is string => typeof value === "string" && value !== "null",
	);
}

function hasEnum(schema: Record<string, unknown>): schema is {
	enum: unknown[];
} {
	return Array.isArray(schema.enum) && schema.enum.length > 0;
}

function schemaDescription(schema: Record<string, unknown>): string {
	return typeof schema.description === "string"
		? schema.description.trim()
		: "";
}

export function toolFieldKind(
	schema: Record<string, unknown>,
): ToolField["kind"] {
	if (hasEnum(schema)) return "enum";
	const types = schemaTypes(schema);
	if (types.includes("boolean")) return "boolean";
	if (types.includes("object") || types.includes("array")) return "json";
	return "text";
}

export function formatSchemaValue(value: unknown): string {
	if (typeof value === "string") return value;
	try {
		return JSON.stringify(value);
	} catch {
		return String(value);
	}
}

export function toolFieldPlaceholder(
	name: string,
	schema: Record<string, unknown>,
): string {
	if (schema.default !== undefined) {
		return `Default: ${formatSchemaValue(schema.default)}`;
	}
	if (hasEnum(schema)) return `Choose ${name}`;
	const types = schemaTypes(schema);
	if (types.includes("boolean")) return "Select true or false";
	if (types.includes("object") || types.includes("array")) {
		return `Enter ${types.includes("array") ? "a JSON array" : "a JSON object"}`;
	}
	const description = schemaDescription(schema);
	if (description) return description;
	if (types.includes("integer")) return "Enter an integer";
	if (types.includes("number")) return "Enter a number";
	return `Enter ${name}`;
}

export function toolFieldHelpText(schema: Record<string, unknown>): string {
	const parts: string[] = [];
	const description = schemaDescription(schema);
	if (description) parts.push(description);
	const types = schemaTypes(schema);
	if (types.length > 0) parts.push(`Type: ${types.join(" | ")}`);
	return parts.join(" ");
}

export function buildToolFields(tool: MCPToolInfo): ToolField[] {
	const required = new Set(tool.inputSchema?.required ?? []);
	return Object.entries(toolSchemaProperties(tool))
		.sort((a, b) => a[0].localeCompare(b[0]))
		.map(([name, schema]) => ({
			name,
			kind: toolFieldKind(schema),
			placeholder: toolFieldPlaceholder(name, schema),
			helpText: toolFieldHelpText(schema),
			required: required.has(name),
			enumOptions: Array.isArray(schema.enum)
				? schema.enum.map((choice) => ({
						label: formatSchemaValue(choice),
						value: formatSchemaValue(choice),
					}))
				: [],
			schema,
		}));
}

export function initialFieldValue(field: ToolField): string {
	if (field.schema.default === undefined) return "";
	if (field.kind === "json") {
		try {
			return JSON.stringify(field.schema.default, null, 2);
		} catch {
			return "";
		}
	}
	return formatSchemaValue(field.schema.default);
}

export function parseToolFieldValue(field: ToolField, value: string): unknown {
	switch (field.kind) {
		case "boolean":
			if (value === "true") return true;
			if (value === "false") return false;
			throw new Error(`${field.name} must be true or false.`);
		case "enum":
			return value;
		case "json":
			try {
				return JSON.parse(value);
			} catch (error) {
				throw new Error(
					`${field.name} must be valid JSON: ${error instanceof Error ? error.message : String(error)}`,
				);
			}
		case "text": {
			const types = schemaTypes(field.schema);
			if (types.includes("integer")) {
				const parsed = Number(value);
				if (!Number.isInteger(parsed)) {
					throw new Error(`${field.name} must be an integer.`);
				}
				return parsed;
			}
			if (types.includes("number")) {
				const parsed = Number(value);
				if (!Number.isFinite(parsed)) {
					throw new Error(`${field.name} must be a number.`);
				}
				return parsed;
			}
			return value;
		}
	}
}

// isStringField reports whether a field takes free text, so its value is sent
// exactly as entered instead of being trimmed or parsed.
export function isStringField(field: ToolField): boolean {
	if (field.kind !== "text") return false;
	const types = schemaTypes(field.schema);
	return !types.includes("integer") && !types.includes("number");
}

function isNullable(schema: Record<string, unknown>): boolean {
	const rawType = schema.type;
	return (
		(Array.isArray(rawType) && rawType.includes("null")) ||
		(Array.isArray(schema.enum) && schema.enum.includes(null))
	);
}

// blankValueModes lists what an optional field can send when left empty.
// Required fields have no choice: an empty required field is an error.
export function blankValueModes(field: ToolField): BlankValueMode[] {
	if (field.required) return [];
	const modes: BlankValueMode[] = ["unset"];
	if (isStringField(field)) modes.push("empty");
	if (isNullable(field.schema)) modes.push("null");
	return modes;
}

export const BLANK_VALUE_MODE_LABELS: Record<BlankValueMode, string> = {
	unset: "Leave unset",
	empty: "Send empty string",
	null: "Send null",
};

// isBlankFieldValue decides whether a field counts as empty. Text counts only
// when nothing was entered, so whitespace is a real value; typed fields
// (numbers, booleans, enums, JSON) ignore surrounding whitespace.
export function isBlankFieldValue(field: ToolField, value: string): boolean {
	return isStringField(field) ? value === "" : value.trim() === "";
}

// buildToolRunArgs turns the modal's entered values into tool arguments.
// Text is passed through unchanged; typed values are trimmed and parsed.
export function buildToolRunArgs(
	fields: ToolField[],
	values: Record<string, string | undefined>,
	blankModes: Record<string, BlankValueMode | undefined> = {},
): Record<string, unknown> {
	const args: Record<string, unknown> = {};
	for (const field of fields) {
		const value = values[field.name] ?? "";
		if (isBlankFieldValue(field, value)) {
			if (field.required) throw new Error(`${field.name} is required.`);
			const mode = blankModes[field.name];
			if (!mode || !blankValueModes(field).includes(mode)) continue;
			if (mode === "empty") args[field.name] = "";
			if (mode === "null") args[field.name] = null;
			continue;
		}
		args[field.name] = parseToolFieldValue(
			field,
			isStringField(field) ? value : value.trim(),
		);
	}
	return args;
}

export function toolRunStorageKey(toolName: string): string {
	return `${TOOL_RUN_STORAGE_PREFIX}${toolName}`;
}

export function readStoredToolRunState(toolName: string): StoredToolRunState {
	if (typeof window === "undefined") return {};
	try {
		const raw = window.sessionStorage.getItem(toolRunStorageKey(toolName));
		if (!raw) return {};
		const parsed = JSON.parse(raw) as StoredToolRunState | null;
		if (!parsed || typeof parsed !== "object") return {};
		return parsed;
	} catch {
		return {};
	}
}

export function writeStoredToolRunState(
	toolName: string,
	state: StoredToolRunState,
): void {
	if (typeof window === "undefined") return;
	try {
		window.sessionStorage.setItem(
			toolRunStorageKey(toolName),
			JSON.stringify(state),
		);
	} catch {
		// Ignore storage failures and keep the modal functional.
	}
}
