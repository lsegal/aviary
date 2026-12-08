package mcp

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/lsegal/aviary/internal/cliagent"
	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/models"
)

// Task prompt summaries (#1691): a prompt, project or workflow task's page
// and lists say what it does with a one-to-two-line summary of its prompt.
// The summary is generated once, by the cheapest model the agent's provider
// offers, when the prompt is saved or changed, and stored with the task with
// the key of the prompt it summarizes (see config.TaskSummaryKey). Viewing a
// task never calls a model; until a summary exists the pages show the start
// of the prompt instead.

const (
	taskSummaryMaxRunes  = 240
	taskSummaryPromptCap = 8000
	taskSummaryTimeout   = 60 * time.Second
	// taskSummaryRetryAfter is how long a summary that failed to generate
	// waits before a later config reload tries it again.
	taskSummaryRetryAfter = 10 * time.Minute
	taskSummarySystem     = "You summarize the instructions of a scheduled AI agent task for a dashboard. " +
		"Reply with one or two short plain-language sentences, at most 200 characters, that say what the task does, " +
		"starting with a verb (for example: \"Finds codecs zvidlib can't decode yet and adds support for them, with tests\"). " +
		"No preamble, no quotes, no markdown, no lists."
)

// taskSummariesEnabled turns generation on. The server enables it; tests that
// save tasks leave it off so they never reach a model.
var taskSummariesEnabled atomic.Bool

// EnableTaskSummaries turns task prompt summary generation on or off.
func EnableTaskSummaries(on bool) { taskSummariesEnabled.Store(on) }

// taskSummaryGenerator asks a model for a summary of a task's prompt. Tests
// replace it.
var taskSummaryGenerator = generateTaskSummary

// taskSummaryProvider returns the provider generateTaskSummary completes
// with. Tests replace it.
var taskSummaryProvider = compileTaskProvider

var (
	// summarizingTasks holds the agent/task/key summaries being generated,
	// so reloads while one is in flight do not start another.
	summarizingTasks sync.Map
	// failedTaskSummaries maps agent/task/key to when generating it last
	// failed, so a failing model is not called on every reload.
	failedTaskSummaries sync.Map
	// backgroundSummaries tracks generations, so tests can wait for them.
	backgroundSummaries sync.WaitGroup
)

// SummarizeTasksInBackground generates a summary for every task in cfg whose
// prompt has none or changed since its summary was written. It returns at
// once; each summary is generated and saved in the background.
func SummarizeTasksInBackground(cfg *config.Config) {
	if cfg == nil || !taskSummariesEnabled.Load() {
		return
	}
	for _, agentCfg := range cfg.Agents {
		for _, task := range agentCfg.Tasks {
			if !task.HasPromptSummary() || config.TaskSummaryCurrent(task) {
				continue
			}
			key := config.TaskSummaryKey(task)
			id := agentCfg.Name + "/" + task.Name + "/" + key
			if at, ok := failedTaskSummaries.Load(id); ok && time.Since(at.(time.Time)) < taskSummaryRetryAfter {
				continue
			}
			if _, busy := summarizingTasks.LoadOrStore(id, struct{}{}); busy {
				continue
			}
			agentName, taskName, prompt := agentCfg.Name, task.Name, task.Prompt
			backgroundSummaries.Go(func() {
				defer summarizingTasks.Delete(id)
				if err := summarizeTask(agentName, taskName, prompt, key); err != nil {
					failedTaskSummaries.Store(id, time.Now())
					slog.Warn("task_summary: generating task summary failed", "component", "task_summary",
						"agent", agentName, "task", taskName, "error", err)
					return
				}
				failedTaskSummaries.Delete(id)
			})
		}
	}
}

// taskNeedsSummary reports whether the saved task still has the prompt key
// belongs to and no summary of it.
func taskNeedsSummary(agentName, taskName, key string) (bool, error) {
	taskSaveMu.Lock()
	defer taskSaveMu.Unlock()
	_, _, task, err := findConfiguredTask(agentName, taskName)
	if err != nil {
		return false, err
	}
	return config.TaskSummaryKey(task) == key && !config.TaskSummaryCurrent(task), nil
}

// summarizeTask generates the summary of prompt and saves it on the task,
// unless its prompt changed meanwhile.
func summarizeTask(agentName, taskName, prompt, key string) error {
	// The caller's config may have been loaded before another generation
	// saved this summary, so check the saved task before calling the model.
	if needed, err := taskNeedsSummary(agentName, taskName, key); err != nil || !needed {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), taskSummaryTimeout)
	defer cancel()
	reply, err := taskSummaryGenerator(ctx, agentName, truncateRunes(strings.TrimSpace(prompt), taskSummaryPromptCap))
	if err != nil {
		return err
	}
	summary := cleanTaskSummary(reply)
	if summary == "" {
		return fmt.Errorf("the model returned no summary")
	}
	taskSaveMu.Lock()
	defer taskSaveMu.Unlock()
	_, agentCfg, task, err := findConfiguredTask(agentName, taskName)
	if err != nil {
		return err
	}
	if config.TaskSummaryKey(task) != key {
		// The prompt changed while this was generated; the reload that
		// changed it summarizes the new one.
		return nil
	}
	if task.Summary == summary && task.SummaryKey == key {
		return nil
	}
	if task.FromFile {
		task.Summary, task.SummaryKey = summary, key
		err = saveConfiguredTask(agentCfg, task)
	} else if err = config.SetTaskSummary("", agentCfg.Name, task.Name, summary, key); err == nil {
		// Nobody asked for this write, so it leaves the comments and
		// formatting of aviary.yaml alone.
		err = reloadTaskConfig()
	}
	if err != nil {
		return fmt.Errorf("saving the summary: %w", err)
	}
	slog.Info("task_summary: summarized task prompt", "component", "task_summary", "agent", agentName, "task", taskName)
	return nil
}

// generateTaskSummary asks the cheapest model of the agent's provider for a
// summary of prompt.
func generateTaskSummary(ctx context.Context, agentName, prompt string) (string, error) {
	cfg, agentCfg, err := loadCompileAgentConfig(agentName)
	if err != nil {
		return "", err
	}
	model := taskSummaryModel(config.EffectiveAgentModel(*agentCfg, cfg.Models))
	if model == "" {
		return "", fmt.Errorf("agent %q has no model configured", agentName)
	}
	provider, err := taskSummaryProvider(model)
	if err != nil {
		return "", err
	}
	return completeLLMText(ctx, provider, model, "", taskSummarySystem, prompt, nil)
}

// taskSummaryModel is the model a summary is generated with: the cheapest
// catalog model of agentModel's provider, whose credentials the agent already
// uses, or agentModel itself when the catalog prices none of them, such as a
// CLI-backed model.
func taskSummaryModel(agentModel string) string {
	agentModel = strings.TrimSpace(agentModel)
	if agentModel == "" || cliagent.IsCLIModel(agentModel) {
		return agentModel
	}
	provider := models.ProviderOf(agentModel)
	best, bestCost := agentModel, -1.0
	for _, entry := range models.Entries() {
		if models.ProviderOf(entry.ID) != provider || entry.InputCostPerMTok <= 0 || entry.OutputCostPerMTok <= 0 {
			continue
		}
		cost := entry.InputCostPerMTok + entry.OutputCostPerMTok
		if bestCost < 0 || cost < bestCost {
			best, bestCost = entry.ID, cost
		}
	}
	return best
}

// cleanTaskSummary reduces a model reply to a short plain-text summary.
func cleanTaskSummary(reply string) string {
	text := strings.Join(strings.Fields(reply), " ")
	if i := strings.Index(text, ":"); i >= 0 && strings.EqualFold(strings.TrimSpace(text[:i]), "summary") {
		text = text[i+1:]
	}
	text = strings.TrimFunc(text, func(r rune) bool {
		return unicode.IsSpace(r) || strings.ContainsRune("\"'`*#_“”‘’", r)
	})
	if r := []rune(text); len(r) > taskSummaryMaxRunes {
		cut := string(r[:taskSummaryMaxRunes-1])
		if i := strings.LastIndex(cut, " "); i > taskSummaryMaxRunes/2 {
			cut = cut[:i]
		}
		text = strings.TrimSpace(cut) + "…"
	}
	return text
}
