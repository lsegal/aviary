import type { AgentChannel, AgentTask } from "../stores/settings";

/** The channel's display name: its name, else its ID, else its type. */
export function channelName(
	ch: Pick<AgentChannel, "name" | "id" | "type">,
): string {
	return ch.name?.trim() || ch.id?.trim() || ch.type;
}

/** The workflows among tasks that watch the channel, by its name or ID. */
export function channelWorkflows(
	ch: Pick<AgentChannel, "name" | "id" | "type">,
	tasks: AgentTask[],
): AgentTask[] {
	const names = [channelName(ch).toLowerCase(), (ch.id ?? "").toLowerCase()];
	return tasks.filter((t) =>
		names.includes((t.channel ?? "").trim().toLowerCase()),
	);
}

/** The delivery target that picks the channel named name. */
export function channelTarget(name: string): string {
	return `channel:${name.trim()}`;
}

/** The channel name a "channel:<name>" target picks, or "". */
export function channelTargetName(target?: string): string {
	const t = target?.trim() ?? "";
	return t.startsWith("channel:") ? t.slice("channel:".length).trim() : "";
}

/** The channel's conversation view. */
export function channelPath(agent: string, name = ""): string {
	const base = `/agents/${encodeURIComponent(agent)}/channels`;
	return name ? `${base}/${encodeURIComponent(name)}` : base;
}

/** The channel's settings form. */
export function channelSettingsPath(agent: string, name: string): string {
	return `${channelPath(agent, name)}/settings`;
}

/** The channel's Workflows settings tab, optionally opened on one workflow. */
export function workflowSettingsPath(
	agent: string,
	channel: string,
	workflow = "",
): { path: string; query: Record<string, string> } {
	const query: Record<string, string> = { tab: "workflows" };
	if (workflow) query.workflow = workflow;
	return { path: channelSettingsPath(agent, channel), query };
}

/** A channel's session, from channel_sessions. */
export interface ChannelSession {
	id: string;
	agent_id: string;
	name?: string;
	title?: string;
	created_at: string;
	last_message_at?: string;
	is_processing?: boolean;
	/** The channel's own session, where deliveries to the channel land. */
	own: boolean;
}

export const CHANNEL_TYPES = [
	{ value: "slack", label: "Slack" },
	{ value: "discord", label: "Discord" },
	{ value: "signal", label: "Signal" },
] as const;

/** Whether type is a channel type MessagingLogo has a logo for. */
export function isKnownChannelType(
	type: string,
): type is (typeof CHANNEL_TYPES)[number]["value"] {
	return CHANNEL_TYPES.some((t) => t.value === type);
}

/** The label of a channel type, such as "Slack". */
export function channelTypeLabel(type: string): string {
	return CHANNEL_TYPES.find((t) => t.value === type)?.label ?? type;
}

/** The connection fields whose meaning depends on the channel's type. */
const TYPE_FIELDS = [
	"id",
	"url",
	"token",
	"deliver_to",
	"separate_top_level_sessions",
] as const;
type TypeFields = Partial<Pick<AgentChannel, (typeof TYPE_FIELDS)[number]>>;

/** Each channel's connection fields, kept per type while its form is open. */
const typeFieldStash = new WeakMap<AgentChannel, Map<string, TypeFields>>();

/**
 * Switches ch to type. The old type's connection fields are cleared, since a
 * Slack app token would otherwise land in Signal's plain-text daemon address,
 * and are kept aside so switching back restores them.
 */
export function setChannelType(ch: AgentChannel, type: string): void {
	if (ch.type === type) return;
	let stash = typeFieldStash.get(ch);
	if (!stash) {
		stash = new Map();
		typeFieldStash.set(ch, stash);
	}
	const kept: TypeFields = {};
	for (const field of TYPE_FIELDS) {
		if (ch[field] !== undefined) Object.assign(kept, { [field]: ch[field] });
		delete ch[field];
	}
	stash.set(ch.type, kept);
	Object.assign(ch, stash.get(type) ?? {});
	ch.type = type;
}

/** Whether value looks like a Slack app or bot token. */
function looksLikeSlackToken(value: string): boolean {
	return /^xox[a-z]-|^xapp-/.test(value);
}

/** A problem with a Signal channel's ID (its E.164 phone number), or "". */
export function signalIdProblem(id?: string): string {
	const v = id?.trim() ?? "";
	if (!v || /^\+[1-9][0-9]{6,14}$/.test(v)) return "";
	return "Expected an E.164 phone number, such as +15551234567.";
}

/** A problem with a Signal channel's signal-cli daemon address, or "". */
export function signalAddressProblem(url?: string): string {
	const v = url?.trim() ?? "";
	if (!v || v.startsWith("auth:")) return "";
	if (looksLikeSlackToken(v)) {
		return "This looks like a Slack token, not a daemon address. Clear it and enter host:port.";
	}
	const m = /^(\[[^\]]+\]|[^:\s/]+):(\d+)$/.exec(v);
	const port = m ? Number(m[2]) : 0;
	if (port >= 1 && port <= 65535) return "";
	return "Expected host:port, such as 127.0.0.1:7583.";
}
