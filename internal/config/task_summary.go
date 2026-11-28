package config

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// taskSummaryVersion is part of every summary key. Bump it when the summary
// prompt changes in a way that should regenerate every task's summary.
const taskSummaryVersion = 1

// HasPromptSummary reports whether t's prompt is summarized by a model: a
// prompt, project or workflow task with a prompt. A script task's body is Lua
// source, described by its own leading comment instead.
func (t TaskConfig) HasPromptSummary() bool {
	return !strings.EqualFold(strings.TrimSpace(t.Type), "script") && strings.TrimSpace(t.Prompt) != ""
}

// TaskSummaryKey identifies the prompt a task's summary was generated from,
// so a summary is regenerated only when its prompt changes.
func TaskSummaryKey(t TaskConfig) string {
	sum := sha256.New()
	sum.Write([]byte(strconv.Itoa(taskSummaryVersion)))
	sum.Write([]byte{0})
	sum.Write([]byte(strings.TrimSpace(t.Prompt)))
	return hex.EncodeToString(sum.Sum(nil))[:16]
}

// TaskSummaryCurrent reports whether t has a summary of its current prompt.
func TaskSummaryCurrent(t TaskConfig) bool {
	return t.HasPromptSummary() && strings.TrimSpace(t.Summary) != "" && t.SummaryKey == TaskSummaryKey(t)
}

// dropStaleTaskSummaries clears every task summary that no longer matches
// its task's prompt, so readers never show a summary of an older prompt; the
// summarizer then generates a fresh one.
func dropStaleTaskSummaries(cfg *Config) {
	for i := range cfg.Agents {
		for j := range cfg.Agents[i].Tasks {
			t := &cfg.Agents[i].Tasks[j]
			if (t.Summary != "" || t.SummaryKey != "") && !TaskSummaryCurrent(*t) {
				t.Summary, t.SummaryKey = "", ""
			}
		}
	}
}
