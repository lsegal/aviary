// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import type { AutoUpdateStatus } from "../composables/useServerStatus";
import AutoUpdateError from "./AutoUpdateError.vue";

// #2169: the auto-update error explains why the last automatic update
// failed and offers Retry, or removing a stale git lock (#1049).

let wrapper: VueWrapper | null = null;

function mountError(props: { auto?: AutoUpdateStatus; disabled?: boolean }) {
	wrapper = mount(AutoUpdateError, { props });
	return wrapper;
}

function messageEl(w: VueWrapper) {
	return w.find('[data-testid="auto-update-error"] > div');
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("AutoUpdateError", () => {
	it("renders nothing without an auto-update status", () => {
		const w = mountError({});
		expect(w.find('[data-testid="auto-update-error"]').exists()).toBe(false);
	});

	it("renders nothing when the auto-update status has no error", () => {
		const w = mountError({ auto: { version: "1.2.3", state: "applying" } });
		expect(w.find('[data-testid="auto-update-error"]').exists()).toBe(false);
	});

	it("shows a generic failure with Retry for an unclassified error", async () => {
		const w = mountError({ auto: { error: "network unreachable" } });
		const msg = messageEl(w);
		expect(msg.text()).toBe("Auto update failed: network unreachable");
		expect(msg.classes()).toContain("text-red-700");
		expect(msg.attributes("title")).toBeUndefined();
		expect(w.find('[data-testid="auto-update-remove-lock"]').exists()).toBe(
			false,
		);

		const retry = w.find('[data-testid="auto-update-retry"]');
		expect(retry.text()).toBe("Retry");
		expect(retry.attributes("disabled")).toBeUndefined();
		await retry.trigger("click");
		expect(w.emitted("retry")).toHaveLength(1);
		expect(w.emitted("removeLock")).toBeUndefined();
	});

	it("reads lock contention as a deferral with the raw error as a tooltip", async () => {
		const error = "Unable to create '.git/index.lock': File exists.";
		const w = mountError({ auto: { error, code: "git-busy" } });
		const msg = messageEl(w);
		expect(msg.text()).toBe(
			"Update deferred: another git operation is running, retrying.",
		);
		expect(msg.classes()).toContain("text-yellow-900");
		expect(msg.classes()).not.toContain("text-red-700");
		expect(msg.attributes("title")).toBe(error);

		await w.find('[data-testid="auto-update-retry"]').trigger("click");
		expect(w.emitted("retry")).toHaveLength(1);
	});

	it("offers removing a stale lock instead of Retry", async () => {
		const error = "/repo/.git/index.lock exists";
		const w = mountError({ auto: { error, code: "git-stale-lock" } });
		const msg = messageEl(w);
		expect(msg.text()).toBe(
			`Update blocked: ${error}. No git command seems to be using it.`,
		);
		expect(msg.classes()).toContain("text-red-700");
		expect(msg.attributes("title")).toBe(error);
		expect(w.find('[data-testid="auto-update-retry"]').exists()).toBe(false);

		const remove = w.find('[data-testid="auto-update-remove-lock"]');
		expect(remove.text()).toBe("Remove stale lock and update");
		await remove.trigger("click");
		expect(w.emitted("removeLock")).toHaveLength(1);
		expect(w.emitted("retry")).toBeUndefined();
	});

	it("disables the action buttons while disabled", async () => {
		const w = mountError({ auto: { error: "boom" }, disabled: true });
		const retry = w.find('[data-testid="auto-update-retry"]');
		expect(retry.attributes("disabled")).toBeDefined();
		await retry.trigger("click");
		expect(w.emitted("retry")).toBeUndefined();

		await w.setProps({
			auto: { error: "lock", code: "git-stale-lock" },
			disabled: true,
		});
		const remove = w.find('[data-testid="auto-update-remove-lock"]');
		expect(remove.attributes("disabled")).toBeDefined();
		await remove.trigger("click");
		expect(w.emitted("removeLock")).toBeUndefined();
	});

	it("updates the message when the status changes", async () => {
		const w = mountError({ auto: { error: "first" } });
		expect(messageEl(w).text()).toBe("Auto update failed: first");
		await w.setProps({ auto: { error: "busy", code: "git-busy" } });
		expect(messageEl(w).text()).toContain("Update deferred");
		await w.setProps({ auto: {} });
		expect(w.find('[data-testid="auto-update-error"]').exists()).toBe(false);
	});
});
