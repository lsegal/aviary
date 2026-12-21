import { describe, expect, it } from "vitest";
import type { AgentChannel } from "../stores/settings";
import {
	allowFromError,
	firstChannelFieldError,
	groupChatHistoryError,
	setChannelType,
} from "./channelSettingsValidation";

describe("allowFromError", () => {
	it.each(["*", " +15551234567 ", "U1,U2"])("accepts %j", (from) => {
		expect(allowFromError({ from })).toBeNull();
	});

	it.each(["", "   "])("rejects %j", (from) => {
		expect(allowFromError({ from })).toContain("From is required");
	});
});

describe("groupChatHistoryError", () => {
	it.each([undefined, null, "", -1, 0, 1, 50])("accepts %j", (value) => {
		expect(groupChatHistoryError(value)).toBeNull();
	});

	it.each([2.5, -7, -1.5, Number.NaN])("rejects %j", (value) => {
		expect(groupChatHistoryError(value)).toBe(
			`Group chat history must be a whole number of at least -1, not ${value}.`,
		);
	});
});

describe("firstChannelFieldError", () => {
	it("returns null when every channel is valid", () => {
		expect(
			firstChannelFieldError([
				{
					name: "a",
					channels: [{ type: "slack", allow_from: [{ from: "*" }] }],
				},
				{ name: "b" },
			]),
		).toBeNull();
	});

	it("names the agent, channel and entry", () => {
		expect(
			firstChannelFieldError([
				{
					name: "a",
					channels: [
						{ type: "slack", id: "ok", allow_from: [{ from: "*" }] },
						{
							type: "signal",
							id: "+1",
							allow_from: [{ from: "*" }, { from: "" }],
						},
					],
				},
			]),
		).toMatch(/^a \/ \+1, Allow From entry 2: From is required/);
		expect(
			firstChannelFieldError([
				{ channels: [{ type: "discord", group_chat_history: -3 }] },
			]),
		).toBe(
			"Agent / discord: Group chat history must be a whole number of at least -1, not -3.",
		);
	});
});

describe("setChannelType", () => {
	it("clears the old type's fields and keeps shared ones", () => {
		const ch: AgentChannel = {
			type: "signal",
			name: "phone",
			id: "+15550001111",
			url: "127.0.0.1:7583",
			token: "auth:x",
			separate_top_level_sessions: true,
			deliver_to: "+15559998888",
			group_chat_history: 10,
		};
		setChannelType(ch, "slack");
		expect(ch).toEqual({
			type: "slack",
			name: "phone",
			deliver_to: "+15559998888",
			group_chat_history: 10,
		});
	});

	it("keeps fields when the type is unchanged or first set", () => {
		const ch: AgentChannel = { type: "slack", id: "w", url: "auth:a" };
		setChannelType(ch, "slack");
		expect(ch).toEqual({ type: "slack", id: "w", url: "auth:a" });
		const fresh: AgentChannel = { type: "", id: "w" };
		setChannelType(fresh, "discord");
		expect(fresh).toEqual({ type: "discord", id: "w" });
	});
});
