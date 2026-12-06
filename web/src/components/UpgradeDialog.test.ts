// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import type { GitState, RestartJob } from "../composables/useServerStatus";
import UpgradeDialog from "./UpgradeDialog.vue";

// #2424: the upgrade dialog explains what an upgrade or git pull does to
// running jobs and emits close or confirm with when to restart.

let wrapper: VueWrapper | undefined;

const sha = "0123456789abcdef0123456789abcdef01234567";

const jobs: RestartJob[] = [
	{ source: "task", id: "job-1", title: "Nightly report" },
	{ source: "session", id: "job-2", title: "" },
];

function gitState(overrides: Partial<GitState> = {}): GitState {
	return {
		dir: "/src/aviary",
		branch: "main",
		upstream: "origin/main",
		behind: 3,
		ahead: 0,
		dirty: false,
		supervised: true,
		hotReload: false,
		...overrides,
	};
}

function mountDialog(
	props: Partial<{
		open: boolean;
		latestVersion: string;
		releaseUrl: string;
		jobs: RestartJob[];
		busy: boolean;
		git: GitState | null;
	}> = {},
) {
	wrapper = mount(UpgradeDialog, {
		props: {
			open: true,
			latestVersion: "v1.2.3",
			releaseUrl: "",
			jobs: [],
			busy: false,
			...props,
		},
	});
	return wrapper;
}

function button(w: VueWrapper, label: string) {
	const found = w.findAll("button").find((b) => b.text() === label);
	if (!found) throw new Error(`no ${label} button`);
	return found;
}

function labels(w: VueWrapper): string[] {
	return w.findAll("button").map((b) => b.text());
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = undefined;
});

describe("UpgradeDialog", () => {
	it("renders nothing while closed", () => {
		const w = mountDialog({ open: false });
		expect(w.find('[data-testid="upgrade-dialog"]').exists()).toBe(false);
	});

	it("links the release version and explains a release upgrade", () => {
		const w = mountDialog({
			releaseUrl: "https://github.com/lsegal/aviary/releases/tag/v1.2.3",
		});

		const link = w.get("#upgrade-dialog-title a");
		expect(link.text()).toBe("v1.2.3");
		expect(link.attributes("href")).toBe(
			"https://github.com/lsegal/aviary/releases/tag/v1.2.3",
		);
		expect(link.attributes("target")).toBe("_blank");
		expect(w.text()).toContain("Aviary installs the release");
		expect(w.text()).toContain(
			"No jobs are running, so nothing will be stopped.",
		);
		expect(labels(w)).toEqual(["Cancel", "When no jobs are running", "Now"]);
	});

	it("shows a dev build's short SHA without a link", () => {
		const w = mountDialog({ latestVersion: sha });

		const title = w.get("#upgrade-dialog-title");
		expect(title.find("a").exists()).toBe(false);
		expect(title.text()).toContain("Upgrade Aviary to");
		expect(title.text()).toContain("0123456");
		expect(title.text()).not.toContain(sha);
	});

	it("emits close from Cancel and from the backdrop, not the panel", async () => {
		const w = mountDialog();

		await button(w, "Cancel").trigger("click");
		expect(w.emitted("close")).toHaveLength(1);

		await w.get('[role="dialog"]').trigger("click");
		expect(w.emitted("close")).toHaveLength(1);

		await w.get('[data-testid="upgrade-dialog"]').trigger("click");
		expect(w.emitted("close")).toHaveLength(2);
		expect(w.emitted("confirm")).toBeUndefined();
	});

	it("emits confirm with idle or now", async () => {
		const w = mountDialog();

		await button(w, "When no jobs are running").trigger("click");
		await button(w, "Now").trigger("click");

		expect(w.emitted("confirm")).toEqual([["idle"], ["now"]]);
	});

	it("disables both confirm buttons while upgrading", () => {
		const w = mountDialog({ busy: true });

		expect(
			button(w, "When no jobs are running").attributes("disabled"),
		).toBeDefined();
		expect(button(w, "Upgrading...").attributes("disabled")).toBeDefined();
		expect(button(w, "Cancel").attributes("disabled")).toBeUndefined();
	});

	it("lists running jobs that a release upgrade stops and resumes", () => {
		const w = mountDialog({ jobs });

		expect(w.text()).toContain(
			"Upgrading now stops these 2 running jobs and resumes each one",
		);
		expect(w.text()).toContain("Waiting jobs aren't touched.");
		const items = w.findAll('[data-testid="upgrade-dialog-jobs"] li');
		expect(items).toHaveLength(2);
		expect(items[0].text()).toContain("Nightly report");
		expect(items[0].text()).toContain("task · job-1");
		// An untitled job falls back to its id.
		expect(items[1].find("div").text()).toBe("job-2");
		expect(items[1].text()).toContain("session · job-2");
	});

	it("names a single running job in the singular", () => {
		const w = mountDialog({ jobs: [jobs[0]] });
		expect(w.text()).toContain("Upgrading now stops this running job");
	});

	it("describes a supervised git pull that restarts and rebuilds", () => {
		const w = mountDialog({ latestVersion: sha, git: gitState() });

		expect(w.get("#upgrade-dialog-title").text()).toBe(
			"Update this checkout to origin/main (0123456)",
		);
		const git = w.get('[data-testid="upgrade-dialog-git"]');
		expect(git.text()).toContain("in /src/aviary to bring in 3 commits.");
		expect(git.text()).toContain(
			"Aviary then restarts and rebuilds from the pulled sources.",
		);
		expect(labels(w)).toEqual(["Cancel", "When no jobs are running", "Now"]);
	});

	it("describes an unsupervised git pull that leaves the restart to the user", () => {
		const w = mountDialog({ git: gitState({ supervised: false, behind: 1 }) });

		const git = w.get('[data-testid="upgrade-dialog-git"]');
		expect(git.text()).toContain("to bring in 1 commit.");
		expect(git.text()).toContain(
			"Nothing restarts: restart Aviary afterwards to run the new code.",
		);
		expect(labels(w)).toEqual(["Cancel", "Pull"]);
	});

	it("describes hot reload for supervised and unsupervised checkouts", () => {
		const supervised = mountDialog({ git: gitState({ hotReload: true }) });
		expect(supervised.text()).toContain(
			"The backend then hot-reloads the pulled code in place",
		);
		expect(supervised.text()).toContain(
			"Aviary restarts and rebuilds only when a change can't be hot-reloaded.",
		);
		supervised.unmount();

		const unsupervised = mountDialog({
			git: gitState({ hotReload: true, supervised: false }),
		});
		expect(unsupervised.text()).toContain(
			"If a change can't be hot-reloaded, restart Aviary afterwards to run it.",
		);
	});

	it("warns that an unsupervised pull's later restart interrupts running jobs", async () => {
		const w = mountDialog({ jobs, git: gitState({ supervised: false }) });

		expect(w.text()).toContain(
			"Restarting afterwards interrupts these 2 running jobs without a checkpoint:",
		);
		expect(w.text()).not.toContain("Waiting jobs aren't touched.");
		const items = w.findAll('[data-testid="upgrade-dialog-jobs"] li');
		expect(items.map((i) => i.find("div").text())).toEqual([
			"Nightly report",
			"job-2",
		]);
		expect(items[0].text()).toContain("task · job-1");

		await w.setProps({ jobs: [jobs[0]] });
		expect(w.text()).toContain(
			"Restarting afterwards interrupts this running job",
		);

		await button(w, "Pull").trigger("click");
		expect(w.emitted("confirm")).toEqual([["now"]]);
	});

	it("says a hot-reloading supervised pull stops jobs only on restart", () => {
		const w = mountDialog({ jobs, git: gitState({ hotReload: true }) });

		expect(w.text()).toContain(
			"If a change can't be hot-reloaded, the restart stops these 2 running jobs",
		);
		expect(w.findAll('[data-testid="upgrade-dialog-jobs"] li')).toHaveLength(2);
	});
});
