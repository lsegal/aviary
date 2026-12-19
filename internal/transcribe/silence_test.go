package transcribe

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// wavChunk returns a RIFF chunk with id and body, padded to an even length.
func wavChunk(id string, body []byte) []byte {
	out := binary.LittleEndian.AppendUint32([]byte(id), uint32(len(body)))
	out = append(out, body...)
	if len(body)%2 == 1 {
		out = append(out, 0)
	}
	return out
}

// fmtBody returns a format chunk body. When sub is nonzero, format is
// WAVE_FORMAT_EXTENSIBLE and sub is the sub-format code.
func fmtBody(format, channels uint16, rate uint32, bits uint16, sub uint16) []byte {
	b := binary.LittleEndian.AppendUint16(nil, format)
	b = binary.LittleEndian.AppendUint16(b, channels)
	b = binary.LittleEndian.AppendUint32(b, rate)
	b = binary.LittleEndian.AppendUint32(b, rate*uint32(channels)*uint32(bits/8))
	b = binary.LittleEndian.AppendUint16(b, channels*(bits/8))
	b = binary.LittleEndian.AppendUint16(b, bits)
	if format == wavExtensible {
		b = binary.LittleEndian.AppendUint16(b, 22) // cbSize
		b = binary.LittleEndian.AppendUint16(b, bits)
		b = binary.LittleEndian.AppendUint32(b, 0) // channel mask
		b = binary.LittleEndian.AppendUint16(b, sub)
		b = append(b, make([]byte, 14)...) // rest of the sub-format GUID
	}
	return b
}

// riffWAV wraps chunks in a RIFF/WAVE header.
func riffWAV(chunks ...[]byte) []byte {
	var body []byte
	for _, c := range chunks {
		body = append(body, c...)
	}
	out := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(4+len(body)))
	return append(append(out, "WAVE"...), body...)
}

func pcm16(samples ...int16) []byte {
	var b []byte
	for _, s := range samples {
		b = binary.LittleEndian.AppendUint16(b, uint16(s))
	}
	return b
}

func TestPrepareSpeech_MissingInput(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "out.wav")
	level, err := prepareSpeech(filepath.Join(dir, "missing.wav"), out)
	require.ErrorIs(t, err, os.ErrNotExist)
	assert.Equal(t, audioLevel{}, level)
	assert.NoFileExists(t, out)
}

func TestIsSpeechWAV_Headers(t *testing.T) {
	pcmFmt := wavChunk("fmt ", fmtBody(wavPCM, 1, sampleRate, 16, 0))
	for name, tc := range map[string]struct {
		data []byte
		want bool
	}{
		"list chunk before fmt": {riffWAV(wavChunk("LIST", []byte("INFOx")), pcmFmt), true},
		"extensible pcm16":      {riffWAV(wavChunk("fmt ", fmtBody(wavExtensible, 1, sampleRate, 16, wavPCM))), true},
		"extensible float32":    {riffWAV(wavChunk("fmt ", fmtBody(wavExtensible, 2, sampleRate, 32, wavFloat))), true},
		"extensible alaw":       {riffWAV(wavChunk("fmt ", fmtBody(wavExtensible, 1, sampleRate, 16, 6))), false},
		"pcm 8-bit":             {riffWAV(wavChunk("fmt ", fmtBody(wavPCM, 1, sampleRate, 8, 0))), false},
		"short fmt chunk":       {riffWAV(wavChunk("fmt ", make([]byte, 14))), false},
		"fmt past end of file":  {riffWAV(wavChunk("fmt ", fmtBody(wavPCM, 1, sampleRate, 16, 0))[:20]), false},
		"no fmt chunk":          {riffWAV(wavChunk("data", pcm16(1, 2))), false},
		"wrong form type":       {append([]byte("RIFF\x04\x00\x00\x00AVI "), pcmFmt...), false},
		"too short":             {[]byte("RIFF"), false},
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "in.wav")
			require.NoError(t, os.WriteFile(path, tc.data, 0o600))
			assert.Equal(t, tc.want, isSpeechWAV(path))
		})
	}
}

func TestDecodeWAV_Extensible(t *testing.T) {
	data := riffWAV(
		wavChunk("fmt ", fmtBody(wavExtensible, 2, sampleRate, 16, wavPCM)),
		wavChunk("data", pcm16(16384, -16384, -32768, 0)),
	)
	channels, err := decodeWAV(data)
	require.NoError(t, err)
	require.Len(t, channels, 2)
	assert.Equal(t, []float64{0.5, -1}, channels[0])
	assert.Equal(t, []float64{-0.5, 0}, channels[1])
}

func TestDecodeWAV_OversizedDataChunkReadsToEnd(t *testing.T) {
	// ffmpeg streaming to a pipe leaves a placeholder data size.
	data := riffWAV(wavChunk("fmt ", fmtBody(wavPCM, 1, sampleRate, 16, 0)))
	data = binary.LittleEndian.AppendUint32(append(data, "data"...), 0xFFFFFFF0)
	data = append(data, pcm16(100, 200, 300)...)
	channels, err := decodeWAV(data)
	require.NoError(t, err)
	require.Len(t, channels, 1)
	assert.InDeltaSlice(t, []float64{100.0 / 32768, 200.0 / 32768, 300.0 / 32768}, channels[0], 1e-9)
}

func TestDecodeWAV_Malformed(t *testing.T) {
	pcmFmt := wavChunk("fmt ", fmtBody(wavPCM, 1, sampleRate, 16, 0))
	for name, tc := range map[string]struct {
		data []byte
		want string
	}{
		"too short":             {[]byte("RIFF\x00\x00"), "not a WAV file"},
		"wrong form type":       {append([]byte("RIFF\x04\x00\x00\x00AVI "), pcmFmt...), "not a WAV file"},
		"short fmt chunk":       {riffWAV(wavChunk("fmt ", make([]byte, 14))), "WAV format chunk is truncated"},
		"fmt past end of file":  {riffWAV(pcmFmt[:20]), "WAV format chunk is truncated"},
		"data before fmt":       {riffWAV(wavChunk("data", pcm16(1, 2)), pcmFmt), "WAV file has no format chunk"},
		"no data chunk":         {riffWAV(pcmFmt, wavChunk("LIST", []byte("INFO"))), "WAV file has no data chunk"},
		"unsupported pcm 24bit": {riffWAV(wavChunk("fmt ", fmtBody(wavPCM, 1, sampleRate, 24, 0)), wavChunk("data", make([]byte, 6))), "unsupported WAV encoding (format 1, 24 bits)"},
		"unsupported extensible": {
			riffWAV(wavChunk("fmt ", fmtBody(wavExtensible, 1, sampleRate, 8, 7)), wavChunk("data", make([]byte, 4))),
			"unsupported WAV encoding (format 7, 8 bits)",
		},
	} {
		t.Run(name, func(t *testing.T) {
			channels, err := decodeWAV(tc.data)
			require.EqualError(t, err, tc.want)
			assert.Nil(t, channels)
		})
	}
}

func TestPrepareSpeech_UnsupportedEncodingWritesNothing(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in.wav"), filepath.Join(dir, "out.wav")
	data := riffWAV(wavChunk("fmt ", fmtBody(wavFloat, 1, sampleRate, 64, 0)), wavChunk("data", make([]byte, 16)))
	require.NoError(t, os.WriteFile(in, data, 0o600))
	_, err := prepareSpeech(in, out)
	require.EqualError(t, err, "unsupported WAV encoding (format 3, 64 bits)")
	assert.NoFileExists(t, out)
}
