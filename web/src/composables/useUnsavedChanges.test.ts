// @vitest-environment happy-dom
import { afterEach, describe, expect, it, vi } from "vitest";
import { type EffectScope, effectScope, nextTick, ref } from "vue";
import { createMemoryHistory, createRouter, type Router } from "vue-router";
import {
	answerLeavePrompt,
	askToLeave,
	hasUnsavedChanges,
	installUnsavedChanges,
	leavePrompt,
	useUnsavedChanges,
} from "./useUnsavedChanges";

const Blank = { render: () => null };

// Every scope a test opens; editors and watchers registered inside are
// dropped when it stops, so module state never leaks between tests.
const editorScopes: EffectScope[] = [];
const installScopes: EffectScope[] = [];
function inScope<T>(fn: () => T, scopes = editorScopes): T {
	const scope = effectScope();
	scopes.push(scope);
	return scope.run(fn) as T;
}

afterEach(async () => {
	answerLeavePrompt(false);
	// Drop editors first so the installed watcher removes its unload hook.
	for (const scope of editorScopes.splice(0)) scope.stop();
	await nextTick();
	for (const scope of installScopes.splice(0)) scope.stop();
});

async function makeRouter(): Promise<Router> {
	const router = createRouter({
		history: createMemoryHistory(),
		routes: [
			{ path: "/a", component: Blank },
			{ path: "/b", component: Blank },
		],
	});
	inScope(() => installUnsavedChanges(router), installScopes);
	await router.push("/a");
	return router;
}

// Starts a navigation and waits until the guard has opened the prompt.
async function pushUntilPrompt(router: Router, to: string) {
	const done = router.push(to);
	await vi.waitFor(() => expect(leavePrompt.value).not.toBeNull());
	return { done };
}

describe("useUnsavedChanges", () => {
	it("tracks the editor's dirty flag until its scope stops", () => {
		const dirty = ref(false);
		const scope = effectScope();
		scope.run(() => useUnsavedChanges(dirty));
		expect(hasUnsavedChanges.value).toBe(false);
		dirty.value = true;
		expect(hasUnsavedChanges.value).toBe(true);
		scope.stop();
		expect(hasUnsavedChanges.value).toBe(false);
	});
});

describe("askToLeave", () => {
	it("resolves with the answer to the prompt", async () => {
		const leaving = askToLeave();
		expect(leavePrompt.value).not.toBeNull();
		answerLeavePrompt(true);
		expect(leavePrompt.value).toBeNull();
		await expect(leaving).resolves.toBe(true);
	});

	it("makes an older prompt stay when a newer one replaces it", async () => {
		const first = askToLeave();
		const second = askToLeave();
		await expect(first).resolves.toBe(false);
		answerLeavePrompt(true);
		await expect(second).resolves.toBe(true);
	});
});

describe("installUnsavedChanges", () => {
	it("lets navigation through when nothing is dirty", async () => {
		const router = await makeRouter();
		inScope(() => useUnsavedChanges(false));
		await router.push("/b");
		expect(leavePrompt.value).toBeNull();
		expect(router.currentRoute.value.path).toBe("/b");
	});

	it("stays when the user answers Stay to a dirty editor", async () => {
		const router = await makeRouter();
		inScope(() => useUnsavedChanges(() => true));
		const { done } = await pushUntilPrompt(router, "/b");
		answerLeavePrompt(false);
		await done;
		expect(router.currentRoute.value.path).toBe("/a");
	});

	it("leaves when the user answers Leave to a dirty editor", async () => {
		const router = await makeRouter();
		inScope(() => useUnsavedChanges(true));
		const { done } = await pushUntilPrompt(router, "/b");
		answerLeavePrompt(true);
		await done;
		expect(router.currentRoute.value.path).toBe("/b");
	});

	it("does not ask when the path stays the same", async () => {
		const router = await makeRouter();
		inScope(() => useUnsavedChanges(true));
		await router.push("/a?tab=2");
		expect(leavePrompt.value).toBeNull();
		expect(router.currentRoute.value.fullPath).toBe("/a?tab=2");
	});

	it("does not ask when keeps says the edits survive", async () => {
		const router = await makeRouter();
		const keeps = vi.fn(() => true);
		inScope(() => useUnsavedChanges(true, { keeps }));
		await router.push("/b");
		expect(leavePrompt.value).toBeNull();
		expect(router.currentRoute.value.path).toBe("/b");
		expect(keeps).toHaveBeenCalledWith(
			expect.objectContaining({ path: "/b" }),
			expect.objectContaining({ path: "/a" }),
		);
	});

	it("blocks unload only while something is dirty", async () => {
		await makeRouter();
		const dirty = ref(false);
		inScope(() => useUnsavedChanges(dirty));

		const unload = () => {
			const e = new Event("beforeunload", {
				cancelable: true,
			}) as BeforeUnloadEvent;
			window.dispatchEvent(e);
			return e;
		};

		expect(unload().defaultPrevented).toBe(false);

		dirty.value = true;
		await nextTick();
		const blocked = unload();
		expect(blocked.defaultPrevented).toBe(true);
		expect(blocked.returnValue).toBe("");

		dirty.value = false;
		await nextTick();
		expect(unload().defaultPrevented).toBe(false);
	});
});
