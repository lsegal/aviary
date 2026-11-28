import assert from "node:assert/strict";
import { test } from "node:test";
import { componentTestArgs } from "./component-tests.mjs";

test("with no selection, the tests changed since the merge base run", () => {
	assert.deepEqual(componentTestArgs({ args: [] }), { needsBase: true });
	assert.deepEqual(componentTestArgs({ args: ["--reporter", "dot"], since: "abc" }), {
		args: ["--changed", "abc", "--passWithNoTests", "--reporter", "dot"],
	});
});

test("--all runs every test", () => {
	assert.deepEqual(componentTestArgs({ args: ["--all", "--reporter=dot"] }), {
		args: ["--reporter=dot"],
	});
});

test("an explicit selection runs as given", () => {
	for (const args of [
		["--changed", "abc"],
		["--changed=abc"],
		["--related", "web/src/App.vue"],
		["web/src/scenarios/nav"],
		["--reporter=dot", "nav"],
	]) {
		assert.deepEqual(componentTestArgs({ args }), { args });
	}
});

test("an option's value is not read as a filter", () => {
	assert.deepEqual(componentTestArgs({ args: ["--reporter", "dot"] }), {
		needsBase: true,
	});
});
