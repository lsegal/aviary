// providerBaseURIError mirrors the server's config.ValidateBaseURI: it returns
// a message when raw is not an absolute http:// or https:// URL with a host
// and, when a port is given, a port in 1–65535; otherwise null.
export function providerBaseURIError(raw: string): string | null {
	const value = raw.trim();
	const scheme = /^([a-z][a-z0-9+.-]*):/i.exec(value)?.[1]?.toLowerCase();
	if (!scheme) {
		return `Base URI "${value}" must be an absolute http:// or https:// URL.`;
	}
	if (scheme !== "http" && scheme !== "https") {
		return `Base URI "${value}" must use http or https, not ${scheme}.`;
	}
	const authority = /^[a-z]+:\/\/([^/?#]*)/i.exec(value)?.[1] ?? "";
	const hostPort = authority.slice(authority.lastIndexOf("@") + 1);
	const [, host = "", port = ""] =
		/^(\[[^\]]*\]|[^:]*)(?::(.*))?$/.exec(hostPort) ?? [];
	if (!host) return `Base URI "${value}" has no host.`;
	if (port) {
		const n = Number(port);
		if (!/^\d+$/.test(port) || n < 1 || n > 65535) {
			return `Base URI "${value}" has port ${port} out of range; must be 1–65535.`;
		}
	}
	try {
		new URL(value);
	} catch {
		return `Base URI "${value}" must be an absolute http:// or https:// URL.`;
	}
	return null;
}
