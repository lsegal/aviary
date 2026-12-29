package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/lsegal/aviary/internal/clidefs"
	"github.com/lsegal/aviary/internal/llm"
	"github.com/lsegal/aviary/internal/testcert"
)

func TestDefault(t *testing.T) {
	cfg := Default()
	assert.Equal(t, 16677, cfg.Server.Port)
	assert.Equal(t, // CDPPort and Concurrency are intentionally absent from Default() so unset
		// fields don't appear in aviary.yaml; consuming code applies its own fallbacks.
		0, cfg.Browser.CDPPort)
	assert.Nil(t, cfg.Browser.ReuseTabs)
	assert.Nil(t, cfg.Scheduler.Concurrency)
	assert.True(t, EffectivePrecomputeTasks(cfg.Scheduler))
	assert.True(t, EffectiveBrowserReuseTabs(cfg.Browser))

}

func TestEffectiveServerExternalAccess(t *testing.T) {
	t.Run("defaults to yaml value when env unset", func(t *testing.T) {
		t.Setenv("AVIARY_CONFIG_SERVER_EXTERNAL_ACCESS", "")
		assert.False(t, EffectiveServerExternalAccess(ServerConfig{}))
		assert.True(t, EffectiveServerExternalAccess(ServerConfig{ExternalAccess: true}))
	})

	t.Run("env true overrides yaml false", func(t *testing.T) {
		t.Setenv("AVIARY_CONFIG_SERVER_EXTERNAL_ACCESS", "true")
		assert.True(t, EffectiveServerExternalAccess(ServerConfig{}))
		assert.True(t, EffectiveServerExternalAccess(ServerConfig{ExternalAccess: false}))
	})

	t.Run("env false overrides yaml true", func(t *testing.T) {
		t.Setenv("AVIARY_CONFIG_SERVER_EXTERNAL_ACCESS", "false")
		assert.False(t, EffectiveServerExternalAccess(ServerConfig{ExternalAccess: true}))
	})

	t.Run("invalid env falls back to yaml", func(t *testing.T) {
		t.Setenv("AVIARY_CONFIG_SERVER_EXTERNAL_ACCESS", "definitely-not-a-bool")
		assert.True(t, EffectiveServerExternalAccess(ServerConfig{ExternalAccess: true}))
		assert.False(t, EffectiveServerExternalAccess(ServerConfig{}))
	})
}

func TestEffectiveServerNoTLS(t *testing.T) {
	t.Setenv("AVIARY_CONFIG_SERVER_NO_TLS", "")
	assert.False(t, EffectiveServerNoTLS(ServerConfig{}))
	assert.True(t, EffectiveServerNoTLS(ServerConfig{NoTLS: true}))
	t.Setenv("AVIARY_CONFIG_SERVER_NO_TLS", "true")
	assert.True(t, EffectiveServerNoTLS(ServerConfig{}))
	t.Setenv("AVIARY_CONFIG_SERVER_NO_TLS", "false")
	assert.False(t, EffectiveServerNoTLS(ServerConfig{NoTLS: true}))
}

func TestEffectiveServerTLS(t *testing.T) {
	for _, k := range []string{"AVIARY_CONFIG_SERVER_TLS_CERT", "AVIARY_CONFIG_SERVER_TLS_KEY", "AVIARY_CONFIG_SERVER_TLS_SANS", "AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS"} {
		t.Setenv(k, "")
	}
	yaml := ServerConfig{TLS: &TLSConfig{Cert: "c.pem", Key: "k.pem", SANs: []string{"nas.local"}}}
	assert.Equal(t, TLSConfig{}, EffectiveServerTLS(ServerConfig{}))
	assert.Equal(t, *yaml.TLS, EffectiveServerTLS(yaml))

	t.Setenv("AVIARY_CONFIG_SERVER_TLS_CERT", "/certs/tls.crt")
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_KEY", "/certs/tls.key")
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_SANS", " aviary.lan, 192.168.1.20 ,,")
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_NO_HOST_SANS", "true")
	assert.Equal(t, TLSConfig{
		Cert:       "/certs/tls.crt",
		Key:        "/certs/tls.key",
		SANs:       []string{"aviary.lan", "192.168.1.20"},
		NoHostSANs: true,
	}, EffectiveServerTLS(yaml))
	assert.Equal(t, []string{"nas.local"}, yaml.TLS.SANs)
}

func TestDefaultPath(t *testing.T) {
	t.Run("xdg", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", filepath.Join("C:\\", "tmp", "cfg"))
		got := DefaultPath()
		assert.True(t, strings.HasSuffix(got, filepath.Join("tmp", "cfg", "aviary", "aviary.yaml")))

	})

	t.Run("fallback", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", "")
		got := DefaultPath()
		assert.NotEqual(t, "", got)
		assert.True(t, strings.Contains(got, filepath.Join("aviary", "aviary.yaml")))
		home, err := os.UserHomeDir()
		if err == nil {
			assert.False(t, strings.HasPrefix(got, filepath.Join(home, ".config", "aviary")))
		}

	})
}

func TestBaseDir(t *testing.T) {
	t.Run("env override", func(t *testing.T) {
		t.Setenv("AVIARY_CONFIG_BASE_DIR", "/tmp/aviary-base")
		got := BaseDir()
		assert.Equal(t, "/tmp/aviary-base", got)

	})

	t.Run("default from config path", func(t *testing.T) {
		t.Setenv("AVIARY_CONFIG_BASE_DIR", "")
		t.Setenv("XDG_CONFIG_HOME", "/tmp/xdg-config")
		want := filepath.Join("/tmp/xdg-config", "aviary")
		got := BaseDir()
		assert.Equal(t, want, got)

	})
}

func TestParseMarkdownTask(t *testing.T) {
	t.Run("no frontmatter", func(t *testing.T) {
		data := []byte("check the weather every morning")
		task, err := ParseMarkdownTask("no-fm", data)
		assert.NoError(t, err)
		assert.Equal(t, "no-fm", task.Name)
		assert.Equal(t, "check the weather every morning", task.Prompt)
	})

	t.Run("frontmatter with body prompt", func(t *testing.T) {
		data := []byte("---\nschedule: \"*/5 * * * *\"\ntarget: slack:#alerts\n---\n\nCheck weather.\n")
		task, err := ParseMarkdownTask("weather-check", data)
		assert.NoError(t, err)
		assert.Equal(t, "weather-check", task.Name)
		assert.Equal(t, "*/5 * * * *", task.Schedule)
		assert.Equal(t, "slack:#alerts", task.Target)
		assert.Equal(t, "Check weather.", task.Prompt)
	})

	t.Run("frontmatter name overrides default", func(t *testing.T) {
		data := []byte("---\nname: custom-name\nschedule: \"0 9 * * *\"\n---\n\nDo something.\n")
		task, err := ParseMarkdownTask("file-stem", data)
		assert.NoError(t, err)
		assert.Equal(t, "custom-name", task.Name)
		assert.Equal(t, "0 9 * * *", task.Schedule)
		assert.Equal(t, "Do something.", task.Prompt)
	})

	t.Run("script task with body", func(t *testing.T) {
		data := []byte("---\ntype: script\nschedule: \"0 * * * *\"\n---\n\nprint('hello')\n")
		task, err := ParseMarkdownTask("my-script", data)
		assert.NoError(t, err)
		assert.Equal(t, "script", task.Type)
		assert.Contains(t, task.Prompt, "print('hello')")
	})
}

func TestSaveAndLoadMarkdownTask(t *testing.T) {
	dir := t.TempDir()
	task := TaskConfig{
		Name:     "daily-report",
		Schedule: "0 9 * * *",
		Target:   "slack:#general",
		Prompt:   "Write a daily summary of what happened.",
	}
	path, err := SaveMarkdownTask(dir, task)
	assert.NoError(t, err)
	assert.Equal(t, filepath.Join(dir, "daily-report.md"), path)

	loaded, err := LoadMarkdownTask(path)
	assert.NoError(t, err)
	assert.Equal(t, "daily-report", loaded.Name)
	assert.Equal(t, "0 9 * * *", loaded.Schedule)
	assert.Equal(t, "slack:#general", loaded.Target)
	assert.Equal(t, "Write a daily summary of what happened.", loaded.Prompt)
}

func TestSaveOmitsTasksLoadedFromFiles(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("AVIARY_CONFIG_BASE_DIR", filepath.Join(base, "aviary"))

	cfg := &Config{Agents: []AgentConfig{{
		Name:  "bot",
		Model: Models("test/x"),
		Tasks: []TaskConfig{{Name: "inline", Schedule: "0 9 * * *", Prompt: "Inline."}},
	}}}
	assert.NoError(t, Save("", cfg))
	_, err := SaveMarkdownTask(AgentTasksDir(cfg.Agents[0]), TaskConfig{
		Name: "filed", Schedule: "0 11 * * *", Prompt: "From a file.",
	})
	assert.NoError(t, err)

	// Load merges the file task in; saving it back must not write it inline.
	loaded, err := Load("")
	assert.NoError(t, err)
	assert.Len(t, loaded.Agents[0].Tasks, 2)
	assert.NoError(t, Save("", loaded))
	// Save leaves the caller's config untouched.
	assert.Len(t, loaded.Agents[0].Tasks, 2)

	data, err := os.ReadFile(DefaultPath())
	assert.NoError(t, err)
	assert.Contains(t, string(data), "inline")
	assert.NotContains(t, string(data), "filed")

	// SaveKey writes the same view of agents.
	assert.NoError(t, SaveKey("", loaded, []string{"agents"}))
	data, err = os.ReadFile(DefaultPath())
	assert.NoError(t, err)
	assert.Contains(t, string(data), "inline")
	assert.NotContains(t, string(data), "filed")
}

func TestLoadMergesTaskFiles(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("AVIARY_CONFIG_BASE_DIR", filepath.Join(base, "aviary"))

	// Write aviary.yaml with one agent, no tasks.
	cfg := &Config{
		Agents: []AgentConfig{{Name: "bot", Model: Models("test/x")}},
	}
	assert.NoError(t, Save("", cfg))

	// Write a task file.
	tasksDir := AgentTasksDir(cfg.Agents[0])
	_, err := SaveMarkdownTask(tasksDir, TaskConfig{
		Name:     "morning-check",
		Schedule: "0 9 * * *",
		Prompt:   "Check the news.",
	})
	assert.NoError(t, err)

	// Load merges file tasks in and marks them with FromFile.
	loaded, err := Load("")
	assert.NoError(t, err)
	assert.Len(t, loaded.Agents, 1)
	assert.Len(t, loaded.Agents[0].Tasks, 1)
	assert.Equal(t, "morning-check", loaded.Agents[0].Tasks[0].Name)
	assert.Equal(t, "0 9 * * *", loaded.Agents[0].Tasks[0].Schedule)
	assert.Equal(t, "Check the news.", loaded.Agents[0].Tasks[0].Prompt)
	assert.True(t, loaded.Agents[0].Tasks[0].FromFile)
}

func TestAgentTasksDirIgnoresWorkingDir(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", base)
	t.Setenv("AVIARY_CONFIG_BASE_DIR", filepath.Join(base, "aviary"))

	taskDir := AgentTasksDir(AgentConfig{
		Name:       "bot",
		WorkingDir: filepath.Join(base, "workspace"),
	})

	assert.Equal(t, filepath.Join(base, "aviary", "agents", "bot", "tasks"), taskDir)
}

func TestLoad(t *testing.T) {
	t.Run("missing returns empty config", func(t *testing.T) {
		t.Setenv("XDG_CONFIG_HOME", t.TempDir())
		cfg, err := Load("")
		assert.NoError(t, err)
		assert.Equal(t, // Load returns zero values for missing files; consuming code applies runtime defaults.
			0, cfg.Server.Port)

	})

	t.Run("valid yaml", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")
		yml := "server:\n  port: 9090\nagents:\n  - name: bot\n"
		err := os.WriteFile(path, []byte(yml), 0o600)
		assert.NoError(t, err)

		cfg, err := Load(path)
		assert.NoError(t, err)
		assert.Equal(t, 9090, cfg.Server.Port)
		assert.Len(t, cfg.Agents, 1)
		assert.Equal(t, "bot", cfg.Agents[0].Name)

	})

	t.Run("bad yaml", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")
		err := os.WriteFile(path, []byte(": bad: yaml"), 0o600)
		assert.NoError(t, err)

		_, err = Load(path)
		assert.Error(t, err)
		assert.Contains(t, err.Error(), "parsing config")

	})
}

func TestValidate(t *testing.T) {
	t.Run("empty config has no errors", func(t *testing.T) {
		cfg := &Config{}
		issues := Validate(cfg, nil)
		for _, iss := range issues {
			assert.NotEqual(t, LevelError, iss.Level)

		}
	})

	t.Run("invalid agent name", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: ""}}}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "name is required"))

	})

	t.Run("task name with slash", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{{Name: "bad name/slash", Prompt: "p", Every: "1h", Trigger: "interval"}}}}}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, `cannot contain "/"`))
	})

	t.Run("invalid task prompt", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{{Name: "t1"}}}}}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "prompt is empty"))

	})

	t.Run("empty task target is valid", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{{
			Name:     "t1",
			Schedule: "*/1 * * * * *",
			Prompt:   "p",
		}}}}}
		issues := Validate(cfg, nil)
		assert.False(t, hasIssue(issues, "target"))

	})

	t.Run("session task target is valid", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{{
			Name:     "t1",
			Schedule: "*/1 * * * * *",
			Prompt:   "p",
			Target:   "session:main",
		}}}}}
		issues := Validate(cfg, nil)
		assert.False(t, hasIssue(issues, "target"))
	})

	t.Run("task names may contain slash", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{{Name: "folder/subtask", Prompt: "p", Schedule: "*/1 * * * * *"}}}}}
		issues := Validate(cfg, nil)
		assert.False(t, hasIssue(issues, "must not contain '/'"))

	})

	t.Run("invalid channel type", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Channels: []ChannelConfig{{Type: ""}}}}}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "type is required"))

	})

	t.Run("invalid start_at timestamp", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{{Name: "t1", Schedule: "*/1 * * * * *", StartAt: "tomorrow", Prompt: "p"}}}}}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "invalid start_at"))

	})

	t.Run("run_once with watch task is invalid", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{{Name: "t1", Watch: "*.md", RunOnce: true, Prompt: "p"}}}}}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "only supported for scheduled tasks"))

	})

	t.Run("run_once requires a schedule trigger", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{{Name: "t1", RunOnce: true, Prompt: "p"}}}}}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "only supported for scheduled tasks"))

	})

	t.Run("start_at with watch task is invalid", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{{Name: "t1", Watch: "*.md", StartAt: time.Now().UTC().Format(time.RFC3339), Prompt: "p"}}}}}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "watch tasks cannot also have a schedule trigger"))

	})

	t.Run("trigger fields are validated", func(t *testing.T) {
		for _, tc := range []struct {
			task TaskConfig
			msg  string
		}{
			{TaskConfig{Name: "t1", Every: "30m", Timezone: "Nowhere/Land", Prompt: "p"}, "invalid timezone"},
			{TaskConfig{Name: "t1", Trigger: "weekly", At: "09:00", Prompt: "p"}, "weekly trigger requires days"},
			{TaskConfig{Name: "t1", Every: "30m", Overlap: "parallel", Prompt: "p"}, "invalid overlap"},
			{TaskConfig{Name: "t1", At: "09:00", Missed: "all", Prompt: "p"}, "invalid missed"},
			{TaskConfig{Name: "t1", Watch: "*.md", Every: "30m", Prompt: "p"}, "watch tasks cannot also have a schedule trigger"},
			{TaskConfig{Name: "t1", Watch: "*.md", Timezone: "UTC", Prompt: "p"}, "only supported for scheduled tasks"},
		} {
			issues := Validate(&Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{tc.task}}}}, nil)
			assert.True(t, hasIssue(issues, tc.msg), "%+v: want %q in %v", tc.task, tc.msg, issues)
		}
		valid := TaskConfig{Name: "t1", Trigger: "weekly", Days: "mon,fri", At: "09:00", Timezone: "America/Toronto", Overlap: "skip", Missed: "run_once", Prompt: "p"}
		issues := Validate(&Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{valid}}}}, nil)
		for _, iss := range issues {
			assert.NotContains(t, iss.Field, "tasks[0]", "unexpected issue %v", iss)
		}
	})

	t.Run("openai-codex model requires openai oauth credential", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Model: Models("openai-codex/gpt-5.5")}}}
		issues := Validate(cfg, func(key string) (string, error) {
			if key == "openai:oauth" {
				return "", os.ErrNotExist
			}
			return "ok", nil
		})
		assert.True(t, hasIssue(issues, `credential "openai:oauth" not found`))

	})

	t.Run("gemini oauth token satisfies credential check", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Model: Models("google-gemini/gemini-3.5-flash")}}}
		issues := Validate(cfg, func(key string) (string, error) {
			if key == "gemini:oauth" {
				return `{"access_token":"tok"}`, nil
			}
			return "", os.ErrNotExist
		})
		assert.False(t, hasIssue(issues, "gemini"))

	})

	t.Run("google-gemini warns when oauth is not set", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Model: Models("google-gemini/gemini-3.5-flash")}}}
		issues := Validate(cfg, func(string) (string, error) { return "", os.ErrNotExist })
		assert.True(t, hasIssue(issues, `credential "gemini:oauth" not found`))

	})

	t.Run("SkipModelCredentials leaves model credentials unchecked", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Model: Models("anthropic/claude-sonnet-4-5")}}}
		missing := func(string) (string, error) { return "", os.ErrNotExist }
		require.True(t, hasIssue(Validate(cfg, missing), `credential "anthropic:default" not found`))
		issues := ValidateWith(cfg, missing, ValidateOptions{SkipModelCredentials: true})
		assert.False(t, hasIssue(issues, "not found in auth store"))
	})

	t.Run("anthropic oauth token satisfies credential check", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{Name: "bot", Model: Models("anthropic/claude-sonnet-4-5")}}}
		issues := Validate(cfg, func(key string) (string, error) {
			if key == "anthropic:oauth" {
				return `{"access_token":"tok"}`, nil
			}
			return "", os.ErrNotExist
		})
		assert.False(t, hasIssue(issues, "anthropic"))

	})
}

// hasIssue reports whether any issue's message contains the given substring.
func hasIssue(issues []Issue, msg string) bool {
	for _, iss := range issues {
		if strings.Contains(iss.Message, msg) {
			return true
		}
	}
	return false
}

func TestHelpers(t *testing.T) {
	got := lastSep("a/b/c")
	assert.Equal(t, 3, got)

	got = lastSep("a\\b\\c")
	assert.Equal(t, 3, got)

	got = lastSep("abc")
	assert.Equal(t, -1, got)

	got = max(1, 2)
	assert.Equal(t, 2, got)

	got = max(4, 2)
	assert.Equal(t, 4, got)

}

func TestSave(t *testing.T) {
	t.Run("round-trip", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")

		cfg := Default()
		cfg.Agents = []AgentConfig{{Name: "mybot", Model: Models("anthropic/claude-sonnet-4-5")}}
		err := Save(path, &cfg)
		assert.NoError(t, err)

		loaded, err := Load(path)
		assert.NoError(t, err)
		assert.Equal(t, cfg.Server.Port, loaded.Server.Port)
		assert.Len(t, loaded.Agents, 1)
		assert.Equal(t, "mybot", loaded.Agents[0].Name)

	})

	t.Run("creates parent dir", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "nested", "subdir", "aviary.yaml")

		cfg := Default()
		err := Save(path, &cfg)
		assert.NoError(t, err)

		_, err = os.Stat(path)
		assert.NoError(t, err)

	})

	t.Run("writes yaml with 2-space indentation", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")

		cfg := Default()
		cfg.Agents = []AgentConfig{{
			Name:  "bot",
			Model: Models("anthropic/claude-sonnet-4-5"),
			Channels: []ChannelConfig{{
				Type: "signal",
				AllowFrom: []AllowFromEntry{{
					From: "*",
				}},
			}},
		}}
		err := Save(path, &cfg)
		assert.NoError(t, err)

		data, err := os.ReadFile(path)
		assert.NoError(t, err)

		text := string(data)
		assert.True(t, strings.Contains(text, "\n  - name: bot\n"))
		assert.True(t, strings.Contains(text, "\n          - from: "))

	})

	t.Run("writes long strings using folded style", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")

		cfg := Default()
		cfg.Agents = []AgentConfig{{
			Name:  "bot",
			Model: Models("anthropic/claude-sonnet-4-5"),
			Rules: "This is a deliberately long rules string that should be emitted with folded YAML style once it exceeds eighty characters.",
		}}
		err := Save(path, &cfg)
		assert.NoError(t, err)

		data, err := os.ReadFile(path)
		assert.NoError(t, err)

		text := string(data)
		assert.Contains(t, text, "rules: >")

		loaded, err := Load(path)
		assert.NoError(t, err)
		assert.Equal(t, cfg.Agents[0].Rules, loaded.Agents[0].Rules)
	})

	t.Run("writes multiline task prompts using literal style", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")

		cfg := Default()
		cfg.Agents = []AgentConfig{{
			Name:  "bot",
			Model: Models("anthropic/claude-sonnet-4-5"),
			Tasks: []TaskConfig{{
				Name:     "daily-briefing",
				Schedule: "0 9 * * *",
				Prompt:   "line 1\nline 2\n\nline 4\n",
			}},
		}}
		err := Save(path, &cfg)
		assert.NoError(t, err)

		data, err := os.ReadFile(path)
		assert.NoError(t, err)

		text := string(data)
		assert.Contains(t, text, "prompt: |")

		loaded, err := Load(path)
		assert.NoError(t, err)
		assert.Equal(t, cfg.Agents[0].Tasks[0].Prompt, loaded.Agents[0].Tasks[0].Prompt)
	})

	t.Run("normalize empty agents", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")

		cfg := Default()
		cfg.Agents = []AgentConfig{}
		// empty
		err := Save(path, &cfg)
		assert.NoError(t, err)

		loaded, err := Load(path)
		assert.NoError(t, err)
		assert.Equal(t, 0, len(loaded.Agents))

	})

	t.Run("rotates backups up to five", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")

		for i := 0; i < 7; i++ {
			cfg := Default()
			cfg.Server.Port = 16677 + i
			err := Save(path, &cfg)
			assert.NoError(t, err)

		}

		backupDir := filepath.Join(dir, "backups")
		entries, err := os.ReadDir(backupDir)
		assert.NoError(t, err)
		assert.Equal(t, 5, len(entries))

		latestBackup, err := Load(filepath.Join(backupDir, "aviary.yml.bak.1"))
		assert.NoError(t, err)
		assert.Equal(t, 16682, latestBackup.Server.Port)

		oldestBackup, err := Load(filepath.Join(backupDir, "aviary.yml.bak.5"))
		assert.NoError(t, err)
		assert.Equal(t, 16678, oldestBackup.Server.Port)

	})
}

func TestNormalize(t *testing.T) {
	t.Run("empty TLS block removed", func(t *testing.T) {
		cfg := &Config{Server: ServerConfig{TLS: &TLSConfig{}}}
		normalize(cfg)
		assert.Nil(t, cfg.Server.TLS)

	})

	t.Run("TLS with cert preserved", func(t *testing.T) {
		cfg := &Config{Server: ServerConfig{TLS: &TLSConfig{Cert: "cert.pem", Key: "key.pem"}}}
		normalize(cfg)
		assert.NotNil(t, cfg.Server.TLS)

	})

	t.Run("empty agents set to nil", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{}}
		normalize(cfg)
		assert.Nil(t, cfg.Agents)

	})

	t.Run("empty permissions set to nil", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{
			Name:        "bot",
			Permissions: &PermissionsConfig{Tools: []string{}},
		}}}
		normalize(cfg)
		assert.Nil(t, cfg.Agents[0].Permissions)

	})

	t.Run("empty disabled tools normalized", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{
			Name: "bot",
			Permissions: &PermissionsConfig{
				Tools:         []string{"tool_a"},
				DisabledTools: []string{},
			},
			Channels: []ChannelConfig{{
				Type:          "slack",
				DisabledTools: []string{},
			}},
		}}}
		normalize(cfg)
		assert.NotNil(t, cfg.Agents[0].Permissions)
		assert.Nil(t, cfg.Agents[0].Permissions.DisabledTools)
		assert.Nil(t, cfg.Agents[0].Channels[0].DisabledTools)

	})

	t.Run("empty filesystem permissions normalized", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{
			Name: "bot",
			Permissions: &PermissionsConfig{
				Filesystem: &FilesystemPermissionsConfig{AllowedPaths: []string{}},
			},
		}}}
		normalize(cfg)
		assert.Nil(t, cfg.Agents[0].Permissions)
	})

	t.Run("empty exec allowed commands normalized", func(t *testing.T) {
		cfg := &Config{Agents: []AgentConfig{{
			Name: "bot",
			Permissions: &PermissionsConfig{
				Exec: &ExecPermissionsConfig{AllowedCommands: []string{}},
			},
		}}}
		normalize(cfg)
		assert.Nil(t, cfg.Agents[0].Permissions)
	})

	t.Run("auto concurrency removed", func(t *testing.T) {
		cfg := &Config{Scheduler: SchedulerConfig{Concurrency: "auto"}}
		normalize(cfg)
		assert.Nil(t, cfg.Scheduler.Concurrency)

	})

	t.Run("numeric concurrency preserved", func(t *testing.T) {
		cfg := &Config{Scheduler: SchedulerConfig{Concurrency: 4}}
		normalize(cfg)
		assert.Equal(t, 4, cfg.Scheduler.Concurrency)

	})

	t.Run("default precompute_tasks omitted when enabled", func(t *testing.T) {
		enabled := true
		cfg := &Config{Scheduler: SchedulerConfig{PrecomputeTasks: &enabled}}
		normalize(cfg)
		assert.Nil(t, cfg.Scheduler.PrecomputeTasks)
	})

	t.Run("disabled precompute_tasks preserved", func(t *testing.T) {
		disabled := false
		cfg := &Config{Scheduler: SchedulerConfig{PrecomputeTasks: &disabled}}
		normalize(cfg)
		assert.NotNil(t, cfg.Scheduler.PrecomputeTasks)
		assert.False(t, *cfg.Scheduler.PrecomputeTasks)
	})

	t.Run("enabled task omitted when true and preserved when false", func(t *testing.T) {
		disabled := false
		cfg := &Config{Agents: []AgentConfig{{
			Name: "bot",
			Tasks: []TaskConfig{
				{Name: "enabled-task", Prompt: "p"},
				{Name: "disabled-task", Prompt: "p", Enabled: &disabled},
			},
		}}}
		normalize(cfg)
		assert.Nil(t, cfg.Agents[0].Tasks[0].Enabled)
		assert.NotNil(t, cfg.Agents[0].Tasks[1].Enabled)
		assert.False(t, *cfg.Agents[0].Tasks[1].Enabled)
	})

	t.Run("browser reuse_tabs omitted when true and preserved when false", func(t *testing.T) {
		enabled := true
		disabled := false

		cfg := &Config{Browser: BrowserConfig{ReuseTabs: &enabled}}
		normalize(cfg)
		assert.Nil(t, cfg.Browser.ReuseTabs)

		cfg = &Config{Browser: BrowserConfig{ReuseTabs: &disabled}}
		normalize(cfg)
		assert.NotNil(t, cfg.Browser.ReuseTabs)
		assert.False(t, *cfg.Browser.ReuseTabs)
	})
}

func TestEffectivePrecomputeTasks(t *testing.T) {
	t.Run("defaults to true", func(t *testing.T) {
		assert.True(t, EffectivePrecomputeTasks(SchedulerConfig{}))
	})

	t.Run("respects disabled setting", func(t *testing.T) {
		disabled := false
		assert.False(t, EffectivePrecomputeTasks(SchedulerConfig{PrecomputeTasks: &disabled}))
	})
}

func TestEffectiveBrowserReuseTabs(t *testing.T) {
	t.Run("defaults to true", func(t *testing.T) {
		assert.True(t, EffectiveBrowserReuseTabs(BrowserConfig{}))
	})

	t.Run("respects disabled setting", func(t *testing.T) {
		disabled := false
		assert.False(t, EffectiveBrowserReuseTabs(BrowserConfig{ReuseTabs: &disabled}))
	})
}

func TestBoolOr(t *testing.T) {
	t.Run("nil returns default", func(t *testing.T) {
		got := BoolOr(nil, true)
		assert.Equal(t, true, got)

		got = BoolOr(nil, false)
		assert.Equal(t, false, got)

	})

	t.Run("non-nil returns value", func(t *testing.T) {
		b := true
		got := BoolOr(&b, false)
		assert.Equal(t, true, got)

		b = false
		got = BoolOr(&b, true)
		assert.Equal(t, false, got)

	})
}

func TestAllowFromEntry_UnmarshalYAML(t *testing.T) {
	t.Run("plain string", func(t *testing.T) {
		src := `"+15551234567"`
		var entry AllowFromEntry
		err := yaml.Unmarshal([]byte(src), &entry)
		assert.NoError(t, err)

		assert.Equal(t, "+15551234567", entry.From)

	})

	t.Run("full struct", func(t *testing.T) {
		src := "from: \"+1\"\nallowed_groups: \"group1\"\nrespond_to_mentions: true\n"
		var entry AllowFromEntry
		err := yaml.Unmarshal([]byte(src), &entry)
		assert.NoError(t, err)

		assert.Equal(t, "+1", entry.From)
		assert.Equal(t, "group1", entry.AllowedGroups)
		assert.True(t, entry.RespondToMentions)

	})
}

func TestAllowFromEntry_UnmarshalJSON(t *testing.T) {
	t.Run("plain string", func(t *testing.T) {
		data := []byte(`"+15551234567"`)
		var entry AllowFromEntry
		err := json.Unmarshal(data, &entry)
		assert.NoError(t, err)

		assert.Equal(t, "+15551234567", entry.From)

	})

	t.Run("full struct", func(t *testing.T) {
		data := []byte(`{"from":"+2","allowed_groups":"ch1","respond_to_mentions":true}`)
		var entry AllowFromEntry
		err := json.Unmarshal(data, &entry)
		assert.NoError(t, err)

		assert.Equal(t, "+2", entry.From)
		assert.Equal(t, "ch1", entry.AllowedGroups)
		assert.True(t, entry.RespondToMentions)

	})
}

func TestValidate_ServerPort(t *testing.T) {
	t.Run("valid port", func(t *testing.T) {
		cfg := &Config{Server: ServerConfig{Port: 8080}}
		issues := Validate(cfg, nil)
		for _, iss := range issues {
			assert.NotEqual(t, "server.port", iss.Field)

		}
	})

	t.Run("port out of range high", func(t *testing.T) {
		cfg := &Config{Server: ServerConfig{Port: 99999}}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "out of range"))

	})

	t.Run("port out of range low", func(t *testing.T) {
		cfg := &Config{Server: ServerConfig{Port: -1}}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "out of range"))

	})

	t.Run("TLS cert without key", func(t *testing.T) {
		cfg := &Config{Server: ServerConfig{TLS: &TLSConfig{Cert: "cert.pem"}}}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "tls.cert and tls.key must both be set"))

	})
}

func TestValidate_ProviderBaseURI(t *testing.T) {
	tests := []struct {
		uri  string
		want string
	}{
		{"http://127.0.0.1:8000", ""},
		{"https://vllm.example.com/v1", ""},
		{"http://localhost:65535", ""},
		{"not a url", "absolute http:// or https:// URL"},
		{"localhost:8000", "must use http or https"},
		{"ftp://host:21", "must use http or https"},
		{"ftp://host:99999", "must use http or https"},
		{"http://host:99999", "out of range"},
		{"http://host:0", "out of range"},
		{"http:///v1", "has no host"},
		{"http://:8000", "has no host"},
	}
	for _, tt := range tests {
		t.Run(tt.uri, func(t *testing.T) {
			cfg := &Config{Models: ModelsConfig{Providers: map[string]ProviderConfig{
				"vllm": {BaseURI: tt.uri},
			}}}
			issues := Validate(cfg, nil)
			var found *Issue
			for i := range issues {
				if issues[i].Field == "models.providers.vllm.base_uri" {
					found = &issues[i]
				}
			}
			if tt.want == "" {
				assert.Nil(t, found)
				return
			}
			if assert.NotNil(t, found) {
				assert.Equal(t, LevelError, found.Level)
				assert.Contains(t, found.Message, tt.want)
			}
		})
	}
}

func TestValidate_UnknownChannelType(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{
			Name:     "bot",
			Channels: []ChannelConfig{{Type: "telegram"}},
		}},
	}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "unknown channel type"))

}

func TestValidate_ChannelEmptyAllowFrom(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{
			Name:     "bot",
			Channels: []ChannelConfig{{Type: "signal"}},
		}},
	}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "no enabled allowFrom entries"))

}

func TestValidate_DisabledChannelSkipsAllowFromWarning(t *testing.T) {
	disabled := false
	cfg := &Config{
		Agents: []AgentConfig{{
			Name: "bot",
			Channels: []ChannelConfig{{
				Type:    "signal",
				Enabled: &disabled,
			}},
		}},
	}
	issues := Validate(cfg, nil)
	assert.False(t, hasIssue(issues, "allowFrom"))

}

func TestValidate_ShowTypingAllowed(t *testing.T) {
	cases := []struct {
		channelType string
		id          string
	}{
		{channelType: "slack", id: "workspace-bot"},
		{channelType: "signal", id: "+15551234567"},
	}
	for _, tc := range cases {
		t.Run(tc.channelType, func(t *testing.T) {
			enabled := true
			cfg := &Config{
				Agents: []AgentConfig{{
					Name: "bot",
					Channels: []ChannelConfig{{
						Type:       tc.channelType,
						ID:         tc.id,
						ShowTyping: &enabled,
					}},
				}},
			}
			issues := Validate(cfg, nil)
			assert.False(t, hasIssue(issues, "show_typing is only supported"))
		})
	}
}

func TestValidate_StdioProviderRejected(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{
			Name:  "bot",
			Model: Models("stdio/claude"),
		}},
	}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "unknown provider \"stdio\""))

}

func TestValidate_CLIModel(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{
			{Name: "a", Model: Models("cli/nosuchcli/pro")},
			{Name: "b", Model: Models("cli/claude")},
			{Name: "c", Model: Models("cli/cline/pro")},
		},
	}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "unknown CLI backend \"nosuchcli\""))
	// cline keeps no session, so it runs Code Loop jobs but only warns as an agent model.
	assert.True(t, hasIssue(issues, "cannot answer agent prompts"))
	assert.True(t, hasIssue(issues, "expected <cli>/<model> or cli/<cli>/<model>"))

}

// fakeCLIOnPath puts an empty executable named name on a fresh PATH, so the
// installed-backend check sees it regardless of the host.
func fakeCLIOnPath(t *testing.T, name string) {
	t.Helper()
	dir := t.TempDir()
	file := name
	if runtime.GOOS == "windows" {
		file += ".exe"
	}
	require.NoError(t, os.WriteFile(filepath.Join(dir, file), []byte("#!/bin/sh\n"), 0o755))
	t.Setenv("PATH", dir)
}

// Since the providers unification each CLI is a provider of its own, so
// "claude/opus" is the claude CLI's opus, validated as cli/claude/opus is.
func TestValidate_CLIProviderModel(t *testing.T) {
	fakeCLIOnPath(t, "claude")
	cfg := &Config{
		Agents: []AgentConfig{{Name: "a", Model: Models("claude/opus"), Fallbacks: []string{"cli/claude/opus"}}},
		Models: ModelsConfig{Defaults: &ModelDefaults{Model: Models("claude/opus")}},
	}
	assert.Empty(t, Validate(cfg, nil))
}

func TestValidate_CLIProviderModelNeedsInstalledCLI(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	for _, model := range []string{"codex/gpt-6-sol", "cli/codex/gpt-6-sol"} {
		issues := Validate(&Config{Agents: []AgentConfig{{Name: "a", Model: Models(model)}}}, nil)
		assert.True(t, hasIssue(issues, "codex CLI not found in PATH"), model)
		assert.False(t, hasIssue(issues, "unknown provider"), model)
	}
}

func TestValidate_ProjectsOnlyCLIProviderWarnsInBothForms(t *testing.T) {
	for _, model := range []string{"cline/pro", "cli/cline/pro", "mycli/x", "cli/mycli/x"} {
		cfg := &Config{
			Agents: []AgentConfig{{Name: "a", Model: Models(model)}},
			Models: ModelsConfig{CLIDefinitions: map[string]any{
				"mycli": map[string]any{
					"binary":  "mycli",
					"session": map[string]any{"assign": "none"},
					"output":  map[string]any{"format": "text"},
					"args": map[string]any{
						"run":    []any{map[string]any{"args": []any{"run", "{prompt}"}}},
						"resume": []any{map[string]any{"args": []any{"run", "{prompt}"}}},
					},
				},
			}},
		}
		issues := Validate(cfg, nil)
		require.Len(t, issues, 1, model)
		assert.Equal(t, LevelWarning, issues[0].Level, model)
		assert.Contains(t, issues[0].Message, "cannot answer agent prompts", model)
	}
}

func TestValidate_UnknownProviderListsTheRealProviderSet(t *testing.T) {
	issues := Validate(&Config{Agents: []AgentConfig{{Name: "a", Model: Models("bogus/model")}}}, nil)
	require.Len(t, issues, 1)
	msg := issues[0].Message
	assert.Contains(t, msg, `unknown provider "bogus" in model "bogus/model"`)
	for _, provider := range append(llm.APIProviders(), clidefs.MustBuiltin().Providers()...) {
		assert.Contains(t, msg, provider)
	}
}

func TestValidate_UnknownProvider(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{
			Name:  "bot",
			Model: Models("unknown-provider/model-x"),
		}},
	}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "unknown provider"))

}

func TestValidate_MetaModelNeedsItsAPIKey(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{
			Name:  "bot",
			Model: Models("meta/muse-spark-1.3"),
		}},
	}
	missing := Validate(cfg, func(string) (string, error) { return "", errors.New("not found") })
	assert.False(t, hasIssue(missing, "unknown provider"))
	assert.True(t, hasIssue(missing, "meta:default"))

	stored := Validate(cfg, func(key string) (string, error) {
		if key == "meta:default" {
			return "LLM_key", nil
		}
		return "", errors.New("not found")
	})
	assert.False(t, hasIssue(stored, "meta:default"))
}

func TestValidate_LocalOpenAIProvidersAcceptBaseURI(t *testing.T) {
	providers := []struct {
		name    string
		model   string
		baseURI string
	}{
		{name: "vllm", model: "vllm/qwen2.5-coder", baseURI: "http://127.0.0.1:8000"},
		{name: "ollama", model: "ollama/llama3.2", baseURI: "http://127.0.0.1:11434"},
	}
	for _, p := range providers {
		t.Run(p.name+"/default", func(t *testing.T) {
			cfg := &Config{
				Agents: []AgentConfig{{
					Name:  "bot",
					Model: Models(p.model),
				}},
			}
			issues := Validate(cfg, nil)
			assert.False(t, hasIssue(issues, p.name+" models require"))
			assert.False(t, hasIssue(issues, "unknown provider"))
		})
		t.Run(p.name+"/configured", func(t *testing.T) {
			cfg := &Config{
				Agents: []AgentConfig{{
					Name:  "bot",
					Model: Models(p.model),
				}},
				Models: ModelsConfig{
					Providers: map[string]ProviderConfig{
						p.name: {BaseURI: p.baseURI},
					},
				},
			}
			issues := Validate(cfg, nil)
			assert.False(t, hasIssue(issues, p.name+" models require"))
			assert.False(t, hasIssue(issues, "unknown provider"))
		})
	}
}

func TestValidate_InvalidModel(t *testing.T) {
	// Model without slash is invalid.
	cfg := &Config{
		Agents: []AgentConfig{{
			Name:  "bot",
			Model: Models("noSlashModel"),
		}},
	}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "invalid model"))

}

func TestValidate_DuplicateAgentName(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{
			{Name: "bot", Model: Models("anthropic/claude-sonnet-4-5")},
			{Name: "bot", Model: Models("anthropic/claude-sonnet-4-5")},
		},
	}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "duplicate agent name"))

}

func TestValidate_BrowserInvalidCDPPort(t *testing.T) {
	cfg := &Config{Browser: BrowserConfig{CDPPort: 99999}}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "CDP port"))

}

func TestValidate_SchedulerInvalidConcurrency(t *testing.T) {
	cfg := &Config{Scheduler: SchedulerConfig{Concurrency: "invalid-str"}}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "invalid string value"))

}

func TestValidate_SchedulerNegativeConcurrency(t *testing.T) {
	cfg := &Config{Scheduler: SchedulerConfig{Concurrency: -1}}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "not positive"))

}

func TestValidate_ModelsProviderBadAuth(t *testing.T) {
	cfg := &Config{
		Models: ModelsConfig{
			Providers: map[string]ProviderConfig{
				"myprovider": {Auth: "auth:"},
			},
		},
	}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "malformed auth reference"))

}

func TestValidate_InvalidTaskTarget(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{
			Name: "bot",
			Tasks: []TaskConfig{{
				Name:     "t1",
				Schedule: "* * * * * *",
				Prompt:   "do it",
				Target:   "telegram",
			}},
		}},
	}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "invalid target"))

}

func TestValidate_DuplicateTaskName(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{
			Name: "bot",
			Tasks: []TaskConfig{
				{Name: "t1", Schedule: "* * * * * *", Prompt: "do it"},
				{Name: "t1", Schedule: "* * * * * *", Prompt: "do it again"},
			},
		}},
	}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "duplicate task name"))

}

func TestValidate_InvalidCronExpression(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{
			Name: "bot",
			Tasks: []TaskConfig{{
				Name:     "t1",
				Schedule: "not-a-cron",
				Prompt:   "do it",
			}},
		}},
	}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "invalid cron expression"))

}

func TestValidate_AcceptsStandardCronExpression(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{
			Name: "bot",
			Tasks: []TaskConfig{{
				Name:     "t1",
				Schedule: "*/5 * * * *",
				Prompt:   "do it",
			}},
		}},
	}
	issues := Validate(cfg, nil)
	assert.False(t, hasIssue(issues, "invalid cron expression"))
}

func TestSchema(t *testing.T) {
	s := Schema()
	assert.NotEqual(t, 0, len(s))

	// Should be valid JSON.
	var v any
	err := json.Unmarshal(s, &v)
	assert.NoError(t, err)

}

func TestUniqueProviderModels(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{
			{Name: "a1", Model: Models("anthropic/claude-sonnet-4-5")},
			{Name: "a2", Model: Models("openai/gpt-4")},
			{Name: "a3", Model: Models("anthropic/claude-opus-4-5")}, // duplicate provider
			{Name: "a4", Model: Models("cli/claude/opus")},           // excluded
			{Name: "a5", Model: Models("claude/opus")},               // excluded
			{Name: "a6", Model: Models("gemini/pro")},                // excluded
		},
	}
	got := UniqueProviderModels(cfg)
	assert.Equal(t, 2, len(got))
	_, ok := got["anthropic"]
	assert.True(t, ok)

	_, ok = got["openai"]
	assert.True(t, ok)

	_, ok = got["cli"]
	assert.False(t, ok)

}

func TestUniqueProviderModels_WithDefaults(t *testing.T) {
	cfg := &Config{
		Models: ModelsConfig{
			Defaults: &ModelDefaults{
				Model:     Models("google-gemini/gemini-3.5-flash"),
				Fallbacks: []string{"openai/gpt-4"},
			},
		},
	}
	got := UniqueProviderModels(cfg)
	assert.Equal(t, 2, len(got))

}

func TestValidate_ChannelAuthRef(t *testing.T) {
	t.Run("malformed auth ref in token", func(t *testing.T) {
		cfg := &Config{
			Agents: []AgentConfig{{
				Name: "bot",
				Channels: []ChannelConfig{{
					Type:      "slack",
					Token:     "auth:", // malformed
					AllowFrom: []AllowFromEntry{{From: "*"}},
				}},
			}},
		}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "malformed auth reference"))

	})

	t.Run("valid auth ref not found", func(t *testing.T) {
		cfg := &Config{
			Agents: []AgentConfig{{
				Name: "bot",
				Channels: []ChannelConfig{{
					Type:      "slack",
					Token:     "auth:slack:default",
					AllowFrom: []AllowFromEntry{{From: "*"}},
				}},
			}},
		}
		issues := Validate(cfg, func(string) (string, error) { return "", os.ErrNotExist })
		assert.True(t, hasIssue(issues, "not found in credential store"))

	})

	t.Run("single-key auth ref is valid", func(t *testing.T) {
		cfg := &Config{
			Agents: []AgentConfig{{
				Name: "bot",
				Channels: []ChannelConfig{{
					Type:      "slack",
					Token:     "auth:slack_bot_token",
					AllowFrom: []AllowFromEntry{{From: "*"}},
				}},
			}},
		}
		issues := Validate(cfg, func(string) (string, error) { return "", os.ErrNotExist })
		assert.False(t, hasIssue(issues, "malformed auth reference"))
		assert.True(t, hasIssue(issues, "not found in credential store"))
	})

	t.Run("valid auth ref not found in url", func(t *testing.T) {
		cfg := &Config{
			Agents: []AgentConfig{{
				Name: "bot",
				Channels: []ChannelConfig{{
					Type:      "slack",
					URL:       "auth:slack_app:default",
					AllowFrom: []AllowFromEntry{{From: "*"}},
				}},
			}},
		}
		issues := Validate(cfg, func(string) (string, error) { return "", os.ErrNotExist })
		assert.True(t, hasIssue(issues, "not found in credential store"))
	})

	t.Run("signal id without + prefix", func(t *testing.T) {
		cfg := &Config{
			Agents: []AgentConfig{{
				Name: "bot",
				Channels: []ChannelConfig{{
					Type:      "signal",
					ID:        "15551234567", // missing +
					AllowFrom: []AllowFromEntry{{From: "*"}},
				}},
			}},
		}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "E.164"))

	})

	t.Run("exec permissions require allowlist", func(t *testing.T) {
		cfg := &Config{
			Agents: []AgentConfig{{
				Name:  "bot",
				Model: Models("anthropic/claude-sonnet-4-5"),
				Permissions: &PermissionsConfig{
					Exec: &ExecPermissionsConfig{},
				},
			}},
		}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "permissions.exec requires at least one allowedCommands entry"))
	})

	t.Run("exec shell settings without allowlist only warn", func(t *testing.T) {
		for name, exec := range map[string]*ExecPermissionsConfig{
			"shell_interpolate": {ShellInterpolate: true},
			"shell":             {Shell: "/bin/zsh"},
		} {
			t.Run(name, func(t *testing.T) {
				cfg := &Config{
					Agents: []AgentConfig{{
						Name:        "bot",
						Model:       Models("anthropic/claude-sonnet-4-5"),
						Permissions: &PermissionsConfig{Exec: exec},
					}},
				}
				issues := Validate(cfg, nil)
				for _, issue := range issues {
					assert.NotEqual(t, LevelError, issue.Level, issue.Message)
				}
				assert.True(t, hasIssue(issues, "exec stays unavailable until one is added"))
			})
		}
	})

	t.Run("invalid permissions preset", func(t *testing.T) {
		cfg := &Config{
			Agents: []AgentConfig{{
				Name:  "bot",
				Model: Models("anthropic/claude-sonnet-4-5"),
				Permissions: &PermissionsConfig{
					Preset: PermissionsPreset("locked-down"),
				},
			}},
		}
		issues := Validate(cfg, nil)
		assert.True(t, hasIssue(issues, "invalid permissions preset"))
	})
}

func TestValidate_ModelsWithDefaults(t *testing.T) {
	cfg := &Config{
		Models: ModelsConfig{
			Defaults: &ModelDefaults{
				Model:     Models("anthropic/claude-sonnet-4-5"),
				Fallbacks: []string{"openai/gpt-4"},
			},
		},
	}
	// No auth store, so no credential warnings about keys.
	issues := Validate(cfg, nil)
	for _, iss := range issues {
		assert.NotEqual(t, LevelError, iss.Level)

	}
}

func TestValidate_ModelsProviderFoundAuth(t *testing.T) {
	cfg := &Config{
		Models: ModelsConfig{
			Providers: map[string]ProviderConfig{
				"myprovider": {Auth: "auth:myprovider:default"},
			},
		},
	}
	issues := Validate(cfg, func(key string) (string, error) {
		if key == "myprovider:default" {
			return "tok", nil
		}
		return "", os.ErrNotExist
	})
	for _, iss := range issues {
		assert.False(t, strings.Contains(iss.Message, "myprovider"))

	}
}

func TestNormalize_Skills(t *testing.T) {
	t.Run("empty skills map set to nil", func(t *testing.T) {
		cfg := &Config{Skills: map[string]SkillConfig{}}
		normalize(cfg)
		assert.Nil(t, cfg.Skills)

	})

	t.Run("empty skill entry deleted", func(t *testing.T) {
		cfg := &Config{Skills: map[string]SkillConfig{
			"mygog": {},
		}}
		normalize(cfg)
		assert.Nil(t, cfg.Skills)

	})

	t.Run("enabled skill preserved", func(t *testing.T) {
		cfg := &Config{Skills: map[string]SkillConfig{
			"mygog": {Enabled: true},
		}}
		normalize(cfg)
		assert.NotNil(t, cfg.Skills)
		assert.True(t, cfg.Skills["mygog"].Enabled)

	})

	t.Run("skill with settings preserved", func(t *testing.T) {
		cfg := &Config{Skills: map[string]SkillConfig{
			"mygog": {Settings: map[string]any{"binary": "/usr/local/bin/gog"}},
		}}
		normalize(cfg)
		assert.NotNil(t, cfg.Skills)
		assert.NotEmpty(t, cfg.Skills["mygog"].Settings)

	})

	t.Run("skill empty settings normalized", func(t *testing.T) {
		cfg := &Config{Skills: map[string]SkillConfig{
			"mygog": {Enabled: true, Settings: map[string]any{}},
		}}
		normalize(cfg)
		assert.Nil(t, cfg.Skills["mygog"].Settings)

	})
}

func TestNormalize_PermissionsPresetClampsInaccessibleTools(t *testing.T) {
	cfg := &Config{
		Agents: []AgentConfig{{
			Name: "bot",
			Permissions: &PermissionsConfig{
				Preset:        PermissionsPresetMinimal,
				Tools:         []string{"task_run", "auth_set", "browser_open", "usage_query"},
				DisabledTools: []string{"job_list", "server_status"},
			},
			Channels: []ChannelConfig{{
				DisabledTools: []string{"browser_open", "task_run"},
				AllowFrom: []AllowFromEntry{{
					From:          "*",
					RestrictTools: []string{"task_run", "auth_set", "usage_query"},
				}},
			}},
		}},
	}

	normalize(cfg)

	perms := cfg.Agents[0].Permissions
	if assert.NotNil(t, perms) {
		assert.Equal(t, PermissionsPresetMinimal, perms.Preset)
		assert.Equal(t, []string{"task_run"}, perms.Tools)
		assert.Equal(t, []string{"job_list"}, perms.DisabledTools)
	}
	assert.Equal(t, []string{"task_run"}, cfg.Agents[0].Channels[0].DisabledTools)
	assert.Equal(t, ToolRestriction{"task_run"}, cfg.Agents[0].Channels[0].AllowFrom[0].RestrictTools)
}

func TestNormalize_KeepsPresetOnlyPermissions(t *testing.T) {
	tests := []struct {
		name  string
		perms PermissionsConfig
	}{
		{"minimal", PermissionsConfig{Preset: PermissionsPresetMinimal}},
		{"full", PermissionsConfig{Preset: PermissionsPresetFull}},
		{"full with cli builtin tools", PermissionsConfig{Preset: PermissionsPresetFull, CLIBuiltinTools: true}},
		{"cli builtin tools only", PermissionsConfig{CLIBuiltinTools: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			want := tt.perms
			perms := tt.perms
			cfg := &Config{Agents: []AgentConfig{{Name: "bot", Permissions: &perms}}}

			normalize(cfg)

			if assert.NotNil(t, cfg.Agents[0].Permissions) {
				assert.Equal(t, want.Preset, cfg.Agents[0].Permissions.Preset)
				assert.Equal(t, want.CLIBuiltinTools, cfg.Agents[0].Permissions.CLIBuiltinTools)
			}
		})
	}
}

func TestNormalize_DropsStandardOnlyPermissions(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{{
		Name:        "bot",
		Permissions: &PermissionsConfig{Preset: PermissionsPresetStandard, Tools: []string{}, DisabledTools: []string{}},
	}}}

	normalize(cfg)

	assert.Nil(t, cfg.Agents[0].Permissions)
}

func TestSave_PresetOnlyPermissionsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := Default()
	cfg.Agents = []AgentConfig{
		{Name: "bot"},
		{Name: "min", Permissions: &PermissionsConfig{Preset: PermissionsPresetMinimal, Tools: []string{}, DisabledTools: []string{}}},
		{Name: "full", Permissions: &PermissionsConfig{Preset: PermissionsPresetFull, CLIBuiltinTools: true}},
	}
	require.NoError(t, Save(path, &cfg))

	loaded, err := Load(path)
	require.NoError(t, err)
	require.Len(t, loaded.Agents, 3)
	assert.Nil(t, loaded.Agents[0].Permissions)
	if assert.NotNil(t, loaded.Agents[1].Permissions) {
		assert.Equal(t, PermissionsPresetMinimal, loaded.Agents[1].Permissions.Preset)
	}
	if assert.NotNil(t, loaded.Agents[2].Permissions) {
		assert.Equal(t, PermissionsPresetFull, loaded.Agents[2].Permissions.Preset)
		assert.True(t, loaded.Agents[2].Permissions.CLIBuiltinTools)
	}
}

func TestNormalize_RestrictToolsKeepsEmptyRestriction(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{{
		Name:        "bot",
		Permissions: &PermissionsConfig{Preset: PermissionsPresetMinimal},
		Channels: []ChannelConfig{{AllowFrom: []AllowFromEntry{
			{From: "+1", RestrictTools: ToolRestriction{}},
			{From: "+2", RestrictTools: ToolRestriction{"auth_set"}},
			{From: "+3"},
		}}},
	}}}

	normalize(cfg)

	entries := cfg.Agents[0].Channels[0].AllowFrom
	assert.Equal(t, ToolRestriction{}, entries[0].RestrictTools)
	// Clamping every listed tool away leaves an empty restriction, not none.
	assert.Equal(t, ToolRestriction{}, entries[1].RestrictTools)
	assert.Nil(t, entries[2].RestrictTools)
}

func TestSave_RestrictToolsEmptyRoundTrips(t *testing.T) {
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	cfg := Default()
	cfg.Agents = []AgentConfig{{
		Name: "bot",
		Channels: []ChannelConfig{{Type: "signal", AllowFrom: []AllowFromEntry{
			{From: "*", RestrictTools: ToolRestriction{}},
			{From: "+1"},
		}}},
	}}
	require.NoError(t, Save(path, &cfg))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, 1, strings.Count(string(data), "restrict_tools: []"))

	loaded, err := Load(path)
	require.NoError(t, err)
	entries := loaded.Agents[0].Channels[0].AllowFrom
	assert.NotNil(t, entries[0].RestrictTools)
	assert.Empty(t, entries[0].RestrictTools)
	assert.Nil(t, entries[1].RestrictTools)
}

func TestAllowFromEntry_RestrictToolsJSON(t *testing.T) {
	var entry AllowFromEntry
	require.NoError(t, json.Unmarshal([]byte(`{"from":"*","restrict_tools":[]}`), &entry))
	assert.NotNil(t, entry.RestrictTools)
	out, err := json.Marshal(entry)
	require.NoError(t, err)
	assert.Contains(t, string(out), `"restrict_tools":[]`)

	out, err = json.Marshal(AllowFromEntry{From: "*"})
	require.NoError(t, err)
	assert.NotContains(t, string(out), "restrict_tools")
}

func TestIsToolAllowedByPreset_StandardAllowsAgentAndMemoryTools(t *testing.T) {
	assert.True(t, IsToolAllowedByPreset(PermissionsPresetStandard, "agent_file_write"))
	assert.True(t, IsToolAllowedByPreset(PermissionsPresetStandard, "memory_append"))
	assert.False(t, IsToolAllowedByPreset(PermissionsPresetStandard, "file_write"))
	assert.False(t, IsToolAllowedByPreset(PermissionsPresetStandard, "auth_set"))
}

func TestValidate_BrowserBinaryNotFound(t *testing.T) {
	cfg := &Config{Browser: BrowserConfig{Binary: "/nonexistent/path/to/chrome-xyz-notreal"}}
	issues := Validate(cfg, nil)
	assert.True(t, hasIssue(issues, "not found"))

}

func TestWatcher(t *testing.T) {
	t.Run("new watcher path", func(t *testing.T) {
		w := NewWatcher("custom.yaml")
		assert.Equal(t, "custom.yaml", w.path)

	})

	t.Run("onchange and reload", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")
		err := os.WriteFile(path, []byte("server:\n  port: 7000\n"), 0o600)
		assert.NoError(t, err)

		w := NewWatcher(path)
		got := make(chan int, 1)
		w.OnChange(func(cfg *Config) { got <- cfg.Server.Port })
		w.reload()

		select {
		case port := <-got:
			assert.Equal(t, 7000, port)
		case <-time.After(1 * time.Second):
			assert.FailNow(t, "timeout")
		}
	})

	t.Run("new watcher empty path uses default", func(t *testing.T) {
		w := NewWatcher("")
		assert.NotEqual(t, "", w.path)

	})

	t.Run("start stop", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")
		err := os.WriteFile(path, []byte("server:\n  port: 8000\n"), 0o600)
		assert.NoError(t, err)

		w := NewWatcher(path)
		done := make(chan error, 1)
		go func() { done <- w.Start() }()
		time.Sleep(50 * time.Millisecond)
		w.Stop()

		select {
		case err := <-done:
			assert.NoError(t, err)
		case <-time.After(2 * time.Second):
			assert.FailNow(t, "timeout")
		}
	})

	t.Run("start detects file write and debounces", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")
		err := os.WriteFile(path, []byte("server:\n  port: 9000\n"), 0o600)
		assert.NoError(t, err)

		w := NewWatcher(path)
		got := make(chan int, 2)
		w.OnChange(func(cfg *Config) { got <- cfg.Server.Port })

		done := make(chan error, 1)
		go func() { done <- w.Start() }()
		time.Sleep(50 * time.Millisecond)

		// Write to the file — watcher should debounce and reload.
		err = os.WriteFile(path, []byte("server:\n  port: 9001\n"), 0o600)
		assert.NoError(t, err)

		select {
		case port := <-got:
			assert.Equal(t, 9001, port)
		case <-time.After(2 * time.Second):
			assert.FailNow(t, "timeout")
		}

		w.Stop()
		assert.NoError(t, <-done)
	})
}

func TestServerAutoUpdateDefaultsOn(t *testing.T) {
	on, off := true, false

	assert.True(t, EffectiveServerAutoUpdate(nil))
	assert.True(t, EffectiveServerAutoUpdate(&Config{}), "unset means on")
	assert.True(t, EffectiveServerAutoUpdate(&Config{Server: ServerConfig{AutoUpdate: &on}}))
	assert.False(t, EffectiveServerAutoUpdate(&Config{Server: ServerConfig{AutoUpdate: &off}}))

	cfg := &Config{Server: ServerConfig{AutoUpdate: &on}}
	normalize(cfg)
	assert.Nil(t, cfg.Server.AutoUpdate, "the default is not written")

	cfg = &Config{Server: ServerConfig{AutoUpdate: &off}}
	normalize(cfg)
	assert.Equal(t, &off, cfg.Server.AutoUpdate, "an explicit off is kept")
}

func TestServerAutoUpdateFromYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "aviary.yaml")

	require.NoError(t, os.WriteFile(path, []byte("server:\n  port: 1234\n"), 0o600))
	cfg, err := Load(path)
	require.NoError(t, err)
	assert.True(t, EffectiveServerAutoUpdate(cfg), "a config without auto_update updates")

	require.NoError(t, os.WriteFile(path, []byte("server:\n  auto_update: false\n"), 0o600))
	cfg, err = Load(path)
	require.NoError(t, err)
	assert.False(t, EffectiveServerAutoUpdate(cfg), "auto_update: false stays off")

	require.NoError(t, Save(path, cfg))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "auto_update: false")
}

func TestCodingSkillsConfigKeepsOnlyNonDefaults(t *testing.T) {
	on, off := true, false

	assert.True(t, EffectiveCodingSkillsAutoUpdate(nil))
	assert.True(t, EffectiveCodingSkillsAutoUpdate(&Config{}))
	assert.True(t, EffectiveCodingSkillsInstallNewCLIs(&Config{}))
	assert.False(t, EffectiveCodingSkillsAutoUpdate(&Config{CodingSkills: &CodingSkillsConfig{AutoUpdate: &off}}))
	assert.False(t, EffectiveCodingSkillsInstallNewCLIs(&Config{CodingSkills: &CodingSkillsConfig{InstallNewCLIs: &off}}))

	cfg := &Config{CodingSkills: &CodingSkillsConfig{AutoUpdate: &on, InstallNewCLIs: &on}}
	normalize(cfg)
	assert.Nil(t, cfg.CodingSkills, "defaults are not written")

	cfg = &Config{CodingSkills: &CodingSkillsConfig{AutoUpdate: &on, InstallNewCLIs: &off}}
	normalize(cfg)
	require.NotNil(t, cfg.CodingSkills)
	assert.Nil(t, cfg.CodingSkills.AutoUpdate)
	assert.Equal(t, &off, cfg.CodingSkills.InstallNewCLIs)
}

func TestValidate_ProjectTask(t *testing.T) {
	valid := &Config{Agents: []AgentConfig{{Name: "bot", Model: Models("anthropic/claude-sonnet-4-5"), Tasks: []TaskConfig{{
		Name: "triage", Type: "project", Every: "1h", Project: "o/r", Model: Models("ollama/llama3"), Prompt: "Triage new issues",
	}}}}}
	for _, issue := range Validate(valid, nil) {
		assert.NotEqual(t, LevelError, issue.Level, issue.Message)
	}

	missing := &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{{Name: "triage", Type: "project", Every: "1h"}}}}}
	issues := Validate(missing, nil)
	assert.True(t, hasIssue(issues, "require the watched project"))
	assert.True(t, hasIssue(issues, "project tasks require non-empty prompt"))

	misplaced := &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{{Name: "t", Every: "1h", Prompt: "p", Project: "o/r"}}}}}
	assert.True(t, hasIssue(Validate(misplaced, nil), "project and model are only supported for project tasks"))

	// The model override is checked as any model is.
	badModel := &Config{Agents: []AgentConfig{{Name: "bot", Model: Models("ollama/llama3"), Tasks: []TaskConfig{{
		Name: "triage", Type: "project", Every: "1h", Project: "o/r", Model: Models("claude:opus"), Prompt: "p",
	}}}}}
	assert.True(t, hasIssue(Validate(badModel, nil), "expected format <provider>/<model-name>"))

	// A coding CLI only Code Loop jobs run on is fine for a project task.
	projectsCLI := &Config{Agents: []AgentConfig{{Name: "bot", Model: Models("ollama/llama3"), Tasks: []TaskConfig{{
		Name: "triage", Type: "project", Every: "1h", Project: "o/r", Model: Models("cli/cline/some-model"), Prompt: "p",
	}}}}}
	for _, issue := range Validate(projectsCLI, nil) {
		assert.NotContains(t, issue.Field, ".model", issue.Message)
	}
}

func TestMarkdownTask_LegacyKeysLoadAndSaveAsModel(t *testing.T) {
	for _, key := range []string{"cli", "run_agent"} {
		dir := t.TempDir()
		legacy := filepath.Join(dir, "triage.md")
		require.NoError(t, os.WriteFile(legacy, []byte("---\ntype: project\nproject: o/r\n"+key+": claude/opus\nevery: 1h\n---\n\nTriage new issues\n"), 0o600))

		task, err := LoadMarkdownTask(legacy)
		require.NoError(t, err)
		assert.Equal(t, "claude/opus", task.Model.String(), key)

		_, err = SaveMarkdownTask(dir, task)
		require.NoError(t, err)
		data, err := os.ReadFile(legacy)
		require.NoError(t, err)
		assert.Contains(t, string(data), "model: claude/opus", key)
		assert.NotContains(t, string(data), key+":", key)
	}
}

func TestTaskConfig_LegacyKeysLoadAndSaveAsModel(t *testing.T) {
	var cfg Config
	require.NoError(t, yaml.Unmarshal([]byte("agents:\n  - name: bot\n    tasks:\n      - name: triage\n        type: project\n        project: o/r\n        cli: codex\n        every: 1h\n        prompt: Triage\n"), &cfg))
	task := cfg.Agents[0].Tasks[0]
	assert.Equal(t, "cli/codex", task.Model.String())
	assert.Equal(t, "o/r", task.Project)
	assert.Equal(t, "Triage", task.Prompt)

	out, err := yaml.Marshal(task)
	require.NoError(t, err)
	assert.Contains(t, string(out), "model: cli/codex")
	assert.NotContains(t, string(out), "cli:")

	var fromRunAgent TaskConfig
	require.NoError(t, yaml.Unmarshal([]byte("name: t\nrun_agent: claude:opus\ncli: codex\n"), &fromRunAgent))
	assert.Equal(t, "cli/claude:opus", fromRunAgent.Model.String(), "run_agent wins over cli")
	out, err = yaml.Marshal(fromRunAgent)
	require.NoError(t, err)
	assert.NotContains(t, string(out), "run_agent")

	var current TaskConfig
	require.NoError(t, yaml.Unmarshal([]byte("name: t\nmodel: anthropic/claude-opus-4-5\nrun_agent: claude\ncli: codex\n"), &current))
	assert.Equal(t, "anthropic/claude-opus-4-5", current.Model.String(), "model wins over the legacy keys")
}

func TestProjectModelSpec(t *testing.T) {
	cfg := &Config{}
	spec, override, ok := ProjectModelSpec(cfg, "reviewer", "cli/claude/opus:high")
	assert.True(t, ok)
	assert.Equal(t, "claude/opus:high", spec)
	assert.Empty(t, override, "a cli/ model runs as its own spec")

	spec, override, ok = ProjectModelSpec(cfg, "reviewer", "claude/opus")
	assert.True(t, ok)
	assert.Equal(t, "claude/opus", spec)
	assert.Empty(t, override, "a <cli>/<model> model runs as its own spec")

	spec, override, ok = ProjectModelSpec(cfg, "reviewer", "anthropic/claude-opus-4-5")
	assert.True(t, ok)
	assert.Equal(t, "aviary/reviewer", spec)
	assert.Equal(t, "anthropic/claude-opus-4-5", override)

	_, _, ok = ProjectModelSpec(cfg, "", "anthropic/claude-opus-4-5")
	assert.False(t, ok, "a provider model needs an agent to run on")
}

func TestServerConfig_DisableTokenAuth(t *testing.T) {
	var cfg Config
	require.NoError(t, yaml.Unmarshal([]byte("server:\n  port: 16677\n"), &cfg))
	assert.False(t, cfg.Server.DisableTokenAuth, "token auth stays on when unset")

	require.NoError(t, yaml.Unmarshal([]byte("server:\n  external_access: true\n  disable_token_auth: true\n"), &cfg))
	assert.True(t, cfg.Server.DisableTokenAuth)

	out, err := yaml.Marshal(cfg.Server)
	require.NoError(t, err)
	assert.Contains(t, string(out), "disable_token_auth: true")

	out, err = yaml.Marshal(ServerConfig{})
	require.NoError(t, err)
	assert.NotContains(t, string(out), "disable_token_auth")
}

func TestProjectTaskPrecompileRoundTrips(t *testing.T) {
	dir := t.TempDir()
	on := true
	task := TaskConfig{
		Name: "stale", Type: "project", Project: "acme/app", Trigger: "daily", At: "09:00",
		Prompt: "Label stale issues", Precompile: &on, Compiled: "print(\"labeled\")\nprint(\"done\")", CompiledKey: "abc123",
	}
	path, err := SaveMarkdownTask(dir, task)
	require.NoError(t, err)
	loaded, err := LoadMarkdownTask(path)
	require.NoError(t, err)
	require.NotNil(t, loaded.Precompile)
	assert.True(t, *loaded.Precompile)
	assert.Equal(t, task.Compiled, loaded.Compiled)
	assert.Equal(t, "abc123", loaded.CompiledKey)
	assert.Equal(t, "Label stale issues", loaded.Prompt)

	cfg := &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{task}}}}
	assert.False(t, hasIssue(Validate(cfg, nil), "precompile"))
}

func TestValidate_PrecompileFollowsPrecompilesBesidePrompt(t *testing.T) {
	on := true
	channels := []ChannelConfig{{Type: "signal", ID: "signal-1", Name: "signal", URL: "http://localhost:8080", Primary: "+15555550100"}}
	tests := []struct {
		name  string
		task  TaskConfig
		valid bool
	}{
		{"scheduled prompt task", TaskConfig{Name: "report", Every: "1h", Prompt: "report", Precompile: &on, Compiled: "print(1)", CompiledKey: "k"}, true},
		{"explicit prompt type", TaskConfig{Name: "report", Type: "prompt", Every: "1h", Prompt: "report", Precompile: &on}, true},
		{"prompt workflow", TaskConfig{Name: "be-nice", Type: "prompt", Trigger: TriggerMessage, Channel: "signal", Match: "test *", Target: "reply", Prompt: "be nice", Precompile: &on}, true},
		{"project task", TaskConfig{Name: "triage", Type: "project", Every: "1h", Project: "o/r", Prompt: "triage", Precompile: &on}, true},
		{"script task", TaskConfig{Name: "lua", Type: "script", Every: "1h", Prompt: "print(1)", Precompile: &on}, false},
		{"script workflow", TaskConfig{Name: "lua", Type: "script", Trigger: TriggerMessage, Channel: "signal", Prompt: "print(1)", CompiledKey: "k"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.valid, tt.task.PrecompilesBesidePrompt())
			cfg := &Config{Agents: []AgentConfig{{Name: "bot", Channels: channels, Tasks: []TaskConfig{tt.task}}}}
			issues := Validate(cfg, nil)
			for _, issue := range issues {
				if !tt.valid {
					continue
				}
				assert.NotEqual(t, LevelError, issue.Level, "%s: %s", issue.Field, issue.Message)
			}
			if !tt.valid {
				assert.True(t, hasIssue(issues, "precompile, compiled and compiled_key only apply to prompt and project tasks"), "issues: %v", issues)
				assert.True(t, hasIssue(issues, "script tasks have no prompt to compile"), "issues: %v", issues)
			}
		})
	}
}

func TestProjectTaskNotifyOnFinish(t *testing.T) {
	task := TaskConfig{Name: "release", Type: "project", Project: "acme/app", Every: "5m", Prompt: "Release", NotifyOnFinish: TaskNotifyAlways}
	path, err := SaveMarkdownTask(t.TempDir(), task)
	require.NoError(t, err)
	loaded, err := LoadMarkdownTask(path)
	require.NoError(t, err)
	assert.Equal(t, TaskNotifyAlways, loaded.NotifyOnFinish)

	validate := func(task TaskConfig) []Issue {
		return Validate(&Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{task}}}}, nil)
	}
	for _, value := range []string{TaskNotifyInherit, TaskNotifyAlways, TaskNotifyNever} {
		task.NotifyOnFinish = value
		assert.False(t, hasIssue(validate(task), "notify_on_finish"), value)
	}
	task.NotifyOnFinish = "sometimes"
	assert.True(t, hasIssue(validate(task), `invalid notify_on_finish "sometimes"`))
	prompt := TaskConfig{Name: "digest", Every: "1h", Prompt: "digest", NotifyOnFinish: TaskNotifyNever}
	assert.True(t, hasIssue(validate(prompt), "notify_on_finish only applies to project tasks"))
}

func TestServerURL(t *testing.T) {
	t.Setenv("AVIARY_CONFIG_SERVER_NO_TLS", "")
	assert.Equal(t, "https://localhost:16677", ServerURL(ServerConfig{}))
	assert.Equal(t, "https://localhost:9443", ServerURL(ServerConfig{Port: 9443}))
	assert.Equal(t, "http://localhost:8080", ServerURL(ServerConfig{Port: 8080, NoTLS: true}))
	t.Setenv("AVIARY_CONFIG_SERVER_NO_TLS", "true")
	assert.Equal(t, "http://localhost:16677", ServerURL(ServerConfig{}))
}

func TestSetDefaultPath(t *testing.T) {
	t.Cleanup(func() { SetDefaultPath("") })
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())

	custom := filepath.Join(t.TempDir(), "watch.yaml")
	SetDefaultPath(custom)
	assert.Equal(t, custom, DefaultPath())

	cfg := Default()
	cfg.Server.Port = 4321
	require.NoError(t, Save("", &cfg), "an empty path saves to the custom default")
	loaded, err := Load(custom)
	require.NoError(t, err)
	assert.Equal(t, 4321, loaded.Server.Port)

	SetDefaultPath("")
	assert.Equal(t, filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "aviary", "aviary.yaml"), DefaultPath(), "empty path restores automatic resolution")
}

func TestBaseDir_PrefersExistingConfigFile(t *testing.T) {
	t.Setenv("AVIARY_CONFIG_BASE_DIR", "")
	xdg := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", xdg)
	dir := filepath.Join(xdg, "aviary")
	require.NoError(t, os.MkdirAll(dir, 0o750))

	require.NoError(t, os.WriteFile(filepath.Join(dir, "aviary.yml"), []byte("server:\n  port: 1\n"), 0o600))
	assert.Equal(t, dir, BaseDir(), "aviary.yml alone locates the base dir")

	require.NoError(t, os.WriteFile(filepath.Join(dir, "aviary.yaml"), []byte("server:\n  port: 1\n"), 0o600))
	assert.Equal(t, dir, BaseDir())
}

func TestLoad_AlternateYmlFilename(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "aviary.yml"), []byte("server:\n  port: 7001\n"), 0o600))

	cfg, err := Load(filepath.Join(dir, "aviary.yaml"))
	require.NoError(t, err)
	assert.Equal(t, 7001, cfg.Server.Port, "falls back to aviary.yml beside the missing aviary.yaml")

	require.NoError(t, os.WriteFile(filepath.Join(dir, "aviary.yml"), []byte("server: [\n"), 0o600))
	_, err = Load(filepath.Join(dir, "aviary.yaml"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "aviary.yml", "parse errors name the file actually read")
}

func TestLoad_MissingConfigIsEmpty(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "aviary.yaml"))
	require.NoError(t, err)
	assert.Equal(t, &Config{}, cfg)
}

func TestLoad_UnreadablePathErrors(t *testing.T) {
	// A directory where the config file should be cannot be read as a file.
	path := filepath.Join(t.TempDir(), "aviary.yaml")
	require.NoError(t, os.Mkdir(path, 0o750))
	_, err := Load(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "reading config")
}

func TestRestoreLatestBackup(t *testing.T) {
	t.Run("restores the newest backup", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "aviary.yaml")
		for _, port := range []int{5001, 5002} {
			cfg := Default()
			cfg.Server.Port = port
			require.NoError(t, Save(path, &cfg))
		}

		require.NoError(t, RestoreLatestBackup(path))
		cfg, err := Load(path)
		require.NoError(t, err)
		assert.Equal(t, 5001, cfg.Server.Port, "the config saved before the last save comes back")
	})

	t.Run("recreates a deleted config dir", func(t *testing.T) {
		root := t.TempDir()
		backupDir := filepath.Join(root, "cfg", "backups")
		require.NoError(t, os.MkdirAll(backupDir, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(backupDir, "aviary.yml.bak.1"), []byte("server:\n  port: 5003\n"), 0o600))

		path := filepath.Join(root, "cfg", "aviary.yaml")
		require.NoError(t, RestoreLatestBackup(path))
		cfg, err := Load(path)
		require.NoError(t, err)
		assert.Equal(t, 5003, cfg.Server.Port)
	})

	t.Run("missing backup", func(t *testing.T) {
		err := RestoreLatestBackup(filepath.Join(t.TempDir(), "aviary.yaml"))
		require.Error(t, err)
		assert.Equal(t, "latest config backup not found", err.Error())
	})

	t.Run("empty path uses the default path", func(t *testing.T) {
		t.Cleanup(func() { SetDefaultPath("") })
		path := filepath.Join(t.TempDir(), "aviary.yaml")
		SetDefaultPath(path)
		for _, port := range []int{5004, 5005} {
			cfg := Default()
			cfg.Server.Port = port
			require.NoError(t, Save(path, &cfg))
		}
		require.NoError(t, RestoreLatestBackup(""))
		cfg, err := Load(path)
		require.NoError(t, err)
		assert.Equal(t, 5004, cfg.Server.Port)
	})
}

// issueMessages returns the messages of every issue reported for field.
func issueMessages(issues []Issue, field string) []string {
	var out []string
	for _, iss := range issues {
		if iss.Field == field {
			out = append(out, iss.Message)
		}
	}
	return out
}

func TestValidate_ServerTLS(t *testing.T) {
	dir := t.TempDir()
	cert := filepath.Join(dir, "cert.pem")
	key := filepath.Join(dir, "key.pem")
	require.NoError(t, os.WriteFile(cert, []byte("cert"), 0o600))
	require.NoError(t, os.WriteFile(key, []byte("key"), 0o600))

	t.Run("readable cert and key", func(t *testing.T) {
		issues := Validate(&Config{Server: ServerConfig{TLS: &TLSConfig{Cert: cert, Key: key}}}, nil)
		assert.Empty(t, issueMessages(issues, "server.tls"))
		assert.Empty(t, issueMessages(issues, "server.tls.cert"))
		assert.Empty(t, issueMessages(issues, "server.tls.key"))
	})

	t.Run("cert without key", func(t *testing.T) {
		issues := Validate(&Config{Server: ServerConfig{TLS: &TLSConfig{Cert: cert}}}, nil)
		msgs := issueMessages(issues, "server.tls")
		require.Len(t, msgs, 1)
		assert.Contains(t, msgs[0], "cert set: true, key set: false")
	})

	t.Run("missing files", func(t *testing.T) {
		missingCert := filepath.Join(dir, "nope-cert.pem")
		missingKey := filepath.Join(dir, "nope-key.pem")
		issues := Validate(&Config{Server: ServerConfig{TLS: &TLSConfig{Cert: missingCert, Key: missingKey}}}, nil)
		assert.Empty(t, issueMessages(issues, "server.tls"))
		require.Len(t, issueMessages(issues, "server.tls.cert"), 1)
		assert.Contains(t, issueMessages(issues, "server.tls.cert")[0], "cannot read certificate file")
		require.Len(t, issueMessages(issues, "server.tls.key"), 1)
		assert.Contains(t, issueMessages(issues, "server.tls.key")[0], "cannot read key file")
	})
}

// setTestHome points the user's home directory at a temp dir and returns it.
func setTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func TestExpandHomePath(t *testing.T) {
	home := setTestHome(t)
	assert.Equal(t, home, ExpandHomePath("~"))
	assert.Equal(t, filepath.Join(home, "certs", "mk.pem"), ExpandHomePath("~/certs/mk.pem"))
	assert.Equal(t, "~other/mk.pem", ExpandHomePath("~other/mk.pem"))
	assert.Equal(t, "certs/mk.pem", ExpandHomePath("certs/mk.pem"))
	assert.Equal(t, "", ExpandHomePath(""))
}

func TestEffectiveServerTLSExpandsHome(t *testing.T) {
	home := setTestHome(t)
	for _, k := range []string{"AVIARY_CONFIG_SERVER_TLS_CERT", "AVIARY_CONFIG_SERVER_TLS_KEY"} {
		t.Setenv(k, "")
	}
	got := EffectiveServerTLS(ServerConfig{TLS: &TLSConfig{Cert: "~/mk.pem", Key: "~/mk-key.pem"}})
	assert.Equal(t, filepath.Join(home, "mk.pem"), got.Cert)
	assert.Equal(t, filepath.Join(home, "mk-key.pem"), got.Key)

	t.Setenv("AVIARY_CONFIG_SERVER_TLS_CERT", "~/env.pem")
	t.Setenv("AVIARY_CONFIG_SERVER_TLS_KEY", "~/env-key.pem")
	got = EffectiveServerTLS(ServerConfig{})
	assert.Equal(t, filepath.Join(home, "env.pem"), got.Cert)
	assert.Equal(t, filepath.Join(home, "env-key.pem"), got.Key)
}

func TestValidate_ServerTLSExpandsHome(t *testing.T) {
	clearTLSEnv(t)
	home := setTestHome(t)
	cert, key := testcert.Write(t, t.TempDir(), "cert", testcert.Options{DNSNames: []string{"localhost"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(365 * 24 * time.Hour)})
	require.NoError(t, os.Rename(cert, filepath.Join(home, "mk.pem")))
	require.NoError(t, os.Rename(key, filepath.Join(home, "mk-key.pem")))

	issues := Validate(&Config{Server: ServerConfig{TLS: &TLSConfig{Cert: "~/mk.pem", Key: "~/mk-key.pem"}}}, nil)
	assert.Empty(t, issueMessages(issues, "server.tls"))
	assert.Empty(t, issueMessages(issues, "server.tls.cert"))
	assert.Empty(t, issueMessages(issues, "server.tls.key"))
}

func TestValidate_ServerDurations(t *testing.T) {
	valid := Validate(&Config{Server: ServerConfig{RestartCallGrace: "10s", RestartCallMaxWait: "1m", FailedTaskTimeout: "2h"}}, nil)
	for _, field := range []string{"server.restart_call_grace", "server.restart_call_max_wait", "server.failed_task_timeout"} {
		assert.Empty(t, issueMessages(valid, field), field)
	}

	invalid := Validate(&Config{Server: ServerConfig{RestartCallGrace: "soon", RestartCallMaxWait: "0s", FailedTaskTimeout: "eventually"}}, nil)
	assert.Equal(t, []string{`invalid duration "soon": time: invalid duration "soon"`}, issueMessages(invalid, "server.restart_call_grace"))
	assert.Equal(t, []string{"restart_call_max_wait must be a positive duration"}, issueMessages(invalid, "server.restart_call_max_wait"))
	require.Len(t, issueMessages(invalid, "server.failed_task_timeout"), 1)
	assert.Contains(t, issueMessages(invalid, "server.failed_task_timeout")[0], `invalid duration "eventually"`)

	negative := Validate(&Config{Server: ServerConfig{FailedTaskTimeout: "-1h"}}, nil)
	assert.Equal(t, []string{"failed_task_timeout must be a positive duration"}, issueMessages(negative, "server.failed_task_timeout"))
}

func TestValidate_AgentNameAndPermissions(t *testing.T) {
	issues := Validate(&Config{Agents: []AgentConfig{{Name: "team/bot", Model: Models("anthropic/claude-opus-4-5")}}}, nil)
	msgs := issueMessages(issues, "agents[0].name")
	require.Len(t, msgs, 1)
	assert.Contains(t, msgs[0], "must not contain '/'")

	standard := Validate(&Config{Agents: []AgentConfig{{Name: "bot", Permissions: &PermissionsConfig{Preset: PermissionsPresetStandard, CLIBuiltinTools: true}}}}, nil)
	assert.Equal(t, []string{"cli_builtin_tools requires the full permissions preset"}, issueMessages(standard, "agents[0].permissions.cli_builtin_tools"))

	full := Validate(&Config{Agents: []AgentConfig{{Name: "bot", Permissions: &PermissionsConfig{Preset: PermissionsPresetFull, CLIBuiltinTools: true}}}}, nil)
	assert.Empty(t, issueMessages(full, "agents[0].permissions.cli_builtin_tools"))
}

func TestValidate_DuplicateChannelID(t *testing.T) {
	cfg := &Config{Agents: []AgentConfig{{Name: "bot", Channels: []ChannelConfig{
		{Type: "slack", ID: "C1", Name: "one"},
		{Type: "slack", ID: " C1 ", Name: "two"},
		{Type: "discord", ID: "C1", Name: "three"},
	}}}}
	issues := Validate(cfg, nil)
	assert.Len(t, issueMessages(issues, "agents[0].channels[1].id"), 1, "same type and id collide")
	assert.Empty(t, issueMessages(issues, "agents[0].channels[2].id"), "the same id on another type is distinct")
}

func TestValidate_TaskIdleTimeout(t *testing.T) {
	task := func(idle string) *Config {
		return &Config{Agents: []AgentConfig{{Name: "bot", Tasks: []TaskConfig{{Name: "t", Schedule: "*/5 * * * *", Prompt: "p", IdleTimeout: idle}}}}}
	}
	const field = "agents[0].tasks[0].idle_timeout"
	assert.Empty(t, issueMessages(Validate(task("0"), nil), field), "0 disables the timeout")
	assert.Empty(t, issueMessages(Validate(task("10m"), nil), field))
	require.Len(t, issueMessages(Validate(task("whenever"), nil), field), 1)
	assert.Contains(t, issueMessages(Validate(task("whenever"), nil), field)[0], `invalid duration "whenever"`)
	assert.Equal(t, []string{"idle_timeout must not be negative"}, issueMessages(Validate(task("-1m"), nil), field))
}

func TestValidate_SchedulerFloatConcurrency(t *testing.T) {
	for _, issue := range Validate(&Config{Scheduler: SchedulerConfig{Concurrency: float64(3)}}, nil) {
		assert.NotEqual(t, "scheduler.concurrency", issue.Field, issue.Message)
	}
	assert.True(t, hasIssue(Validate(&Config{Scheduler: SchedulerConfig{Concurrency: 2.5}}, nil), "not a whole number"))
	assert.True(t, hasIssue(Validate(&Config{Scheduler: SchedulerConfig{Concurrency: float64(-2)}}, nil), "not positive"))
}

func TestSchedulerConfig_UnmarshalJSONConcurrency(t *testing.T) {
	var cfg Config
	require.NoError(t, json.Unmarshal([]byte(`{"scheduler":{"concurrency":3,"precompute_tasks":false}}`), &cfg))
	assert.Equal(t, 3, cfg.Scheduler.Concurrency)
	require.NotNil(t, cfg.Scheduler.PrecomputeTasks)
	assert.False(t, *cfg.Scheduler.PrecomputeTasks)
	for _, issue := range Validate(&cfg, nil) {
		assert.NotEqual(t, "scheduler.concurrency", issue.Field, issue.Message)
	}

	var auto SchedulerConfig
	require.NoError(t, json.Unmarshal([]byte(`{"concurrency":"auto"}`), &auto))
	assert.Equal(t, "auto", auto.Concurrency)

	var frac SchedulerConfig
	require.NoError(t, json.Unmarshal([]byte(`{"concurrency":2.5}`), &frac))
	assert.Equal(t, 2.5, frac.Concurrency)

	var bad SchedulerConfig
	require.Error(t, json.Unmarshal([]byte(`{"concurrency":[1]`), &bad))

	dir := t.TempDir()
	path := filepath.Join(dir, "aviary.yaml")
	require.NoError(t, Save(path, &cfg))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "concurrency: 3\n")
}

func TestSchedulerConfigWorkers(t *testing.T) {
	for _, tc := range []struct {
		value any
		want  int
	}{
		{nil, 0},
		{"auto", 0},
		{"", 0},
		{"3", 0},
		{0, 0},
		{-2, 0},
		{4, 4},
		{int64(6), 6},
		{float64(2), 2},
		{2.5, 0},
		{float64(-1), 0},
	} {
		assert.Equal(t, tc.want, SchedulerConfig{Concurrency: tc.value}.Workers(), "%#v", tc.value)
	}

	var cfg Config
	require.NoError(t, yaml.Unmarshal([]byte("scheduler:\n  concurrency: 1\n"), &cfg))
	assert.Equal(t, 1, cfg.Scheduler.Workers())
}
