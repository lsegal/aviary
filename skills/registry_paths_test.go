package skills

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
)

// isolateSkillDirs points both installed-skill directories at fresh temp dirs
// and returns the Aviary skills dir and the shared agents skills dir.
func isolateSkillDirs(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	home := t.TempDir()
	t.Setenv("AVIARY_CONFIG_BASE_DIR", base)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return filepath.Join(base, "skills"), filepath.Join(home, ".agents", "skills")
}

// useBuiltinFS replaces the builtin skills source for the rest of the test.
func useBuiltinFS(t *testing.T, fsys fs.FS) {
	t.Helper()
	orig := builtinSource
	builtinSource = func() fs.FS { return fsys }
	t.Cleanup(func() { builtinSource = orig })
}

func writeSkillFile(t *testing.T, dir, name, data string) string {
	t.Helper()
	require.NoError(t, os.MkdirAll(dir, 0o700))
	p := filepath.Join(dir, name)
	require.NoError(t, os.WriteFile(p, []byte(data), 0o600))
	return p
}

// globErrFS fails every glob, the only way fs.Glob errors on a fixed pattern.
type globErrFS struct{ fstest.MapFS }

func (globErrFS) Glob(string) ([]string, error) { return nil, errors.New("glob failed") }

// openErrFS lists files from its MapFS but refuses to open the named one. The
// MapFS is a named field so its ReadFile method, which skips Open, is not promoted.
type openErrFS struct {
	files fstest.MapFS
	deny  string
}

func (f openErrFS) Open(name string) (fs.File, error) {
	if name == f.deny {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return f.files.Open(name)
}

func TestAgentsInstalledDirFallsBackWithoutHomeDir(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")

	assert.Equal(t, filepath.Join(".agents", "skills"), AgentsInstalledDir())
}

func TestInstalledDirsSkipsDuplicateDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	// The Aviary skills dir resolves to the same place as ~/.agents/skills.
	t.Setenv("AVIARY_CONFIG_BASE_DIR", filepath.Join(home, ".agents", "x", ".."))

	assert.Equal(t, []string{filepath.Join(home, ".agents", "skills")}, InstalledDirs())
}

func TestListInstalledReturnsEmbeddedError(t *testing.T) {
	isolateSkillDirs(t)
	useBuiltinFS(t, fstest.MapFS{
		"bad/SKILL.md": {Data: []byte("---\nname: [unclosed\n---\nbody\n")},
	})

	list, err := ListInstalled(&config.Config{})
	assert.Error(t, err)
	assert.Nil(t, list)
}

func TestListInstalledIsolatesMalformedManifest(t *testing.T) {
	aviaryDir, agentsDir := isolateSkillDirs(t)
	useBuiltinFS(t, fstest.MapFS{
		"tool/SKILL.md":          {Data: []byte("Builtin body\n")},
		"tool/aviary-skill.json": {Data: []byte(`{"runtime":{"type":"command","binary":"tool"}}`)},
	})
	brokenDir := filepath.Join(agentsDir, "broken")
	writeSkillFile(t, brokenDir, "SKILL.md", "---\nname: broken\ndescription: Broken skill\n---\nbody\n")
	writeSkillFile(t, brokenDir, "aviary-skill.json", `{"settings": `)
	fineDir := filepath.Join(aviaryDir, "fine")
	writeSkillFile(t, fineDir, "SKILL.md", "fine body")
	writeSkillFile(t, fineDir, "aviary-skill.json", `{"runtime":{"type":"command","binary":"fine"}}`)

	list, err := ListInstalled(&config.Config{Skills: map[string]config.SkillConfig{"tool": {Enabled: true}}})
	require.NoError(t, err, "one bad manifest must not fail the whole list")
	require.Len(t, list, 3)

	broken, fine, tool := list[0], list[1], list[2]
	assert.Equal(t, "broken", broken.Name)
	assert.Equal(t, "Broken skill", broken.Description, "SKILL.md still loads beside the bad manifest")
	assert.Nil(t, broken.Runtime)
	assert.Nil(t, broken.SettingsSchema)
	assert.Equal(t, "invalid aviary-skill.json: unexpected end of JSON input", broken.Error)
	assert.Equal(t, filepath.Join(brokenDir, "SKILL.md"), broken.Path)

	assert.Equal(t, "fine", fine.Name)
	assert.Empty(t, fine.Error)
	require.NotNil(t, fine.Runtime)
	assert.Equal(t, "fine", fine.Runtime.Binary)

	assert.Equal(t, "tool", tool.Name)
	assert.Empty(t, tool.Error)
	assert.True(t, tool.Enabled)
	require.NotNil(t, tool.Runtime)
}

func TestLoadEmbeddedReadsManifestAndFrontmatter(t *testing.T) {
	useBuiltinFS(t, fstest.MapFS{
		"tool/SKILL.md":          {Data: []byte("---\nname: renamed\ndescription: \" Tool skill \"\n---\n\nUse the tool.\n")},
		"tool/aviary-skill.json": {Data: []byte(`{"runtime":{"type":"cli","binary":"tool"},"settings":{"type":"object"}}`)},
		"plain/SKILL.md":         {Data: []byte("Plain body\n")},
	})

	list, err := loadEmbedded()
	require.NoError(t, err)
	require.Len(t, list, 2)

	assert.Equal(t, "plain", list[0].Name)
	assert.Equal(t, "Plain body", list[0].Content)
	assert.Equal(t, "plain/SKILL.md", list[0].Path)
	assert.Nil(t, list[0].Runtime)

	assert.Equal(t, "renamed", list[1].Name)
	assert.Equal(t, "Tool skill", list[1].Description)
	assert.Equal(t, "Use the tool.", list[1].Content)
	assert.Equal(t, "builtin", list[1].Source)
	assert.True(t, list[1].Installed)
	require.NotNil(t, list[1].Runtime)
	assert.Equal(t, "tool", list[1].Runtime.Binary)
	assert.Equal(t, map[string]any{"type": "object"}, list[1].SettingsSchema)
}

func TestLoadEmbeddedErrors(t *testing.T) {
	tests := []struct {
		name string
		fsys fs.FS
	}{
		{"glob fails", globErrFS{fstest.MapFS{}}},
		{"skill unreadable", openErrFS{
			files: fstest.MapFS{"a/SKILL.md": {Data: []byte("body")}},
			deny:  "a/SKILL.md",
		}},
		{"invalid manifest", fstest.MapFS{
			"a/SKILL.md":          {Data: []byte("body")},
			"a/aviary-skill.json": {Data: []byte("{")},
		}},
		{"invalid frontmatter", fstest.MapFS{
			"a/SKILL.md": {Data: []byte("---\nname: [\n---\nbody\n")},
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useBuiltinFS(t, tt.fsys)
			list, err := loadEmbedded()
			assert.Error(t, err)
			assert.Nil(t, list)
		})
	}
}

func TestLoadDiskMissingOrFileRootReturnsNothing(t *testing.T) {
	dir := t.TempDir()

	list, err := loadDisk(filepath.Join(dir, "missing"))
	assert.NoError(t, err)
	assert.Nil(t, list)

	file := writeSkillFile(t, dir, "not-a-dir", "x")
	list, err = loadDisk(file)
	assert.NoError(t, err)
	assert.Nil(t, list)
}

func TestLoadDiskSkipsNonSkillFilesAndKeepsInvalidOnes(t *testing.T) {
	root := t.TempDir()
	writeSkillFile(t, filepath.Join(root, "good"), "skill.md", "---\ndescription: Good\n---\nGood body\n")
	writeSkillFile(t, filepath.Join(root, "good"), "README.md", "not a skill")
	writeSkillFile(t, filepath.Join(root, "badyaml"), "SKILL.md", "---\nname: [\n---\nbody\n")
	// A directory named SKILL.md is not a skill file.
	require.NoError(t, os.MkdirAll(filepath.Join(root, "dir", "SKILL.md"), 0o700))
	// A dangling symlink named SKILL.md cannot be read and is skipped.
	linkDir := filepath.Join(root, "dangling")
	require.NoError(t, os.MkdirAll(linkDir, 0o700))
	if err := os.Symlink(filepath.Join(root, "nowhere"), filepath.Join(linkDir, "SKILL.md")); err != nil {
		t.Logf("symlinks unavailable, skipping the unreadable-file case: %v", err)
	}

	list, err := loadDisk(root)
	require.NoError(t, err)
	require.Len(t, list, 2)
	// A skill whose frontmatter does not parse is kept, with its error.
	assert.Equal(t, "badyaml", list[0].Name)
	assert.Contains(t, list[0].Error, "invalid frontmatter")
	assert.Empty(t, list[0].Content)
	assert.Equal(t, "good", list[1].Name)
	assert.Equal(t, "Good", list[1].Description)
	assert.Equal(t, "Good body", list[1].Content)
	assert.Equal(t, "disk", list[1].Source)
	assert.Empty(t, list[1].Error)
	assert.Equal(t, filepath.Join(root, "good", "skill.md"), list[1].Path)
}

func TestLoadDiskReadsManifest(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "tool")
	writeSkillFile(t, dir, "SKILL.md", "body")
	writeSkillFile(t, dir, "aviary-skill.json", `{"runtime":{"binary":"tool","args":["--json"]}}`)

	list, err := loadDisk(root)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.NotNil(t, list[0].Runtime)
	assert.Equal(t, []string{"--json"}, list[0].Runtime.Args)
}

func TestParseSkill(t *testing.T) {
	mf := manifest{Settings: map[string]any{"k": "v"}}

	t.Run("no frontmatter", func(t *testing.T) {
		sk, err := parseSkill("default", "  just content\n", mf)
		require.NoError(t, err)
		assert.Equal(t, "default", sk.Name)
		assert.Equal(t, "just content", sk.Content)
		assert.Empty(t, sk.Description)
		assert.Equal(t, mf.Settings, sk.SettingsSchema)
	})

	t.Run("unterminated frontmatter", func(t *testing.T) {
		raw := "---\nname: other\nbody without closing fence\n"
		sk, err := parseSkill("default", raw, mf)
		require.NoError(t, err)
		assert.Equal(t, "default", sk.Name)
		assert.Equal(t, "---\nname: other\nbody without closing fence", sk.Content)
	})

	t.Run("blank name keeps default", func(t *testing.T) {
		sk, err := parseSkill("default", "---\nname: \"  \"\ndescription: d\n---\nbody\n", mf)
		require.NoError(t, err)
		assert.Equal(t, "default", sk.Name)
		assert.Equal(t, "d", sk.Description)
		assert.Equal(t, "body", sk.Content)
	})

	t.Run("invalid yaml", func(t *testing.T) {
		sk, err := parseSkill("default", "---\nname: [\n---\nbody\n", mf)
		assert.Error(t, err)
		assert.Equal(t, Definition{}, sk)
	})
}
