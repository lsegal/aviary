package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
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
