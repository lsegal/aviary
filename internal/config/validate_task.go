package config

import (
	"fmt"
	"strings"
)

// ValidateTask validates task as agentName's task named task.Name would be
// once saved, running the same checks as Validate on cfg with the task in
// place, and returns the first error those checks report for it. Errors
// elsewhere in cfg are ignored, so a task tool refuses to save only what
// would make the saved config invalid because of this task.
func ValidateTask(cfg *Config, agentName string, task TaskConfig) error {
	next := *cfg
	next.unknownFields = nil
	next.Agents = append([]AgentConfig(nil), cfg.Agents...)
	ai := -1
	for i := range next.Agents {
		if next.Agents[i].Name == agentName {
			ai = i
			break
		}
	}
	if ai < 0 {
		return fmt.Errorf("agent %q not found in config", agentName)
	}
	tasks := append([]TaskConfig(nil), next.Agents[ai].Tasks...)
	ti := -1
	for j := range tasks {
		if tasks[j].Name == task.Name {
			ti = j
			break
		}
	}
	if ti < 0 {
		ti = len(tasks)
		tasks = append(tasks, task)
	} else {
		tasks[ti] = task
	}
	next.Agents[ai].Tasks = tasks

	prefix := fmt.Sprintf("agents[%d].tasks[%d]", ai, ti)
	for _, issue := range Validate(&next, nil) {
		if issue.Level != LevelError {
			continue
		}
		if issue.Field == prefix {
			return fmt.Errorf("%s", issue.Message)
		}
		if field, ok := strings.CutPrefix(issue.Field, prefix+"."); ok {
			return fmt.Errorf("%s: %s", field, issue.Message)
		}
	}
	return nil
}
