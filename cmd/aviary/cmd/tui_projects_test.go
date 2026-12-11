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

func pressProjects(t *testing.T, m projectsFormModel, keys ...string) (projectsFormModel, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		next, c := m.Update(agentKey(k))
		m, cmd = next.(projectsFormModel), c
	}
	return m, cmd
}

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
	m, cmd := pressProjects(t, m, "q")
	assert.False(t, isQuitCmd(cmd))
	assert.Equal(t, 0, m.cursor)
	m = setProjectsText(t, m, projKeyConcurrency, "4")

	// Choices cycle both ways and toggles flip.
	m, _ = pressProjects(t, m, "tab")
	assert.Equal(t, projKeyDelivery, m.fields[m.cursor].path)
	m, _ = pressProjects(t, m, "right", " ", "left")
	assert.Equal(t, "poll", m.fields[m.cursor].choices[m.fields[m.cursor].choice].Value)
	m, _ = pressProjects(t, m, "left", "left")
	assert.Equal(t, "webhook", m.fields[m.cursor].choices[m.fields[m.cursor].choice].Value, "choices wrap around")
	m, _ = pressProjects(t, m, "j")
	assert.Equal(t, projKeyMode, m.fields[m.cursor].path, "j navigates outside text fields")
	m, _ = pressProjects(t, m, " ")
	m.cursor = projectsFieldIndex(t, m, projKeyMerge)
	m, _ = pressProjects(t, m, " ", "k")
	assert.Equal(t, projKeyBrowserVisible, m.fields[m.cursor].path)
	view := m.View()
	assert.Contains(t, view, "Code Loop Settings")
	assert.Contains(t, view, "‹ manual ›")

	m, cmd = pressProjects(t, m, "ctrl+s")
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
	m, cmd = pressProjects(t, m, "enter")
	require.NotNil(t, cmd)
	next, _ = m.Update(cmd())
	m = next.(projectsFormModel)
	assert.False(t, m.saved)
	assert.Contains(t, m.View(), "invalid poll interval")

	// Enter elsewhere moves on; Esc quits.
	m.cursor = 0
	m, cmd = pressProjects(t, m, "enter")
	assert.Nil(t, cmd)
	assert.Equal(t, 1, m.cursor)
	_, cmd = pressProjects(t, m, "esc")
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
