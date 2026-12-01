import { readdirSync, readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";

// Browsers and password managers autofill the owner's name and logins into
// any text box they take for an identity field (#2060), so every input,
// textarea and combobox input says what it wants. A credential field names
// its credential autocomplete value. Every other field turns autocomplete off
// and carries the 1Password, LastPass and Dashlane opt-outs, because Chrome
// sometimes ignores autocomplete="off" on its own. Hidden inputs are never
// autofilled and may not carry autocomplete="off", so they are skipped.

const SRC = path.dirname(fileURLToPath(import.meta.url));
const CREDENTIAL = new Set(["current-password", "new-password", "username"]);
const NON_TEXT = new Set(["checkbox", "radio", "range", "file", "color"]);
const LOGIN_FORMS = new Set(["views/LoginView.vue"]);

function vueFiles(dir: string): string[] {
	return readdirSync(dir, { withFileTypes: true }).flatMap((entry) => {
		const full = path.join(dir, entry.name);
		if (entry.isDirectory()) return vueFiles(full);
		return entry.name.endsWith(".vue") ? [full] : [];
	});
}

/** The opening tags of `names` in a template, quoted values kept intact. */
function openingTags(template: string, names: string[]): string[] {
	const start = new RegExp(`<(${names.join("|")})(?=[\\s/>])`, "g");
	const tags: string[] = [];
	for (const match of template.matchAll(start)) {
		let quote = "";
		let i = match.index + match[0].length;
		for (; i < template.length; i++) {
			const c = template[i];
			if (quote) {
				if (c === quote) quote = "";
			} else if (c === '"' || c === "'") quote = c;
			else if (c === ">") break;
		}
		tags.push(template.slice(match.index, i));
	}
	return tags;
}

function attribute(tag: string, name: string): string | true | undefined {
	const match = tag.match(
		new RegExp(`(?:^|\\s)(:|v-bind:)?${name}(?:="([^"]*)")?(?=[\\s/>]|$)`),
	);
	if (!match) return undefined;
	return match[1] ? true : (match[2] ?? "");
}

const templates = vueFiles(SRC).map((file) => {
	const source = readFileSync(file, "utf8");
	const template = source.match(/<template>[\s\S]*<\/template>/)?.[0] ?? "";
	return { file: path.relative(SRC, file), template };
});

describe("autofill attributes", () => {
	it("finds the app's templates", () => {
		expect(templates.length).toBeGreaterThan(50);
	});

	it("gives every input, textarea and combobox input an explicit autocomplete", () => {
		const problems: string[] = [];
		for (const { file, template } of templates) {
			for (const tag of openingTags(template, [
				"input",
				"textarea",
				"ComboboxInput",
			])) {
				const type = attribute(tag, "type");
				if (type === "hidden") continue;
				const autocomplete = attribute(tag, "autocomplete");
				const where = `${file}: ${tag.replace(/\s+/g, " ").slice(0, 80)}`;
				if (autocomplete === undefined) {
					problems.push(`${where} has no autocomplete`);
				} else if (autocomplete === true) {
					problems.push(`${where} binds autocomplete; write it out`);
				} else if (autocomplete !== "off") {
					if (!CREDENTIAL.has(autocomplete)) {
						problems.push(`${where} uses autocomplete="${autocomplete}"`);
					}
				} else if (typeof type !== "string" || !NON_TEXT.has(type)) {
					for (const [name, value] of [
						["data-1p-ignore", ""],
						["data-lpignore", "true"],
						["data-form-type", "other"],
					] as const) {
						if (attribute(tag, name) !== value) {
							problems.push(`${where} lacks ${name}`);
						}
					}
				}
			}
		}
		expect(problems).toEqual([]);
	});

	it("turns autocomplete off on every form but the login form", () => {
		const problems = templates.flatMap(({ file, template }) =>
			LOGIN_FORMS.has(file)
				? []
				: openingTags(template, ["form"])
						.filter((tag) => attribute(tag, "autocomplete") !== "off")
						.map(() => file),
		);
		expect(problems).toEqual([]);
	});
});
