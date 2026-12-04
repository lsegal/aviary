// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import JobCommandRow from "./JobCommandRow.vue";

// #2290: one shell command in a job transcript, whose badge resolves in place
// from running to ok or failed, with the command's output on expand.

type Props = {
	command: string;
	output: string;
	exitCode: number | null;
	running: boolean;
	failed: boolean;
};

let wrapper: VueWrapper | null = null;

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

function mountRow(props: Partial<Props> = {}) {
	wrapper = mount(JobCommandRow, {
		props: {
			command: "go test ./...",
			output: "",
			exitCode: null,
			running: false,
			failed: false,
			...props,
		},
	});
	return wrapper;
}

const badge = (w: VueWrapper) => w.get('[data-testid="command-status"]');
const outputPre = (w: VueWrapper) => w.findAll("pre")[1];

describe("JobCommandRow", () => {
	it("shows a running badge with a pulse and a running placeholder", () => {
		const w = mountRow({ running: true });
		expect(badge(w).attributes("data-status")).toBe("running");
		expect(badge(w).attributes("title")).toBe("Running");
		expect(badge(w).text()).toBe("running");
		expect(badge(w).classes()).toContain("bg-amber-50");
		expect(badge(w).find(".animate-pulse").exists()).toBe(true);
		expect(outputPre(w).text()).toBe("Running…");
	});

	it("treats running as taking precedence over failed", () => {
		const w = mountRow({ running: true, failed: true, exitCode: 2 });
		expect(badge(w).attributes("data-status")).toBe("running");
		expect(badge(w).text()).toBe("running");
	});

	it("shows a succeeded badge and the command output", () => {
		const w = mountRow({ output: "ok  pkg 0.1s" });
		expect(badge(w).attributes("data-status")).toBe("ok");
		expect(badge(w).attributes("title")).toBe("Succeeded");
		expect(badge(w).text()).toBe("ok");
		expect(badge(w).classes()).toContain("bg-green-50");
		expect(badge(w).find(".animate-pulse").exists()).toBe(false);
		expect(w.findAll("pre")[0].text()).toBe("$ go test ./...");
		expect(outputPre(w).text()).toBe("ok  pkg 0.1s");
	});

	it("says no output when a finished command printed nothing", () => {
		const w = mountRow();
		expect(outputPre(w).text()).toBe("No output");
	});

	it("names the exit code of a failed command", () => {
		const w = mountRow({ failed: true, exitCode: 2, output: "FAIL" });
		expect(badge(w).attributes("data-status")).toBe("failed");
		expect(badge(w).attributes("title")).toBe("Failed with exit code 2");
		expect(badge(w).text()).toBe("failed · exit 2");
		expect(badge(w).classes()).toContain("bg-red-50");
	});

	it.each([
		["no exit code", null],
		["a zero exit code", 0],
	])("shows a plain failed badge for %s", (_label, exitCode) => {
		const w = mountRow({ failed: true, exitCode });
		expect(badge(w).attributes("title")).toBe("Failed");
		expect(badge(w).text()).toBe("failed");
	});

	it("titles the summary with the command and falls back when empty", async () => {
		const w = mountRow();
		const label = w.get("summary span.truncate");
		expect(label.attributes("title")).toBe("go test ./...");
		expect(label.text()).toBe("go test ./...");
		await w.setProps({ command: "" });
		expect(label.text()).toBe("command");
	});

	it("updates the badge in place when the command finishes", async () => {
		const w = mountRow({ running: true });
		expect(badge(w).attributes("data-status")).toBe("running");
		await w.setProps({ running: false, failed: true, exitCode: 1 });
		expect(badge(w).attributes("data-status")).toBe("failed");
		expect(badge(w).text()).toBe("failed · exit 1");
		expect(outputPre(w).text()).toBe("No output");
	});
});
