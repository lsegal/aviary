package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/lsegal/aviary/internal/testenv"
)

func writeSaveKeyFile(t *testing.T, contents string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))
	return path
}

func TestSaveKeyKeepsCommentsAndOrder(t *testing.T) {
	path := writeSaveKeyFile(t, "# top\nbrowser:\n  binary: /opt/chromium # pinned\nserver:\n  port: 16999\n")
	cfg, err := Load(path)
	require.NoError(t, err)
	cfg.Server.Port = 17001

	require.NoError(t, SaveKey(path, cfg, []string{"server", "port"}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "# top\nbrowser:\n  binary: /opt/chromium # pinned\nserver:\n  port: 17001\n", string(data))
	backup, err := os.ReadFile(filepath.Join(filepath.Dir(path), "backups", "aviary.yml.bak.1"))
	require.NoError(t, err)
	assert.Contains(t, string(backup), "port: 16999")
}

func TestSaveKeyFillsEmptyParentMapping(t *testing.T) {
	path := writeSaveKeyFile(t, "server: # settings\n")
	cfg, err := Load(path)
	require.NoError(t, err)
	cfg.Server.Port = 9000

	require.NoError(t, SaveKey(path, cfg, []string{"server", "port"}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "# settings")
	got, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 9000, got.Server.Port)
}

func TestSaveKeyRemovesOmittedValue(t *testing.T) {
	path := writeSaveKeyFile(t, "# keep\nbrowser:\n  cdp_port: 9333\n")
	cfg, err := Load(path)
	require.NoError(t, err)
	cfg.Browser.CDPPort = 0

	require.NoError(t, SaveKey(path, cfg, []string{"browser", "cdp_port"}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "# keep")
	assert.NotContains(t, string(data), "cdp_port")
}

func TestSaveKeyFallsBackToSaveForMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := &Config{}
	cfg.Server.Port = 9001

	require.NoError(t, SaveKey(path, cfg, []string{"server", "port"}))

	got, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 9001, got.Server.Port)
}

func TestSaveKeyFallsBackWhenParentIsNotMapping(t *testing.T) {
	path := writeSaveKeyFile(t, "server: 5\n")
	cfg := &Config{}
	cfg.Server.Port = 9002

	require.NoError(t, SaveKey(path, cfg, []string{"server", "port"}))

	got, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 9002, got.Server.Port)
}

func TestSaveKeyDefaultPathWhenEmpty(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	path := filepath.Join(xdg, "aviary", "aviary.yaml")
	require.Equal(t, path, DefaultPath())
	cfg := &Config{}
	cfg.Server.Port = 9003

	require.NoError(t, SaveKey("", cfg, []string{"server", "port"}))

	got, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 9003, got.Server.Port)
}

func TestSaveKeyWithoutPartsRewritesWholeFile(t *testing.T) {
	path := writeSaveKeyFile(t, "# dropped by a full save\nserver:\n  port: 16999\n")
	cfg, err := Load(path)
	require.NoError(t, err)
	cfg.Server.Port = 9004

	require.NoError(t, SaveKey(path, cfg, nil))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "# dropped by a full save")
	got, err := Load(path)
	require.NoError(t, err)
	assert.Equal(t, 9004, got.Server.Port)
}

func TestSaveKeyReportsUnreadableConfig(t *testing.T) {
	// A directory at the config path cannot be read as a file, and the error
	// is not "not exist", so SaveKey must report it rather than overwrite.
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	require.NoError(t, os.Mkdir(path, 0o750))

	err := SaveKey(path, &Config{}, []string{"server", "port"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading config")
	info, statErr := os.Stat(path)
	require.NoError(t, statErr)
	assert.True(t, info.IsDir())
}

func TestSaveKeyReportsInvalidYAML(t *testing.T) {
	const contents = "server: [unclosed\n"
	path := writeSaveKeyFile(t, contents)

	err := SaveKey(path, &Config{}, []string{"server", "port"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing config")
	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, contents, string(data))
}

func TestSaveKeyFallsBackToSaveForNonMappingDocument(t *testing.T) {
	for name, contents := range map[string]string{
		"empty":          "",
		"comment only":   "# nothing here\n",
		"top-level list": "- a\n- b\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeSaveKeyFile(t, contents)
			cfg := &Config{}
			cfg.Server.Port = 9005

			require.NoError(t, SaveKey(path, cfg, []string{"server", "port"}))

			got, err := Load(path)
			require.NoError(t, err)
			assert.Equal(t, 9005, got.Server.Port)
		})
	}
}

func TestSaveKeyCreatesMissingParentMapping(t *testing.T) {
	path := writeSaveKeyFile(t, "# top\nbrowser:\n  binary: /opt/chromium # pinned\n")
	cfg, err := Load(path)
	require.NoError(t, err)
	cfg.Server.Port = 9006

	require.NoError(t, SaveKey(path, cfg, []string{"server", "port"}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "# top\nbrowser:\n  binary: /opt/chromium # pinned\nserver:\n  port: 9006\n", string(data))
}

func TestSaveKeyAddsLeafToExistingMapping(t *testing.T) {
	path := writeSaveKeyFile(t, "server:\n  port: 16999 # main\n")
	cfg, err := Load(path)
	require.NoError(t, err)
	cfg.Browser.CDPPort = 9444

	require.NoError(t, SaveKey(path, cfg, []string{"browser", "cdp_port"}))
	cfg.Server.Port = 17002
	require.NoError(t, SaveKey(path, cfg, []string{"server", "port"}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "server:\n  port: 17002 # main\nbrowser:\n  cdp_port: 9444\n", string(data))
}

func TestSaveKeyRemovingAbsentValueLeavesFileContent(t *testing.T) {
	path := writeSaveKeyFile(t, "# keep\nserver:\n  port: 16999\n")
	cfg, err := Load(path)
	require.NoError(t, err)
	cfg.Browser.CDPPort = 0

	require.NoError(t, SaveKey(path, cfg, []string{"browser", "cdp_port"}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "# keep\nserver:\n  port: 16999\n", string(data))
	assert.NotContains(t, string(data), "browser")
}

func TestSaveKeyReportsBackupFailure(t *testing.T) {
	const contents = "server:\n  port: 16999\n"
	path := writeSaveKeyFile(t, contents)
	// A regular file where the backups directory belongs makes the backup fail.
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(path), "backups"), nil, 0o600))
	cfg, err := Load(path)
	require.NoError(t, err)
	cfg.Server.Port = 9007

	err = SaveKey(path, cfg, []string{"server", "port"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "backup")
	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, contents, string(data))
}

func TestSaveKeyReportsWriteFailure(t *testing.T) {
	const contents = "server:\n  port: 16999\n"
	path := writeSaveKeyFile(t, contents)
	cfg, err := Load(path)
	require.NoError(t, err)
	cfg.Server.Port = 9008
	testenv.ChmodUnlessRoot(t, 0o400, path)

	err = SaveKey(path, cfg, []string{"server", "port"})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "writing config")
	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, contents, string(data))
}

func TestLookupMappingPath(t *testing.T) {
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte("server:\n  port: 1\nlist:\n  - a\n"), &doc))

	got := lookupMappingPath(&doc, []string{"server", "port"})
	require.NotNil(t, got)
	assert.Equal(t, "1", got.Value)
	assert.Equal(t, yaml.MappingNode, lookupMappingPath(&doc, []string{"server"}).Kind)
	assert.Nil(t, lookupMappingPath(&doc, []string{"server", "missing"}))
	assert.Nil(t, lookupMappingPath(&doc, []string{"list", "item"}), "sequence is not a mapping")
	assert.Nil(t, lookupMappingPath(&doc, []string{"server", "port", "deeper"}), "scalar is not a mapping")
}

func TestSetMappingPathReplacesNonScalarValue(t *testing.T) {
	var doc yaml.Node
	require.NoError(t, yaml.Unmarshal([]byte("tags:\n  - a # first\n"), &doc))
	value := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "b"}

	require.True(t, setMappingPath(doc.Content[0], []string{"tags"}, value))

	got := lookupMappingPath(&doc, []string{"tags"})
	require.Same(t, value, got)
	assert.Empty(t, got.LineComment)
}

func TestRemoveTaskKeepsCommentsAndOtherTasks(t *testing.T) {
	path := writeSaveKeyFile(t, `# top comment: keep me
agents:
  - name: other
    model: test/x
    tasks:
      - name: drop
        prompt: other agent's task
  - name: bot # the bot
    model: test/x
    tasks:
      # first task
      - name: drop
        schedule: "0 9 * * *"
        prompt: say hi
      # second task
      - name: keep
        schedule: '0 10 * * *'
        prompt: say bye
`)

	require.NoError(t, RemoveTask(path, "bot", "drop"))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, `# top comment: keep me
agents:
  - name: other
    model: test/x
    tasks:
      - name: drop
        prompt: other agent's task
  - name: bot # the bot
    model: test/x
    tasks:
      # second task
      - name: keep
        schedule: '0 10 * * *'
        prompt: say bye
`, string(data))
	backup, err := os.ReadFile(filepath.Join(filepath.Dir(path), "backups", "aviary.yml.bak.1"))
	require.NoError(t, err)
	assert.Contains(t, string(backup), "say hi")
}

func TestRemoveTaskDropsEmptyTasksList(t *testing.T) {
	path := writeSaveKeyFile(t, "agents:\n  - name: bot\n    tasks:\n      - name: only\n        prompt: hi\n    model: test/x # model\n")

	require.NoError(t, RemoveTask(path, "bot", "only"))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "agents:\n  - name: bot\n    model: test/x # model\n", string(data))
}

func TestRemoveTaskErrorsLeaveFileUntouched(t *testing.T) {
	const contents = "agents:\n  - name: bot\n    tasks:\n      - name: t\n        prompt: hi\n"
	for name, args := range map[string][2]string{
		"missing agent": {"ghost", "t"},
		"missing task":  {"bot", "ghost"},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeSaveKeyFile(t, contents)
			assert.Error(t, RemoveTask(path, args[0], args[1]))
			data, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, contents, string(data))
		})
	}
	t.Run("not a mapping", func(t *testing.T) {
		assert.Error(t, RemoveTask(writeSaveKeyFile(t, "- a\n"), "bot", "t"))
	})
	t.Run("unparseable", func(t *testing.T) {
		assert.Error(t, RemoveTask(writeSaveKeyFile(t, "agents: [\n"), "bot", "t"))
	})
	t.Run("missing file", func(t *testing.T) {
		assert.Error(t, RemoveTask(filepath.Join(t.TempDir(), "aviary.yaml"), "bot", "t"))
	})
}

func TestSetTaskSummaryAddsThenReplacesSummary(t *testing.T) {
	const before = `# top comment: keep me
agents:
  - name: other
    tasks:
      - name: daily
        prompt: other agent's task
  - name: bot # the bot
    tasks:
      # first task
      - name: daily
        prompt: say hi # greeting
`
	const after = `      # second task
      - name: keep
        schedule: '0 10 * * *'
        prompt: say bye
`
	path := writeSaveKeyFile(t, before+after)

	require.NoError(t, SetTaskSummary(path, "bot", "daily", "Says hi", "key1"))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, before+"        summary: Says hi\n        summary_key: key1\n"+after, string(data))
	backup, err := os.ReadFile(filepath.Join(filepath.Dir(path), "backups", "aviary.yml.bak.1"))
	require.NoError(t, err)
	assert.Equal(t, before+after, string(backup))

	require.NoError(t, SetTaskSummary(path, "bot", "daily", "Greets you", "key2"))

	data, err = os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, before+"        summary: Greets you\n        summary_key: key2\n"+after, string(data))
}

func TestSetTaskSummaryDefaultPathWhenEmpty(t *testing.T) {
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	path := filepath.Join(xdg, "aviary", "aviary.yaml")
	require.Equal(t, path, DefaultPath())
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o750))
	const contents = "agents:\n  - name: bot\n    tasks:\n      - name: t\n        prompt: hi\n"
	require.NoError(t, os.WriteFile(path, []byte(contents), 0o600))

	require.NoError(t, SetTaskSummary("", "bot", "t", "Says hi", "key1"))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, contents+"        summary: Says hi\n        summary_key: key1\n", string(data))
}

func TestSetTaskSummarySkipsNonMappingTasks(t *testing.T) {
	path := writeSaveKeyFile(t, "agents:\n  - name: bot\n    tasks:\n      - t\n      - name: t\n        prompt: hi\n")

	require.NoError(t, SetTaskSummary(path, "bot", "t", "Says hi", "key1"))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "agents:\n  - name: bot\n    tasks:\n      - t\n      - name: t\n        prompt: hi\n        summary: Says hi\n        summary_key: key1\n", string(data))
}

func TestSetTaskSummaryUndefinedTaskLeavesFileUntouched(t *testing.T) {
	for name, contents := range map[string]string{
		"other task only":     "agents:\n    - name: bot\n      tasks:\n        - name: other\n",
		"no tasks list":       "agents:\n    - name: bot\n      model: test/x\n",
		"tasks is not a list": "agents:\n    - name: bot\n      tasks: t\n",
	} {
		t.Run(name, func(t *testing.T) {
			path := writeSaveKeyFile(t, contents)

			err := SetTaskSummary(path, "bot", "t", "Says hi", "key1")

			require.ErrorContains(t, err, `does not define task "t" in agent "bot"`)
			data, readErr := os.ReadFile(path)
			require.NoError(t, readErr)
			assert.Equal(t, contents, string(data))
			assert.NoDirExists(t, filepath.Join(filepath.Dir(path), "backups"))
		})
	}
}

func TestSetTaskSummaryReportsBackupFailure(t *testing.T) {
	const contents = "agents:\n  - name: bot\n    tasks:\n      - name: t\n"
	path := writeSaveKeyFile(t, contents)
	// A regular file where the backups directory belongs makes the backup fail.
	require.NoError(t, os.WriteFile(filepath.Join(filepath.Dir(path), "backups"), nil, 0o600))

	err := SetTaskSummary(path, "bot", "t", "Says hi", "key1")

	require.ErrorContains(t, err, "backup")
	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, contents, string(data))
}

func TestSetTaskSummaryReportsWriteFailure(t *testing.T) {
	const contents = "agents:\n  - name: bot\n    tasks:\n      - name: t\n"
	path := writeSaveKeyFile(t, contents)
	testenv.ChmodUnlessRoot(t, 0o400, path)

	err := SetTaskSummary(path, "bot", "t", "Says hi", "key1")

	require.ErrorContains(t, err, "writing config")
	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, contents, string(data))
}

func TestWriteConfigNodeReportsEncodeFailureLeavingFileUntouched(t *testing.T) {
	const original = "server:\n  port: 16999\n"
	path := writeSaveKeyFile(t, original)
	// yaml.v3 refuses to encode invalid UTF-8 under an explicit string tag.
	bad := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "\xff"}
	doc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{bad}}

	err := writeConfigNode(path, doc)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "marshaling config")

	data, readErr := os.ReadFile(path)
	require.NoError(t, readErr)
	assert.Equal(t, original, string(data))
	assert.NoDirExists(t, filepath.Join(filepath.Dir(path), "backups"))
}
