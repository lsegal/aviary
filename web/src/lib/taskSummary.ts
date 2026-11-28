/**
 * What a task does, in a line or two (#1691): the model-written summary of
 * its prompt, which Aviary generates when the prompt is saved, or until then
 * the start of the prompt. A script task shows its leading Lua comment, or
 * nothing.
 */

/** How much of a prompt shows while it has no generated summary. */
export const PROMPT_FALLBACK_CHARS = 200;

export interface SummarizedTask {
	type?: string;
	prompt?: string;
	summary?: string;
}

export interface TaskSummary {
	text: string;
	/** Whether text is the generated summary rather than a fallback. */
	generated: boolean;
}

/** The task's summary, or an empty text when it has nothing to show. */
export function taskSummary(task: SummarizedTask | undefined): TaskSummary {
	if (!task) return { text: "", generated: false };
	const summary = task.summary?.trim() ?? "";
	if (summary && task.type !== "script")
		return { text: summary, generated: true };
	const prompt = task.prompt ?? "";
	if (task.type === "script")
		return { text: luaLeadingComment(prompt), generated: false };
	return { text: promptExcerpt(prompt), generated: false };
}

/** The first chars of prompt on one line, cut at a word with an ellipsis. */
export function promptExcerpt(
	prompt: string,
	chars = PROMPT_FALLBACK_CHARS,
): string {
	const text = prompt.replace(/\s+/g, " ").trim();
	if (text.length <= chars) return text;
	let cut = text.slice(0, chars - 1);
	const space = cut.lastIndexOf(" ");
	if (space > chars / 2) cut = cut.slice(0, space);
	return `${cut.trimEnd()}…`;
}

/**
 * A Lua script's description: the comment it opens with, as `--` lines or a
 * `--[[ ]]` block, on one line. Empty when it opens with code.
 */
export function luaLeadingComment(source: string): string {
	const lines = source.replace(/^#!.*\n/, "").split("\n");
	let i = 0;
	while (i < lines.length && !lines[i].trim()) i++;
	const first = lines[i]?.trim() ?? "";
	const block = first.match(/^--\[(=*)\[(.*)$/s);
	if (block) {
		const close = `]${block[1]}]`;
		const rest = [block[2], ...lines.slice(i + 1)].join("\n");
		const end = rest.indexOf(close);
		return promptExcerpt(end >= 0 ? rest.slice(0, end) : rest);
	}
	const comment: string[] = [];
	for (; i < lines.length; i++) {
		const line = lines[i].trim();
		if (!line.startsWith("--")) break;
		comment.push(line.replace(/^-+/, "").trim());
	}
	return promptExcerpt(comment.join(" "));
}
