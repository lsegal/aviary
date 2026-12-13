import { describe, expect, it } from "vitest";
import { providerBaseURIError } from "./providerBaseURI";

describe("providerBaseURIError", () => {
	it.each([
		"http://127.0.0.1:8000",
		"https://vllm.example.com/v1",
		" http://localhost:65535 ",
		"HTTP://[::1]:11434",
		"http://user@host:8000/v1",
	])("accepts %s", (uri) => {
		expect(providerBaseURIError(uri)).toBeNull();
	});

	it.each([
		["not a url", "absolute http:// or https:// URL"],
		["localhost:8000", "must use http or https, not localhost"],
		["ftp://host:21", "must use http or https, not ftp"],
		["ftp://host:99999", "must use http or https"],
		["http://host:99999", "port 99999 out of range"],
		["http://host:0", "port 0 out of range"],
		["http://host:abc", "port abc out of range"],
		["http:///v1", "has no host"],
		["http://:8000", "has no host"],
		["http://bad host", "absolute http:// or https:// URL"],
	])("rejects %s", (uri, message) => {
		expect(providerBaseURIError(uri)).toContain(message);
	});
});
