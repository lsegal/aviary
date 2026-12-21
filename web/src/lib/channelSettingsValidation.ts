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

// Fields whose meaning depends on the channel type: a Signal daemon address
// in url would become a Slack app-level token, a Signal number a Slack
// integration ID.
const TYPE_SPECIFIC_FIELDS = [
	"id",
	"url",
	"token",
	"separate_top_level_sessions",
] as const;

// setChannelType changes the channel's type and clears the fields that belong
// only to the old type.
export function setChannelType(ch: AgentChannel, type: string): void {
	if (ch.type === type) return;
	if (ch.type) {
		for (const field of TYPE_SPECIFIC_FIELDS) delete ch[field];
	}
	ch.type = type;
}
