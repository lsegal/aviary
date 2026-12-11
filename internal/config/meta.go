package config

import (
	"encoding/json"
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// FieldMeta describes a single configurable scalar field extracted from the
// JSON schema. Fields are identified by a dot-path that matches the yaml struct
// tags on Config (e.g. "server.port", "browser.headless").
type FieldMeta struct {
	Path        string // dot-path, e.g. "server.tls.cert"
	Label       string // x-label from schema — short display name
	Placeholder string // x-placeholder — input hint / example value
	Description string // description — shown as help text
	Default     string // schema default rendered as a string for form hydration
	Type        string // "string" | "int" | "bool" | "list" | "choice"
	Section     string // top-level config key: "server", "browser", etc.
	Order       int    // x-order within section; lower = first
	// Choices lists the values a "choice" field accepts, in display order.
	// When the schema gives x-empty-label, the first choice is the empty
	// value, which leaves the field unset.
	Choices []Choice
}

// Choice is one selectable value of a "choice" field.
type Choice struct {
	Value string // stored value; "" leaves the field unset
	Label string // display text, from x-enum-labels or x-empty-label
}

// SectionFields returns the ordered FieldMeta slice for a config section.
// Use one of the top-level keys ("server", "browser", "scheduler", "search",
// "models", "approval", "chat") to get section-specific fields, or "general" to get all fields
// from every section in a stable section+order sequence.
func SectionFields(section string) []FieldMeta {
	ensureMeta()
	if section == "general" {
		var all []FieldMeta
		for _, fields := range cachedSectionFields {
			all = append(all, fields...)
		}
		sort.Slice(all, func(i, j int) bool {
			oi := sectionOrder(all[i].Section)
			oj := sectionOrder(all[j].Section)
			if oi != oj {
				return oi < oj
			}
			return all[i].Order < all[j].Order
		})
		return all
	}
	return cachedSectionFields[section]
}

func sectionOrder(section string) int {
	switch section {
	case "server":
		return 0
	case "browser":
		return 1
	case "scheduler":
		return 2
	case "search":
		return 3
	case "models":
		return 4
	case "approval":
		return 5
	case "chat":
		return 6
	}
	return 99
}

// GetField reads a dot-path value from cfg and returns its string
// representation. Returns "" for unset or zero fields.
func GetField(cfg *Config, path string) string {
	v := reflect.ValueOf(cfg).Elem()
	return getReflectField(v, strings.Split(path, "."), 0)
}

// SetField writes a dot-path field in cfg from the string value.
// Pointer fields are auto-initialized when non-empty values are set, and
// list fields take a comma-separated value.
// Returns an error when the type conversion fails or a choice field gets a
// value it does not offer.
func SetField(cfg *Config, path, value string) error {
	value = strings.TrimSpace(value)
	if err := checkChoice(path, value); err != nil {
		return err
	}
	v := reflect.ValueOf(cfg).Elem()
	return setReflectField(v, strings.Split(path, "."), 0, value)
}

// checkChoice rejects a value a schema choice field does not offer.
func checkChoice(path, value string) error {
	f, ok := fieldByPath(path)
	if !ok || len(f.Choices) == 0 || value == "" {
		return nil
	}
	values := make([]string, 0, len(f.Choices))
	for _, c := range f.Choices {
		if c.Value == value {
			return nil
		}
		if c.Value != "" {
			values = append(values, c.Value)
		}
	}
	return fmt.Errorf("expected one of %s, got %q", strings.Join(values, ", "), value)
}

func fieldByPath(path string) (FieldMeta, bool) {
	ensureMeta()
	section, _, _ := strings.Cut(path, ".")
	for _, f := range cachedSectionFields[section] {
		if f.Path == path {
			return f, true
		}
	}
	return FieldMeta{}, false
}

// ── reflection helpers ────────────────────────────────────────────────────────

func getReflectField(v reflect.Value, parts []string, idx int) string {
	if idx >= len(parts) {
		return reflectToString(v)
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return ""
		}
		return getReflectField(v.Elem(), parts, idx)
	case reflect.Struct:
		t := v.Type()
		for i := range t.NumField() {
			tag := strings.Split(t.Field(i).Tag.Get("yaml"), ",")[0]
			if tag == parts[idx] {
				return getReflectField(v.Field(i), parts, idx+1)
			}
		}
	case reflect.Interface:
		if v.IsNil() {
			return ""
		}
		return getReflectField(v.Elem(), parts, idx)
	}
	return ""
}

// modelListType is ModelList's type, which the general settings read and
// write as models separated by commas (issue #2718).
var modelListType = reflect.TypeFor[ModelList]()

func reflectToString(v reflect.Value) string {
	if v.Type() == modelListType {
		return v.Interface().(ModelList).String()
	}
	switch v.Kind() {
	case reflect.String:
		return v.String()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if v.Int() == 0 {
			return ""
		}
		return strconv.FormatInt(v.Int(), 10)
	case reflect.Bool:
		return strconv.FormatBool(v.Bool())
	case reflect.Slice:
		if v.Type().Elem().Kind() != reflect.String {
			return ""
		}
		items := make([]string, v.Len())
		for i := range items {
			items[i] = v.Index(i).String()
		}
		return strings.Join(items, ", ")
	case reflect.Pointer:
		if v.IsNil() {
			return ""
		}
		return reflectToString(v.Elem())
	case reflect.Interface:
		if v.IsNil() {
			return ""
		}
		return fmt.Sprintf("%v", v.Interface())
	}
	return ""
}

func setReflectField(v reflect.Value, parts []string, idx int, value string) error {
	if idx >= len(parts) {
		return setReflectValue(v, value)
	}
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			v.Set(reflect.New(v.Type().Elem()))
		}
		return setReflectField(v.Elem(), parts, idx, value)
	case reflect.Struct:
		t := v.Type()
		for i := range t.NumField() {
			tag := strings.Split(t.Field(i).Tag.Get("yaml"), ",")[0]
			if tag == parts[idx] {
				return setReflectField(v.Field(i), parts, idx+1, value)
			}
		}
		return fmt.Errorf("field %q not found in %s", parts[idx], v.Type())
	}
	return fmt.Errorf("cannot traverse %s for %q", v.Kind(), parts[idx])
}

func setReflectValue(v reflect.Value, value string) error {
	if v.Type() == modelListType {
		list, err := ParseModelList(value)
		if err != nil {
			return err
		}
		v.Set(reflect.ValueOf(list))
		return nil
	}
	switch v.Kind() {
	case reflect.String:
		v.SetString(value)
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		if value == "" {
			v.SetInt(0)
			return nil
		}
		n, err := strconv.ParseInt(value, 10, 64)
		if err != nil {
			return fmt.Errorf("expected integer, got %q", value)
		}
		v.SetInt(n)
	case reflect.Bool:
		switch value {
		case "true", "on", "yes", "1":
			v.SetBool(true)
		case "false", "off", "no", "0", "":
			v.SetBool(false)
		default:
			return fmt.Errorf("expected boolean, got %q", value)
		}
	case reflect.Slice:
		if v.Type().Elem().Kind() != reflect.String {
			return fmt.Errorf("unsupported field kind %s", v.Kind())
		}
		// List fields such as models.defaults.fallbacks: comma-separated,
		// blank items dropped, and an empty value clears the list.
		var items []string
		for item := range strings.SplitSeq(value, ",") {
			if item = strings.TrimSpace(item); item != "" {
				items = append(items, item)
			}
		}
		list := reflect.MakeSlice(v.Type(), len(items), len(items))
		for i, item := range items {
			list.Index(i).SetString(item)
		}
		if len(items) == 0 {
			list = reflect.Zero(v.Type())
		}
		v.Set(list)
	case reflect.Pointer:
		// Optional fields such as server.auto_update (*bool): an empty value
		// leaves the field unset so its default applies.
		if value == "" {
			v.Set(reflect.Zero(v.Type()))
			return nil
		}
		p := reflect.New(v.Type().Elem())
		if err := setReflectValue(p.Elem(), value); err != nil {
			return err
		}
		v.Set(p)
	case reflect.Interface:
		// scheduler.concurrency: any = "auto" | integer
		// scheduler.precompute_tasks: boolean
		if value == "" || value == "auto" {
			v.Set(reflect.Zero(v.Type()))
		} else if n, err := strconv.Atoi(value); err == nil {
			v.Set(reflect.ValueOf(n))
		} else {
			v.Set(reflect.ValueOf(value))
		}
	default:
		return fmt.Errorf("unsupported field kind %s", v.Kind())
	}
	return nil
}

// ── schema parsing ────────────────────────────────────────────────────────────

var cachedSectionFields map[string][]FieldMeta
var metaInit bool

func ensureMeta() {
	if metaInit {
		return
	}
	metaInit = true
	cachedSectionFields = parseSchemaFields(schemaJSON)
}

// schemaNode is a minimal JSON schema object for metadata extraction.
type schemaNode struct {
	Type         any                    `json:"type"`
	Default      any                    `json:"default"`
	Properties   map[string]*schemaNode `json:"properties"`
	Description  string                 `json:"description"`
	OneOf        []*schemaNode          `json:"oneOf"`
	XLabel       string                 `json:"x-label"`
	XPlaceholder string                 `json:"x-placeholder"`
	XOrder       int                    `json:"x-order"`
	Items        *schemaNode            `json:"items"`
	Enum         []string               `json:"enum"`
	XEnumLabels  []string               `json:"x-enum-labels"`
	XEmptyLabel  string                 `json:"x-empty-label"`
}

func parseSchemaFields(data []byte) map[string][]FieldMeta {
	var root schemaNode
	if err := json.Unmarshal(data, &root); err != nil {
		return nil
	}
	sections := []string{"server", "browser", "scheduler", "search", "models", "approval", "chat"}
	result := make(map[string][]FieldMeta, len(sections))
	for _, section := range sections {
		node := root.Properties[section]
		if node == nil {
			continue
		}
		fields := extractFields(node, section, section)
		if len(fields) > 0 {
			result[section] = fields
		}
	}
	return result
}

func extractFields(node *schemaNode, path, section string) []FieldMeta {
	if node == nil {
		return nil
	}
	// Leaf: a scalar with an x-label becomes a form field.
	if node.XLabel != "" {
		ft := schemaType(node)
		if ft != "" {
			return []FieldMeta{{
				Path:        path,
				Label:       node.XLabel,
				Placeholder: node.XPlaceholder,
				Description: node.Description,
				Default:     schemaDefault(node.Default),
				Type:        ft,
				Section:     section,
				Order:       node.XOrder,
				Choices:     schemaChoices(node),
			}}
		}
	}
	// Non-leaf: recurse into child properties.
	var fields []FieldMeta
	for key, child := range node.Properties {
		fields = append(fields, extractFields(child, path+"."+key, section)...)
	}
	sort.Slice(fields, func(i, j int) bool {
		if fields[i].Order != fields[j].Order {
			return fields[i].Order < fields[j].Order
		}
		return fields[i].Path < fields[j].Path
	})
	return fields
}

func schemaType(node *schemaNode) string {
	switch t := node.Type.(type) {
	case string:
		switch t {
		case "string":
			if len(node.Enum) > 0 {
				return "choice"
			}
			return "string"
		case "array":
			if node.Items != nil && node.Items.Type == "string" {
				return "list"
			}
		case "integer":
			return "int"
		case "boolean":
			return "bool"
		}
	}
	// oneOf (e.g. scheduler.concurrency: string | integer) → treat as string.
	if len(node.OneOf) > 0 {
		return "string"
	}
	return ""
}

// schemaChoices lists an enum field's choices, labelled by x-enum-labels and
// led by the empty choice when the schema gives x-empty-label.
func schemaChoices(node *schemaNode) []Choice {
	if len(node.Enum) == 0 {
		return nil
	}
	var choices []Choice
	if node.XEmptyLabel != "" {
		choices = append(choices, Choice{Label: node.XEmptyLabel})
	}
	for i, value := range node.Enum {
		label := value
		if i < len(node.XEnumLabels) {
			label = node.XEnumLabels[i]
		}
		choices = append(choices, Choice{Value: value, Label: label})
	}
	return choices
}

func schemaDefault(v any) string {
	switch d := v.(type) {
	case nil:
		return ""
	case string:
		return d
	case bool:
		return strconv.FormatBool(d)
	case float64:
		return strconv.FormatInt(int64(d), 10)
	default:
		return fmt.Sprintf("%v", d)
	}
}
