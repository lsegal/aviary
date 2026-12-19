package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/codingskills"
	"github.com/lsegal/aviary/internal/config"
)

// stubProjectCheck replaces gh, PATH lookups, the home directory and the
// configuration for one test. gh answers from responses keyed by the joined
// arguments; a missing key fails the call. The configuration runs jobs on
// claude, codex and opencode until a test sets its own with
// stubProjectConfig.
func stubProjectCheck(t *testing.T, onPath []string, responses map[string]string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	oldGH, oldLook, oldHome, oldConfig := projectGH, projectLookPath, projectHomeDir, projectConfig
	t.Cleanup(func() {
		projectGH, projectLookPath, projectHomeDir, projectConfig = oldGH, oldLook, oldHome, oldConfig
	})
	stubProjectConfig(&config.Config{Models: config.ModelsConfig{Defaults: &config.ModelDefaults{
		Model: config.Models("cli/claude"), Fallbacks: []string{"cli/codex", "cli/opencode"},
	}}})
	projectGH = func(_ context.Context, args ...string) ([]byte, error) {
		if out, ok := responses[strings.Join(args, " ")]; ok {
			return []byte(out), nil
		}
		return nil, errors.New("HTTP 404: Not Found")
	}
	projectLookPath = func(name string) (string, error) {
		for _, p := range onPath {
			if p == name {
				return "/usr/local/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
	projectHomeDir = func() (string, error) { return home, nil }
	return home
}

func stubProjectConfig(cfg *config.Config) {
	projectConfig = func() (*config.Config, error) { return cfg, nil }
}

func installSkill(t *testing.T, home, dir, version string) {
	t.Helper()
	path := filepath.Join(home, dir, "gh-fix", "SKILL.md")
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	front := "---\nname: gh-fix\n"
	if version != "" {
		front += "version: " + version + "\n"
	}
	require.NoError(t, os.WriteFile(path, []byte(front+"---\n# gh-fix\n"), 0o644))
}

func checkByName(res *ProjectCheckResult) map[string]ProjectCheck {
	out := map[string]ProjectCheck{}
	for _, c := range res.Checks {
		out[c.Name] = c
	}
	return out
}

func TestProjectCheckAllReady(t *testing.T) {
	home := stubProjectCheck(t, []string{"gh", "claude", "codex"}, map[string]string{
		"auth status":              "",
		"api repos/lsegal/zvidlib": `{"full_name":"lsegal/zvidlib","permissions":{"push":false}}`,
	})
	installSkill(t, home, ".claude/skills", "1.6.0")
	installSkill(t, home, ".agents/skills", "1.6.0")

	res, err := runProjectCheck(context.Background(), projectCheckArgs{Target: "https://github.com/lsegal/zvidlib.git"})
	require.NoError(t, err)
	assert.Equal(t, "lsegal/zvidlib", res.Target)
	assert.Equal(t, "repo", res.Kind)
	assert.True(t, res.OK)
	assert.True(t, res.Fork)
	checks := checkByName(res)
	assert.Equal(t, projectCheckOK, checks["github"].Status)
	assert.Equal(t, "Found claude and codex", checks["clis"].Message)
	assert.Equal(t, "gh-fix 1.6.0 installed for all 2", checks["skills"].Message)
	_, hasLabel := checks["ready_label"]
	assert.False(t, hasLabel, "pickup needs no label, so none is checked")
	assert.Equal(t, projectCheckWarn, checks["fork"].Status)
	assert.Len(t, res.CLIs, 2)
	assert.Equal(t, "1.6.0", res.CLIs[1].Skills["gh-fix"])
}

func TestProjectCheckFindsSkillsInCLIAlternateDirs(t *testing.T) {
	home := stubProjectCheck(t, []string{"gh", "codex", "opencode"}, map[string]string{"auth status": ""})
	installSkill(t, home, ".codex/skills", "1.7.0")
	installSkill(t, home, ".config/opencode/skill", "1.7.0")

	res, err := runProjectCheck(context.Background(), projectCheckArgs{Target: "users/lsegal/projects/4"})
	require.NoError(t, err)
	checks := checkByName(res)
	assert.Equal(t, "Found codex and opencode", checks["clis"].Message)
	assert.Equal(t, "gh-fix 1.7.0 installed for all 2", checks["skills"].Message)
}

func TestProjectCheckListsRegistryCLIsWhenNoneFound(t *testing.T) {
	stubProjectCheck(t, []string{"gh"}, map[string]string{"auth status": ""})
	res, err := runProjectCheck(context.Background(), projectCheckArgs{Target: "users/lsegal/projects/4"})
	require.NoError(t, err)
	msg := checkByName(res)["clis"].Message
	for _, cli := range codingskills.Default().CLIs() {
		assert.Contains(t, msg, cli.ID)
	}
}

func TestProjectCheckReportsEachFailure(t *testing.T) {
	stubProjectCheck(t, []string{"gh", "codex"}, map[string]string{
		"auth status":              "",
		"api repos/lsegal/zvidlib": `{"permissions":{"push":true}}`,
	})
	res, err := runProjectCheck(context.Background(), projectCheckArgs{Target: "lsegal/zvidlib"})
	require.NoError(t, err)
	assert.False(t, res.OK)
	assert.False(t, res.Fork)
	checks := checkByName(res)
	assert.Equal(t, projectCheckFail, checks["skills"].Status)
	assert.Equal(t, "gh-fix is not installed for codex", checks["skills"].Message)
	_, hasFork := checks["fork"]
	assert.False(t, hasFork)
}

// The screenshot in #1018: a project running on claude/opus must not need
// attention because agy, gemini and opencode, which it never uses, lack gh-fix.
func TestProjectCheckIgnoresSkillsOfUnusedCLIs(t *testing.T) {
	home := stubProjectCheck(t, []string{"gh", "agy", "claude", "gemini", "opencode"}, map[string]string{
		"auth status":             "",
		"api repos/lsegal/aviary": `{"permissions":{"push":true}}`,
	})
	stubProjectConfig(&config.Config{Agents: []config.AgentConfig{
		{Name: "Aviary", Model: config.Models("claude/opus"), Projects: config.AgentProjectsConfig{{Target: "lsegal/aviary"}}},
	}})
	installSkill(t, home, ".claude/skills", "1.6.0")

	res, err := runProjectCheck(context.Background(), projectCheckArgs{Target: "lsegal/aviary"})
	require.NoError(t, err)
	assert.True(t, res.OK, "unused CLIs never need attention")
	checks := checkByName(res)
	assert.Equal(t, projectCheckOK, checks["skills"].Status)
	assert.Equal(t, "gh-fix 1.6.0 installed for claude", checks["skills"].Message)
	assert.Equal(t, projectCheckInfo, checks["skills_unused"].Status)
	assert.Equal(t, "gh-fix also missing for agy, gemini and opencode (not used)", checks["skills_unused"].Message)
	for _, cli := range res.CLIs {
		assert.Equal(t, cli.Name == "claude", cli.Used, cli.Name)
	}
}

func TestProjectCheckFailsForUsedCLIsMissingSkills(t *testing.T) {
	home := stubProjectCheck(t, []string{"gh", "claude", "codex", "gemini", "cline"}, map[string]string{"auth status": ""})
	installSkill(t, home, ".claude/skills", "")
	cfg := &config.Config{
		Agents:   []config.AgentConfig{{Name: "coder", Model: config.Models("claude/opus"), Projects: config.AgentProjectsConfig{{Target: "users/lsegal/projects/4"}}}},
		Projects: config.ProjectsConfig{ChatModel: config.Models("claude/opus")},
	}
	stubProjectConfig(cfg)
	check := func(args projectCheckArgs) ProjectCheck {
		t.Helper()
		args.Target = "users/lsegal/projects/4"
		res, err := runProjectCheck(context.Background(), args)
		require.NoError(t, err)
		assert.Equal(t, checkByName(res)["skills"].Status != projectCheckFail, res.OK)
		return checkByName(res)["skills"]
	}

	assert.Equal(t, projectCheckOK, check(projectCheckArgs{}).Status)
	assert.Equal(t, "gh-fix is not installed for codex", check(projectCheckArgs{Models: []string{"codex/gpt-5.6-terra"}}).Message,
		"an unsaved primary model is checked")
	assert.Equal(t, "gh-fix is not installed for gemini", check(projectCheckArgs{Agent: "coder", Models: []string{"claude/opus", "cli/gemini"}}).Message,
		"an agent fallback is checked")

	cfg.Projects.ChatFallbacks = []string{"cline/m"}
	assert.Equal(t, "gh-fix is not installed for cline", check(projectCheckArgs{}).Message, "a chat fallback is checked")
	cfg.Projects.ChatFallbacks = nil
	cfg.Projects.UnblockAgent = "codex"
	assert.Equal(t, "gh-fix is not installed for codex", check(projectCheckArgs{}).Message, "the unblock agent is checked")
	cfg.Projects.UnblockAgent = ""
	cfg.Agents[0].Tasks = []config.TaskConfig{{Name: "nightly", Project: "users/lsegal/projects/4", Model: config.Models("gemini/m")}}
	assert.Equal(t, "gh-fix is not installed for gemini", check(projectCheckArgs{}).Message, "a scheduled project task is checked")
}

func TestProjectCheckSignedOutAndNoCLIs(t *testing.T) {
	stubProjectCheck(t, []string{"gh"}, nil)
	res, err := runProjectCheck(context.Background(), projectCheckArgs{Target: "lsegal/zvidlib"})
	require.NoError(t, err)
	assert.False(t, res.OK)
	checks := checkByName(res)
	assert.Equal(t, "gh is not signed in; run gh auth login", checks["github"].Message)
	assert.Equal(t, projectCheckFail, checks["clis"].Status)
	assert.Equal(t, projectCheckFail, checks["skills"].Status)

	stubProjectCheck(t, nil, nil)
	res, err = runProjectCheck(context.Background(), projectCheckArgs{Target: "lsegal/zvidlib"})
	require.NoError(t, err)
	assert.Contains(t, checkByName(res)["github"].Message, "gh is not installed")
}

func TestProjectCheckUnreadableAndArchivedRepo(t *testing.T) {
	stubProjectCheck(t, []string{"gh"}, map[string]string{"auth status": ""})
	res, err := runProjectCheck(context.Background(), projectCheckArgs{Target: "lsegal/private"})
	require.NoError(t, err)
	assert.Contains(t, checkByName(res)["github"].Message, "cannot read lsegal/private")

	stubProjectCheck(t, []string{"gh"}, map[string]string{
		"auth status":          "",
		"api repos/lsegal/old": `{"archived":true,"permissions":{"push":true}}`,
	})
	res, err = runProjectCheck(context.Background(), projectCheckArgs{Target: "lsegal/old"})
	require.NoError(t, err)
	assert.Contains(t, checkByName(res)["github"].Message, "archived")
}

func TestParseProjectTarget(t *testing.T) {
	cases := []struct{ in, target, kind, repo string }{
		{"lsegal/aviary", "lsegal/aviary", "repo", "lsegal/aviary"},
		{" https://github.com/lsegal/aviary/ ", "lsegal/aviary", "repo", "lsegal/aviary"},
		{"orgs/acme/projects/12", "orgs/acme/projects/12", "board", ""},
		{"https://github.com/users/lsegal/projects/4", "users/lsegal/projects/4", "board", ""},
		{"lsegal/aviary/discussions", "lsegal/aviary/discussions", "discussions", "lsegal/aviary"},
	}
	for _, c := range cases {
		target, kind, repo, err := parseProjectTarget(c.in)
		require.NoError(t, err, c.in)
		assert.Equal(t, []string{c.target, c.kind, c.repo}, []string{target, kind, repo}, c.in)
	}
	for _, bad := range []string{"", "aviary", "https://example.com/a/b", "a/b/c/d"} {
		_, _, _, err := parseProjectTarget(bad)
		assert.Error(t, err, bad)
	}
}

func TestProjectCheckToolOverMCP(t *testing.T) {
	stubProjectCheck(t, []string{"gh"}, map[string]string{"auth status": ""})
	s := sdkmcp.NewServer(&sdkmcp.Implementation{Name: "test"}, nil)
	registerProjectCheckTool(s)
	sess := connectInMemoryMCP(t, s)

	tools, err := sess.ListTools(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, tools.Tools, 1)
	assert.True(t, tools.Tools[0].Annotations.ReadOnlyHint)

	out, err := sess.CallTool(context.Background(), &sdkmcp.CallToolParams{
		Name: "project_check", Arguments: map[string]any{"target": "users/lsegal/projects/4"},
	})
	require.NoError(t, err)
	require.False(t, out.IsError)
	var res ProjectCheckResult
	require.NoError(t, json.Unmarshal([]byte(out.Content[0].(*sdkmcp.TextContent).Text), &res))
	assert.Equal(t, "board", res.Kind)

	out, err = sess.CallTool(context.Background(), &sdkmcp.CallToolParams{
		Name: "project_check", Arguments: map[string]any{"target": "nope"},
	})
	require.NoError(t, err)
	assert.True(t, out.IsError)
}

func TestProjectCheckDefaultSeams(t *testing.T) {
	// The defaults run the real gh and load the real configuration file, so
	// point both at empty temp directories.
	t.Setenv("PATH", t.TempDir())
	cfgHome := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgHome)

	_, err := projectGH(context.Background(), "auth", "status")
	assert.Error(t, err, "gh is not on PATH")

	cfg, err := projectConfig()
	require.NoError(t, err)
	require.NotNil(t, cfg)
	assert.Empty(t, cfg.Agents)

	require.NoError(t, os.MkdirAll(filepath.Join(cfgHome, "aviary"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(cfgHome, "aviary", "aviary.yaml"), []byte("agents: [\n"), 0o644))
	_, err = projectConfig()
	assert.Error(t, err, "a malformed configuration is reported")
}

func TestParseProjectTargetRepoProjectsURL(t *testing.T) {
	target, kind, repo, err := parseProjectTarget("https://github.com/lsegal/aviary/projects/3")
	require.NoError(t, err)
	assert.Equal(t, "lsegal/aviary/projects/3", target)
	assert.Equal(t, "board", kind)
	assert.Equal(t, "lsegal/aviary", repo)
}

func TestProjectCheckRepoAccessInvalidJSON(t *testing.T) {
	stubProjectCheck(t, []string{"gh"}, map[string]string{
		"auth status":             "",
		"api repos/lsegal/aviary": "<html>not json</html>",
	})
	res, err := runProjectCheck(context.Background(), projectCheckArgs{Target: "lsegal/aviary"})
	require.NoError(t, err)
	assert.False(t, res.OK)
	github := checkByName(res)["github"]
	assert.Equal(t, projectCheckFail, github.Status)
	assert.Contains(t, github.Message, "unexpected response reading lsegal/aviary")
	assert.False(t, res.Fork)
}

func TestProjectUsedProvidersWithoutConfig(t *testing.T) {
	stubProjectCheck(t, nil, nil)
	args := projectCheckArgs{Models: []string{"codex/gpt-5.6-terra"}}

	projectConfig = func() (*config.Config, error) { return nil, errors.New("unreadable") }
	assert.Equal(t, []string{"codex"}, projectUsedProviders("lsegal/aviary", args), "a failed load still checks the form's models")

	projectConfig = func() (*config.Config, error) { return nil, nil }
	assert.Equal(t, []string{"codex"}, projectUsedProviders("lsegal/aviary", args), "a nil configuration still checks the form's models")
}

func TestCheckCLIProvidersNoneUsed(t *testing.T) {
	home := stubProjectCheck(t, []string{"claude"}, nil)
	installSkill(t, home, ".claude/skills", "1.6.0")

	var res ProjectCheckResult
	var checks []ProjectCheck
	add := func(name, status, format string, a ...any) {
		checks = append(checks, ProjectCheck{Name: name, Status: status, Message: fmt.Sprintf(format, a...)})
	}
	checkCLIProviders(&res, nil, add)
	require.Len(t, checks, 2)
	assert.Equal(t, ProjectCheck{Name: "clis", Status: projectCheckOK, Message: "Found claude"}, checks[0])
	assert.Equal(t, ProjectCheck{
		Name: "skills", Status: projectCheckOK,
		Message: "No installed CLI provider runs this project's jobs, so none needs gh-fix",
	}, checks[1])
	require.Len(t, res.CLIs, 1)
	assert.False(t, res.CLIs[0].Used)
}

func TestProjectCheckSkillsInstalledForSomeUsedCLIs(t *testing.T) {
	// The default stub configuration runs on claude, codex and opencode; agy is
	// installed with gh-fix but unused.
	home := stubProjectCheck(t, []string{"gh", "agy", "claude", "codex"}, map[string]string{"auth status": ""})
	installSkill(t, home, ".claude/skills", "1.6.0")
	installSkill(t, home, ".agents/skills", "1.6.0")
	for _, def := range codingskills.Default().CLIs() {
		if def.ID == "agy" {
			dir, err := filepath.Rel(home, codingskills.Env{Home: home}.SkillsDirs(def.Target)[0])
			require.NoError(t, err)
			installSkill(t, home, dir, "1.6.0")
		}
	}

	res, err := runProjectCheck(context.Background(), projectCheckArgs{Target: "users/lsegal/projects/4"})
	require.NoError(t, err)
	assert.True(t, res.OK)
	checks := checkByName(res)
	assert.Equal(t, "Found agy, claude and codex", checks["clis"].Message)
	assert.Equal(t, projectCheckOK, checks["skills"].Status)
	assert.Equal(t, "gh-fix 1.6.0 installed for claude and codex", checks["skills"].Message)
	_, hasUnused := checks["skills_unused"]
	assert.False(t, hasUnused, "agy has gh-fix too")
}

func TestFindInstalledSkillWithoutFrontmatterVersion(t *testing.T) {
	cases := map[string]string{
		"no front matter":        "# gh-fix\nversion: 9.9.9\n",
		"unterminated":           "---\nname: gh-fix\n",
		"closed without version": "---\nname: gh-fix\n---\nversion: 9.9.9\n",
		"empty file":             "",
	}
	for name, body := range cases {
		dir := t.TempDir()
		path := filepath.Join(dir, "gh-fix", "SKILL.md")
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		require.NoError(t, os.WriteFile(path, []byte(body), 0o644))
		version, ok := findInstalledSkill([]string{filepath.Join(dir, "missing"), dir}, "gh-fix")
		assert.True(t, ok, name)
		assert.Empty(t, version, name)
	}
	_, ok := findInstalledSkill([]string{t.TempDir()}, "gh-fix")
	assert.False(t, ok)
}

func TestJoinList(t *testing.T) {
	assert.Empty(t, joinList(nil, "or"))
	assert.Equal(t, "a", joinList([]string{"a"}, "or"))
	assert.Equal(t, "a or b", joinList([]string{"a", "b"}, "or"))
	assert.Equal(t, "a, b and c", joinAnd([]string{"a", "b", "c"}))
}
