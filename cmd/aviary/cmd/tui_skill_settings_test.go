package cmd

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/skills"
)

func TestApplySkillSettingFieldsNilSettings(t *testing.T) {
	fields := []skillSettingField{
		{key: "binary", input: newInput("", "  /opt/bin  ")},
		{key: "list", array: true, input: newInput("", "a, , b")},
		{key: "empty", input: newInput("", "   ")},
	}
	got := applySkillSettingFields(nil, fields)
	assert.Equal(t, map[string]any{"binary": "/opt/bin", "list": []string{"a", "b"}}, got)

	// Nothing to write into nil settings stays nil.
	assert.Nil(t, applySkillSettingFields(nil, fields[2:]))
	assert.Nil(t, applySkillSettingFields(nil, nil))
}

func TestLoadSettingFieldsCursorOutOfRange(t *testing.T) {
	stale := []skillSettingField{{key: "stale"}}
	for _, cursor := range []int{-1, 0, 1} {
		m := skillMgrModel{cfg: &config.Config{}, cursor: cursor, fields: stale}
		m.loadSettingFields()
		assert.Nil(t, m.fields, "cursor %d", cursor)
	}
}

func TestApplySettingsCreatesSkillsMap(t *testing.T) {
	cfg := &config.Config{}
	require.Nil(t, cfg.Skills)
	m := skillMgrModel{
		cfg:       cfg,
		installed: []skills.Definition{{Name: "himalaya"}},
		fields:    []skillSettingField{{key: "binary", input: newInput("", "/opt/himalaya")}},
	}
	m.applySettings()
	require.NotNil(t, cfg.Skills)
	assert.Equal(t, config.SkillConfig{Settings: map[string]any{"binary": "/opt/himalaya"}}, cfg.Skills["himalaya"])
}
