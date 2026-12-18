package projects

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// A Code Loop job's CLI may still call gh itself instead of reading through
// its MCP tools (#1700), and those calls spend the same REST quota. Each run
// gets a gh shim at the front of its PATH that appends the subcommand of every
// call to a count file before handing the call to the real gh, so the run's
// direct gh use is logged and kept on the job (#1712). The shim records the
// action after the subcommand too, so a job that had the MCP read tools and
// read with gh anyway is counted as falling back to gh (#1742).

// ghShim is one run's gh shim: the directory holding it and the file it
// counts calls in.
type ghShim struct {
	dir, countFile string
}

// newGHShim writes a gh shim calling binary into a new temporary directory. On
// Windows it writes gh.cmd for cmd and PowerShell, and an extensionless shell
// script for Git Bash, which is where CLIs such as Claude run their shell
// commands; elsewhere only the shell script.
func newGHShim(binary string) (*ghShim, error) {
	if strings.ContainsRune(binary, '"') {
		return nil, fmt.Errorf("gh path %q contains a double quote", binary)
	}
	dir, err := os.MkdirTemp("", "aviary-gh-shim-")
	if err != nil {
		return nil, err
	}
	shim := &ghShim{dir: dir, countFile: filepath.Join(dir, "calls")}
	if err := shim.write(runtime.GOOS, binary); err != nil {
		shim.remove()
		return nil, err
	}
	return shim, nil
}

// write writes the shim's empty count file and its scripts calling binary for
// goos into its directory.
func (s *ghShim) write(goos, binary string) error {
	if strings.ContainsRune(s.countFile, '"') {
		return fmt.Errorf("gh shim path %q contains a double quote", s.countFile)
	}
	if err := os.WriteFile(s.countFile, nil, 0o600); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(s.dir, "gh"), []byte(ghShimScript(binary, s.countFile)), 0o700); err != nil {
		return err
	}
	if goos == "windows" {
		return os.WriteFile(filepath.Join(s.dir, "gh.cmd"), []byte(ghShimBatch(binary, s.countFile)), 0o700)
	}
	return nil
}

// ghShimScript is the POSIX shell shim: it records its first two arguments,
// the gh subcommand and its action, as one line of countFile and execs binary
// with every argument.
// A short append is a single write, so concurrent calls never interleave.
func ghShimScript(binary, countFile string) string {
	return "#!/bin/sh\nprintf '%s %s\\n' \"${1:-}\" \"${2:-}\" >> " + shellQuote(filepath.ToSlash(countFile)) +
		"\nexec " + shellQuote(filepath.ToSlash(binary)) + " \"$@\"\n"
}

// ghShimBatch is the Windows batch shim, the same as ghShimScript for cmd
// and PowerShell. It keeps binary's exit code. newGHShim refuses paths with
// a double quote, which Windows paths cannot hold; batchQuote escapes them
// anyway so no path can end its quotes early.
func ghShimBatch(binary, countFile string) string {
	return "@echo off\r\n>>" + batchQuote(countFile) + " echo(%1 %2\r\n" + batchQuote(binary) + " %*\r\nexit /b %ERRORLEVEL%\r\n"
}

// batchQuote double-quotes s for a batch file line, doubling any double
// quote, and any percent sign so cmd does not expand it as a variable.
func batchQuote(s string) string {
	s = strings.ReplaceAll(s, "%", "%%")
	return "\"" + strings.ReplaceAll(s, "\"", "\"\"") + "\""
}

// shellQuote single-quotes s for a POSIX shell.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// env returns environ with the shim's directory at the front of its PATH.
func (s *ghShim) env(environ []string) []string {
	key, path := "PATH", ""
	for _, entry := range environ {
		name, value, ok := strings.Cut(entry, "=")
		if ok && pathKey(name) {
			key, path = name, value
		}
	}
	if path != "" {
		path = s.dir + string(os.PathListSeparator) + path
	} else {
		path = s.dir
	}
	return append(slices.Clone(environ), key+"="+path)
}

// pathKey reports whether name is the PATH variable, which Windows names
// case-insensitively.
func pathKey(name string) bool {
	return pathKeyOn(runtime.GOOS, name)
}

// pathKeyOn is pathKey for goos.
func pathKeyOn(goos, name string) bool {
	if goos == "windows" {
		return strings.EqualFold(name, "PATH")
	}
	return name == "PATH"
}

// calls returns the gh calls made through the shim, by subcommand.
func (s *ghShim) calls() ghCalls {
	data, err := os.ReadFile(s.countFile)
	if err != nil {
		return ghCalls{}
	}
	calls := ghCalls{By: map[string]int{}, ReadsBy: map[string]int{}}
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		fields := strings.Fields(line)
		for i := range fields {
			// cmd's echo keeps a quoted argument's quotes.
			fields[i] = strings.Trim(fields[i], `"`)
		}
		if len(fields) == 0 || fields[0] == "" {
			// A bare gh only prints its help, so it requests nothing.
			continue
		}
		subcommand, action := fields[0], ""
		if len(fields) > 1 {
			action = fields[1]
		}
		calls.Total++
		calls.By[subcommand]++
		if mcpCoveredRead(subcommand, action) {
			calls.Reads++
			calls.ReadsBy[subcommand+" "+action]++
		}
	}
	return calls
}

// mcpCoveredReads are the gh reads a job's MCP tools answer instead:
// issue and pull request state, comments and checks, and Actions runs,
// whose logs project_github_read reads.
var mcpCoveredReads = map[string][]string{
	"pr":    {"view", "checks", "status", "list", "diff"},
	"issue": {"view", "list"},
	"run":   {"view", "list", "watch"},
}

// mcpCoveredRead reports whether gh subcommand action is a read a job's MCP
// tools answer. gh api is left out: a job also writes through it.
func mcpCoveredRead(subcommand, action string) bool {
	return slices.Contains(mcpCoveredReads[subcommand], action)
}

func (s *ghShim) remove() {
	_ = os.RemoveAll(s.dir)
}

// ghCalls counts a run's direct gh calls, in total and by subcommand, and
// the reads among them its MCP tools answer, by subcommand and action.
type ghCalls struct {
	Total   int
	By      map[string]int
	Reads   int
	ReadsBy map[string]int
}

// String renders the calls as "N (api 3, pr 2)", subcommands in name order.
func (c ghCalls) String() string {
	return countString(c.Total, c.By)
}

// readsString renders the MCP-covered reads as "N (pr checks 2)".
func (c ghCalls) readsString() string {
	return countString(c.Reads, c.ReadsBy)
}

// countString renders total and its breakdown as "N (a 1, b 2)", names in
// order.
func countString(total int, by map[string]int) string {
	if total == 0 {
		return "0"
	}
	names := make([]string, 0, len(by))
	for name := range by {
		names = append(names, name)
	}
	slices.Sort(names)
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = fmt.Sprintf("%s %d", name, by[name])
	}
	return fmt.Sprintf("%d (%s)", total, strings.Join(parts, ", "))
}

// ghShimFor returns a gh shim for a run launched with environ, or nil when gh
// is not on its PATH, so the run calls nothing it could not before.
func ghShimFor(environ []string) *ghShim {
	binary, err := lookPathIn("gh", environ)
	if err != nil {
		return nil
	}
	shim, err := newGHShim(binary)
	if err != nil {
		return nil
	}
	return shim
}

// lookPathIn finds file on the PATH in environ, as the run itself would.
func lookPathIn(file string, environ []string) (string, error) {
	return lookPathOn(runtime.GOOS, file, environ)
}

// lookPathOn is lookPathIn for goos.
func lookPathOn(goos, file string, environ []string) (string, error) {
	path := ""
	for _, entry := range environ {
		if name, value, ok := strings.Cut(entry, "="); ok && pathKeyOn(goos, name) {
			path = value
		}
	}
	exts := []string{""}
	if goos == "windows" {
		exts = []string{".exe", ".cmd", ".bat"}
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		for _, ext := range exts {
			candidate := filepath.Join(dir, file+ext)
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() && (goos == "windows" || info.Mode()&0o111 != 0) {
				return candidate, nil
			}
		}
	}
	return "", exec.ErrNotFound
}

// reportGHCalls records a finished run's direct gh calls in the Code Loop
// log beside its MCP reads, and on the job through updateSession, which adds
// them to the job's total. A run that was handed the MCP read tools also
// logs and reports its gh reads those tools answer, as fallbacks to gh
// (#1742). The job's output is left alone, since a scheduled run's output is
// its result.
func (r CommandRunner) reportGHCalls(issue Issue, calls ghCalls, jobTools bool, updateSession func(AgentSession)) {
	target := issue.Target
	if target == "" {
		target = r.Repo
	}
	if r.Logf != nil {
		r.Logf("Code Loop job %s#%d direct gh calls: %s", issueRepository(target, issue), issue.Number, calls)
		if jobTools {
			r.Logf("Code Loop job %s#%d gh fallbacks from its MCP read tools: %s", issueRepository(target, issue), issue.Number, calls.readsString())
		}
	}
	fallbacks := 0
	if jobTools {
		fallbacks = calls.Reads
	}
	if updateSession != nil && calls.Total > 0 {
		updateSession(AgentSession{GHCalls: calls.Total, GHFallbacks: fallbacks})
	}
}
