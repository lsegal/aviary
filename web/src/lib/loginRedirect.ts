import type { LocationQueryValue, RouteLocationRaw } from "vue-router";

/** Where signing in lands when no page was requested. */
export const DEFAULT_LANDING = "/agents";

/**
 * The page a `?redirect=` login query names, when it is safe to go to: a
 * path on this origin. Absolute URLs, protocol-relative `//host` (and its
 * `/\host` spelling, which browsers read the same way), control characters
 * and the login page itself are rejected, so a crafted link cannot send a
 * user off-site after they sign in.
 */
export function safeRedirect(
	value: LocationQueryValue | LocationQueryValue[] | undefined,
): string | null {
	const target = Array.isArray(value) ? value[0] : value;
	if (typeof target !== "string" || !target.startsWith("/")) return null;
	if (target[1] === "/" || target[1] === "\\") return null;
	// biome-ignore lint/suspicious/noControlCharactersInRegex: rejecting them is the point
	if (/[\u0000-\u001f\u007f]/.test(target)) return null;
	const path = target.split(/[?#]/, 1)[0];
	if (path === "/login" || path.startsWith("/login/")) return null;
	return target;
}

/** Where to go once signed in: the requested page, or the default landing. */
export function afterLogin(
	value: LocationQueryValue | LocationQueryValue[] | undefined,
): string {
	return safeRedirect(value) ?? DEFAULT_LANDING;
}

/** The login page, remembering `fullPath` so signing in returns there. */
export function loginRoute(fullPath: string): RouteLocationRaw {
	return safeRedirect(fullPath)
		? { path: "/login", query: { redirect: fullPath } }
		: "/login";
}
