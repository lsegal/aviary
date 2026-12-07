package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"

	"github.com/lsegal/aviary/internal/domain"
	"github.com/lsegal/aviary/internal/testenv/fakemodel"
)

// End-to-end tests for `aviary config move-task-to-file` and
// `aviary config convert-task-to-script`, run as separate processes against a
// real `aviary serve` (see auth_token_e2e_test.go). Each test reads the
// resulting aviary.yaml and tasks/*.md from disk.

// taskConfigEnv is a cliEnv with a running server.
type taskConfigEnv struct {
	*cliEnv
}

// newTaskConfigEnv starts a server whose aviary.yaml has extra after a fake
// model provider. Agents in extra use the model vllm/test. The model returns
// no task summaries: the server saves those in the background, which would
// change aviary.yaml while a test compares it.
func newTaskConfigEnv(t *testing.T, extra string) *taskConfigEnv {
	t.Helper()
	echo := fakemodel.Echo("pong: ")
	modelURL := fakemodel.New(func(r fakemodel.Request) fakemodel.Response {
		if strings.Contains(r.Body, "You summarize the instructions of a scheduled AI agent task") {
			return fakemodel.Response{}
		}
		return echo(r)
	}).Serve(t)
	e := newCLIEnv(t)
	e.writeConfig(t, fmt.Sprintf("models:\n  providers:\n    vllm:\n      base_uri: %s/v1\n%s", modelURL, extra))
	e.startServer(t)
	return &taskConfigEnv{cliEnv: e}
}

func (e *cliEnv) configPath() string { return filepath.Join(e.dataDir(), "aviary.yaml") }

func (e *cliEnv) taskFilePath(agent, stem string) string {
	return filepath.Join(e.dataDir(), "agents", agent, "tasks", stem+".md")
}

// readConfigText returns aviary.yaml as written.
func (e *cliEnv) readConfigText(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(e.configPath())
	require.NoError(t, err)
	return string(data)
}

// yamlTask is the part of a task definition these tests check.
type yamlTask struct {
	Name       string `yaml:"name"`
	Type       string `yaml:"type"`
	Schedule   string `yaml:"schedule"`
	Prompt     string `yaml:"prompt"`
	Precompile *bool  `yaml:"precompile"`
}

// inlineTasks returns the tasks aviary.yaml defines inline for agent.
func (e *cliEnv) inlineTasks(t *testing.T, agent string) []yamlTask {
	t.Helper()
	var cfg struct {
		Agents []struct {
			Name  string     `yaml:"name"`
			Tasks []yamlTask `yaml:"tasks"`
		} `yaml:"agents"`
	}
	require.NoError(t, yaml.Unmarshal([]byte(e.readConfigText(t)), &cfg))
	for _, a := range cfg.Agents {
		if a.Name == agent {
			return a.Tasks
		}
	}
	t.Fatalf("agent %q not in aviary.yaml:\n%s", agent, e.readConfigText(t))
	return nil
}

// inlineTask returns agent's inline task name, or nil when aviary.yaml does
// not define it.
func (e *cliEnv) inlineTask(t *testing.T, agent, name string) *yamlTask {
	t.Helper()
	for _, task := range e.inlineTasks(t, agent) {
		if task.Name == name {
			return &task
		}
	}
	return nil
}

// fileTask is a parsed tasks/*.md file: its frontmatter and its body, the
// prompt.
type fileTask struct {
	yamlTask
	raw string
}

// readTaskFile parses agent's tasks/<stem>.md.
func (e *cliEnv) readTaskFile(t *testing.T, agent, stem string) fileTask {
	t.Helper()
	data, err := os.ReadFile(e.taskFilePath(agent, stem))
	require.NoError(t, err, "reading task file %s.md", stem)
	raw := strings.ReplaceAll(string(data), "\r\n", "\n")
	rest, ok := strings.CutPrefix(raw, "---\n")
	require.True(t, ok, "task file %s.md has no frontmatter:\n%s", stem, raw)
	front, body, ok := strings.Cut(rest, "---\n")
	require.True(t, ok, "task file %s.md has unterminated frontmatter:\n%s", stem, raw)
	ft := fileTask{raw: raw}
	require.NoError(t, yaml.Unmarshal([]byte(front), &ft.yamlTask), raw)
	if ft.Name == "" {
		ft.Name = stem
	}
	ft.Prompt = strings.TrimSpace(body)
	return ft
}

// listTasks is `aviary task list --json`.
func (e *cliEnv) listTasks(t *testing.T) []domain.ScheduledTask {
	t.Helper()
	res := e.mustRun(t, "task", "list", "--json")
	var tasks []domain.ScheduledTask
	require.NoError(t, json.Unmarshal([]byte(res.stdout), &tasks), res.String())
	return tasks
}

// listedTask returns the listed task with id agent/name, or nil.
func (e *cliEnv) listedTask(t *testing.T, id string) *domain.ScheduledTask {
	t.Helper()
	for _, task := range e.listTasks(t) {
		if task.ID == id {
			return &task
		}
	}
	return nil
}

// eventuallyListed waits until the listed task with id satisfies ok, so a
// server that reloads task files in the background has time to see an edit.
func (e *cliEnv) eventuallyListed(t *testing.T, id, want string, ok func(*domain.ScheduledTask) bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		task := e.listedTask(t, id)
		if ok(task) {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("task list never showed %s %s; last listing: %+v", id, want, task)
		}
		time.Sleep(250 * time.Millisecond)
	}
}

// requireMoved requires agent's task name to be gone from aviary.yaml and to
// live in tasks/<stem>.md with schedule and prompt.
func (e *cliEnv) requireMoved(t *testing.T, agent, name, stem, schedule, prompt string) {
	t.Helper()
	assert.Nil(t, e.inlineTask(t, agent, name), "task %q is still inline in aviary.yaml:\n%s", name, e.readConfigText(t))
	ft := e.readTaskFile(t, agent, stem)
	assert.Equal(t, name, ft.Name, ft.raw)
	assert.Equal(t, schedule, ft.Schedule, ft.raw)
	assert.Equal(t, prompt, ft.Prompt, ft.raw)
}

const twoInlineTasks = `agents:
  - name: bot
    model: vllm/test
    tasks:
      - name: mytask
        schedule: "0 11 * * *"
        prompt: say hi
      - name: other
        schedule: "0 13 * * *"
        prompt: say bye
`

// TestConfigTaskE2E_MoveOne covers a single move: the task leaves aviary.yaml
// and its file holds its schedule and prompt, while the task not moved stays
// inline.
func TestConfigTaskE2E_MoveOne(t *testing.T) {
	e := newTaskConfigEnv(t, twoInlineTasks)

	res := e.mustRun(t, "config", "move-task-to-file", "bot", "mytask")
	assert.Contains(t, res.stdout, "mytask.md")

	e.requireMoved(t, "bot", "mytask", "mytask", "0 11 * * *", "say hi")
	other := e.inlineTask(t, "bot", "other")
	require.NotNil(t, other, e.readConfigText(t))
	assert.Equal(t, "0 13 * * *", other.Schedule)
	assert.Equal(t, "say bye", other.Prompt)
	listed := e.listedTask(t, "bot/mytask")
	require.NotNil(t, listed)
	assert.Equal(t, "0 11 * * *", listed.Schedule)
}

// TestConfigTaskE2E_SequentialMoves covers #2337: the second move must not
// write the first moved task back into aviary.yaml.
func TestConfigTaskE2E_SequentialMoves(t *testing.T) {
	e := newTaskConfigEnv(t, twoInlineTasks)

	e.mustRun(t, "config", "move-task-to-file", "bot", "mytask")
	e.mustRun(t, "config", "move-task-to-file", "bot", "other")

	assert.Empty(t, e.inlineTasks(t, "bot"), e.readConfigText(t))
	e.requireMoved(t, "bot", "mytask", "mytask", "0 11 * * *", "say hi")
	e.requireMoved(t, "bot", "other", "other", "0 13 * * *", "say bye")
}

// reloadSettle outlasts the config watcher's debounce, so the reload that a
// command's own aviary.yaml write starts is over before a test edits a task
// file, and only the task-file watch can pick the edit up.
const reloadSettle = 2 * time.Second

// editTaskSchedule rewrites the schedule in agent's tasks/<stem>.md while the
// server runs; the config watcher reloads the task file without a restart.
func (e *taskConfigEnv) editTaskSchedule(t *testing.T, agent, stem, from, to string) {
	t.Helper()
	time.Sleep(reloadSettle)
	path := e.taskFilePath(agent, stem)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	edited := strings.Replace(string(data), from, to, 1)
	require.NotEqual(t, string(data), edited, "schedule %q not found in %s:\n%s", from, path, data)
	require.NoError(t, os.WriteFile(path, []byte(edited), 0o600))
}

// TestConfigTaskE2E_FileEditAfterMove covers editing a moved task's file:
// `task list` shows the schedule from the file.
func TestConfigTaskE2E_FileEditAfterMove(t *testing.T) {
	e := newTaskConfigEnv(t, twoInlineTasks)
	e.mustRun(t, "config", "move-task-to-file", "bot", "mytask")

	e.editTaskSchedule(t, "bot", "mytask", "0 11 * * *", "30 7 * * *")

	e.eventuallyListed(t, "bot/mytask", "with schedule 30 7 * * *", func(task *domain.ScheduledTask) bool {
		return task != nil && task.Schedule == "30 7 * * *"
	})
	assert.Nil(t, e.inlineTask(t, "bot", "mytask"), e.readConfigText(t))
}

// TestConfigTaskE2E_FileEditAfterSequentialMoves covers #2337: after a second
// move, the first task's file is still the definition that counts.
func TestConfigTaskE2E_FileEditAfterSequentialMoves(t *testing.T) {
	e := newTaskConfigEnv(t, twoInlineTasks)
	e.mustRun(t, "config", "move-task-to-file", "bot", "mytask")
	e.mustRun(t, "config", "move-task-to-file", "bot", "other")

	e.editTaskSchedule(t, "bot", "mytask", "0 11 * * *", "30 7 * * *")

	e.eventuallyListed(t, "bot/mytask", "with schedule 30 7 * * *", func(task *domain.ScheduledTask) bool {
		return task != nil && task.Schedule == "30 7 * * *"
	})
}

// requireRemoved runs `task rm agent/name` and requires the task to be gone
// from its file, aviary.yaml and the task list.
func (e *cliEnv) requireRemoved(t *testing.T, agent, name, stem string) {
	t.Helper()
	e.mustRun(t, "task", "rm", agent+"/"+name)
	_, err := os.Stat(e.taskFilePath(agent, stem))
	assert.True(t, os.IsNotExist(err), "task file %s.md still exists after task rm (err %v)", stem, err)
	assert.Nil(t, e.inlineTask(t, agent, name), "task rm left %q inline in aviary.yaml:\n%s", name, e.readConfigText(t))
	e.eventuallyListed(t, agent+"/"+name, "removed", func(task *domain.ScheduledTask) bool { return task == nil })
}

// TestConfigTaskE2E_RemoveAfterMove covers `task rm` on a moved task.
func TestConfigTaskE2E_RemoveAfterMove(t *testing.T) {
	e := newTaskConfigEnv(t, twoInlineTasks)
	e.mustRun(t, "config", "move-task-to-file", "bot", "mytask")

	e.requireRemoved(t, "bot", "mytask", "mytask")

	other := e.inlineTask(t, "bot", "other")
	require.NotNil(t, other, "task rm removed the wrong task:\n%s", e.readConfigText(t))
	assert.Equal(t, "say bye", other.Prompt)
}

// TestConfigTaskE2E_RemoveAfterSequentialMoves covers #2337: after a second
// move, `task rm` on the first task leaves no inline copy to keep it listed.
func TestConfigTaskE2E_RemoveAfterSequentialMoves(t *testing.T) {
	e := newTaskConfigEnv(t, twoInlineTasks)
	e.mustRun(t, "config", "move-task-to-file", "bot", "mytask")
	e.mustRun(t, "config", "move-task-to-file", "bot", "other")

	e.requireRemoved(t, "bot", "mytask", "mytask")
}

// TestConfigTaskE2E_FileRemovedWhileRunning covers #2378: deleting a moved
// task's file while the server runs drops the task from the task list.
func TestConfigTaskE2E_FileRemovedWhileRunning(t *testing.T) {
	e := newTaskConfigEnv(t, twoInlineTasks)
	e.mustRun(t, "config", "move-task-to-file", "bot", "mytask")
	time.Sleep(reloadSettle)

	require.NoError(t, os.Remove(e.taskFilePath("bot", "mytask")))

	e.eventuallyListed(t, "bot/mytask", "removed", func(task *domain.ScheduledTask) bool { return task == nil })
	assert.NotNil(t, e.listedTask(t, "bot/other"), "removing one task file dropped the other task")
}

// TestConfigTaskE2E_MoveSlugCollision covers #2338: a second task whose name
// slugs to the same file must not overwrite the first task's file.
func TestConfigTaskE2E_MoveSlugCollision(t *testing.T) {
	e := newTaskConfigEnv(t, `agents:
  - name: bot
    model: vllm/test
    tasks:
      - name: Daily Report
        schedule: "0 9 * * *"
        prompt: say hi
      - name: daily report
        schedule: "0 10 * * *"
        prompt: say bye
`)
	e.mustRun(t, "config", "move-task-to-file", "bot", "Daily Report")
	first, err := os.ReadFile(e.taskFilePath("bot", "daily-report"))
	require.NoError(t, err)

	res := e.run(t, "config", "move-task-to-file", "bot", "daily report")

	got, err := os.ReadFile(e.taskFilePath("bot", "daily-report"))
	require.NoError(t, err)
	assert.Equal(t, string(first), string(got), "the second move overwrote the first task's file\n%s", res)
	ft := e.readTaskFile(t, "bot", "daily-report")
	assert.Equal(t, "Daily Report", ft.Name)
	assert.Equal(t, "0 9 * * *", ft.Schedule)
	assert.Equal(t, "say hi", ft.Prompt)

	second := e.inlineTask(t, "bot", "daily report")
	if res.code != 0 {
		// Refused: the second task stays inline, unchanged.
		require.NotNil(t, second, "a refused move dropped the task from aviary.yaml\n%s", res)
		assert.Equal(t, "0 10 * * *", second.Schedule)
		assert.Equal(t, "say bye", second.Prompt)
		return
	}
	// Moved to a unique file: it is gone from aviary.yaml and listed with
	// its own schedule.
	assert.Nil(t, second, e.readConfigText(t))
	listed := e.listedTask(t, "bot/daily report")
	require.NotNil(t, listed, "the second task is no longer listed\n%s", res)
	assert.Equal(t, "0 10 * * *", listed.Schedule)
	assert.Equal(t, "say bye", listed.Prompt)
}

// TestConfigTaskE2E_MoveKeepsComments covers #2338: comments in aviary.yaml
// survive a move.
func TestConfigTaskE2E_MoveKeepsComments(t *testing.T) {
	e := newTaskConfigEnv(t, `# top comment: keep me
agents:
  - name: bot
    model: vllm/test
    # tasks comment: keep me
    tasks:
      - name: mytask
        schedule: "0 11 * * *"
        prompt: say hi
      # inner comment: keep me
      - name: other
        schedule: "0 13 * * *" # schedule comment: keep me
        prompt: say bye
`)
	e.mustRun(t, "config", "move-task-to-file", "bot", "mytask")

	cfg := e.readConfigText(t)
	for _, comment := range []string{"# top comment: keep me", "# tasks comment: keep me", "# inner comment: keep me", "# schedule comment: keep me"} {
		assert.Contains(t, cfg, comment)
	}
	e.requireMoved(t, "bot", "mytask", "mytask", "0 11 * * *", "say hi")
	assert.NotNil(t, e.inlineTask(t, "bot", "other"), cfg)
}

// TestConfigTaskE2E_Errors covers the commands' error paths: each exits 1 with
// a message naming the problem and leaves aviary.yaml as it was.
func TestConfigTaskE2E_Errors(t *testing.T) {
	e := newTaskConfigEnv(t, `agents:
  - name: bot
    model: vllm/test
    tasks:
      - name: inline
        schedule: "0 11 * * *"
        prompt: say hi
      - name: scr
        type: script
        schedule: "0 13 * * *"
        prompt: "print('hi')"
  - name: helper
    model: vllm/test
`)
	e.mustRun(t, "config", "move-task-to-file", "bot", "inline")
	before := e.readConfigText(t)
	movedFile, err := os.ReadFile(e.taskFilePath("bot", "inline"))
	require.NoError(t, err)

	for _, tc := range []struct {
		name string
		args []string
		want []string
	}{
		{"already a file", []string{"config", "move-task-to-file", "bot", "inline"}, []string{"already defined as a file"}},
		{"ambiguous agent on move", []string{"config", "move-task-to-file", "scr"}, []string{"bot", "helper"}},
		{"ambiguous agent on convert", []string{"config", "convert-task-to-script", "scr"}, []string{"bot", "helper"}},
		{"script task", []string{"config", "convert-task-to-script", "bot", "scr"}, []string{"no prompt to compile"}},
		{"unknown agent on convert", []string{"config", "convert-task-to-script", "ghost", "mytask"}, []string{`agent "ghost" not found`}},
		{"unknown task on convert", []string{"config", "convert-task-to-script", "bot", "nope"}, []string{`task "nope" not found`}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := e.run(t, tc.args...)
			assert.Equal(t, 1, res.code, res.String())
			for _, want := range tc.want {
				assert.Contains(t, res.stderr, want, res.String())
			}
			assert.Equal(t, before, e.readConfigText(t), "aviary %v changed aviary.yaml", tc.args)
		})
	}

	got, err := os.ReadFile(e.taskFilePath("bot", "inline"))
	require.NoError(t, err)
	assert.Equal(t, string(movedFile), string(got), "a failed command changed the moved task's file")
	scr := e.inlineTask(t, "bot", "scr")
	require.NotNil(t, scr)
	assert.Equal(t, "script", scr.Type)
	assert.Nil(t, scr.Precompile)
}

// TestConfigTaskE2E_ConvertKeepsTaskInPlace covers convert-task-to-script: a
// file task gets precompile in its .md and nothing in aviary.yaml, and an
// inline task gets it in aviary.yaml only.
func TestConfigTaskE2E_ConvertKeepsTaskInPlace(t *testing.T) {
	e := newTaskConfigEnv(t, twoInlineTasks)
	e.mustRun(t, "config", "move-task-to-file", "bot", "mytask")

	t.Run("file task", func(t *testing.T) {
		e.mustRun(t, "config", "convert-task-to-script", "bot", "mytask")

		ft := e.readTaskFile(t, "bot", "mytask")
		require.NotNil(t, ft.Precompile, ft.raw)
		assert.True(t, *ft.Precompile, ft.raw)
		assert.Equal(t, "0 11 * * *", ft.Schedule, ft.raw)
		assert.Equal(t, "say hi", ft.Prompt, ft.raw)
		assert.Empty(t, ft.Type, "the task's type changed:\n%s", ft.raw)
		assert.Nil(t, e.inlineTask(t, "bot", "mytask"), "converting a file task added it to aviary.yaml:\n%s", e.readConfigText(t))
	})

	t.Run("inline task", func(t *testing.T) {
		e.mustRun(t, "config", "convert-task-to-script", "bot", "other")

		other := e.inlineTask(t, "bot", "other")
		require.NotNil(t, other, e.readConfigText(t))
		require.NotNil(t, other.Precompile, e.readConfigText(t))
		assert.True(t, *other.Precompile)
		assert.Equal(t, "0 13 * * *", other.Schedule)
		assert.Equal(t, "say bye", other.Prompt)
		assert.Empty(t, other.Type)
		_, err := os.Stat(e.taskFilePath("bot", "other"))
		assert.True(t, os.IsNotExist(err), "converting an inline task wrote a task file (err %v)", err)
	})
}
