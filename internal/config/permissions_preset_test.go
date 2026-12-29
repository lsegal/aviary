package config

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEffectivePermissionsPreset(t *testing.T) {
	tests := []struct {
		name  string
		perms *PermissionsConfig
		want  PermissionsPreset
	}{
		{"nil perms", nil, PermissionsPresetStandard},
		{"empty preset", &PermissionsConfig{}, PermissionsPresetStandard},
		{"standard", &PermissionsConfig{Preset: PermissionsPresetStandard}, PermissionsPresetStandard},
		{"full", &PermissionsConfig{Preset: PermissionsPresetFull}, PermissionsPresetFull},
		{"minimal", &PermissionsConfig{Preset: PermissionsPresetMinimal}, PermissionsPresetMinimal},
		{"unknown falls back to standard", &PermissionsConfig{Preset: "yolo"}, PermissionsPresetStandard},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, EffectivePermissionsPreset(tt.perms))
		})
	}
}

func TestIsValidPermissionsPreset(t *testing.T) {
	for _, p := range []PermissionsPreset{"", PermissionsPresetFull, PermissionsPresetStandard, PermissionsPresetMinimal} {
		assert.True(t, IsValidPermissionsPreset(p), "preset %q", p)
	}
	assert.False(t, IsValidPermissionsPreset("yolo"))
	assert.False(t, IsValidPermissionsPreset("Full"))
}

func TestCLIBuiltinToolsAllowed(t *testing.T) {
	tests := []struct {
		name  string
		perms *PermissionsConfig
		want  bool
	}{
		{"nil perms", nil, false},
		{"full without opt-in", &PermissionsConfig{Preset: PermissionsPresetFull}, false},
		{"opt-in with default preset", &PermissionsConfig{CLIBuiltinTools: true}, false},
		{"opt-in with standard", &PermissionsConfig{Preset: PermissionsPresetStandard, CLIBuiltinTools: true}, false},
		{"opt-in with minimal", &PermissionsConfig{Preset: PermissionsPresetMinimal, CLIBuiltinTools: true}, false},
		{"opt-in with unknown preset", &PermissionsConfig{Preset: "yolo", CLIBuiltinTools: true}, false},
		{"opt-in with full", &PermissionsConfig{Preset: PermissionsPresetFull, CLIBuiltinTools: true}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, CLIBuiltinToolsAllowed(tt.perms))
		})
	}
}

func TestToolGroup(t *testing.T) {
	tests := map[string]string{
		"ping":                "server",
		"server_restart":      "server",
		"config_get":          "server",
		"coding_skills_list":  "server",
		"web_search":          "search",
		"web_fetch":           "search",
		"skills_list":         "skills",
		"skill_run":           "skills",
		"exec":                "exec",
		"exec_command":        "exec",
		"file_write":          "file",
		"agent_file_write":    "agent",
		"memory_append":       "memory",
		"browser_open":        "browser",
		"project_job_stop":    "project",
		"standalone":          "standalone",
		"_leading_underscore": "_leading_underscore",
		"":                    "",
	}
	for name, want := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, want, ToolGroup(name))
		})
	}
}

func TestIsToolAllowedByPreset(t *testing.T) {
	tests := []struct {
		preset PermissionsPreset
		tool   string
		want   bool
	}{
		{PermissionsPresetFull, "exec", true},
		{PermissionsPresetFull, "file_write", true},
		{PermissionsPresetFull, "auth_set", true},

		{PermissionsPresetMinimal, "agent_run", false},
		{PermissionsPresetMinimal, "auth_set", false},
		{PermissionsPresetMinimal, "exec", false},
		{PermissionsPresetMinimal, "file_read", false},
		{PermissionsPresetMinimal, "ping", false},
		{PermissionsPresetMinimal, "browser_open", false},
		{PermissionsPresetMinimal, "skill_run", false},
		{PermissionsPresetMinimal, "usage_get", false},
		{PermissionsPresetMinimal, "project_status", false},
		{PermissionsPresetMinimal, "web_search", true},
		{PermissionsPresetMinimal, "memory_append", true},

		{"", "exec_command", false},
		{"", "web_search", true},
		{PermissionsPresetStandard, "server_restart", false},
		{PermissionsPresetStandard, "browser_open", true},

		// Unknown presets are not restricted here; callers normalize them
		// through EffectivePermissionsPreset first.
		{"yolo", "exec", true},
		{"yolo", "file_write", true},
	}
	for _, tt := range tests {
		t.Run(string(tt.preset)+"/"+tt.tool, func(t *testing.T) {
			assert.Equal(t, tt.want, IsToolAllowedByPreset(tt.preset, tt.tool))
		})
	}
}

func TestClampToolNamesForPreset(t *testing.T) {
	assert.Nil(t, ClampToolNamesForPreset(PermissionsPresetFull, nil))
	assert.Nil(t, ClampToolNamesForPreset(PermissionsPresetFull, []string{}))

	names := []string{"exec", "web_search", "file_write", "memory_append", "auth_set"}
	assert.Equal(t, names, ClampToolNamesForPreset(PermissionsPresetFull, names))
	assert.Equal(t, []string{"web_search", "memory_append"}, ClampToolNamesForPreset(PermissionsPresetStandard, names))
	assert.Equal(t, []string{"web_search", "memory_append"}, ClampToolNamesForPreset(PermissionsPresetMinimal, names))

	// Every name clamped away yields nil rather than an empty slice.
	assert.Nil(t, ClampToolNamesForPreset(PermissionsPresetMinimal, []string{"exec", "file_read", "ping"}))

	// The input slice is not modified.
	assert.Equal(t, []string{"exec", "web_search", "file_write", "memory_append", "auth_set"}, names)
}

// TestIsToolAllowedByPresetMatchesSharedTable guards the server against
// drifting from permissions_presets.json, the table the web settings page
// also reads (#3603).
func TestIsToolAllowedByPresetMatchesSharedTable(t *testing.T) {
	var table struct {
		BlockedToolGroups map[string][]string `json:"blockedToolGroups"`
	}
	data, err := os.ReadFile("permissions_presets.json")
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(data, &table))
	require.ElementsMatch(t, []string{"full", "standard", "minimal"}, slices.Collect(maps.Keys(table.BlockedToolGroups)))

	groups := map[string]string{
		"agent": "agent_run", "auth": "auth_set", "browser": "browser_open",
		"exec": "exec", "file": "file_read", "memory": "memory_get",
		"project": "project_status", "search": "web_search", "server": "ping",
		"skills": "skill_run", "usage": "usage_get",
	}
	for preset, blocked := range table.BlockedToolGroups {
		assert.ElementsMatch(t, blocked, PresetBlockedToolGroups(PermissionsPreset(preset)), preset)
		for group, tool := range groups {
			assert.Equal(t, !slices.Contains(blocked, group), IsToolAllowedByPreset(PermissionsPreset(preset), tool), "%s/%s", preset, tool)
		}
	}

	// The groups #3603 found disagreeing between the web and the server.
	assert.True(t, IsToolAllowedByPreset(PermissionsPresetStandard, "agent_run"))
	assert.False(t, IsToolAllowedByPreset(PermissionsPresetMinimal, "project_status"))
	assert.Equal(t, PresetBlockedToolGroups(PermissionsPresetStandard), PresetBlockedToolGroups(""))
	assert.Empty(t, PresetBlockedToolGroups("yolo"))
}

func TestMustParsePermissionsPresets(t *testing.T) {
	t.Run("valid table", func(t *testing.T) {
		got := mustParsePermissionsPresets([]byte(`{"blockedToolGroups":{"standard":["exec","fs"],"minimal":[]}}`))
		assert.Equal(t, map[PermissionsPreset][]string{
			PermissionsPresetStandard: {"exec", "fs"},
			"minimal":                 {},
		}, got)
	})

	t.Run("invalid json panics", func(t *testing.T) {
		defer func() {
			r := recover()
			require.NotNil(t, r, "expected a panic for invalid JSON")
			msg, ok := r.(string)
			require.True(t, ok, "panic value should be a string, got %T", r)
			assert.True(t, strings.HasPrefix(msg, "config: invalid permissions_presets.json: "), msg)
			assert.Greater(t, len(msg), len("config: invalid permissions_presets.json: "))
		}()
		mustParsePermissionsPresets([]byte("{"))
		t.Fatal("mustParsePermissionsPresets returned without panicking")
	})
}
