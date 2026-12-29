// Project settings and the add-project flow. A project belongs to exactly one
// Aviary agent: it is listed in that agent's `projects:` section of
// aviary.yaml, whose entries carry each project's optional job reports. The
// settings every project runs under are one shared set, the top-level
// `projects:` section, which holds only values that differ from the defaults
// below, mirroring internal/config/projects.go. Both are read and written
// with config_get / config_save.
// The add-project checks come from project_check and clones from
// project_clone_list; their responses are normalized here so the views never
// depend on the raw payload shape.

import type { ApprovalMode } from "../stores/settings";
import {
	type ModelListValue,
	modelBalance,
	modelListLabel,
	modelListValue,
	modelNames,
} from "./modelList";
import type { ProjectMode, ProjectModeChoice } from "./projects";

export type Delivery = "browser" | "poll" | "webhook";

/** A project's opt-in to job reports through an Aviary agent's channels. */
export interface ProjectReportsEntry {
	agent: string;
	targets: string[];
	/** Reported events; absent reports every one of REPORT_EVENTS. */
	events?: string[];
}

/** One watched project in an agent's `projects:` list. */
export interface ProjectEntry {
	target: string;
	reports?: ProjectReportsEntry;
	// Other per-project settings pass through untouched.
	[key: string]: unknown;
	/** The project's own mode, overriding the shared one (#1371); unset
	 * follows the shared mode. "manual" never searches for issues (#1307). */
	mode?: ProjectMode;
	/** How long the project's done and failed jobs are kept, overriding the
	 * shared finished_ttl (#1460); unset follows the shared value. */
	finished_ttl?: string;
	/** How many of the project's jobs run at once (#2696), under the shared
	 * projects.concurrency, which stays the ceiling; unset uses only that. */
	concurrency?: number;
	/** How many of the shared projects.concurrency slots are kept for this
	 * project alone (#2698); at most its own concurrency, and every project's
	 * reserve together fits under the shared limit. Unset reserves none. */
	reserve?: number;
	/** The project's own job model and fallbacks, CLI provider models such
	 * as claude/opus, overriding the shared job model and the owning agent's
	 * (#1905); unset inherits them. model may list several primaries that
	 * new jobs are balanced across by model_balance (#2718). */
	model?: ModelListValue;
	model_balance?: string;
	fallbacks?: string[];
	/** The project's own models for its merge (gh-safe-merge) and discuss
	 * (gh-discuss) jobs and for the watchdog's unblock call, in place of
	 * model for those only (#1909); unset inherits. */
	merge_model?: ModelListValue;
	merge_fallbacks?: string[];
	discuss_model?: ModelListValue;
	discuss_fallbacks?: string[];
	unblock_model?: ModelListValue;
}

/** The job kinds a saved project can give models of their own (#1909):
 * "" is its job models, which issue jobs run on and the others inherit. */
export type JobModelKind = "" | "merge" | "discuss" | "unblock";

/** The entry fields of kind's model and fallbacks; unblock has no
 * fallbacks. */
function jobModelFields(kind: JobModelKind): {
	model: string;
	fallbacks: string | null;
} {
	if (!kind) return { model: "model", fallbacks: "fallbacks" };
	return {
		model: `${kind}_model`,
		fallbacks: kind === "unblock" ? null : `${kind}_fallbacks`,
	};
}

/** The reports form. With enabled false nothing is saved. */
export interface ProjectReports {
	enabled: boolean;
	agent: string;
	targets: string[];
	events: string[];
}

/** An agent's `projects:` as stored in aviary.yaml: the projects it owns. */
export type AgentProjectsSection = ProjectEntry[];

/** The shared top-level `projects:` settings as stored in aviary.yaml (snake_case, sparse). */
export interface ProjectsSection {
	concurrency?: number;
	interval?: string;
	delivery?: string;
	browser_vision?: boolean;
	browser_visible?: boolean;
	ready_state?: string;
	filter?: string[];
	all_issues?: boolean;
	allowed_commenters?: string[];
	/** The mode of every project without its own; unset means watch. */
	mode?: ProjectMode;
	no_merge?: boolean;
	no_changelog?: boolean;
	approval_mode?: ApprovalMode;
	/** The full approval mode, read when approval_mode is unset; saving folds it into approval_mode. */
	yolo?: boolean;
	/** CLI provider model every project's jobs run on in place of the owning
	 * agent's, or several balanced across new jobs by model_balance. */
	model?: ModelListValue;
	model_balance?: string;
	/** Fallbacks of model, in order; ignored without model. */
	fallbacks?: string[];
	unblock_interval?: string;
	temp_dirs?: string[];
	/** How long done and failed jobs are kept; unset means DEFAULT_FINISHED_TTL. */
	finished_ttl?: string;
	// Fields this page doesn't edit (webhook, unblock_agent, ...) pass through untouched.
	[key: string]: unknown;
}

/** The shared projects settings, with defaults filled in. */
export interface ProjectSettings {
	concurrency: number;
	readyState: string;
	delivery: Delivery;
	/** Browser delivery's capped screenshot fallback. */
	browserVision: boolean;
	/** Shows the browser browser delivery reads with, for debugging. */
	browserVisible: boolean;
	interval: string;
	filter: string[];
	allIssues: boolean;
	commenters: string[];
	/** The mode of every project without its own. */
	mode: ProjectMode;
	merge: boolean;
	changelog: boolean;
	/** Projects' approval-mode override; empty follows the general approval mode. */
	approvalMode: ApprovalMode | "";
	/** Jobs' model override, one or several primaries; empty keeps each
	 * owning agent's model and fallbacks. */
	model: string[];
	/** How several primaries are balanced across new jobs. */
	modelBalance: string;
	fallbacks: string[];
	unblockInterval: string;
	tempDirs: string[];
	/** How long done and failed jobs are kept; empty uses DEFAULT_FINISHED_TTL. */
	finishedTTL: string;
}

export const DEFAULT_CONCURRENCY = 3;
/** projects.finished_ttl's default, matching config.DefaultProjectsFinishedTTL. */
export const DEFAULT_FINISHED_TTL = "2w";
export const DEFAULT_DELIVERY: Delivery = "browser";
export const DEFAULT_INTERVAL = "30s";
export const DEFAULT_BROWSER_INTERVAL = "20s";

/** The poll interval a delivery mode uses when none is set. */
export function defaultInterval(delivery: Delivery): string {
	return delivery === "browser" ? DEFAULT_BROWSER_INTERVAL : DEFAULT_INTERVAL;
}
export const DEFAULT_FILTER = ["assignee:@me"];

// The job events a project can report, from config.ProjectReportEvents.
export const REPORT_EVENTS: { key: string; label: string }[] = [
	{ key: "merged", label: "Merged" },
	{ key: "failed", label: "Failed" },
	{ key: "waiting", label: "Waiting on an answer" },
];

export const DELIVERY_OPTIONS: { key: Delivery; label: string }[] = [
	{ key: "browser", label: "Aviary's browser, signed in as you" },
	{ key: "poll", label: "Poll with gh" },
	{ key: "webhook", label: "Webhook (ngrok tunnel)" },
];

function strings(v: unknown): string[] {
	return Array.isArray(v)
		? v
				.filter((s): s is string => typeof s === "string")
				.map((s) => s.trim())
				.filter(Boolean)
		: [];
}

/** Whether repo is OWNER/REPO, as core.ValidRepo checks it. */
function validRepo(repo: string): boolean {
	const parts = repo.split("/");
	return parts.length === 2 && parts.every(Boolean) && !/[ \t\r\n]/.test(repo);
}

/**
 * Whether u, parsed from raw, is an https://github.com URL with no
 * credentials, query or fragment, as core.TargetKey requires. raw is checked
 * too because URL drops an empty "?" or "#".
 */
function isPlainGitHubURL(u: URL, raw: string): boolean {
	const github = u.protocol === "https:" && u.host === "github.com";
	const anonymous = !u.username && !u.password;
	return github && anonymous && !/[?#]/.test(raw);
}

/**
 * The key two spellings of one watch target share, as core.TargetKey
 * builds it: OWNER/REPO (with or without a trailing slash), a repository URL
 * (with or without .git or a trailing slash), and project and discussions
 * URLs, compared case-insensitively. Empty when value is not a valid target.
 */
export function targetKey(value: string): string {
	const v = value.trim();
	const repo = v.endsWith("/") ? v.slice(0, -1) : v;
	const key = (...fields: string[]) => fields.join("\u0000").toLowerCase();
	if (validRepo(v) || validRepo(repo))
		return key("repo", validRepo(v) ? v : repo);
	let u: URL;
	try {
		u = new URL(v);
	} catch {
		return "";
	}
	if (!isPlainGitHubURL(u, v)) return "";
	const p = u.pathname.split("/").filter(Boolean);
	const full = (...parts: string[]) => parts.every(Boolean);
	if (p.length === 2)
		return key("repo", `${p[0]}/${p[1].replace(/\.git$/, "")}`);
	if (p.length === 4 && p[2] === "projects") {
		if ((p[0] === "users" || p[0] === "orgs") && full(p[1], p[3]))
			return key("owner-project", p[0], p[1], p[3]);
		return key("repo-project", `${p[0]}/${p[1]}`, p[3]);
	}
	if (p.length === 3 && p[2] === "discussions")
		return key("discussions", `${p[0]}/${p[1]}`);
	if (p.length === 5 && p[2] === "discussions" && p[3] === "categories")
		return key("discussions", `${p[0]}/${p[1]}`, p[4]);
	return "";
}

/**
 * Whether a and b name the same watch target however each is spelled; a
 * value that is not a valid target only matches the same text, ignoring case.
 */
function sameTarget(a: string | undefined, b: string): boolean {
	const ka = targetKey(a ?? "");
	const kb = targetKey(b);
	if (ka || kb) return ka === kb;
	return (a ?? "").trim().toLowerCase() === b.trim().toLowerCase();
}

/** Whether target is among the watched projects. */
export function isListed(
	section: AgentProjectsSection | undefined,
	target: string,
): boolean {
	return (section ?? []).some((p) => sameTarget(p.target, target));
}

/** The watched targets, in order. */
export function projectTargets(
	section: AgentProjectsSection | undefined,
): string[] {
	return (section ?? []).map((p) => (p.target ?? "").trim()).filter(Boolean);
}

/** The parts of the Aviary config a project's job models come from. */
export interface JobModelsConfig {
	agents?: {
		name: string;
		model?: ModelListValue;
		fallbacks?: string[];
		projects?: AgentProjectsSection;
	}[];
	models?: { defaults?: { model?: ModelListValue; fallbacks?: string[] } };
	projects?: {
		model?: ModelListValue;
		model_balance?: string;
		fallbacks?: string[];
		mode?: string;
		finished_ttl?: string;
		concurrency?: number;
		unblock_agent?: string;
		unblock_model?: ModelListValue;
	};
}

/**
 * The job model override, projects.model then projects.fallbacks, with
 * provider:model shorthands such as claude:opus written as claude/opus, as
 * config.NormalizeProjectModel does. Empty when projects.model is unset.
 */
export function jobModelOverride(
	cfg: JobModelsConfig | null | undefined,
	cliProviders: readonly string[] = [],
): string[] {
	return normalizeModelList(
		cfg?.projects?.model,
		cfg?.projects?.fallbacks,
		cliProviders,
	);
}

/** A model's primaries then its fallbacks, normalized as jobModelOverride
 * does; empty when the model is unset. */
function normalizeModelList(
	model: unknown,
	fallbacks: unknown,
	cliProviders: readonly string[],
): string[] {
	const normalize = (m: string) => {
		const v = m.trim();
		const [provider, ...rest] = v.split(":");
		return !v.includes("/") && rest.length && cliProviders.includes(provider)
			? `${provider}/${rest.join(":")}`
			: v;
	};
	const primaries = modelNames(model).map(normalize).filter(Boolean);
	if (!primaries.length) return [];
	return [...primaries, ...strings(fallbacks).map(normalize).filter(Boolean)];
}

/** A saved project's own job model and fallbacks (#1905), or with kind its
 * own merge, discuss or unblock model (#1909); model is "" when the project
 * inherits. model is the first primary; models lists every one (#2718). */
export function projectJobModels(
	section: AgentProjectsSection | undefined,
	target: string,
	kind: JobModelKind = "",
): { model: string; models: string[]; fallbacks: string[] } {
	const fields = jobModelFields(kind);
	const entry = (section ?? []).find((p) => sameTarget(p.target, target));
	const models = modelNames(entry?.[fields.model]);
	const model = models[0] ?? "";
	return {
		model,
		models,
		fallbacks:
			model && fields.fallbacks
				? strings(entry?.[fields.fallbacks])
						.map((f) => f.trim())
						.filter(Boolean)
				: [],
	};
}

/** The projects with target's own job model and fallbacks set, or with
 * kind its own merge, discuss or unblock model, or both removed when model
 * is empty, so the project inherits again. model may list several
 * primaries (#2718). */
export function withJobModels(
	section: AgentProjectsSection | undefined,
	target: string,
	model: string | readonly string[],
	fallbacks: readonly string[],
	kind: JobModelKind = "",
): AgentProjectsSection {
	const fields = jobModelFields(kind);
	const list = fields.fallbacks
		? fallbacks.map((f) => f.trim()).filter(Boolean)
		: [];
	return (section ?? []).map((p) => {
		if (!sameTarget(p.target, target)) return p;
		const value = modelListValue(
			typeof model === "string" ? [model] : model,
			p[fields.model],
		);
		const rest: ProjectEntry = { ...p };
		delete rest[fields.model];
		if (fields.fallbacks) delete rest[fields.fallbacks];
		if (!value) return rest;
		rest[fields.model] = value;
		if (fields.fallbacks && list.length) rest[fields.fallbacks] = list;
		return rest;
	});
}

/** Where a project's job models come from, mirroring
 * config.ProjectModelSource: its own entry, the shared job model, or the
 * owning agent. */
export type JobModelsSource = "project" | "shared" | "agent";

export function jobModelsSource(
	agentName: string,
	cfg: JobModelsConfig | null | undefined,
	cliProviders: readonly string[] = [],
	target = "",
): JobModelsSource {
	const agent = (cfg?.agents ?? []).find((a) => a.name === agentName.trim());
	const own = projectJobModels(agent?.projects, target);
	if (
		target &&
		normalizeModelList(own.model, own.fallbacks, cliProviders).length
	)
		return "project";
	return jobModelOverride(cfg, cliProviders).length ? "shared" : "agent";
}

/**
 * The name of the agent that owns target, mirroring config.ProjectOwner: the
 * first agent whose projects list it. "" when no agent does, as for a runtime
 * watch.
 */
export function projectOwner(
	cfg: JobModelsConfig | null | undefined,
	target: string,
): string {
	const owner = (cfg?.agents ?? []).find((a) => isListed(a.projects, target));
	return owner?.name ?? "";
}

/** Every agent's projects and the settings they share. */
export const PROJECTS_SETTINGS_PATH = "/projects/settings";

/** The settings path where target's owning agent manages it. */
export function projectSettingsPath(
	cfg: JobModelsConfig | null | undefined,
	target: string,
): string {
	const owner = projectOwner(cfg, target);
	if (!owner) return PROJECTS_SETTINGS_PATH;
	return agentProjectsSettingsPath(owner, target);
}

/** The projects settings opened on an agent's projects, one of them selected. */
export function agentProjectsSettingsPath(agent: string, target = ""): string {
	const query = new URLSearchParams({ agent });
	if (target) query.set("project", target);
	return `${PROJECTS_SETTINGS_PATH}?${query}`;
}

/** The projects with target added, unless already listed. */
export function withProject(
	section: AgentProjectsSection | undefined,
	target: string,
): AgentProjectsSection {
	const t = target.trim();
	const out = section ?? [];
	if (!t || isListed(out, t)) return out;
	return [...out, { target: t }];
}

/** The projects with target removed. */
export function withoutProject(
	section: AgentProjectsSection | undefined,
	target: string,
): AgentProjectsSection {
	return (section ?? []).filter((p) => !sameTarget(p.target, target));
}

/** One model a project's jobs run on, in fallback order. */
export interface JobModel {
	/** The model spec (AGENT/MODEL:LEVEL), or aviary/<agent>. */
	spec: string;
	/** The agent model it comes from, such as claude/opus or cli/claude/opus. */
	model: string;
}

/**
 * The models a project owned by agentName runs its jobs on, mirroring
 * config.ProjectJobSpecs: target's own model and fallbacks when its entry
 * sets a model (#1905), else the job model override when projects.model is set,
 * of CLI provider models only, else the agent's model and fallbacks, after
 * models.defaults, each CLI provider model (claude/opus or cli/claude/opus)
 * as its spec. cliProviders names the CLI providers. A model that is not a CLI
 * runs the job on the agent itself. An empty name takes the CLI models of
 * models.defaults; an unknown agent has none.
 */
export function jobModels(
	agentName: string,
	cfg: JobModelsConfig | null | undefined,
	cliProviders: readonly string[] = [],
	target = "",
): JobModel[] {
	const name = agentName.trim();
	const agent = name
		? (cfg?.agents ?? []).find((a) => a.name === name)
		: { name: "" };
	if (!agent) return [];
	const own = target
		? projectJobModels("projects" in agent ? agent.projects : undefined, target)
		: { model: "", models: [], fallbacks: [] };
	const projectOverride = normalizeModelList(
		own.models,
		own.fallbacks,
		cliProviders,
	);
	const override = projectOverride.length
		? projectOverride
		: jobModelOverride(cfg, cliProviders);
	if (override.length) {
		const out: JobModel[] = [];
		for (const m of override) {
			const spec = m.startsWith("cli/") ? m.slice("cli/".length) : m;
			if (
				cliProviders.includes(spec.split("/")[0]) &&
				!out.some((j) => j.spec === spec)
			)
				out.push({ spec, model: m });
		}
		return out;
	}
	const defaults = cfg?.models?.defaults;
	const agentModels = "model" in agent ? modelNames(agent.model) : [];
	const primaries = agentModels.length
		? agentModels
		: modelNames(defaults?.model);
	const fallbacks = agent.fallbacks?.length
		? agent.fallbacks
		: (defaults?.fallbacks ?? []);
	const out: JobModel[] = [];
	for (const m of [...primaries, ...fallbacks]
		.map((v) => v.trim())
		.filter(Boolean)) {
		const spec = m.startsWith("cli/")
			? m.slice("cli/".length)
			: cliProviders.includes(m.split("/")[0])
				? m
				: agent.name
					? `aviary/${agent.name}`
					: "";
		if (spec && !out.some((j) => j.spec === spec)) out.push({ spec, model: m });
	}
	return out;
}

function parseDelivery(v: string | undefined): Delivery {
	const mode = (v ?? "").trim().toLowerCase();
	return mode === "poll" || mode === "webhook" ? mode : DEFAULT_DELIVERY;
}

function parseMode(v: unknown): ProjectMode | undefined {
	const mode = typeof v === "string" ? v.trim().toLowerCase() : "";
	return mode === "watch" || mode === "manual" ? mode : undefined;
}

/** The shared mode of a config, which projects without their own follow. */
export function globalProjectMode(
	cfg: JobModelsConfig | null | undefined,
): ProjectMode {
	return parseMode(cfg?.projects?.mode) ?? "watch";
}

/** Reads the shared projects settings from their section, filling in defaults. */
export function settingsFromSection(
	section: ProjectsSection | undefined,
): ProjectSettings {
	const s = section ?? {};
	const filter = strings(s.filter);
	return {
		concurrency:
			typeof s.concurrency === "number" && s.concurrency > 0
				? s.concurrency
				: DEFAULT_CONCURRENCY,
		readyState: (s.ready_state ?? "").trim(),
		delivery: parseDelivery(s.delivery),
		browserVision: s.browser_vision === true,
		browserVisible: s.browser_visible === true,
		interval: (s.interval ?? "").trim(),
		filter: filter.length ? filter : [...DEFAULT_FILTER],
		allIssues: s.all_issues === true,
		commenters: strings(s.allowed_commenters),
		mode: parseMode(s.mode) ?? "watch",
		merge: s.no_merge !== true,
		changelog: s.no_changelog !== true,
		approvalMode: s.approval_mode ?? (s.yolo === true ? "full" : ""),
		model: modelNames(s.model),
		modelBalance: modelBalance(s.model_balance),
		fallbacks: strings(s.fallbacks),
		unblockInterval: (s.unblock_interval ?? "").trim(),
		tempDirs: strings(s.temp_dirs),
		finishedTTL: (s.finished_ttl ?? "").trim(),
	};
}

/** Reads target's report settings from the agent's projects. */
export function reportsFromSection(
	section: AgentProjectsSection | undefined,
	target: string,
): ProjectReports {
	const entry = (section ?? []).find((p) => sameTarget(p.target, target));
	return reportsFromEntry(entry?.reports);
}

function reportsFromEntry(r: ProjectReportsEntry | undefined): ProjectReports {
	const agent = (r?.agent ?? "").trim();
	const targets = strings(r?.targets);
	const events = strings(r?.events).map((e) => e.toLowerCase());
	return {
		// Matches ProjectReportsConfig.Enabled: an agent and a target.
		enabled: !!agent && targets.length > 0,
		agent,
		targets,
		events: events.length ? events : REPORT_EVENTS.map((e) => e.key),
	};
}

// Target rows not filled in yet (a session row with no session) are left out
// of what's saved.
function filledTargets(targets: string[]): string[] {
	return clean(targets).filter((t) => {
		const { channel, id } = splitReportTarget(t);
		return channel.startsWith("channel:") || !!id;
	});
}

/** The `reports` entry to save, or undefined while reports are off. */
function reportsEntry(r: ProjectReports): ProjectReportsEntry | undefined {
	if (!r.enabled) return undefined;
	const events = clean(r.events);
	const all = REPORT_EVENTS.every((e) => events.includes(e.key));
	return {
		agent: r.agent.trim(),
		targets: filledTargets(r.targets),
		...(all ? {} : { events }),
	};
}

/**
 * Why the reports can't be saved, or "" when they can. Mirrors
 * config.ValidateProjectReports: the agent must be configured and at least one
 * target is needed. Events come from fixed checkboxes, so at least one must be
 * picked; none would be saved as no filter, which reports every event.
 */
export function reportsError(r: ProjectReports, agents: string[]): string {
	if (!r.enabled) return "";
	const agent = r.agent.trim();
	if (!agent) return "Choose the Aviary agent that sends reports.";
	if (!agents.includes(agent))
		return `Reports agent "${agent}" is not configured.`;
	const targets = filledTargets(r.targets);
	if (!targets.length) return "Reports need at least one target.";
	if (targets.some((t) => !splitReportTarget(t).channel))
		return "Choose a channel for each target.";
	const events = clean(r.events);
	const unknown = events.find((e) => !REPORT_EVENTS.some((k) => k.key === e));
	if (unknown) return `Unknown report event "${unknown}".`;
	if (!events.length) return "Choose at least one event to report.";
	return "";
}

/**
 * A report target split into its choice and the session it names: a channel
 * by name ("channel:<name>", complete as is) or `session` with a session.
 * Anything else is unrecognized and kept as id with no channel.
 */
export function splitReportTarget(target: string): {
	channel: string;
	id: string;
} {
	const raw = target.trim();
	if (raw.startsWith("session:"))
		return { channel: "session", id: raw.slice("session:".length) };
	if (raw.startsWith("channel:")) return { channel: raw, id: "" };
	return { channel: "", id: raw };
}

/** Joins a target choice and session back into a report target. */
export function joinReportTarget(channel: string, id: string): string {
	const c = channel.trim();
	const v = id.trim();
	if (c.startsWith("channel:")) return c;
	if (c === "session") return v ? `session:${v}` : "";
	return v;
}

function sameList(a: string[], b: string[]): boolean {
	return a.length === b.length && a.every((v, i) => v === b[i]);
}

function clean(list: string[]): string[] {
	return list.map((v) => v.trim()).filter(Boolean);
}

/**
 * Writes the settings back into the section, keeping only values that differ
 * from their defaults.
 */
export function withSettings(
	section: ProjectsSection | undefined,
	s: ProjectSettings,
): ProjectsSection {
	const out: ProjectsSection = { ...(section ?? {}) };
	const set = (key: string, value: unknown, isDefault: boolean) => {
		if (isDefault) delete out[key];
		else out[key] = value;
	};
	set(
		"concurrency",
		Math.floor(s.concurrency),
		!(s.concurrency > 0) || s.concurrency === DEFAULT_CONCURRENCY,
	);
	set("ready_state", s.readyState.trim(), !s.readyState.trim());
	set("delivery", s.delivery, s.delivery === DEFAULT_DELIVERY);
	// The browser-only switches mean nothing for the API-backed modes.
	const browser = s.delivery === "browser";
	set("browser_vision", true, !browser || !s.browserVision);
	set("browser_visible", true, !browser || !s.browserVisible);
	const interval = s.interval.trim();
	set(
		"interval",
		interval,
		!interval || interval === defaultInterval(s.delivery),
	);
	const filter = clean(s.filter);
	set("filter", filter, !filter.length || sameList(filter, DEFAULT_FILTER));
	set("all_issues", true, !s.allIssues);
	const commenters = clean(s.commenters);
	set("allowed_commenters", commenters, !commenters.length);
	set("mode", s.mode, s.mode !== "manual");
	set("no_merge", true, s.merge);
	set("no_changelog", true, s.changelog);
	set("approval_mode", s.approvalMode, !s.approvalMode);
	set("yolo", true, true);
	// Fallbacks apply only with a model, as projects.fallbacks does.
	const model = modelListValue(clean(s.model), section?.model);
	const fallbacks = clean(s.fallbacks);
	set("model", model, !model);
	set(
		"model_balance",
		s.modelBalance,
		modelBalance(s.modelBalance) === "round_robin",
	);
	set("fallbacks", fallbacks, !model || !fallbacks.length);
	set("unblock_interval", s.unblockInterval.trim(), !s.unblockInterval.trim());
	const dirs = clean(s.tempDirs);
	set("temp_dirs", dirs, !dirs.length);
	const ttl = s.finishedTTL.trim();
	set("finished_ttl", ttl, !ttl);
	return out;
}

/** Writes target's report settings into its entry in the agent's projects. */
export function withReports(
	section: AgentProjectsSection | undefined,
	target: string,
	r: ProjectReports,
): AgentProjectsSection {
	const reports = reportsEntry(r);
	return (section ?? []).map((p) => {
		if (!sameTarget(p.target, target)) return p;
		// Keep the entry's other fields; only reports change here.
		const { reports: _, ...rest } = p;
		return reports ? { ...rest, reports } : rest;
	});
}

/** Target's effective mode: its own override, else the shared defaultMode. */
export function projectMode(
	section: AgentProjectsSection | undefined,
	target: string,
	defaultMode: ProjectMode,
): ProjectMode {
	const entry = (section ?? []).find((p) => sameTarget(p.target, target));
	return parseMode(entry?.mode) ?? defaultMode;
}

/** The projects with target's mode override set, or removed for "inherit". */
export function withMode(
	section: AgentProjectsSection | undefined,
	target: string,
	mode: ProjectModeChoice,
): AgentProjectsSection {
	return (section ?? []).map((p) => {
		if (!sameTarget(p.target, target)) return p;
		const { mode: _, ...rest } = p;
		return mode === "inherit" ? rest : { ...rest, mode };
	});
}

/** target's own finished_ttl override, or "" when it inherits the shared one. */
export function projectFinishedTTL(
	section: AgentProjectsSection | undefined,
	target: string,
): string {
	const entry = (section ?? []).find((p) => sameTarget(p.target, target));
	const ttl =
		typeof entry?.finished_ttl === "string" ? entry.finished_ttl.trim() : "";
	return ttl.toLowerCase() === "inherit" ? "" : ttl;
}

/** The projects with target's finished_ttl override set, or removed when empty. */
export function withFinishedTTL(
	section: AgentProjectsSection | undefined,
	target: string,
	ttl: string,
): AgentProjectsSection {
	const value = ttl.trim();
	return (section ?? []).map((p) => {
		if (!sameTarget(p.target, target)) return p;
		const { finished_ttl: _, ...rest } = p;
		return !value || value.toLowerCase() === "inherit"
			? rest
			: { ...rest, finished_ttl: value };
	});
}

/** The shared finished_ttl, or DEFAULT_FINISHED_TTL when unset. */
export function globalFinishedTTL(
	cfg: JobModelsConfig | null | undefined,
): string {
	const ttl = cfg?.projects?.finished_ttl;
	return (typeof ttl === "string" && ttl.trim()) || DEFAULT_FINISHED_TTL;
}

/** target's own concurrency limit, or undefined when it uses only the shared one. */
export function projectConcurrency(
	section: AgentProjectsSection | undefined,
	target: string,
): number | undefined {
	const entry = (section ?? []).find((p) => sameTarget(p.target, target));
	const n = entry?.concurrency;
	return typeof n === "number" && Number.isInteger(n) && n > 0 ? n : undefined;
}

/**
 * Parses a per-project concurrency field: null for empty (use the shared
 * limit), the limit for a positive whole number at least the project's own
 * reserved slots (reserve), or an error message.
 */
export function parseProjectConcurrency(
	raw: string,
	reserve?: number,
): { value: number | null } | { error: string } {
	const text = raw.trim();
	if (!text) return { value: null };
	if (!/^\d+$/.test(text) || Number(text) < 1) {
		return { error: "Max running jobs must be a whole number of at least 1." };
	}
	const n = Number(text);
	if (reserve !== undefined && n < reserve) {
		return {
			error: `Max running jobs must be at least this project's Reserved slots (${reserve}).`,
		};
	}
	return { value: n };
}

/** The projects with target's concurrency limit set, or removed for null. */
export function withConcurrency(
	section: AgentProjectsSection | undefined,
	target: string,
	limit: number | null,
): AgentProjectsSection {
	return (section ?? []).map((p) => {
		if (!sameTarget(p.target, target)) return p;
		const { concurrency: _, ...rest } = p;
		return limit === null ? rest : { ...rest, concurrency: limit };
	});
}

/** target's reserved slots, or undefined when it reserves none (#2698). */
export function projectReserve(
	section: AgentProjectsSection | undefined,
	target: string,
): number | undefined {
	const entry = (section ?? []).find((p) => sameTarget(p.target, target));
	const n = entry?.reserve;
	return typeof n === "number" && Number.isInteger(n) && n > 0 ? n : undefined;
}

/**
 * Parses a per-project reserved-slots field: null for empty (reserve none),
 * the count for a whole number of at least 1 that fits under the project's
 * own limit and, with every other project's reserve (others), under the
 * shared limit, or an error message.
 */
export function parseProjectReserve(
	raw: string,
	limits: { own?: number; global: number; others: number },
): { value: number | null } | { error: string } {
	const text = raw.trim();
	if (!text) return { value: null };
	if (!/^\d+$/.test(text) || Number(text) < 1) {
		return { error: "Reserved slots must be a whole number of at least 1." };
	}
	const n = Number(text);
	if (limits.own !== undefined && n > limits.own) {
		return {
			error: `Reserved slots can be at most this project's Max running jobs (${limits.own}).`,
		};
	}
	if (limits.others + n > limits.global) {
		return {
			error: `Projects would reserve ${limits.others + n} slots in total, above the shared Concurrency of ${limits.global}.`,
		};
	}
	return { value: n };
}

/** The projects with target's reserved slots set, or removed for null. */
export function withReserve(
	section: AgentProjectsSection | undefined,
	target: string,
	reserve: number | null,
): AgentProjectsSection {
	return (section ?? []).map((p) => {
		if (!sameTarget(p.target, target)) return p;
		const { reserve: _, ...rest } = p;
		return reserve === null ? rest : { ...rest, reserve };
	});
}

/** How many slots every agent's projects other than target reserve. */
export function reservedByOthers(
	cfg: JobModelsConfig | null | undefined,
	target: string,
): number {
	return sumReserves(cfg, target);
}

/** How many slots every agent's projects reserve together (#3579). */
export function totalReserved(cfg: JobModelsConfig | null | undefined): number {
	return sumReserves(cfg);
}

/**
 * Parses the shared projects.concurrency field: null for empty (the default
 * limit), the limit for a whole number of at least 1 that every project's
 * reserved slots (reserved) still fit under, or an error message (#3579).
 */
export function parseGlobalConcurrency(
	raw: string,
	reserved: number,
): { value: number | null } | { error: string } {
	const text = raw.trim();
	if (text && (!/^\d+$/.test(text) || Number(text) < 1)) {
		return { error: "Jobs at once must be a whole number of at least 1." };
	}
	const n = text ? Number(text) : DEFAULT_CONCURRENCY;
	if (reserved > n) {
		return {
			error: `Jobs at once can't be ${n}: projects reserve ${reserved} slots in total. Lower their Reserved slots first.`,
		};
	}
	return { value: text ? n : null };
}

function sumReserves(
	cfg: JobModelsConfig | null | undefined,
	skip?: string,
): number {
	let total = 0;
	for (const agent of cfg?.agents ?? []) {
		for (const p of agent.projects ?? []) {
			if (skip !== undefined && sameTarget(p.target, skip)) continue;
			const n = p.reserve;
			if (typeof n === "number" && Number.isInteger(n) && n > 0) total += n;
		}
	}
	return total;
}

/** The shared projects.concurrency, or DEFAULT_CONCURRENCY when unset. */
export function globalConcurrency(
	cfg: JobModelsConfig | null | undefined,
): number {
	const n = cfg?.projects?.concurrency;
	return typeof n === "number" && n > 0 ? Math.floor(n) : DEFAULT_CONCURRENCY;
}

/** Which settings still hold their defaults, for the grey "default" tags. */
export function defaultFields(s: ProjectSettings): Set<keyof ProjectSettings> {
	const d = settingsFromSection({});
	const out = new Set<keyof ProjectSettings>();
	for (const key of Object.keys(d) as (keyof ProjectSettings)[]) {
		if (JSON.stringify(s[key]) === JSON.stringify(d[key])) out.add(key);
	}
	return out;
}

/** Splits a comma- or whitespace-separated list typed into one field. */
export function parseList(text: string): string[] {
	return text
		.split(/[\s,]+/)
		.map((v) => v.trim().replace(/^@/, ""))
		.filter(Boolean);
}

function yamlScalar(v: unknown): string {
	if (typeof v !== "string") return String(v);
	if (
		v === "" ||
		/^\s|\s$|[:#{}[\],&*!|>'"%@`]|^(true|false|null|yes|no|~|[-+]?\d)/i.test(v)
	)
		return JSON.stringify(v);
	return v;
}

function yamlValue(indent: string, key: string, value: unknown): string[] {
	if (Array.isArray(value)) {
		if (value.every((v) => typeof v !== "object" || v === null))
			return [`${indent}${key}: [${value.map(yamlScalar).join(", ")}]`];
		const lines = [`${indent}${key}:`];
		for (const item of value) {
			const entries = Object.entries(item as Record<string, unknown>);
			entries.forEach(([k, v], i) => {
				const lead = i === 0 ? `${indent}  - ` : `${indent}    `;
				lines.push(...yamlValue(lead, k, v));
			});
		}
		return lines;
	}
	if (value && typeof value === "object") {
		const lines = [`${indent}${key}:`];
		const child = `${" ".repeat(indent.length)}  `;
		for (const [k, v] of Object.entries(value))
			lines.push(...yamlValue(child, k, v));
		return lines;
	}
	return [`${indent}${key}: ${yamlScalar(value)}`];
}

/**
 * Renders an agent's `projects:` list as it will be written under the
 * agent, or "" when empty.
 */
export function agentProjectsYAML(
	agent: string,
	section: AgentProjectsSection,
): string {
	if (!section.length) return "";
	return [
		"agents:",
		`  - name: ${yamlScalar(agent)}`,
		...yamlValue("    ", "projects", section),
	].join("\n");
}

/**
 * Renders the shared `projects:` settings as they will be written at the top
 * level, or "" when every setting is a default.
 */
export function projectsYAML(section: ProjectsSection): string {
	const entries = Object.entries(section).filter(([, v]) => v !== undefined);
	if (!entries.length) return "";
	return [
		"projects:",
		...entries.flatMap(([k, v]) => yamlValue("  ", k, v)),
	].join("\n");
}

// ── Add-project checks (project_check) ────────────────────────────────────

/** info is a neutral note, such as skills missing on CLIs the project never uses. */
export type CheckStatus = "ok" | "warn" | "fail" | "info";

export interface ProjectCheckItem {
	name: string;
	status: CheckStatus;
	message: string;
}

export interface ProjectCheckResult {
	target: string;
	kind: string;
	fork: boolean;
	ok: boolean;
	checks: ProjectCheckItem[];
}

const CHECK_LABELS: Record<string, string> = {
	github: "GitHub",
	clis: "CLI providers",
	skills: "Skills",
	skills_unused: "Skills",
	fork: "Fork",
};

export function checkLabel(name: string): string {
	return CHECK_LABELS[name] ?? name;
}

type Raw = Record<string, unknown>;

function obj(v: unknown): Raw {
	return v && typeof v === "object" && !Array.isArray(v) ? (v as Raw) : {};
}

function str(v: unknown): string {
	return typeof v === "string" ? v : typeof v === "number" ? String(v) : "";
}

export function normalizeCheck(raw: unknown): ProjectCheckResult {
	const r = obj(raw);
	const checks = (Array.isArray(r.checks) ? r.checks : []).map((c) => {
		const o = obj(c);
		const status = str(o.status);
		return {
			name: str(o.name),
			status: (status === "ok" || status === "warn" || status === "info"
				? status
				: "fail") as CheckStatus,
			message: str(o.message),
		};
	});
	return {
		target: str(r.target),
		kind: str(r.kind),
		fork: r.fork === true,
		ok: r.ok === true && !checks.some((c) => c.status === "fail"),
		checks,
	};
}

// ── Clones (project_clone_list / project_clone_clear) ─────────────────────

export interface ProjectClone {
	path: string;
	repo: string;
	issue: number;
	pr: number;
	/** A live job of this instance holds it, so clearing keeps it. */
	inUse: boolean;
	/** Nothing holds it, but clearing leaves it alone (e.g. outside the temp directories). */
	kept: boolean;
	/** Why it is in use, kept, or unused. */
	reason: string;
	/** Bytes on disk, or null when it could not be measured in time. */
	size: number | null;
}

function normalizeClone(c: unknown): ProjectClone {
	const o = obj(c);
	return {
		path: str(o.path),
		repo: str(o.repository ?? o.repo),
		issue: Number(o.issue) || 0,
		pr: Number(o.pullRequest ?? o.pr) || 0,
		inUse: o.inUse === true || o.in_use === true,
		kept: o.kept === true,
		reason: str(o.reason),
		size: typeof o.size === "number" && o.size >= 0 ? o.size : null,
	};
}

/** The state a clone row shows beside its reason. */
export function cloneState(c: ProjectClone): "in use" | "kept" | "unused" {
	if (c.inUse) return "in use";
	return c.kept ? "kept" : "unused";
}

export function normalizeClones(raw: unknown): {
	roots: string[];
	clones: ProjectClone[];
	totalSize: number;
	unmeasured: number;
} {
	const r = obj(raw);
	return {
		roots: strings(r.roots),
		clones: (Array.isArray(r.clones) ? r.clones : [])
			.map(normalizeClone)
			.filter((c) => c.path),
		totalSize: Number(r.totalSize) || 0,
		unmeasured: Number(r.unmeasured) || 0,
	};
}

export interface ClearResult {
	removed: number;
	kept: number;
	reclaimed: number;
	errors: string[];
}

export function normalizeClear(raw: unknown): ClearResult {
	const r = obj(raw);
	return {
		removed: Array.isArray(r.removed) ? r.removed.length : 0,
		kept: Number(r.kept) || 0,
		reclaimed: Number(r.reclaimed) || 0,
		errors: strings(r.errors),
	};
}

export function formatBytes(n: number): string {
	if (n < 1024) return `${n} B`;
	const units = ["KB", "MB", "GB", "TB"];
	let v = n / 1024;
	let i = 0;
	while (v >= 1024 && i < units.length - 1) {
		v /= 1024;
		i++;
	}
	return `${v >= 10 ? Math.round(v) : v.toFixed(1)} ${units[i]}`;
}

/** The model the watchdog's unblock call runs on for a project without its
 * own unblock_model (#1909): the shared unblock agent, with the shared
 * unblock model in place of its model, either falling back to the coding
 * agent's; "" when neither is set, meaning the coding agent. */
export function sharedUnblockModel(
	cfg: JobModelsConfig | null | undefined,
): string {
	const agent = (cfg?.projects?.unblock_agent ?? "").trim();
	const model = modelListLabel(cfg?.projects?.unblock_model ?? "");
	if (!agent) return model ? `the coding agent with ${model}` : "";
	if (!model) return agent;
	return modelNames(cfg?.projects?.unblock_model)
		.map((m) => `${agent.split("/")[0]}/${m}`)
		.join(", ");
}
