package mcp

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/testenv"
	"github.com/lsegal/aviary/skills"
)

// setupSkillRuntimeConfig points config at a temp dir and saves cfg there.
func setupSkillRuntimeConfig(t *testing.T, cfg *config.Config) {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if cfg != nil {
		require.NoError(t, config.Save("", cfg))
	}
}

// helperSkill returns a command-runtime skill that runs this test binary as
// TestSkillRuntimeHelperProcess, which behaves according to mode.
func helperSkill(name, mode string) skills.Definition {
	return skills.Definition{
		Name: name,
		Runtime: &skills.RuntimeConfiguration{
			Type:   "command",
			Binary: os.Args[0],
			Args:   []string{"-test.run=^TestSkillRuntimeHelperProcess$", "--"},
			Env:    map[string]string{"AVIARY_SKILL_HELPER_MODE": mode},
		},
	}
}

func TestSkillRuntimeHelperProcess(_ *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	args := []string{}
	for i, arg := range os.Args {
		if arg == "--" {
			args = os.Args[i+1:]
			break
		}
	}
	switch os.Getenv("AVIARY_SKILL_HELPER_MODE") {
	case "echo":
		_, _ = fmt.Fprintf(os.Stdout, "args=%s\n", strings.Join(args, " "))
		os.Exit(0)
	case "silent":
		os.Exit(0)
	case "fail-quiet":
		os.Exit(3)
	case "fail-loud":
		_, _ = fmt.Fprintln(os.Stderr, "boom from helper")
		os.Exit(1)
	}
	os.Exit(0)
}

func TestSkillRuntimeLookupsFallBackForUnknownSkills(t *testing.T) {
	origGogLook, origHimLook := gogLookPath, himalayaLookPath
	origGogCmd, origHimCmd := gogCommand, himalayaCommand
	t.Cleanup(func() {
		gogLookPath, himalayaLookPath = origGogLook, origHimLook
		gogCommand, himalayaCommand = origGogCmd, origHimCmd
	})
	gogLookPath = func(string) (string, error) { return "gog-look", nil }
	himalayaLookPath = func(string) (string, error) { return "himalaya-look", nil }
	gogCommand = func(ctx context.Context, _ string, _ ...string) *exec.Cmd { return exec.CommandContext(ctx, "gog-cmd") }
	himalayaCommand = func(ctx context.Context, _ string, _ ...string) *exec.Cmd {
		return exec.CommandContext(ctx, "himalaya-cmd")
	}

	got, err := skillLookPathFunc("gogcli")("x")
	require.NoError(t, err)
	assert.Equal(t, "gog-look", got)
	got, err = skillLookPathFunc("himalaya")("x")
	require.NoError(t, err)
	assert.Equal(t, "himalaya-look", got)

	_, err = skillLookPathFunc("unknown-skill")("aviary-definitely-missing-binary-1830")
	require.Error(t, err, "unknown skills use exec.LookPath, which cannot find a missing binary")

	ctx := context.Background()
	assert.Contains(t, skillCommandFuncForName("gogcli")(ctx, "x").Path, "gog-cmd")
	assert.Contains(t, skillCommandFuncForName("himalaya")(ctx, "x").Path, "himalaya-cmd")
	cmd := skillCommandFuncForName("unknown-skill")(ctx, os.Args[0], "-flag")
	assert.Equal(t, []string{os.Args[0], "-flag"}, cmd.Args, "unknown skills use exec.CommandContext")
}

func TestBuiltinSkillDefinition(t *testing.T) {
	setupSkillRuntimeConfig(t, nil)

	skill, err := builtinSkillDefinition("gogcli")
	require.NoError(t, err)
	assert.Equal(t, "gogcli", skill.Name)
	require.NotNil(t, skill.Runtime)

	_, err = builtinSkillDefinition("no-such-skill")
	require.EqualError(t, err, `skill "no-such-skill" not found`)
}

func TestResolveSkillBinary(t *testing.T) {
	skill := skills.Definition{
		Name:    "custom",
		Runtime: &skills.RuntimeConfiguration{Binary: "  default-bin  ", BinarySetting: "binary"},
	}

	t.Run("no runtime", func(t *testing.T) {
		setupSkillRuntimeConfig(t, nil)
		assert.Empty(t, resolveSkillBinary(skills.Definition{Name: "custom"}))
	})

	t.Run("setting overrides runtime binary", func(t *testing.T) {
		setupSkillRuntimeConfig(t, &config.Config{Skills: map[string]config.SkillConfig{
			"custom": {Enabled: true, Settings: map[string]any{"binary": "  /opt/custom  "}},
		}})
		assert.Equal(t, "/opt/custom", resolveSkillBinary(skill))
	})

	t.Run("blank setting falls back", func(t *testing.T) {
		setupSkillRuntimeConfig(t, &config.Config{Skills: map[string]config.SkillConfig{
			"custom": {Enabled: true, Settings: map[string]any{"binary": "   "}},
		}})
		assert.Equal(t, "default-bin", resolveSkillBinary(skill))
	})

	t.Run("no binary setting key falls back", func(t *testing.T) {
		setupSkillRuntimeConfig(t, &config.Config{Skills: map[string]config.SkillConfig{
			"custom": {Enabled: true, Settings: map[string]any{"binary": "/opt/custom"}},
		}})
		noKey := skills.Definition{Name: "custom", Runtime: &skills.RuntimeConfiguration{Binary: "default-bin"}}
		assert.Equal(t, "default-bin", resolveSkillBinary(noKey))
	})
}

func TestSkillSetting(t *testing.T) {
	skill := skills.Definition{Name: "custom"}

	t.Run("empty key", func(t *testing.T) {
		setupSkillRuntimeConfig(t, &config.Config{Skills: map[string]config.SkillConfig{
			"custom": {Settings: map[string]any{"": "ignored"}},
		}})
		assert.Nil(t, skillSetting(skill, "   "))
	})

	t.Run("no skills configured", func(t *testing.T) {
		setupSkillRuntimeConfig(t, &config.Config{})
		assert.Nil(t, skillSetting(skill, "key"))
	})

	t.Run("missing skill", func(t *testing.T) {
		setupSkillRuntimeConfig(t, &config.Config{Skills: map[string]config.SkillConfig{
			"other": {Settings: map[string]any{"key": "v"}},
		}})
		assert.Nil(t, skillSetting(skill, "key"))
	})

	t.Run("skill without settings", func(t *testing.T) {
		setupSkillRuntimeConfig(t, &config.Config{Skills: map[string]config.SkillConfig{
			"custom": {Enabled: true},
		}})
		assert.Nil(t, skillSetting(skill, "key"))
	})

	t.Run("configured value", func(t *testing.T) {
		setupSkillRuntimeConfig(t, &config.Config{Skills: map[string]config.SkillConfig{
			"custom": {Settings: map[string]any{"key": "value"}},
		}})
		assert.Equal(t, "value", skillSetting(skill, " key "))
	})
}

func TestAllowedSkillCommands(t *testing.T) {
	t.Run("setting list replaces defaults and skips non-strings and blanks", func(t *testing.T) {
		setupSkillRuntimeConfig(t, &config.Config{Skills: map[string]config.SkillConfig{
			"custom": {Settings: map[string]any{"allowed": []any{" gmail ", 7, "", "   ", "drive"}}},
		}})
		skill := skills.Definition{Name: "custom", Runtime: &skills.RuntimeConfiguration{
			AllowedCommands:        []string{"calendar"},
			AllowedCommandsSetting: "allowed",
		}}
		assert.Equal(t, map[string]struct{}{"gmail": {}, "drive": {}}, allowedSkillCommands(skill))
	})

	t.Run("defaults skip blanks", func(t *testing.T) {
		setupSkillRuntimeConfig(t, &config.Config{})
		skill := skills.Definition{Name: "custom", Runtime: &skills.RuntimeConfiguration{
			AllowedCommands: []string{" calendar ", "  "},
		}}
		assert.Equal(t, map[string]struct{}{"calendar": {}}, allowedSkillCommands(skill))
	})

	t.Run("nothing allowed returns nil", func(t *testing.T) {
		setupSkillRuntimeConfig(t, &config.Config{Skills: map[string]config.SkillConfig{
			"custom": {Settings: map[string]any{"allowed": []any{"", 3}}},
		}})
		skill := skills.Definition{Name: "custom", Runtime: &skills.RuntimeConfiguration{
			AllowedCommands:        []string{"calendar"},
			AllowedCommandsSetting: "allowed",
		}}
		assert.Nil(t, allowedSkillCommands(skill))
	})
}

func TestSkillCommandParsingHelpers(t *testing.T) {
	runtime := &skills.RuntimeConfiguration{
		StripArgs:               []string{"--json"},
		StripValueFlags:         []string{"--output"},
		StripArgPrefixes:        []string{"--color="},
		TopLevelSkipValueFlags:  []string{"--account"},
		TopLevelSkipArgPrefixes: []string{"--profile="},
	}
	got := normalizeSkillCommand(runtime, []string{" --json ", "--output", "table", "--color=always", "", "--account", "me", "--profile=x", "-v", "gmail", "list"})
	assert.Equal(t, []string{"--account", "me", "--profile=x", "-v", "gmail", "list"}, got)
	assert.Equal(t, "gmail", firstSkillCommand(runtime, append([]string{""}, got...)))
	assert.Empty(t, firstSkillCommand(runtime, []string{"--account", "me", "-v"}))

	assert.True(t, hasAnyPrefix("--color=always", []string{"--x", "--color="}))
	assert.False(t, hasAnyPrefix("gmail", []string{"--"}))
}

func TestRunSkillCommandArgsValidation(t *testing.T) {
	setupSkillRuntimeConfig(t, &config.Config{})
	ctx := context.Background()

	_, err := runSkillCommandArgs(ctx, skills.Definition{Name: "custom"}, []string{"x"})
	require.EqualError(t, err, `skill "custom" has no runtime metadata`)

	_, err = runSkillCommandArgs(ctx, skills.Definition{Name: "custom", Runtime: &skills.RuntimeConfiguration{Type: "http"}}, []string{"x"})
	require.EqualError(t, err, `skill "custom" uses unsupported runtime type "http"`)

	_, err = runSkillCommandArgs(ctx, skills.Definition{Name: "custom", Runtime: &skills.RuntimeConfiguration{}}, []string{" ", ""})
	require.EqualError(t, err, "command is required")

	_, err = runSkillCommandArgs(ctx, skills.Definition{Name: "custom", Runtime: &skills.RuntimeConfiguration{}}, []string{"-v"})
	require.EqualError(t, err, "a custom command is required")

	_, err = runSkillCommandArgs(ctx, skills.Definition{Name: "gogcli", Runtime: &skills.RuntimeConfiguration{}}, []string{"-v"})
	require.EqualError(t, err, "a gog service command is required")

	_, err = runSkillCommandArgs(ctx, skills.Definition{Name: "custom", Runtime: &skills.RuntimeConfiguration{
		AllowedCommands: []string{"list"},
	}}, []string{"delete"})
	require.EqualError(t, err, `custom command "delete" is not allowed`)

	_, err = runSkillCommandArgs(ctx, skills.Definition{Name: "custom", Runtime: &skills.RuntimeConfiguration{Binary: "  "}}, []string{"list"})
	require.EqualError(t, err, `skill "custom" has no runtime binary configured`)

	missing := filepath.Join(t.TempDir(), "missing-bin")
	_, err = runSkillCommandArgs(ctx, skills.Definition{Name: "custom", Runtime: &skills.RuntimeConfiguration{Binary: missing}}, []string{"list"})
	require.EqualError(t, err, fmt.Sprintf("custom binary %q not found on PATH", missing))
}

func TestRunSkillCommandArgsExecution(t *testing.T) {
	setupSkillRuntimeConfig(t, &config.Config{})
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")
	ctx := context.Background()

	out, err := runSkillCommandArgs(ctx, helperSkill("custom", "echo"), []string{"list", "--all"})
	require.NoError(t, err)
	assert.Equal(t, "args=list --all", out)

	_, err = runSkillCommandArgs(ctx, helperSkill("custom", "silent"), []string{"list"})
	require.EqualError(t, err, "custom returned no output")

	_, err = runSkillCommandArgs(ctx, helperSkill("custom", "fail-loud"), []string{"list"})
	require.EqualError(t, err, "custom failed: boom from helper")

	_, err = runSkillCommandArgs(ctx, helperSkill("custom", "fail-quiet"), []string{"list"})
	require.Error(t, err)
	assert.True(t, strings.HasPrefix(err.Error(), "custom failed: exit status 3"), err.Error())
}

func TestRunSkillCommandArgsUsesExistingPathWhenLookupFails(t *testing.T) {
	setupSkillRuntimeConfig(t, &config.Config{})
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")

	bin := filepath.Join(t.TempDir(), "gog-on-disk")
	require.NoError(t, os.WriteFile(bin, []byte("not executable"), 0o600))

	origLook, origCmd := gogLookPath, gogCommand
	t.Cleanup(func() { gogLookPath, gogCommand = origLook, origCmd })
	gogLookPath = func(string) (string, error) { return "", errors.New("not on PATH") }
	var gotBin string
	gogCommand = func(ctx context.Context, name string, args ...string) *exec.Cmd {
		gotBin = name
		return exec.CommandContext(ctx, os.Args[0], args...)
	}

	skill := helperSkill("gogcli", "echo")
	skill.Runtime.Binary = bin
	out, err := runSkillCommandArgs(context.Background(), skill, []string{"gmail"})
	require.NoError(t, err)
	assert.Equal(t, bin, gotBin, "an existing path is used as-is when lookup fails")
	assert.Equal(t, "args=gmail", out)
}

func TestSyncSkillToolsNilServerIsNoOp(t *testing.T) {
	setupSkillRuntimeConfig(t, nil)
	assert.NotPanics(t, func() { syncSkillTools(nil, enabledSkillsConfig()) })
}

func TestSyncSkillToolsRemovesConfiguredSkillsWithoutDefinitions(t *testing.T) {
	setupSkillRuntimeConfig(t, nil)
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")

	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "test"}, nil)
	registerSkillRuntimeTool(srv, helperSkill("ghost", "echo"))
	require.Contains(t, liveServerToolNames(t, srv), "skill_ghost")

	syncSkillTools(srv, &config.Config{Skills: map[string]config.SkillConfig{"ghost": {Enabled: true}}})
	assert.NotContains(t, liveServerToolNames(t, srv), "skill_ghost",
		"a configured skill with no installed definition loses its stale tool")
}

func TestRegisterSkillRuntimeToolCallsCommand(t *testing.T) {
	setupSkillRuntimeConfig(t, &config.Config{})
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")

	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "test"}, nil)
	ok := helperSkill("custom", "echo")
	ok.Description = "Custom skill."
	registerSkillRuntimeTool(srv, ok)
	registerSkillRuntimeTool(srv, helperSkill("broken", "fail-loud"))

	client, err := NewInProcessClient(context.Background(), srv)
	require.NoError(t, err)
	defer func() { _ = client.Close() }()

	tools, err := client.ListTools(context.Background())
	require.NoError(t, err)
	var desc string
	for _, tool := range tools {
		if tool.Name == "skill_custom" {
			desc = tool.Description
		}
	}
	assert.Equal(t, "Custom skill. Arguments: command (array of strings, required).", desc)

	res, err := client.CallTool(context.Background(), "skill_custom", map[string]any{"command": []string{"list"}})
	require.NoError(t, err)
	require.False(t, res.IsError)
	require.Len(t, res.Content, 1)
	assert.Equal(t, "args=list", res.Content[0].(*sdkmcp.TextContent).Text)

	res, err = client.CallTool(context.Background(), "skill_broken", map[string]any{"command": []string{"list"}})
	require.NoError(t, err)
	require.True(t, res.IsError)
	require.Len(t, res.Content, 1)
	assert.Contains(t, res.Content[0].(*sdkmcp.TextContent).Text, "broken failed: boom from helper")
}

func TestSyncSkillToolsKeepsToolsBesideMalformedManifest(t *testing.T) {
	setupSkillRuntimeConfig(t, nil)
	home, err := os.UserHomeDir()
	require.NoError(t, err)
	dir := filepath.Join(home, ".agents", "skills", "badjson")
	require.NoError(t, os.MkdirAll(dir, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("body"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aviary-skill.json"), []byte(`{"settings": `), 0o600))

	logs := testenv.CaptureLogs(t, nil)

	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "test"}, nil)
	syncSkillTools(srv, enabledSkillsConfig())

	names := liveServerToolNames(t, srv)
	assert.Contains(t, names, himalayaToolName, "a bad manifest in another skill keeps enabled skill tools registered")
	assert.Contains(t, names, gogcliToolName)
	assert.Contains(t, logs.String(), "skill=badjson")
	assert.Contains(t, logs.String(), "unexpected end of JSON input")

	skill, err := builtinSkillDefinition("himalaya")
	require.NoError(t, err)
	assert.NotNil(t, skill.Runtime)
}

func TestSkillRuntimeListInstalledFailure(t *testing.T) {
	setupSkillRuntimeConfig(t, nil)
	t.Setenv("GO_WANT_HELPER_PROCESS", "1")
	listErr := errors.New("skills dir unreadable")
	orig := listInstalledSkills
	listInstalledSkills = func(*config.Config) ([]skills.Definition, error) { return nil, listErr }
	t.Cleanup(func() { listInstalledSkills = orig })

	srv := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "test"}, nil)
	registerSkillRuntimeTool(srv, helperSkill("custom", "echo"))
	logs := testenv.CaptureLogs(t, nil)

	syncSkillTools(srv, enabledSkillsConfig())
	names := liveServerToolNames(t, srv)
	assert.Contains(t, names, "skill_custom", "a failed listing leaves existing tools untouched")
	assert.NotContains(t, names, gogcliToolName)
	assert.NotContains(t, names, himalayaToolName)
	assert.Contains(t, logs.String(), "skill tools not registered")
	assert.Contains(t, logs.String(), "skills dir unreadable")

	_, err := builtinSkillDefinition("gogcli")
	require.ErrorIs(t, err, listErr)
	_, err = runGogCLI(context.Background(), gogcliRunArgs{Command: []string{"gmail", "search"}, Account: "a@example.com"})
	require.ErrorIs(t, err, listErr)
	_, err = runHimalayaCLI(context.Background(), himalayaRunArgs{Command: []string{"envelope", "list"}})
	require.ErrorIs(t, err, listErr)
}
