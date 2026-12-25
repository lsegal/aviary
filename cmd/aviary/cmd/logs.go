package cmd

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/lsegal/aviary/internal/logging"
)

var (
	logsFollow bool
	logsLines  int

	// logsFollowInterval is how often followFile polls the log file.
	logsFollowInterval = 350 * time.Millisecond

	// openLogFile opens the followed log file; tests replace it to make
	// Stat, Seek or Read fail on an open handle.
	openLogFile = func(path string) (logFile, error) { return os.Open(path) }
)

// logFile is the part of *os.File that logTail.readNew uses.
type logFile interface {
	io.ReadSeekCloser
	Stat() (os.FileInfo, error)
}

var logsCmd = &cobra.Command{
	Use:   "logs",
	Short: "Tail Aviary logs from the filesystem",
	RunE: func(cmd *cobra.Command, _ []string) error {
		path := logging.LogFilePath()
		if err := os.MkdirAll(logging.LogDir(), 0o700); err != nil {
			return err
		}
		if _, err := os.Stat(path); os.IsNotExist(err) {
			if f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
				_ = f.Close()
			}
		}

		if err := printTail(cmd.OutOrStdout(), path, logsLines); err != nil {
			return err
		}
		if !logsFollow {
			return nil
		}

		return followFile(cmd, path)
	},
}

func printTail(w io.Writer, path string, lines int) error {
	if lines <= 0 {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	// Collect non-blank lines first so the trailing newline and blank lines
	// do not count toward the requested number of lines.
	var kept []string
	for _, ln := range strings.Split(string(b), "\n") {
		if ln, ok := logLine(ln); ok {
			kept = append(kept, ln)
		}
	}
	if len(kept) > lines {
		kept = kept[len(kept)-lines:]
	}
	for _, ln := range kept {
		_, _ = fmt.Fprintln(w, ln)
	}
	return nil
}

// logLine trims trailing whitespace (including the \r of CRLF endings) while
// keeping indentation, and reports whether anything is left to print.
func logLine(s string) (string, bool) {
	s = strings.TrimRightFunc(s, unicode.IsSpace)
	return s, s != ""
}

func followFile(cmd *cobra.Command, path string) error {
	tail := newLogTail(path, cmd.OutOrStdout())
	ticker := time.NewTicker(logsFollowInterval)
	defer ticker.Stop()

	for {
		select {
		case <-cmd.Context().Done():
			return nil
		case <-ticker.C:
			tail.poll()
		}
	}
}

// logTail follows a log file from an offset, writing each complete,
// non-blank line it finds to out.
type logTail struct {
	path      string
	out       io.Writer
	offset    int64
	remainder string
	// info identifies the file last read, so a replacement file is read
	// from its start even when it is already longer than offset. It always
	// comes from an open handle: on Windows, os.SameFile on an os.Stat
	// result reopens the path, which would identify the replacement instead.
	info os.FileInfo
}

// newLogTail starts a logTail at the current end of path, or at its start
// when path does not exist yet.
func newLogTail(path string, out io.Writer) *logTail {
	tail := &logTail{path: path, out: out}
	if f, err := os.Open(path); err == nil {
		if st, err := f.Stat(); err == nil {
			tail.offset = st.Size()
			tail.info = st
		}
		_ = f.Close()
	}
	return tail
}

// poll writes the lines appended since the last poll, starting over when the
// file shrank or was replaced. Read errors are skipped until the next poll.
func (t *logTail) poll() {
	chunk := t.readNew()
	if len(chunk) == 0 {
		return
	}
	t.offset += int64(len(chunk))

	parts := strings.Split(t.remainder+string(chunk), "\n")
	t.remainder = parts[len(parts)-1]
	for _, part := range parts[:len(parts)-1] {
		if line, ok := logLine(part); ok {
			_, _ = fmt.Fprintln(t.out, line)
		}
	}
}

// readNew reads the bytes past the offset, resetting the offset and the
// partial line when the file was truncated or replaced by another file.
func (t *logTail) readNew() []byte {
	f, err := openLogFile(t.path)
	if err != nil {
		return nil
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil {
		return nil
	}
	replaced := t.info != nil && !os.SameFile(t.info, st)
	t.info = st
	if replaced || st.Size() < t.offset {
		t.offset = 0
		t.remainder = ""
	}
	if st.Size() == t.offset {
		return nil
	}
	if _, err := f.Seek(t.offset, io.SeekStart); err != nil {
		return nil
	}
	chunk, err := io.ReadAll(f)
	if err != nil {
		return nil
	}
	return chunk
}

func init() {
	logsCmd.Flags().BoolVarP(&logsFollow, "follow", "f", true, "follow log output")
	logsCmd.Flags().IntVarP(&logsLines, "lines", "n", 200, "number of trailing lines to show before follow")
	rootCmd.AddCommand(logsCmd)
}
