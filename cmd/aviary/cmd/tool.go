package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"sort"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	internalmcp "github.com/lsegal/aviary/internal/mcp"
	"github.com/lsegal/aviary/internal/store"
)

var toolCmd = &cobra.Command{
	Use:                "tool <name> [--field value ...] [--args '{...}']",
	Short:              "Run any MCP tool by name",
	Long:               "Run any MCP tool by name using schema-driven flags. Use --args for unsupported or complex payloads.",
	DisableFlagParsing: true,
	RunE: func(cmd *cobra.Command, args []string) error {
		saved := saveGlobalFlags()
		rest := applyGlobalFlags(args)
		if len(rest) == 0 || isHelpArg(rest[0]) {
			return writeToolHelp(cmd.Context(), cmd.OutOrStdout())
		}
		if rest[0] == "list" {
			return writeToolCatalog(cmd.Context(), cmd.OutOrStdout())
		}

		tool, rest, err := lookupToolWithGlobalFlags(cmd.Context(), args, rest, saved, firstArg)
		if err != nil {
			return err
		}
		payload, err := parseToolInvocationArgs(tool, rest[1:])
		if errors.Is(err, errToolHelp) {
			return writeSingleToolHelp(cmd.OutOrStdout(), tool)
		}
		if err != nil {
			return err
		}
		out, err := callTool(cmd, activeDispatcher(), tool.Name, payload)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), out)
		return err
	},
}

func init() {
	toolCmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		if len(args) > 0 && !isHelpArg(args[0]) {
			tool, err := lookupTool(cmd.Context(), args[0])
			if err == nil {
				_ = writeSingleToolHelp(cmd.OutOrStdout(), tool)
				return
			}
		}
		_ = writeToolHelp(cmd.Context(), cmd.OutOrStdout())
	})
	rootCmd.AddCommand(toolCmd)
}

func activeDispatcher() *internalmcp.Dispatcher {
	if dispatcher != nil {
		return dispatcher
	}
	if dataDir != "" {
		store.SetDataDir(dataDir)
	}
	return internalmcp.NewDispatcher(resolvedServerURL(), token)
}

func parseToolArgs(raw string) (map[string]any, error) {
	if strings.TrimSpace(raw) == "" {
		return map[string]any{}, nil
	}
	var payload any
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return nil, fmt.Errorf("parsing --args as JSON: %w", err)
	}
	if payload == nil {
		return map[string]any{}, nil
	}
	args, ok := payload.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("--args must be a JSON object")
	}
	return args, nil
}

// errToolHelp is what parseToolInvocationArgs returns when a help token
// stands where a flag is expected: the caller shows the tool's help.
var errToolHelp = errors.New("tool help requested")

// parseToolInvocationArgs turns the flags in rawArgs into the tool's
// arguments. A help token is only a help request where a flag is expected;
// as the value of a field flag, as in --content help, it is sent to the tool.
func parseToolInvocationArgs(tool internalmcp.ToolInfo, rawArgs []string) (map[string]any, error) {
	fields := toolInputFields(tool)
	payload := map[string]any{}

	for i := 0; i < len(rawArgs); i++ {
		arg := rawArgs[i]
		if isHelpArg(arg) {
			return nil, errToolHelp
		}
		if !strings.HasPrefix(arg, "--") {
			return nil, fmt.Errorf("unexpected argument %q; use --<field> <value>", arg)
		}

		name, inlineValue := splitFlagToken(arg)
		var consumedNext bool
		var err error
		if name == "args" {
			consumedNext, err = mergeToolArgsFlag(payload, inlineValue, rawArgs, i)
		} else {
			flag := toolFlagArg{name: name, inlineValue: inlineValue, rawArgs: rawArgs, index: i}
			consumedNext, err = setToolFieldFlag(payload, tool.Name, fields, flag)
		}
		if err != nil {
			return nil, err
		}
		if consumedNext {
			i++
		}
	}

	if err := checkRequiredToolFields(tool, payload); err != nil {
		return nil, err
	}
	return payload, nil
}

// checkRequiredToolFields fails on the first required field payload lacks.
func checkRequiredToolFields(tool internalmcp.ToolInfo, payload map[string]any) error {
	for _, field := range sortedToolFields(tool) {
		if field.Required && payload[field.Name] == nil {
			return fmt.Errorf("--%s is required", field.Name)
		}
	}
	return nil
}

// mergeToolArgsFlag merges the JSON object of the --args flag at rawArgs[i]
// into payload, reading it from the next argument when not given inline. It
// reports whether it consumed the next argument.
func mergeToolArgsFlag(payload map[string]any, inlineValue *string, rawArgs []string, i int) (bool, error) {
	consumedNext := false
	if inlineValue == nil {
		if i+1 >= len(rawArgs) {
			return false, fmt.Errorf("--args requires a JSON object value")
		}
		inlineValue = &rawArgs[i+1]
		consumedNext = true
	}
	argsPayload, err := parseToolArgs(*inlineValue)
	if err != nil {
		return false, err
	}
	maps.Copy(payload, argsPayload)
	return consumedNext, nil
}

// toolFlagArg is a --name flag found at rawArgs[index], with its value when
// it was given inline as --name=value.
type toolFlagArg struct {
	name        string
	inlineValue *string
	rawArgs     []string
	index       int
}

// setToolFieldFlag parses the value of the schema field flag into payload. It
// reports whether it consumed the next argument.
func setToolFieldFlag(payload map[string]any, toolName string, fields map[string]toolField, flag toolFlagArg) (bool, error) {
	field, ok := fields[flag.name]
	if !ok {
		return false, fmt.Errorf("unknown flag --%s for tool %q", flag.name, toolName)
	}
	value, consumedNext, err := parseToolFieldArg(field, flag.inlineValue, flag.rawArgs, flag.index)
	if err != nil {
		return false, err
	}
	payload[flag.name] = value
	return consumedNext, nil
}

type toolField struct {
	Name        string
	Required    bool
	Schema      map[string]any
	Type        string
	ItemType    string
	Description string
}

func toolInputFields(tool internalmcp.ToolInfo) map[string]toolField {
	required := map[string]struct{}{}
	schema := toolInputSchema(tool)
	if rawRequired, ok := schema["required"].([]any); ok {
		for _, item := range rawRequired {
			if name, ok := item.(string); ok {
				required[name] = struct{}{}
			}
		}
	} else if rawRequired, ok := schema["required"].([]string); ok {
		for _, name := range rawRequired {
			required[name] = struct{}{}
		}
	}

	properties, _ := schema["properties"].(map[string]any)
	fields := make(map[string]toolField, len(properties))
	for name, raw := range properties {
		prop, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		_, isRequired := required[name]
		fields[name] = toolField{
			Name:        name,
			Required:    isRequired,
			Schema:      prop,
			Type:        schemaType(prop),
			ItemType:    arrayItemType(prop),
			Description: strings.TrimSpace(stringValue(prop["description"])),
		}
	}
	return fields
}

func sortedToolFields(tool internalmcp.ToolInfo) []toolField {
	fields := toolInputFields(tool)
	out := make([]toolField, 0, len(fields))
	for _, field := range fields {
		out = append(out, field)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func parseToolFieldArg(field toolField, inlineValue *string, rawArgs []string, index int) (any, bool, error) {
	if field.Type == "boolean" {
		if inlineValue == nil && (index+1 >= len(rawArgs) || strings.HasPrefix(rawArgs[index+1], "--")) {
			return true, false, nil
		}
	}

	valueText := ""
	consumedNext := false
	if inlineValue != nil {
		valueText = *inlineValue
	} else {
		if index+1 >= len(rawArgs) {
			return nil, false, fmt.Errorf("--%s requires a value", field.Name)
		}
		valueText = rawArgs[index+1]
		consumedNext = true
	}

	value, err := parseToolFieldValue(field, valueText)
	if err != nil {
		return nil, false, err
	}
	return value, consumedNext, nil
}

func parseToolFieldValue(field toolField, value string) (any, error) {
	switch field.Type {
	case "string", "":
		return value, nil
	case "integer":
		parsed, err := strconv.Atoi(value)
		if err != nil {
			return nil, fmt.Errorf("--%s must be an integer", field.Name)
		}
		return parsed, nil
	case "number":
		parsed, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return nil, fmt.Errorf("--%s must be a number", field.Name)
		}
		return parsed, nil
	case "boolean":
		parsed, err := strconv.ParseBool(value)
		if err != nil {
			return nil, fmt.Errorf("--%s must be true or false", field.Name)
		}
		return parsed, nil
	case "array":
		parts := splitCommaSeparated(value)
		items := make([]any, 0, len(parts))
		itemField := toolField{Name: field.Name, Type: field.ItemType}
		for _, part := range parts {
			item, err := parseToolFieldValue(itemField, part)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		return items, nil
	case "object":
		return nil, fmt.Errorf("--%s is not supported as a flat flag; use --args", field.Name)
	default:
		return nil, fmt.Errorf("--%s uses unsupported type %q; use --args", field.Name, field.Type)
	}
}

func splitCommaSeparated(value string) []string {
	if strings.TrimSpace(value) == "" {
		return []string{}
	}
	parts := strings.Split(value, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func splitFlagToken(token string) (string, *string) {
	name := strings.TrimPrefix(token, "--")
	if key, value, ok := strings.Cut(name, "="); ok {
		return key, &value
	}
	return name, nil
}

func toolInputSchema(tool internalmcp.ToolInfo) map[string]any {
	schema, ok := tool.InputSchema.(map[string]any)
	if !ok || schema == nil {
		return map[string]any{}
	}
	return schema
}

func schemaType(schema map[string]any) string {
	raw := schema["type"]
	switch value := raw.(type) {
	case string:
		if value != "null" {
			return value
		}
	case []any:
		for _, item := range value {
			if text, ok := item.(string); ok && text != "null" {
				return text
			}
		}
	case []string:
		for _, item := range value {
			if item != "null" {
				return item
			}
		}
	}
	if _, ok := schema["items"]; ok {
		return "array"
	}
	return ""
}

func arrayItemType(schema map[string]any) string {
	items, ok := schema["items"].(map[string]any)
	if !ok {
		return "string"
	}
	itemType := schemaType(items)
	if itemType == "" {
		return "string"
	}
	return itemType
}

func lookupTool(ctx context.Context, name string) (internalmcp.ToolInfo, error) {
	tools, err := activeDispatcher().ListTools(ctx)
	if err != nil {
		return internalmcp.ToolInfo{}, err
	}
	for _, tool := range tools {
		if tool.Name == name {
			return tool, nil
		}
	}
	return internalmcp.ToolInfo{}, fmt.Errorf("tool %q is not available", name)
}

// toolHelpIntro is the text writeToolHelp prints ahead of the tool catalog.
var toolHelpIntro = []string{
	"Run any MCP tool by name using schema-driven flags. Use --args for unsupported or complex payloads.",
	"",
	"Usage:",
	"  aviary tool <name> --field value [--field value ...]",
	"  aviary tool <name> --args '{\"key\":\"value\"}'",
	"  aviary tool list",
	"",
	"Notes:",
	"  Arrays use comma-separated values, for example --command gmail,list.",
	"  Boolean flags can be passed as --flag or --flag=false.",
	"",
	"Available Tools:",
}

func writeToolHelp(ctx context.Context, out io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}
	for _, line := range toolHelpIntro {
		if _, err := fmt.Fprintln(out, line); err != nil {
			return err
		}
	}
	if err := writeToolCatalog(ctx, out); err != nil {
		_, writeErr := fmt.Fprintf(out, "  unavailable: %v\n", err)
		if writeErr != nil {
			return writeErr
		}
	}
	return nil
}

func writeSingleToolHelp(out io.Writer, tool internalmcp.ToolInfo) error {
	_, err := fmt.Fprintf(out, "%s\n", tool.Name)
	if err != nil {
		return err
	}
	if desc := strings.TrimSpace(tool.Description); desc != "" {
		_, err = fmt.Fprintf(out, "  %s\n\n", desc)
	} else {
		_, err = fmt.Fprintln(out)
	}
	if err != nil {
		return err
	}

	fields := sortedToolFields(tool)
	if err := writeToolUsage(out, tool.Name, fields); err != nil {
		return err
	}
	if len(fields) == 0 {
		_, err = fmt.Fprintln(out, "\nThis tool does not declare any input flags.")
		return err
	}
	return writeToolFlags(out, fields)
}

// writeToolUsage writes a tool's usage line with a placeholder per field.
func writeToolUsage(out io.Writer, name string, fields []toolField) error {
	if _, err := fmt.Fprintf(out, "Usage:\n  aviary tool %s", name); err != nil {
		return err
	}
	for _, field := range fields {
		placeholder := "<value>"
		switch field.Type {
		case "boolean":
			placeholder = "[=true|false]"
		case "array":
			placeholder = "<a,b,c>"
		}
		format := " [--%s %s]"
		if field.Required {
			format = " --%s %s"
		}
		if _, err := fmt.Fprintf(out, format, field.Name, placeholder); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintln(out, " [--args '{...}']")
	return err
}

// writeToolFlags writes the Flags section: each field's type, whether it is
// required, and its description.
func writeToolFlags(out io.Writer, fields []toolField) error {
	if _, err := fmt.Fprintln(out, "\nFlags:"); err != nil {
		return err
	}
	for _, field := range fields {
		kind := field.Type
		if kind == "array" {
			kind = field.ItemType + " list"
		}
		label := fmt.Sprintf("  --%-22s %s", field.Name, kind)
		if field.Required {
			label += " required"
		}
		if field.Description != "" {
			label += "  " + field.Description
		}
		if _, err := fmt.Fprintln(out, label); err != nil {
			return err
		}
	}
	return nil
}

func writeToolCatalog(ctx context.Context, out io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}
	tools, err := activeDispatcher().ListTools(ctx)
	if err != nil {
		return err
	}
	sort.Slice(tools, func(i, j int) bool {
		return tools[i].Name < tools[j].Name
	})
	for _, tool := range tools {
		desc := strings.TrimSpace(tool.Description)
		if desc == "" {
			desc = "No description available."
		}
		if _, err := fmt.Fprintf(out, "  %-28s %s\n", tool.Name, desc); err != nil {
			return err
		}
	}
	return nil
}

// firstArg returns the first of args, or "" when there are none.
func firstArg(args []string) string {
	if len(args) == 0 {
		return ""
	}
	return args[0]
}

func isHelpArg(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "help"
}

func stringValue(value any) string {
	text, _ := value.(string)
	return text
}
