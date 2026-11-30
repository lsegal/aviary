import { describe, expect, it } from "vitest";
import {
	type CLIProvider,
	cliAuthLabel,
	cliStatusLabel,
	normalizeCLIList,
} from "./cliProviders";

// #1879: provider_cli_list results arrive loosely typed; the normalizer must
// read every field defensively and never report an unconfirmed CLI as ready.

function one(entry: Record<string, unknown>): CLIProvider {
	const list = normalizeCLIList([entry]);
	expect(list).toHaveLength(1);
	return list[0];
}

describe("normalizeCLIList", () => {
	it("reads a bare array and a { clis } object the same way", () => {
		const entries = [{ name: "claude", status: "ok" }, { name: "codex" }];
		expect(normalizeCLIList(entries).map((c) => c.name)).toEqual([
			"claude",
			"codex",
		]);
		expect(normalizeCLIList({ clis: entries }).map((c) => c.name)).toEqual([
			"claude",
			"codex",
		]);
	});

	it("returns an empty list for junk input", () => {
		for (const junk of [
			undefined,
			null,
			"claude",
			42,
			true,
			{},
			{ clis: "claude" },
			{ clis: { name: "claude" } },
		]) {
			expect(normalizeCLIList(junk)).toEqual([]);
		}
	});

	it("drops nameless and non-object entries", () => {
		const list = normalizeCLIList([
			{ name: "" },
			{ status: "ok" },
			{ name: 7 },
			null,
			"gemini",
			["claude"],
			{ name: "codex" },
		]);
		expect(list.map((c) => c.name)).toEqual(["codex"]);
	});

	it("fills every field with an empty default when the entry carries none", () => {
		expect(one({ name: "claude" })).toEqual({
			name: "claude",
			installed: true,
			status: "unknown",
			statusNote: "",
			skillsNote: "",
			binary: "",
			path: "",
			version: "",
			versionNote: "",
			signedIn: false,
			auth: "",
			quota: "",
			tracksQuota: false,
			quotaError: "",
			models: [],
			modelNote: "",
			defaultModel: "",
			projectsNote: "",
		});
	});

	it("copies string fields and ignores values of the wrong type", () => {
		const cli = one({
			name: "claude",
			statusNote: "token expires soon",
			skillsNote: "2 skills stale",
			binary: "claude",
			path: "/usr/local/bin/claude",
			version: "2.1.0",
			versionNote: "update available",
			quota: "42% used",
			tracksQuota: true,
			quotaError: "rate limited",
			modelNote: "from config",
			projectsNote: "default CLI",
		});
		expect(cli).toMatchObject({
			statusNote: "token expires soon",
			skillsNote: "2 skills stale",
			binary: "claude",
			path: "/usr/local/bin/claude",
			version: "2.1.0",
			versionNote: "update available",
			quota: "42% used",
			tracksQuota: true,
			quotaError: "rate limited",
			modelNote: "from config",
			projectsNote: "default CLI",
		});

		const wrong = one({
			name: "claude",
			version: 2,
			path: ["/bin"],
			tracksQuota: "yes",
		});
		expect(wrong.version).toBe("");
		expect(wrong.path).toBe("");
		expect(wrong.tracksQuota).toBe(false);
	});

	it("marks a CLI not installed by installed: false or status missing", () => {
		for (const entry of [
			{ name: "claude", installed: false, status: "ok" },
			{ name: "claude", status: "missing" },
		]) {
			const cli = one(entry);
			expect(cli.installed).toBe(false);
			expect(cli.status).toBe("missing");
		}
		expect(one({ name: "claude", installed: true }).installed).toBe(true);
	});

	it("keeps ok and warn and reads any other status as unknown", () => {
		expect(one({ name: "a", status: "ok" }).status).toBe("ok");
		expect(one({ name: "a", status: "warn" }).status).toBe("warn");
		for (const status of ["healthy", "OK", "", 1, undefined]) {
			expect(one({ name: "a", status }).status).toBe("unknown");
		}
	});

	it("reads signed in from signed_in or auth, but never when not installed", () => {
		expect(one({ name: "a", signed_in: true }).signedIn).toBe(true);
		expect(one({ name: "a", auth: "signed in" }).signedIn).toBe(true);
		expect(one({ name: "a", signed_in: "true" }).signedIn).toBe(false);
		const out = one({ name: "a", auth: "signed out" });
		expect(out.signedIn).toBe(false);
		expect(out.auth).toBe("signed out");
		expect(
			one({ name: "a", installed: false, signed_in: true, auth: "signed in" })
				.signedIn,
		).toBe(false);
		expect(
			one({ name: "a", status: "missing", signed_in: true }).signedIn,
		).toBe(false);
	});

	it("prefixes model names with the CLI name unless already qualified", () => {
		const cli = one({
			name: "claude",
			models: ["opus", "anthropic/sonnet", "", "  ", 3, null, "haiku"],
		});
		expect(cli.models).toEqual([
			"claude/opus",
			"anthropic/sonnet",
			"claude/haiku",
		]);
		expect(one({ name: "claude", models: "opus" }).models).toEqual([]);
	});

	it("reads defaultModel, falling back to default_model", () => {
		expect(one({ name: "a", defaultModel: "a/x" }).defaultModel).toBe("a/x");
		expect(one({ name: "a", default_model: "a/y" }).defaultModel).toBe("a/y");
		expect(
			one({ name: "a", defaultModel: "a/x", default_model: "a/y" })
				.defaultModel,
		).toBe("a/x");
		expect(one({ name: "a", default_model: 5 }).defaultModel).toBe("");
	});
});

describe("cliAuthLabel", () => {
	it("says not installed before anything else", () => {
		expect(
			cliAuthLabel(one({ name: "a", installed: false, auth: "signed in" })),
		).toBe("not installed");
	});

	it("says signed in for a signed-in CLI", () => {
		expect(cliAuthLabel(one({ name: "a", signed_in: true }))).toBe("signed in");
	});

	it("falls back to the reported auth, then unknown", () => {
		expect(cliAuthLabel(one({ name: "a", auth: "signed out" }))).toBe(
			"signed out",
		);
		expect(cliAuthLabel(one({ name: "a" }))).toBe("unknown");
	});
});

describe("cliStatusLabel", () => {
	it("describes ready and missing CLIs", () => {
		expect(cliStatusLabel(one({ name: "a", status: "ok" }))).toBe(
			"Ready: installed and signed in",
		);
		expect(cliStatusLabel(one({ name: "a", status: "missing" }))).toBe(
			"Not installed",
		);
	});

	it("names a warning's note, or a fallback when the doctor gave none", () => {
		expect(
			cliStatusLabel(
				one({ name: "a", status: "warn", statusNote: "skills stale" }),
			),
		).toBe("Needs attention: skills stale");
		expect(cliStatusLabel(one({ name: "a", status: "warn" }))).toBe(
			"Needs attention: a problem the doctor did not name",
		);
	});

	it("names an unconfirmed CLI's note, or a sign-in fallback", () => {
		expect(
			cliStatusLabel(
				one({ name: "a", status: "weird", statusNote: "auth check timed out" }),
			),
		).toBe("Not confirmed: auth check timed out");
		expect(cliStatusLabel(one({ name: "a" }))).toBe(
			"Not confirmed: sign-in state unknown",
		);
	});
});
