package transcribe

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/store"
)

func useTempDataDir(t *testing.T) {
	t.Helper()
	store.SetDataDir(t.TempDir())
	t.Cleanup(func() { store.SetDataDir("") })
}

// stubPath makes lookPath find only the given names.
func stubPath(t *testing.T, found ...string) {
	t.Helper()
	orig := lookPath
	lookPath = func(name string) (string, error) {
		if slices.Contains(found, name) {
			return "/usr/bin/" + name, nil
		}
		return "", errors.New("not found")
	}
	t.Cleanup(func() { lookPath = orig })
}

func writeModel(t *testing.T, model string) {
	t.Helper()
	path := ModelPath(model)
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("ggml"), 0o600))
}

func readyStatus() Status {
	return Status{
		Whisper: Binary{Name: "whisper-cli", Installed: true, Path: "/bin/whisper-cli"},
		FFmpeg:  Binary{Name: "ffmpeg", Installed: true, Path: "/bin/ffmpeg"},
		Model:   Model{Name: "base.en", Downloaded: true, Path: "/models/ggml-base.en.bin"},
	}
}

// writeWAV writes 16 kHz 16-bit PCM WAV with one channel per argument, with
// a LIST chunk before the data chunk as ffmpeg writes it.
func writeWAV(t *testing.T, path string, channels ...[]int16) {
	t.Helper()
	var samples []int16
	for i := range channels[0] {
		for _, ch := range channels {
			samples = append(samples, ch[i])
		}
	}
	n := len(channels)
	list := []byte("LIST\x04\x00\x00\x00INFO")
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(4+24+len(list)+8+2*len(samples)))
	buf.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(1), uint16(n), uint32(16000), uint32(32000 * n), uint16(2 * n), uint16(16)} {
		_ = binary.Write(&buf, binary.LittleEndian, v)
	}
	buf.Write(list)
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(2*len(samples)))
	_ = binary.Write(&buf, binary.LittleEndian, samples)
	require.NoError(t, os.WriteFile(path, buf.Bytes(), 0o600))
}

// readWAV returns the samples of a mono 16-bit WAV file.
func readWAV(t *testing.T, path string) []float64 {
	t.Helper()
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	channels, err := decodeWAV(data)
	require.NoError(t, err)
	require.Len(t, channels, 1)
	return channels[0]
}

// peakDBFS is the PeakDBFS Local reports for a peak amplitude.
func peakDBFS(amplitude float64) *float64 {
	db := roundDB(dBFS(amplitude))
	return &db
}

// tone is d of a 440 Hz sine at amplitude (0..1 of full scale).
func tone(d time.Duration, amplitude float64) []int16 {
	out := make([]int16, int(d*16000/time.Second))
	for i := range out {
		out[i] = int16(amplitude * 32767 * math.Sin(2*math.Pi*440*float64(i)/16000))
	}
	return out
}

// fakeTools stands in for ffmpeg and whisper-cli: ffmpeg writes channels as
// 16 kHz WAV, whisper-cli writes whisperJSON as its output and records the
// audio it was given in heard.
func fakeTools(t *testing.T, calls *[][]string, channels [][]int16, whisperJSON string, heard ...*[]float64) runFunc {
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		*calls = append(*calls, append([]string{name}, args...))
		switch name {
		case "/bin/ffmpeg":
			writeWAV(t, args[len(args)-1], channels...)
			return nil, nil
		case "/bin/whisper-cli":
			prefix := args[slices.Index(args, "-of")+1]
			for _, h := range heard {
				*h = readWAV(t, args[slices.Index(args, "-f")+1])
			}
			return nil, os.WriteFile(prefix+".json", []byte(whisperJSON), 0o600)
		}
		t.Fatalf("unexpected command %s", name)
		return nil, nil
	}
}

const helloWorldJSON = `{"result":{"language":"en"},"transcription":[{"text":" Hello"},{"text":" world. "}]}`

func TestLocal_ConvertsWithFFmpegThenRunsWhisper(t *testing.T) {
	for _, input := range []string{"note.ogg", "note.opus", "clip.m4a", "clip.aac", "rec.webm", "song.mp3", "raw.wav"} {
		t.Run(input, func(t *testing.T) {
			var calls [][]string
			l := &Local{Model: "base.en", Resolve: readyStatus, run: fakeTools(t, &calls, [][]int16{tone(12*time.Second, 0.5)}, helloWorldJSON)}
			got, err := l.Transcribe(context.Background(), "/in/"+input, Options{Language: "de"})
			require.NoError(t, err)
			assert.Equal(t, Transcript{Text: "Hello world.", Language: "en", Duration: 12 * time.Second, PeakDBFS: peakDBFS(0.5)}, got)

			require.Len(t, calls, 2)
			ffmpeg, whisper := calls[0], calls[1]
			assert.Equal(t, "/bin/ffmpeg", ffmpeg[0])
			assert.Equal(t, "/in/"+input, ffmpeg[slices.Index(ffmpeg, "-i")+1])
			assert.Equal(t, "16000", ffmpeg[slices.Index(ffmpeg, "-ar")+1])
			assert.NotContains(t, ffmpeg, "-ac", "every channel should reach prepareSpeech")
			assert.Equal(t, "/bin/whisper-cli", whisper[0])
			assert.Equal(t, "/models/ggml-base.en.bin", whisper[slices.Index(whisper, "-m")+1])
			assert.Equal(t, filepath.Dir(ffmpeg[len(ffmpeg)-1]), filepath.Dir(whisper[slices.Index(whisper, "-f")+1]))
			assert.Equal(t, "de", whisper[slices.Index(whisper, "-l")+1])
		})
	}
}

func TestLocal_SilentOrShortAudioIsNoSpeech(t *testing.T) {
	for name, tc := range map[string]struct {
		samples  []int16
		noSignal bool
	}{
		"silent":     {make([]int16, 9*16000), true},
		"faint hiss": {tone(9*time.Second, 0.0008), true},
		"too short":  {tone(300*time.Millisecond, 0.5), false},
		"empty":      {nil, true},
	} {
		samples := tc.samples
		t.Run(name, func(t *testing.T) {
			var calls [][]string
			l := &Local{Model: "base.en", Resolve: readyStatus, run: fakeTools(t, &calls, [][]int16{samples}, `{"transcription":[{"text":" you"}]}`)}
			got, err := l.Transcribe(context.Background(), "/in/rec.webm", Options{})
			require.NoError(t, err)
			assert.True(t, got.NoSpeech)
			assert.Equal(t, tc.noSignal, got.NoSignal, "only a near-zero peak is no signal")
			require.NotNil(t, got.PeakDBFS)
			assert.Empty(t, got.Text)
			require.Len(t, calls, 1, "whisper-cli should not run on silence")
		})
	}
}

func TestLocal_WhisperSilenceHallucinationIsNoSpeech(t *testing.T) {
	for _, text := range []string{" you", " You.", " Thank you.", "[BLANK_AUDIO]", " Thanks for watching!"} {
		t.Run(text, func(t *testing.T) {
			var calls [][]string
			out := `{"result":{"language":"en"},"transcription":[{"text":` + strconv.Quote(text) + `}]}`
			l := &Local{Model: "base.en", Resolve: readyStatus, run: fakeTools(t, &calls, [][]int16{tone(9*time.Second, 0.3)}, out)}
			got, err := l.Transcribe(context.Background(), "/in/rec.webm", Options{})
			require.NoError(t, err)
			// Sound with no recognizable words is not a silent microphone.
			assert.Equal(t, Transcript{Language: "en", Duration: 9 * time.Second, NoSpeech: true, PeakDBFS: peakDBFS(0.3)}, got)
		})
	}
}

func TestLocal_KeepsRealSpeechAroundNonSpeechMarkers(t *testing.T) {
	var calls [][]string
	out := `{"result":{"language":"en"},"transcription":[{"text":" [BLANK_AUDIO]"},{"text":" Thank you,"},{"text":" see you soon."},{"text":" (music)"}]}`
	l := &Local{Model: "base.en", Resolve: readyStatus, run: fakeTools(t, &calls, [][]int16{tone(4*time.Second, 0.3)}, out)}
	got, err := l.Transcribe(context.Background(), "/in/rec.webm", Options{})
	require.NoError(t, err)
	assert.Equal(t, Transcript{Text: "Thank you, see you soon.", Language: "en", Duration: 4 * time.Second, PeakDBFS: peakDBFS(0.3)}, got)
}

func TestLocal_TranscribesStereoWithSpeechOnOneChannel(t *testing.T) {
	speech := tone(3*time.Second, 0.4)
	for name, channels := range map[string][][]int16{
		"left only":    {speech, make([]int16, len(speech))},
		"right only":   {make([]int16, len(speech)), speech},
		"out of phase": {speech, invert(speech)},
		"multichannel": {make([]int16, len(speech)), make([]int16, len(speech)), speech, make([]int16, len(speech))},
	} {
		t.Run(name, func(t *testing.T) {
			var calls [][]string
			var heard []float64
			l := &Local{Model: "base.en", Resolve: readyStatus, run: fakeTools(t, &calls, channels, helloWorldJSON, &heard)}
			got, err := l.Transcribe(context.Background(), "/in/rec.webm", Options{})
			require.NoError(t, err)
			assert.Equal(t, "Hello world.", got.Text)
			assert.False(t, got.NoSignal)
			assert.Equal(t, peakDBFS(0.4), got.PeakDBFS, "the peak is measured across every channel")
			require.Len(t, calls, 2)
			peak, _ := measure(heard)
			assert.InDelta(t, speechPeak, peak, 0.01, "whisper should hear the speech channel at full level")
		})
	}
}

func TestLocal_AmplifiesLowLevelSpeech(t *testing.T) {
	var calls [][]string
	var heard []float64
	// About -50 dBFS: quiet speech from a low-gain audio interface.
	l := &Local{Model: "base.en", Resolve: readyStatus, run: fakeTools(t, &calls, [][]int16{tone(3*time.Second, 0.003)}, helloWorldJSON, &heard)}
	got, err := l.Transcribe(context.Background(), "/in/rec.webm", Options{})
	require.NoError(t, err)
	assert.False(t, got.NoSpeech)
	assert.Equal(t, "Hello world.", got.Text)
	require.Len(t, calls, 2)
	peak, _ := measure(heard)
	assert.InDelta(t, speechPeak, peak, 0.02)
}

func TestLocal_LeavesLoudSpeechUnchanged(t *testing.T) {
	var calls [][]string
	var heard []float64
	l := &Local{Model: "base.en", Resolve: readyStatus, run: fakeTools(t, &calls, [][]int16{tone(3*time.Second, 0.9)}, helloWorldJSON, &heard)}
	_, err := l.Transcribe(context.Background(), "/in/rec.webm", Options{})
	require.NoError(t, err)
	peak, _ := measure(heard)
	assert.InDelta(t, 0.9, peak, 0.01)
}

func invert(samples []int16) []int16 {
	out := make([]int16, len(samples))
	for i, v := range samples {
		out[i] = -v
	}
	return out
}

func TestPrepareSpeech(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.wav"), filepath.Join(dir, "out.wav")
	writeWAV(t, in, tone(2*time.Second, 0.05), tone(2*time.Second, 0.5))
	level, err := prepareSpeech(in, out)
	require.NoError(t, err)
	assert.Equal(t, 2*time.Second, level.Duration)
	assert.Equal(t, 2, level.Channels)
	assert.Equal(t, 1, level.Channel)
	assert.InDelta(t, 0.5, level.Peak, 0.01)
	assert.InDelta(t, 0.5/math.Sqrt2, level.RMS, 0.01)
	assert.InDelta(t, speechPeak/0.5, level.Gain, 0.01)
	assert.InDelta(t, 0.5, level.MaxPeak, 0.01)
	assert.InDeltaSlice(t, []float64{0.05, 0.5}, level.ChannelPeaks, 0.01)
	assert.InDeltaSlice(t, []float64{0.05 / math.Sqrt2, 0.5 / math.Sqrt2}, level.ChannelRMS, 0.01)
	assert.Len(t, readWAV(t, out), 2*16000)

	require.NoError(t, os.WriteFile(in, []byte("not audio"), 0o600))
	_, err = prepareSpeech(in, out)
	assert.Error(t, err)
}

func TestPrepareSpeech_SilenceWritesNothing(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.wav"), filepath.Join(dir, "out.wav")
	writeWAV(t, in, make([]int16, 16000), make([]int16, 16000))
	level, err := prepareSpeech(in, out)
	require.NoError(t, err)
	assert.Equal(t, "recording is silent", level.silent())
	assert.True(t, level.noSignal())
	assert.NoFileExists(t, out)
}

func TestDecodeWAV_Float32(t *testing.T) {
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(4+24+8+16))
	buf.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(3), uint16(2), uint32(16000), uint32(128000), uint16(8), uint16(32)} {
		_ = binary.Write(&buf, binary.LittleEndian, v)
	}
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(16))
	_ = binary.Write(&buf, binary.LittleEndian, []float32{0.25, -0.5, 0.0001, 1})
	channels, err := decodeWAV(buf.Bytes())
	require.NoError(t, err)
	require.Len(t, channels, 2)
	assert.InDeltaSlice(t, []float64{0.25, 0.0001}, channels[0], 1e-6)
	assert.InDeltaSlice(t, []float64{-0.5, 1}, channels[1], 1e-6)
}

func TestLocal_DefaultsLanguageToAuto(t *testing.T) {
	assert.Equal(t, "auto", whisperArgs("m", "w", "p", "")[5])
}

func TestLocal_MissingToolsReturnsUnavailable(t *testing.T) {
	st := Status{Whisper: Binary{Name: "whisper-cli"}, FFmpeg: Binary{Name: "ffmpeg"}, Model: Model{Name: "base.en"}}
	l := &Local{Resolve: func() Status { return st }, run: func(context.Context, string, ...string) ([]byte, error) {
		t.Fatal("nothing should run")
		return nil, nil
	}}
	_, err := l.Transcribe(context.Background(), "/in/a.ogg", Options{})
	require.ErrorIs(t, err, ErrEngineUnavailable)
	var unavailable *UnavailableError
	require.ErrorAs(t, err, &unavailable)
	assert.Equal(t, []string{"whisper-cli", "whisper model base.en", "ffmpeg"}, unavailable.Missing)
	assert.Contains(t, err.Error(), "aviary deps install")
}

func TestLocal_FFmpegFailureIsReported(t *testing.T) {
	if os.Getenv("AVIARY_TEST_EXIT_1") == "1" {
		os.Exit(1)
	}
	// A real non-zero exit, as ffmpeg gives for input it can't read.
	cmd := exec.Command(os.Args[0], "-test.run=^TestLocal_FFmpegFailureIsReported$")
	cmd.Env = append(os.Environ(), "AVIARY_TEST_EXIT_1=1")
	exitErr := cmd.Run()
	require.Error(t, exitErr)
	l := &Local{Resolve: readyStatus, run: func(context.Context, string, ...string) ([]byte, error) {
		return []byte("Invalid data found when processing input\n"), exitErr
	}}
	_, err := l.Transcribe(context.Background(), "/in/a.ogg", Options{})
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrEngineUnavailable)
	assert.Contains(t, err.Error(), "ffmpeg couldn't convert the audio: Invalid data found")
}

func TestLocal_BrokenFFmpegIsReportedClearly(t *testing.T) {
	for name, runErr := range map[string]error{
		"crashed":   errors.New("signal: abort trap"),
		"not found": &exec.Error{Name: "/bin/ffmpeg", Err: exec.ErrNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			l := &Local{Resolve: readyStatus, run: func(context.Context, string, ...string) ([]byte, error) {
				return []byte("dyld[123]: Library not loaded: /opt/homebrew/opt/jpeg-xl/lib/libjxl.0.11.dylib\n"), runErr
			}}
			_, err := l.Transcribe(context.Background(), "/in/a.webm", Options{})
			require.Error(t, err)
			assert.Contains(t, err.Error(), "ffmpeg is missing or failed to start")
			assert.NotContains(t, err.Error(), "dyld")
			assert.NotContains(t, err.Error(), "Library not loaded")
		})
	}
}

// writeFloatWAV writes mono 32-bit float WAV at rate.
func writeFloatWAV(t *testing.T, path string, rate uint32, samples []float32) {
	t.Helper()
	var buf bytes.Buffer
	buf.WriteString("RIFF")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(36+4*len(samples)))
	buf.WriteString("WAVEfmt ")
	for _, v := range []any{uint32(16), uint16(3), uint16(1), rate, rate * 4, uint16(4), uint16(32)} {
		_ = binary.Write(&buf, binary.LittleEndian, v)
	}
	buf.WriteString("data")
	_ = binary.Write(&buf, binary.LittleEndian, uint32(4*len(samples)))
	_ = binary.Write(&buf, binary.LittleEndian, samples)
	require.NoError(t, os.WriteFile(path, buf.Bytes(), 0o600))
}

func TestIsSpeechWAV(t *testing.T) {
	dir := t.TempDir()
	mono := filepath.Join(dir, "mono.wav")
	writeWAV(t, mono, tone(time.Second, 0.5))
	stereo := filepath.Join(dir, "stereo.wav")
	writeWAV(t, stereo, tone(time.Second, 0.5), make([]int16, 16000))
	float16k := filepath.Join(dir, "float16k.wav")
	writeFloatWAV(t, float16k, 16000, make([]float32, 160))
	float48k := filepath.Join(dir, "float48k.wav")
	writeFloatWAV(t, float48k, 48000, make([]float32, 480))
	webm := filepath.Join(dir, "rec.webm")
	require.NoError(t, os.WriteFile(webm, []byte{0x1A, 0x45, 0xDF, 0xA3, 0, 0, 0, 0, 0, 0, 0, 0}, 0o600))
	for path, want := range map[string]bool{
		mono: true, stereo: true, float16k: true,
		float48k: false, webm: false, filepath.Join(dir, "missing.wav"): false,
	} {
		assert.Equal(t, want, isSpeechWAV(path), filepath.Base(path))
	}
}

func TestLocal_SpeechWAVSkipsFFmpeg(t *testing.T) {
	for name, channels := range map[string][][]int16{
		"mono":              {tone(2*time.Second, 0.5)},
		"left channel only": {tone(2*time.Second, 0.5), make([]int16, 32000)},
	} {
		t.Run(name, func(t *testing.T) {
			in := filepath.Join(t.TempDir(), "recording.wav")
			writeWAV(t, in, channels...)
			st := readyStatus()
			st.FFmpeg = Binary{Name: "ffmpeg"}
			var calls [][]string
			var heard []float64
			l := &Local{Model: "base.en", Resolve: func() Status { return st }, run: fakeTools(t, &calls, nil, helloWorldJSON, &heard)}
			got, err := l.Transcribe(context.Background(), in, Options{})
			require.NoError(t, err)
			assert.Equal(t, "Hello world.", got.Text)
			assert.Equal(t, 2*time.Second, got.Duration)
			require.Len(t, calls, 1, "only whisper-cli should run")
			assert.Equal(t, "/bin/whisper-cli", calls[0][0])
			assert.Len(t, heard, 32000)
		})
	}
}

func TestLocal_OtherWAVStillNeedsFFmpeg(t *testing.T) {
	in := filepath.Join(t.TempDir(), "recording.wav")
	writeFloatWAV(t, in, 48000, make([]float32, 48000))
	st := readyStatus()
	st.FFmpeg = Binary{Name: "ffmpeg"}
	l := &Local{Resolve: func() Status { return st }, run: func(context.Context, string, ...string) ([]byte, error) {
		t.Fatal("nothing should run")
		return nil, nil
	}}
	_, err := l.Transcribe(context.Background(), in, Options{})
	var unavailable *UnavailableError
	require.ErrorAs(t, err, &unavailable)
	assert.Equal(t, []string{"ffmpeg"}, unavailable.Missing)
}

func TestSettingsFrom(t *testing.T) {
	assert.Equal(t, Settings{Enabled: true, Engine: "local", Model: "base.en", Language: "auto"}, SettingsFrom(config.TranscriptionConfig{}))
	off := false
	assert.Equal(t, Settings{Enabled: false, Engine: "local", Model: "small", Language: "fr"},
		SettingsFrom(config.TranscriptionConfig{Enabled: &off, Model: "small", Language: "FR"}))
}

func TestSettingsFrom_ModelEnv(t *testing.T) {
	t.Setenv(ModelEnv, "/opt/aviary/models/ggml-base.en.bin")
	assert.Equal(t, "/opt/aviary/models/ggml-base.en.bin", SettingsFrom(config.TranscriptionConfig{}).Model)
	assert.Equal(t, "small", SettingsFrom(config.TranscriptionConfig{Model: "small"}).Model)
}

func TestNew_Disabled(t *testing.T) {
	off := false
	engine, _, err := New(config.TranscriptionConfig{Enabled: &off})
	assert.Nil(t, engine)
	assert.ErrorIs(t, err, ErrDisabled)
}

func TestNew_UnknownEngine(t *testing.T) {
	engine, s, err := New(config.TranscriptionConfig{Engine: " other ", Model: "small", Language: "EN"})
	assert.Nil(t, engine)
	assert.EqualError(t, err, `unknown transcription engine "other"`)
	assert.Equal(t, Settings{Enabled: true, Engine: "other", Model: "small", Language: "en"}, s)
}

func TestNew_UsesConfiguredModel(t *testing.T) {
	useTempDataDir(t)
	engine, s, err := New(config.TranscriptionConfig{Model: "small.en", Language: "en"})
	require.NoError(t, err)
	assert.Equal(t, "en", s.Language)
	cache := engine.(*Cache)
	assert.Equal(t, "small.en", cache.Engine.(*Local).Model)
}

type countingEngine struct{ n int }

func (c *countingEngine) Transcribe(context.Context, string, Options) (Transcript, error) {
	c.n++
	return Transcript{Text: "hi", Duration: time.Second}, nil
}

func TestCache_ReusesStoredTranscript(t *testing.T) {
	dir := t.TempDir()
	audio := filepath.Join(t.TempDir(), "a.ogg")
	require.NoError(t, os.WriteFile(audio, []byte("voice"), 0o600))
	// A redelivered message is saved again under a new name.
	again := filepath.Join(t.TempDir(), "b.ogg")
	require.NoError(t, os.WriteFile(again, []byte("voice"), 0o600))

	inner := &countingEngine{}
	got, err := NewCache(inner, dir, "base.en").Transcribe(context.Background(), audio, Options{Language: "auto"})
	require.NoError(t, err)
	assert.Equal(t, "hi", got.Text)

	// A new Cache, as after a restart, reads the stored transcript.
	got, err = NewCache(inner, dir, "base.en").Transcribe(context.Background(), again, Options{Language: "auto"})
	require.NoError(t, err)
	assert.Equal(t, Transcript{Text: "hi", Duration: time.Second}, got)
	assert.Equal(t, 1, inner.n)

	// A different language or model is a different transcript.
	_, _ = NewCache(inner, dir, "base.en").Transcribe(context.Background(), audio, Options{Language: "de"})
	_, _ = NewCache(inner, dir, "small").Transcribe(context.Background(), audio, Options{Language: "auto"})
	assert.Equal(t, 3, inner.n)
}

func TestFormatDuration(t *testing.T) {
	assert.Equal(t, "0:12", FormatDuration(12*time.Second))
	assert.Equal(t, "1:05", FormatDuration(65*time.Second+400*time.Millisecond))
}

func TestDetect_Installed(t *testing.T) {
	useTempDataDir(t)
	stubPath(t, "whisper-cli", "ffmpeg")
	writeModel(t, "base.en")
	st := Detect("")
	assert.True(t, st.Ready())
	assert.Equal(t, "/usr/bin/whisper-cli", st.Whisper.Path)
	assert.Equal(t, "/usr/bin/ffmpeg", st.FFmpeg.Path)
	assert.Equal(t, "base.en", st.Model.Name)
	assert.Equal(t, filepath.Join(store.SubDir("deps"), "whisper", "ggml-base.en.bin"), st.Model.Path)
}

func TestDetect_Missing(t *testing.T) {
	useTempDataDir(t)
	stubPath(t)
	st := Detect("base.en")
	assert.False(t, st.Ready())
	assert.Equal(t, []string{"whisper-cli", "whisper model base.en", "ffmpeg"}, st.Missing())
}

func TestDetect_ModelMissing(t *testing.T) {
	useTempDataDir(t)
	stubPath(t, "whisper-cpp", "ffmpeg")
	st := Detect("small")
	assert.Equal(t, []string{"whisper model small"}, st.Missing())
	assert.Equal(t, "/usr/bin/whisper-cpp", st.Whisper.Path)
}

func TestDetect_PrefersAviaryDepsDir(t *testing.T) {
	useTempDataDir(t)
	stubPath(t, "whisper-cli")
	bin := filepath.Join(DepsDir(), "bin", "whisper-cli")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	require.NoError(t, os.MkdirAll(filepath.Dir(bin), 0o755))
	require.NoError(t, os.WriteFile(bin, []byte("#!/bin/sh"), 0o755))
	assert.Equal(t, bin, Detect("").Whisper.Path)
}

func TestDetect_ModelPath(t *testing.T) {
	useTempDataDir(t)
	path := filepath.Join(t.TempDir(), "custom.bin")
	require.NoError(t, os.WriteFile(path, []byte("ggml"), 0o600))
	st := Detect(path)
	assert.True(t, st.Model.Downloaded)
	assert.Equal(t, path, st.Model.Path)
}

func TestModelPath_ExpandsHomeAndResolvesRelativeToDataDir(t *testing.T) {
	useTempDataDir(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tests := map[string]string{
		"~/models/ggml-base.en.bin": filepath.Join(home, "models", "ggml-base.en.bin"),
		"models/my.bin":             filepath.Join(store.DataDir(), "models", "my.bin"),
		"my.bin":                    filepath.Join(store.DataDir(), "my.bin"),
		"./sub/../my.bin":           filepath.Join(store.DataDir(), "my.bin"),
		"base.en":                   filepath.Join(ModelsDir(), "ggml-base.en.bin"),
	}
	for model, want := range tests {
		assert.Equal(t, want, ModelPath(model), model)
	}
}

func TestDetect_ModelPathIgnoresWorkingDirectory(t *testing.T) {
	useTempDataDir(t)
	path := filepath.Join(store.DataDir(), "models", "my.bin")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("ggml"), 0o600))
	t.Chdir(t.TempDir())
	st := Detect("models/my.bin")
	assert.True(t, st.Model.Downloaded)
	assert.Equal(t, path, st.Model.Path)
}

func TestDetect_ModelHomePath(t *testing.T) {
	useTempDataDir(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	path := filepath.Join(home, "models", "ggml-base.en.bin")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("ggml"), 0o600))
	st := Detect("~/models/ggml-base.en.bin")
	assert.True(t, st.Model.Downloaded)
	assert.Equal(t, path, st.Model.Path)
}

func TestDetect_ModelPathDirectory(t *testing.T) {
	useTempDataDir(t)
	stubPath(t, "whisper-cli", "ffmpeg")
	dir := t.TempDir()
	st := Detect(dir)
	assert.False(t, st.Model.Downloaded)
	assert.Equal(t, "is a directory, not a model file", st.Model.Problem)

	_, err := Install(context.Background(), dir, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "is a directory")
}

func TestDetect_ModelEnv(t *testing.T) {
	useTempDataDir(t)
	stubPath(t, "whisper-cli", "ffmpeg")
	path := filepath.Join(t.TempDir(), "ggml-base.en.bin")
	require.NoError(t, os.WriteFile(path, []byte("ggml"), 0o600))
	t.Setenv(ModelEnv, path)
	st := Detect("")
	assert.True(t, st.Ready())
	assert.Equal(t, path, st.Model.Path)
	assert.Equal(t, "small", Detect("small").Model.Name)
}

func TestInstall_InstallsPackagesAndDownloadsModel(t *testing.T) {
	useTempDataDir(t)
	installed := []string{}
	stubPath(t)
	origInstall, origURL := packageInstall, modelBaseURL
	t.Cleanup(func() { packageInstall, modelBaseURL = origInstall, origURL })
	packageInstall = func(_ context.Context, pkgs []string, _ func(string)) error {
		installed = append(installed, pkgs...)
		lookPath = func(name string) (string, error) { return "/opt/bin/" + name, nil }
		return nil
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/ggml-base.en.bin", r.URL.Path)
		_, _ = w.Write([]byte("model-bytes"))
	}))
	defer srv.Close()
	modelBaseURL = srv.URL + "/"

	var log []string
	st, err := Install(context.Background(), "", func(line string) { log = append(log, line) })
	require.NoError(t, err)
	assert.True(t, st.Ready())
	assert.Equal(t, []string{"whisper-cpp", "ffmpeg"}, installed)
	data, err := os.ReadFile(st.Model.Path)
	require.NoError(t, err)
	assert.Equal(t, "model-bytes", string(data))
	assert.NotEmpty(t, log)
}

func TestInstall_NothingMissingDoesNothing(t *testing.T) {
	useTempDataDir(t)
	stubPath(t, "whisper-cli", "ffmpeg")
	writeModel(t, "base.en")
	origInstall := packageInstall
	t.Cleanup(func() { packageInstall = origInstall })
	packageInstall = func(context.Context, []string, func(string)) error {
		t.Fatal("nothing should be installed")
		return nil
	}
	st, err := Install(context.Background(), "base.en", nil)
	require.NoError(t, err)
	assert.True(t, st.Ready())
}

func TestInstall_ReportsFailures(t *testing.T) {
	useTempDataDir(t)
	stubPath(t, "whisper-cli", "ffmpeg")
	st, err := Install(context.Background(), "not-a-model", nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not-a-model")
	assert.False(t, st.Model.Downloaded)
}

type failingEngine struct{ n int }

func (f *failingEngine) Transcribe(context.Context, string, Options) (Transcript, error) {
	f.n++
	return Transcript{}, errors.New("whisper crashed")
}

func TestCache_UnreadableAudioIsNotTranscribed(t *testing.T) {
	dir := t.TempDir()
	for name, audio := range map[string]string{
		"missing":   filepath.Join(t.TempDir(), "gone.ogg"),
		"directory": t.TempDir(),
	} {
		t.Run(name, func(t *testing.T) {
			inner := &countingEngine{}
			_, err := NewCache(inner, dir, "base.en").Transcribe(context.Background(), audio, Options{})
			require.Error(t, err)
			assert.Zero(t, inner.n)
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			assert.Empty(t, entries)
		})
	}
}

func TestCache_EngineErrorIsNotCached(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "transcripts")
	audio := filepath.Join(t.TempDir(), "a.ogg")
	require.NoError(t, os.WriteFile(audio, []byte("voice"), 0o600))

	failing := &failingEngine{}
	_, err := NewCache(failing, dir, "base.en").Transcribe(context.Background(), audio, Options{})
	require.EqualError(t, err, "whisper crashed")
	assert.NoDirExists(t, dir)

	// The next attempt transcribes again instead of reading a failure back.
	inner := &countingEngine{}
	got, err := NewCache(inner, dir, "base.en").Transcribe(context.Background(), audio, Options{})
	require.NoError(t, err)
	assert.Equal(t, "hi", got.Text)
	assert.Equal(t, 1, inner.n)
}

func TestCache_CorruptEntryIsTranscribedAgain(t *testing.T) {
	dir := t.TempDir()
	audio := filepath.Join(t.TempDir(), "a.ogg")
	require.NoError(t, os.WriteFile(audio, []byte("voice"), 0o600))
	c := NewCache(&countingEngine{}, dir, "base.en")
	key, err := c.key(audio, Options{})
	require.NoError(t, err)
	path := filepath.Join(dir, key+".json")
	require.NoError(t, os.WriteFile(path, []byte("{not json"), 0o600))

	got, err := c.Transcribe(context.Background(), audio, Options{})
	require.NoError(t, err)
	assert.Equal(t, "hi", got.Text)
	assert.Equal(t, 1, c.Engine.(*countingEngine).n)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.JSONEq(t, `{"text":"hi","duration":1000000000}`, string(data))
}
