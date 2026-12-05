package config

import (
	"bytes"
	"fmt"
	"os"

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
