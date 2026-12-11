package skills

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(link), 0o700))
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
}

func findSkill(t *testing.T, list []Definition, name string) Definition {
	t.Helper()
	for _, sk := range list {
		if sk.Name == name {
			return sk
		}
	}
	t.Fatalf("skill %q not listed in %v", name, list)
	return Definition{}
}

func TestListInstalledFollowsSymlinkedSkillDir(t *testing.T) {
	_, agentsDir := isolateSkillDirs(t)
	useBuiltinFS(t, fstest.MapFS{})
	target := filepath.Join(t.TempDir(), "my-skill")
	writeSkillFile(t, target, "SKILL.md", "---\nname: linked\ndescription: Linked skill\n---\nBody\n")
	symlinkOrSkip(t, target, filepath.Join(agentsDir, "my-skill"))

	list, err := ListInstalled(&config.Config{})
	require.NoError(t, err)
	sk := findSkill(t, list, "linked")
	assert.Equal(t, "Linked skill", sk.Description)
	assert.Equal(t, filepath.Join(agentsDir, "my-skill", "SKILL.md"), sk.Path)
}

func TestListInstalledFollowsSymlinkedRoot(t *testing.T) {
	_, agentsDir := isolateSkillDirs(t)
	useBuiltinFS(t, fstest.MapFS{})
	targetRoot := t.TempDir()
	writeSkillFile(t, filepath.Join(targetRoot, "a"), "SKILL.md", "---\nname: alpha\ndescription: A\n---\nA body\n")
	writeSkillFile(t, filepath.Join(targetRoot, "b"), "SKILL.md", "B body\n")
	symlinkOrSkip(t, targetRoot, agentsDir)

	list, err := ListInstalled(&config.Config{})
	require.NoError(t, err)
	assert.Equal(t, "A", findSkill(t, list, "alpha").Description)
	assert.Equal(t, "B body", findSkill(t, list, "b").Content)
}

func TestLoadDiskSurvivesSymlinkLoop(t *testing.T) {
	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "s"), "SKILL.md", "body")
	symlinkOrSkip(t, root, filepath.Join(root, "s", "loop"))

	list, err := loadDisk(root)
	require.NoError(t, err)
	require.Len(t, list, 1)
	assert.Equal(t, "s", list[0].Name)
}

func TestParseSkillCRLFFrontmatter(t *testing.T) {
	raw := "\ufeff---\r\nname: crlf-skill\r\ndescription: CRLF skill\r\n---\r\nBody line\r\nSecond\r\n"
	sk, err := parseSkill("crlf", raw, manifest{})
	require.NoError(t, err)
	assert.Equal(t, "crlf-skill", sk.Name)
	assert.Equal(t, "CRLF skill", sk.Description)
	assert.Equal(t, "Body line\nSecond", sk.Content)
}

func TestParseSkillFrontmatterOnly(t *testing.T) {
	sk, err := parseSkill("x", "---\nname: only\ndescription: d\n---", manifest{})
	require.NoError(t, err)
	assert.Equal(t, "only", sk.Name)
	assert.Equal(t, "d", sk.Description)
	assert.Empty(t, sk.Content)
}

func TestListInstalledListsInvalidFrontmatterWithError(t *testing.T) {
	aviaryDir, _ := isolateSkillDirs(t)
	useBuiltinFS(t, fstest.MapFS{})
	writeSkillFile(t, filepath.Join(aviaryDir, "broken"), "SKILL.md", "---\nname: [oops\n---\nbody\n")

	cfg := &config.Config{Skills: map[string]config.SkillConfig{"broken": {Enabled: true}}}
	list, err := ListInstalled(cfg)
	require.NoError(t, err)
	sk := findSkill(t, list, "broken")
	assert.Contains(t, sk.Error, "invalid frontmatter")
	assert.False(t, sk.Enabled, "a skill that failed to load is never enabled")
}

func TestListInstalledAviaryDirBeatsAgentsDir(t *testing.T) {
	aviaryDir, agentsDir := isolateSkillDirs(t)
	useBuiltinFS(t, fstest.MapFS{})
	writeSkillFile(t, filepath.Join(aviaryDir, "a"), "SKILL.md", "---\nname: dup\ndescription: aviary\n---\nx\n")
	loser := writeSkillFile(t, filepath.Join(agentsDir, "b"), "SKILL.md", "---\nname: dup\ndescription: agents\n---\nx\n")

	list, err := ListInstalled(&config.Config{})
	require.NoError(t, err)
	sk := findSkill(t, list, "dup")
	assert.Equal(t, "aviary", sk.Description)
	assert.Equal(t, []string{"shadows " + loser + ", which has the same name"}, sk.Warnings)
}

func TestListInstalledSameDirCollisionFirstWins(t *testing.T) {
	aviaryDir, _ := isolateSkillDirs(t)
	useBuiltinFS(t, fstest.MapFS{})
	writeSkillFile(t, filepath.Join(aviaryDir, "a"), "SKILL.md", "---\nname: dup\ndescription: first\n---\nx\n")
	loser := writeSkillFile(t, filepath.Join(aviaryDir, "b"), "SKILL.md", "---\nname: dup\ndescription: second\n---\nx\n")

	list, err := ListInstalled(&config.Config{})
	require.NoError(t, err)
	sk := findSkill(t, list, "dup")
	assert.Equal(t, "first", sk.Description)
	assert.Equal(t, []string{"shadows " + loser + ", which has the same name"}, sk.Warnings)
}

func TestListInstalledDiskOverrideKeepsBuiltinRuntime(t *testing.T) {
	aviaryDir, agentsDir := isolateSkillDirs(t)
	useBuiltinFS(t, fstest.MapFS{
		"tool/SKILL.md":          {Data: []byte("---\nname: tool\ndescription: builtin\n---\nbuiltin\n")},
		"tool/aviary-skill.json": {Data: []byte(`{"runtime":{"binary":"tool"},"settings":{"type":"object"}}`)},
	})
	writeSkillFile(t, filepath.Join(agentsDir, "notes"), "SKILL.md", "---\nname: tool\ndescription: agents notes\n---\nx\n")
	agentsPath := filepath.Join(agentsDir, "notes", "SKILL.md")
	writeSkillFile(t, filepath.Join(aviaryDir, "notes"), "SKILL.md", "---\nname: tool\ndescription: my notes\n---\nmine\n")

	list, err := ListInstalled(&config.Config{})
	require.NoError(t, err)
	sk := findSkill(t, list, "tool")
	assert.Equal(t, "disk", sk.Source)
	assert.Equal(t, "mine", sk.Content)
	require.NotNil(t, sk.Runtime, "a disk override without a manifest keeps the builtin runtime tool")
	assert.Equal(t, "tool", sk.Runtime.Binary)
	assert.Equal(t, map[string]any{"type": "object"}, sk.SettingsSchema)
	assert.Equal(t, []string{
		"shadows " + agentsPath + ", which has the same name",
		"overrides builtin tool; keeps its runtime tool",
	}, sk.Warnings)
}

func TestListInstalledDiskOverrideWithManifestReplacesRuntime(t *testing.T) {
	aviaryDir, _ := isolateSkillDirs(t)
	useBuiltinFS(t, fstest.MapFS{
		"tool/SKILL.md":          {Data: []byte("builtin\n")},
		"tool/aviary-skill.json": {Data: []byte(`{"runtime":{"binary":"tool"}}`)},
	})
	dir := filepath.Join(aviaryDir, "tool")
	writeSkillFile(t, dir, "SKILL.md", "mine\n")
	writeSkillFile(t, dir, "aviary-skill.json", `{"settings":{"type":"object"}}`)

	list, err := ListInstalled(&config.Config{})
	require.NoError(t, err)
	sk := findSkill(t, list, "tool")
	assert.Nil(t, sk.Runtime)
	assert.Equal(t, []string{"overrides builtin tool"}, sk.Warnings)
}
