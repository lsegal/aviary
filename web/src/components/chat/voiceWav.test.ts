import { afterEach, describe, expect, it, vi } from "vitest";
import {
	decodeSpeech,
	downmix,
	encodeWAV,
	SPEECH_RATE,
	speechFromChannels,
	speechGain,
} from "./voiceWav";

function tone(seconds: number, amplitude: number): Float32Array {
	const out = new Float32Array(seconds * SPEECH_RATE);
	for (let i = 0; i < out.length; i++) {
		out[i] = amplitude * Math.sin((2 * Math.PI * 440 * i) / SPEECH_RATE);
	}
	return out;
}

/** Reads a WAV header and its 16-bit samples as 0..1 floats. */
async function readWAV(blob: Blob) {
	const view = new DataView(await blob.arrayBuffer());
	const text = (o: number, n: number) =>
		String.fromCharCode(
			...Array.from({ length: n }, (_, i) => view.getUint8(o + i)),
		);
	const size = view.getUint32(40, true);
	const samples = Array.from(
		{ length: size / 2 },
		(_, i) => view.getInt16(44 + i * 2, true) / 32767,
	);
	return {
		riff: text(0, 4),
		wave: text(8, 4),
		format: view.getUint16(20, true),
		channels: view.getUint16(22, true),
		rate: view.getUint32(24, true),
		bits: view.getUint16(34, true),
		samples,
		peak: samples.reduce((p, v) => Math.max(p, Math.abs(v)), 0),
	};
}

describe("downmix", () => {
	it("averages every channel", () => {
		const out = downmix([
			Float32Array.from([1, 0.5]),
			Float32Array.from([0, 0.5]),
		]);
		expect(Array.from(out)).toEqual([0.5, 0.5]);
	});

	it("returns no samples when there are no channels", () => {
		expect(downmix([])).toHaveLength(0);
	});

	it("keeps a mono recording as is", () => {
		expect(Array.from(downmix([Float32Array.from([0.25, -0.25])]))).toEqual([
			0.25, -0.25,
		]);
	});
});

describe("speechGain", () => {
	it("amplifies quiet speech, capped at 60 dB", () => {
		expect(speechGain(0.07)).toBeCloseTo(10);
		expect(speechGain(0.0001)).toBe(1000);
	});

	it("leaves loud audio and silence alone", () => {
		expect(speechGain(0.9)).toBe(1);
		expect(speechGain(0)).toBe(1);
	});
});

describe("encodeWAV", () => {
	it("writes 16 kHz mono 16-bit PCM", async () => {
		const wav = await readWAV(
			new Blob([encodeWAV(Float32Array.from([0, 1, -1, 2]), SPEECH_RATE)]),
		);
		expect(wav).toMatchObject({
			riff: "RIFF",
			wave: "WAVE",
			format: 1,
			channels: 1,
			rate: 16000,
			bits: 16,
		});
		// Out-of-range samples are clipped.
		expect(wav.samples).toEqual([0, 1, -1, 1]);
	});
});

describe("speechFromChannels", () => {
	it("keeps signal that is only on the left channel", async () => {
		const left = tone(1, 0.003);
		const speech = speechFromChannels([left, new Float32Array(left.length)]);
		expect(speech.peak).toBeCloseTo(0.003, 4);
		expect(speech.durationMs).toBe(1000);
		const wav = await readWAV(speech.wav);
		expect(speech.wav.type).toBe("audio/wav");
		expect(wav.channels).toBe(1);
		expect(wav.rate).toBe(16000);
		expect(wav.samples).toHaveLength(16000);
		// Halved by the average, then amplified for whisper.
		expect(wav.peak).toBeGreaterThan(0.6);
	});

	it("measures digital silence as silent", () => {
		const speech = speechFromChannels([new Float32Array(16000)]);
		expect(speech.peak).toBe(0);
	});
});

/** An AudioBuffer stand-in holding channels at rate. */
function audioBuffer(channels: Float32Array[], rate: number) {
	return {
		numberOfChannels: channels.length,
		sampleRate: rate,
		duration: (channels[0]?.length ?? 0) / rate,
		getChannelData: (i: number) => channels[i],
	} as unknown as AudioBuffer;
}

interface FakeOptions {
	/** What decodeAudioData resolves to, or an error it rejects with. */
	decoded: AudioBuffer | Error;
	/** What startRendering resolves to when the recording is resampled. */
	rendered?: AudioBuffer;
}

/** An OfflineAudioContext stand-in that records how decodeSpeech uses it. */
function fakeContext({ decoded, rendered }: FakeOptions) {
	const contexts: {
		args: [number, number, number];
		decodedBytes?: Uint8Array;
		source?: {
			buffer: AudioBuffer | null;
			connectedTo?: unknown;
			started: boolean;
		};
	}[] = [];
	class Ctx {
		destination = { kind: "destination" };
		private record: (typeof contexts)[number];
		constructor(channels: number, length: number, rate: number) {
			this.record = { args: [channels, length, rate] };
			contexts.push(this.record);
		}
		async decodeAudioData(data: ArrayBuffer) {
			this.record.decodedBytes = new Uint8Array(data);
			if (decoded instanceof Error) throw decoded;
			return decoded;
		}
		createBufferSource() {
			const record = this.record;
			const source = {
				buffer: null as AudioBuffer | null,
				connectedTo: undefined as unknown,
				started: false,
				connect(node: unknown) {
					this.connectedTo = node;
				},
				start() {
					this.started = true;
				},
			};
			record.source = source;
			return source;
		}
		async startRendering() {
			if (!rendered) throw new Error("unexpected resample");
			return rendered;
		}
	}
	return { Ctx, contexts };
}

describe("decodeSpeech", () => {
	afterEach(() => {
		vi.unstubAllGlobals();
		vi.restoreAllMocks();
	});

	const recording = new Blob([Uint8Array.from([1, 2, 3])], {
		type: "audio/webm",
	});

	it("returns null when the browser has no offline audio context", async () => {
		vi.stubGlobal("window", {});
		expect(await decodeSpeech(recording)).toBeNull();
	});

	it("decodes a 16 kHz recording into a 16 kHz context and encodes it", async () => {
		const left = tone(1, 0.003);
		const { Ctx, contexts } = fakeContext({
			decoded: audioBuffer([left, new Float32Array(left.length)], SPEECH_RATE),
		});
		vi.stubGlobal("window", { OfflineAudioContext: Ctx });

		const speech = await decodeSpeech(recording);

		expect(contexts).toHaveLength(1);
		expect(contexts[0].args).toEqual([1, 1, SPEECH_RATE]);
		expect(Array.from(contexts[0].decodedBytes ?? [])).toEqual([1, 2, 3]);
		expect(speech?.peak).toBeCloseTo(0.003, 4);
		expect(speech?.durationMs).toBe(1000);
		const wav = await readWAV(speech?.wav as Blob);
		expect(wav.rate).toBe(SPEECH_RATE);
		expect(wav.samples).toHaveLength(SPEECH_RATE);
		expect(wav.peak).toBeGreaterThan(0.6);
	});

	it("falls back to the prefixed WebKit context", async () => {
		const { Ctx, contexts } = fakeContext({
			decoded: audioBuffer([tone(1, 0.5)], SPEECH_RATE),
		});
		vi.stubGlobal("window", { webkitOfflineAudioContext: Ctx });

		const speech = await decodeSpeech(recording);

		expect(contexts).toHaveLength(1);
		expect(speech?.durationMs).toBe(1000);
		expect(speech?.peak).toBeCloseTo(0.5, 2);
	});

	it("resamples a recording the browser decoded at its own rate", async () => {
		// Half a second at 48 kHz, as Safari decodes regardless of the context.
		const native = audioBuffer(
			[new Float32Array(24000), new Float32Array(24000)],
			48000,
		);
		const resampled = audioBuffer(
			[tone(0.5, 0.25), new Float32Array(8000)],
			SPEECH_RATE,
		);
		const { Ctx, contexts } = fakeContext({
			decoded: native,
			rendered: resampled,
		});
		vi.stubGlobal("window", { OfflineAudioContext: Ctx });

		const speech = await decodeSpeech(recording);

		expect(contexts).toHaveLength(2);
		// Rendered into a 16 kHz context sized for the recording's duration.
		expect(contexts[1].args).toEqual([2, 8000, SPEECH_RATE]);
		expect(contexts[1].source).toMatchObject({
			buffer: native,
			connectedTo: { kind: "destination" },
			started: true,
		});
		// The resampled channels are used, not the native-rate ones.
		expect(speech?.durationMs).toBe(500);
		expect(speech?.peak).toBeCloseTo(0.25, 2);
		const wav = await readWAV(speech?.wav as Blob);
		expect(wav.samples).toHaveLength(8000);
	});

	it("renders at least one frame for an empty recording", async () => {
		const empty = audioBuffer([new Float32Array(0)], 44100);
		const { Ctx, contexts } = fakeContext({
			decoded: empty,
			rendered: audioBuffer([new Float32Array(1)], SPEECH_RATE),
		});
		vi.stubGlobal("window", { OfflineAudioContext: Ctx });

		const speech = await decodeSpeech(recording);

		expect(contexts[1].args).toEqual([1, 1, SPEECH_RATE]);
		expect(speech?.peak).toBe(0);
	});

	it("returns null when the browser can't decode the recording", async () => {
		const failure = new Error("EncodingError");
		const { Ctx } = fakeContext({ decoded: failure });
		vi.stubGlobal("window", { OfflineAudioContext: Ctx });
		const debug = vi.spyOn(console, "debug").mockImplementation(() => {});

		expect(await decodeSpeech(recording)).toBeNull();
		expect(debug).toHaveBeenCalledWith(
			"voice: couldn't decode the recording in the browser",
			failure,
		);
	});
});
