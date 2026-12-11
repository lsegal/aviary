package config

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Strategies a model list balances its primaries with (issue #2718), as
// model_balance takes them.
const (
	ModelBalanceRoundRobin = "round_robin"
	ModelBalanceRandom     = "random"
)

// ModelBalances lists the model_balance values, the default first.
var ModelBalances = []string{ModelBalanceRoundRobin, ModelBalanceRandom}

// NormalizeModelBalance returns balance trimmed and lowercased, with "" as
// the default round_robin, or an error when it names no strategy.
func NormalizeModelBalance(balance string) (string, error) {
	balance = strings.ToLower(strings.TrimSpace(balance))
	switch balance {
	case "":
		return ModelBalanceRoundRobin, nil
	case ModelBalanceRoundRobin, ModelBalanceRandom:
		return balance, nil
	}
	return "", fmt.Errorf("model_balance %q must be one of %s", balance, strings.Join(ModelBalances, ", "))
}

// EffectiveModelBalance is balance normalized, round_robin when it is empty
// or invalid.
func EffectiveModelBalance(balance string) string {
	if normalized, err := NormalizeModelBalance(balance); err == nil {
		return normalized
	}
	return ModelBalanceRoundRobin
}

// ModelEntry is one primary model of a ModelList and its weight. A weight of
// zero or less counts as 1.
type ModelEntry struct {
	Model  string `yaml:"model" json:"model"`
	Weight int    `yaml:"weight,omitempty" json:"weight,omitempty"`
}

// EffectiveWeight is the entry's weight, at least 1.
func (e ModelEntry) EffectiveWeight() int {
	if e.Weight < 1 {
		return 1
	}
	return e.Weight
}

// ModelList is a model setting: one model, or a list of interchangeable
// primary models that work is balanced across (issue #2718). In YAML and
// JSON it is a string, or a list whose entries are strings or
// {model, weight} objects. It is written back as a plain string when it
// holds one unweighted model.
type ModelList []ModelEntry

// Models returns a single model setting, or nil when model is empty.
func Models(models ...string) ModelList {
	var list ModelList
	for _, model := range models {
		if model = strings.TrimSpace(model); model != "" {
			list = append(list, ModelEntry{Model: model})
		}
	}
	return list
}

// ParseModelList reads a model setting as a command-line flag or a form
// field gives it: models separated by commas, each optionally followed by
// "*<weight>", such as "claude/opus,codex/gpt-5*2".
func ParseModelList(value string) (ModelList, error) {
	var list ModelList
	for part := range strings.SplitSeq(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		entry := ModelEntry{Model: part}
		if model, weight, ok := strings.Cut(part, "*"); ok {
			n, err := strconv.Atoi(strings.TrimSpace(weight))
			if err != nil || n < 1 {
				return nil, fmt.Errorf("model %q: weight must be a positive whole number", part)
			}
			entry = ModelEntry{Model: strings.TrimSpace(model), Weight: n}
		}
		if entry.Model == "" {
			return nil, fmt.Errorf("model %q: missing model name", part)
		}
		list = append(list, entry)
	}
	return list, nil
}

// String renders the list as ParseModelList reads it.
func (l ModelList) String() string {
	parts := make([]string, 0, len(l))
	for _, entry := range l {
		part := strings.TrimSpace(entry.Model)
		if entry.Weight > 1 {
			part += "*" + strconv.Itoa(entry.Weight)
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ",")
}

// Primary is the first model, which single-model uses such as one-off
// summaries run on, or "" when the list is empty.
func (l ModelList) Primary() string {
	for _, entry := range l {
		if model := strings.TrimSpace(entry.Model); model != "" {
			return model
		}
	}
	return ""
}

// Names returns the list's models, trimmed, without empty ones.
func (l ModelList) Names() []string {
	out := make([]string, 0, len(l))
	for _, entry := range l {
		if model := strings.TrimSpace(entry.Model); model != "" {
			out = append(out, model)
		}
	}
	return out
}

// Empty reports whether the list names no model.
func (l ModelList) Empty() bool { return l.Primary() == "" }

// Multiple reports whether the list names more than one model.
func (l ModelList) Multiple() bool { return len(l.Names()) > 1 }

// Weights returns each named model's effective weight, in Names order.
func (l ModelList) Weights() []int {
	out := make([]int, 0, len(l))
	for _, entry := range l {
		if strings.TrimSpace(entry.Model) != "" {
			out = append(out, entry.EffectiveWeight())
		}
	}
	return out
}

// Normalized returns the list with every model trimmed and passed through
// normalize when it is not nil, dropping empty models and duplicates.
func (l ModelList) Normalized(normalize func(string) string) ModelList {
	var out ModelList
	seen := map[string]bool{}
	for _, entry := range l {
		model := strings.TrimSpace(entry.Model)
		if normalize != nil {
			model = normalize(model)
		}
		if model == "" || seen[model] {
			continue
		}
		seen[model] = true
		out = append(out, ModelEntry{Model: model, Weight: entry.Weight})
	}
	return out
}

// Equal reports whether two lists name the same models with the same
// weights, in the same order.
func (l ModelList) Equal(other ModelList) bool {
	a, b := l.Normalized(nil), other.Normalized(nil)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Model != b[i].Model || a[i].EffectiveWeight() != b[i].EffectiveWeight() {
			return false
		}
	}
	return true
}

// single reports whether the list is written as a plain string.
func (l ModelList) single() bool {
	return len(l) == 1 && l[0].Weight <= 1
}

// IsZero lets omitempty and omitzero drop an empty list.
func (l ModelList) IsZero() bool { return len(l) == 0 }

// UnmarshalYAML reads a string, or a list of strings and {model, weight}
// mappings.
func (l *ModelList) UnmarshalYAML(value *yaml.Node) error {
	switch value.Kind {
	case yaml.ScalarNode:
		var model string
		if err := value.Decode(&model); err != nil {
			return err
		}
		*l = Models(model)
		return nil
	case yaml.SequenceNode:
		list := make(ModelList, 0, len(value.Content))
		for _, item := range value.Content {
			var entry ModelEntry
			switch item.Kind {
			case yaml.ScalarNode:
				if err := item.Decode(&entry.Model); err != nil {
					return err
				}
			case yaml.MappingNode:
				if err := item.Decode(&entry); err != nil {
					return err
				}
			default:
				return fmt.Errorf("line %d: a model list entry must be a model or {model, weight}", item.Line)
			}
			entry.Model = strings.TrimSpace(entry.Model)
			list = append(list, entry)
		}
		*l = list
		return nil
	}
	return fmt.Errorf("line %d: model must be a model or a list of models", value.Line)
}

// MarshalYAML writes a single unweighted model as a string, and any other
// list as a sequence.
func (l ModelList) MarshalYAML() (any, error) {
	if len(l) == 0 {
		return "", nil
	}
	if l.single() {
		return l[0].Model, nil
	}
	return l.items(), nil
}

// items is the list as a sequence: unweighted models as strings, weighted
// ones as {model, weight}.
func (l ModelList) items() []any {
	out := make([]any, 0, len(l))
	for _, entry := range l {
		if entry.Weight > 1 {
			out = append(out, ModelEntry{Model: entry.Model, Weight: entry.Weight})
		} else {
			out = append(out, entry.Model)
		}
	}
	return out
}

// UnmarshalJSON reads a string, or an array of strings and {model, weight}
// objects.
func (l *ModelList) UnmarshalJSON(data []byte) error {
	var model string
	if err := json.Unmarshal(data, &model); err == nil {
		*l = Models(model)
		return nil
	}
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		if string(data) == "null" {
			*l = nil
			return nil
		}
		return fmt.Errorf("model must be a model or a list of models")
	}
	list := make(ModelList, 0, len(raw))
	for _, item := range raw {
		var entry ModelEntry
		if err := json.Unmarshal(item, &entry.Model); err != nil {
			if err := json.Unmarshal(item, &entry); err != nil {
				return fmt.Errorf("a model list entry must be a model or {model, weight}")
			}
		}
		entry.Model = strings.TrimSpace(entry.Model)
		list = append(list, entry)
	}
	*l = list
	return nil
}

// MarshalJSON writes a single unweighted model as a string, and any other
// list as an array.
func (l ModelList) MarshalJSON() ([]byte, error) {
	if len(l) == 0 {
		return []byte(`""`), nil
	}
	if l.single() {
		return json.Marshal(l[0].Model)
	}
	return json.Marshal(l.items())
}

// ModelChoice is a model setting with its fallbacks: work runs on one of
// Model's primaries, picked by Balance, and moves to the other primaries and
// then to Fallbacks, in order, when that one is out of quota or fails.
type ModelChoice struct {
	Model     ModelList `json:"model"`
	Balance   string    `json:"balance"`
	Fallbacks []string  `json:"fallbacks"`
}

// NewModelChoice returns a ModelChoice of model, balance and fallbacks.
func NewModelChoice(model ModelList, balance string, fallbacks []string) ModelChoice {
	return ModelChoice{Model: model, Balance: EffectiveModelBalance(balance), Fallbacks: fallbacks}
}

// Empty reports whether the choice names no primary model.
func (c ModelChoice) Empty() bool { return c.Model.Empty() }

// Chain returns the primaries, in order, followed by the fallbacks.
func (c ModelChoice) Chain() []string {
	return append(c.Model.Names(), c.Fallbacks...)
}

// Balanced reports whether the choice has more than one primary to balance.
func (c ModelChoice) Balanced() bool { return c.Model.Multiple() }

// ValidateModelList checks every model of list with validate. A single
// model's error reads ": <error>"; a list entry's reads "[i]: <error>", so
// callers prefix the field name.
func ValidateModelList(list ModelList, validate func(model string) error) error {
	if len(list) == 1 {
		if err := validate(list[0].Model); err != nil {
			return fmt.Errorf(": %w", err)
		}
		return nil
	}
	for i, entry := range list {
		if strings.TrimSpace(entry.Model) == "" {
			return fmt.Errorf("[%d]: empty model", i)
		}
		if entry.Weight < 0 {
			return fmt.Errorf("[%d]: weight must be positive", i)
		}
		if err := validate(entry.Model); err != nil {
			return fmt.Errorf("[%d]: %w", i, err)
		}
	}
	return nil
}
