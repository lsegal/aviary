package cmd

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

// projectsFieldIndex returns the index of the form field with key.
func projectsFieldIndex(t *testing.T, m projectsFormModel, key string) int {
	t.Helper()
	for i, f := range m.fields {
		if f.path == key {
			return i
		}
	}
	t.Fatalf("no field %q", key)
	return -1
}

// setProjectsText types value into the text field with key.
func setProjectsText(t *testing.T, m projectsFormModel, key, value string) projectsFormModel {
	t.Helper()
	m.fields[projectsFieldIndex(t, m, key)].input.SetValue(value)
	return m
}

// projectsDefaults are the form values of an empty projects: section.
func projectsDefaults(t *testing.T) map[string]string {
	t.Helper()
	cfg := config.Default()
	return newProjectsFormModel(&cfg, "").values()
}

func TestProjectsFormDefaultsWriteNothing(t *testing.T) {
	values := projectsDefaults(t)
	assert.Equal(t, "browser", values[projKeyDelivery])
	assert.Equal(t, "watch", values[projKeyMode])
	assert.Equal(t, "true", values[projKeyMerge])
	assert.Equal(t, "true", values[projKeyChangelog])
	assert.Equal(t, "", values[projKeyApprovalMode])

	got, err := applyProjectsForm(config.ProjectsConfig{}, values)
	require.NoError(t, err)
	assert.Equal(t, config.ProjectsConfig{}, got)

	// Values typed as their defaults are not written either.
	values[projKeyConcurrency] = "3"
	values[projKeyFilter] = " assignee:@me "
	values[projKeyInterval] = "20s"
	got, err = applyProjectsForm(config.ProjectsConfig{}, values)
	require.NoError(t, err)
	assert.Equal(t, config.ProjectsConfig{}, got)
}

func TestProjectsFormWritesEveryField(t *testing.T) {
	values := projectsDefaults(t)
	values[projKeyConcurrency] = "5"
	values[projKeyMode] = "manual"
	values[projKeyFinishedTTL] = "3d"
	values[projKeyCommenters] = "@alice, bob carol"
	values[projKeyBrowserVision] = "true"
	values[projKeyBrowserVisible] = "true"
	values[projKeyMerge] = "false"
	values[projKeyChangelog] = "false"
	values[projKeyApprovalMode] = "full"
	values[projKeyModel] = "claude/opus"
	values[projKeyFallbacks] = "codex/gpt-5, gemini/pro"
	values[projKeyFilter] = "label:bug  is:open"
	values[projKeyAllIssues] = "true"
	values[projKeyInterval] = "45s"
	values[projKeyReadyState] = "Ready"
	values[projKeyUnblock] = "0"
	values[projKeyTempDirs] = "/tmp/a, /tmp/b"

	webhook := &config.ProjectsWebhookConfig{Path: "/hook"}
	got, err := applyProjectsForm(config.ProjectsConfig{Yolo: true, Webhook: webhook, ChatModel: config.Models("chat")}, values)
	require.NoError(t, err)
	assert.Equal(t, config.ProjectsConfig{
		Concurrency:       5,
		Interval:          "45s",
		BrowserVision:     true,
		BrowserVisible:    true,
		ReadyState:        "Ready",
		Filter:            []string{"label:bug is:open"},
		AllIssues:         true,
		AllowedCommenters: []string{"alice", "bob", "carol"},
		Mode:              "manual",
		ApprovalMode:      "full",
		NoMerge:           true,
		NoChangelog:       true,
		Model:             config.Models("claude/opus"),
		Fallbacks:         []string{"codex/gpt-5", "gemini/pro"},
		UnblockInterval:   "0",
		ChatModel:         config.Models("chat"),
		TempDirs:          []string{"/tmp/a", "/tmp/b"},
		Webhook:           webhook,
		FinishedTTL:       "3d",
	}, got, "settings the form does not edit are kept; yolo folds into approval_mode")
}

func TestProjectsFormDeliveryRules(t *testing.T) {
	values := projectsDefaults(t)
	values[projKeyDelivery] = "poll"
	values[projKeyBrowserVision] = "true"
	values[projKeyModel] = ""
	values[projKeyFallbacks] = "x/y"
	values[projKeyInterval] = "30s"
	got, err := applyProjectsForm(config.ProjectsConfig{}, values)
	require.NoError(t, err)
	assert.Equal(t, config.ProjectsConfig{Delivery: "poll"}, got,
		"browser switches need browser delivery, fallbacks need a model, and 30s is poll's default interval")

	values[projKeyInterval] = "20s"
	got, err = applyProjectsForm(config.ProjectsConfig{}, values)
	require.NoError(t, err)
	assert.Equal(t, "20s", got.Interval, "20s is only the browser default")
}

func TestProjectsFormRejectsInvalidValues(t *testing.T) {
	for key, value := range map[string]string{
		projKeyConcurrency: "0",
		projKeyFinishedTTL: "soon",
		projKeyInterval:    "fast",
		projKeyUnblock:     "-1m",
	} {
		values := projectsDefaults(t)
		values[key] = value
		_, err := applyProjectsForm(config.ProjectsConfig{}, values)
		assert.Error(t, err, key)
	}
	values := projectsDefaults(t)
	values[projKeyConcurrency] = "abc"
	_, err := applyProjectsForm(config.ProjectsConfig{}, values)
	assert.ErrorContains(t, err, "concurrency")
}

func TestProjectsFormLoadsCurrentSettings(t *testing.T) {
	cfg := config.Default()
	cfg.Projects = config.ProjectsConfig{
		Concurrency: 2, Delivery: "webhook", Mode: "manual", Yolo: true, NoMerge: true,
		Filter: []string{"label:a", "label:b"}, AllowedCommenters: []string{"x", "y"},
	}
	m := newProjectsFormModel(&cfg, "")
	values := m.values()
	assert.Equal(t, "2", values[projKeyConcurrency])
	assert.Equal(t, "webhook", values[projKeyDelivery])
	assert.Equal(t, "manual", values[projKeyMode])
	assert.Equal(t, "full", values[projKeyApprovalMode], "yolo reads as the full approval mode")
	assert.Equal(t, "false", values[projKeyMerge])
	assert.Equal(t, "label:a label:b", values[projKeyFilter])
	assert.Equal(t, "x, y", values[projKeyCommenters])
}

func TestProjectsFormKeysAndSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := config.Default()
	m := newProjectsFormModel(&cfg, path)
	assert.NotNil(t, m.Init())
	next, _ := m.Update(tea.WindowSizeMsg{Width: 100})
	m = next.(projectsFormModel)

	// Letters type into text fields instead of navigating or quitting.
	m, cmd := pressKeys(t, m, "q")
	assert.False(t, isQuitCmd(cmd))
	assert.Equal(t, 0, m.cursor)
	m = setProjectsText(t, m, projKeyConcurrency, "4")

	// Choices cycle both ways and toggles flip.
	m, _ = pressKeys(t, m, "tab")
	assert.Equal(t, projKeyDelivery, m.fields[m.cursor].path)
	m, _ = pressKeys(t, m, "right", " ", "left")
	assert.Equal(t, "poll", m.fields[m.cursor].choices[m.fields[m.cursor].choice].Value)
	m, _ = pressKeys(t, m, "left", "left")
	assert.Equal(t, "webhook", m.fields[m.cursor].choices[m.fields[m.cursor].choice].Value, "choices wrap around")
	m, _ = pressKeys(t, m, "j")
	assert.Equal(t, projKeyMode, m.fields[m.cursor].path, "j navigates outside text fields")
	m, _ = pressKeys(t, m, " ")
	m.cursor = projectsFieldIndex(t, m, projKeyMerge)
	m, _ = pressKeys(t, m, " ", "k")
	assert.Equal(t, projKeyBrowserVisible, m.fields[m.cursor].path)
	view := m.View()
	assert.Contains(t, view, "Code Loop Settings")
	assert.Contains(t, view, "‹ manual ›")

	m, cmd = pressKeys(t, m, "ctrl+s")
	require.NotNil(t, cmd)
	next, _ = m.Update(cmd())
	m = next.(projectsFormModel)
	assert.True(t, m.saved)
	assert.Contains(t, m.View(), "Saved.")

	loaded, err := config.Load(path)
	require.NoError(t, err)
	assert.Equal(t, config.ProjectsConfig{Concurrency: 4, Delivery: "webhook", Mode: "manual", NoMerge: true}, loaded.Projects)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "no_merge: true")

	// Enter on the last field saves; an invalid value shows the error.
	m = setProjectsText(t, m, projKeyInterval, "nope")
	m.cursor = len(m.fields) - 1
	m, cmd = pressKeys(t, m, "enter")
	require.NotNil(t, cmd)
	next, _ = m.Update(cmd())
	m = next.(projectsFormModel)
	assert.False(t, m.saved)
	assert.Contains(t, m.View(), "invalid poll interval")

	// Enter elsewhere moves on; Esc quits.
	m.cursor = 0
	m, cmd = pressKeys(t, m, "enter")
	assert.Nil(t, cmd)
	assert.Equal(t, 1, m.cursor)
	_, cmd = pressKeys(t, m, "esc")
	assert.True(t, isQuitCmd(cmd))
}

func TestConfigureProjectsSummary(t *testing.T) {
	cfg := config.Default()
	assert.Equal(t, "0 projects · browser delivery · concurrency 3", configureProjectsSummary(&cfg))
	cfg.Agents = []config.AgentConfig{{Name: "a", Projects: config.AgentProjectsConfig{{Target: "o/r"}}}}
	cfg.Projects.Delivery = "poll"
	assert.Equal(t, "1 project · poll delivery · concurrency 3", configureProjectsSummary(&cfg))
}

func TestRunProjectsFormRunsProgram(t *testing.T) {
	orig := runFormProgram
	t.Cleanup(func() { runFormProgram = orig })
	var got tea.Model
	runFormProgram = func(m tea.Model) error { got = m; return nil }
	cfg := config.Default()
	require.NoError(t, runProjectsForm(&cfg, "x.yaml"))
	assert.IsType(t, projectsFormModel{}, got)
}

func TestProjectsFormNonKeyMessages(t *testing.T) {
	cfg := config.Default()
	m := newProjectsFormModel(&cfg, "")
	m = setProjectsText(t, m, projKeyConcurrency, "7")

	// A message that is not a key reaches the focused text input.
	next, _ := m.Update(struct{}{})
	m = next.(projectsFormModel)
	assert.Equal(t, "7", m.fields[0].input.Value())

	// Non-text fields ignore messages and unbound keys.
	m.cursor = projectsFieldIndex(t, m, projKeyDelivery)
	before := m.fields[m.cursor].choice
	next, cmd := m.Update(struct{}{})
	m = next.(projectsFormModel)
	assert.Nil(t, cmd)
	m, cmd = pressKeys(t, m, "x")
	assert.Nil(t, cmd)
	assert.Equal(t, before, m.fields[m.cursor].choice)
	assert.Equal(t, "7", m.values()[projKeyConcurrency])
}

func TestProjectsFormQuitsOnQOutsideTextFields(t *testing.T) {
	cfg := config.Default()
	m := newProjectsFormModel(&cfg, "")
	m.cursor = projectsFieldIndex(t, m, projKeyMerge)
	_, cmd := pressKeys(t, m, "q")
	assert.True(t, isQuitCmd(cmd))
}

func TestProjectsFormCursorStopsAtEdgesAndFocusesText(t *testing.T) {
	cfg := config.Default()
	m := newProjectsFormModel(&cfg, "")
	m, _ = pressKeys(t, m, "up")
	assert.Equal(t, 0, m.cursor, "up on the first field stays put")
	assert.True(t, m.fields[0].input.Focused())

	last := len(m.fields) - 1
	m.cursor = last
	m, _ = pressKeys(t, m, "down")
	assert.Equal(t, last, m.cursor, "down on the last field stays put")

	// Moving from a choice onto a text field focuses its input.
	m.cursor = projectsFieldIndex(t, m, projKeyMode)
	m, _ = pressKeys(t, m, "tab")
	require.Equal(t, projKeyFinishedTTL, m.fields[m.cursor].path)
	assert.True(t, m.fields[m.cursor].input.Focused())
	m, _ = pressKeys(t, m, "shift+tab")
	assert.Equal(t, projKeyMode, m.fields[m.cursor].path)
	assert.False(t, m.fields[projectsFieldIndex(t, m, projKeyFinishedTTL)].input.Focused())
}

func TestProjectsFormSaveFailureShowsError(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))
	cfg := config.Default()
	m := newProjectsFormModel(&cfg, filepath.Join(file, "aviary.yaml"))
	m, cmd := pressKeys(t, m, "ctrl+s")
	require.NotNil(t, cmd)
	next, _ := m.Update(cmd())
	m = next.(projectsFormModel)
	assert.False(t, m.saved)
	assert.NotEmpty(t, m.err)
	_, err := os.Stat(filepath.Join(file, "aviary.yaml"))
	assert.Error(t, err)
}

func TestProjectsFormRejectsInvalidJobModel(t *testing.T) {
	values := projectsDefaults(t)
	values[projKeyModel] = "claude/opus*0"
	_, err := applyProjectsForm(config.ProjectsConfig{}, values)
	assert.ErrorContains(t, err, "job model:")
}

// reservingConfig is a config whose projects reserve 4 slots in total.
func reservingConfig() config.Config {
	cfg := config.Default()
	cfg.Projects.Concurrency = 5
	cfg.Agents = []config.AgentConfig{
		{Name: "a", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{Target: "o/one", Reserve: new(2)}}},
		{Name: "b", Model: config.Models("p/m"), Projects: config.AgentProjectsConfig{{Target: "o/two", Reserve: new(2)}}},
	}
	return cfg
}

func saveProjectsForm(t *testing.T, m projectsFormModel) projectsFormModel {
	t.Helper()
	m, cmd := pressKeys(t, m, "ctrl+s")
	require.NotNil(t, cmd)
	next, _ := m.Update(cmd())
	return next.(projectsFormModel)
}

func TestProjectsFormRefusesConcurrencyBelowReserves(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := reservingConfig()
	m := newProjectsFormModel(&cfg, path)
	m = setProjectsText(t, m, projKeyConcurrency, "3")
	m = saveProjectsForm(t, m)
	assert.False(t, m.saved)
	assert.Equal(t, "Jobs at once can't be 3: projects reserve 4 slots in total. Lower their Reserved slots first.", m.err)
	assert.Equal(t, 5, cfg.Projects.Concurrency, "a refused save leaves the config as it was")
	_, err := os.Stat(path)
	assert.True(t, os.IsNotExist(err), "nothing is written")

	// The total itself is allowed.
	m = setProjectsText(t, m, projKeyConcurrency, "4")
	m = saveProjectsForm(t, m)
	assert.True(t, m.saved, m.err)
	assert.Equal(t, 4, cfg.Projects.Concurrency)
}

func TestProjectsFormKeepsExistingProblems(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := reservingConfig()
	cfg.Projects.Concurrency = 2 // already below the reserves
	require.Error(t, cfg.ReservedTotalError())
	m := newProjectsFormModel(&cfg, path)
	m = setProjectsText(t, m, projKeyInterval, "45s")
	m = saveProjectsForm(t, m)
	assert.True(t, m.saved, "an unrelated save is not blocked: %s", m.err)
	assert.Equal(t, "45s", cfg.Projects.Interval)

	// Changing the conflicting value itself is still checked.
	m = setProjectsText(t, m, projKeyConcurrency, "1")
	m = saveProjectsForm(t, m)
	assert.False(t, m.saved)
	assert.Contains(t, m.err, "Jobs at once can't be 1")
}

func TestProjectsFormRunsConfigValidate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := reservingConfig()
	m := newProjectsFormModel(&cfg, path)
	m = setProjectsText(t, m, projKeyModel, "nosuchprovider/model")
	m = saveProjectsForm(t, m)
	assert.False(t, m.saved)
	assert.Contains(t, m.err, "projects.model")
	assert.True(t, cfg.Projects.Model.Empty(), "a refused save leaves the config as it was")
	_, err := os.Stat(path)
	assert.True(t, os.IsNotExist(err), "nothing is written")
}
