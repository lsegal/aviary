package cmd

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/lsegal/aviary/internal/config"
	"github.com/lsegal/aviary/internal/sessiontarget"
	"github.com/lsegal/aviary/internal/store"
)

type agentMgrMode int

const (
	agentModeList agentMgrMode = iota
	agentModeEditMenu
	agentModeTextEdit
	agentModeChannels
	agentModeChannelEdit
	agentModeAllowFrom
	agentModeAllowFromEdit
	agentModeTasks
	agentModeTaskEdit
	agentModeProjects
	agentModeProjectEdit
	agentModeRemoveConfirm
)

type agentTextTarget int

const (
	agentFieldName agentTextTarget = iota
	agentFieldModel
	agentFieldModelBalance
	agentFieldFallbacks
	agentFieldMemory
	agentFieldMemoryTokens
	agentFieldCompactKeep
	agentFieldRules
	agentFieldWorkingDir
	agentFieldPermissionsPreset
	agentFieldPermissions
	agentFieldDisabledTools
	agentFieldFilesystemAllowedPaths
	agentFieldExecAllowedCommands
	agentFieldExecShell
	chFieldType
	chFieldToken
	chFieldID
	chFieldURL
	chFieldModel
	chFieldFallbacks
	chFieldDeliverTo
	chFieldPrimary
	chFieldDisabledTools
	chFieldGroupChatHistory
	afTextFrom
	afTextAllowedGroups
	afTextMentionPrefixes
	afTextExcludePrefixes
	afTextRestrictTools
	afTextModel
	afTextFallbacks
	taskFieldText
	projFieldTarget
	projFieldFilter
	projFieldFinishedTTL
	projFieldConcurrency
	projFieldReserve
	projFieldReportsAgent
	projFieldReportsTargets
	projFieldReportsEvents
	projFieldModel
	projFieldFallbacks
	projFieldMergeModel
	projFieldMergeFallbacks
	projFieldDiscussModel
	projFieldDiscussFallbacks
	projFieldUnblockModel
	projFieldModelBalance
)

// Agent edit menu item indices.
const (
	editItemName = iota
	editItemModel
	editItemModelBalance
	editItemFallbacks
	editItemMemory
	editItemMemoryTokens
	editItemCompactKeep
	editItemRules
	editItemWorkingDir
	editItemVerbose
	editItemPermissionsPreset
	editItemCLIBuiltinTools
	editItemAllowedTools
	editItemDisabledTools
	editItemFilesystemPaths
	editItemExecCommands
	editItemExecInterpolate
	editItemExecShell
	editItemChannels
	editItemTasks
	editItemProjects
	editItemSave
	editItemBack
)

// Channel editor field indices.
const (
	chItemEnabled = iota
	chItemType
	chItemToken
	chItemID
	chItemURL
	chItemDeliverTo
	chItemPrimary
	chItemAllowFrom
	chItemModel
	chItemFallbacks
	chItemDisabledTools
	chItemGroupChatHistory
	chItemShowTyping
	chItemReactEmoji
	chItemReplyReplies
	chItemReadReceipts
	chItemSeparateSessions
	chItemSave
	chItemBack
)

type agentMgrModel struct {
	cfg         *config.Config
	cfgPath     string
	mode        agentMgrMode
	cursor      int
	editCursor  int
	fieldCursor int
	textTarget  agentTextTarget
	editIdx     int
	channelIdx  int
	taskIdx     int
	projectIdx  int
	allowIdx    int
	isNew       bool
	draft       config.AgentConfig
	channel     config.ChannelConfig
	task        config.TaskConfig
	project     config.ProjectConfig
	taskKey     string
	allowEntry  config.AllowFromEntry
	// typeStash keeps each channel type's connection fields while the
	// channel is edited, so switching Type back restores them.
	typeStash   map[string]channelTypeFields
	textInput   textinput.Model
	width       int
	message     string
	err         string
	pendingInit string
	// removeData is the remove confirmation's "Delete session data and
	// files" choice; it defaults to keeping the data, as in the web UI.
	removeData bool
}

func newAgentMgrModel(cfg *config.Config, cfgPath string) agentMgrModel {
	return agentMgrModel{
		cfg:        cfg,
		cfgPath:    cfgPath,
		editIdx:    -1,
		channelIdx: -1,
		taskIdx:    -1,
		projectIdx: -1,
		textInput:  newInput("", ""),
	}
}

func (m agentMgrModel) Init() tea.Cmd { return nil }

func (m agentMgrModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.textInput.Width = clampInputWidth(m.width)
		return m, nil
	case errMsg:
		m.err = string(msg)
		return m, nil
	case tea.KeyMsg:
		switch m.mode {
		case agentModeList:
			return m.updateList(msg)
		case agentModeEditMenu:
			return m.updateEditMenu(msg)
		case agentModeTextEdit:
			return m.updateTextEdit(msg)
		case agentModeChannels:
			return m.updateChannels(msg)
		case agentModeChannelEdit:
			return m.updateChannelEdit(msg)
		case agentModeAllowFrom:
			return m.updateAllowFrom(msg)
		case agentModeAllowFromEdit:
			return m.updateAllowFromEdit(msg)
		case agentModeTasks:
			return m.updateTasks(msg)
		case agentModeTaskEdit:
			return m.updateTaskEdit(msg)
		case agentModeProjects:
			return m.updateProjects(msg)
		case agentModeProjectEdit:
			return m.updateProjectEdit(msg)
		case agentModeRemoveConfirm:
			return m.updateRemoveConfirm(msg)
		}
	}
	return m, nil
}

func (m agentMgrModel) updateList(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c", "q", "esc":
		return m, tea.Quit
	case "up", "k":
		if m.cursor > 0 {
			m.cursor--
		}
	case "down", "j":
		if m.cursor < len(m.cfg.Agents)-1 {
			m.cursor++
		}
	case "n":
		m.beginEdit(len(m.cfg.Agents), true)
	case "enter", " ":
		if len(m.cfg.Agents) > 0 {
			m.beginEdit(m.cursor, false)
		}
	case "d", "delete":
		if len(m.cfg.Agents) == 0 {
			return m, nil
		}
		m.removeData = false
		m.err = ""
		m.message = ""
		m.mode = agentModeRemoveConfirm
	}
	return m, nil
}

// updateRemoveConfirm handles the Remove Agent confirmation: Space toggles
// deleting the agent's data, Enter or y removes it, Esc or n cancels.
func (m agentMgrModel) updateRemoveConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc", "n", "q":
		m.mode = agentModeList
		m.removeData = false
	case " ", "x":
		m.removeData = !m.removeData
	case "enter", "y":
		return m.removeSelectedAgent()
	}
	return m, nil
}

// removeSelectedAgent removes the agent under the cursor from the config
// and, when the confirmation asked for it, deletes its data through the
// same release agent_delete and config_save use.
func (m agentMgrModel) removeSelectedAgent() (tea.Model, tea.Cmd) {
	m.mode = agentModeList
	if m.cursor < 0 || m.cursor >= len(m.cfg.Agents) {
		return m, nil
	}
	removed := m.cfg.Agents[m.cursor]
	deleteData := m.removeData
	m.removeData = false
	agents := append([]config.AgentConfig(nil), m.cfg.Agents[:m.cursor]...)
	m.cfg.Agents = append(agents, m.cfg.Agents[m.cursor+1:]...)
	if m.cursor > 0 && m.cursor >= len(m.cfg.Agents) {
		m.cursor--
	}
	m.pendingInit = ""
	save := m.saveConfig(nil, nil)
	return m, func() tea.Msg {
		if msg := save(); msg != (savedMsg{}) {
			return msg
		}
		if err := releaseAgentData(removed, deleteData); err != nil {
			return errMsg(fmt.Sprintf("agent %q removed, but its data was not deleted: %v", removed.Name, err))
		}
		return savedMsg{}
	}
}

// releaseAgentData and renameAgentDirs dispose of a removed agent's data and
// move renamed agents' data; tests replace them.
var (
	releaseAgentData = sessiontarget.ReleaseAgent
	renameAgentDirs  = store.RenameMatchingAgentDirs
)

func (m *agentMgrModel) beginEdit(index int, isNew bool) {
	m.isNew = isNew
	m.editIdx = index
	m.editCursor = 0
	m.projectIdx = 0
	m.err = ""
	m.message = ""
	if isNew {
		m.draft = config.AgentConfig{}
	} else {
		m.draft = m.cfg.Agents[index]
		// Copy the lists the editors change in place, so edits stay in the
		// draft until the agent is saved and validated.
		m.draft.Channels = slices.Clone(m.draft.Channels)
		m.draft.Tasks = slices.Clone(m.draft.Tasks)
		m.draft.Projects = slices.Clone(m.draft.Projects)
	}
	m.mode = agentModeEditMenu
}

func (m agentMgrModel) updateEditMenu(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	items := m.editMenuItems()
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = agentModeList
	case "up", "k", "shift+tab":
		if m.editCursor > 0 {
			m.editCursor--
		}
	case "down", "j", "tab":
		if m.editCursor < len(items)-1 {
			m.editCursor++
		}
	case "enter", " ":
		return m.activateEditMenuItem()
	}
	return m, nil
}

func (m agentMgrModel) activateEditMenuItem() (tea.Model, tea.Cmd) {
	if m.editCursor <= editItemVerbose {
		return m.activateAgentFieldItem()
	}
	if m.editCursor <= editItemExecShell {
		return m.activatePermissionsItem()
	}
	switch m.editCursor {
	case editItemChannels:
		m.mode = agentModeChannels
		if m.channelIdx < 0 {
			m.channelIdx = 0
		}
	case editItemTasks:
		m.mode = agentModeTasks
		if m.taskIdx < 0 {
			m.taskIdx = 0
		}
	case editItemProjects:
		m.mode = agentModeProjects
		if m.projectIdx < 0 {
			m.projectIdx = 0
		}
	case editItemSave:
		return m.saveEditedAgent()
	case editItemBack:
		m.mode = agentModeList
	}
	return m, nil
}

// activateAgentFieldItem handles the plain agent fields of the edit menu:
// Verbose toggles, the rest open the text editor.
func (m agentMgrModel) activateAgentFieldItem() (tea.Model, tea.Cmd) {
	switch m.editCursor {
	case editItemName:
		return m.openTextEditor(agentFieldName, m.draft.Name, "assistant")
	case editItemModel:
		return m.openTextEditor(agentFieldModel, m.draft.Model.String(), "provider/model, or several separated by commas to balance across")
	case editItemModelBalance:
		return m.openTextEditor(agentFieldModelBalance, m.draft.ModelBalance, "round_robin or random")
	case editItemFallbacks:
		return m.openTextEditor(agentFieldFallbacks, strings.Join(m.draft.Fallbacks, ", "), "model-a, model-b")
	case editItemMemory:
		return m.openTextEditor(agentFieldMemory, m.draft.Memory, "memory pool")
	case editItemMemoryTokens:
		return m.openTextEditor(agentFieldMemoryTokens, intString(m.draft.MemoryTokens), "0")
	case editItemCompactKeep:
		return m.openTextEditor(agentFieldCompactKeep, intString(m.draft.CompactKeep), "0")
	case editItemRules:
		return m.openTextEditor(agentFieldRules, m.draft.Rules, "inline rules or path")
	case editItemWorkingDir:
		return m.openTextEditor(agentFieldWorkingDir, m.draft.WorkingDir, "~/projects/app")
	case editItemVerbose:
		m.draft.Verbose = toggleBoolPtr(m.draft.Verbose, false)
	}
	return m, nil
}

// activatePermissionsItem handles the permissions fields of the edit menu:
// Exec interpolate and CLI built-in tools toggle, the rest open the text
// editor.
func (m agentMgrModel) activatePermissionsItem() (tea.Model, tea.Cmd) {
	if m.editCursor == editItemCLIBuiltinTools {
		m.toggleCLIBuiltinTools()
		return m, nil
	}
	if m.editCursor == editItemExecInterpolate {
		perms := m.ensureDraftPermissions()
		if perms.Exec == nil {
			perms.Exec = &config.ExecPermissionsConfig{}
		}
		perms.Exec.ShellInterpolate = !perms.Exec.ShellInterpolate
		m.compactDraftPermissions()
		return m, nil
	}
	perms := m.draft.Permissions
	if perms == nil {
		perms = &config.PermissionsConfig{}
	}
	switch m.editCursor {
	case editItemPermissionsPreset:
		current := ""
		if m.draft.Permissions != nil {
			current = string(config.EffectivePermissionsPreset(m.draft.Permissions))
		}
		return m.openTextEditor(agentFieldPermissionsPreset, current, "standard")
	case editItemAllowedTools:
		return m.openTextEditor(agentFieldPermissions, strings.Join(perms.Tools, ", "), "tool_a, tool_b")
	case editItemDisabledTools:
		return m.openTextEditor(agentFieldDisabledTools, strings.Join(perms.DisabledTools, ", "), "tool_a, tool_b")
	case editItemFilesystemPaths:
		current := ""
		if perms.Filesystem != nil {
			current = strings.Join(perms.Filesystem.AllowedPaths, ", ")
		}
		return m.openTextEditor(agentFieldFilesystemAllowedPaths, current, "path-a, !path-b")
	case editItemExecCommands:
		current := ""
		if perms.Exec != nil {
			current = strings.Join(perms.Exec.AllowedCommands, ", ")
		}
		return m.openTextEditor(agentFieldExecAllowedCommands, current, "cmd-a, !cmd-b")
	case editItemExecShell:
		current := ""
		if perms.Exec != nil {
			current = perms.Exec.Shell
		}
		return m.openTextEditor(agentFieldExecShell, current, "pwsh")
	}
	return m, nil
}

func (m agentMgrModel) openTextEditor(target agentTextTarget, value, placeholder string) (tea.Model, tea.Cmd) {
	m.textTarget = target
	m.textInput.SetValue(value)
	m.textInput.CursorEnd()
	m.textInput.Placeholder = placeholder
	m.textInput.Focus()
	m.mode = agentModeTextEdit
	return m, textinput.Blink
}

func (m agentMgrModel) updateTextEdit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.textInput.Blur()
		m.mode = m.parentModeForTextTarget()
		return m, nil
	case "enter":
		return m.applyTextEdit()
	}
	var cmd tea.Cmd
	m.textInput, cmd = m.textInput.Update(msg)
	return m, cmd
}

func (m agentMgrModel) parentModeForTextTarget() agentMgrMode {
	if isAllowFromTextTarget(m.textTarget) {
		return agentModeAllowFromEdit
	}
	switch m.textTarget {
	case chFieldType, chFieldToken, chFieldID, chFieldURL, chFieldModel, chFieldFallbacks,
		chFieldDeliverTo, chFieldPrimary, chFieldDisabledTools, chFieldGroupChatHistory:
		return agentModeChannelEdit
	case taskFieldText:
		return agentModeTaskEdit
	case projFieldTarget, projFieldFilter, projFieldFinishedTTL, projFieldConcurrency, projFieldReserve, projFieldReportsAgent, projFieldReportsTargets, projFieldReportsEvents,
		projFieldModel, projFieldFallbacks, projFieldMergeModel, projFieldMergeFallbacks,
		projFieldDiscussModel, projFieldDiscussFallbacks, projFieldUnblockModel, projFieldModelBalance:
		return agentModeProjectEdit
	default:
		return agentModeEditMenu
	}
}

func (m agentMgrModel) applyTextEdit() (tea.Model, tea.Cmd) {
	value := strings.TrimSpace(m.textInput.Value())
	if m.textTarget == chFieldGroupChatHistory {
		n, err := parseGroupChatHistory(value)
		if err != nil {
			m.err = err.Error()
			return m, nil
		}
		m.err = ""
		m.channel.GroupChatHistory = n
		m.textInput.Blur()
		m.mode = m.parentModeForTextTarget()
		return m, nil
	}
	m.applyFirstTextEdit(value)
	m.textInput.Blur()
	m.mode = m.parentModeForTextTarget()
	return m, nil
}

// applyFirstTextEdit stores value through the first editor that owns the
// text target, falling back to the task editor when none does.
func (m *agentMgrModel) applyFirstTextEdit(value string) {
	for _, apply := range []func(string) bool{
		m.applyAgentTextEdit,
		m.applyPermissionsTextEdit,
		m.applyChannelTextEdit,
		m.applyAllowFromTextEdit,
		m.applyProjectTextEdit,
	} {
		if apply(value) {
			return
		}
	}
	m.applyTaskTextEdit(value)
}

// applyAgentTextEdit stores value into the plain agent draft field targeted by
// the text editor. It reports whether the target was an agent field.
func (m *agentMgrModel) applyAgentTextEdit(value string) bool {
	switch m.textTarget {
	case agentFieldName:
		m.draft.Name = value
	case agentFieldModel:
		m.draft.Model = modelListValue(value)
	case agentFieldModelBalance:
		m.draft.ModelBalance = strings.ToLower(value)
	case agentFieldFallbacks:
		m.draft.Fallbacks = splitCSV(value)
	case agentFieldMemory:
		m.draft.Memory = value
	case agentFieldMemoryTokens:
		m.draft.MemoryTokens = parseInt(value)
	case agentFieldCompactKeep:
		m.draft.CompactKeep = parseInt(value)
	case agentFieldRules:
		m.draft.Rules = value
	case agentFieldWorkingDir:
		m.draft.WorkingDir = value
	default:
		return false
	}
	return true
}

// applyPermissionsTextEdit stores value into the agent draft permissions
// field targeted by the text editor. It reports whether the target was a
// permissions field.
func (m *agentMgrModel) applyPermissionsTextEdit(value string) bool {
	switch m.textTarget {
	case agentFieldPermissionsPreset:
		m.applyPermissionsPreset(value)
		return true
	case agentFieldPermissions:
		m.ensureDraftPermissions().Tools = splitCSV(value)
	case agentFieldDisabledTools:
		m.ensureDraftPermissions().DisabledTools = splitCSV(value)
	case agentFieldFilesystemAllowedPaths:
		allowedPaths := splitCSV(value)
		perms := m.ensureDraftPermissions()
		if len(allowedPaths) == 0 {
			perms.Filesystem = nil
		} else {
			perms.Filesystem = &config.FilesystemPermissionsConfig{AllowedPaths: allowedPaths}
		}
	case agentFieldExecAllowedCommands:
		m.applyExecAllowedCommands(splitCSV(value))
	case agentFieldExecShell:
		m.applyExecShell(value)
	default:
		return false
	}
	m.compactDraftPermissions()
	return true
}

// applyPermissionsPreset sets the draft's permissions preset; standard (or
// empty) clears it. Unknown presets are ignored.
func (m *agentMgrModel) applyPermissionsPreset(value string) {
	switch config.PermissionsPreset(value) {
	case "", config.PermissionsPresetFull, config.PermissionsPresetStandard, config.PermissionsPresetMinimal:
	default:
		return
	}
	if strings.TrimSpace(value) == "" || config.PermissionsPreset(value) == config.PermissionsPresetStandard {
		if m.draft.Permissions != nil {
			m.draft.Permissions.Preset = ""
		}
	} else {
		m.ensureDraftPermissions().Preset = config.PermissionsPreset(value)
	}
	if m.draft.Permissions != nil && config.EffectivePermissionsPreset(m.draft.Permissions) != config.PermissionsPresetFull {
		m.draft.Permissions.CLIBuiltinTools = false
	}
	m.compactDraftPermissions()
}

// cliBuiltinToolsRequiresFull is shown when CLI built-in tools cannot be
// turned on because the effective preset is not Full.
const cliBuiltinToolsRequiresFull = "CLI built-in tools requires the Full permissions preset"

// cliBuiltinToolsHint matches the web Settings warning for the toggle.
const cliBuiltinToolsHint = "Lets a cli/claude or cli/codex agent use the CLI's own shell, file-edit and web tools. " +
	"They run outside Aviary's exec and filesystem policies, so leave this off for agents reachable from Slack, Discord or Signal. " +
	"Requires the Full preset."

// toggleCLIBuiltinTools flips the draft's cli_builtin_tools opt-in. It can
// only be turned on under the Full preset; turning it off always works.
func (m *agentMgrModel) toggleCLIBuiltinTools() {
	if m.draft.Permissions != nil && m.draft.Permissions.CLIBuiltinTools {
		m.draft.Permissions.CLIBuiltinTools = false
		m.err = ""
		m.compactDraftPermissions()
		return
	}
	if m.draft.Permissions == nil || config.EffectivePermissionsPreset(m.draft.Permissions) != config.PermissionsPresetFull {
		m.err = cliBuiltinToolsRequiresFull
		return
	}
	m.draft.Permissions.CLIBuiltinTools = true
	m.err = ""
}

func (m *agentMgrModel) applyExecAllowedCommands(allowedCommands []string) {
	perms := m.ensureDraftPermissions()
	if len(allowedCommands) == 0 {
		if perms.Exec != nil {
			perms.Exec.AllowedCommands = nil
		}
		return
	}
	if perms.Exec == nil {
		perms.Exec = &config.ExecPermissionsConfig{}
	}
	perms.Exec.AllowedCommands = allowedCommands
}

func (m *agentMgrModel) applyExecShell(value string) {
	perms := m.ensureDraftPermissions()
	if strings.TrimSpace(value) == "" {
		if perms.Exec != nil {
			perms.Exec.Shell = ""
		}
		return
	}
	if perms.Exec == nil {
		perms.Exec = &config.ExecPermissionsConfig{}
	}
	perms.Exec.Shell = value
}

// applyChannelTextEdit stores value into the channel draft field targeted by
// the text editor. It reports whether the target was a channel field.
func (m *agentMgrModel) applyChannelTextEdit(value string) bool {
	switch m.textTarget {
	case chFieldType:
		m.setChannelType(value)
	case chFieldToken:
		m.channel.Token = value
	case chFieldID:
		m.channel.ID = value
	case chFieldURL:
		m.channel.URL = value
	case chFieldModel:
		m.channel.Model = value
	case chFieldFallbacks:
		m.channel.Fallbacks = splitCSV(value)
	case chFieldDeliverTo:
		m.channel.DeliverTo = value
	case chFieldPrimary:
		m.channel.Primary = value
	case chFieldDisabledTools:
		m.channel.DisabledTools = splitCSV(value)
	default:
		return false
	}
	return true
}

func (m agentMgrModel) saveEditedAgent() (tea.Model, tea.Cmd) {
	name := strings.TrimSpace(m.draft.Name)
	model := m.draft.Model.String()
	if name == "" {
		m.err = "Agent name cannot be empty"
		return m, nil
	}
	if model == "" {
		m.err = "Agent model cannot be empty"
		return m, nil
	}
	for i, agent := range m.cfg.Agents {
		if agent.Name == name && (m.isNew || i != m.editIdx) {
			m.err = fmt.Sprintf("Agent %q already exists", name)
			return m, nil
		}
	}
	agents := append([]config.AgentConfig(nil), m.cfg.Agents...)
	var renames []store.AgentRename
	if m.isNew {
		agents = append(agents, m.draft)
	} else {
		if from := agents[m.editIdx].Name; from != name {
			renames = []store.AgentRename{{From: from, To: name}}
		}
		agents[m.editIdx] = m.draft
	}
	if !m.validateAgents(agents) {
		return m, nil
	}
	prev := *m.cfg
	m.cfg.Agents = agents
	if m.isNew {
		m.cursor = len(m.cfg.Agents) - 1
		m.pendingInit = name
	} else {
		m.cursor = m.editIdx
		m.pendingInit = ""
	}
	m.mode = agentModeList
	return m, m.saveConfig(&prev, renames)
}

func (m agentMgrModel) updateChannels(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = agentModeEditMenu
	case "up", "k":
		if m.channelIdx > 0 {
			m.channelIdx--
		}
	case "down", "j":
		if m.channelIdx < len(m.draft.Channels)-1 {
			m.channelIdx++
		}
	case "n":
		m.channel = config.ChannelConfig{Type: "signal", AllowFrom: []config.AllowFromEntry{{From: "*"}}}
		m.typeStash = nil
		m.fieldCursor = 0
		m.channelIdx = len(m.draft.Channels)
		m.mode = agentModeChannelEdit
	case "d", "delete":
		if len(m.draft.Channels) == 0 {
			return m, nil
		}
		m.draft.Channels = append(m.draft.Channels[:m.channelIdx], m.draft.Channels[m.channelIdx+1:]...)
		if m.channelIdx > 0 && m.channelIdx >= len(m.draft.Channels) {
			m.channelIdx--
		}
	case "enter", " ":
		if len(m.draft.Channels) == 0 {
			return m, nil
		}
		m.channel = m.draft.Channels[m.channelIdx]
		m.typeStash = nil
		m.fieldCursor = 0
		m.mode = agentModeChannelEdit
	}
	return m, nil
}

func (m agentMgrModel) updateChannelEdit(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	return m.updateFieldEditor(msg, agentModeChannels, len(m.channelFieldLabels()), agentMgrModel.activateChannelField)
}

// updateFieldEditor handles navigation keys for a field list editor: esc
// returns to backMode, arrows move between fieldCount fields, and enter or
// space runs activate on the selected field.
func (m agentMgrModel) updateFieldEditor(msg tea.KeyMsg, backMode agentMgrMode, fieldCount int, activate func(agentMgrModel) (tea.Model, tea.Cmd)) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "esc":
		m.mode = backMode
	case "up", "k", "shift+tab":
		if m.fieldCursor > 0 {
			m.fieldCursor--
		}
	case "down", "j", "tab":
		if m.fieldCursor < fieldCount-1 {
			m.fieldCursor++
		}
	case "enter", " ":
		return activate(m)
	}
	return m, nil
}

func (m agentMgrModel) activateChannelField() (tea.Model, tea.Cmd) {
	switch m.fieldCursor {
	case chItemType:
		return m.openTextEditor(chFieldType, m.channel.Type, "signal")
	case chItemToken:
		return m.openTextEditor(chFieldToken, m.channel.Token, "auth ref or token")
	case chItemID:
		return m.openTextEditor(chFieldID, m.channel.ID, "workspace-bot or +15551234567")
	case chItemURL:
		return m.openTextEditor(chFieldURL, m.channel.URL, "127.0.0.1:7583")
	case chItemDeliverTo:
		return m.openTextEditor(chFieldDeliverTo, m.channel.DeliverTo, "C0123456789 or +15551234567")
	case chItemPrimary:
		return m.openTextEditor(chFieldPrimary, m.channel.Primary, "U0123456789 or +15551234567")
	case chItemAllowFrom:
		return m.openAllowFromList()
	case chItemModel:
		return m.openTextEditor(chFieldModel, m.channel.Model, "provider/model")
	case chItemFallbacks:
		return m.openTextEditor(chFieldFallbacks, strings.Join(m.channel.Fallbacks, ", "), "model-a, model-b")
	case chItemDisabledTools:
		return m.openTextEditor(chFieldDisabledTools, strings.Join(m.channel.DisabledTools, ", "), "tool_a, tool_b")
	case chItemGroupChatHistory:
		return m.openTextEditor(chFieldGroupChatHistory, intString(m.channel.GroupChatHistory),
			fmt.Sprintf("%d (-1 disables)", config.DefaultGroupChatHistory))
	case chItemSave:
		m.saveChannelDraft()
	case chItemBack:
		m.mode = agentModeChannels
	default:
		m.toggleChannelField()
	}
	return m, nil
}

// toggleChannelField flips the boolean channel setting under the cursor.
func (m *agentMgrModel) toggleChannelField() {
	switch m.fieldCursor {
	case chItemEnabled:
		m.channel.Enabled = toggleBoolPtr(m.channel.Enabled, true)
	case chItemShowTyping:
		m.channel.ShowTyping = toggleBoolPtr(m.channel.ShowTyping, true)
	case chItemReactEmoji:
		m.channel.ReactToEmoji = toggleBoolPtr(m.channel.ReactToEmoji, true)
	case chItemReplyReplies:
		m.channel.ReplyToReplies = toggleBoolPtr(m.channel.ReplyToReplies, true)
	case chItemReadReceipts:
		m.channel.SendReadReceipts = toggleBoolPtr(m.channel.SendReadReceipts, true)
	case chItemSeparateSessions:
		m.channel.SeparateTopLevelSessions = toggleBoolPtr(m.channel.SeparateTopLevelSessions, false)
	}
}

// saveChannelDraft stores the channel draft into the agent draft and returns
// to the channel list.
func (m *agentMgrModel) saveChannelDraft() {
	if m.channelIdx >= 0 && m.channelIdx < len(m.draft.Channels) {
		m.draft.Channels[m.channelIdx] = m.channel
	} else {
		m.draft.Channels = append(m.draft.Channels, m.channel)
		m.channelIdx = len(m.draft.Channels) - 1
	}
	m.mode = agentModeChannels
}

// channelTypeFields holds a channel's type-specific connection fields.
type channelTypeFields struct {
	ID, URL, Token string
}

// setChannelType changes the channel draft's type. Like the web UI's
// setChannelType, it clears the type-specific connection fields (id, url,
// token) and restores the values the new type had earlier in this edit, so a
// Slack token never becomes a Signal daemon address.
func (m *agentMgrModel) setChannelType(value string) {
	if value == m.channel.Type {
		return
	}
	if m.typeStash == nil {
		m.typeStash = map[string]channelTypeFields{}
	}
	m.typeStash[m.channel.Type] = channelTypeFields{ID: m.channel.ID, URL: m.channel.URL, Token: m.channel.Token}
	restored := m.typeStash[value]
	m.channel.ID, m.channel.URL, m.channel.Token = restored.ID, restored.URL, restored.Token
	m.channel.Type = value
}

// validateAgents runs config.Validate on the config with agents in place of
// the current agents. An error the change introduces blocks the save and is
// shown in m.err; a new warning is shown in m.message without blocking.
// Findings already present before the change are ignored, as in the schema
// forms.
func (m *agentMgrModel) validateAgents(agents []config.AgentConfig) bool {
	next := *m.cfg
	next.Agents = agents
	before := config.Validate(m.cfg, nil)
	after := config.Validate(&next, nil)
	if msg := newConfigError(before, after); msg != "" {
		m.err = "Not saved: " + msg
		return false
	}
	m.err = ""
	m.message = newConfigWarning(before, after)
	return true
}

// saveConfig writes the config. When prev is the config before an agent
// edit, renamed agents' data directories move with them as a web save moves
// them (#3640): renames lists the Name changes, and an agent whose config
// only changed its name is matched as well.
func (m agentMgrModel) saveConfig(prev *config.Config, renames []store.AgentRename) tea.Cmd {
	cfg := m.cfg
	cfgPath := m.cfgPath
	pendingInit := m.pendingInit
	var next *config.Config
	if prev != nil {
		snapshot := *cfg
		snapshot.Agents = append([]config.AgentConfig(nil), cfg.Agents...)
		next = &snapshot
	}
	return func() tea.Msg {
		if err := config.Save(cfgPath, cfg); err != nil {
			return errMsg(err.Error())
		}
		if err := renameAgentDirs(prev, next, renames); err != nil {
			return errMsg(fmt.Sprintf("config saved, but the agent's data was not moved: %v", err))
		}
		if pendingInit != "" {
			if err := store.SyncAgentTemplate(pendingInit); err != nil {
				return errMsg(err.Error())
			}
		}
		return savedMsg{}
	}
}

func (m agentMgrModel) View() string {
	var b strings.Builder
	b.WriteString(tuiTitleStyle.Render("Agent Manager"))
	b.WriteString("\n")
	b.WriteString(tuiSectionStyle.Render(strings.Repeat("─", maxInt(24, minInt(72, widthOrDefault(m.width)-2)))))
	b.WriteString("\n")
	switch m.mode {
	case agentModeList:
		b.WriteString(m.viewAgentList())
	case agentModeEditMenu:
		b.WriteString(m.viewEditMenu())
	case agentModeTextEdit:
		b.WriteString(m.viewTextEditor())
	case agentModeChannels:
		b.WriteString(m.viewChannels())
	case agentModeChannelEdit:
		b.WriteString(m.viewChannelEditor())
	case agentModeAllowFrom:
		b.WriteString(m.viewAllowFrom())
	case agentModeAllowFromEdit:
		b.WriteString(m.viewAllowFromEditor())
	case agentModeTasks:
		b.WriteString(m.viewTasks())
	case agentModeTaskEdit:
		b.WriteString(m.viewTaskEditor())
	case agentModeProjects:
		b.WriteString(m.viewProjects())
	case agentModeProjectEdit:
		b.WriteString(m.viewProjectEditor())
	case agentModeRemoveConfirm:
		b.WriteString(m.viewRemoveConfirm())
	}
	if m.message != "" {
		b.WriteString("\n" + tuiSuccessStyle.Render(m.message))
	}
	if m.err != "" {
		b.WriteString("\n" + tuiErrorStyle.Render(m.err))
	}
	return b.String()
}

func (m agentMgrModel) viewAgentList() string {
	var b strings.Builder
	if len(m.cfg.Agents) == 0 {
		b.WriteString(tuiDimStyle.Render("No agents configured.") + "\n")
	} else {
		for i, agent := range m.cfg.Agents {
			name := fmtPadRight(agent.Name, 18)
			model := agent.Model.String()
			if i == m.cursor {
				name = tuiSelectedStyle.Render(name)
				model = tuiSelectedStyle.Render(model)
			}
			b.WriteString(tuiCursor(i == m.cursor) + " " + name + "  " + model + "\n")
		}
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Enter edit · n new · d delete · ↑/↓ navigate · Esc/q quit"))
	return b.String()
}

func (m agentMgrModel) viewRemoveConfirm() string {
	var b strings.Builder
	name := ""
	if m.cursor >= 0 && m.cursor < len(m.cfg.Agents) {
		name = m.cfg.Agents[m.cursor].Name
	}
	fmt.Fprintf(&b, "Remove agent %q?\n\n", name)
	check := "[ ]"
	if m.removeData {
		check = "[x]"
	}
	b.WriteString(check + " Delete session data and files\n")
	if m.removeData {
		b.WriteString(tuiDimStyle.Render("  Deletes "+store.AgentDir(name)+": AGENTS.md, MEMORY.md, memory/, notes/, sessions and task files.") + "\n")
	} else {
		b.WriteString(tuiDimStyle.Render("  The agent's data stays in "+store.AgentDir(name)+".") + "\n")
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Space toggle delete data · Enter/y remove · Esc/n cancel"))
	return b.String()
}

func (m agentMgrModel) viewEditMenu() string {
	var b strings.Builder
	b.WriteString(tuiLabelStyle.Render("Editing "+fallback(m.draft.Name, "<new agent>")) + "\n\n")
	for i, item := range m.editMenuItems() {
		label := fmtPadRight(item[0], 18)
		value := item[1]
		if i == m.editCursor {
			label = tuiSelectedStyle.Render(label)
			value = tuiSelectedStyle.Render(value)
		}
		b.WriteString(tuiCursor(i == m.editCursor) + " " + label + "  " + value + "\n")
	}
	if m.editCursor == editItemCLIBuiltinTools {
		b.WriteString("\n" + tuiHelpStyle.Render(cliBuiltinToolsHint) + "\n")
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Enter select · ↑/↓ navigate · Esc back"))
	return b.String()
}

func (m agentMgrModel) viewTextEditor() string {
	return m.textInput.View() + "\n\n" + tuiHelpStyle.Render("Enter save · Esc back")
}

func (m agentMgrModel) viewChannels() string {
	var b strings.Builder
	b.WriteString(tuiLabelStyle.Render("Channels") + "\n\n")
	if len(m.draft.Channels) == 0 {
		b.WriteString(tuiDimStyle.Render("No channels configured.") + "\n")
	} else {
		for i, ch := range m.draft.Channels {
			label := fmtPadRight(ch.Type, 12)
			desc := firstNonEmpty(ch.ID, ch.URL, "(no target)")
			if i == m.channelIdx {
				label = tuiSelectedStyle.Render(label)
				desc = tuiSelectedStyle.Render(desc)
			}
			b.WriteString(tuiCursor(i == m.channelIdx) + " " + label + "  " + desc + "\n")
		}
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Enter edit · n new · d delete · Esc back"))
	return b.String()
}

func (m agentMgrModel) viewChannelEditor() string {
	values := []string{
		boolLabel(config.BoolOr(m.channel.Enabled, true)),
		fallback(m.channel.Type, "signal"),
		m.channel.Token,
		m.channel.ID,
		m.channel.URL,
		m.channel.DeliverTo,
		m.channel.Primary,
		allowFromChannelSummary(m.channel.AllowFrom),
		m.channel.Model,
		strings.Join(m.channel.Fallbacks, ", "),
		strings.Join(m.channel.DisabledTools, ", "),
		groupChatHistoryLabel(m.channel.GroupChatHistory),
		boolLabel(config.BoolOr(m.channel.ShowTyping, true)),
		boolLabel(config.BoolOr(m.channel.ReactToEmoji, true)),
		boolLabel(config.BoolOr(m.channel.ReplyToReplies, true)),
		boolLabel(config.BoolOr(m.channel.SendReadReceipts, true)),
		boolLabel(config.BoolOr(m.channel.SeparateTopLevelSessions, false)),
		"save",
		"back",
	}
	labels := m.channelFieldLabels()
	var b strings.Builder
	b.WriteString(tuiLabelStyle.Render("Channel") + "\n\n")
	for i := range labels {
		label := fmtPadRight(labels[i], 18)
		value := values[i]
		if i == m.fieldCursor {
			label = tuiSelectedStyle.Render(label)
			value = tuiSelectedStyle.Render(value)
		}
		b.WriteString(tuiCursor(i == m.fieldCursor) + " " + label + "  " + value + "\n")
	}
	b.WriteString("\n" + tuiHelpStyle.Render("Enter edit/toggle · ↑/↓ navigate · Esc back"))
	return b.String()
}

func (m agentMgrModel) editMenuItems() [][2]string {
	preset := string(config.PermissionsPresetStandard)
	perms := ""
	disabledTools := ""
	filesystemAllowedPaths := ""
	execAllowedCommands := ""
	execShellInterpolate := boolLabel(false)
	execShell := ""
	cliBuiltinTools := "off (requires Full preset)"
	if m.draft.Permissions != nil {
		preset = string(config.EffectivePermissionsPreset(m.draft.Permissions))
		if preset == string(config.PermissionsPresetFull) {
			cliBuiltinTools = boolLabel(m.draft.Permissions.CLIBuiltinTools)
		}
		perms = strings.Join(m.draft.Permissions.Tools, ", ")
		disabledTools = strings.Join(m.draft.Permissions.DisabledTools, ", ")
		if m.draft.Permissions.Filesystem != nil {
			filesystemAllowedPaths = strings.Join(m.draft.Permissions.Filesystem.AllowedPaths, ", ")
		}
		if m.draft.Permissions.Exec != nil {
			execAllowedCommands = strings.Join(m.draft.Permissions.Exec.AllowedCommands, ", ")
			execShellInterpolate = boolLabel(m.draft.Permissions.Exec.ShellInterpolate)
			execShell = m.draft.Permissions.Exec.Shell
		}
	}
	return [][2]string{
		{"Name", m.draft.Name},
		{"Model", m.draft.Model.String()},
		{"Model balance", fallback(m.draft.ModelBalance, config.ModelBalanceRoundRobin)},
		{"Fallbacks", strings.Join(m.draft.Fallbacks, ", ")},
		{"Memory", m.draft.Memory},
		{"Memory tokens", intString(m.draft.MemoryTokens)},
		{"Compact keep", intString(m.draft.CompactKeep)},
		{"Rules", m.draft.Rules},
		{"Working dir", m.draft.WorkingDir},
		{"Verbose", boolLabel(config.BoolOr(m.draft.Verbose, false))},
		{"Permissions preset", preset},
		{"CLI built-in tools", cliBuiltinTools},
		{"Allowed tools", perms},
		{"Disabled tools", disabledTools},
		{"Filesystem paths", filesystemAllowedPaths},
		{"Exec commands", execAllowedCommands},
		{"Exec interpolate", execShellInterpolate},
		{"Exec shell", execShell},
		{"Channels", fmt.Sprintf("%d configured", len(m.draft.Channels))},
		{"Tasks", fmt.Sprintf("%d configured", len(m.draft.Tasks))},
		{"Projects", fmt.Sprintf("%d configured", len(m.draft.Projects))},
		{"Save", "write config"},
		{"Back", "discard editor"},
	}
}

func (m *agentMgrModel) ensureDraftPermissions() *config.PermissionsConfig {
	if m.draft.Permissions == nil {
		m.draft.Permissions = &config.PermissionsConfig{}
	}
	return m.draft.Permissions
}

func (m *agentMgrModel) compactDraftPermissions() {
	if m.draft.Permissions == nil {
		return
	}
	perms := m.draft.Permissions
	if len(perms.Tools) == 0 {
		perms.Tools = nil
	}
	if len(perms.DisabledTools) == 0 {
		perms.DisabledTools = nil
	}
	if perms.Filesystem != nil && len(perms.Filesystem.AllowedPaths) == 0 {
		perms.Filesystem = nil
	}
	if perms.Exec != nil {
		if len(perms.Exec.AllowedCommands) == 0 {
			perms.Exec.AllowedCommands = nil
		}
		if execPermissionsEmpty(perms.Exec) {
			perms.Exec = nil
		}
	}
	if config.EffectivePermissionsPreset(perms) == config.PermissionsPresetStandard {
		perms.Preset = ""
	}
	if permissionsEmpty(perms) {
		m.draft.Permissions = nil
	}
}

// execPermissionsEmpty reports whether exec permissions grant nothing beyond
// the defaults.
func execPermissionsEmpty(exec *config.ExecPermissionsConfig) bool {
	noCommands := len(exec.AllowedCommands) == 0
	defaultShell := !exec.ShellInterpolate && strings.TrimSpace(exec.Shell) == ""
	return noCommands && defaultShell
}

// permissionsEmpty reports whether perms carries no settings at all.
func permissionsEmpty(perms *config.PermissionsConfig) bool {
	noToolLists := len(perms.Tools) == 0 && len(perms.DisabledTools) == 0
	noSandbox := perms.Filesystem == nil && perms.Exec == nil
	return noToolLists && noSandbox && perms.Preset == "" && !perms.CLIBuiltinTools
}

func (m agentMgrModel) channelFieldLabels() []string {
	return []string{
		"Enabled", "Type", "Token", "ID", "URL", "Deliver to", "Primary", "AllowFrom", "Model", "Fallbacks",
		"Disabled tools", "Group history", "Show typing", "Deliver reactions", "Reply replies", "Read receipts",
		"Separate sessions", "Save", "Back",
	}
}

func splitCSV(value string) []string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parseGroupChatHistory parses a Group chat history value: empty means the
// default (0), otherwise a whole number of at least -1, as in the web UI.
func parseGroupChatHistory(value string) (int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil || n < -1 {
		return 0, fmt.Errorf("group chat history must be a whole number of at least -1, not %s", value)
	}
	return n, nil
}

func parseInt(value string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(value))
	return n
}

func toggleBoolPtr(v *bool, def bool) *bool {
	next := !config.BoolOr(v, def)
	return &next
}

func joinAllowFrom(entries []config.AllowFromEntry) string {
	if len(entries) == 0 {
		return ""
	}
	values := make([]string, 0, len(entries))
	for _, entry := range entries {
		if strings.TrimSpace(entry.From) != "" {
			values = append(values, strings.TrimSpace(entry.From))
		}
	}
	return strings.Join(values, ", ")
}

// groupChatHistoryLabel describes a channel's group chat history setting:
// 0 is the default size and -1 disables it.
func groupChatHistoryLabel(v int) string {
	switch {
	case v == 0:
		return fmt.Sprintf("default (%d)", config.DefaultGroupChatHistory)
	case v < 0:
		return "off"
	}
	return strconv.Itoa(v)
}

func intString(v int) string {
	if v == 0 {
		return ""
	}
	return strconv.Itoa(v)
}

func boolLabel(v bool) string {
	if v {
		return "on"
	}
	return "off"
}

func fallback(v, empty string) string {
	if strings.TrimSpace(v) == "" {
		return empty
	}
	return v
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func runAgentMgr(cfg *config.Config, cfgPath string) error {
	p := tea.NewProgram(newAgentMgrModel(cfg, cfgPath), tea.WithAltScreen())
	final, err := p.Run()
	if err != nil {
		return err
	}
	if fm, ok := final.(agentMgrModel); ok && fm.err != "" {
		return fmt.Errorf("%s", fm.err)
	}
	return nil
}
