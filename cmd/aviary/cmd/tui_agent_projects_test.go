package cmd

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

// openAgentProjects opens the Projects list of the agent at index.
func openAgentProjects(t *testing.T, cfg *config.Config, index int) agentMgrModel {
	t.Helper()
	m := newAgentMgrModel(cfg, filepath.Join(t.TempDir(), "aviary.yaml"))
	m.beginEdit(index, false)
	m.editCursor = editItemProjects
	m, _ = pressAgent(t, m, "enter")
	require.Equal(t, agentModeProjects, m.mode)
	return m
}

func TestAgentProjectsAddEditRemoveAndSave(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{
		Name: "bot", Model: config.Models("p/m"),
		Channels: []config.ChannelConfig{{Type: "slack", Name: "ops"}},
	}}}
	m := openAgentProjects(t, cfg, 0)
	assert.Contains(t, m.View(), "No projects configured.")

	// Add a project with every field set.
	m, _ = pressAgent(t, m, "n")
	require.Equal(t, agentModeProjectEdit, m.mode)
	for _, f := range []struct {
		cursor int
		value  string
	}{
		{projFieldIdxTarget, "lsegal/aviary"},
		{projFieldIdxFilter, "label:bug   is:open"},
		{projFieldIdxFinishedTTL, "3d"},
		{projFieldIdxConcurrency, "4"},
		{projFieldIdxReserve, "2"},
		{projFieldIdxReportsAgent, "bot"},
		{projFieldIdxReportsTargets, "channel:ops, session:main"},
		{projFieldIdxReportsEvents, "Merged, failed"},
	} {
		m.fieldCursor = f.cursor
		m, _ = pressAgent(t, m, "enter")
		m = typeAgentText(t, m, f.value)
		require.Equal(t, agentModeProjectEdit, m.mode)
	}
	m.fieldCursor = projFieldIdxMode
	m, _ = pressAgent(t, m, "enter")
	assert.Equal(t, "watch", m.project.Mode)
	m, _ = pressAgent(t, m, "enter")
	assert.Equal(t, "manual", m.project.Mode)
	assert.Contains(t, m.View(), "channel:ops, session:main")

	m.fieldCursor = projFieldIdxSave
	m, _ = pressAgent(t, m, "enter")
	require.Equal(t, "", m.err)
	require.Equal(t, agentModeProjects, m.mode)
	want := config.ProjectConfig{
		Target: "lsegal/aviary", Filter: []string{"label:bug is:open"}, Mode: "manual", FinishedTTL: "3d", Concurrency: new(4), Reserve: new(2),
		Reports: &config.ProjectReportsConfig{Agent: "bot", Targets: []string{"channel:ops", "session:main"}, Events: []string{"merged", "failed"}},
	}
	assert.Equal(t, config.AgentProjectsConfig{want}, m.draft.Projects)
	assert.Empty(t, cfg.Agents[0].Projects, "nothing reaches the config before the agent is saved")
	assert.Contains(t, m.View(), "reports via bot")

	// Edit it: cycling the mode back to the shared one and listing every
	// event clears both overrides. Edits never reach the stored reports.
	m, _ = pressAgent(t, m, "enter")
	m.fieldCursor = projFieldIdxMode
	m, _ = pressAgent(t, m, "enter")
	assert.Equal(t, "", m.project.Mode)
	assert.Contains(t, m.View(), "shared mode")
	m.fieldCursor = projFieldIdxReportsEvents
	m, _ = pressAgent(t, m, "enter")
	m = typeAgentText(t, m, "waiting, merged, failed")
	assert.Equal(t, []string{"merged", "failed"}, m.draft.Projects[0].Reports.Events)
	m.fieldCursor = projFieldIdxSave
	m, _ = pressAgent(t, m, "enter")
	require.Equal(t, "", m.err)
	assert.Equal(t, "", m.draft.Projects[0].Mode)
	assert.Nil(t, m.draft.Projects[0].Reports.Events)

	// Save the agent; the project lands under agents[].projects.
	m, _ = pressAgent(t, m, "esc")
	require.Equal(t, agentModeEditMenu, m.mode)
	assert.Contains(t, m.View(), "1 configured")
	m.editCursor = editItemSave
	m, cmd := pressAgent(t, m, "enter")
	require.NotNil(t, cmd)
	assert.Equal(t, savedMsg{}, cmd())
	loaded, err := config.Load(m.cfgPath)
	require.NoError(t, err)
	require.Len(t, loaded.Agents[0].Projects, 1)
	assert.Equal(t, "lsegal/aviary", loaded.Agents[0].Projects[0].Target)
	assert.Equal(t, []string{"channel:ops", "session:main"}, loaded.Agents[0].Projects[0].Reports.Targets)

	// Remove it.
	m.beginEdit(0, false)
	m.editCursor = editItemProjects
	m, _ = pressAgent(t, m, "enter", "d")
	assert.Empty(t, m.draft.Projects)
	assert.Len(t, cfg.Agents[0].Projects, 1, "removing edits only the draft")
}

func TestAgentProjectsSaveErrors(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{
		{Name: "bot", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{Target: "o/one"}}},
		{Name: "other", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{Target: "o/taken"}}},
	}}
	cases := []struct {
		name    string
		project config.ProjectConfig
		wantErr string
	}{
		{"no target", config.ProjectConfig{Target: " "}, "A project needs a target"},
		{"duplicate", config.ProjectConfig{Target: "O/One"}, "already one of this agent's projects"},
		{"other agent", config.ProjectConfig{Target: "o/taken"}, `already owned by agent "other"`},
		{"bad ttl", config.ProjectConfig{Target: "o/new", FinishedTTL: "later"}, "invalid finished_ttl"},
		{"reports without agent", config.ProjectConfig{Target: "o/new", Reports: &config.ProjectReportsConfig{Targets: []string{"session:x"}}}, "reports need an agent"},
		{"reports unknown channel", config.ProjectConfig{Target: "o/new", Reports: &config.ProjectReportsConfig{Agent: "bot", Targets: []string{"channel:none"}}}, "no channel named"},
		{"reports bad event", config.ProjectConfig{Target: "o/new", Reports: &config.ProjectReportsConfig{Agent: "bot", Targets: []string{"session:x"}, Events: []string{"nope"}}}, "unknown report event"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := openAgentProjects(t, cfg, 0)
			m, _ = pressAgent(t, m, "n")
			m.project = tc.project
			m.fieldCursor = projFieldIdxSave
			m, _ = pressAgent(t, m, "enter")
			assert.Equal(t, agentModeProjectEdit, m.mode)
			assert.Contains(t, m.err, tc.wantErr)
			assert.Len(t, m.draft.Projects, 1)
		})
	}
}

func TestAgentProjectsReportsThroughNewAgent(t *testing.T) {
	// A new agent's reports can go through its own channels before it is saved.
	m := newAgentMgrModel(&config.Config{}, filepath.Join(t.TempDir(), "aviary.yaml"))
	m, _ = pressAgent(t, m, "n")
	m.draft = config.AgentConfig{Name: "fresh", Model: config.Models("p/m"), Channels: []config.ChannelConfig{{Type: "slack", Name: "dev"}}}
	m.editCursor = editItemProjects
	m, _ = pressAgent(t, m, "enter", "n")
	m.project = config.ProjectConfig{Target: "o/r", Reports: &config.ProjectReportsConfig{Agent: "fresh", Targets: []string{"channel:dev"}}}
	m.fieldCursor = projFieldIdxSave
	m, _ = pressAgent(t, m, "enter")
	assert.Equal(t, "", m.err)
	assert.Len(t, m.draft.Projects, 1)

	// Empty reports are dropped; Back discards an unsaved project.
	m, _ = pressAgent(t, m, "enter")
	m.project.Reports = &config.ProjectReportsConfig{}
	m.fieldCursor = projFieldIdxSave
	m, _ = pressAgent(t, m, "enter")
	assert.Nil(t, m.draft.Projects[0].Reports)
	m, _ = pressAgent(t, m, "n")
	m.project.Target = "o/discard"
	m.fieldCursor = projFieldIdxBack
	m, _ = pressAgent(t, m, "enter")
	assert.Equal(t, agentModeProjects, m.mode)
	assert.Len(t, m.draft.Projects, 1)

	// Navigation stays in range; Esc in the text editor returns to the project.
	m, _ = pressAgent(t, m, "down", "down", "up", "up")
	assert.Equal(t, 0, m.projectIdx)
	m, _ = pressAgent(t, m, "enter", "enter", "esc")
	assert.Equal(t, agentModeProjectEdit, m.mode)
	assert.Contains(t, m.View(), "Enter edit/cycle")
}

func TestParseProjectConcurrency(t *testing.T) {
	limit, err := parseProjectConcurrency(" ")
	require.NoError(t, err)
	assert.Nil(t, limit, "empty uses the shared limit")
	limit, err = parseProjectConcurrency("3")
	require.NoError(t, err)
	require.NotNil(t, limit)
	assert.Equal(t, 3, *limit)
	for _, bad := range []string{"0", "-2", "many"} {
		_, err := parseProjectConcurrency(bad)
		assert.Error(t, err, bad)
	}
	assert.Equal(t, "", projectConcurrencyText(nil))
	assert.Equal(t, "5", projectConcurrencyText(new(5)))
}

func TestParseProjectReserve(t *testing.T) {
	reserve, err := parseProjectReserve(" ", nil)
	require.NoError(t, err)
	assert.Nil(t, reserve, "empty reserves none")
	reserve, err = parseProjectReserve("2", new(3))
	require.NoError(t, err)
	require.NotNil(t, reserve)
	assert.Equal(t, 2, *reserve)
	for _, bad := range []string{"0", "-1", "some"} {
		_, err := parseProjectReserve(bad, nil)
		assert.Error(t, err, bad)
	}
	_, err = parseProjectReserve("4", new(3))
	assert.ErrorContains(t, err, "above the project's own concurrency")
}

func TestAgentProjectsListKeys(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{
		Name: "bot", Model: config.Models("p/m"),
		Projects: config.AgentProjectsConfig{{Target: "o/one"}, {Target: "o/two"}},
	}}}
	m := openAgentProjects(t, cfg, 0)

	_, cmd := pressAgent(t, m, "ctrl+c")
	assert.True(t, isQuitCmd(cmd), "ctrl+c quits from the projects list")

	m, cmd = pressAgent(t, m, "j")
	assert.Nil(t, cmd)
	assert.Equal(t, 1, m.projectIdx)
	m, _ = pressAgent(t, m, "down")
	assert.Equal(t, 1, m.projectIdx, "down stops at the last project")

	// Deleting the last project steps the cursor back onto the one before it.
	m, cmd = pressAgent(t, m, "d")
	assert.Nil(t, cmd)
	assert.Equal(t, 0, m.projectIdx)
	assert.Equal(t, config.AgentProjectsConfig{{Target: "o/one"}}, m.draft.Projects)
	m, _ = pressAgent(t, m, "delete")
	assert.Empty(t, m.draft.Projects)
	assert.Equal(t, 0, m.projectIdx)
	assert.Len(t, cfg.Agents[0].Projects, 2, "removing edits only the draft")

	// With no projects, delete and open do nothing.
	for _, key := range []string{"d", "enter", " "} {
		next, cmd := pressAgent(t, m, key)
		assert.Nil(t, cmd, key)
		assert.Equal(t, agentModeProjects, next.mode, key)
		assert.Empty(t, next.draft.Projects, key)
	}
}

func TestAgentProjectFieldValuesReportsAllEvents(t *testing.T) {
	m := newAgentMgrModel(&config.Config{}, filepath.Join(t.TempDir(), "aviary.yaml"))
	m.project = config.ProjectConfig{
		Target:  "o/r",
		Reports: &config.ProjectReportsConfig{Agent: "bot", Targets: []string{"session:main"}},
	}
	assert.Equal(t, "all", m.projectFieldValues()[projFieldIdxReportsEvents], "enabled reports with no event list report every event")

	m.project.Reports = &config.ProjectReportsConfig{Agent: "bot"}
	assert.Equal(t, "", m.projectFieldValues()[projFieldIdxReportsEvents], "reports without targets are not enabled")
}

func TestAgentProjectEditRejectsBadLimits(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/m")}}}
	m := openAgentProjects(t, cfg, 0)
	m, _ = pressAgent(t, m, "n")
	m.project.Concurrency = new(2)

	m.fieldCursor = projFieldIdxConcurrency
	m, _ = pressAgent(t, m, "enter")
	m = typeAgentText(t, m, "many")
	assert.Contains(t, m.err, `max running jobs must be a whole number of at least 1, got "many"`)
	require.NotNil(t, m.project.Concurrency)
	assert.Equal(t, 2, *m.project.Concurrency, "a rejected limit keeps the previous one")

	m.err = ""
	m.fieldCursor = projFieldIdxReserve
	m, _ = pressAgent(t, m, "enter")
	m = typeAgentText(t, m, "lots")
	assert.Contains(t, m.err, `reserved slots must be a whole number of at least 1, got "lots"`)
	assert.Nil(t, m.project.Reserve, "a rejected reserve keeps the previous one")
}

func TestAgentProjectSaveRejectsBadMode(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/m")}}}
	m := openAgentProjects(t, cfg, 0)
	m, _ = pressAgent(t, m, "n")
	m.project = config.ProjectConfig{Target: "o/r", Mode: "sometimes"}
	m.fieldCursor = projFieldIdxSave
	m, cmd := pressAgent(t, m, "enter")
	assert.Nil(t, cmd)
	assert.Equal(t, agentModeProjectEdit, m.mode)
	assert.NotEmpty(t, m.err)
	assert.Contains(t, m.err, "sometimes")
	assert.Empty(t, m.draft.Projects)
}
