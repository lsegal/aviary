import { createPinia, setActivePinia } from "pinia";
import { beforeEach, describe, expect, it, vi } from "vitest";

const callTool =
	vi.fn<(name: string, args?: Record<string, unknown>) => Promise<string>>();
vi.mock("../composables/useMCP", () => ({ useMCP: () => ({ callTool }) }));

import {
	agentFilePath,
	isNotTextError,
	isProtectedAgentFile,
	normalizeAgentFileName,
	normalizeRenamedAgentFile,
	useAgentFilesStore,
} from "./agentFiles";

// A fake MCP server that keeps each agent's files in memory.
function fakeServer(initial: Record<string, string[]> = {}) {
	const disk: Record<string, string[]> = structuredClone(initial);
	const templates = ["AGENTS.md", "MEMORY.md"];
	callTool.mockImplementation(async (name, args = {}) => {
		const agent = String(args.agent);
		const files = disk[agent] ?? [];
		switch (name) {
			case "agent_file_list":
				return JSON.stringify(files);
			case "agent_template_sync":
				disk[agent] = [...new Set([...files, ...templates])];
				return "ok";
			case "agent_file_write":
				disk[agent] = [...files, String(args.file)];
				return "ok";
			case "agent_file_rename":
				disk[agent] = files.map((f) => (f === args.file ? String(args.to) : f));
				return "ok";
			case "agent_file_delete":
				disk[agent] = files.filter((f) => f !== args.file);
				return "ok";
			default:
				throw new Error(`unexpected tool ${name}`);
		}
	});
	return disk;
}

function toolNames(): string[] {
	return callTool.mock.calls.map(([name]) => name);
}

beforeEach(() => {
	setActivePinia(createPinia());
	callTool.mockReset();
});

describe("isProtectedAgentFile", () => {
	it("matches built-in files case-insensitively", () => {
		expect(isProtectedAgentFile("AGENTS.md")).toBe(true);
		expect(isProtectedAgentFile("memory.MD")).toBe(true);
		expect(isProtectedAgentFile("notes.md")).toBe(false);
	});
});

describe("normalizeAgentFileName", () => {
	it("trims and appends .md when missing", () => {
		expect(normalizeAgentFileName("  notes ")).toBe("notes.md");
		expect(normalizeAgentFileName("Plan.MD")).toBe("Plan.MD");
	});

	it("returns an empty string for blank names", () => {
		expect(normalizeAgentFileName("   ")).toBe("");
	});
});

describe("normalizeRenamedAgentFile", () => {
	it.each([
		["draft.md", "final", "final.md"],
		["draft.md", "final.txt", "final.txt.md"],
		["data.json", "data2.json", "data2.json"],
		["data.json", " data2 ", "data2.json"],
		["data.json", "data.yaml", "data.yaml"],
		["Makefile", "Justfile", "Justfile"],
		[".env", ".env2", ".env2"],
		["data.json", "  ", ""],
	])("renames %s to %j as %j", (from, name, want) => {
		expect(normalizeRenamedAgentFile(from, name)).toBe(want);
	});
});

describe("isNotTextError", () => {
	it("matches only the server's not-text error", () => {
		expect(
			isNotTextError(
				new Error("reading agent file: pic.png: file is not UTF-8 text"),
			),
		).toBe(true);
		expect(isNotTextError(new Error("no such file"))).toBe(false);
		expect(isNotTextError("file is not UTF-8 text")).toBe(false);
	});
});

describe("agentFilePath", () => {
	it("encodes the agent and adds the file query only when given", () => {
		expect(agentFilePath("my agent")).toEqual({
			path: "/agents/my%20agent/files",
		});
		expect(agentFilePath("a", "notes.md")).toEqual({
			path: "/agents/a/files",
			query: { file: "notes.md" },
		});
	});
});

describe("useAgentFilesStore", () => {
	it("loads root files only and caches them per agent", async () => {
		fakeServer({ a: ["AGENTS.md", "notes.md", "dir/nested.md"] });
		const store = useAgentFilesStore();

		expect(store.files("a")).toEqual([]);
		await expect(store.load("a")).resolves.toEqual(["AGENTS.md", "notes.md"]);
		expect(store.files("a")).toEqual(["AGENTS.md", "notes.md"]);
		expect(store.files("b")).toEqual([]);
		expect(toolNames()).toEqual(["agent_file_list"]);
	});

	it("returns nothing and calls no tool for an empty agent name", async () => {
		const store = useAgentFilesStore();
		await expect(store.load("")).resolves.toEqual([]);
		expect(callTool).not.toHaveBeenCalled();
	});

	it("syncs templates once when an agent has no files", async () => {
		const disk = fakeServer({ a: [] });
		const store = useAgentFilesStore();

		await expect(store.load("a")).resolves.toEqual(["AGENTS.md", "MEMORY.md"]);
		expect(toolNames()).toEqual([
			"agent_file_list",
			"agent_template_sync",
			"agent_file_list",
		]);

		disk.a = [];
		callTool.mockClear();
		await expect(store.load("a")).resolves.toEqual([]);
		expect(toolNames()).toEqual(["agent_file_list"]);
	});

	it("treats malformed or non-array list responses as empty", async () => {
		const store = useAgentFilesStore();
		callTool.mockResolvedValue("not json");
		await expect(store.load("a")).resolves.toEqual([]);

		callTool.mockReset();
		callTool.mockResolvedValue(JSON.stringify({ files: ["x.md"] }));
		await expect(store.load("b")).resolves.toEqual([]);
	});

	it("stringifies non-string list entries", async () => {
		callTool.mockResolvedValue(JSON.stringify([42, "a.md"]));
		const store = useAgentFilesStore();
		await expect(store.load("a")).resolves.toEqual(["42", "a.md"]);
	});

	it("syncTemplates always syncs and reloads", async () => {
		fakeServer({ a: ["notes.md"] });
		const store = useAgentFilesStore();

		await expect(store.syncTemplates("a")).resolves.toEqual([
			"notes.md",
			"AGENTS.md",
			"MEMORY.md",
		]);
		expect(toolNames()).toEqual(["agent_template_sync", "agent_file_list"]);
	});

	describe("create", () => {
		it("writes an empty normalized file and reloads", async () => {
			fakeServer({ a: ["AGENTS.md"] });
			const store = useAgentFilesStore();
			await store.load("a");

			await expect(store.create("a", " notes ")).resolves.toBe("notes.md");
			expect(callTool).toHaveBeenCalledWith("agent_file_write", {
				agent: "a",
				file: "notes.md",
				content: "",
			});
			expect(store.files("a")).toEqual(["AGENTS.md", "notes.md"]);
		});

		it("rejects blank, nested and duplicate names without writing", async () => {
			fakeServer({ a: ["Notes.md"] });
			const store = useAgentFilesStore();
			await store.load("a");
			callTool.mockClear();

			await expect(store.create("a", "  ")).rejects.toThrow(
				"File name is required.",
			);
			await expect(store.create("a", "dir/x")).rejects.toThrow(
				"Files live at the agent's root.",
			);
			await expect(store.create("a", "notes")).rejects.toThrow(
				"notes.md already exists.",
			);
			expect(callTool).not.toHaveBeenCalled();
		});
	});

	describe("rename", () => {
		it("renames a file and reloads", async () => {
			fakeServer({ a: ["AGENTS.md", "draft.md"] });
			const store = useAgentFilesStore();
			await store.load("a");

			await expect(store.rename("a", "draft.md", "final")).resolves.toBe(
				"final.md",
			);
			expect(callTool).toHaveBeenCalledWith("agent_file_rename", {
				agent: "a",
				file: "draft.md",
				to: "final.md",
			});
			expect(store.files("a")).toEqual(["AGENTS.md", "final.md"]);
		});

		it("keeps a file's own extension", async () => {
			fakeServer({ a: ["data.json"] });
			const store = useAgentFilesStore();
			await store.load("a");

			await expect(store.rename("a", "data.json", "data2.json")).resolves.toBe(
				"data2.json",
			);
			expect(store.files("a")).toEqual(["data2.json"]);
		});

		it("returns the same name without calling a tool when unchanged", async () => {
			const store = useAgentFilesStore();
			await expect(store.rename("a", "draft.md", "draft")).resolves.toBe(
				"draft.md",
			);
			expect(callTool).not.toHaveBeenCalled();
		});

		it("rejects invalid, protected and duplicate targets", async () => {
			fakeServer({ a: ["AGENTS.md", "draft.md", "Other.md"] });
			const store = useAgentFilesStore();
			await store.load("a");
			callTool.mockClear();

			await expect(store.rename("a", "draft.md", " ")).rejects.toThrow(
				"File name is required.",
			);
			await expect(store.rename("a", "draft.md", "dir/x")).rejects.toThrow(
				"Files live at the agent's root.",
			);
			await expect(store.rename("a", "AGENTS.md", "x")).rejects.toThrow(
				"Built-in files cannot be renamed.",
			);
			await expect(store.rename("a", "draft.md", "rules")).rejects.toThrow(
				"Built-in files cannot be renamed.",
			);
			await expect(store.rename("a", "draft.md", "other")).rejects.toThrow(
				"other.md already exists.",
			);
			expect(callTool).not.toHaveBeenCalled();
		});
	});

	describe("remove", () => {
		it("deletes a file and reloads", async () => {
			fakeServer({ a: ["AGENTS.md", "draft.md"] });
			const store = useAgentFilesStore();
			await store.load("a");

			await store.remove("a", "draft.md");
			expect(callTool).toHaveBeenCalledWith("agent_file_delete", {
				agent: "a",
				file: "draft.md",
			});
			expect(store.files("a")).toEqual(["AGENTS.md"]);
		});

		it("refuses to delete built-in files", async () => {
			const store = useAgentFilesStore();
			await expect(store.remove("a", "system.md")).rejects.toThrow(
				"Built-in files cannot be deleted.",
			);
			expect(callTool).not.toHaveBeenCalled();
		});
	});
});
