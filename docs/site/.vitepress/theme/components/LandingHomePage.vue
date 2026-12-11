<script setup lang="ts">
import { siDiscord, siSignal } from "simple-icons";
import { useData, withBase } from "vitepress";
import { computed, onBeforeUnmount, onMounted, ref } from "vue";
import { data as skills } from "../../../skills/skills.data.mts";
import LandingInstallBlock from "./LandingInstallBlock.vue";
import SkillCard from "./skills/SkillCard.vue";
import WatchTuiMock from "./WatchTuiMock.vue";

interface ShowcaseItem {
	title: string;
	description: string;
	bullets: string[];
	lightSrc?: string;
	darkSrc?: string;
	alt?: string;
	// terminal shows the aviary watch TUI mock in place of a screenshot.
	terminal?: boolean;
	// href links the entry to its guide page, under linkText or "Read the
	// {title} guide".
	href?: string;
	linkText?: string;
}

const showcaseItems: ShowcaseItem[] = [
	{
		title: "Workflows",
		description:
			"If a message looks like this, do that. When a message in any chat matches, a workflow runs and decides whether to reply, stay quiet, or send it somewhere else.",
		bullets: [
			"Matches messages in any channel conversation.",
			"Every run is kept, with who and what set it off.",
			"Reply, stay quiet, or route it elsewhere.",
		],
		lightSrc: "/screenshots/workflow-strip-light.png",
		darkSrc: "/screenshots/workflow-strip-dark.png",
		alt: "Workflow cards above a channel's conversation, with messages handled by workflows",
		href: "/guide/workflows",
	},
	{
		title: "Plan the morning",
		description:
			"Keep recurring planning threads as chat sessions with tool calls and context inline.",
		bullets: [
			"Each recurring thread is its own session in the sidebar.",
			"Tool calls stay attached to the answer.",
			"Good for daily briefs and handoffs.",
		],
		lightSrc: "/screenshots/chat-workspace-light.png",
		darkSrc: "/screenshots/chat-workspace-dark.png",
		alt: "Shared chat workspace with tool calls",
	},
	{
		title: "Configure everything",
		description:
			"Set up a channel's sender rules, mention routing, and model overrides from its settings page.",
		bullets: [
			"Per-channel model overrides.",
			"Sender allowlists and mention-only routing.",
			"Per-channel disabled tools.",
		],
		lightSrc: "/screenshots/configure-everything-light.png",
		darkSrc: "/screenshots/configure-everything-dark.png",
		alt: "A Slack channel's settings with sender rules and model overrides",
	},
	{
		title: "Usage analytics",
		description:
			"Watch live spend, provider mix, and session activity as jobs run.",
		bullets: [
			"Provider-level token breakdowns.",
			"Session activity timelines.",
			"Live cost visibility while jobs are running.",
		],
		lightSrc: "/screenshots/usage-analytics-light.png",
		darkSrc: "/screenshots/usage-analytics-dark.png",
		alt: "Usage analytics",
	},
	{
		title: "Security minded",
		description:
			"Review low-privilege defaults, allowlists, and scoped paths at a glance.",
		bullets: [
			"Filesystem access is explicitly scoped.",
			"Tool access is opt-in, not accidental.",
			"Exec allowlists keep shell usage narrow.",
		],
		lightSrc: "/screenshots/security-minded-light.png",
		darkSrc: "/screenshots/security-minded-dark.png",
		alt: "Permissions and allowlists",
	},
	{
		title: "Jobs and compile attempts",
		description:
			"See an agent's scheduled runs, retries, and compile attempts on its Scheduled Tasks page.",
		bullets: [
			"Run counts, success rate, and upcoming runs at a glance.",
			"Compile status visible per task.",
			"Failure details without leaving the browser.",
		],
		lightSrc: "/screenshots/system-jobs-light.png",
		darkSrc: "/screenshots/system-jobs-dark.png",
		alt: "Jobs and compile attempts",
	},
];

const projectsItems: ShowcaseItem[] = [
	{
		title: "The Code Loop board",
		description:
			"One board for every project an agent watches: what is starting, running, paused on a blocker, done, or failed.",
		bullets: [
			"Issues matching your filter, such as assignee:@me, are picked up, critical and high labels first.",
			"Each job is claimed with a comment on its issue, so two instances never work the same issue.",
			"Retry, stop, or summarize a job from its card, or open its run view.",
		],
		lightSrc: "/screenshots/projects-board-light.png",
		darkSrc: "/screenshots/projects-board-dark.png",
		alt: "Code Loop board for two projects with starting, running, paused, done, and failed jobs",
	},
	{
		title: "A job's run view",
		description:
			"Follow one issue from claim to merge: plan, tool calls, diffs, test runs, and CI repairs as they happen.",
		bullets: [
			"Live transcript from the provider doing the work.",
			"Steer the job with a comment; it reaches the running agent.",
			"Token usage and cost per job.",
		],
		lightSrc: "/screenshots/projects-run-light.png",
		darkSrc: "/screenshots/projects-run-dark.png",
		alt: "A Code Loop job's run view with plan, file changes, and test output",
	},
	{
		title: "aviary watch",
		description:
			"The whole Code Loop in your terminal, no setup: a board and prompt chat beside the web UI.",
		bullets: [
			"Run aviary watch USER/REPO anywhere: a portable, no-configuration, minimal Code Loop instance.",
			"It serves the Code Loop web UI and adds a terminal board with prompt chat, so you can follow and steer jobs from either.",
			"Uses your existing gh login and CLI providers; nothing to install beyond the aviary binary.",
		],
		terminal: true,
		href: "/guide/watch",
		linkText: "Read the aviary watch docs",
	},
];

const projectsSteps = [
	{ title: "Watch", description: "Repositories, Project boards, Discussions." },
	{
		title: "Claim",
		description:
			"It claims an issue before starting, so two agents don't grab the same one.",
	},
	{ title: "Draft PR", description: "Clone, branch, and open a draft." },
	{ title: "Implement", description: "On your configured CLI providers." },
	{ title: "Repair CI", description: "Read failing logs, push fixes." },
	{ title: "Merge", description: "Squash, close the issue, file follow-ups." },
];

const voiceWave = [
	30, 55, 80, 45, 95, 60, 35, 70, 90, 50, 25, 65, 85, 40, 75, 55, 30, 60, 45,
	20,
].map((size, id) => ({ id, size }));

const docsLinks = [
	{
		number: "01",
		title: "Getting started",
		description:
			"Install Aviary, start the server, log into the dashboard, and launch your first agent.",
		href: "/guide/getting-started",
	},
	{
		number: "02",
		title: "Configuration",
		description:
			"Everything in aviary.yaml - models, permissions, agents, and channels.",
		href: "/guide/configuration",
	},
	{
		number: "03",
		title: "Code Loop",
		description:
			"Watch repositories and let agents carry issues all the way from draft PR to merge.",
		href: "/guide/projects",
	},
	{
		number: "04",
		title: "Channels",
		description:
			"Connect Slack, Discord, or Signal and set sender rules, mentions, and delivery targets.",
		href: "/guide/channels",
	},
	{
		number: "05",
		title: "Workflows",
		description:
			"Run a workflow when a matching message arrives, and reply, stay silent, or route it elsewhere.",
		href: "/guide/workflows",
	},
	{
		number: "06",
		title: "Security and permissions",
		description:
			"Decide what agents can touch, and pick sensible host isolation for safer deployments.",
		href: "/guide/security-permissions",
	},
	{
		number: "07",
		title: "Scheduled tasks",
		description:
			"Timers, file triggers, and how Aviary compiles tasks into free scripts.",
		href: "/guide/scheduled-tasks",
	},
	{
		number: "08",
		title: "Day-to-day ops",
		description:
			"Manage chats, check jobs, read logs, and handle the everyday while Aviary is running.",
		href: "/guide/operations",
	},
	{
		number: "09",
		title: "MCP tool reference",
		description:
			"Exact tool names, inputs, and behavior for building automations.",
		href: "/reference/mcp/",
	},
	{
		number: "10",
		title: "CLI reference",
		description: "Every command and flag the dashboard exposes, at the prompt.",
		href: "/reference/cli",
	},
];

const configSnippet = [
	"server:",
	"  port: 16677",
	"  external_access: false",
	"",
	"models:",
	"  defaults:",
	"    model: anthropic/claude-sonnet-4-6",
	"",
	"agents:",
	"  - name: assistant",
	"    model: anthropic/claude-sonnet-4-6",
	"    memory: private",
	"    memory_tokens: 2048",
	"    working_dir: ~/workspace",
	"    permissions:",
	"      preset: standard",
].join("\n");

const showcaseIndex = ref(0);
const { isDark } = useData();

const promptTokensPerRun = 5000;
const compiledTokensPerRun = 100;
const tokenSavingsPerRun = promptTokensPerRun - compiledTokensPerRun;

const activeShowcase = computed(
	() => showcaseItems[showcaseIndex.value] ?? showcaseItems[0],
);
const projectsIndex = ref(0);
const activeProjectsItem = computed(
	() => projectsItems[projectsIndex.value] ?? projectsItems[0],
);
const wholeNumberFormatter = new Intl.NumberFormat("en-US");

function formatWholeNumber(value: number) {
	return wholeNumberFormatter.format(value);
}

function resolveShowcaseSrc(item: ShowcaseItem) {
	return withBase((isDark.value ? item.darkSrc : item.lightSrc) ?? "");
}

// onTabKey moves a tablist's selection with the arrow, Home and End keys,
// focusing the newly selected tab.
function onTabKey(
	event: KeyboardEvent,
	count: number,
	index: number,
	select: (next: number) => void,
) {
	let next: number;
	switch (event.key) {
		case "ArrowDown":
		case "ArrowRight":
			next = (index + 1) % count;
			break;
		case "ArrowUp":
		case "ArrowLeft":
			next = (index - 1 + count) % count;
			break;
		case "Home":
			next = 0;
			break;
		case "End":
			next = count - 1;
			break;
		default:
			return;
	}
	event.preventDefault();
	select(next);
	const tabs = (
		event.currentTarget as HTMLElement
	).parentElement?.querySelectorAll<HTMLElement>("[role=tab]");
	tabs?.[next]?.focus();
}

onMounted(() => {
	if (typeof document !== "undefined") {
		document.body.classList.add("landing-home-active");
	}
});

onBeforeUnmount(() => {
	if (typeof document !== "undefined") {
		document.body.classList.remove("landing-home-active");
	}
});
</script>

<template>
	<div class="landing-home">
		<section class="landing-hero">
			<div class="landing-wrap landing-hero-inner">
				<div class="landing-hero-copy">
					<div class="landing-hero-eyebrow reveal">
						<span>Open Source</span>
						<span class="sep" aria-hidden="true">&#183;</span>
						<span>MIT Licensed</span>
					</div>

					<h1 class="landing-hero-title reveal">
						<span class="brand">Aviary</span><br />
						<span class="subtitle">the AI agent <span class="accent">nest.</span></span>
					</h1>
					<p class="landing-hero-lede reveal">
						Aviary is where your AI agents live. Hook them up to Slack, Signal, or Discord. Talk by text or voice, give
						them recurring jobs, turn a chat into a workflow, and let them get on with it. You can run the whole thing
						from your terminal or a browser tab.
					</p>

					<div class="reveal">
						<LandingInstallBlock id="install" />
					</div>

					<div class="landing-hero-cta reveal">
						<a class="landing-btn landing-btn-ghost" :href="withBase('/guide/')">
							Read the guide
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
								stroke-linecap="round" aria-hidden="true">
								<path d="M5 12h14M13 5l7 7-7 7" />
							</svg>
						</a>
						<a class="landing-btn landing-btn-primary" href="https://github.com/lsegal/aviary" target="_blank"
							rel="noreferrer">
							<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"
								style="flex-shrink:0">
								<path
									d="M12 .5C5.648.5.5 5.648.5 12c0 5.085 3.292 9.387 7.86 10.91.575.107.786-.25.786-.554 0-.274-.01-1.177-.016-2.13-3.197.695-3.872-1.377-3.872-1.377-.522-1.327-1.274-1.68-1.274-1.68-1.043-.713.08-.698.08-.698 1.152.08 1.757 1.18 1.757 1.18 1.024 1.752 2.686 1.245 3.342.951.103-.74.4-1.246.727-1.532-2.553-.29-5.237-1.277-5.237-5.686 0-1.256.448-2.283 1.182-3.09-.119-.289-.512-1.456.112-3.034 0 0 .963-.308 3.157 1.18a10.98 10.98 0 012.874-.387c.975.005 1.957.132 2.874.387 2.193-1.488 3.155-1.18 3.155-1.18.624 1.578.232 2.745.113 3.034.737.807 1.181 1.834 1.181 3.09 0 4.42-2.69 5.392-5.253 5.676.412.355.78 1.056.78 2.13 0 1.538-.014 2.776-.014 3.155 0 .307.208.667.793.554C20.21 21.384 23.5 17.083 23.5 12c0-6.352-5.148-11.5-11.5-11.5z" />
							</svg>
							lsegal/aviary
						</a>
					</div>

					<div class="landing-hero-meta reveal">
						<span class="item">
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
								stroke-linecap="round" aria-hidden="true">
								<path d="M20 7L9 18l-5-5" />
							</svg>
							Single binary
						</span>
						<span class="item">
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
								stroke-linecap="round" aria-hidden="true">
								<path d="M20 7L9 18l-5-5" />
							</svg>
							Optional Docker support
						</span>
						<span class="item">
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
								stroke-linecap="round" aria-hidden="true">
								<path d="M20 7L9 18l-5-5" />
							</svg>
							Bring your own models
						</span>
					</div>
				</div>

				<div class="landing-flock-stage reveal" aria-hidden="true">
					<svg width="0" height="0" class="landing-defs">
						<defs>
							<symbol id="landing-bird" viewBox="0 0 120 80" overflow="visible">
								<path fill="var(--brand)"
									d="M18 44 C 32 36, 54 34, 78 38 C 92 40, 102 44, 110 48 C 100 52, 88 52, 74 50 C 70 54, 64 56, 58 56 C 48 56, 38 52, 30 48 C 24 46, 20 45, 18 44 Z" />
								<path fill="var(--brand-3)" d="M18 44 L 2 38 L 8 46 L 2 54 Z" />
								<g class="wings">
									<path fill="var(--brand-2)"
										d="M38 40 C 46 14, 62 8, 78 10 C 72 22, 62 32, 52 38 C 46 40, 42 41, 38 40 Z" />
									<path fill="var(--brand)"
										d="M52 38 C 60 22, 74 18, 88 20 C 82 30, 74 36, 66 40 C 60 40, 56 40, 52 38 Z" opacity="0.88" />
								</g>
								<circle fill="var(--brand)" cx="98" cy="46" r="6" />
								<path fill="var(--brand-3)" d="M104 46 L 116 44 L 104 50 Z" />
								<circle fill="#fff" cx="100" cy="45" r="1.2" />
							</symbol>
						</defs>
					</svg>
					<div class="sun"></div>
					<div class="bird bird-1"><svg>
							<use href="#landing-bird" />
						</svg></div>
					<div class="bird bird-2"><svg>
							<use href="#landing-bird" />
						</svg></div>
					<div class="bird bird-3"><svg>
							<use href="#landing-bird" />
						</svg></div>
					<div class="horizon"></div>

					<div class="agent-pod pod-1">
						<div class="avatar">A</div>
						<div>
							<div class="name">assistant</div>
							<div class="sub">slack &#183; #eng</div>
						</div>
						<div class="bip"></div>
					</div>
					<div class="agent-pod pod-2">
						<div class="avatar accent-blue">R</div>
						<div>
							<div class="name">researcher</div>
							<div class="sub">signal &#183; daily 8a</div>
						</div>
						<div class="bip"></div>
					</div>
					<div class="agent-pod pod-3">
						<div class="avatar accent-indigo">O</div>
						<div>
							<div class="name">ops-bot</div>
							<div class="sub">discord &#183; on-file</div>
						</div>
						<div class="bip"></div>
					</div>
				</div>
			</div>

		</section>

		<section class="landing-band" id="compare">
			<div class="landing-wrap">
				<div class="landing-eyebrow reveal">Built to run lean</div>
				<h2 class="landing-section-title reveal">
					Small footprint.<br />
					<em>Doesn't keep charging you for the same job.</em>
				</h2>
				<p class="landing-section-sub reveal">
					Aviary runs as one service and shares browser state between agents.
					When a scheduled task does the same thing every time, Aviary can
					compile it into a script, so you're not paying a model to rediscover
					the same steps every morning.
				</p>

				<div class="landing-stats-grid">
					<div class="landing-stat-card reveal">
						<div class="landing-stat-head">
							<h4>Memory footprint</h4>
						</div>
						<div class="bar-row">
							<div class="bar-label">Aviary</div>
							<div class="bar-track">
								<div class="bar-fill us" style="--target: 0.125"></div>
							</div>
							<div class="bar-value pop">128 MB</div>
						</div>
						<div class="bar-row">
							<div class="bar-label them">OpenClaw</div>
							<div class="bar-track">
								<div class="bar-fill them" style="--target: 1"></div>
							</div>
							<div class="bar-value">1 GB</div>
						</div>
						<div class="stat-figure">
							<div class="stat-figure-label">
								That's the recommended footprint with Slack, Signal, and Discord running. It uses less if you don't
								connect any channels.
							</div>
						</div>
					</div>

					<div class="landing-stat-card reveal">
						<div class="landing-stat-head">
							<h4>Token usage optimization</h4>
						</div>
						<div class="bar-row">
							<div class="bar-label them">Prompt task</div>
							<div class="bar-track">
								<div class="bar-fill them" style="--target: 1"></div>
							</div>
							<div class="bar-value">~5,000/run</div>
						</div>
						<div class="bar-row">
							<div class="bar-label">Compiled script</div>
							<div class="bar-track">
								<div class="bar-fill us" style="--target: 0.02"></div>
							</div>
							<div class="bar-value pop">~100/run</div>
						</div>
						<div class="stat-figure">
							<div class="stat-figure-label">
								Measured from real Aviary usage. Simple tasks like URL checks and API polls average ~5,000 tokens a
								run, and research tasks use more. A compiled script averages ~100, which covers the few steps that still
								need a model.
							</div>
						</div>
					</div>
				</div>
			</div>
		</section>

		<section class="landing-band" id="projects">
			<div class="landing-wrap">
				<div class="landing-eyebrow reveal">Code Loop</div>
				<h2 class="landing-section-title reveal">
					Label an issue.<br />
					Get a <em>merged</em> pull request.
				</h2>
				<p class="landing-section-sub reveal">
					Point Aviary at a repo and it'll work issues through to a merged PR
					using the coding CLIs you already have. Prefer to pick the work
					yourself? Switch the project to manual and it only touches what you
					queue.
				</p>

				<ol class="landing-projects-steps reveal">
					<li v-for="(step, index) in projectsSteps" :key="step.title">
						<span class="num">{{ String(index + 1).padStart(2, "0") }}</span>
						<span class="tit">{{ step.title }}</span>
						<span class="sub">{{ step.description }}</span>
					</li>
				</ol>

				<div class="landing-showcase reveal">
					<div class="landing-showcase-head">
						<div class="landing-showcase-tabs" role="tablist" aria-label="Code Loop views">
							<button v-for="(item, index) in projectsItems" :id="`projects-tab-${index}`" :key="item.title"
								type="button" class="landing-showcase-tab" :class="{ active: projectsIndex === index }" role="tab"
								:aria-selected="projectsIndex === index" aria-controls="projects-tabpanel"
								:tabindex="projectsIndex === index ? 0 : -1" @click="projectsIndex = index"
								@keydown="onTabKey($event, projectsItems.length, index, (next) => (projectsIndex = next))">
								<span class="num">{{ String(index + 1).padStart(2, "0") }}</span>
								<span>
									<span class="tit">{{ item.title }}</span>
									<span class="sub">{{ item.description }}</span>
								</span>
							</button>
						</div>
						<div id="projects-tabpanel" class="landing-showcase-panel"
							:class="{ 'landing-showcase-panel-terminal': activeProjectsItem.terminal }" role="tabpanel"
							:aria-labelledby="`projects-tab-${projectsIndex}`">
							<WatchTuiMock v-if="activeProjectsItem.terminal" />
							<div v-else class="landing-showcase-image">
								<img :src="resolveShowcaseSrc(activeProjectsItem)" :alt="activeProjectsItem.alt" />
							</div>
							<div class="landing-showcase-copy">
								<h3>{{ activeProjectsItem.title }}</h3>
								<p>{{ activeProjectsItem.description }}</p>
								<ul class="bullets">
									<li v-for="bullet in activeProjectsItem.bullets" :key="bullet">
										<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"
											stroke-linecap="round" aria-hidden="true">
											<path d="M20 7L9 18l-5-5" />
										</svg>
										{{ bullet }}
									</li>
								</ul>
								<a v-if="activeProjectsItem.href" class="landing-showcase-link"
									:href="withBase(activeProjectsItem.href)">
									{{ activeProjectsItem.linkText ?? `Read the ${activeProjectsItem.title} guide` }}
									<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
										aria-hidden="true">
										<path d="M5 12h14M13 5l7 7-7 7" />
									</svg>
								</a>
							</div>
						</div>
					</div>
				</div>

				<div class="landing-bento landing-projects-extras">
					<div class="card c-wide-3 reveal">
						<h3>Steer while it works</h3>
						<p>
							Comment on the issue or pull request and the running job hears
							you. Comments from people who aren't allowed to steer it are just
							context.
						</p>
					</div>
					<div class="card c-wide-3 reveal">
						<h3>Prompt chat</h3>
						<p>
							Ask what's stuck, retry a job, stop one, or file a new issue
							without leaving the page. The same chat opens in the
							<code>aviary watch</code> terminal board.
						</p>
					</div>
					<div class="card c-wide-3 reveal">
						<h3>Scheduled tasks and reports</h3>
						<p>
							A nightly triage or a weekly dependency update runs on a timer
							and shows on the board as a scheduled job. When a job merges,
							fails, or starts waiting, a short report goes to the Slack,
							Discord, or Signal channel you pick.
						</p>
					</div>
					<div class="card c-wide-3 reveal">
						<h3>aviary watch</h3>
						<p>
							Use <code>aviary watch USER/REPO</code> for a portable,
							no-configuration, minimal Aviary Code Loop instance. It serves
							the web UI and adds a board with prompt chat right in your
							terminal. Add <code>--manual</code> and it picks up nothing on
							its own, working only what you queue.
						</p>
						<a class="landing-btn landing-btn-ghost landing-card-btn" :href="withBase('/guide/watch')">
							Read the aviary watch docs
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
								aria-hidden="true">
								<path d="M5 12h14M13 5l7 7-7 7" />
							</svg>
						</a>
					</div>
				</div>

				<div class="landing-projects-links reveal">
					<a class="landing-btn landing-btn-primary" :href="withBase('/projects')">
						See how Code Loop works
						<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
							aria-hidden="true">
							<path d="M5 12h14M13 5l7 7-7 7" />
						</svg>
					</a>
					<a class="landing-btn landing-btn-ghost" :href="withBase('/guide/projects')">
						Read the Code Loop guide
						<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
							aria-hidden="true">
							<path d="M5 12h14M13 5l7 7-7 7" />
						</svg>
					</a>
					<a class="landing-btn landing-btn-ghost" :href="withBase('/guide/code-loop')">
						Follow one issue through the code loop
						<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
							aria-hidden="true">
							<path d="M5 12h14M13 5l7 7-7 7" />
						</svg>
					</a>
				</div>
			</div>
		</section>

		<section class="landing-band" id="product">
			<div class="landing-wrap">
				<div class="landing-eyebrow reveal">Control panel</div>
				<h2 class="landing-section-title reveal">
					Everything in <em>one tab.</em>
				</h2>
				<p class="landing-section-sub reveal">
					See what your agents are doing, pick up old conversations, and check
					what it's costing you, all from the browser.
				</p>

				<div class="landing-showcase reveal">
					<div class="landing-showcase-head">
						<div class="landing-showcase-tabs" role="tablist">
							<button v-for="(item, index) in showcaseItems" :key="item.title" type="button"
								class="landing-showcase-tab" :class="{ active: showcaseIndex === index }" role="tab"
								:aria-selected="showcaseIndex === index" @click="showcaseIndex = index">
								<span class="num">{{ String(index + 1).padStart(2, "0") }}</span>
								<span>
									<span class="tit">{{ item.title }}</span>
									<span class="sub">{{ item.description }}</span>
								</span>
							</button>
						</div>
						<div class="landing-showcase-panel">
							<div class="landing-showcase-image">
								<img :src="resolveShowcaseSrc(activeShowcase)" :alt="activeShowcase.alt" />
							</div>
							<div class="landing-showcase-copy">
								<h3>{{ activeShowcase.title }}</h3>
								<p>{{ activeShowcase.description }}</p>
								<ul class="bullets">
									<li v-for="bullet in activeShowcase.bullets" :key="bullet">
										<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.5"
											stroke-linecap="round" aria-hidden="true">
											<path d="M20 7L9 18l-5-5" />
										</svg>
										{{ bullet }}
									</li>
								</ul>
								<a v-if="activeShowcase.href" class="landing-showcase-link" :href="withBase(activeShowcase.href)">
									Read the {{ activeShowcase.title }} guide
									<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
										aria-hidden="true">
										<path d="M5 12h14M13 5l7 7-7 7" />
									</svg>
								</a>
							</div>
						</div>
					</div>
				</div>
			</div>
		</section>

		<section class="landing-band" id="skills">
			<div class="landing-wrap">
				<div class="landing-eyebrow reveal">Skills</div>
				<h2 class="landing-section-title reveal">
					Use Aviary's skills <em>anywhere.</em>
				</h2>
				<p class="landing-section-sub reveal">
					The skills behind Code Loop are ordinary skills for Claude Code, Codex,
					Gemini CLI, and friends. Use them on their own, no Aviary required. Or
					let Aviary run them when you'd rather not babysit the terminal.
				</p>
				<div class="skill-card-grid reveal">
					<SkillCard v-for="skill in skills" :key="skill.name" :skill="skill" />
				</div>
				<div class="landing-projects-links reveal">
					<a class="landing-btn landing-btn-primary" :href="withBase('/skills/')">
						Browse the skills
						<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
							aria-hidden="true">
							<path d="M5 12h14M13 5l7 7-7 7" />
						</svg>
					</a>
				</div>
			</div>
		</section>

		<section class="landing-band" id="use-cases">
			<div class="landing-wrap">
				<div class="landing-eyebrow reveal">Everyday use</div>
				<h2 class="landing-section-title reveal">
					What you <em>actually</em> use Aviary for.
				</h2>
				<p class="landing-section-sub reveal">
					The boring day-to-day stuff, handled.
				</p>

				<div class="landing-bento">
					<div class="card c-wide-3 reveal">
						<div class="kind">Channels &#183; 01</div>
						<h3>Your agents show up in the chats you already use.</h3>
						<p>
							Signal, Slack, or Discord: the work stays in the thread instead of
							moving to yet another dashboard. React 👍 or ❌ to answer an agent;
							it'll react back when it picks up your message. Slack answers stay
							in threads, and Discord and Signal reply natively.
						</p>
						<div class="channels-vis">
							<div class="channels-stage" aria-hidden="true">
								<div class="channels-stage-glow signal"></div>
								<div class="channels-stage-glow slack"></div>
								<div class="channels-stage-glow discord"></div>
								<div class="channel-logo-card signal">
									<div class="channel-logo-mark">
										<svg viewBox="0 0 24 24" role="presentation">
											<path :d="siSignal.path" fill="currentColor" />
										</svg>
									</div>
									<div>
										<strong>Signal</strong>
										<span>Private chats, native replies.</span>
									</div>
								</div>
								<div class="channel-logo-card slack">
									<div class="channel-logo-mark">
										<svg viewBox="0 0 24 24" role="presentation">
											<path d="M9.2 2a2.2 2.2 0 0 0-2.2 2.2v5.5a2.2 2.2 0 1 0 4.4 0V4.2A2.2 2.2 0 0 0 9.2 2Z"
												fill="#36c5f0" />
											<path d="M20 9.2A2.2 2.2 0 0 0 17.8 7h-5.5a2.2 2.2 0 1 0 0 4.4h5.5A2.2 2.2 0 0 0 20 9.2Z"
												fill="#2eb67d" />
											<path d="M14.8 22a2.2 2.2 0 0 0 2.2-2.2v-5.5a2.2 2.2 0 1 0-4.4 0v5.5a2.2 2.2 0 0 0 2.2 2.2Z"
												fill="#ecb22e" />
											<path d="M4 14.8A2.2 2.2 0 0 0 6.2 17h5.5a2.2 2.2 0 1 0 0-4.4H6.2A2.2 2.2 0 0 0 4 14.8Z"
												fill="#e01e5a" />
											<path d="M12.6 4.2A2.2 2.2 0 1 1 17 4.2a2.2 2.2 0 0 1-4.4 0Z" fill="#36c5f0" />
											<path d="M17.8 12.6A2.2 2.2 0 1 1 17.8 17a2.2 2.2 0 0 1 0-4.4Z" fill="#2eb67d" />
											<path d="M7 19.8A2.2 2.2 0 1 1 11.4 19.8a2.2 2.2 0 0 1-4.4 0Z" fill="#ecb22e" />
											<path d="M4 7A2.2 2.2 0 1 1 4 11.4 2.2 2.2 0 0 1 4 7Z" fill="#e01e5a" />
										</svg>
									</div>
									<div>
										<strong>Slack</strong>
										<span>Threads, mentions, and reactions.</span>
									</div>
								</div>
								<div class="channel-logo-card discord">
									<div class="channel-logo-mark">
										<svg viewBox="0 0 24 24" role="presentation">
											<path :d="siDiscord.path" fill="currentColor" />
										</svg>
									</div>
									<div>
										<strong>Discord</strong>
										<span>Fast ops, native replies, and live handoffs.</span>
									</div>
								</div>
							</div>
							<span class="channel-chip signal">
								<span class="channel-chip-icon" aria-hidden="true">
									<svg viewBox="0 0 24 24" role="presentation">
										<path :d="siSignal.path" fill="currentColor" />
									</svg>
								</span>
								Signal
							</span>
							<span class="channel-chip slack">
								<span class="channel-chip-icon" aria-hidden="true">
									<svg viewBox="0 0 24 24" role="presentation">
										<path d="M9.2 2a2.2 2.2 0 0 0-2.2 2.2v5.5a2.2 2.2 0 1 0 4.4 0V4.2A2.2 2.2 0 0 0 9.2 2Z"
											fill="#36c5f0" />
										<path d="M20 9.2A2.2 2.2 0 0 0 17.8 7h-5.5a2.2 2.2 0 1 0 0 4.4h5.5A2.2 2.2 0 0 0 20 9.2Z"
											fill="#2eb67d" />
										<path d="M14.8 22a2.2 2.2 0 0 0 2.2-2.2v-5.5a2.2 2.2 0 1 0-4.4 0v5.5a2.2 2.2 0 0 0 2.2 2.2Z"
											fill="#ecb22e" />
										<path d="M4 14.8A2.2 2.2 0 0 0 6.2 17h5.5a2.2 2.2 0 1 0 0-4.4H6.2A2.2 2.2 0 0 0 4 14.8Z"
											fill="#e01e5a" />
										<path d="M12.6 4.2A2.2 2.2 0 1 1 17 4.2a2.2 2.2 0 0 1-4.4 0Z" fill="#36c5f0" />
										<path d="M17.8 12.6A2.2 2.2 0 1 1 17.8 17a2.2 2.2 0 0 1 0-4.4Z" fill="#2eb67d" />
										<path d="M7 19.8A2.2 2.2 0 1 1 11.4 19.8a2.2 2.2 0 0 1-4.4 0Z" fill="#ecb22e" />
										<path d="M4 7A2.2 2.2 0 1 1 4 11.4 2.2 2.2 0 0 1 4 7Z" fill="#e01e5a" />
									</svg>
								</span>
								Slack
							</span>
							<span class="channel-chip discord">
								<span class="channel-chip-icon" aria-hidden="true">
									<svg viewBox="0 0 24 24" role="presentation">
										<path :d="siDiscord.path" fill="currentColor" />
									</svg>
								</span>
								Discord
							</span>
							<span class="channel-chip muted">
								<span aria-hidden="true">&#8617; 👍</span>
								Replies and reactions
							</span>
						</div>
					</div>

					<div class="card c-wide-3 reveal">
						<div class="kind">Scheduled tasks &#183; 02</div>
						<h3>Run it on a timer. Stop paying model prices for it.</h3>
						<p>
							Put a task on a cron schedule or a file watch. Turn on
							<code>precompute_tasks</code> and Aviary can compile repeat work
							ahead of time instead of working it out again on every run.
						</p>
						<div class="sched-vis">
							<div class="sched-row">
								<span class="nm">morning-standup</span><span>0 9 * * 1-5</span><span class="st ok">schedule</span>
							</div>
							<div class="sched-row">
								<span class="nm">import-csv</span><span>./inbox/*.csv</span><span class="st ok">watch</span>
							</div>
							<div class="sched-row">
								<span class="nm">aviary task list</span><span>task status</span><span class="st">cli</span>
							</div>
							<div class="sched-row">
								<span class="nm">aviary task run morning-standup</span><span>manual trigger</span><span
									class="st ok">cli</span>
							</div>
						</div>
					</div>

					<div class="card c-wide-3 reveal">
						<div class="kind">Browser &#183; 03</div>
						<h3>One browser your agents can share.</h3>
						<p>Instead of every agent spinning up its own, they share one CDP-backed browser you can drive from the CLI and MCP tools.</p>
						<div class="browser-vis">
							<div class="browser-bar">
								<div class="browser-tab">
									<span class="browser-tab-mark">A</span>
									<span class="browser-tab-title">docs.stripe.com</span>
								</div>
								<div class="browser-address">
									<span class="browser-address-scheme">https</span>
									<span class="browser-address-url">docs.stripe.com</span>
								</div>
							</div>
							<div class="browser-body">
								<div class="line"><span class="step">1</span>aviary browser tabs<span class="ok">tab id</span></div>
								<div class="line"><span class="step">2</span>aviary browser click --selector .search<span
										class="ok">click</span></div>
								<div class="line"><span class="step">3</span>aviary browser type webhooks<span
										class="blink-cursor"></span>
								</div>
							</div>
						</div>
					</div>

					<div class="card c-wide-3 reveal">
						<div class="kind">Skills &#183; 04</div>
						<h3>Bundled skills, plus the ones already on your disk.</h3>
						<p>
							Turn built-ins on or off in <code>aviary.yaml</code>. Aviary finds
							the skills you've installed from
							<a href="https://skills.sh/" target="_blank" rel="noreferrer">skills.sh</a>
							or locally, all on its own.
						</p>
						<div class="skills-vis">
							<span class="skill-pill on">gogcli</span>
							<span class="skill-pill on">himalaya</span>
							<span class="skill-pill">skill_gogcli</span>
							<span class="skill-pill">skill_himalaya</span>
							<span class="skill-pill on">skills_list</span>
							<span class="skill-pill">web_search</span>
						</div>
						<p class="skills-note">
							Downloadable picks like <code>gogcli</code> and <code>himalaya</code>
							show up next to the built-ins once they're installed globally.
						</p>
					</div>

					<div class="card c-wide-4 reveal">
						<div class="kind">Security &#183; 05</div>
						<h3>Agents start with very little access.</h3>
						<p>
							Every agent starts on a low-privilege preset. You allow tools
							explicitly, and filesystem paths and shell commands are scoped. If
							a tool, path, or command isn't allowed, it doesn't run.
						</p>
						<div class="security-grid">
							<div class="security-box">
								<div class="label">permissions.tools</div>
								<div>agent_run &#183; file_read</div>
							</div>
							<div class="security-box">
								<div class="label">filesystem.allowed_paths</div>
								<div>./workspace/**</div>
							</div>
							<div class="security-box">
								<div class="label">exec.allowed_commands</div>
								<div>git * &#183; !git push *</div>
							</div>
						</div>
					</div>

					<div class="card c-wide-2 reveal">
						<div class="kind">CLI &#183; 06</div>
						<h3>Prefer the keyboard?</h3>
						<p>Everything in the UI has a command.</p>
						<div class="cli-snippet">
							<div><span class="prompt">$</span> aviary agent run assistant "Summarize today's inbox"</div>
							<div class="muted">-&gt; streams the agent response</div>
							<div><span class="prompt">$</span> aviary job list --task morning-standup</div>
							<div><span class="prompt">$</span> aviary logs --follow<span class="blink-cursor"></span></div>
						</div>
					</div>

					<div class="card c-wide-6 reveal">
						<div class="kind">Voice &#183; 07</div>
						<h3>Talk to your agents. The audio stays on your machine.</h3>
						<p>
							Send a voice note over Signal, Slack, or Discord, or record one
							with the control panel's mic. A local copy of
							<a href="https://github.com/ggml-org/whisper.cpp" target="_blank" rel="noreferrer">Whisper</a>
							turns it into text, so no audio leaves your machine. The Docker
							image already has everything it needs.
							<a :href="withBase('/guide/voice')">Set up voice messages</a>.
						</p>
						<div class="voice-vis">
							<div class="voice-note">
								<span class="voice-play" aria-hidden="true">
									<svg width="10" height="10" viewBox="0 0 24 24" fill="currentColor">
										<path d="M7 4v16l13-8z" />
									</svg>
								</span>
								<span class="voice-wave" aria-hidden="true">
									<span v-for="h in voiceWave" :key="h.id" :style="{ height: `${h.size}%` }"></span>
								</span>
								<span class="voice-len">0:12</span>
							</div>
							<div class="voice-transcript">
								<span class="voice-tag">voice message 0:12, transcribed</span>
								Can you check whether the deploy finished?
							</div>
							<div class="voice-chips">
								<span class="voice-chip">whisper.cpp &#183; base.en</span>
								<span class="voice-chip">audio stays local</span>
								<span class="voice-chip">ready in Docker</span>
							</div>
						</div>
					</div>

					<div class="card c-wide-6 reveal">
						<div class="kind">Notifications &#183; 08</div>
						<h3>Walk away. Aviary will tap you on the shoulder when it needs you.</h3>
						<p>
							You'll hear about it when an agent replies in another chat, a Code
							Loop job fails or is waiting on you, or a scheduled task finishes.
							Pick a banner, a toast, or a system notification for each event,
							add a sound, and set quiet hours so late-night events wait in the
							bell.
							<a :href="withBase('/guide/notifications')">Set up notifications</a>.
						</p>
						<div class="notify-vis">
							<div class="notify-item banner">
								<span class="notify-style">banner</span>
								Code Loop job failed: fix/issue-412
							</div>
							<div class="notify-item">
								<span class="notify-style">toast</span>
								assistant replied in Release planning
							</div>
							<div class="notify-item">
								<span class="notify-style">system</span>
								nightly-backup-check finished
							</div>
							<div class="voice-chips">
								<span class="voice-chip">quiet hours 22:00&#8211;07:00</span>
								<span class="voice-chip">sound per event</span>
								<span class="voice-chip">notify tool &#183; REST API</span>
							</div>
						</div>
					</div>
				</div>
			</div>
		</section>

		<section class="landing-band">
			<div class="landing-wrap">
				<div class="landing-config-row">
					<div>
						<div class="landing-eyebrow reveal">Config in one file</div>
						<h2 class="landing-section-title reveal">
							One config file.<br />
							You can <em>actually</em> read it.
						</h2>
						<p class="landing-section-sub reveal">
							Your agents, tasks, permissions, models, and skills all live in
							<code>aviary.yaml</code>. Edit it in your editor or the dashboard.
							Either way, they stay in sync.
						</p>
						<a class="landing-btn landing-btn-ghost reveal" :href="withBase('/guide/configuration')">
							Jump to configuration docs
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
								aria-hidden="true">
								<path d="M5 12h14M13 5l7 7-7 7" />
							</svg>
						</a>
					</div>

					<div class="landing-terminal reveal">
						<div class="landing-terminal-bar">
							<span class="tl"><span></span><span></span><span></span></span>
							<span>~/.config/aviary/aviary.yaml</span>
						</div>
						<div class="landing-terminal-body">
							<pre>{{ configSnippet }}</pre>
						</div>
					</div>
				</div>
			</div>
		</section>

		<section class="landing-band" id="docs">
			<div class="landing-wrap">
				<div class="landing-eyebrow reveal">Read this first</div>
				<h2 class="landing-section-title reveal">
					Start <em>here.</em>
				</h2>
				<p class="landing-section-sub reveal">
					The shortest route from fresh install to an agent doing useful work
					every morning.
				</p>

				<div class="landing-docs-grid">
					<a v-for="item in docsLinks" :key="item.title" class="landing-doc-card reveal" :href="withBase(item.href)">
						<div class="d-num">{{ item.number }}</div>
						<h3>{{ item.title }}</h3>
						<p>{{ item.description }}</p>
						<span class="arrow">
							<svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2"
								aria-hidden="true">
								<path d="M5 12h14M13 5l7 7-7 7" />
							</svg>
						</span>
					</a>
				</div>

				<div class="landing-final-cta reveal">
					<div class="mini-flock" aria-hidden="true">
						<div class="bird"><svg>
								<use href="#landing-bird" />
							</svg></div>
					</div>
					<h2>Ready to build your nest?</h2>
					<p>
						One command, about a minute, and your first agent is online in
						Slack, Signal, or Discord, with the dashboard waiting in your
						browser.
					</p>
					<div class="row">
						<LandingInstallBlock minimal />
						<a class="landing-btn landing-btn-primary" href="https://github.com/lsegal/aviary" target="_blank"
							rel="noreferrer">
							<svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
								<path d="M12 2l3.09 6.26L22 9.27l-5 4.87L18.18 22 12 18.77 5.82 22 7 14.14 2 9.27l6.91-1.01L12 2z" />
							</svg>
							Star on GitHub
						</a>
					</div>
				</div>
			</div>
		</section>

		<footer class="landing-footer">
			<div class="landing-wrap landing-footer-row">
				<div>
					<div class="landing-footer-brand">
						<span class="mark" aria-hidden="true">
							<img :src="withBase('/logo.png')" alt="" />
						</span>
						<span class="name">Aviary</span>
					</div>
					<div class="landing-footer-copy">Copyright 2026 Loren Segal · MIT License</div>
				</div>
				<div class="landing-footer-links">
					<a :href="withBase('/guide/')">Guide</a>
					<a :href="withBase('/skills/')">Skills</a>
					<a :href="withBase('/reference/')">Reference</a>
					<a href="https://github.com/lsegal/aviary/releases" target="_blank" rel="noreferrer">Changelog</a>
					<a href="https://github.com/lsegal/aviary" target="_blank" rel="noreferrer">GitHub</a>
				</div>
			</div>
		</footer>
	</div>
</template>

<style scoped>
.landing-home {
	color: var(--ink);
}

.landing-wrap {
	width: min(1200px, calc(100% - 48px));
	margin: 0 auto;
}

.landing-hero {
	position: relative;
	padding: 72px 0 40px;
	overflow: hidden;
}

.landing-hero::before {
	content: "";
	position: absolute;
	inset: -20% -10% auto;
	height: 80%;
	background:
		radial-gradient(600px 300px at 30% 30%, rgba(214, 87, 31, 0.1), transparent 70%),
		radial-gradient(500px 260px at 80% 10%, rgba(184, 58, 29, 0.06), transparent 70%);
	pointer-events: none;
}

.landing-hero-inner {
	position: relative;
	z-index: 1;
	display: grid;
	grid-template-columns: minmax(0, 1.15fr) minmax(0, 1fr);
	gap: 48px;
	align-items: center;
}

.landing-hero-copy {
	min-width: 0;
}

.landing-hero-eyebrow,
.landing-eyebrow {
	display: inline-flex;
	align-items: center;
	gap: 10px;
	margin-bottom: 24px;
	color: var(--ink-2);
}

.landing-hero-eyebrow {
	padding: 6px 12px;
	border: 1px solid var(--rule-strong);
	border-radius: 999px;
	background: color-mix(in oklab, var(--paper) 60%, transparent);
	font-size: 12px;
	font-weight: 600;
	letter-spacing: 0.02em;
}

.landing-hero-eyebrow svg {
	color: var(--brand);
}

.landing-hero-eyebrow .sep {
	opacity: 0.4;
}

.landing-hero-title,
.landing-section-title,
.landing-showcase-copy h3,
.landing-final-cta h2 {
	font-family: var(--sans);
	font-weight: 600;
	letter-spacing: -0.025em;
}

.landing-hero-title {
	margin: 0 0 24px;
	font-size: clamp(44px, 6.4vw, 84px);
	line-height: 1.02;
}

.landing-hero-title .brand {
	color: var(--brand);
}

.landing-hero-title .accent,
.landing-section-title em {
	background: linear-gradient(135deg, var(--brand-2), var(--brand-3) 60%, var(--ember));
	-webkit-background-clip: text;
	background-clip: text;
	color: transparent;
	font-style: normal;
}

.landing-section-title em {
	display: inline-block;
	padding-inline-end: 0.08em;
	padding-block-end: 0.08em;
}

.landing-hero-lede,
.landing-section-sub {
	margin: 0 0 32px;
	color: var(--ink-2);
	line-height: 1.6;
	text-wrap: pretty;
}

.landing-hero-lede {
	max-width: 540px;
	font-size: 18px;
}

.landing-hero-cta,
.landing-final-cta .row {
	display: flex;
	flex-wrap: wrap;
	gap: 12px;
	align-items: center;
	margin-top: 18px;
}

.landing-btn {
	display: inline-flex;
	align-items: center;
	gap: 8px;
	padding: 9px 16px;
	border: 1px solid transparent;
	border-radius: 999px;
	font-size: 14px;
	font-weight: 600;
	text-decoration: none;
	transition:
		transform 0.15s ease,
		background-color 0.15s ease,
		border-color 0.15s ease,
		color 0.15s ease;
}

.landing-btn-primary {
	background: linear-gradient(180deg, var(--brand-2), var(--brand));
	box-shadow:
		inset 0 1px 0 rgba(255, 255, 255, 0.25),
		0 6px 14px -4px rgba(184, 58, 29, 0.45);
	color: #ffffff;
}

.landing-btn-primary:hover,
.landing-btn-primary:focus-visible,
.landing-btn-primary:visited {
	color: #ffffff;
	text-decoration: none;
}

.landing-btn-primary:hover {
	transform: translateY(-1px);
	background: linear-gradient(180deg, var(--brand-2), var(--brand));
}

.landing-btn-ghost {
	border-color: var(--rule-strong);
	background: transparent;
	color: var(--ink);
}

.landing-btn-ghost:hover {
	background: var(--paper);
}

.landing-hero-meta {
	display: flex;
	flex-wrap: wrap;
	gap: 16px;
	margin-top: 28px;
	color: var(--ink-3);
	font-size: 13px;
}

.landing-hero-meta .item {
	display: inline-flex;
	align-items: center;
	gap: 6px;
}

.landing-hero-meta svg {
	color: var(--ink-2);
}

.landing-defs {
	position: absolute;
}

.landing-flock-stage {
	position: relative;
	aspect-ratio: 1.05 / 1;
	border: 1px solid var(--rule-strong);
	border-radius: var(--radius-lg);
	background:
		radial-gradient(circle at 30% 30%, rgba(255, 255, 255, 0.7), transparent 60%),
		linear-gradient(160deg, #ffffff, #fbe9e2 55%, #f2b9a3);
	box-shadow: var(--shadow-lg);
	overflow: hidden;
}

.landing-flock-stage .sun {
	position: absolute;
	top: 18%;
	left: 62%;
	width: 160px;
	height: 160px;
	border-radius: 999px;
	background: radial-gradient(circle, rgba(255, 228, 214, 0.95), rgba(240, 150, 115, 0.3) 60%, transparent 72%);
}

.landing-flock-stage .horizon {
	position: absolute;
	right: 0;
	bottom: 0;
	left: 0;
	height: 30%;
	background: linear-gradient(180deg, transparent, rgba(184, 58, 29, 0.16));
}

.bird {
	position: absolute;
	width: 96px;
	height: 64px;
	transform-origin: center;
	filter: drop-shadow(0 4px 10px rgba(130, 30, 10, 0.35));
}

.bird svg {
	width: 100%;
	height: 100%;
	overflow: visible;
}

.bird .wings {
	transform-origin: center 60%;
	animation: flap 0.5s ease-in-out infinite;
}

.bird-1 {
	top: 20%;
	left: 8%;
	animation: drift-1 14s ease-in-out infinite;
}

.bird-2 {
	top: 40%;
	left: 28%;
	width: 76px;
	height: 50px;
	animation: drift-2 16s ease-in-out infinite 0.3s;
}

.bird-3 {
	top: 30%;
	left: 50%;
	width: 60px;
	height: 40px;
	opacity: 0.9;
	animation: drift-3 18s ease-in-out infinite 0.6s;
}

.agent-pod {
	position: absolute;
	display: flex;
	align-items: center;
	gap: 10px;
	min-width: 180px;
	padding: 10px 12px;
	border: 1px solid var(--rule);
	border-radius: 14px;
	background: color-mix(in oklab, var(--paper) 96%, transparent);
	box-shadow: 0 10px 28px -12px rgba(24, 20, 19, 0.4);
	font-size: 12px;
	animation: float-pod 6s ease-in-out infinite;
}

.agent-pod .avatar {
	display: grid;
	place-items: center;
	width: 28px;
	height: 28px;
	border-radius: 8px;
	background: var(--brand-soft);
	color: var(--brand);
	font-family: var(--mono);
	font-size: 12px;
	font-weight: 600;
}

.agent-pod .avatar.accent-blue {
	background: rgba(58, 118, 240, 0.16);
	color: #3a76f0;
}

.agent-pod .avatar.accent-indigo {
	background: rgba(88, 101, 242, 0.16);
	color: #5865f2;
}

.agent-pod .name {
	color: var(--ink);
	font-weight: 600;
}

.agent-pod .sub {
	color: var(--ink-3);
	font-family: var(--mono);
	font-size: 10.5px;
}

.agent-pod .bip {
	margin-left: auto;
	width: 8px;
	height: 8px;
	border-radius: 999px;
	background: #2eb67d;
	box-shadow: 0 0 0 3px rgba(46, 182, 125, 0.18);
}

.pod-1 {
	top: 12%;
	right: 6%;
}

.pod-2 {
	top: 48%;
	left: 6%;
}

.pod-3 {
	right: 12%;
	bottom: 10%;
}

.landing-band {
	position: relative;
	padding: 120px 0 40px;
}

.landing-eyebrow {
	color: var(--brand);
	font-family: var(--mono);
	font-size: 12px;
	font-weight: 500;
	letter-spacing: 0.12em;
	text-transform: uppercase;
}

.landing-eyebrow::before {
	content: "";
	display: inline-block;
	width: 16px;
	height: 1px;
	background: currentColor;
}

.landing-section-title {
	max-width: 22ch;
	margin: 0 0 16px;
	font-size: clamp(32px, 4.2vw, 52px);
	line-height: 1.1;
}

.landing-section-sub {
	margin-bottom: 48px;
	font-size: 17px;
}

.landing-stats-grid {
	display: grid;
	grid-template-columns: repeat(2, 1fr);
	gap: 20px;
}

.landing-stat-card,
.landing-showcase,
.landing-bento .card,
.landing-doc-card,
.landing-final-cta {
	border: 1px solid var(--rule);
	background: var(--paper);
	box-shadow: var(--shadow-sm);
}

.landing-stat-card {
	overflow: hidden;
	padding: 24px;
	border-radius: var(--radius-md);
}

.landing-stat-head {
	display: flex;
	align-items: center;
	justify-content: space-between;
	margin-bottom: 20px;
	padding-bottom: 12px;
	border-bottom: 1px solid var(--rule);
}

.landing-stat-head h4 {
	margin: 0;
	color: var(--brand);
	font-family: var(--mono);
	font-size: 12px;
	font-weight: 500;
	letter-spacing: 0.12em;
	text-transform: uppercase;
}

.stat-figure {
	margin-top: 18px;
}

.stat-figure-value {
	color: var(--ink);
	font-family: var(--mono);
	font-size: clamp(28px, 4vw, 40px);
	font-weight: 600;
	letter-spacing: -0.04em;
	line-height: 1;
}

.stat-figure-label {
	margin-top: 8px;
	color: var(--ink-3);
	font-size: 13px;
	line-height: 2;
}

.bar-row {
	display: grid;
	grid-template-columns: 128px 1fr 100px;
	align-items: center;
	gap: 12px;
	margin: 12px 0;
}

.bar-label {
	color: var(--ink);
	font-size: 13px;
	font-weight: 600;
	white-space: nowrap;
}

.bar-label.them {
	color: var(--ink-2);
	font-weight: 500;
}

.bar-track {
	height: 32px;
	overflow: hidden;
}

.bar-fill {
	height: 100%;
	width: 0;
	max-width: 100%;
	border-radius: 8px;
	transition: width 900ms cubic-bezier(0.2, 0.8, 0.2, 1);
}

.landing-stat-card.in .bar-fill {
	width: calc(var(--target) * 100%);
}

.bar-fill.us {
	background: linear-gradient(90deg, var(--brand), var(--brand-2));
	box-shadow: 0 4px 14px -4px rgba(184, 58, 29, 0.45);
}

.bar-fill.them {
	background: color-mix(in oklab, var(--ink-3) 30%, transparent);
}

.bar-value {
	color: var(--ink);
	font-family: var(--mono);
	font-size: 12.5px;
	font-weight: 600;
	text-align: right;
}

.bar-value.pop {
	color: var(--brand);
}

.stat-figure-label strong,
.bar-note strong {
	color: var(--brand);
}

.landing-showcase {
	overflow: hidden;
	border-radius: var(--radius-lg);
	box-shadow: var(--shadow-md);
}

.landing-showcase-head {
	display: grid;
	grid-template-columns: 260px 1fr;
	border-bottom: 1px solid var(--rule);
}

.landing-showcase-tabs {
	padding: 20px;
	border-right: 1px solid var(--rule);
}

.landing-showcase-tab {
	display: flex;
	align-items: flex-start;
	gap: 12px;
	width: 100%;
	margin-bottom: 2px;
	padding: 12px;
	border: 0;
	border-radius: 12px;
	background: transparent;
	color: var(--ink-2);
	text-align: left;
	cursor: pointer;
	font: inherit;
	transition:
		background-color 0.15s ease,
		color 0.15s ease;
}

.landing-showcase-tab:hover {
	background: color-mix(in oklab, var(--bg-soft) 60%, transparent);
	color: var(--ink);
}

.landing-showcase-tab.active {
	background: color-mix(in oklab, var(--brand-soft) 80%, var(--paper));
	color: var(--ink);
}

.landing-showcase-tab .num {
	min-width: 22px;
	padding-top: 2px;
	color: var(--ink-3);
	font-family: var(--mono);
	font-size: 11px;
}

.landing-showcase-tab.active .num {
	color: var(--brand);
}

.landing-showcase-tab .tit {
	display: block;
	font-size: 14.5px;
	font-weight: 600;
	line-height: 1.3;
}

.landing-showcase-tab .sub {
	display: block;
	margin-top: 4px;
	color: var(--ink-3);
	font-size: 12.5px;
	line-height: 1.45;
	display: -webkit-box;
	overflow: hidden;
	line-clamp: 2;
	-webkit-line-clamp: 2;
	-webkit-box-orient: vertical;
}

.landing-showcase-panel {
	display: grid;
	grid-template-columns: 1.3fr 1fr;
	gap: 24px;
	align-items: center;
	padding: 24px;
}

.landing-showcase-image {
	position: relative;
	aspect-ratio: 16 / 14;
	overflow: hidden;
	border: 1px solid var(--rule);
	border-radius: 16px;
	background: var(--bg-soft);
	box-shadow: 0 20px 40px -20px rgba(24, 20, 19, 0.35);
}

/* Gradient overlay removed */

.landing-showcase-image .dots {
	position: absolute;
	top: 12px;
	left: 14px;
	z-index: 3;
	display: flex;
	gap: 6px;
}

.landing-showcase-image .dots span {
	width: 10px;
	height: 10px;
	border-radius: 999px;
}

.landing-showcase-image .dots span:nth-child(1) {
	background: #ec6a5f;
}

.landing-showcase-image .dots span:nth-child(2) {
	background: #f5bd4f;
}

.landing-showcase-image .dots span:nth-child(3) {
	background: #62c554;
}

.landing-showcase-image img {
	width: 100%;
	height: 100%;
	object-fit: cover;
	object-position: top left;
}

.landing-showcase-copy h3 {
	margin: 0 0 10px;
	font-size: 28px;
	line-height: 1.1;
}

.landing-showcase-copy p {
	margin: 0 0 20px;
	color: var(--ink-2);
	font-size: 15.5px;
	line-height: 1.6;
}

.landing-showcase-copy .bullets {
	margin: 0;
	padding: 0;
	list-style: none;
}

.landing-showcase-copy .bullets li {
	display: flex;
	align-items: flex-start;
	gap: 10px;
	padding: 10px 0;
	border-top: 1px dashed var(--rule);
	font-size: 14px;
}

.landing-showcase-copy .bullets li:first-child {
	border-top: 0;
}

.landing-showcase-copy .bullets svg {
	margin-top: 2px;
	color: var(--brand);
	flex: none;
}

.landing-showcase-link {
	display: inline-flex;
	align-items: center;
	gap: 6px;
	margin-top: 16px;
	color: var(--brand);
	font-size: 14px;
	font-weight: 600;
	text-decoration: none;
}

.landing-showcase-link:hover {
	text-decoration: underline;
}

.landing-bento {
	display: grid;
	grid-template-columns: repeat(6, 1fr);
	grid-auto-rows: minmax(180px, auto);
	gap: 16px;
}

.landing-bento .card {
	display: flex;
	flex-direction: column;
	gap: 10px;
	padding: 22px;
	border-radius: var(--radius-md);
	overflow: hidden;
	transition:
		transform 0.2s ease,
		box-shadow 0.2s ease,
		border-color 0.2s ease;
}

.landing-bento .card:hover,
.landing-doc-card:hover {
	transform: translateY(-2px);
	box-shadow: var(--shadow-md);
	border-color: var(--rule);
}

.landing-bento .card h3 {
	margin: 0;
	font-size: 17px;
	font-weight: 600;
	letter-spacing: -0.01em;
}

.landing-bento .card p {
	margin: 0;
	color: var(--ink-2);
	font-size: 14px;
	line-height: 1.55;
}

.landing-bento .card p a {
	color: var(--brand);
	text-decoration: underline;
	text-decoration-color: color-mix(in oklab, var(--brand) 45%, transparent);
	text-underline-offset: 0.18em;
}

.landing-bento .card p a:hover {
	color: var(--brand-2);
}

.landing-bento .kind {
	color: var(--ink-3);
	font-family: var(--mono);
	font-size: 10.5px;
	letter-spacing: 0.12em;
	text-transform: uppercase;
}

.c-wide-2 {
	grid-column: span 2;
}

.c-wide-3 {
	grid-column: span 3;
}

.c-wide-4 {
	grid-column: span 4;
}

.c-wide-6 {
	grid-column: span 6;
}


.channels-vis,
.skills-vis {
	display: flex;
	flex-wrap: wrap;
	gap: 8px;
	margin-top: auto;
}

.channels-vis {
	align-items: flex-end;
}

.channels-stage {
	position: relative;
	flex: 1 1 100%;
	min-height: 172px;
	padding: 18px;
	border: 1px solid var(--rule);
	border-radius: 18px;
	overflow: hidden;
	background:
		radial-gradient(circle at 18% 24%, rgba(58, 118, 240, 0.16), transparent 26%),
		radial-gradient(circle at 50% 82%, rgba(74, 21, 75, 0.16), transparent 28%),
		radial-gradient(circle at 84% 24%, rgba(88, 101, 242, 0.18), transparent 30%),
		linear-gradient(145deg, color-mix(in oklab, var(--paper) 84%, white 16%), color-mix(in oklab, var(--bg-soft) 84%, transparent));
	box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.55);
	display: grid;
	align-items: end;
}

.channels-stage-glow {
	position: absolute;
	width: 180px;
	height: 180px;
	border-radius: 999px;
	filter: blur(12px);
	opacity: 0.85;
	pointer-events: none;
	transform: translateZ(0);
}

.channels-stage-glow.signal {
	top: -70px;
	left: -28px;
	background: radial-gradient(circle, rgba(58, 118, 240, 0.22), transparent 70%);
}

.channels-stage-glow.slack {
	bottom: -88px;
	left: 28%;
	background: radial-gradient(circle, rgba(74, 21, 75, 0.18), transparent 70%);
}

.channels-stage-glow.discord {
	top: -62px;
	right: -18px;
	background: radial-gradient(circle, rgba(88, 101, 242, 0.22), transparent 70%);
}

.channel-logo-card {
	position: absolute;
	display: flex;
	align-items: center;
	gap: 12px;
	min-width: 190px;
	max-width: 220px;
	padding: 12px 14px;
	border: 1px solid color-mix(in oklab, var(--rule-strong) 70%, transparent);
	border-radius: 18px;
	background: rgba(255, 255, 255, 0.86);
	backdrop-filter: blur(10px);
	-webkit-backdrop-filter: blur(10px);
	box-shadow: var(--shadow-md);
	color: var(--ink);
	transform: rotate(-2deg);
}

.dark .channel-logo-card {
	background: rgba(26, 26, 29, 0.84);
}

.channel-logo-card.signal {
	top: 16px;
	left: 16px;
	color: #3a76f0;
	transform: rotate(-5deg);
}

.channel-logo-card.slack {
	bottom: 18px;
	left: 26%;
	color: #4a154b;
	transform: rotate(2deg);
	z-index: 2;
}

.channel-logo-card.discord {
	top: 22px;
	right: 18px;
	color: #5865f2;
	transform: rotate(5deg);
}

.channel-logo-card strong,
.channel-logo-card span {
	display: block;
}

.channel-logo-card strong {
	font-size: 13px;
	line-height: 1.1;
	color: currentColor;
}

.channel-logo-card span {
	margin-top: 3px;
	font-size: 11.5px;
	line-height: 1.35;
	color: var(--ink-2);
}

.channel-logo-mark {
	flex: none;
	display: grid;
	place-items: center;
	width: 42px;
	height: 42px;
	border-radius: 14px;
	background: color-mix(in oklab, currentColor 12%, white 88%);
	box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.72);
}

.dark .channel-logo-mark {
	background: color-mix(in oklab, currentColor 18%, var(--paper) 82%);
}

.channel-logo-mark svg {
	width: 24px;
	height: 24px;
	display: block;
}

.channel-chip,
.skill-pill {
	border: 1px solid var(--rule);
	border-radius: 999px;
	background: color-mix(in oklab, var(--paper) 70%, var(--bg-soft) 30%);
}

.channel-chip {
	display: inline-flex;
	align-items: center;
	gap: 8px;
	padding: 8px 12px;
	font-size: 12.5px;
	font-weight: 600;
}

.channel-chip-icon {
	display: inline-flex;
	align-items: center;
	justify-content: center;
	width: 14px;
	height: 14px;
	flex: none;
}

.channel-chip-icon svg {
	width: 100%;
	height: 100%;
	display: block;
}

.channel-chip.signal {
	color: #3a76f0;
}

.channel-chip.slack {
	color: #4a154b;
}

.channel-chip.discord {
	color: #5865f2;
}

.channel-chip.muted {
	color: var(--ink-3);
}

.sched-vis,
.cli-snippet {
	margin-top: auto;
	padding: 12px;
	border: 1px solid var(--rule);
	border-radius: 12px;
	background: color-mix(in oklab, var(--bg-soft) 80%, transparent);
	font-family: var(--mono);
	font-size: 12px;
	color: var(--ink-2);
}

.sched-row {
	display: grid;
	grid-template-columns: minmax(0, 1.7fr) minmax(0, 1fr) auto;
	align-items: center;
	padding: 4px 0;
	gap: 12px;
}

.sched-row .nm {
	min-width: 0;
	color: var(--ink);
}

.sched-row span:nth-child(2) {
	min-width: 0;
	text-align: right;
}

.sched-row .st {
	justify-self: end;
	color: var(--brand);
}

.sched-row .st.ok {
	color: #2f9c6c;
}

.browser-vis {
	margin-top: auto;
	overflow: hidden;
	border: 1px solid var(--rule);
	border-radius: 10px;
	background: var(--paper);
}

.browser-bar {
	display: flex;
	align-items: center;
	gap: 8px;
	padding: 8px;
	border-bottom: 1px solid var(--rule);
	background: color-mix(in oklab, var(--bg-soft) 80%, transparent);
	color: var(--ink-2);
	font-size: 10px;
	line-height: 1;
}

.browser-tab {
	display: flex;
	align-items: center;
	gap: 6px;
	min-width: 0;
	padding: 6px 10px;
	border: 1px solid var(--rule);
	border-radius: 10px;
	background: color-mix(in oklab, var(--paper) 88%, transparent);
	box-shadow: inset 0 1px 0 rgba(255, 255, 255, 0.45);
}

.browser-tab-mark {
	display: inline-grid;
	place-items: center;
	width: 14px;
	height: 14px;
	border-radius: 4px;
	background: var(--brand-soft);
	color: var(--brand);
	font-family: var(--mono);
	font-size: 9px;
	font-weight: 600;
}

.browser-tab-title {
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
	color: var(--ink);
	font-size: 10px;
	font-weight: 500;
}

.browser-address {
	display: flex;
	align-items: center;
	gap: 6px;
	min-width: 0;
	flex: 1;
	height: 28px;
	padding: 0 10px;
	border: 1px solid var(--rule);
	border-radius: 999px;
	background: color-mix(in oklab, var(--bg) 84%, transparent);
}

.browser-address-scheme {
	flex: 0 0 auto;
	padding: 2px 5px;
	border-radius: 999px;
	background: var(--brand-soft);
	color: var(--brand);
	font-family: var(--mono);
	font-size: 8.5px;
	font-weight: 600;
	letter-spacing: 0.02em;
	text-transform: uppercase;
	line-height: 1.1;
}

.browser-address-url {
	min-width: 0;
	overflow: hidden;
	text-overflow: ellipsis;
	white-space: nowrap;
	color: var(--ink-2);
	font-family: var(--mono);
	font-size: 10px;
}

.browser-body {
	display: flex;
	flex-direction: column;
	gap: 4px;
	padding: 10px;
	color: var(--ink-2);
	font-family: var(--mono);
	font-size: 10.5px;
}

.browser-body .line {
	display: flex;
	align-items: center;
	gap: 10px;
	min-width: 0;
	overflow: hidden;
	white-space: nowrap;
}

.browser-body .step,
.cli-snippet .prompt {
	color: var(--brand);
	font-weight: 600;
}

.browser-body .ok {
	margin-left: auto;
	padding-left: 8px;
	color: #2f9c6c;
	font-size: 9.5px;
}

.skill-pill {
	padding: 4px 10px;
	color: var(--ink-2);
	font-family: var(--mono);
	font-size: 11px;
}

.skill-pill.on {
	border-color: color-mix(in oklab, var(--brand) 40%, transparent);
	background: var(--brand-soft);
	color: var(--brand);
}

.skills-note {
	margin-top: auto;
	padding-top: 6px;
	color: var(--ink-3);
	font-size: 12.5px;
	line-height: 1.5;
}

.voice-vis {
	display: grid;
	grid-template-columns: minmax(0, 1fr) minmax(0, 1.4fr);
	gap: 10px 16px;
	align-items: center;
	margin-top: auto;
}

.voice-note,
.voice-transcript {
	padding: 10px 12px;
	border: 1px solid var(--rule);
	border-radius: 12px;
	background: color-mix(in oklab, var(--bg-soft) 80%, transparent);
}

.voice-note {
	display: flex;
	align-items: center;
	gap: 10px;
}

.voice-play {
	display: grid;
	place-items: center;
	flex: none;
	width: 26px;
	height: 26px;
	border-radius: 50%;
	background: var(--brand);
	color: #fff;
}

.voice-wave {
	display: flex;
	flex: 1;
	align-items: center;
	gap: 3px;
	height: 26px;
}

.voice-wave span {
	flex: 1;
	min-width: 2px;
	border-radius: 2px;
	background: color-mix(in oklab, var(--brand) 55%, transparent);
}

.voice-len {
	color: var(--ink-3);
	font-family: var(--mono);
	font-size: 11.5px;
}

.voice-transcript {
	color: var(--ink);
	font-size: 13.5px;
	line-height: 1.5;
}

.voice-tag {
	display: block;
	color: var(--ink-3);
	font-family: var(--mono);
	font-size: 11px;
}

.voice-chips {
	display: flex;
	flex-wrap: wrap;
	grid-column: 1 / -1;
	gap: 8px;
}

.voice-chip {
	padding: 4px 10px;
	border: 1px solid var(--rule);
	border-radius: 999px;
	color: var(--ink-2);
	font-family: var(--mono);
	font-size: 11.5px;
}

.notify-vis {
	display: grid;
	grid-template-columns: repeat(3, minmax(0, 1fr));
	gap: 10px 16px;
	margin-top: auto;
}

.notify-item {
	padding: 10px 12px;
	border: 1px solid var(--rule);
	border-radius: 12px;
	background: color-mix(in oklab, var(--bg-soft) 80%, transparent);
	color: var(--ink);
	font-size: 13.5px;
	line-height: 1.5;
}

.notify-item.banner {
	border-color: color-mix(in oklab, var(--brand) 45%, var(--rule));
	background: color-mix(in oklab, var(--brand) 12%, transparent);
}

.notify-style {
	display: block;
	color: var(--ink-3);
	font-family: var(--mono);
	font-size: 11px;
}

.security-grid {
	display: grid;
	grid-template-columns: repeat(3, 1fr);
	gap: 10px;
	margin-top: auto;
}

.security-box {
	padding: 10px;
	border: 1px solid var(--rule);
	border-radius: 10px;
	font-family: var(--mono);
	font-size: 11.5px;
}

.security-box .label {
	margin-bottom: 4px;
	color: var(--ink-3);
}

.cli-snippet .muted {
	color: var(--ink-3);
}

.blink-cursor {
	display: inline-block;
	width: 6px;
	height: 1em;
	margin-left: 2px;
	background: currentColor;
	vertical-align: -2px;
	animation: blink 1s step-end infinite;
}

.landing-projects-steps {
	display: grid;
	grid-template-columns: repeat(6, 1fr);
	gap: 12px;
	margin: 0 0 24px;
	padding: 0;
	list-style: none;
}

.landing-projects-steps li {
	margin: 0;
	display: flex;
	flex-direction: column;
	gap: 4px;
	padding: 14px 16px;
	border: 1px solid var(--rule);
	border-radius: 14px;
	background: var(--paper);
}

.landing-projects-steps .num {
	color: var(--brand);
	font-family: var(--mono);
	font-size: 11px;
}

.landing-projects-steps .tit {
	color: var(--ink);
	font-size: 15px;
	font-weight: 600;
}

.landing-projects-steps .sub {
	color: var(--ink-3);
	font-size: 12.5px;
	line-height: 1.45;
}

.landing-projects-extras {
	grid-auto-rows: auto;
	margin-top: 16px;
}

.landing-card-btn {
	align-self: flex-start;
	margin-top: auto;
}

/* The aviary watch terminal is wide, so it takes the panel's full width with
   its description under it. */
.landing-showcase-panel-terminal {
	grid-template-columns: 1fr;
	align-items: start;
}

.landing-projects-links {
	display: flex;
	flex-wrap: wrap;
	gap: 12px;
	margin-top: 28px;
}

.landing-config-row {
	display: grid;
	grid-template-columns: 1fr 1.05fr;
	gap: 48px;
	align-items: center;
}

.landing-section-sub code {
	padding: 2px 6px;
	border-radius: 6px;
	background: var(--brand-soft);
	color: var(--brand);
	font-family: var(--mono);
	font-size: 0.95em;
}

.landing-bento .card p code {
	padding: 1px 5px;
	border-radius: 6px;
	background: var(--brand-soft);
	color: var(--brand);
	font-family: var(--mono);
	font-size: 0.9em;
}

.landing-terminal {
	overflow: hidden;
	border: 1px solid #26262a;
	border-radius: var(--radius-md);
	background: #111113;
	box-shadow: var(--shadow-md);
	color: #f1eeec;
	font-family: var(--mono);
	font-size: 13px;
}

.landing-terminal-bar {
	display: flex;
	align-items: center;
	gap: 8px;
	padding: 10px 14px;
	border-bottom: 1px solid #26262a;
	background: #19191c;
	color: #94908d;
	font-size: 12px;
}

.landing-terminal-bar .tl {
	display: flex;
	gap: 6px;
}

.landing-terminal-bar .tl span {
	width: 10px;
	height: 10px;
	border-radius: 999px;
	background: #3a3a3f;
}

.landing-terminal-body {
	padding: 18px 18px 22px;
	line-height: 1.65;
}

.landing-terminal-body pre {
	margin: 0;
	white-space: pre-wrap;
	font-family: inherit;
}

.landing-terminal-body .cmt {
	color: #8e8985;
}

.landing-terminal-body .k {
	color: #e9b567;
}

.landing-terminal-body .p {
	color: #e06430;
}

.landing-terminal-body .s {
	color: #86d0a5;
}

.landing-terminal-body .warn {
	color: #f2c94c;
}

.landing-docs-grid {
	display: grid;
	grid-template-columns: repeat(3, 1fr);
	gap: 12px;
}

/* A card left alone on the last row of three spans it. */
.landing-docs-grid > .landing-doc-card:last-child:nth-child(3n + 1) {
	grid-column: 1 / -1;
}

.landing-doc-card {
	position: relative;
	display: block;
	padding: 22px;
	border-radius: 16px;
	color: inherit;
	text-decoration: none;
	transition:
		transform 0.2s ease,
		border-color 0.2s ease,
		box-shadow 0.2s ease;
}

.landing-doc-card .d-num {
	margin-bottom: 10px;
	color: var(--ink-3);
	font-family: var(--mono);
	font-size: 11px;
	letter-spacing: 0.1em;
}

.landing-doc-card h3 {
	margin: 0 0 6px;
	font-size: 17px;
	font-weight: 600;
}

.landing-doc-card p {
	margin: 0;
	color: var(--ink-2);
	font-size: 13.5px;
	line-height: 1.55;
}

.landing-doc-card .arrow {
	position: absolute;
	top: 22px;
	right: 22px;
	display: grid;
	place-items: center;
	width: 28px;
	height: 28px;
	border: 1px solid var(--rule);
	border-radius: 999px;
	color: var(--ink-3);
	transition:
		transform 0.2s ease,
		border-color 0.2s ease,
		color 0.2s ease;
}

.landing-doc-card:hover .arrow {
	transform: translate(2px, -2px);
	border-color: var(--brand);
	color: var(--brand);
}

.landing-final-cta {
	position: relative;
	overflow: hidden;
	margin: 60px 0 80px;
	padding: 56px 40px;
	border: 1px solid var(--rule-strong);
	border-radius: var(--radius-lg);
	background:
		radial-gradient(600px 240px at 80% 10%, rgba(214, 87, 31, 0.12), transparent 70%),
		radial-gradient(500px 220px at 15% 90%, rgba(184, 58, 29, 0.06), transparent 70%),
		linear-gradient(180deg, color-mix(in oklab, var(--paper) 80%, transparent), var(--paper));
	box-shadow: var(--shadow-lg);
}

.landing-final-cta .mini-flock {
	position: absolute;
	top: 30px;
	right: 40px;
	display: flex;
	gap: 4px;
	opacity: 0.8;
}

.landing-final-cta .mini-flock .bird {
	position: static;
	width: 34px;
	height: 26px;
}

.landing-final-cta h2 {
	max-width: 20ch;
	margin: 0 0 12px;
	font-size: clamp(28px, 3.6vw, 44px);
	line-height: 1.1;
}

.landing-final-cta p {
	max-width: 52ch;
	margin: 0 0 28px;
	color: var(--ink-2);
	font-size: 16px;
	line-height: 1.55;
}

.landing-footer {
	padding: 36px 0 48px;
	border-top: 1px solid var(--rule);
	color: var(--ink-3);
	font-size: 13px;
}

.landing-footer-row {
	display: flex;
	flex-wrap: wrap;
	justify-content: space-between;
	gap: 20px;
}

.landing-footer-brand {
	display: inline-flex;
	align-items: center;
	gap: 10px;
	margin-bottom: 10px;
}

.landing-footer-brand .mark {
	display: grid;
	place-items: center;
	width: 36px;
	height: 36px;
}

.landing-footer-brand .mark img {
	width: 100%;
	height: 100%;
	object-fit: contain;
}

.landing-footer-brand .name {
	color: var(--ink);
	font-size: 20px;
	font-weight: 700;
	letter-spacing: -0.01em;
}

.landing-footer-links {
	display: flex;
	flex-wrap: wrap;
	gap: 20px;
}

.landing-footer-links a {
	color: var(--ink-2);
	text-decoration: none;
}

.landing-footer-links a:hover {
	color: var(--brand);
}

.landing-install {
	max-width: 560px;
}

.landing-final-cta :deep(.landing-install) {
	max-width: 520px;
	width: 100%;
}

.reveal {
	opacity: 0;
	transform: translateY(14px);
	transition:
		opacity 0.6s ease,
		transform 0.6s ease;
}

.reveal.in {
	opacity: 1;
	transform: translateY(0);
}

@keyframes flap {

	0%,
	100% {
		transform: scaleY(1) skewX(-3deg);
	}

	50% {
		transform: scaleY(0.55) skewX(3deg);
	}
}

@keyframes drift-1 {
	0% {
		transform: translate(0, 0) rotate(-4deg);
	}

	50% {
		transform: translate(30px, -12px) rotate(-8deg);
	}

	100% {
		transform: translate(0, 0) rotate(-4deg);
	}
}

@keyframes drift-2 {
	0% {
		transform: translate(0, 0) rotate(-2deg);
	}

	50% {
		transform: translate(-18px, 14px) rotate(-6deg);
	}

	100% {
		transform: translate(0, 0) rotate(-2deg);
	}
}

@keyframes drift-3 {
	0% {
		transform: translate(0, 0) rotate(0deg);
	}

	50% {
		transform: translate(22px, 18px) rotate(-5deg);
	}

	100% {
		transform: translate(0, 0) rotate(0deg);
	}
}

@keyframes float-pod {

	0%,
	100% {
		transform: translateY(0);
	}

	50% {
		transform: translateY(-6px);
	}
}

@keyframes blink {
	50% {
		opacity: 0;
	}
}

@media (max-width: 960px) {
	.landing-bento {
		grid-template-columns: repeat(2, 1fr);
	}

	.c-wide-2,
	.c-wide-3,
	.c-wide-4,
	.c-wide-6 {
		grid-column: span 2;
	}

	.landing-docs-grid {
		grid-template-columns: repeat(2, 1fr);
	}

	.landing-docs-grid > .landing-doc-card:last-child:nth-child(3n + 1) {
		grid-column: auto;
	}

	.landing-projects-steps {
		grid-template-columns: repeat(3, 1fr);
	}
}

@media (max-width: 900px) {
	.landing-install {
		max-width: none;
		width: 100%;
	}

	.landing-showcase-panel {
		grid-template-columns: 1fr;
	}

	.landing-config-row {
		grid-template-columns: 1fr;
	}
}

@media (max-width: 860px) {

	.landing-hero-inner,
	.landing-stats-grid,
	.landing-showcase-head {
		grid-template-columns: 1fr;
	}

	.landing-flock-stage {
		display: none;
	}

	.landing-showcase-tabs {
		border-right: 0;
		border-bottom: 1px solid var(--rule);
	}
}

@media (max-width: 780px) {
	.security-grid {
		grid-template-columns: 1fr;
	}
}

@media (max-width: 540px) {

	.voice-vis,
	.notify-vis {
		grid-template-columns: 1fr;
	}

	.landing-bento,
	.landing-docs-grid {
		grid-template-columns: 1fr;
	}

	.landing-projects-steps {
		grid-template-columns: repeat(2, 1fr);
	}

	.c-wide-2,
	.c-wide-3,
	.c-wide-4,
	.c-wide-6 {
		grid-column: span 1;
	}

	.bar-row {
		grid-template-columns: 96px 1fr 92px;
	}

	.bar-savings {
		flex-direction: column;
	}

	.run-chart {
		gap: 4px;
	}

	.landing-final-cta {
		padding: 40px 24px;
	}

	.channels-stage {
		min-height: 236px;
	}

	.channel-logo-card {
		min-width: 0;
		max-width: none;
	}

	.channel-logo-card.signal,
	.channel-logo-card.discord {
		top: 16px;
	}

	.channel-logo-card.signal {
		left: 12px;
		right: 86px;
	}

	.channel-logo-card.discord {
		left: 84px;
		right: 12px;
	}

	.channel-logo-card.slack {
		left: 18px;
		right: 18px;
		bottom: 16px;
	}

	.landing-final-cta .mini-flock {
		display: none;
	}
}

@media (prefers-reduced-motion: reduce) {
	* {
		animation: none !important;
		transition: none !important;
	}
}
</style>
