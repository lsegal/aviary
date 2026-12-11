package cmd

import (
	"strings"

	"github.com/lsegal/aviary/internal/config"
)

// The project editor's job model rows edit a saved project's own job models
// and its merge, discuss and unblock overrides, as the web UI's Job models
// card and project_update do (#1933).

// projectModelKind is one kind of a project's job models: its model and,
// except for unblock, its fallbacks.
type projectModelKind struct {
	name      string // row label prefix, such as "Merge"
	prefix    string // config field prefix, such as "merge_"
	model     agentTextTarget
	fallbacks agentTextTarget
	fields    func(*config.ProjectConfig) (*config.ModelList, *[]string)
}

// hasFallbacks reports whether the kind has a fallbacks row; unblock has none.
func (k projectModelKind) hasFallbacks() bool { return k.fallbacks != k.model }

var projectModelKinds = []projectModelKind{
	{"Job", "", projFieldModel, projFieldFallbacks, func(p *config.ProjectConfig) (*config.ModelList, *[]string) { return &p.Model, &p.Fallbacks }},
	{"Merge", "merge_", projFieldMergeModel, projFieldMergeFallbacks, func(p *config.ProjectConfig) (*config.ModelList, *[]string) { return &p.MergeModel, &p.MergeFallbacks }},
	{"Discuss", "discuss_", projFieldDiscussModel, projFieldDiscussFallbacks, func(p *config.ProjectConfig) (*config.ModelList, *[]string) {
		return &p.DiscussModel, &p.DiscussFallbacks
	}},
	{"Unblock", "unblock_", projFieldUnblockModel, projFieldUnblockModel, func(p *config.ProjectConfig) (*config.ModelList, *[]string) { return &p.UnblockModel, nil }},
}

// projectModelRow is one job model row of the project editor.
type projectModelRow struct {
	kind      projectModelKind
	fallbacks bool
}

// projectModelRows lists the job model rows in display order, starting at
// projFieldIdxModels.
func projectModelRows() []projectModelRow {
	var rows []projectModelRow
	for _, kind := range projectModelKinds {
		rows = append(rows, projectModelRow{kind: kind})
		if kind.hasFallbacks() {
			rows = append(rows, projectModelRow{kind: kind, fallbacks: true})
		}
	}
	return rows
}

func (r projectModelRow) label() string {
	if r.fallbacks {
		return r.kind.name + " fallbacks"
	}
	return r.kind.name + " model"
}

func (r projectModelRow) target() agentTextTarget {
	if r.fallbacks {
		return r.kind.fallbacks
	}
	return r.kind.model
}

// value is the row's text as the editor shows and edits it.
func (r projectModelRow) value(p config.ProjectConfig) string {
	model, fallbacks := r.kind.fields(&p)
	if r.fallbacks {
		return strings.Join(*fallbacks, ", ")
	}
	return model.String()
}

// inheritedModelSource names what an empty model row of kind inherits, like
// the "shared filter" placeholders.
func (m agentMgrModel) inheritedModelSource(kind projectModelKind) string {
	shared := m.cfg.Projects
	switch kind.model {
	case projFieldModel:
		if !shared.Model.Empty() {
			return "shared job model"
		}
		return "agent's model"
	case projFieldUnblockModel:
		if strings.TrimSpace(shared.UnblockAgent) != "" || !shared.UnblockModel.Empty() {
			return "shared unblock settings"
		}
		return "coding agent"
	default:
		if !m.project.Model.Empty() {
			return "project job model"
		}
		return m.inheritedModelSource(projectModelKinds[0])
	}
}

// displayModelRow is the row's value, or what it inherits when empty.
func (m agentMgrModel) displayModelRow(r projectModelRow) string {
	if v := r.value(m.project); v != "" {
		return v
	}
	if !r.fallbacks {
		return m.inheritedModelSource(r.kind)
	}
	if model, _ := r.kind.fields(&m.project); model.Empty() {
		return "inherited with " + strings.ToLower(r.kind.name) + " model"
	}
	return "none"
}

// modelRowHint is the text editor's placeholder for the row.
func (m agentMgrModel) modelRowHint(r projectModelRow) string {
	if r.fallbacks {
		return "Comma-separated; applies only with " + strings.ToLower(r.kind.name) + " model set"
	}
	hint := "CLI provider model, such as claude/opus, or several separated by commas to balance across; empty inherits the " + m.inheritedModelSource(r.kind)
	if r.kind.model == projFieldUnblockModel {
		hint = "stuck-job watchdog model; empty inherits the " + m.inheritedModelSource(r.kind)
	}
	return hint
}

// applyProjectModelEdit stores value into the job model row targeted by the
// text editor. Clearing a model also clears its fallbacks. It reports
// whether the target was a job model row.
func (m *agentMgrModel) applyProjectModelEdit(value string) bool {
	for _, kind := range projectModelKinds {
		model, fallbacks := kind.fields(&m.project)
		switch m.textTarget {
		case kind.model:
			*model = modelListValue(value)
			if model.Empty() && fallbacks != nil {
				*fallbacks = nil
			}
			return true
		case kind.fallbacks:
			*fallbacks = splitCSV(value)
			return true
		}
	}
	return false
}

// cloneProjectModels copies the project's fallback slices so edits never
// reach the agent draft before Save.
func cloneProjectModels(p *config.ProjectConfig) {
	for _, kind := range projectModelKinds {
		if _, fallbacks := kind.fields(p); fallbacks != nil && *fallbacks != nil {
			*fallbacks = append([]string(nil), (*fallbacks)...)
		}
	}
}

// checkedProjectModels trims the project's job models and checks them as
// config.Validate does: fallbacks need their model, and every model must be
// one of an installed CLI provider.
func (m agentMgrModel) checkedProjectModels(p *config.ProjectConfig) error {
	for _, kind := range projectModelKinds {
		model, fallbacks := kind.fields(p)
		if _, err := config.ParseModelList(model.String()); err != nil {
			return err
		}
		*model = model.Normalized(nil)
		var list []string
		if fallbacks != nil {
			*fallbacks = splitCSV(strings.Join(*fallbacks, ","))
			list = *fallbacks
		}
		if err := config.ValidateModelOverride(m.cfg.Models, kind.prefix, *model, list); err != nil {
			return err
		}
	}
	return nil
}

// modelListValue reads a model row's text: one model, or several separated
// by commas, each optionally followed by *<weight> (issue #2718). Text that
// does not parse is kept whole, so the save reports it.
func modelListValue(value string) config.ModelList {
	list, err := config.ParseModelList(value)
	if err != nil {
		return config.Models(value)
	}
	return list
}
