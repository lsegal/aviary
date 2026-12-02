// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

type Module = typeof import("./notificationSounds");

interface FakeParam {
	value: number;
	setValueAtTime: ReturnType<typeof vi.fn>;
	exponentialRampToValueAtTime: ReturnType<typeof vi.fn>;
}

interface FakeNode {
	kind: "gain" | "oscillator";
	connect: ReturnType<typeof vi.fn>;
}

interface FakeGain extends FakeNode {
	kind: "gain";
	gain: FakeParam;
}

interface FakeOscillator extends FakeNode {
	kind: "oscillator";
	type: OscillatorType;
	frequency: { value: number };
	start: ReturnType<typeof vi.fn>;
	stop: ReturnType<typeof vi.fn>;
}

function param(): FakeParam {
	return {
		value: 1,
		setValueAtTime: vi.fn(),
		exponentialRampToValueAtTime: vi.fn(),
	};
}

class FakeAudioContext {
	static instances: FakeAudioContext[] = [];
	state: AudioContextState = "running";
	currentTime = 2;
	destination = { kind: "destination" };
	gains: FakeGain[] = [];
	oscillators: FakeOscillator[] = [];
	resume = vi.fn(() => Promise.resolve());

	constructor() {
		FakeAudioContext.instances.push(this);
	}

	createGain(): FakeGain {
		const node: FakeGain = {
			kind: "gain",
			gain: param(),
			connect: vi.fn((target: unknown) => target),
		};
		this.gains.push(node);
		return node;
	}

	createOscillator(): FakeOscillator {
		const node: FakeOscillator = {
			kind: "oscillator",
			type: "sine",
			frequency: { value: 0 },
			connect: vi.fn((target: unknown) => target),
			start: vi.fn(),
			stop: vi.fn(),
		};
		this.oscillators.push(node);
		return node;
	}
}

async function load(): Promise<Module> {
	vi.resetModules();
	return import("./notificationSounds");
}

beforeEach(() => {
	FakeAudioContext.instances = [];
});

afterEach(() => {
	vi.unstubAllGlobals();
	vi.restoreAllMocks();
});

describe("soundLength", () => {
	it("returns the end of the latest tone", async () => {
		const { soundLength } = await load();
		expect(soundLength("chime")).toBeCloseTo(0.82);
		expect(soundLength("bell")).toBeCloseTo(1.2);
		expect(soundLength("ping")).toBeCloseTo(0.3);
		expect(soundLength("pop")).toBeCloseTo(0.09);
		expect(soundLength("marimba")).toBeCloseTo(0.55);
		expect(soundLength("alert")).toBeCloseTo(0.62);
	});

	it("returns 0 for an unknown sound", async () => {
		const { soundLength } = await load();
		expect(soundLength("nope")).toBe(0);
	});
});

describe("playSound", () => {
	it("refuses unknown sounds and non-positive volumes", async () => {
		vi.stubGlobal("AudioContext", FakeAudioContext);
		const { playSound } = await load();
		expect(playSound("nope", 50)).toBe(false);
		expect(playSound("chime", 0)).toBe(false);
		expect(playSound("chime", -5)).toBe(false);
		expect(FakeAudioContext.instances).toHaveLength(0);
	});

	it("returns false when the browser has no Web Audio", async () => {
		vi.stubGlobal("AudioContext", undefined);
		vi.stubGlobal("webkitAudioContext", undefined);
		const { playSound } = await load();
		expect(playSound("chime", 50)).toBe(false);
	});

	it("schedules every tone of the sound through a master gain", async () => {
		vi.stubGlobal("AudioContext", FakeAudioContext);
		const { playSound } = await load();

		expect(playSound("alert", 50)).toBe(true);

		const [ctx] = FakeAudioContext.instances;
		expect(ctx.resume).not.toHaveBeenCalled();
		const [master, ...envs] = ctx.gains;
		expect(master.gain.value).toBeCloseTo(0.2);
		expect(master.connect).toHaveBeenCalledWith(ctx.destination);

		expect(ctx.oscillators.map((o) => [o.type, o.frequency.value])).toEqual([
			["square", 988],
			["square", 988],
			["square", 1319],
		]);
		const start = ctx.currentTime + 0.01;
		const offsets = [0, 0.2, 0.4];
		const lengths = [0.14, 0.14, 0.22];
		ctx.oscillators.forEach((osc, i) => {
			const t0 = start + offsets[i];
			const env = envs[i];
			expect(osc.connect).toHaveBeenCalledWith(env);
			expect(env.connect).toHaveBeenCalledWith(master);
			expect(env.gain.setValueAtTime).toHaveBeenCalledWith(0.0001, t0);
			expect(env.gain.exponentialRampToValueAtTime).toHaveBeenNthCalledWith(
				1,
				0.5,
				t0 + 0.01,
			);
			expect(env.gain.exponentialRampToValueAtTime).toHaveBeenNthCalledWith(
				2,
				0.0001,
				t0 + lengths[i],
			);
			expect(osc.start).toHaveBeenCalledWith(t0);
			expect(osc.stop).toHaveBeenCalledWith(t0 + lengths[i] + 0.05);
		});
	});

	it("defaults to sine tones at full peak and clamps volume to 100", async () => {
		vi.stubGlobal("AudioContext", FakeAudioContext);
		const { playSound } = await load();

		expect(playSound("ping", 250)).toBe(true);

		const [ctx] = FakeAudioContext.instances;
		const [master, env] = ctx.gains;
		expect(master.gain.value).toBeCloseTo(0.4);
		expect(ctx.oscillators[0].type).toBe("sine");
		expect(ctx.oscillators[0].frequency.value).toBe(1568);
		expect(env.gain.exponentialRampToValueAtTime).toHaveBeenNthCalledWith(
			1,
			1,
			ctx.currentTime + 0.01 + 0.01,
		);
	});

	it("reuses one audio context and resumes it when suspended", async () => {
		vi.stubGlobal("AudioContext", FakeAudioContext);
		const { playSound } = await load();

		expect(playSound("pop", 30)).toBe(true);
		const [ctx] = FakeAudioContext.instances;
		ctx.state = "suspended";
		expect(playSound("chime", 30)).toBe(true);

		expect(FakeAudioContext.instances).toHaveLength(1);
		expect(ctx.resume).toHaveBeenCalledTimes(1);
		expect(ctx.oscillators).toHaveLength(3);
	});

	it("falls back to the prefixed webkitAudioContext", async () => {
		vi.stubGlobal("AudioContext", undefined);
		vi.stubGlobal("webkitAudioContext", FakeAudioContext);
		const { playSound } = await load();

		expect(playSound("marimba", 100)).toBe(true);
		expect(FakeAudioContext.instances).toHaveLength(1);
		expect(
			FakeAudioContext.instances[0].oscillators.map((o) => o.type),
		).toEqual(["triangle", "triangle", "triangle"]);
	});

	it("returns false when Web Audio throws", async () => {
		vi.stubGlobal(
			"AudioContext",
			class {
				constructor() {
					throw new Error("not allowed");
				}
			},
		);
		const { playSound } = await load();
		expect(playSound("bell", 50)).toBe(false);
	});
});
