package config

import (
	"bytes"
	"fmt"
	"os"
	"slices"

	"gopkg.in/yaml.v3"
)

// SaveKey writes the value cfg holds at the YAML field path parts into the
// existing config file at path, editing the file's YAML node tree so that
// comments, key order and formatting elsewhere in the file are preserved.
// When the file is missing, empty, or its shape cannot hold the key (for
// example, an intermediate key is a list or a scalar), SaveKey falls back to
// Save, which rewrites the whole file from cfg.
func SaveKey(path string, cfg *Config, parts []string) error {
	if path == "" {
		path = DefaultPath()
	}
	if len(parts) == 0 {
		return Save(path, cfg)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Save(path, cfg)
		}
		return fmt.Errorf("reading config %s: %w", path, err)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parsing config %s: %w", path, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return Save(path, cfg)
	}

	normalize(cfg)
	var want yaml.Node
	if err := want.Encode(withoutFileTasks(cfg)); err != nil {
		return fmt.Errorf("building config yaml node: %w", err)
	}
	applyFoldedStyleToLongStrings(&want)
	value := lookupMappingPath(&want, parts)

	if !setMappingPath(doc.Content[0], parts, value) {
		return Save(path, cfg)
	}

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return fmt.Errorf("finalizing config yaml: %w", err)
	}
	if err := backupConfigFile(path); err != nil {
		return err
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o640); err != nil {
		return fmt.Errorf("writing config %s: %w", path, err)
	}
	return nil
}

// lookupMappingPath returns the value node at parts within node, or nil when
// any key along the path is absent (for example, an omitempty zero value).
func lookupMappingPath(node *yaml.Node, parts []string) *yaml.Node {
	if node.Kind == yaml.DocumentNode && len(node.Content) == 1 {
		node = node.Content[0]
	}
	for _, p := range parts {
		if node.Kind != yaml.MappingNode {
			return nil
		}
		_, v := mappingEntry(node, p)
		if v == nil {
			return nil
		}
		node = v
	}
	return node
}

// mappingEntry returns the index of key within mapping m and its value node.
func mappingEntry(m *yaml.Node, key string) (int, *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i, m.Content[i+1]
		}
	}
	return -1, nil
}

// setMappingPath sets parts within mapping m to value, creating missing
// intermediate mappings. A nil value removes the leaf key, matching how a
// full Save omits zero and default values. It reports false when the
// existing tree cannot hold the path.
func setMappingPath(m *yaml.Node, parts []string, value *yaml.Node) bool {
	for _, p := range parts[:len(parts)-1] {
		_, v := mappingEntry(m, p)
		switch {
		case v == nil:
			if value == nil {
				return true
			}
			v = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: p}, v)
		case v.Kind == yaml.ScalarNode && v.Tag == "!!null":
			// An empty "key:" parses as null; turn it into a mapping in place
			// so comments attached to it survive.
			v.Kind, v.Tag, v.Value, v.Style = yaml.MappingNode, "!!map", "", 0
		case v.Kind != yaml.MappingNode:
			return false
		}
		m = v
	}

	leaf := parts[len(parts)-1]
	i, old := mappingEntry(m, leaf)
	if value == nil {
		if i >= 0 {
			m.Content = append(m.Content[:i], m.Content[i+2:]...)
		}
		return true
	}
	if old == nil {
		m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: leaf}, value)
		return true
	}
	if old.Kind == yaml.ScalarNode && value.Kind == yaml.ScalarNode {
		// Keep the old value's inline and surrounding comments.
		value.HeadComment, value.LineComment, value.FootComment = old.HeadComment, old.LineComment, old.FootComment
	}
	m.Content[i+1] = value
	return true
}

// RemoveTask deletes the task named taskName from agent agentName's tasks
// list in the config file at path, editing the file's YAML node tree so that
// comments, key order and formatting elsewhere in the file are preserved.
// Unlike Save, it never re-serializes the rest of the config, so tasks merged
// in from task files are not written back into the file. It returns an error,
// leaving the file untouched, when the file does not define that task.
func RemoveTask(path, agentName, taskName string) error {
	return editTask(path, agentName, taskName, func(agent, task *yaml.Node) {
		tasksKey, tasks := mappingEntry(agent, "tasks")
		tasks.Content = slices.DeleteFunc(tasks.Content, func(n *yaml.Node) bool { return n == task })
		if len(tasks.Content) == 0 {
			// A full Save omits an empty tasks list; drop the key the same way.
			agent.Content = append(agent.Content[:tasksKey], agent.Content[tasksKey+2:]...)
		}
	})
}

// SetTaskSummary stores summary, generated from the prompt key identifies (see
// TaskSummaryKey), on the task named taskName in agent agentName's tasks list
// in the config file at path. Like RemoveTask, it preserves the rest of the
// file, and returns an error when the file does not define that task.
func SetTaskSummary(path, agentName, taskName, summary, key string) error {
	return editTask(path, agentName, taskName, func(_, task *yaml.Node) {
		setMappingPath(task, []string{"summary"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: summary})
		setMappingPath(task, []string{"summary_key"}, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key})
	})
}

// editTask applies edit to the YAML nodes of agent agentName and its task
// taskName in the config file at path, and writes the file back.
func editTask(path, agentName, taskName string, edit func(agent, task *yaml.Node)) error {
	if path == "" {
		path = DefaultPath()
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading config %s: %w", path, err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return fmt.Errorf("parsing config %s: %w", path, err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return fmt.Errorf("config %s does not define task %q in agent %q", path, taskName, agentName)
	}

	agent := sequenceItemNamed(lookupMappingPath(doc.Content[0], []string{"agents"}), agentName)
	if agent == nil {
		return fmt.Errorf("config %s does not define agent %q", path, agentName)
	}
	_, tasks := mappingEntry(agent, "tasks")
	task := sequenceItemNamed(tasks, taskName)
	if task == nil {
		return fmt.Errorf("config %s does not define task %q in agent %q", path, taskName, agentName)
	}
	edit(agent, task)

	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}
	if err := enc.Close(); err != nil {
		return fmt.Errorf("finalizing config yaml: %w", err)
	}
	if err := backupConfigFile(path); err != nil {
		return err
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o640); err != nil {
		return fmt.Errorf("writing config %s: %w", path, err)
	}
	return nil
}

// sequenceItemNamed returns the mapping in sequence seq whose "name" key is
// name, or nil when seq is not a sequence or holds no such mapping.
func sequenceItemNamed(seq *yaml.Node, name string) *yaml.Node {
	if seq == nil || seq.Kind != yaml.SequenceNode {
		return nil
	}
	for _, item := range seq.Content {
		if item.Kind != yaml.MappingNode {
			continue
		}
		if _, n := mappingEntry(item, "name"); n != nil && n.Kind == yaml.ScalarNode && n.Value == name {
			return item
		}
	}
	return nil
}
