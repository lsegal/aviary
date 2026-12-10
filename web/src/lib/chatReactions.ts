// Replies and reactions on chat messages (#2639).

/** The message a reply quotes, as the server stores it. */
export interface MessageReply {
	id: string;
	role?: string;
	sender?: string;
	content?: string;
}

/** One emoji reaction on a message. */
export interface MessageReaction {
	emoji: string;
	/** "user" or "agent". */
	by: string;
	name?: string;
	timestamp?: string;
}

/** A reaction chip: one emoji with everyone who placed it. */
export interface ReactionGroup {
	emoji: string;
	count: number;
	/** The user placed this one, so clicking the chip removes it. */
	mine: boolean;
	/** The agent placed this one. */
	byAgent: boolean;
	title: string;
}

/** The reaction bar's quick emoji. */
export const REACTION_EMOJIS = ["👍", "❤️", "😂", "😮", "😢", "❌", "✅", "🎉"];

/** The full emoji picker the reaction bar's "+" opens (#2656): the quick
 * emoji first, then more of the common ones. */
export const ALL_REACTION_EMOJIS = [
	...REACTION_EMOJIS,
	"👎",
	"🙏",
	"👏",
	"🙌",
	"💪",
	"👀",
	"🤔",
	"🤯",
	"😀",
	"😅",
	"🥲",
	"😍",
	"😎",
	"🥳",
	"😴",
	"😡",
	"🔥",
	"💯",
	"⭐",
	"✨",
	"🚀",
	"⚡",
	"💡",
	"🐛",
	"✔️",
	"⚠️",
	"❓",
	"❗",
	"⏳",
	"📌",
	"📝",
	"🛠️",
];

/** Swiping a message this far right starts a reply. */
export const SWIPE_REPLY_PX = 60;
/** Holding a message this long opens its message menu. */
export const LONG_PRESS_MS = 500;

/** The first non-empty line of text, cut to max characters. */
export function firstLine(text: string | undefined, max = 120): string {
	const line =
		(text ?? "")
			.split("\n")
			.map((l) => l.trim())
			.find((l) => l !== "") ?? "";
	return line.length > max ? `${line.slice(0, max - 1)}…` : line;
}

/** Whether the user placed emoji on a message with these reactions. */
export function hasUserReaction(
	reactions: MessageReaction[] | undefined,
	emoji: string,
): boolean {
	return (reactions ?? []).some((r) => r.emoji === emoji && r.by === "user");
}

/** Adds or removes the user's reaction, as the server applies it. */
export function applyUserReaction(
	reactions: MessageReaction[] | undefined,
	emoji: string,
	remove: boolean,
): MessageReaction[] {
	const list = reactions ?? [];
	const at = list.findIndex(
		(r) => r.emoji === emoji && r.by === "user" && !r.name,
	);
	if (remove) return at === -1 ? list : list.filter((_, i) => i !== at);
	if (at !== -1) return list;
	return [...list, { emoji, by: "user", timestamp: new Date().toISOString() }];
}

/** Groups reactions into chips, in the order each emoji was first placed. */
export function groupReactions(
	reactions: MessageReaction[] | undefined,
	agentName: string,
): ReactionGroup[] {
	const groups = new Map<string, ReactionGroup & { who: string[] }>();
	for (const r of reactions ?? []) {
		let g = groups.get(r.emoji);
		if (!g) {
			g = {
				emoji: r.emoji,
				count: 0,
				mine: false,
				byAgent: false,
				title: "",
				who: [],
			};
			groups.set(r.emoji, g);
		}
		g.count += 1;
		if (r.by === "agent") {
			g.byAgent = true;
			g.who.push(agentName || "Agent");
		} else if (r.name) {
			g.who.push(r.name);
		} else {
			g.mine = true;
			g.who.push("You");
		}
	}
	return [...groups.values()].map(({ who, ...g }) => ({
		...g,
		title: `Reacted by ${who.join(", ")}`,
	}));
}
