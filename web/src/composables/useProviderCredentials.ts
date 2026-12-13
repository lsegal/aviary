import { type Ref, ref, watch } from "vue";
import { KNOWN_PROVIDERS } from "./useProviderAuth";

/**
 * Credential names owned by the Providers table (`<provider>:oauth` and
 * `<provider>:default`). Storing one through Extra Secrets would overwrite
 * a provider credential, so those names are reserved.
 */
export const PROVIDER_CREDENTIAL_KEYS: ReadonlySet<string> = new Set(
	KNOWN_PROVIDERS.flatMap((p) => [`${p.authId}:oauth`, `${p.authId}:default`]),
);

export function isProviderCredentialKey(name: string): boolean {
	return PROVIDER_CREDENTIAL_KEYS.has(name.trim().toLowerCase());
}

/** Whether a stored provider OAuth token is usable; "unknown" until checked. */
export type OAuthStatus = "valid" | "expired" | "invalid" | "unknown";

function parseOAuthStatus(raw: string): OAuthStatus {
	try {
		const status = (JSON.parse(raw) as { oauth_status?: unknown }).oauth_status;
		if (status === "valid" || status === "expired" || status === "invalid") {
			return status;
		}
	} catch {
		// fall through
	}
	return "unknown";
}

/**
 * Tracks the server-reported status of each stored provider OAuth token, so
 * the Providers table shows "Authorized" only for a token that can be used.
 */
export function useOAuthStatuses(
	credentials: Ref<string[]>,
	callTool: (name: string, args?: Record<string, unknown>) => Promise<string>,
) {
	const statuses = ref<Record<string, OAuthStatus>>({});
	let generation = 0;

	async function refresh(creds: string[]) {
		const current = ++generation;
		const keys = creds.filter(
			(c) => c.endsWith(":oauth") && PROVIDER_CREDENTIAL_KEYS.has(c),
		);
		const entries = await Promise.all(
			keys.map(async (key): Promise<[string, OAuthStatus]> => {
				try {
					return [
						key,
						parseOAuthStatus(await callTool("auth_get", { name: key })),
					];
				} catch {
					return [key, "unknown"];
				}
			}),
		);
		if (current === generation) statuses.value = Object.fromEntries(entries);
	}

	watch(credentials, (creds) => void refresh(creds), { immediate: true });

	return { oauthStatuses: statuses };
}
