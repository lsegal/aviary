// @vitest-environment happy-dom
import { mount, type VueWrapper } from "@vue/test-utils";
import { afterEach, describe, expect, it } from "vitest";
import { ACCENTS, SYSTEM_PAGES, WATCH_IDENTITY } from "../lib/systemNav";
import SystemPageIcon from "./SystemPageIcon.vue";

// #2006: a System page's icon renders nothing for an unknown key, the bare
// icon in its accent for navigation, or a soft tile for cards and headers.

let wrapper: VueWrapper | null = null;

function mountIcon(props: {
	pageKey: string;
	tile?: boolean;
	compactOnMobile?: boolean;
}) {
	wrapper = mount(SystemPageIcon, { props });
	return wrapper;
}

function page(key: string) {
	const found = SYSTEM_PAGES.find((p) => p.key === key);
	if (!found) throw new Error(`no System page ${key}`);
	return found;
}

afterEach(() => {
	wrapper?.unmount();
	wrapper = null;
});

describe("SystemPageIcon", () => {
	it("renders nothing for an unknown page key", () => {
		const w = mountIcon({ pageKey: "nope", tile: true });
		expect(w.find('[data-testid="system-page-icon"]').exists()).toBe(false);
		expect(w.find("svg").exists()).toBe(false);
	});

	it("renders the bare icon in the page's accent without a tile", () => {
		const usage = page("usage");
		const w = mountIcon({ pageKey: "usage" });
		const root = w.get('[data-testid="system-page-icon"]');
		expect(root.attributes("aria-hidden")).toBe("true");
		expect(root.classes()).toEqual(["inline-flex", "shrink-0"]);
		for (const cls of usage.tileClass.split(" ")) {
			expect(root.classes()).not.toContain(cls);
		}
		const icon = root.get("svg");
		expect(icon.classes()).toEqual(
			expect.arrayContaining([
				"h-full",
				"w-full",
				...usage.iconClass.split(" "),
			]),
		);
		expect(w.findComponent(usage.icon).exists()).toBe(true);
	});

	it("renders the tile with the page's tileClass at full size", () => {
		const tools = page("tools");
		const w = mountIcon({ pageKey: "tools", tile: true });
		const root = w.get('[data-testid="system-page-icon"]');
		expect(root.attributes("aria-hidden")).toBe("true");
		expect(root.classes()).toEqual(
			expect.arrayContaining([
				"rounded-lg",
				"h-9",
				"w-9",
				...ACCENTS.amber.tileClass.split(" "),
			]),
		);
		expect(root.classes()).not.toContain("h-7");
		const icon = root.get("svg");
		expect(icon.classes()).toEqual(
			expect.arrayContaining(["h-5", "w-5", ...tools.iconClass.split(" ")]),
		);
		expect(icon.classes()).not.toContain("h-4");
		expect(icon.classes()).not.toContain("h-full");
		expect(w.findComponent(tools.icon).exists()).toBe(true);
	});

	it("shrinks the tile and icon below sm with compactOnMobile", () => {
		const w = mountIcon({
			pageKey: "skills",
			tile: true,
			compactOnMobile: true,
		});
		const root = w.get('[data-testid="system-page-icon"]');
		expect(root.classes()).toEqual(
			expect.arrayContaining(["h-7", "w-7", "sm:h-9", "sm:w-9"]),
		);
		expect(root.classes()).not.toContain("h-9");
		const icon = root.get("svg");
		expect(icon.classes()).toEqual(
			expect.arrayContaining(["h-4", "w-4", "sm:h-5", "sm:w-5"]),
		);
		expect(icon.classes()).not.toContain("h-5");
	});

	it("ignores compactOnMobile without a tile", () => {
		const w = mountIcon({ pageKey: "logs", compactOnMobile: true });
		const root = w.get('[data-testid="system-page-icon"]');
		expect(root.classes()).toEqual(["inline-flex", "shrink-0"]);
		expect(root.get("svg").classes()).toContain("h-full");
	});

	it("uses the generic watch identity for runtime watch keys", () => {
		const w = mountIcon({ pageKey: "watch:discord", tile: true });
		const root = w.get('[data-testid="system-page-icon"]');
		expect(root.classes()).toEqual(
			expect.arrayContaining(WATCH_IDENTITY.tileClass.split(" ")),
		);
		expect(w.findComponent(WATCH_IDENTITY.icon).exists()).toBe(true);
	});

	it("follows a pageKey change to another page or to nothing", async () => {
		const w = mountIcon({ pageKey: "models", tile: true });
		expect(w.get('[data-testid="system-page-icon"]').classes()).toEqual(
			expect.arrayContaining(ACCENTS.indigo.tileClass.split(" ")),
		);
		await w.setProps({ pageKey: "daemons" });
		const root = w.get('[data-testid="system-page-icon"]');
		expect(root.classes()).toEqual(
			expect.arrayContaining(ACCENTS.emerald.tileClass.split(" ")),
		);
		expect(root.classes()).not.toContain("bg-indigo-50");
		await w.setProps({ pageKey: "missing" });
		expect(w.find('[data-testid="system-page-icon"]').exists()).toBe(false);
	});
});
