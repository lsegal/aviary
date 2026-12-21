import { describe, expect, it } from "vitest";
import type { AgentChannel } from "../stores/settings";
import {
	setChannelType,
	signalAddressProblem,
	signalIdProblem,
} from "./channels";

describe("setChannelType", () => {
	it("clears the old type's connection fields and restores them on switching back", () => {
		const ch: AgentChannel = {
			type: "slack",
			id: "ws-bot",
			name: "alerts",
			url: "xapp-fake",
			token: "xoxb-fake-one",
			deliver_to: "C123",
			separate_top_level_sessions: true,
			model: "a/m",
		};

		setChannelType(ch, "signal");
		expect(ch).toEqual({ type: "signal", name: "alerts", model: "a/m" });

		ch.id = "+15551234567";
		ch.url = "127.0.0.1:7583";
		setChannelType(ch, "slack");
		expect(ch).toEqual({
			type: "slack",
			id: "ws-bot",
			name: "alerts",
			url: "xapp-fake",
			token: "xoxb-fake-one",
			deliver_to: "C123",
			separate_top_level_sessions: true,
			model: "a/m",
		});

		setChannelType(ch, "signal");
		expect(ch.id).toBe("+15551234567");
		expect(ch.url).toBe("127.0.0.1:7583");
		expect(ch.token).toBeUndefined();
	});

	it("leaves a channel alone when the type does not change", () => {
		const ch: AgentChannel = { type: "discord", id: "d1", token: "t" };
		setChannelType(ch, "discord");
		expect(ch).toEqual({ type: "discord", id: "d1", token: "t" });
	});
});

describe("signalIdProblem", () => {
	it.each(["", "  ", "+15551234567", " +442071838750 "])("accepts %j", (id) =>
		expect(signalIdProblem(id)).toBe(""),
	);
	it.each(["ws-bot", "15551234567", "+1555", "+0123456789"])("flags %j", (id) =>
		expect(signalIdProblem(id)).toMatch(/E\.164/),
	);
	it("accepts a missing ID", () => expect(signalIdProblem()).toBe(""));
});

describe("signalAddressProblem", () => {
	it.each(["", "127.0.0.1:7583", "localhost:7583", "[::1]:7583", "auth:addr"])(
		"accepts %j",
		(url) => expect(signalAddressProblem(url)).toBe(""),
	);
	it.each(["xapp-fake", "xoxb-1"])("flags the Slack token %j", (url) =>
		expect(signalAddressProblem(url)).toMatch(/Slack token/),
	);
	it.each([
		"localhost",
		"127.0.0.1:0",
		"127.0.0.1:70000",
		":7583",
		"http://localhost:8080",
	])("flags %j", (url) =>
		expect(signalAddressProblem(url)).toMatch(/host:port/),
	);
	it("accepts a missing address", () =>
		expect(signalAddressProblem()).toBe(""));
});
