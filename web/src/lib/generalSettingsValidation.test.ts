import { describe, expect, it } from "vitest";
import {
	concurrencyError,
	firstGeneralFieldError,
	generalFieldErrors,
	portError,
} from "./generalSettingsValidation";

describe("concurrencyError", () => {
	it.each(["", "  ", "auto", " AUTO ", "1", "12"])("accepts %j", (raw) => {
		expect(concurrencyError(raw)).toBeNull();
	});

	it.each(["abc", "0", "-2", "5x", "1.5", "00"])("rejects %j", (raw) => {
		expect(concurrencyError(raw)).toContain(`not "${raw}"`);
	});
});

describe("portError", () => {
	it.each(["", "1", "9222", "65535", " 16677 "])("accepts %j", (raw) => {
		expect(portError("Port", raw)).toBeNull();
	});

	it.each(["0", "65536", "70000", "99999", "80a"])("rejects %j", (raw) => {
		expect(portError("Port", raw)).toBe(
			`Port must be between 1 and 65535, not ${raw}.`,
		);
	});
});

describe("generalFieldErrors", () => {
	it("reports each field and picks the first in page order", () => {
		const none = generalFieldErrors({
			concurrency: "auto",
			serverPort: "16677",
			cdpPort: "",
		});
		expect(firstGeneralFieldError(none)).toBeNull();

		const all = generalFieldErrors({
			concurrency: "abc",
			serverPort: "99999",
			cdpPort: "70000",
		});
		expect(all.serverPort).toContain("Server port");
		expect(all.concurrency).toContain("Concurrency");
		expect(firstGeneralFieldError(all)).toBe(all.cdpPort);
		expect(
			firstGeneralFieldError({ ...all, cdpPort: null, concurrency: null }),
		).toBe(all.serverPort);
	});
});
