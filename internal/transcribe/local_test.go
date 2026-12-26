package transcribe

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// helperProcessEnv makes the test binary act as a fake command when re-run
// by runCommand: it prints AVIARY_TEST_HELPER_OUT, the given arguments to
// stderr, and exits with AVIARY_TEST_HELPER_CODE.
const helperProcessEnv = "AVIARY_TEST_HELPER_PROCESS"

func TestHelperProcess(t *testing.T) {
	if os.Getenv(helperProcessEnv) != "1" {
		t.Skip("helper process for runCommand tests")
	}
	args := os.Args
	if i := slices.Index(args, "--"); i >= 0 {
		args = args[i+1:]
	}
	_, _ = os.Stdout.WriteString(os.Getenv("AVIARY_TEST_HELPER_OUT"))
	_, _ = os.Stderr.WriteString("args: " + strings.Join(args, ","))
	code := 0
	if os.Getenv("AVIARY_TEST_HELPER_CODE") == "3" {
		code = 3
	}
	os.Exit(code)
}

func useHelperProcess(t *testing.T, out, code string) {
	t.Setenv(helperProcessEnv, "1")
	t.Setenv("AVIARY_TEST_HELPER_OUT", out)
	t.Setenv("AVIARY_TEST_HELPER_CODE", code)
}

func TestRunCommand_ReturnsCombinedOutput(t *testing.T) {
	useHelperProcess(t, "converted\n", "0")
	out, err := runCommand(context.Background(), os.Args[0], "-test.run=^TestHelperProcess$", "--", "-i", "in.ogg")
	require.NoError(t, err)
	assert.Contains(t, string(out), "converted\n")
	assert.Contains(t, string(out), "args: -i,in.ogg")
}

func TestRunCommand_NonZeroExitKeepsStderr(t *testing.T) {
	useHelperProcess(t, "", "3")
	out, err := runCommand(context.Background(), os.Args[0], "-test.run=^TestHelperProcess$", "--", "bad")
	var exitErr *exec.ExitError
	require.ErrorAs(t, err, &exitErr)
	assert.Equal(t, 3, exitErr.ExitCode())
	assert.Contains(t, string(out), "args: bad")
}

func TestRunCommand_MissingBinary(t *testing.T) {
	_, err := runCommand(context.Background(), "aviary-no-such-binary-for-tests")
	require.Error(t, err)
	assert.ErrorIs(t, err, exec.ErrNotFound)
}

func TestLocal_WithoutResolveDetectsTools(t *testing.T) {
	useTempDataDir(t)
	stubPath(t)
	l := NewLocal("base.en")
	assert.Equal(t, "base.en", l.Model)
	_, err := l.Transcribe(context.Background(), "/in/a.ogg", Options{})
	var unavailable *UnavailableError
	require.ErrorAs(t, err, &unavailable)
	assert.Equal(t, []string{"whisper-cli", "whisper model base.en", "ffmpeg"}, unavailable.Missing)
}

func TestLocal_UnreadableConvertedAudioIsReported(t *testing.T) {
	l := &Local{Resolve: readyStatus, run: func(_ context.Context, name string, args ...string) ([]byte, error) {
		if name != "/bin/ffmpeg" {
			t.Fatalf("unexpected command %s", name)
		}
		return nil, os.WriteFile(args[len(args)-1], []byte("not a wav file"), 0o600)
	}}
	_, err := l.Transcribe(context.Background(), "/in/a.ogg", Options{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading converted audio")
}

func TestLocal_WithoutRunUsesRunCommand(t *testing.T) {
	st := readyStatus()
	st.FFmpeg.Path = filepath.Join(t.TempDir(), "aviary-no-such-ffmpeg")
	l := &Local{Resolve: func() Status { return st }}
	_, err := l.Transcribe(context.Background(), "/in/a.ogg", Options{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "ffmpeg is missing or failed to start")
}

func TestLocal_TempDirFailureIsReported(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, missing)
	}
	l := &Local{Resolve: readyStatus, run: func(_ context.Context, name string, _ ...string) ([]byte, error) {
		t.Fatalf("unexpected command %s", name)
		return nil, nil
	}}
	_, err := l.Transcribe(context.Background(), "/in/a.ogg", Options{})
	require.Error(t, err)
	assert.ErrorIs(t, err, os.ErrNotExist)
}

// whisperRun converts with a fake ffmpeg that writes speech, then runs
// whisper as given.
func whisperRun(t *testing.T, whisper func(prefix string) ([]byte, error)) runFunc {
	return func(_ context.Context, name string, args ...string) ([]byte, error) {
		switch name {
		case "/bin/ffmpeg":
			writeWAV(t, args[len(args)-1], tone(2*time.Second, 0.5))
			return nil, nil
		case "/bin/whisper-cli":
			return whisper(args[slices.Index(args, "-of")+1])
		}
		t.Fatalf("unexpected command %s", name)
		return nil, nil
	}
}

func TestLocal_WhisperFailureReportsFirstLine(t *testing.T) {
	l := &Local{Resolve: readyStatus, run: whisperRun(t, func(string) ([]byte, error) {
		return []byte("\nerror: failed to load model\nmore detail\n"), errors.New("exit status 1")
	})}
	_, err := l.Transcribe(context.Background(), "/in/a.ogg", Options{})
	require.Error(t, err)
	assert.Equal(t, "running whisper-cli: exit status 1: error: failed to load model", err.Error())
}

func TestLocal_MissingWhisperOutputIsReported(t *testing.T) {
	l := &Local{Resolve: readyStatus, run: whisperRun(t, func(string) ([]byte, error) { return nil, nil })}
	_, err := l.Transcribe(context.Background(), "/in/a.ogg", Options{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading whisper-cli output")
	assert.ErrorIs(t, err, os.ErrNotExist)
}

func TestLocal_InvalidWhisperOutputIsReported(t *testing.T) {
	l := &Local{Resolve: readyStatus, run: whisperRun(t, func(prefix string) ([]byte, error) {
		return nil, os.WriteFile(prefix+".json", []byte("{truncated"), 0o600)
	})}
	_, err := l.Transcribe(context.Background(), "/in/a.ogg", Options{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing whisper-cli output")
}

func TestParseWhisperJSON(t *testing.T) {
	for name, tc := range map[string]struct {
		data string
		want Transcript
		err  bool
	}{
		"empty input":        {data: "", err: true},
		"not json":           {data: "whisper crashed", err: true},
		"wrong shape":        {data: `{"transcription":"hello"}`, err: true},
		"empty object":       {data: `{}`, want: Transcript{}},
		"blank segments":     {data: `{"result":{"language":"fr"},"transcription":[{"text":"  "},{"text":""}]}`, want: Transcript{Language: "fr"}},
		"only markers":       {data: `{"transcription":[{"text":" [BLANK_AUDIO]"},{"text":"(music)"}]}`, want: Transcript{}},
		"speech and markers": {data: `{"result":{"language":"en"},"transcription":[{"text":" Hi"},{"text":"[BLANK_AUDIO]"},{"text":" there "}]}`, want: Transcript{Text: "Hi there", Language: "en"}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := parseWhisperJSON([]byte(tc.data))
			if tc.err {
				require.Error(t, err)
				assert.Contains(t, err.Error(), "parsing whisper-cli output")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
