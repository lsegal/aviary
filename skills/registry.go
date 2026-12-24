// Package skills provides discovery and loading for builtin and installed skills.
package skills

import (
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/lsegal/aviary"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/update"
)

//go:embed */*
var builtinFS embed.FS

// builtinSource holds the builtin skills, read from the checkout in dev so
// edits to them take effect without a restart.
var builtinSource = sync.OnceValue(func() fs.FS { return update.DevAssets(builtinFS, "skills") })

// Definition describes a skill that can be listed or installed.
type Definition struct {
	Name           string         `json:"name"`
	Description    string         `json:"description"`
	Content        string         `json:"content"`
	Path           string         `json:"path"`
	Installed      bool           `json:"installed"`
	Enabled        bool           `json:"enabled"`
	Source         string         `json:"source"` // "builtin" or "disk"
	SettingsSchema map[string]any `json:"settings_schema,omitempty"`
	// Error says why the skill failed to load. Such a skill is listed so the
	// problem is visible, but it is never enabled.
	Error string `json:"error,omitempty"`
	// Warnings lists name collisions this skill won.
	Warnings []string              `json:"warnings,omitempty"`
	Runtime  *RuntimeConfiguration `json:"-"`

	hasManifest bool
}

type manifest struct {
	Runtime  *RuntimeConfiguration `json:"runtime,omitempty"`
	Settings map[string]any        `json:"settings,omitempty"`
}

// RuntimeConfiguration describes how a skill directory registers an executable MCP tool.
type RuntimeConfiguration struct {
	Type                    string            `json:"type,omitempty"`
	Binary                  string            `json:"binary,omitempty"`
	BinarySetting           string            `json:"binary_setting,omitempty"`
	Args                    []string          `json:"args,omitempty"`
	StripArgs               []string          `json:"strip_args,omitempty"`
	StripValueFlags         []string          `json:"strip_value_flags,omitempty"`
	StripArgPrefixes        []string          `json:"strip_arg_prefixes,omitempty"`
	TopLevelSkipValueFlags  []string          `json:"top_level_skip_value_flags,omitempty"`
	TopLevelSkipArgPrefixes []string          `json:"top_level_skip_arg_prefixes,omitempty"`
	AllowedCommands         []string          `json:"allowed_commands,omitempty"`
	AllowedCommandsSetting  string            `json:"allowed_commands_setting,omitempty"`
	Env                     map[string]string `json:"env,omitempty"`
	EnvFromTopLevel         string            `json:"env_from_top_level,omitempty"`
}

type frontmatter struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// InstalledDir returns the on-disk directory for user-installed skills.
func InstalledDir() string {
	return filepath.Join(config.BaseDir(), "skills")
}

// AgentsInstalledDir returns the shared agent-skills directory.
func AgentsInstalledDir() string {
	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		return filepath.Join(".agents", "skills")
	}
	return filepath.Join(home, ".agents", "skills")
}

// InstalledDirs returns all on-disk directories used for user-installed skills.
func InstalledDirs() []string {
	dirs := []string{InstalledDir(), AgentsInstalledDir()}
	out := make([]string, 0, len(dirs))
	seen := make(map[string]struct{}, len(dirs))
	for _, dir := range dirs {
		// filepath.Clean never returns "", so a blank entry becomes ".".
		dir = filepath.Clean(strings.TrimSpace(dir))
		if _, ok := seen[dir]; ok {
			continue
		}
		seen[dir] = struct{}{}
		out = append(out, dir)
	}
	return out
}

// ListInstalled returns all bundled and on-disk skills.
//
// Precedence is, from lowest to highest: bundled skills, ~/.agents/skills,
// then ~/.config/aviary/skills, so Aviary's own directory beats the shared
// one. Within one directory the first skill found in lexical path order
// wins. Every collision is logged and recorded as a warning on the skill
// that won. A disk skill that replaces a bundled skill with a runtime tool
// but has no aviary-skill.json of its own keeps the bundled runtime and
// settings, so overriding a skill's instructions does not switch its tool off.
func ListInstalled(cfg *config.Config) ([]Definition, error) {
	byName := map[string]Definition{}
	builtinByName := map[string]Definition{}

	builtin, err := loadEmbedded()
	if err != nil {
		return nil, err
	}
	for _, sk := range builtin {
		byName[sk.Name] = sk
		builtinByName[sk.Name] = sk
	}

	dirs := InstalledDirs()
	for i := len(dirs) - 1; i >= 0; i-- {
		disk, err := loadDisk(dirs[i])
		if err != nil {
			return nil, err
		}
		// Within a directory the first skill of a name wins.
		inDir := map[string]Definition{}
		for _, sk := range disk {
			// The skills Aviary ships share ~/.agents/skills but are for
			// providers, not Aviary's own agents.
			if slices.Contains(aviary.CodingSkillNames, sk.Name) {
				continue
			}
			if first, ok := inDir[sk.Name]; ok {
				inDir[sk.Name] = shadow(first, sk)
				continue
			}
			inDir[sk.Name] = sk
		}
		for name, sk := range inDir {
			if prev, ok := byName[name]; ok && prev.Source != "builtin" {
				sk = shadow(sk, prev)
			}
			if b, ok := builtinByName[name]; ok {
				sk = overrideBuiltin(sk, b)
			}
			byName[name] = sk
		}
	}

	out := make([]Definition, 0, len(byName))
	for _, sk := range byName {
		if sk.Error != "" {
			logOnce("skills: skill failed to load", "skill", sk.Name, "path", sk.Path, "err", sk.Error)
		}
		for _, w := range sk.Warnings {
			logOnce("skills: "+w, "skill", sk.Name, "path", sk.Path)
		}
		out = append(out, markEnabled(sk, cfg))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// shadow records on winner that it hides loser, a skill of the same name.
func shadow(winner, loser Definition) Definition {
	winner.Warnings = append(slices.Clone(winner.Warnings), fmt.Sprintf("shadows %s, which has the same name", loser.Path))
	return winner
}

// overrideBuiltin records on sk, a disk skill, that it replaces the bundled
// skill b. A disk skill without a manifest of its own keeps the bundled
// skill's runtime tool and settings.
func overrideBuiltin(sk, b Definition) Definition {
	msg := "overrides builtin " + b.Name
	if !sk.hasManifest && sk.Error == "" {
		sk.Runtime = b.Runtime
		sk.SettingsSchema = b.SettingsSchema
		if b.Runtime != nil {
			msg += "; keeps its runtime tool"
		}
	}
	sk.Warnings = append(slices.Clone(sk.Warnings), msg)
	return sk
}

// loggedMessages holds the skill problems already logged, so a skill listed
// on every request is reported once rather than every time.
var loggedMessages sync.Map

func logOnce(msg string, args ...any) {
	key := fmt.Sprint(append([]any{msg}, args...)...)
	if _, seen := loggedMessages.LoadOrStore(key, struct{}{}); seen {
		return
	}
	slog.Warn(msg, args...)
}

func markEnabled(sk Definition, cfg *config.Config) Definition {
	if sk.Error != "" {
		// A skill that failed to load has nothing usable to enable.
		sk.Enabled = false
		return sk
	}
	if cfg != nil && cfg.Skills != nil {
		if skillCfg, ok := cfg.Skills[sk.Name]; ok {
			sk.Enabled = skillCfg.Enabled
		}
	}
	return sk
}

func loadEmbedded() ([]Definition, error) {
	builtin := builtinSource()
	matches, err := fs.Glob(builtin, "*/SKILL.md")
	if err != nil {
		return nil, err
	}
	out := make([]Definition, 0, len(matches))
	for _, match := range matches {
		data, err := fs.ReadFile(builtin, match)
		if err != nil {
			return nil, err
		}
		name := filepath.Base(filepath.Dir(match))
		var mf manifest
		manifestPath := path.Join(path.Dir(match), "aviary-skill.json")
		if manifestData, err := fs.ReadFile(builtin, manifestPath); err == nil {
			if err := json.Unmarshal(manifestData, &mf); err != nil {
				return nil, err
			}
		}
		sk, err := parseSkill(name, string(data), mf)
		if err != nil {
			return nil, err
		}
		sk.Path = match
		sk.Installed = true
		sk.Source = "builtin"
		out = append(out, sk)
	}
	return out, nil
}

func loadDisk(root string) ([]Definition, error) {
	info, err := os.Stat(root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if !info.IsDir() {
		return nil, nil
	}

	var out []Definition
	err = walkFollowingSymlinks(root, map[string]struct{}{}, func(path string, isDir bool) error {
		if isDir || !strings.EqualFold(filepath.Base(path), "SKILL.md") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		dir := filepath.Dir(path)
		name := filepath.Base(dir)
		var mf manifest
		hasManifest := false
		var manifestErr error
		if manifestData, err := os.ReadFile(filepath.Join(dir, "aviary-skill.json")); err == nil {
			hasManifest = true
			if err := json.Unmarshal(manifestData, &mf); err != nil {
				// A bad manifest affects only its own skill.
				mf = manifest{}
				manifestErr = err
			}
		}
		sk, err := parseSkill(name, string(data), mf)
		if err != nil {
			sk = Definition{Name: name, Error: "invalid frontmatter: " + err.Error()}
		} else if manifestErr != nil {
			sk.Error = "invalid aviary-skill.json: " + manifestErr.Error()
		}
		sk.Path = path
		sk.Installed = true
		sk.Source = "disk"
		sk.hasManifest = hasManifest
		out = append(out, sk)
		return nil
	})
	return out, err
}

// walkFollowingSymlinks calls fn for dir and for every directory and file
// below it, in lexical order, following symlinked directories. Paths keep the
// form they have under dir rather than their resolved targets. visited holds
// the real paths of directories already walked, so a symlink loop or a target
// linked twice is walked once. Unreadable entries are skipped.
func walkFollowingSymlinks(dir string, visited map[string]struct{}, fn func(path string, isDir bool) error) error {
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return nil
	}
	if _, ok := visited[resolved]; ok {
		return nil
	}
	visited[resolved] = struct{}{}
	if err := fn(dir, true); err != nil {
		return err
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		info, err := os.Stat(path) // follows symlinks
		if err != nil {
			continue
		}
		if info.IsDir() {
			err = walkFollowingSymlinks(path, visited, fn)
		} else {
			err = fn(path, false)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// parseSkill reads a SKILL.md, taking its name and description from YAML
// frontmatter when present. Line endings may be LF or CRLF, and a leading
// byte order mark is ignored.
func parseSkill(defaultName, raw string, mf manifest) (Definition, error) {
	raw = strings.TrimPrefix(raw, "\ufeff")
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	sk := Definition{
		Name:           defaultName,
		Content:        strings.TrimSpace(raw),
		SettingsSchema: mf.Settings,
		Runtime:        mf.Runtime,
	}
	if !strings.HasPrefix(raw, "---\n") {
		return sk, nil
	}
	rest := strings.TrimPrefix(raw, "---\n")
	var header, body string
	if idx := strings.Index(rest, "\n---\n"); idx >= 0 {
		header, body = rest[:idx], rest[idx+5:]
	} else if strings.HasSuffix(rest, "\n---") {
		header = strings.TrimSuffix(rest, "\n---")
	} else {
		return sk, nil
	}
	var fm frontmatter
	if err := yaml.Unmarshal([]byte(header), &fm); err != nil {
		return Definition{}, err
	}
	if strings.TrimSpace(fm.Name) != "" {
		sk.Name = strings.TrimSpace(fm.Name)
	}
	sk.Description = strings.TrimSpace(fm.Description)
	sk.Content = strings.TrimSpace(body)
	return sk, nil
}
