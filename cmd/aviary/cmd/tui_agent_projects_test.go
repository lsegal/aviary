package cmd

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/projects/core"
)

// openAgentProjects opens the Projects list of the agent at index.
func openAgentProjects(t *testing.T, cfg *config.Config, index int) agentMgrModel {
	t.Helper()
	m := newAgentMgrModel(cfg, filepath.Join(t.TempDir(), "aviary.yaml"))
	m.beginEdit(index, false)
	m.editCursor = editItemProjects
	m, _ = pressKeys(t, m, "enter")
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
	m, _ = pressKeys(t, m, "n")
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
		m, _ = pressKeys(t, m, "enter")
		m = typeAgentText(t, m, f.value)
		require.Equal(t, agentModeProjectEdit, m.mode)
	}
	m.fieldCursor = projFieldIdxMode
	m, _ = pressKeys(t, m, "enter")
	assert.Equal(t, "watch", m.project.Mode)
	m, _ = pressKeys(t, m, "enter")
	assert.Equal(t, "manual", m.project.Mode)
	assert.Contains(t, m.View(), "channel:ops, session:main")

	m.fieldCursor = projFieldIdxSave
	m, _ = pressKeys(t, m, "enter")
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
	m, _ = pressKeys(t, m, "enter")
	m.fieldCursor = projFieldIdxMode
	m, _ = pressKeys(t, m, "enter")
	assert.Equal(t, "", m.project.Mode)
	assert.Contains(t, m.View(), "shared mode")
	m.fieldCursor = projFieldIdxReportsEvents
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "waiting, merged, failed")
	assert.Equal(t, []string{"merged", "failed"}, m.draft.Projects[0].Reports.Events)
	m.fieldCursor = projFieldIdxSave
	m, _ = pressKeys(t, m, "enter")
	require.Equal(t, "", m.err)
	assert.Equal(t, "", m.draft.Projects[0].Mode)
	assert.Nil(t, m.draft.Projects[0].Reports.Events)

	// Save the agent; the project lands under agents[].projects.
	m, _ = pressKeys(t, m, "esc")
	require.Equal(t, agentModeEditMenu, m.mode)
	assert.Contains(t, m.View(), "1 configured")
	m.editCursor = editItemSave
	m, cmd := pressKeys(t, m, "enter")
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
	m, _ = pressKeys(t, m, "enter", "d")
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
		{"unparseable", config.ProjectConfig{Target: "not a target"}, `"not a target": `},
		{"duplicate", config.ProjectConfig{Target: "O/One"}, "already one of this agent's projects"},
		{"duplicate url", config.ProjectConfig{Target: "https://github.com/o/one"}, "already one of this agent's projects"},
		{"duplicate trailing slash", config.ProjectConfig{Target: "O/ONE/"}, "already one of this agent's projects"},
		{"duplicate .git url", config.ProjectConfig{Target: "https://github.com/o/one.git"}, "already one of this agent's projects"},
		{"other agent", config.ProjectConfig{Target: "o/taken"}, `already owned by agent "other"`},
		{"other agent url", config.ProjectConfig{Target: "https://github.com/O/Taken"}, `already owned by agent "other"`},
		{"other agent .git url", config.ProjectConfig{Target: "https://github.com/o/taken.git"}, `already owned by agent "other"`},
		{"bad ttl", config.ProjectConfig{Target: "o/new", FinishedTTL: "later"}, "invalid finished_ttl"},
		{"reports without agent", config.ProjectConfig{Target: "o/new", Reports: &config.ProjectReportsConfig{Targets: []string{"session:x"}}}, "reports need an agent"},
		{"reports unknown channel", config.ProjectConfig{Target: "o/new", Reports: &config.ProjectReportsConfig{Agent: "bot", Targets: []string{"channel:none"}}}, "no channel named"},
		{"reports bad event", config.ProjectConfig{Target: "o/new", Reports: &config.ProjectReportsConfig{Agent: "bot", Targets: []string{"session:x"}, Events: []string{"nope"}}}, "unknown report event"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := openAgentProjects(t, cfg, 0)
			m, _ = pressKeys(t, m, "n")
			m.project = tc.project
			m.fieldCursor = projFieldIdxSave
			m, _ = pressKeys(t, m, "enter")
			assert.Equal(t, agentModeProjectEdit, m.mode)
			assert.Contains(t, m.err, tc.wantErr)
			assert.Len(t, m.draft.Projects, 1)
		})
	}
}

func TestAgentProjectsReportsThroughNewAgent(t *testing.T) {
	// A new agent's reports can go through its own channels before it is saved.
	m := newAgentMgrModel(&config.Config{}, filepath.Join(t.TempDir(), "aviary.yaml"))
	m, _ = pressKeys(t, m, "n")
	m.draft = config.AgentConfig{Name: "fresh", Model: config.Models("p/m"), Channels: []config.ChannelConfig{{Type: "slack", Name: "dev"}}}
	m.editCursor = editItemProjects
	m, _ = pressKeys(t, m, "enter", "n")
	m.project = config.ProjectConfig{Target: "o/r", Reports: &config.ProjectReportsConfig{Agent: "fresh", Targets: []string{"channel:dev"}}}
	m.fieldCursor = projFieldIdxSave
	m, _ = pressKeys(t, m, "enter")
	assert.Equal(t, "", m.err)
	assert.Len(t, m.draft.Projects, 1)

	// Empty reports are dropped; Back discards an unsaved project.
	m, _ = pressKeys(t, m, "enter")
	m.project.Reports = &config.ProjectReportsConfig{}
	m.fieldCursor = projFieldIdxSave
	m, _ = pressKeys(t, m, "enter")
	assert.Nil(t, m.draft.Projects[0].Reports)
	m, _ = pressKeys(t, m, "n")
	m.project.Target = "o/discard"
	m.fieldCursor = projFieldIdxBack
	m, _ = pressKeys(t, m, "enter")
	assert.Equal(t, agentModeProjects, m.mode)
	assert.Len(t, m.draft.Projects, 1)

	// Navigation stays in range; Esc in the text editor returns to the project.
	m, _ = pressKeys(t, m, "down", "down", "up", "up")
	assert.Equal(t, 0, m.projectIdx)
	m, _ = pressKeys(t, m, "enter", "enter", "esc")
	assert.Equal(t, agentModeProjectEdit, m.mode)
	assert.Contains(t, m.View(), "Enter edit/cycle")
}

func TestParseProjectConcurrency(t *testing.T) {
	limit, err := parseProjectConcurrency(" ", nil)
	require.NoError(t, err)
	assert.Nil(t, limit, "empty uses the shared limit")
	limit, err = parseProjectConcurrency("3", new(3))
	require.NoError(t, err)
	require.NotNil(t, limit)
	assert.Equal(t, 3, *limit)
	for _, bad := range []string{"0", "-2", "many"} {
		_, err := parseProjectConcurrency(bad, nil)
		assert.Error(t, err, bad)
	}
	_, err = parseProjectConcurrency("2", new(3))
	assert.EqualError(t, err, "Max running jobs must be at least this project's Reserved slots (3).")
	assert.Equal(t, "", projectConcurrencyText(nil))
	assert.Equal(t, "5", projectConcurrencyText(new(5)))
}

func TestParseProjectReserve(t *testing.T) {
	reserve, err := parseProjectReserve(" ", nil, 0, 3)
	require.NoError(t, err)
	assert.Nil(t, reserve, "empty reserves none")
	reserve, err = parseProjectReserve("2", new(3), 1, 3)
	require.NoError(t, err)
	require.NotNil(t, reserve)
	assert.Equal(t, 2, *reserve)
	for _, bad := range []string{"0", "-1", "some"} {
		_, err := parseProjectReserve(bad, nil, 0, 3)
		assert.Error(t, err, bad)
	}
	_, err = parseProjectReserve("4", new(3), 0, 10)
	assert.ErrorContains(t, err, "above the project's own concurrency")
	_, err = parseProjectReserve("2", nil, 2, 3)
	assert.EqualError(t, err, "Projects would reserve 4 slots in total, above the shared Concurrency of 3.")
}

func TestAgentProjectsListKeys(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{
		Name: "bot", Model: config.Models("p/m"),
		Projects: config.AgentProjectsConfig{{Target: "o/one"}, {Target: "o/two"}},
	}}}
	m := openAgentProjects(t, cfg, 0)

	_, cmd := pressKeys(t, m, "ctrl+c")
	assert.True(t, isQuitCmd(cmd), "ctrl+c quits from the projects list")

	m, cmd = pressKeys(t, m, "j")
	assert.Nil(t, cmd)
	assert.Equal(t, 1, m.projectIdx)
	m, _ = pressKeys(t, m, "down")
	assert.Equal(t, 1, m.projectIdx, "down stops at the last project")

	// Deleting the last project steps the cursor back onto the one before it.
	m, cmd = pressKeys(t, m, "d")
	assert.Nil(t, cmd)
	assert.Equal(t, 0, m.projectIdx)
	assert.Equal(t, config.AgentProjectsConfig{{Target: "o/one"}}, m.draft.Projects)
	m, _ = pressKeys(t, m, "delete")
	assert.Empty(t, m.draft.Projects)
	assert.Equal(t, 0, m.projectIdx)
	assert.Len(t, cfg.Agents[0].Projects, 2, "removing edits only the draft")

	// With no projects, delete and open do nothing.
	for _, key := range []string{"d", "enter", " "} {
		next, cmd := pressKeys(t, m, key)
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
	m, _ = pressKeys(t, m, "n")
	m.project.Concurrency = new(2)

	m.fieldCursor = projFieldIdxConcurrency
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "many")
	assert.Contains(t, m.err, `max running jobs must be a whole number of at least 1, got "many"`)
	require.NotNil(t, m.project.Concurrency)
	assert.Equal(t, 2, *m.project.Concurrency, "a rejected limit keeps the previous one")

	m.err = ""
	m.fieldCursor = projFieldIdxReserve
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "lots")
	assert.Contains(t, m.err, `reserved slots must be a whole number of at least 1, got "lots"`)
	assert.Nil(t, m.project.Reserve, "a rejected reserve keeps the previous one")
}

func TestAgentProjectSaveRejectsBadMode(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("p/m")}}}
	m := openAgentProjects(t, cfg, 0)
	m, _ = pressKeys(t, m, "n")
	m.project = config.ProjectConfig{Target: "o/r", Mode: "sometimes"}
	m.fieldCursor = projFieldIdxSave
	m, cmd := pressKeys(t, m, "enter")
	assert.Nil(t, cmd)
	assert.Equal(t, agentModeProjectEdit, m.mode)
	assert.NotEmpty(t, m.err)
	assert.Contains(t, m.err, "sometimes")
	assert.Empty(t, m.draft.Projects)
}

func TestAgentProjectEditChecksReserveAgainstLimits(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{
		{Name: "bot", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{
			{Target: "o/one", Reserve: new(2)},
			{Target: "o/mine", Reserve: new(1)},
		}},
		{Name: "other", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{Target: "o/taken", Reserve: new(1)}}},
	}}
	m := openAgentProjects(t, cfg, 0)
	m, _ = pressKeys(t, m, "enter")
	require.Equal(t, agentModeProjectEdit, m.mode)

	// Max running jobs below the project's own reserve is refused.
	m.fieldCursor = projFieldIdxConcurrency
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "1")
	assert.Equal(t, "Max running jobs must be at least this project's Reserved slots (2).", m.err)
	assert.Nil(t, m.project.Concurrency)

	// The other projects reserve 2 of the default 3 slots, so 2 more is
	// too many, while 1 fits; the project's own old reserve is not counted.
	m.err = ""
	m.fieldCursor = projFieldIdxReserve
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "2")
	assert.Equal(t, "Projects would reserve 4 slots in total, above the shared Concurrency of 3.", m.err)
	require.NotNil(t, m.project.Reserve)
	assert.Equal(t, 2, *m.project.Reserve, "a rejected reserve keeps the previous one")

	m.err = ""
	m.fieldCursor = projFieldIdxReserve
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "1")
	assert.Empty(t, m.err)
	assert.Equal(t, 1, *m.project.Reserve)

	// A raised shared limit leaves room.
	cfg.Projects.Concurrency = 5
	m.fieldCursor = projFieldIdxReserve
	m, _ = pressKeys(t, m, "enter")
	m = typeAgentText(t, m, "3")
	assert.Empty(t, m.err)
	assert.Equal(t, 3, *m.project.Reserve)
}

func TestReservedSlotsCountsEachProjectOnce(t *testing.T) {
	agents := []config.AgentConfig{
		{Projects: config.AgentProjectsConfig{
			{Target: "o/one", Reserve: new(2)},
			{Target: "https://github.com/O/One", Reserve: new(2)},
			{Target: "o/bad", Reserve: new(3), Concurrency: new(1)},
			{Target: "o/none"},
		}},
		{Projects: config.AgentProjectsConfig{{Target: "o/two", Reserve: new(1)}, {Target: " ", Reserve: new(4)}}},
	}
	assert.Equal(t, 3, reservedSlots(agents, nil))
	assert.Equal(t, 1, reservedSlots(agents, map[string]bool{mustTargetKey(t, "o/one"): true}))
}

func mustTargetKey(t *testing.T, target string) string {
	t.Helper()
	key, err := core.TargetKey(target)
	require.NoError(t, err)
	return key
}

func TestOtherReservedSlotsForNewAgent(t *testing.T) {
	cfg := &config.Config{Agents: []config.AgentConfig{
		{Name: "bot", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{Target: "o/one", Reserve: new(2)}}},
	}}
	m := newAgentMgrModel(cfg, filepath.Join(t.TempDir(), "aviary.yaml"))
	m.isNew = true
	m.draft = config.AgentConfig{Name: "new", Projects: config.AgentProjectsConfig{{Target: "o/two", Reserve: new(1)}}}
	m.projectIdx = len(m.draft.Projects)
	m.project = config.ProjectConfig{Target: "o/three"}
	assert.Equal(t, 3, m.otherReservedSlots(), "a new agent's draft counts alongside the saved agents")

	// The project being edited is left out, however its target is spelled.
	m.projectIdx = 0
	m.project = config.ProjectConfig{Target: "https://github.com/O/Two"}
	assert.Equal(t, 2, m.otherReservedSlots())
}
