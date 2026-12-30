package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/support/templates"
)

const syncedByAviaryHeading = "## Synced by Aviary"
const syncedByAviaryComment = "<!-- This file is synced by Aviary"

// agentTemplateFS returns the embedded agent scaffold. Tests replace it to
// exercise read failures.
var agentTemplateFS = templates.Agent

// SyncAgentTemplate merges the embedded agent scaffold into an agent
// directory. Files that do not yet exist are created. Existing files are never
// deleted or replaced wholesale; for markdown files, only the "Synced by
// Aviary" section is updated when present in both source and destination.
func SyncAgentTemplate(agentID string) error {
	root := AgentDir(agentID)
	tmpl := agentTemplateFS()
	return fs.WalkDir(tmpl, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path == "." {
			return os.MkdirAll(root, 0o700)
		}

		target := filepath.Join(root, filepath.FromSlash(path))
		if d.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if filepath.Base(path) == ".gitkeep" {
			return nil
		}
		// WalkDir visits each directory before its files, so the parent of
		// target has already been created above.
		srcData, err := fs.ReadFile(tmpl, path)
		if err != nil {
			return err
		}
		srcData = bytes.ReplaceAll(srcData, []byte("\r\n"), []byte("\n"))
		destData, err := os.ReadFile(target)
		if err != nil {
			if os.IsNotExist(err) {
				return os.WriteFile(target, srcData, 0o600)
			}
			return err
		}
		if len(destData) == 0 {
			return os.WriteFile(target, srcData, 0o600)
		}

		merged, changed := mergeTemplateFile(path, srcData, destData)
		if !changed {
			return nil
		}
		return os.WriteFile(target, merged, 0o600)
	})
}

func mergeTemplateFile(path string, srcData, destData []byte) ([]byte, bool) {
	if !strings.EqualFold(filepath.Ext(path), ".md") {
		return destData, false
	}
	if strings.EqualFold(filepath.Base(path), "AGENTS.md") {
		merged, changed := replaceAgentsTemplatePrefix(string(destData), string(srcData))
		if !changed {
			return destData, false
		}
		return []byte(merged), true
	}
	merged, changed := replaceSyncedMarkdownSection(string(destData), string(srcData))
	if !changed {
		return destData, false
	}
	return []byte(merged), true
}

func replaceAgentsTemplatePrefix(dest, src string) (string, bool) {
	if !strings.Contains(dest, syncedByAviaryComment) {
		return dest, false
	}
	if dest == src {
		return dest, false
	}
	return src, true
}

func replaceSyncedMarkdownSection(dest, src string) (string, bool) {
	destStart, destEnd, destSection, ok := syncedMarkdownSection(dest)
	if !ok {
		return dest, false
	}
	_, _, srcSection, ok := syncedMarkdownSection(src)
	if !ok || destSection == srcSection {
		return dest, false
	}
	var buf bytes.Buffer
	buf.WriteString(dest[:destStart])
	buf.WriteString(srcSection)
	buf.WriteString(dest[destEnd:])
	return buf.String(), true
}

func syncedMarkdownSection(content string) (start, end int, section string, ok bool) {
	idx := strings.Index(content, syncedByAviaryHeading)
	if idx < 0 {
		return 0, 0, "", false
	}

	sectionEnd := len(content)
	afterHeading := idx + len(syncedByAviaryHeading)
	searchFrom := afterHeading
	if searchFrom < len(content) && content[searchFrom] == '\r' {
		searchFrom++
	}
	if searchFrom < len(content) && content[searchFrom] == '\n' {
		searchFrom++
	}

	for pos := searchFrom; pos < len(content); {
		lineEnd := strings.IndexByte(content[pos:], '\n')
		next := len(content)
		if lineEnd >= 0 {
			next = pos + lineEnd + 1
		}
		line := strings.TrimSpace(content[pos:next])
		if strings.HasPrefix(line, "#") && !strings.HasPrefix(line, syncedByAviaryHeading) {
			sectionEnd = pos
			break
		}
		pos = next
	}

	return idx, sectionEnd, content[idx:sectionEnd], true
}

// EnsureNewAgentTemplates syncs the embedded scaffold for agents that are
// present in next but absent from prev.
func EnsureNewAgentTemplates(prev, next *config.Config) error {
	if next == nil {
		return nil
	}
	prevAgents := map[string]struct{}{}
	if prev != nil {
		for _, agent := range prev.Agents {
			prevAgents[agent.Name] = struct{}{}
		}
	}
	for _, agent := range next.Agents {
		if _, ok := prevAgents[agent.Name]; ok {
			continue
		}
		if err := SyncAgentTemplate(agent.Name); err != nil {
			return fmt.Errorf("syncing template for agent %q: %w", agent.Name, err)
		}
	}
	return nil
}

// AgentRename names an agent a config save renames: the name it had in the
// previous config and the name it has in the next.
type AgentRename struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// RenameMatchingAgentDirs renames on-disk agent directories for agents a
// config save renamed. Each rename in renames whose From is an agent only prev
// has and whose To is one only next has is applied whatever else changed
// (#3619). The remaining removed and added agents are paired when their
// configs differ only by name; ambiguous matches are ignored, and genuinely
// new agents are left for template sync.
func RenameMatchingAgentDirs(prev, next *config.Config, renames []AgentRename) error {
	if prev == nil || next == nil {
		return nil
	}

	prevByName := make(map[string]config.AgentConfig, len(prev.Agents))
	nextByName := make(map[string]config.AgentConfig, len(next.Agents))
	for _, agent := range prev.Agents {
		prevByName[agent.Name] = agent
	}
	for _, agent := range next.Agents {
		nextByName[agent.Name] = agent
	}

	pairs := ExplicitAgentRenames(prev, next, renames)
	renamedFrom := make(map[string]struct{}, len(pairs))
	renamedTo := make(map[string]struct{}, len(pairs))
	for _, rename := range pairs {
		renamedFrom[rename.From] = struct{}{}
		renamedTo[rename.To] = struct{}{}
	}

	removed := make([]config.AgentConfig, 0)
	added := make([]config.AgentConfig, 0)
	for _, agent := range prev.Agents {
		_, kept := nextByName[agent.Name]
		_, explicit := renamedFrom[agent.Name]
		if !kept && !explicit {
			removed = append(removed, agent)
		}
	}
	for _, agent := range next.Agents {
		_, existed := prevByName[agent.Name]
		_, explicit := renamedTo[agent.Name]
		if !existed && !explicit {
			added = append(added, agent)
		}
	}

	usedAdded := make(map[int]struct{})
	for _, oldAgent := range removed {
		matchIdx := -1
		oldKey := agentConfigRenameKey(oldAgent)
		for idx, newAgent := range added {
			if _, used := usedAdded[idx]; used {
				continue
			}
			if oldKey != agentConfigRenameKey(newAgent) {
				continue
			}
			if matchIdx >= 0 {
				matchIdx = -1
				break
			}
			matchIdx = idx
		}
		if matchIdx < 0 {
			continue
		}
		usedAdded[matchIdx] = struct{}{}
		pairs = append(pairs, AgentRename{From: oldAgent.Name, To: added[matchIdx].Name})
	}

	for _, rename := range pairs {
		if err := renameAgentDir(rename.From, rename.To); err != nil {
			return err
		}
	}

	return nil
}

// ExplicitAgentRenames returns the renames that rename an agent only prev
// has to one only next has, each agent at most once, in order.
func ExplicitAgentRenames(prev, next *config.Config, renames []AgentRename) []AgentRename {
	if prev == nil || next == nil {
		return nil
	}
	inPrev := make(map[string]bool, len(prev.Agents))
	inNext := make(map[string]bool, len(next.Agents))
	for _, agent := range prev.Agents {
		inPrev[agent.Name] = true
	}
	for _, agent := range next.Agents {
		inNext[agent.Name] = true
	}
	usedFrom := make(map[string]bool, len(renames))
	usedTo := make(map[string]bool, len(renames))
	out := make([]AgentRename, 0, len(renames))
	for _, rename := range renames {
		from, to := strings.TrimSpace(rename.From), strings.TrimSpace(rename.To)
		if !inPrev[from] || inNext[from] || !inNext[to] || inPrev[to] {
			continue
		}
		if usedFrom[from] || usedTo[to] {
			continue
		}
		usedFrom[from], usedTo[to] = true, true
		out = append(out, AgentRename{From: from, To: to})
	}
	return out
}

// renameAgentDir moves agent from's data directory to agent to's. A missing
// source is skipped, and a target holding more than the template is kept.
func renameAgentDir(from, to string) error {
	oldDir := AgentDir(from)
	newDir := AgentDir(to)
	if oldDir == newDir {
		return nil
	}

	if _, err := os.Stat(oldDir); err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("stat old agent dir for %q: %w", from, err)
	}
	if _, err := os.Stat(newDir); err == nil {
		// If the target exists but appears to contain only scaffold/template
		// files (i.e. it was created by SyncAgentTemplate rather than
		// containing real user data), remove it so we can perform the
		// rename. If it contains any non-template files, skip the rename.
		isTemplateOnly, tErr := isTemplateOnlyDir(newDir)
		if tErr != nil {
			return fmt.Errorf("stat new agent dir for %q: %w", to, tErr)
		}
		if !isTemplateOnly {
			return nil
		}
		if err := os.RemoveAll(newDir); err != nil {
			return fmt.Errorf("remove template dir %q: %w", newDir, err)
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat new agent dir for %q: %w", to, err)
	}
	// oldDir exists and agent directory names are single path components,
	// so newDir's parent (the agents directory) already exists.
	if err := os.Rename(oldDir, newDir); err != nil {
		return fmt.Errorf("rename agent dir %q -> %q: %w", from, to, err)
	}
	return nil
}

func agentConfigRenameKey(agent config.AgentConfig) string {
	// Build a canonical representation that ignores the agent name and
	// normalizes empty slices/maps so logically-identical configs compare equal
	// even when zero-valued fields differ (nil vs empty slice).
	type canonAgent struct {
		Model        config.ModelList          `json:"model,omitempty"`
		ModelBalance string                    `json:"model_balance,omitempty"`
		Fallbacks    []string                  `json:"fallbacks,omitempty"`
		Memory       string                    `json:"memory,omitempty"`
		MemoryTokens int                       `json:"memory_tokens,omitempty"`
		CompactKeep  int                       `json:"compact_keep,omitempty"`
		WorkingDir   string                    `json:"working_dir,omitempty"`
		Rules        string                    `json:"rules,omitempty"`
		Permissions  *config.PermissionsConfig `json:"permissions,omitempty"`
		Channels     []config.ChannelConfig    `json:"channels,omitempty"`
		Tasks        []config.TaskConfig       `json:"tasks,omitempty"`
	}

	c := canonAgent{
		Model:        agent.Model,
		ModelBalance: agent.ModelBalance,
		Fallbacks:    agent.Fallbacks,
		Memory:       agent.Memory,
		MemoryTokens: agent.MemoryTokens,
		CompactKeep:  agent.CompactKeep,
		WorkingDir:   agent.WorkingDir,
		Rules:        agent.Rules,
		Permissions:  agent.Permissions,
		Channels:     agent.Channels,
		Tasks:        agent.Tasks,
	}

	// Normalize empty slices to nil so that [] vs nil don't affect equality.
	if len(c.Fallbacks) == 0 {
		c.Fallbacks = nil
	}
	if len(c.Channels) == 0 {
		c.Channels = nil
	}
	if len(c.Tasks) == 0 {
		c.Tasks = nil
	}

	// Every field marshals without error: none holds a channel, function,
	// non-finite float, or a custom marshaler that can fail.
	data, _ := json.Marshal(c)
	return string(data)
}

// generatedOnlyAgentDirs are agent subdirectories Aviary creates at runtime
// that are not part of the embedded scaffold. They count as template-only
// while they hold nothing but an optional .gitkeep.
var generatedOnlyAgentDirs = []string{"task_compiles"}

var errNotTemplateOnly = errors.New("not template-only")

// agentTemplatePaths returns every path in the embedded agent scaffold,
// slash-separated and relative to the scaffold root, mapped to whether it is a
// directory.
func agentTemplatePaths() (map[string]bool, error) {
	paths := map[string]bool{}
	err := fs.WalkDir(agentTemplateFS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if path != "." {
			paths[path] = d.IsDir()
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, name := range generatedOnlyAgentDirs {
		paths[name] = true
	}
	return paths, nil
}

// isTemplateOnlyDir returns true when dir contains only files and directories
// from the embedded agent scaffold (as created by SyncAgentTemplate), plus
// empty generated-only directories. Any extra file or directory, such as a
// session log, causes it to return false. An empty tree returns false.
func isTemplateOnlyDir(dir string) (bool, error) {
	allowed, err := agentTemplatePaths()
	if err != nil {
		return false, err
	}

	markerFound := false
	err = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		isDir, ok := allowed[rel]
		if !ok && !d.IsDir() && d.Name() == ".gitkeep" {
			// Placeholder files are fine in any scaffold directory.
			isDir, ok = false, allowed[filepath.ToSlash(filepath.Dir(rel))]
		}
		if !ok || isDir != d.IsDir() {
			return errNotTemplateOnly
		}
		if !d.IsDir() {
			markerFound = true
		}
		return nil
	})
	if errors.Is(err, errNotTemplateOnly) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return markerFound, nil
}
