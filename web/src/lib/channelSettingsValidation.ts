// Validation for a channel's settings form. Invalid input is reported inline
// and blocks Save instead of being dropped or failing the save with a server
// error (#3245).

import type { AgentChannel, AllowFromEntry } from "../stores/settings";
import { channelName } from "./channels";

// allowFromError returns a message when the entry names no sender; an entry
// without From would otherwise be dropped on save.
export function allowFromError(
	entry: Pick<AllowFromEntry, "from">,
): string | null {
	if ((entry.from ?? "").trim()) return null;
	return "From is required. Enter *, a user ID or a phone number, or remove the entry.";
}

// groupChatHistoryError returns a message unless value is empty or a whole
// number of at least -1.
export function groupChatHistoryError(value: unknown): string | null {
	if (value === undefined || value === null || value === "") return null;
	if (typeof value === "number" && Number.isInteger(value) && value >= -1)
		return null;
	return `Group chat history must be a whole number of at least -1, not ${value}.`;
}

// firstChannelFieldError returns the first error among the channels, prefixed
// with the agent and channel it belongs to, or null.
export function firstChannelFieldError(
	agents: Array<{ name?: string; channels?: AgentChannel[] }>,
): string | null {
	for (const agent of agents) {
		for (const ch of agent.channels ?? []) {
			const where = `${agent.name || "Agent"} / ${channelName(ch) || "channel"}`;
			for (const [n, entry] of (ch.allow_from ?? []).entries()) {
				const err = allowFromError(entry);
				if (err) return `${where}, Allow From entry ${n + 1}: ${err}`;
			}
			const err = groupChatHistoryError(ch.group_chat_history);
			if (err) return `${where}: ${err}`;
		}
	}
	return null;
}
