import { beforeEach, describe, expect, it, vi } from "vitest";

type Task = { name: string; enabled?: boolean };
type Settings = {
	config: { agents: { name: string; tasks: Task[] }[] } | null;
	fetchConfig: ReturnType<typeof vi.fn>;
};

const callTool = vi.fn();
const show = vi.fn();
const settings: Settings = { config: null, fetchConfig: vi.fn() };

vi.mock("./useMCP", () => ({ useMCP: () => ({ callTool }) }));
vi.mock("./useToasts", () => ({ useToasts: () => ({ show }) }));
vi.mock("../stores/settings", () => ({ useSettingsStore: () => settings }));

const { useTaskPause } = await import("./useTaskPause");

function task(name: string): Task | undefined {
	return settings.config?.agents
		.find((a) => a.name === "bot")
		?.tasks.find((t) => t.name === name);
}

describe("useTaskPause", () => {
	beforeEach(() => {
		callTool.mockReset();
		callTool.mockResolvedValue("");
		show.mockReset();
		settings.fetchConfig = vi.fn(async () => {});
		settings.config = {
			agents: [
				{
					name: "bot",
					tasks: [{ name: "daily", enabled: true }, { name: "weekly" }],
				},
			],
		};
	});

	it("pauses a task, flipping the store first and refetching the config", async () => {
		const { setTaskEnabled } = useTaskPause();
		let enabledDuringCall: boolean | undefined;
		callTool.mockImplementation(async () => {
			enabledDuringCall = task("daily")?.enabled;
			return "";
		});

		await expect(setTaskEnabled("bot", "daily", false)).resolves.toBe(true);

		expect(enabledDuringCall).toBe(false);
		expect(callTool).toHaveBeenCalledWith("task_update", {
			name: "bot/daily",
			enabled: false,
		});
		expect(settings.fetchConfig).toHaveBeenCalledOnce();
		expect(task("daily")?.enabled).toBe(false);
		expect(show).not.toHaveBeenCalled();
	});

	it("reports the task as pending only while its call is in flight", async () => {
		const { setTaskEnabled, isPending } = useTaskPause();
		let release!: () => void;
		callTool.mockImplementation(
			() => new Promise<void>((resolve) => (release = resolve)),
		);

		const done = setTaskEnabled("bot", "daily", false);
		expect(isPending("bot", "daily")).toBe(true);
		expect(isPending("bot", "weekly")).toBe(false);
		// Pending state is shared across callers of the composable.
		expect(useTaskPause().isPending("bot", "daily")).toBe(true);

		release();
		await done;
		expect(isPending("bot", "daily")).toBe(false);
	});

	it("ignores a second toggle while the first is still pending", async () => {
		const { setTaskEnabled } = useTaskPause();
		let release!: () => void;
		callTool.mockImplementation(
			() => new Promise<void>((resolve) => (release = resolve)),
		);

		const first = setTaskEnabled("bot", "daily", false);
		await expect(setTaskEnabled("bot", "daily", true)).resolves.toBe(false);
		expect(callTool).toHaveBeenCalledOnce();

		release();
		await expect(first).resolves.toBe(true);
	});

	it("restores the previous state and toasts the error when resuming fails", async () => {
		const daily = task("daily");
		if (daily) daily.enabled = false;
		callTool.mockRejectedValue(new Error("scheduler offline"));
		const { setTaskEnabled, isPending } = useTaskPause();

		await expect(setTaskEnabled("bot", "daily", true)).resolves.toBe(false);

		expect(task("daily")?.enabled).toBe(false);
		expect(settings.fetchConfig).not.toHaveBeenCalled();
		expect(show).toHaveBeenCalledWith(
			"Couldn't resume daily: scheduler offline",
			"error",
		);
		expect(isPending("bot", "daily")).toBe(false);
	});

	it("removes an enabled flag that was unset before a failed pause", async () => {
		callTool.mockRejectedValue("denied");
		const { setTaskEnabled } = useTaskPause();

		await expect(setTaskEnabled("bot", "weekly", false)).resolves.toBe(false);

		expect(task("weekly")).toEqual({ name: "weekly" });
		expect(show).toHaveBeenCalledWith("Couldn't pause weekly: denied", "error");
	});

	it("still calls the server for a task the store does not know", async () => {
		settings.config = null;
		const { setTaskEnabled } = useTaskPause();

		await expect(setTaskEnabled("ghost", "nightly", true)).resolves.toBe(true);
		expect(callTool).toHaveBeenCalledWith("task_update", {
			name: "ghost/nightly",
			enabled: true,
		});

		callTool.mockRejectedValue(new Error("not found"));
		await expect(setTaskEnabled("ghost", "nightly", false)).resolves.toBe(
			false,
		);
		expect(show).toHaveBeenCalledWith(
			"Couldn't pause nightly: not found",
			"error",
		);
	});
});
