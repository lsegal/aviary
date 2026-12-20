// Package store manages Aviary's file-based data directory.
package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/lsegal/aviary/internal/testenv"
)

// Top-level directory name constants under DataDir().
const (
	DirAgents = "agents" // per-agent subdirectories
	DirCerts  = "certs"
	DirAuth   = "auth"
	DirMedia  = "media"
	DirUsage  = "usage"
	// DirProjects holds the Code Loop engine's work state and job transcripts.
	DirProjects = "projects"

	// Deprecated: legacy flat directories kept for backward-compat migration.
	DirJobs     = "jobs"     // deprecated: jobs now live under agents/<name>/jobs/
	DirSessions = "sessions" // deprecated: sessions now live under agents/<name>/sessions/
)

// The overrides are atomic because background goroutines, such as agent
// checkpoint recovery, can read them while a test's cleanup resets them.
var customDataDir atomic.Pointer[string]
var customWorkspaceDir atomic.Pointer[string]
var customAuthDir atomic.Pointer[string]

// goTestConfigHome and getwd are seams so tests can exercise DataDir's home
// directory fallback and WorkspaceDir's working-directory failure.
var (
	goTestConfigHome = testenv.GoTestConfigHome
	getwd            = os.Getwd
)

// SetDataDir overrides the directory returned by DataDir.
// Pass an empty string to restore automatic resolution via XDG_CONFIG_HOME or ~/.config.
// This is intended for the --data-dir CLI flag and for tests.
func SetDataDir(dir string) { customDataDir.Store(&dir) }

// SetWorkspaceDir overrides the directory returned by WorkspaceDir.
// Pass an empty string to restore automatic resolution via the process working directory.
// This is intended for tests and tools that need repo-local artifacts.
func SetWorkspaceDir(dir string) { customWorkspaceDir.Store(&dir) }

// SetAuthDir makes SubDir(DirAuth) return dir instead of the auth directory
// under DataDir. `aviary watch` runs against a temporary data directory but
// reads and refreshes the user's own provider credentials in place, so it
// points this at the global auth directory rather than copying secrets.
// Pass an empty string to restore the default.
func SetAuthDir(dir string) { customAuthDir.Store(&dir) }

// sharedAuthDir is the SetAuthDir override, empty when unset.
func sharedAuthDir() string {
	if dir := customAuthDir.Load(); dir != nil {
		return *dir
	}
	return ""
}

// DataDir returns the Aviary data directory.
// Resolution order: SetDataDir value > XDG_CONFIG_HOME > ~/.config/aviary.
func DataDir() string {
	if dir := customDataDir.Load(); dir != nil && *dir != "" {
		return *dir
	}
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "aviary")
	}
	if testHome := goTestConfigHome(); testHome != "" {
		return filepath.Join(testHome, "aviary")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "aviary")
}

// CLIHomesDir is where aviary keeps the settings overlays it launches agent
// CLIs with, so their bookkeeping writes never reach the user's own files.
func CLIHomesDir() string { return filepath.Join(DataDir(), "cli-homes") }

// WorkspaceDir returns the current workspace root.
// Resolution order: SetWorkspaceDir value > process working directory.
func WorkspaceDir() string {
	if dir := customWorkspaceDir.Load(); dir != nil && *dir != "" {
		return *dir
	}
	wd, err := getwd()
	if err != nil {
		return "."
	}
	return wd
}

// SubDir returns the full path to a named subdirectory under DataDir.
func SubDir(name string) string {
	if name == DirAuth {
		if dir := sharedAuthDir(); dir != "" {
			return dir
		}
	}
	return filepath.Join(DataDir(), name)
}

// agentDirName converts an agent ID into the directory component used under
// agents/.
func agentDirName(agentID string) string {
	return sanitizeFileComponent(agentID)
}

// AgentDir returns the per-agent directory path: <datadir>/agents/<name>/.
func AgentDir(agentID string) string {
	return filepath.Join(DataDir(), DirAgents, agentDirName(agentID))
}

// AgentRulesPath returns the path for an agent's RULES.md file.
func AgentRulesPath(agentID string) string {
	return filepath.Join(AgentDir(agentID), "RULES.md")
}

var protectedAgentRootMarkdownFiles = map[string]struct{}{
	"AGENTS.MD": {},
	"MEMORY.MD": {},
	"RULES.MD":  {},
	"SYSTEM.MD": {},
}

func isProtectedAgentRootFile(file string) bool {
	_, ok := protectedAgentRootMarkdownFiles[strings.ToUpper(file)]
	return ok
}

// normalizeAgentFile validates and cleans a relative file path, allowing
// subdirectories. Returns the cleaned path.
func normalizeAgentFile(file string) (string, error) {
	file = strings.TrimSpace(file)
	if file == "" {
		return "", fmt.Errorf("file is required")
	}
	if filepath.IsAbs(file) {
		return "", fmt.Errorf("file must be relative to the agent directory")
	}
	clean := filepath.Clean(file)
	if clean == "." || clean == "" {
		return "", fmt.Errorf("file is required")
	}
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("file must stay within the agent directory")
	}
	return clean, nil
}

// agentFileWriteMu keeps another agent file write from landing between
// ReplaceAgentFile's check and its write.
var agentFileWriteMu sync.Mutex

// WriteAgentFile creates or replaces a file under an agent directory. file may
// be a relative path including subdirectories (e.g. notes/foo.txt).
func WriteAgentFile(agentID, file, content string) error {
	agentFileWriteMu.Lock()
	defer agentFileWriteMu.Unlock()
	return writeAgentFile(agentID, file, content)
}

// ReplaceAgentFile writes a file like WriteAgentFile, but only while it still
// holds previous: the content ReadAgentFile returned or the caller last wrote.
// A file that already holds content is not a conflict, so a retried write
// succeeds.
func ReplaceAgentFile(agentID, file, previous, content string) error {
	clean, err := normalizeAgentFile(file)
	if err != nil {
		return err
	}
	agentFileWriteMu.Lock()
	defer agentFileWriteMu.Unlock()
	data, err := os.ReadFile(filepath.Join(AgentDir(agentID), clean))
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	current := string(data)
	if err != nil || (current != previous && current != content) {
		return fmt.Errorf("refusing to overwrite %s: it changed since it was last read", clean)
	}
	return writeAgentFile(agentID, file, content)
}

func writeAgentFile(agentID, file, content string) error {
	clean, err := normalizeAgentFile(file)
	if err != nil {
		return err
	}
	path := filepath.Join(AgentDir(agentID), clean)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o600)
}

// DeleteAgentFile deletes a file from an agent directory, refusing directories.
// Root-level protected files (AGENTS.md, MEMORY.md, RULES.md, SYSTEM.md) cannot be deleted.
func DeleteAgentFile(agentID, file string) error {
	clean, err := normalizeAgentFile(file)
	if err != nil {
		return err
	}
	// Only protect root-level built-ins.
	if filepath.Base(clean) == clean && isProtectedAgentRootFile(clean) {
		return fmt.Errorf("%s is protected and cannot be deleted", clean)
	}
	path := filepath.Join(AgentDir(agentID), clean)
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		return fmt.Errorf("%s is a directory, not a file", clean)
	}
	return os.Remove(path)
}

// RenameAgentFile moves a file within an agent directory, refusing directories
// and refusing to replace an existing file. Root-level protected files cannot be renamed, nor can a
// file be renamed to one of their names.
func RenameAgentFile(agentID, from, to string) error {
	src, err := normalizeAgentFile(from)
	if err != nil {
		return err
	}
	dst, err := normalizeAgentFile(to)
	if err != nil {
		return err
	}
	for _, f := range []string{src, dst} {
		if filepath.Base(f) == f && isProtectedAgentRootFile(f) {
			return fmt.Errorf("%s is protected and cannot be renamed", f)
		}
	}
	if src == dst {
		return nil
	}
	root := AgentDir(agentID)
	srcPath := filepath.Join(root, src)
	dstPath := filepath.Join(root, dst)
	srcInfo, err := os.Stat(srcPath)
	if err != nil {
		return err
	}
	if srcInfo.IsDir() {
		return fmt.Errorf("%s is a directory, not a file", src)
	}
	// A case-only rename on a case-insensitive filesystem finds the source
	// itself at the destination; anything else there is a conflict.
	if dstInfo, err := os.Stat(dstPath); err == nil && !os.SameFile(srcInfo, dstInfo) {
		return fmt.Errorf("%s already exists", dst)
	}
	if err := os.MkdirAll(filepath.Dir(dstPath), 0o700); err != nil {
		return err
	}
	return os.Rename(srcPath, dstPath)
}

// ListAgentFiles returns all files under an agent directory, recursively
// including subdirectories. Returned paths are slash-delimited and relative to
// the agent dir. An agent without a directory has an empty, non-nil list.
func ListAgentFiles(agentID string) ([]string, error) {
	root := AgentDir(agentID)
	entries := []string{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}
		// WalkDir only visits paths beneath root, so Rel cannot fail.
		rel, _ := filepath.Rel(root, path)
		entries = append(entries, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		if os.IsNotExist(err) {
			return []string{}, nil
		}
		return nil, err
	}
	return entries, nil
}

// ErrNotText reports a file that is not UTF-8 text, such as an image. The web
// UI's Files page recognizes its message.
var ErrNotText = errors.New("file is not UTF-8 text")

// ReadAgentFile reads a text file's exact contents from an agent directory, so
// that writing them back leaves the file unchanged.
// file must be a relative path beneath the agent directory. A file that is not
// UTF-8 fails with ErrNotText, since its bytes would not survive as JSON text.
func ReadAgentFile(agentID, file string) (string, error) {
	root := AgentDir(agentID)
	clean, err := normalizeAgentFile(file)
	if err != nil {
		return "", err
	}

	// normalizeAgentFile has already rejected paths that escape root.
	path := filepath.Join(root, clean)
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(data) {
		return "", fmt.Errorf("%s: %w", filepath.ToSlash(clean), ErrNotText)
	}
	return string(data), nil
}

// codeFenceRE matches a line that opens a fenced code block, optionally as the
// first line of a list item.
var codeFenceRE = regexp.MustCompile("^\\s*(?:(?:[-*+]|\\d{1,9}[.)])\\s+)*(`{3,}[^`]*|~{3,}.*)$")

// StripMarkdownCommentLines removes HTML comments that start a line from
// markdown being fed into prompts, along with the lines they leave blank. Text
// after a comment, comments in fenced code blocks, and comments that are never
// closed are kept.
func StripMarkdownCommentLines(content string) string {
	var out strings.Builder
	fence := "" // the run of ` or ~ that opened the current code block
	for content != "" {
		if fence == "" {
			if rest, ok := cutLeadingComment(content); ok {
				content = rest
				continue
			}
		}
		line, rest, found := strings.Cut(content, "\n")
		fence = nextCodeFence(fence, strings.TrimSpace(line))
		out.WriteString(line)
		if found {
			out.WriteByte('\n')
		}
		content = rest
	}
	return out.String()
}

// cutLeadingComment removes the closed HTML comment that content's first line
// starts with, and the rest of the comment's last line when it is blank.
func cutLeadingComment(content string) (string, bool) {
	trimmed := strings.TrimLeft(content, " \t")
	if !strings.HasPrefix(trimmed, "<!--") {
		return content, false
	}
	// "<!-->" is a whole comment, so its dashes can also close it.
	_, after, closed := strings.Cut(trimmed[len("<!"):], "-->")
	if !closed {
		return content, false
	}
	line, next, _ := strings.Cut(after, "\n")
	if strings.TrimSpace(line) == "" {
		return next, true
	}
	indent := content[:len(content)-len(trimmed)]
	return indent + strings.TrimLeft(after, " \t"), true
}

// nextCodeFence returns the fence of the code block that is open after line,
// given the one open before it, or "" outside a code block.
func nextCodeFence(fence, line string) string {
	if fence != "" {
		if strings.HasPrefix(line, fence) && strings.Trim(line, fence[:1]) == "" {
			return ""
		}
		return fence
	}
	m := codeFenceRE.FindStringSubmatch(line)
	if m == nil {
		return ""
	}
	return m[1][:len(m[1])-len(strings.TrimLeft(m[1], m[1][:1]))]
}

// EnsureDirs creates all required data subdirectories.
func EnsureDirs() error {
	dirs := []string{
		DataDir(),
		SubDir(DirAgents),
		SubDir(DirCerts),
		SubDir(DirAuth),
		SubDir(DirProjects),
		SubDir(DirMedia),
		SubDir(DirUsage),
	}
	for _, d := range dirs {
		// A shared auth directory belongs to another data directory, which
		// this one never creates anything in.
		if d == sharedAuthDir() {
			continue
		}
		if err := os.MkdirAll(d, 0o700); err != nil {
			return fmt.Errorf("creating directory %s: %w", d, err)
		}
	}
	return nil
}

// JobPath returns the path for a job file under the agent's jobs directory:
// <datadir>/agents/<agentID>/jobs/<id>.json.
func JobPath(agentID, id string) string {
	return filepath.Join(AgentDir(agentID), "jobs", sanitizeFileComponent(id)+".json")
}

// FindJobPath scans all known agent directories and returns the full path
// for the first job file matching id. Returns "" when not found.
func FindJobPath(id string) string {
	agentsDir := filepath.Join(DataDir(), DirAgents)
	if entries, err := os.ReadDir(agentsDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			p := filepath.Join(agentsDir, e.Name(), "jobs", id+".json")
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	// Fallback: legacy flat jobs directory.
	p := filepath.Join(SubDir(DirJobs), id+".json")
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

// AllJobDirs returns all existing agents/<name>/jobs/ directory paths,
// plus the legacy jobs/ directory if it exists, for bulk job enumeration.
func AllJobDirs() []string {
	agentsDir := filepath.Join(DataDir(), DirAgents)
	var dirs []string
	if entries, err := os.ReadDir(agentsDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			d := filepath.Join(agentsDir, e.Name(), "jobs")
			if _, err := os.Stat(d); err == nil {
				dirs = append(dirs, d)
			}
		}
	}
	// Legacy fallback.
	if legacy := SubDir(DirJobs); func() bool {
		_, err := os.Stat(legacy)
		return err == nil
	}() {
		dirs = append(dirs, legacy)
	}
	return dirs
}

// TaskCompilePath returns the path for a task compile record under the agent's
// task_compiles directory: <datadir>/agents/<agentID>/task_compiles/<id>.json.
func TaskCompilePath(agentID, id string) string {
	return filepath.Join(AgentDir(agentID), "task_compiles", sanitizeFileComponent(id)+".json")
}

// FindTaskCompilePath scans all known agent directories and returns the full
// path for the first task compile record matching id. Returns "" when not found.
func FindTaskCompilePath(id string) string {
	agentsDir := filepath.Join(DataDir(), DirAgents)
	if entries, err := os.ReadDir(agentsDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			p := filepath.Join(agentsDir, e.Name(), "task_compiles", id+".json")
			if _, err := os.Stat(p); err == nil {
				return p
			}
		}
	}
	return ""
}

// AllTaskCompileDirs returns all existing agents/<name>/task_compiles/
// directory paths for bulk compile record enumeration.
func AllTaskCompileDirs() []string {
	agentsDir := filepath.Join(DataDir(), DirAgents)
	var dirs []string
	if entries, err := os.ReadDir(agentsDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			d := filepath.Join(agentsDir, e.Name(), "task_compiles")
			if _, err := os.Stat(d); err == nil {
				dirs = append(dirs, d)
			}
		}
	}
	return dirs
}

// MediaDir returns the root directory for persisted media artifacts.
func MediaDir() string {
	return SubDir(DirMedia)
}

// BrowserMediaDir returns the directory where browser screenshots are saved.
// Browser artifacts are global resources (browser is not per-agent).
func BrowserMediaDir() string {
	return filepath.Join(MediaDir(), "browser")
}

// IncomingMediaDir returns the directory where inbound channel media is saved.
func IncomingMediaDir(channelType string) string {
	return filepath.Join(MediaDir(), "incoming", sanitizeFileComponent(channelType))
}

// OutgoingMediaDir returns the directory where outbound channel media is saved.
func OutgoingMediaDir(channelType string) string {
	return filepath.Join(MediaDir(), "outgoing", sanitizeFileComponent(channelType))
}

// ScreenshotDir returns the directory where browser screenshots are saved.
// Deprecated: use BrowserMediaDir.
func ScreenshotDir() string {
	return BrowserMediaDir()
}

// SessionChannelsPath returns the path for the session's channel delivery
// config file: <datadir>/agents/<agentID>/sessions/<sessionID>.channels.json.
// It shares the same naming logic as SessionPath.
func SessionChannelsPath(agentID, sessionID string) string {
	p := SessionPath(agentID, sessionID)
	return strings.TrimSuffix(p, ".jsonl") + ".channels.json"
}

// SessionMetaPath returns the path for the sidecar metadata file for a session.
// It mirrors SessionPath but uses a .meta.json extension.
func SessionMetaPath(agentID, sessionID string) string {
	p := SessionPath(agentID, sessionID)
	return strings.TrimSuffix(p, ".jsonl") + ".meta.json"
}

// SessionPath returns the path for the given session file under the agent's
// sessions directory: <datadir>/agents/<agentID>/sessions/<sessionID>.jsonl.
func SessionPath(agentID, sessionID string) string {
	return filepath.Join(AgentDir(agentID), "sessions", sanitizeFileComponent(sessionID)+".jsonl")
}

// FindSessionPath locates the .jsonl file for sessionID under the given agent.
// Returns "" when not found.
func FindSessionPath(agentID, sessionID string) string {
	if strings.TrimSpace(agentID) == "" || strings.TrimSpace(sessionID) == "" {
		return ""
	}
	p := SessionPath(agentID, sessionID)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return ""
}

// NotesPath returns the path for the human-editable markdown notes file in the
// current workspace directory.
func NotesPath(_ string) string {
	return filepath.Join(WorkspaceDir(), "MEMORY.md")
}

// UsagePath returns the path to the global usage log file.
func UsagePath() string {
	return filepath.Join(SubDir(DirUsage), "usage.jsonl")
}

// DeletedSessionsPath returns the path to the log of deleted sessions' tombstones.
func DeletedSessionsPath() string {
	return filepath.Join(SubDir(DirUsage), "deleted_sessions.jsonl")
}

// CheckpointDir returns the directory where pending run checkpoints are stored
// for an agent: <datadir>/agents/<agentID>/checkpoints/.
func CheckpointDir(agentID string) string {
	return filepath.Join(AgentDir(agentID), "checkpoints")
}

// CheckpointPath returns the path for a specific run checkpoint file:
// <datadir>/agents/<agentID>/checkpoints/<checkpointID>.json.
func CheckpointPath(agentID, checkpointID string) string {
	return filepath.Join(CheckpointDir(agentID), sanitizeFileComponent(checkpointID)+".json")
}

func sanitizeFileComponent(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "default"
	}

	r := strings.NewReplacer(
		"<", "_",
		">", "_",
		":", "_",
		"\"", "_",
		"/", "_",
		"\\", "_",
		"|", "_",
		"?", "_",
		"*", "_",
	)
	// s is trimmed and non-empty, and every replacement is "_", so the
	// result is never empty and needs no further trimming.
	return r.Replace(s)
}
