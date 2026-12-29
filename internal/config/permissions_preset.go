package config

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
)

// permissionsPresetsJSON is the tool-group table shared with the web UI
// (web/src/lib/toolPermissions.ts imports the same file), so the groups a
// preset blocks cannot drift between the server and the settings page.
//
//go:embed permissions_presets.json
var permissionsPresetsJSON []byte

type permissionsPresetTable struct {
	BlockedToolGroups map[PermissionsPreset][]string `json:"blockedToolGroups"`
}

var presetBlockedToolGroups = mustParsePermissionsPresets(permissionsPresetsJSON)

func mustParsePermissionsPresets(data []byte) map[PermissionsPreset][]string {
	var table permissionsPresetTable
	if err := json.Unmarshal(data, &table); err != nil {
		panic("config: invalid permissions_presets.json: " + err.Error())
	}
	return table.BlockedToolGroups
}

// PresetBlockedToolGroups returns the tool groups preset blocks. Unknown
// presets block nothing; callers normalize through EffectivePermissionsPreset.
func PresetBlockedToolGroups(preset PermissionsPreset) []string {
	if preset == "" {
		preset = PermissionsPresetStandard
	}
	return slices.Clone(presetBlockedToolGroups[preset])
}

// PermissionsPreset defines the maximum tool surface an agent may use.
type PermissionsPreset string

const (
	// PermissionsPresetFull allows every available tool group.
	PermissionsPresetFull PermissionsPreset = "full"
	// PermissionsPresetStandard blocks higher-risk local and server tools.
	PermissionsPresetStandard PermissionsPreset = "standard"
	// PermissionsPresetMinimal allows only the smallest safe subset of tools.
	PermissionsPresetMinimal PermissionsPreset = "minimal"
)

// EffectivePermissionsPreset returns the runtime preset, defaulting to standard.
func EffectivePermissionsPreset(perms *PermissionsConfig) PermissionsPreset {
	if perms == nil {
		return PermissionsPresetStandard
	}
	switch perms.Preset {
	case PermissionsPresetFull:
		return PermissionsPresetFull
	case PermissionsPresetMinimal:
		return PermissionsPresetMinimal
	case "", PermissionsPresetStandard:
		return PermissionsPresetStandard
	default:
		return PermissionsPresetStandard
	}
}

// IsValidPermissionsPreset reports whether preset is a recognized preset value.
func IsValidPermissionsPreset(preset PermissionsPreset) bool {
	switch preset {
	case "", PermissionsPresetFull, PermissionsPresetStandard, PermissionsPresetMinimal:
		return true
	default:
		return false
	}
}

// CLIBuiltinToolsAllowed reports whether a CLI-backed agent may use the CLI's
// own shell, file-edit and web tools: only with the full preset and an
// explicit cli_builtin_tools opt-in.
func CLIBuiltinToolsAllowed(perms *PermissionsConfig) bool {
	return perms != nil && perms.CLIBuiltinTools && EffectivePermissionsPreset(perms) == PermissionsPresetFull
}

// ToolGroup returns the logical tool group used by permissions presets and the UI.
func ToolGroup(name string) string {
	switch {
	case name == "ping", strings.HasPrefix(name, "server_"), strings.HasPrefix(name, "config_"), strings.HasPrefix(name, "coding_skills_"):
		return "server"
	case strings.HasPrefix(name, "web_"):
		return "search"
	case name == "skills_list", strings.HasPrefix(name, "skill_"):
		return "skills"
	case name == "exec", strings.HasPrefix(name, "exec_"):
		return "exec"
	case strings.HasPrefix(name, "file_"):
		return "file"
	default:
		group, _, _ := strings.Cut(name, "_")
		if group == "" {
			return name
		}
		return group
	}
}

// IsToolAllowedByPreset reports whether toolName may be enabled for preset.
func IsToolAllowedByPreset(preset PermissionsPreset, toolName string) bool {
	if preset == "" {
		preset = PermissionsPresetStandard
	}
	return !slices.Contains(presetBlockedToolGroups[preset], ToolGroup(toolName))
}

// ClampToolNamesForPreset filters tool names to those accessible under preset.
func ClampToolNamesForPreset(preset PermissionsPreset, names []string) []string {
	if len(names) == 0 {
		return nil
	}
	out := make([]string, 0, len(names))
	for _, name := range names {
		if IsToolAllowedByPreset(preset, name) {
			out = append(out, name)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
