// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import {
	attachmentName,
	MAX_ATTACHMENT_BYTES,
	readAttachment,
} from "./attachments";

function textOf(dataURL: string): string {
	const b64 = dataURL.slice(dataURL.indexOf(",") + 1);
	const binary = atob(b64);
	const bytes = Uint8Array.from(binary, (c) => c.charCodeAt(0));
	return new TextDecoder().decode(bytes);
}

afterEach(() => {
	vi.useRealTimers();
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

describe("readAttachment", () => {
	it("reads an image as a data URL attachment", async () => {
		const file = new File([new Uint8Array([1, 2, 3])], "pic.png", {
			type: "image/png",
		});
		const result = await readAttachment(file);
		expect("attachment" in result).toBe(true);
		if (!("attachment" in result)) return;
		expect(result.attachment.name).toBe("pic.png");
		expect(result.attachment.kind).toBe("image");
		expect(result.attachment.dataURL).toMatch(/^data:image\/png;base64,/);
		expect(result.attachment.dataURL).toContain("AQID");
	});

	it("names an unnamed pasted image 'image'", async () => {
		const file = new File([new Uint8Array([1])], "", { type: "image/jpeg" });
		const result = await readAttachment(file);
		expect("attachment" in result && result.attachment.name).toBe("image");
	});

	it("reads a UTF-8 text file into a named text/plain data URL", async () => {
		const file = new File(["héllo ✓ wörld"], "notes & todo.txt", {
			type: "text/plain",
		});
		const result = await readAttachment(file);
		if (!("attachment" in result)) throw new Error("expected attachment");
		const { attachment } = result;
		expect(attachment.kind).toBe("text");
		expect(attachment.name).toBe("notes & todo.txt");
		expect(attachment.dataURL).toMatch(
			/^data:text\/plain;name=notes%20%26%20todo\.txt;base64,/,
		);
		expect(textOf(attachment.dataURL)).toBe("héllo ✓ wörld");
		expect(attachmentName(attachment.dataURL)).toBe("notes & todo.txt");
	});

	it("treats untyped UTF-8 content as text and names it 'file'", async () => {
		const file = new File(["plain"], "");
		const result = await readAttachment(file);
		if (!("attachment" in result)) throw new Error("expected attachment");
		expect(result.attachment.name).toBe("file");
		expect(result.attachment.kind).toBe("text");
		expect(textOf(result.attachment.dataURL)).toBe("plain");
	});

	it("rejects binary files containing NUL bytes", async () => {
		const file = new File([new Uint8Array([0x41, 0x00, 0x42])], "a.bin", {
			type: "application/octet-stream",
		});
		expect(await readAttachment(file)).toEqual({
			error:
				"a.bin can't be attached: only images and text files are supported.",
		});
	});

	it("rejects files that are not valid UTF-8", async () => {
		const file = new File([new Uint8Array([0xff, 0xfe, 0x41])], "latin.txt");
		expect(await readAttachment(file)).toEqual({
			error:
				"latin.txt can't be attached: only images and text files are supported.",
		});
	});

	it("rejects files over the size limit without reading them", async () => {
		const file = new File(["x"], "big.log");
		Object.defineProperty(file, "size", { value: MAX_ATTACHMENT_BYTES + 1 });
		const readSpy = vi.spyOn(FileReader.prototype, "readAsArrayBuffer");
		expect(await readAttachment(file)).toEqual({
			error: "big.log is larger than 10 MB.",
		});
		expect(readSpy).not.toHaveBeenCalled();
	});

	it("accepts a file exactly at the size limit", async () => {
		const file = new File(["ok"], "edge.txt");
		Object.defineProperty(file, "size", { value: MAX_ATTACHMENT_BYTES });
		const result = await readAttachment(file);
		expect("attachment" in result).toBe(true);
	});

	it("gives every attachment a distinct id, even at the same instant", async () => {
		vi.useFakeTimers();
		vi.setSystemTime(new Date("2026-01-02T03:04:05Z"));
		const stamp = Date.now().toString(36);
		const a = await readAttachment(new File(["a"], "a.txt"));
		const b = await readAttachment(new File(["b"], "b.txt"));
		if (!("attachment" in a) || !("attachment" in b)) {
			throw new Error("expected attachments");
		}
		expect(a.attachment.id).toMatch(new RegExp(`^att-${stamp}-\\d+$`));
		expect(b.attachment.id).toMatch(new RegExp(`^att-${stamp}-\\d+$`));
		expect(a.attachment.id).not.toBe(b.attachment.id);
	});

	it("rejects with the reader's error when reading fails", async () => {
		const failure = new Error("read failed");
		class FailingReader {
			result: string | ArrayBuffer | null = null;
			error: Error | null = null;
			onload: (() => void) | null = null;
			onerror: (() => void) | null = null;
			readAsArrayBuffer() {
				this.error = failure;
				queueMicrotask(() => this.onerror?.());
			}
			readAsDataURL() {
				this.readAsArrayBuffer();
			}
		}
		vi.stubGlobal("FileReader", FailingReader);
		await expect(readAttachment(new File(["x"], "x.txt"))).rejects.toBe(
			failure,
		);
		await expect(
			readAttachment(new File(["x"], "x.png", { type: "image/png" })),
		).rejects.toBe(failure);
	});

	it("resolves an empty result as empty content", async () => {
		class EmptyReader {
			result: string | ArrayBuffer | null = null;
			onload: (() => void) | null = null;
			readAsDataURL() {
				queueMicrotask(() => this.onload?.());
			}
		}
		vi.stubGlobal("FileReader", EmptyReader);
		const result = await readAttachment(
			new File(["x"], "x.png", { type: "image/png" }),
		);
		expect("attachment" in result && result.attachment.dataURL).toBe("");
	});
});

describe("attachmentName", () => {
	it("returns the decoded name parameter", () => {
		expect(
			attachmentName("data:text/plain;name=my%20file.md;base64,aGk="),
		).toBe("my file.md");
	});

	it("returns an empty string when there is no name", () => {
		expect(attachmentName("data:image/png;base64,AAAA")).toBe("");
		expect(attachmentName("https://example.test/a.png")).toBe("");
	});

	it("reads a header without a comma", () => {
		expect(attachmentName("data:text/plain;name=a.txt")).toBe("a.txt");
	});

	it("ignores data after the comma", () => {
		expect(attachmentName("data:text/plain;base64,name=x;name=y")).toBe("");
	});

	it("falls back to the raw name when it is not valid percent-encoding", () => {
		expect(attachmentName("data:text/plain;name=100%;base64,aGk=")).toBe(
			"100%",
		);
	});
});
