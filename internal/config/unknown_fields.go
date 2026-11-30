package config

import (
	"fmt"
	"reflect"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// extraYAMLKeys lists keys a type's own UnmarshalYAML accepts beyond its
// struct fields, so they are not reported as unknown.
var extraYAMLKeys = map[reflect.Type][]string{
	reflect.TypeFor[TaskConfig](): {"run_agent", "cli"},
}

// UnknownFields reports every mapping key in the YAML document data that
// does not correspond to a field of Config, as warnings whose Field is the
// key's path (for example "agents[0].permisions"). Unknown keys are warnings
// rather than errors so a config written for a newer version still loads.
func UnknownFields(data []byte) []Issue {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil
	}
	var issues []Issue
	walkUnknownFields(&doc, reflect.TypeFor[Config](), "", &issues)
	return issues
}

func walkUnknownFields(node *yaml.Node, t reflect.Type, path string, issues *[]Issue) {
	if node == nil {
		return
	}
	for node.Kind == yaml.AliasNode && node.Alias != nil {
		node = node.Alias
	}
	if node.Kind == yaml.DocumentNode {
		for _, child := range node.Content {
			walkUnknownFields(child, t, path, issues)
		}
		return
	}
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	switch t.Kind() {
	case reflect.Struct:
		if node.Kind != yaml.MappingNode {
			return
		}
		fields := map[string]reflect.Type{}
		collectYAMLFields(t, fields)
		for _, key := range extraYAMLKeys[t] {
			if _, ok := fields[key]; !ok {
				fields[key] = nil
			}
		}
		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			if key.Value == "<<" && key.Tag == "!!merge" {
				walkUnknownFields(value, t, path, issues)
				continue
			}
			fieldType, ok := fields[key.Value]
			if !ok {
				*issues = append(*issues, Issue{
					Level:   LevelWarning,
					Field:   joinFieldPath(path, key.Value),
					Message: unknownFieldMessage(key.Value, fields),
				})
				continue
			}
			if fieldType != nil {
				walkUnknownFields(value, fieldType, joinFieldPath(path, key.Value), issues)
			}
		}
	case reflect.Map:
		if node.Kind != yaml.MappingNode {
			return
		}
		for i := 0; i+1 < len(node.Content); i += 2 {
			walkUnknownFields(node.Content[i+1], t.Elem(), joinFieldPath(path, node.Content[i].Value), issues)
		}
	case reflect.Slice, reflect.Array:
		if node.Kind != yaml.SequenceNode {
			return
		}
		for i, child := range node.Content {
			walkUnknownFields(child, t.Elem(), fmt.Sprintf("%s[%d]", path, i), issues)
		}
	}
}

// collectYAMLFields maps each YAML key t decodes to its field type, the way
// yaml.v3 names them: the tag's name, or the lowercased field name when the
// tag has none, with ",inline" fields flattened into their parent.
func collectYAMLFields(t reflect.Type, fields map[string]reflect.Type) {
	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("yaml")
		if tag == "-" {
			continue
		}
		name, opts, _ := strings.Cut(tag, ",")
		if strings.Contains(","+opts+",", ",inline,") {
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				collectYAMLFields(ft, fields)
			}
			continue
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = strings.ToLower(f.Name)
		}
		fields[name] = f.Type
	}
}

func joinFieldPath(path, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}

func unknownFieldMessage(key string, fields map[string]reflect.Type) string {
	if s := closestField(key, fields); s != "" {
		return fmt.Sprintf("unknown field (did you mean %q?)", s)
	}
	return "unknown field"
}

// closestField returns the known field nearest to key by edit distance, or
// "" when none is close enough to be an obvious typo.
func closestField(key string, fields map[string]reflect.Type) string {
	names := make([]string, 0, len(fields))
	for name := range fields {
		names = append(names, name)
	}
	sort.Strings(names)
	lower := strings.ToLower(key)
	best, bestDist := "", 0
	for _, name := range names {
		d := editDistance(lower, name)
		if best == "" || d < bestDist {
			best, bestDist = name, d
		}
	}
	limit := 2
	if len(key) <= 4 {
		limit = 1
	}
	if best == "" || bestDist > limit {
		return ""
	}
	return best
}

// editDistance is the optimal string alignment distance between a and b:
// insertions, deletions, substitutions, and adjacent transpositions.
func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	d := make([][]int, len(ra)+1)
	for i := range d {
		d[i] = make([]int, len(rb)+1)
		d[i][0] = i
	}
	for j := range d[0] {
		d[0][j] = j
	}
	for i := 1; i <= len(ra); i++ {
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			d[i][j] = min(d[i-1][j]+1, d[i][j-1]+1, d[i-1][j-1]+cost)
			if i > 1 && j > 1 && ra[i-1] == rb[j-2] && ra[i-2] == rb[j-1] {
				d[i][j] = min(d[i][j], d[i-2][j-2]+1)
			}
		}
	}
	return d[len(ra)][len(rb)]
}
