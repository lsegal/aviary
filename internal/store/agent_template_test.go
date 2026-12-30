package store

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/testenv"
)

func setupAgentTemplateDataDir(t *testing.T) {
	t.Helper()
	SetDataDir(filepath.Join(t.TempDir(), "aviary"))
	t.Cleanup(func() { SetDataDir("") })
}

func agentsConfig(names ...string) *config.Config {
	cfg := &config.Config{}
	for _, name := range names {
		cfg.Agents = append(cfg.Agents, config.AgentConfig{Name: name, Model: config.Models("m-" + name)})
	}
	return cfg
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
}

func TestEnsureNewAgentTemplates(t *testing.T) {
	t.Run("nil_next_is_noop", func(t *testing.T) {
		setupAgentTemplateDataDir(t)
		assert.NoError(t, EnsureNewAgentTemplates(agentsConfig("a"), nil))
		assert.NoDirExists(t, filepath.Join(DataDir(), DirAgents))
	})

	t.Run("nil_prev_scaffolds_every_agent", func(t *testing.T) {
		setupAgentTemplateDataDir(t)
		assert.NoError(t, EnsureNewAgentTemplates(nil, agentsConfig("a", "b")))
		assert.FileExists(t, filepath.Join(AgentDir("a"), "RULES.md"))
		assert.FileExists(t, filepath.Join(AgentDir("b"), "RULES.md"))
	})

	t.Run("only_new_agents_are_scaffolded", func(t *testing.T) {
		setupAgentTemplateDataDir(t)
		assert.NoError(t, EnsureNewAgentTemplates(agentsConfig("existing"), agentsConfig("existing", "fresh")))
		assert.NoDirExists(t, AgentDir("existing"))
		assert.FileExists(t, filepath.Join(AgentDir("fresh"), "AGENTS.md"))
		assert.DirExists(t, filepath.Join(AgentDir("fresh"), "sessions"))
	})

	t.Run("sync_error_names_agent", func(t *testing.T) {
		setupAgentTemplateDataDir(t)
		// A regular file where the agent directory should be makes MkdirAll fail.
		writeTestFile(t, AgentDir("blocked"), "not a dir")
		err := EnsureNewAgentTemplates(nil, agentsConfig("blocked"))
		assert.ErrorContains(t, err, `syncing template for agent "blocked"`)
	})
}

func TestIsTemplateOnlyDir(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string // relative path -> content; trailing "/" makes a dir
		want  bool
	}{
		{name: "empty_dir", files: nil, want: false},
		{name: "only_scaffold_files", files: map[string]string{"AGENTS.md": "a", "MEMORY.md": "m", "RULES.md": "r"}, want: true},
		{name: "scaffold_dirs_with_gitkeep", files: map[string]string{"jobs/.gitkeep": "", "sessions/.gitkeep": "", "memory/": "", "task_compiles/": ""}, want: true},
		{name: "only_empty_scaffold_dirs", files: map[string]string{"jobs/": "", "sessions/": ""}, want: false},
		{name: "unknown_file", files: map[string]string{"RULES.md": "r", "notes.txt": "x"}, want: false},
		{name: "unknown_dir", files: map[string]string{"RULES.md": "r", "custom/": ""}, want: false},
		{name: "nested_dir_in_scaffold_dir", files: map[string]string{"RULES.md": "r", "sessions/nested/": ""}, want: false},
		{name: "extra_file_in_scaffold_dir", files: map[string]string{"RULES.md": "r", "sessions/abc.jsonl": "{}"}, want: false},
		{name: "all_scaffold_files", files: map[string]string{"TOOLS.md": "t", "notes/.gitkeep": "", "tasks/_ADD_TASKS_HERE": "", "task_compiles/.gitkeep": ""}, want: true},
		{name: "extra_file_in_notes", files: map[string]string{"TOOLS.md": "t", "notes/todo.md": "x"}, want: false},
		{name: "task_file_in_tasks", files: map[string]string{"TOOLS.md": "t", "tasks/daily.md": "x"}, want: false},
		{name: "compiled_task_in_task_compiles", files: map[string]string{"TOOLS.md": "t", "task_compiles/abc.json": "{}"}, want: false},
		{name: "scaffold_file_as_dir", files: map[string]string{"TOOLS.md/": ""}, want: false},
		{name: "scaffold_dir_as_file", files: map[string]string{"RULES.md": "r", "notes": "x"}, want: false},
		{name: "gitkeep_at_root", files: map[string]string{".gitkeep": ""}, want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for rel, content := range tc.files {
				path := filepath.Join(dir, filepath.FromSlash(rel))
				if rel[len(rel)-1] == '/' {
					require.NoError(t, os.MkdirAll(path, 0o700))
					continue
				}
				writeTestFile(t, path, content)
			}
			got, err := isTemplateOnlyDir(dir)
			assert.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}

	t.Run("missing_dir_errors", func(t *testing.T) {
		got, err := isTemplateOnlyDir(filepath.Join(t.TempDir(), "missing"))
		assert.Error(t, err)
		assert.True(t, os.IsNotExist(err))
		assert.False(t, got)
	})

	t.Run("unreadable_scaffold_dir_errors", func(t *testing.T) {
		testenv.SkipUnlessPermissionsEnforced(t)
		dir := t.TempDir()
		sub := filepath.Join(dir, "sessions")
		require.NoError(t, os.MkdirAll(sub, 0o700))
		testenv.Chmod(t, 0o000, sub)

		got, err := isTemplateOnlyDir(dir)
		assert.Error(t, err)
		assert.False(t, got)
	})
}

func TestRenameMatchingAgentDirs_NilConfigsAreNoop(t *testing.T) {
	setupAgentTemplateDataDir(t)
	oldDir := AgentDir("old")
	require.NoError(t, os.MkdirAll(oldDir, 0o700))

	assert.NoError(t, RenameMatchingAgentDirs(nil, agentsConfig("new"), nil))
	assert.NoError(t, RenameMatchingAgentDirs(agentsConfig("old"), nil, nil))
	assert.DirExists(t, oldDir)
}

func TestRenameMatchingAgentDirs_AmbiguousMatchIsIgnored(t *testing.T) {
	setupAgentTemplateDataDir(t)
	oldDir := AgentDir("old")
	writeTestFile(t, filepath.Join(oldDir, "MEMORY.md"), "keep")

	same := config.AgentConfig{Model: config.Models("m")}
	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: same.Model}}}
	next := &config.Config{Agents: []config.AgentConfig{
		{Name: "new-a", Model: same.Model},
		{Name: "new-b", Model: same.Model},
	}}

	assert.NoError(t, RenameMatchingAgentDirs(prev, next, nil))
	assert.DirExists(t, oldDir)
	assert.NoDirExists(t, AgentDir("new-a"))
	assert.NoDirExists(t, AgentDir("new-b"))
}

func TestRenameMatchingAgentDirs_DifferentConfigIsNotRenamed(t *testing.T) {
	setupAgentTemplateDataDir(t)
	oldDir := AgentDir("old")
	require.NoError(t, os.MkdirAll(oldDir, 0o700))

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: config.Models("m1")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "new", Model: config.Models("m2")}}}

	assert.NoError(t, RenameMatchingAgentDirs(prev, next, nil))
	assert.DirExists(t, oldDir)
	assert.NoDirExists(t, AgentDir("new"))
}

func TestRenameMatchingAgentDirs_PairsEachAddedAgentOnce(t *testing.T) {
	setupAgentTemplateDataDir(t)
	writeTestFile(t, filepath.Join(AgentDir("old-a"), "MEMORY.md"), "a")
	writeTestFile(t, filepath.Join(AgentDir("old-b"), "MEMORY.md"), "b")

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old-a", Model: config.Models("m")}, {Name: "old-b", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "new-a", Model: config.Models("m")}}}

	// old-a claims new-a; old-b then finds the only candidate already used.
	assert.NoError(t, RenameMatchingAgentDirs(prev, next, nil))
	content, err := os.ReadFile(filepath.Join(AgentDir("new-a"), "MEMORY.md"))
	require.NoError(t, err)
	assert.Equal(t, "a", string(content))
	assert.NoDirExists(t, AgentDir("old-a"))
	assert.DirExists(t, AgentDir("old-b"))
}

func TestRenameMatchingAgentDirs_EmptySlicesMatchNil(t *testing.T) {
	setupAgentTemplateDataDir(t)
	require.NoError(t, os.MkdirAll(AgentDir("old"), 0o700))

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: config.Models("m"), Fallbacks: []string{}, Channels: []config.ChannelConfig{}, Tasks: []config.TaskConfig{}}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "new", Model: config.Models("m")}}}

	assert.NoError(t, RenameMatchingAgentDirs(prev, next, nil))
	assert.NoDirExists(t, AgentDir("old"))
	assert.DirExists(t, AgentDir("new"))
}

func TestRenameMatchingAgentDirs_SameSanitizedDirIsNoop(t *testing.T) {
	setupAgentTemplateDataDir(t)
	// "a:b" and "a/b" both sanitize to the "a_b" directory.
	dir := AgentDir("a:b")
	require.Equal(t, dir, AgentDir("a/b"))
	writeTestFile(t, filepath.Join(dir, "MEMORY.md"), "keep")

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "a:b", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "a/b", Model: config.Models("m")}}}

	assert.NoError(t, RenameMatchingAgentDirs(prev, next, nil))
	content, err := os.ReadFile(filepath.Join(dir, "MEMORY.md"))
	require.NoError(t, err)
	assert.Equal(t, "keep", string(content))
}

func TestRenameMatchingAgentDirs_MissingOldDirIsSkipped(t *testing.T) {
	setupAgentTemplateDataDir(t)
	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "new", Model: config.Models("m")}}}

	assert.NoError(t, RenameMatchingAgentDirs(prev, next, nil))
	assert.NoDirExists(t, AgentDir("new"))
}

func TestRenameMatchingAgentDirs_ReplacesTemplateOnlyTarget(t *testing.T) {
	setupAgentTemplateDataDir(t)
	oldDir := AgentDir("old")
	newDir := AgentDir("new")
	writeTestFile(t, filepath.Join(oldDir, "MEMORY.md"), "real memory")
	writeTestFile(t, filepath.Join(newDir, "RULES.md"), "scaffold")
	writeTestFile(t, filepath.Join(newDir, "sessions", ".gitkeep"), "")

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "new", Model: config.Models("m")}}}

	assert.NoError(t, RenameMatchingAgentDirs(prev, next, nil))
	assert.NoDirExists(t, oldDir)
	content, err := os.ReadFile(filepath.Join(newDir, "MEMORY.md"))
	require.NoError(t, err)
	assert.Equal(t, "real memory", string(content))
	assert.NoFileExists(t, filepath.Join(newDir, "RULES.md"))
}

func TestIsTemplateOnlyDir_SyncedScaffold(t *testing.T) {
	setupAgentTemplateDataDir(t)
	require.NoError(t, SyncAgentTemplate("fresh"))

	got, err := isTemplateOnlyDir(AgentDir("fresh"))
	require.NoError(t, err)
	assert.True(t, got)

	writeTestFile(t, filepath.Join(AgentDir("fresh"), "sessions", "s.jsonl"), "{}")
	got, err = isTemplateOnlyDir(AgentDir("fresh"))
	require.NoError(t, err)
	assert.False(t, got)
}

func TestRenameMatchingAgentDirs_ReplacesSyncedScaffoldTarget(t *testing.T) {
	setupAgentTemplateDataDir(t)
	oldDir := AgentDir("old")
	newDir := AgentDir("new")
	require.NoError(t, SyncAgentTemplate("old"))
	writeTestFile(t, filepath.Join(oldDir, "MEMORY.md"), "real memory")
	writeTestFile(t, filepath.Join(oldDir, "sessions", "s.jsonl"), "{}")
	require.NoError(t, SyncAgentTemplate("new"))

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "new", Model: config.Models("m")}}}

	assert.NoError(t, RenameMatchingAgentDirs(prev, next, nil))
	assert.NoDirExists(t, oldDir)
	content, err := os.ReadFile(filepath.Join(newDir, "MEMORY.md"))
	require.NoError(t, err)
	assert.Equal(t, "real memory", string(content))
	assert.FileExists(t, filepath.Join(newDir, "sessions", "s.jsonl"))
}

func TestRenameMatchingAgentDirs_KeepsTargetWithUserData(t *testing.T) {
	setupAgentTemplateDataDir(t)
	oldDir := AgentDir("old")
	newDir := AgentDir("new")
	writeTestFile(t, filepath.Join(oldDir, "MEMORY.md"), "old memory")
	writeTestFile(t, filepath.Join(newDir, "RULES.md"), "scaffold")
	writeTestFile(t, filepath.Join(newDir, "sessions", "s.jsonl"), "{}")

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "new", Model: config.Models("m")}}}

	assert.NoError(t, RenameMatchingAgentDirs(prev, next, nil))
	assert.DirExists(t, oldDir)
	assert.FileExists(t, filepath.Join(newDir, "sessions", "s.jsonl"))
}

func TestRenameMatchingAgentDirs_StatOldDirError(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports a file-as-directory path as not existing")
	}
	setupAgentTemplateDataDir(t)
	// A regular file in place of the agents directory makes Stat fail with ENOTDIR.
	writeTestFile(t, filepath.Join(DataDir(), DirAgents), "not a dir")

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "new", Model: config.Models("m")}}}

	err := RenameMatchingAgentDirs(prev, next, nil)
	assert.ErrorContains(t, err, `stat old agent dir for "old"`)
}

func TestRenameMatchingAgentDirs_UnreadableTargetErrors(t *testing.T) {
	testenv.SkipUnlessPermissionsEnforced(t)
	setupAgentTemplateDataDir(t)
	require.NoError(t, os.MkdirAll(AgentDir("old"), 0o700))
	newDir := AgentDir("new")
	require.NoError(t, os.MkdirAll(newDir, 0o700))
	testenv.Chmod(t, 0o000, newDir)

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "new", Model: config.Models("m")}}}

	err := RenameMatchingAgentDirs(prev, next, nil)
	assert.ErrorContains(t, err, `stat new agent dir for "new"`)
	assert.DirExists(t, AgentDir("old"))
}

// failingTemplateFS serves a small agent scaffold whose reads can be made to
// fail: stat of the root fails when failRoot is set, and ReadFile of failFile
// fails.
type failingTemplateFS struct {
	fstest.MapFS
	failRoot bool
	failFile string
}

var errTemplateRead = errors.New("template read failed")

func (f failingTemplateFS) Open(name string) (fs.File, error) {
	if f.failRoot && name == "." {
		return nil, errTemplateRead
	}
	return f.MapFS.Open(name)
}

func (f failingTemplateFS) Stat(name string) (fs.FileInfo, error) {
	if f.failRoot && name == "." {
		return nil, errTemplateRead
	}
	return f.MapFS.Stat(name)
}

func (f failingTemplateFS) ReadFile(name string) ([]byte, error) {
	if name == f.failFile {
		return nil, errTemplateRead
	}
	return f.MapFS.ReadFile(name)
}

func useAgentTemplateFS(t *testing.T, fsys fs.FS) {
	t.Helper()
	orig := agentTemplateFS
	agentTemplateFS = func() fs.FS { return fsys }
	t.Cleanup(func() { agentTemplateFS = orig })
}

func TestSyncAgentTemplate_TemplateWalkErrorIsReturned(t *testing.T) {
	setupAgentTemplateDataDir(t)
	useAgentTemplateFS(t, failingTemplateFS{MapFS: fstest.MapFS{}, failRoot: true})

	err := SyncAgentTemplate("bot")
	require.ErrorIs(t, err, errTemplateRead)
	assert.NoDirExists(t, AgentDir("bot"))
}

func TestSyncAgentTemplate_TemplateReadErrorIsReturned(t *testing.T) {
	setupAgentTemplateDataDir(t)
	useAgentTemplateFS(t, failingTemplateFS{
		MapFS:    fstest.MapFS{"RULES.md": {Data: []byte("rules\n")}},
		failFile: "RULES.md",
	})

	err := SyncAgentTemplate("bot")
	require.ErrorIs(t, err, errTemplateRead)
	assert.DirExists(t, AgentDir("bot"))
	assert.NoFileExists(t, filepath.Join(AgentDir("bot"), "RULES.md"))
}

func TestSyncAgentTemplate_UnreadableTargetIsReturned(t *testing.T) {
	setupAgentTemplateDataDir(t)
	// A directory where a template file belongs cannot be read as a file.
	require.NoError(t, os.MkdirAll(filepath.Join(AgentDir("bot"), "RULES.md"), 0o700))

	err := SyncAgentTemplate("bot")
	require.Error(t, err)
	assert.False(t, os.IsNotExist(err))
	assert.DirExists(t, filepath.Join(AgentDir("bot"), "RULES.md"))
}

func TestSyncAgentTemplate_KeepsExistingNonMarkdownFile(t *testing.T) {
	setupAgentTemplateDataDir(t)
	target := filepath.Join(AgentDir("bot"), "tasks", "_ADD_TASKS_HERE")
	writeTestFile(t, target, "user content\n")

	require.NoError(t, SyncAgentTemplate("bot"))
	data, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, "user content\n", string(data))
}

func TestMergeTemplateFile_NonMarkdownIsUnchanged(t *testing.T) {
	merged, changed := mergeTemplateFile("tasks/_ADD_TASKS_HERE", []byte("src"), []byte("dest"))
	assert.False(t, changed)
	assert.Equal(t, "dest", string(merged))
}

func TestSyncedMarkdownSection_CRLFHeading(t *testing.T) {
	content := "# Title\r\n\r\n" + syncedByAviaryHeading + "\r\nsynced line\r\n## Next\r\nuser\r\n"
	start, end, section, ok := syncedMarkdownSection(content)
	require.True(t, ok)
	assert.Equal(t, strings.Index(content, syncedByAviaryHeading), start)
	assert.Equal(t, strings.Index(content, "## Next"), end)
	assert.Equal(t, syncedByAviaryHeading+"\r\nsynced line\r\n", section)
}

func TestSyncedMarkdownSection_HeadingAtEndOfContent(t *testing.T) {
	content := "intro\n" + syncedByAviaryHeading
	start, end, section, ok := syncedMarkdownSection(content)
	require.True(t, ok)
	assert.Equal(t, len("intro\n"), start)
	assert.Equal(t, len(content), end)
	assert.Equal(t, syncedByAviaryHeading, section)
}

func TestAgentTemplatePaths_TemplateWalkErrorIsReturned(t *testing.T) {
	useAgentTemplateFS(t, failingTemplateFS{MapFS: fstest.MapFS{}, failRoot: true})

	paths, err := agentTemplatePaths()
	require.ErrorIs(t, err, errTemplateRead)
	assert.Nil(t, paths)
}

func TestIsTemplateOnlyDir_TemplateWalkErrorIsReturned(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "RULES.md"), "rules")
	useAgentTemplateFS(t, failingTemplateFS{MapFS: fstest.MapFS{}, failRoot: true})

	ok, err := isTemplateOnlyDir(dir)
	require.ErrorIs(t, err, errTemplateRead)
	assert.False(t, ok)
}

func TestRenameMatchingAgentDirs_TargetStatErrorIsReturned(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports over-long path components differently")
	}
	setupAgentTemplateDataDir(t)
	require.NoError(t, os.MkdirAll(AgentDir("old"), 0o700))
	// A name longer than any filesystem's component limit makes Stat fail
	// with ENAMETOOLONG rather than "not exist".
	longName := strings.Repeat("n", 300)

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: longName, Model: config.Models("m")}}}

	err := RenameMatchingAgentDirs(prev, next, nil)
	assert.ErrorContains(t, err, `stat new agent dir for "`+longName+`"`)
	assert.DirExists(t, AgentDir("old"))
}

func TestRenameMatchingAgentDirs_RemoveTemplateTargetErrorIsReturned(t *testing.T) {
	setupAgentTemplateDataDir(t)
	writeTestFile(t, filepath.Join(AgentDir("old"), "sessions", "s.jsonl"), "{}")
	require.NoError(t, SyncAgentTemplate("new"))
	// RemoveAll empties the scaffold's subdirectories but cannot unlink the
	// new agent directory itself from a read-only parent.
	// An unwritable agents directory blocks removing or renaming entries.
	testenv.Chmod(t, 0o500, filepath.Join(DataDir(), DirAgents))

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "new", Model: config.Models("m")}}}

	err := RenameMatchingAgentDirs(prev, next, nil)
	assert.ErrorContains(t, err, "remove template dir")
	assert.FileExists(t, filepath.Join(AgentDir("old"), "sessions", "s.jsonl"))
}

func TestRenameMatchingAgentDirs_RenameErrorIsReturned(t *testing.T) {
	setupAgentTemplateDataDir(t)
	writeTestFile(t, filepath.Join(AgentDir("old"), "sessions", "s.jsonl"), "{}")
	// An unwritable agents directory blocks removing or renaming entries.
	testenv.Chmod(t, 0o500, filepath.Join(DataDir(), DirAgents))

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "new", Model: config.Models("m")}}}

	err := RenameMatchingAgentDirs(prev, next, nil)
	assert.ErrorContains(t, err, `rename agent dir "old" -> "new"`)
	assert.FileExists(t, filepath.Join(AgentDir("old"), "sessions", "s.jsonl"))
	assert.NoDirExists(t, AgentDir("new"))
}

func TestRenameMatchingAgentDirs_ExplicitRenameMovesChangedAgent(t *testing.T) {
	setupAgentTemplateDataDir(t)
	writeTestFile(t, filepath.Join(AgentDir("bot"), "MEMORY.md"), "secret")

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "bot", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "bot2", Model: config.Models("m"), WorkingDir: "/tmp"}}}

	assert.NoError(t, RenameMatchingAgentDirs(prev, next, []AgentRename{{From: " bot ", To: "bot2"}}))
	content, err := os.ReadFile(filepath.Join(AgentDir("bot2"), "MEMORY.md"))
	require.NoError(t, err)
	assert.Equal(t, "secret", string(content))
	assert.NoDirExists(t, AgentDir("bot"))
}

func TestRenameMatchingAgentDirs_ExplicitRenamesResolveIdenticalConfigs(t *testing.T) {
	setupAgentTemplateDataDir(t)
	writeTestFile(t, filepath.Join(AgentDir("a"), "MEMORY.md"), "a")
	writeTestFile(t, filepath.Join(AgentDir("b"), "MEMORY.md"), "b")

	prev := &config.Config{Agents: []config.AgentConfig{{Name: "a", Model: config.Models("m")}, {Name: "b", Model: config.Models("m")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "a2", Model: config.Models("m")}, {Name: "b2", Model: config.Models("m")}}}

	renames := []AgentRename{{From: "a", To: "a2"}, {From: "b", To: "b2"}}
	assert.NoError(t, RenameMatchingAgentDirs(prev, next, renames))
	for name, want := range map[string]string{"a2": "a", "b2": "b"} {
		content, err := os.ReadFile(filepath.Join(AgentDir(name), "MEMORY.md"))
		require.NoError(t, err)
		assert.Equal(t, want, string(content))
	}
}

func TestRenameMatchingAgentDirs_ExplicitRenameKeepsHeuristicForOthers(t *testing.T) {
	setupAgentTemplateDataDir(t)
	writeTestFile(t, filepath.Join(AgentDir("a"), "MEMORY.md"), "a")
	writeTestFile(t, filepath.Join(AgentDir("b"), "MEMORY.md"), "b")

	// a is renamed explicitly with a model change; b is renamed by name only,
	// and its config matches a2's, which must not be paired with it.
	prev := &config.Config{Agents: []config.AgentConfig{{Name: "a", Model: config.Models("m1")}, {Name: "b", Model: config.Models("m2")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "a2", Model: config.Models("m2")}, {Name: "b2", Model: config.Models("m2")}}}

	assert.NoError(t, RenameMatchingAgentDirs(prev, next, []AgentRename{{From: "a", To: "a2"}}))
	for name, want := range map[string]string{"a2": "a", "b2": "b"} {
		content, err := os.ReadFile(filepath.Join(AgentDir(name), "MEMORY.md"))
		require.NoError(t, err)
		assert.Equal(t, want, string(content))
	}
}

func TestRenameMatchingAgentDirs_ExplicitRenameKeepsTargetWithUserData(t *testing.T) {
	setupAgentTemplateDataDir(t)
	require.NoError(t, os.MkdirAll(AgentDir("old"), 0o700))
	prev := &config.Config{Agents: []config.AgentConfig{{Name: "old", Model: config.Models("m1")}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "new", Model: config.Models("m2")}}}
	writeTestFile(t, filepath.Join(AgentDir("new"), "notes.md"), "user data")

	assert.NoError(t, RenameMatchingAgentDirs(prev, next, []AgentRename{{From: "old", To: "new"}}))
	assert.DirExists(t, AgentDir("old"), "a target holding user data is never overwritten")
}

func TestExplicitAgentRenames(t *testing.T) {
	prev := &config.Config{Agents: []config.AgentConfig{{Name: "a"}, {Name: "b"}, {Name: "keep"}}}
	next := &config.Config{Agents: []config.AgentConfig{{Name: "a2"}, {Name: "b2"}, {Name: "keep"}}}

	got := ExplicitAgentRenames(prev, next, []AgentRename{
		{From: "a", To: "a2"},
		{From: "a", To: "b2"},    // a already renamed
		{From: "b", To: "a2"},    // a2 already taken
		{From: "keep", To: "b2"}, // keep stays in next
		{From: "b", To: "keep"},  // keep was already in prev
		{From: "gone", To: "b2"}, // gone was never in prev
		{From: "b", To: "b2"},
	})
	assert.Equal(t, []AgentRename{{From: "a", To: "a2"}, {From: "b", To: "b2"}}, got)
	assert.Nil(t, ExplicitAgentRenames(nil, next, nil))
	assert.Nil(t, ExplicitAgentRenames(prev, nil, nil))
}
