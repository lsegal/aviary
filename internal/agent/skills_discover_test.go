package agent

import (
	"os"
	"path/filepath"
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeSkillTestFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func skillNames(skills []Skill) []string {
	names := make([]string, 0, len(skills))
	for _, s := range skills {
		names = append(names, s.Name)
	}
	sort.Strings(names)
	return names
}

func TestDiscoverSkillsSkipsHiddenDirsAndOtherFiles(t *testing.T) {
	root := t.TempDir()
	writeSkillTestFile(t, filepath.Join(root, "summarise", "SKILL.md"), "Summarise things.")
	writeSkillTestFile(t, filepath.Join(root, "nested", "deep", "skill.md"), "Lowercase name still matches.")
	writeSkillTestFile(t, filepath.Join(root, ".hidden", "SKILL.md"), "Should be skipped.")
	writeSkillTestFile(t, filepath.Join(root, "summarise", "README.md"), "Not a skill.")
	writeSkillTestFile(t, filepath.Join(root, "notes", "SKILL.txt"), "Not a skill either.")

	skills, err := DiscoverSkills(root)
	require.NoError(t, err)
	assert.Equal(t, []string{"deep", "summarise"}, skillNames(skills))
}

func TestDiscoverSkillsWalksHiddenRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".skills")
	writeSkillTestFile(t, filepath.Join(root, "review", "SKILL.md"), "Review code.")
	writeSkillTestFile(t, filepath.Join(root, "review", ".cache", "SKILL.md"), "Skipped.")

	skills, err := DiscoverSkills(root)
	require.NoError(t, err)
	require.Len(t, skills, 1)
	assert.Equal(t, Skill{Name: "review", Content: "Review code."}, skills[0])
}

func TestDiscoverSkillsMissingDirReturnsNothing(t *testing.T) {
	skills, err := DiscoverSkills(filepath.Join(t.TempDir(), "missing"))
	assert.NoError(t, err)
	assert.Empty(t, skills)
}

func TestSkipHiddenDir(t *testing.T) {
	root := t.TempDir()
	hidden := filepath.Join(root, ".git")
	visible := filepath.Join(root, "skills")
	require.NoError(t, os.Mkdir(hidden, 0o755))
	require.NoError(t, os.Mkdir(visible, 0o755))

	stat := func(p string) os.FileInfo {
		info, err := os.Stat(p)
		require.NoError(t, err)
		return info
	}
	assert.Equal(t, filepath.SkipDir, skipHiddenDir(root, hidden, stat(hidden)))
	assert.NoError(t, skipHiddenDir(root, visible, stat(visible)))
	assert.NoError(t, skipHiddenDir(hidden, hidden, stat(hidden)))
}

func TestReadSkillUnreadableFile(t *testing.T) {
	skill, ok := readSkill(filepath.Join(t.TempDir(), "gone", "SKILL.md"))
	assert.False(t, ok)
	assert.Equal(t, Skill{}, skill)
}

func TestReadSkillAtRootIsNamedDefault(t *testing.T) {
	dir := t.TempDir()
	writeSkillTestFile(t, filepath.Join(dir, "SKILL.md"), "Root skill.")
	t.Chdir(dir)

	skill, ok := readSkill("SKILL.md")
	require.True(t, ok)
	assert.Equal(t, Skill{Name: "default", Content: "Root skill."}, skill)
}

func TestReadSkillInvalidFrontmatterUsesRawContent(t *testing.T) {
	raw := "---\nname: [unclosed\n---\nBody text.\n"
	path := filepath.Join(t.TempDir(), "broken", "SKILL.md")
	writeSkillTestFile(t, path, raw)

	skill, ok := readSkill(path)
	require.True(t, ok)
	assert.Equal(t, Skill{Name: "broken", Content: raw}, skill)
}

func TestReadSkillFrontmatterOverridesName(t *testing.T) {
	path := filepath.Join(t.TempDir(), "dir-name", "SKILL.md")
	writeSkillTestFile(t, path, "---\nname: custom\ndescription: Does things.\n---\nBody.\n")

	skill, ok := readSkill(path)
	require.True(t, ok)
	assert.Equal(t, Skill{Name: "custom", Description: "Does things.", Content: "Body."}, skill)
}

func TestParseSkillFileUnterminatedFrontmatter(t *testing.T) {
	data := "---\nname: never-closed\nBody without closing delimiter.\n"
	skill, err := parseSkillFile("fallback", []byte(data))
	require.NoError(t, err)
	assert.Equal(t, Skill{Name: "fallback", Content: data}, skill)
}

func TestParseSkillFileWithoutFrontmatter(t *testing.T) {
	skill, err := parseSkillFile("plain", []byte("Just markdown."))
	require.NoError(t, err)
	assert.Equal(t, Skill{Name: "plain", Content: "Just markdown."}, skill)
}

func TestParseSkillFileInvalidYAML(t *testing.T) {
	skill, err := parseSkillFile("fallback", []byte("---\nname: [unclosed\n---\nBody.\n"))
	assert.Error(t, err)
	assert.Equal(t, Skill{}, skill)
}

func TestParseSkillFileBlankNameKeepsDefault(t *testing.T) {
	skill, err := parseSkillFile("fallback", []byte("---\nname: \"  \"\n---\nBody.\n"))
	require.NoError(t, err)
	assert.Equal(t, Skill{Name: "fallback", Content: "Body."}, skill)
}
