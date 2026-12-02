// @vitest-environment happy-dom
import { flushPromises, mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import CodeLoopJobSelect from "./CodeLoopJobSelect.vue";
import { AppCombobox, type SelectOption } from "./ui/select";

// #2110: the Code Loop job picker lists issue jobs, Discussion jobs and
// schedules, warns about targets that are not jobs or no longer exist, and
// keeps the resume and reopen options when another job is picked.

const mcp = vi.hoisted(() => ({ callTool: vi.fn() }));

vi.mock("../composables/useMCP", () => ({
	useMCP: () => ({ callTool: mcp.callTool }),
}));

const listedJobs = [
	{
		target: "acme/widgets",
		number: 7,
		title: "Fix the parser",
		status: "active",
		state: "running",
		kind: "issue",
		repository: "acme/widgets",
	},
	{
		target: "acme/widgets",
		number: 12,
		title: "How do I deploy?",
		status: "complete",
		state: "done",
		kind: "discussion",
		repository: "acme/widgets",
	},
	{
		target: "acme/ops",
		number: 1700000000,
		title: "Nightly report",
		status: "waiting",
		state: "scheduled",
		kind: "schedule",
		repository: "acme/ops",
		recent_runs: [
			{ number: 1700000000, state: "done" },
			{ number: 1690000000, state: "done" },
		],
	},
];

let wrapper: VueWrapper | null = null;
let resolveList: ((text: string) => void) | null = null;

async function mountSelect(modelValue: string, ariaLabel?: string) {
	wrapper = mount(CodeLoopJobSelect, {
		props: ariaLabel ? { modelValue, ariaLabel } : { modelValue },
	});
	await flushPromises();
	return wrapper;
}

function combobox(w: VueWrapper) {
	return w.findComponent(AppCombobox);
}

// AppCombobox is generic, so its wrapper's props() is untyped.
function prop(w: VueWrapper, name: string): unknown {
	return (combobox(w).props() as Record<string, unknown>)[name];
}

function options(w: VueWrapper): SelectOption[] {
	return prop(w, "options") as SelectOption[];
}

function emitted(w: VueWrapper): string[] {
	return (w.emitted("update:modelValue") ?? []).map((e) => e[0] as string);
}

beforeEach(() => {
	resolveList = null;
	mcp.callTool
		.mockReset()
		.mockResolvedValue(JSON.stringify({ jobs: listedJobs }));
});

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
	resolveList?.("");
});

describe("CodeLoopJobSelect", () => {
	it("reloads the issue, Discussion and schedule jobs on mount", async () => {
		await mountSelect("");
		expect(mcp.callTool).toHaveBeenCalledWith("project_job_list", {
			kinds: ["issue", "discussion", "schedule"],
			limit: 1000,
		});
	});

	it("shows a loading placeholder until the jobs arrive", async () => {
		mcp.callTool.mockImplementation(
			() =>
				new Promise<string>((resolve) => {
					resolveList = resolve;
				}),
		);
		wrapper = mount(CodeLoopJobSelect, { props: { modelValue: "" } });
		await flushPromises();
		expect(prop(wrapper, "placeholder")).toBe("Loading Code Loop jobs…");

		resolveList?.(JSON.stringify({ jobs: listedJobs }));
		resolveList = null;
		await flushPromises();
		expect(prop(wrapper, "placeholder")).toBe("Choose a Code Loop job…");
	});

	it("lists every job grouped by project with its kind and status", async () => {
		const w = await mountSelect("");
		expect(options(w)).toEqual([
			{
				value: "codeloop:acme/widgets#7",
				label: "#7 Fix the parser",
				description: "active",
				group: "acme/widgets",
				keywords: "acme/widgets active running ",
			},
			{
				value: "codeloop:acme/widgets#12",
				label: "#12 How do I deploy?",
				description: "discussion · complete",
				group: "acme/widgets",
				keywords: "acme/widgets complete done discussion",
			},
			{
				value: "codeloop:acme/ops#1700000000",
				label: "Nightly report",
				description: "schedule · waiting",
				group: "acme/ops",
				keywords: "acme/ops waiting done schedule",
			},
		]);
	});

	it("uses the default aria label or the one it is given", async () => {
		const w = await mountSelect("");
		expect(prop(w, "ariaLabel")).toBe("Code Loop job");
		w.unmount();

		const labelled = await mountSelect("", "Send output to");
		expect(prop(labelled, "ariaLabel")).toBe("Send output to");
	});

	it("treats a bare prefix as no job picked", async () => {
		const w = await mountSelect("codeloop:");
		expect(prop(w, "modelValue")).toBe("");
		expect(prop(w, "invalid")).toBe(false);
		expect(w.find('[data-testid="codeloop-job-warning"]').exists()).toBe(false);
		expect(w.find('[data-testid="codeloop-resume"]').exists()).toBe(false);
	});

	it("selects the bare job and checks the options a target carries", async () => {
		const w = await mountSelect("codeloop:acme/widgets#7?resume");
		expect(prop(w, "modelValue")).toBe("codeloop:acme/widgets#7");
		const resume = w.get<HTMLInputElement>('[data-testid="codeloop-resume"]');
		const reopen = w.get<HTMLInputElement>('[data-testid="codeloop-reopen"]');
		expect(resume.element.checked).toBe(true);
		expect(reopen.element.checked).toBe(false);
		expect(w.find('[data-testid="codeloop-job-warning"]').exists()).toBe(false);
	});

	it("emits the target with an option toggled", async () => {
		const w = await mountSelect("codeloop:acme/widgets#7?resume");
		const reopen = w.get<HTMLInputElement>('[data-testid="codeloop-reopen"]');
		reopen.element.checked = true;
		await reopen.trigger("change");
		const resume = w.get<HTMLInputElement>('[data-testid="codeloop-resume"]');
		resume.element.checked = false;
		await resume.trigger("change");
		expect(emitted(w)).toEqual([
			"codeloop:acme/widgets#7?resume,reopen",
			"codeloop:acme/widgets#7",
		]);
	});

	it("keeps the picked options when another job is chosen", async () => {
		const w = await mountSelect("codeloop:acme/widgets#7?resume,reopen");
		combobox(w).vm.$emit("update:modelValue", "codeloop:acme/widgets#12");
		expect(emitted(w)).toEqual(["codeloop:acme/widgets#12?resume,reopen"]);
	});

	it("emits a chosen job without options when none was picked", async () => {
		const w = await mountSelect("");
		combobox(w).vm.$emit("update:modelValue", "codeloop:acme/widgets#7");
		expect(emitted(w)).toEqual(["codeloop:acme/widgets#7"]);
	});

	it("passes a value that is not a job target through unchanged", async () => {
		const w = await mountSelect("codeloop:acme/widgets#7");
		combobox(w).vm.$emit("update:modelValue", "");
		expect(emitted(w)).toEqual([""]);
	});

	it("hides resume and reopen for Discussion jobs and schedules", async () => {
		const discussion = await mountSelect("codeloop:acme/widgets#12");
		expect(discussion.find('[data-testid="codeloop-resume"]').exists()).toBe(
			false,
		);
		discussion.unmount();

		const schedule = await mountSelect("codeloop:acme/ops#1700000000");
		expect(schedule.find('[data-testid="codeloop-reopen"]').exists()).toBe(
			false,
		);
	});

	it("lists a target saved from an earlier schedule run under the schedule", async () => {
		const w = await mountSelect("codeloop:acme/ops#1690000000");
		expect(options(w)).toHaveLength(listedJobs.length + 1);
		expect(options(w).at(-1)).toEqual({
			value: "codeloop:acme/ops#1690000000",
			label: "Nightly report",
			description: "schedule · waiting",
			group: "acme/ops",
			keywords: "",
		});
		expect(w.find('[data-testid="codeloop-job-warning"]').exists()).toBe(false);
	});

	it("warns about and lists a job that no longer exists", async () => {
		const w = await mountSelect("codeloop:acme/widgets#99?reopen");
		const warning = w.get('[data-testid="codeloop-job-warning"]');
		expect(warning.attributes("role")).toBe("alert");
		expect(warning.text()).toBe(
			"acme/widgets#99 no longer exists; deliveries to it will fail.",
		);
		expect(prop(w, "invalid")).toBe(true);
		expect(options(w).at(-1)).toEqual({
			value: "codeloop:acme/widgets#99",
			label: "#99 (no longer exists)",
			description: "missing",
			group: "acme/widgets",
			keywords: "",
		});
		// An unknown job is assumed to be an issue job.
		expect(
			w.get<HTMLInputElement>('[data-testid="codeloop-reopen"]').element
				.checked,
		).toBe(true);
	});

	it("lists a picked job as missing once a reloaded list lacks it", async () => {
		mcp.callTool.mockResolvedValue(JSON.stringify({ jobs: [] }));
		const w = await mountSelect("codeloop:acme/widgets#99");
		expect(options(w)).toEqual([
			{
				value: "codeloop:acme/widgets#99",
				label: "#99 (no longer exists)",
				description: "missing",
				group: "acme/widgets",
				keywords: "",
			},
		]);
	});

	it("warns about a target that is not a Code Loop job", async () => {
		const w = await mountSelect("codeloop:acme/widgets");
		expect(w.get('[data-testid="codeloop-job-warning"]').text()).toBe(
			"This target is not a Code Loop job.",
		);
		expect(prop(w, "modelValue")).toBe("codeloop:acme/widgets");
		expect(w.find('[data-testid="codeloop-resume"]').exists()).toBe(false);
	});

	it("lists no jobs when the job list cannot be read", async () => {
		mcp.callTool.mockRejectedValue(new Error("offline"));
		const w = await mountSelect("");
		expect(options(w)).toEqual([]);
		expect(prop(w, "placeholder")).toBe("Choose a Code Loop job…");
	});
});
