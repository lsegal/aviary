package clidefs

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
)

// definitions decodes a cli_definitions section written as JSON, the shape
// aviary.yaml's YAML decodes to.
func definitions(t *testing.T, document string) map[string]any {
	t.Helper()
	var defs map[string]any
	if err := json.Unmarshal([]byte(document), &defs); err != nil {
		t.Fatal(err)
	}
	return defs
}

// TestLoadWithoutDefinitions checks a run with no cli_definitions has exactly
// the built-in agents.
func TestLoadWithoutDefinitions(t *testing.T) {
	registry, err := Load(nil)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	requireRegistered(t, registry, "claude", "codex")
}

// TestConfigOverridesABuiltinFieldByField checks a definition that names a
// built-in replaces only the fields it mentions, so overriding one flag does
// not mean restating the whole agent.
func TestConfigOverridesABuiltinFieldByField(t *testing.T) {
	// The narrowed models list has to admit the default the built-in
	// carries, so the override names one the list allows.
	registry, err := Load(definitions(t, `{"claude":{"binary":"/opt/claude","models":["opus"],"defaultModel":"opus"}}`))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	claude, ok := registry.Lookup("claude")
	if !ok {
		t.Fatal("claude was not registered")
	}
	if claude.Binary != "/opt/claude" {
		t.Fatalf("binary = %q, want the override", claude.Binary)
	}
	if !reflect.DeepEqual(claude.Models.Values(), []string{"opus"}) {
		t.Fatalf("models = %v, want the override", claude.Models)
	}
	// Everything the document did not mention is still the built-in's.
	if claude.Env["CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS"] != "0" {
		t.Fatalf("env = %v, want the built-in's", claude.Env)
	}
	if got := claude.Render(ModeRun, Values{Prompt: "go"}); !reflect.DeepEqual(got, []string{"-p", "--permission-mode", "auto", "--output-format", "stream-json", "--verbose", "go"}) {
		t.Fatalf("argv = %#v, want the built-in template", got)
	}
	requireRegistered(t, registry, "claude", "codex")
}

// TestConfigNullClearsAnInheritedField checks the documented way to remove
// something a built-in declares: give the field as null rather than trying to
// spell an empty value the schema has no syntax for.
func TestConfigNullClearsAnInheritedField(t *testing.T) {
	registry, err := Load(definitions(t, `{"claude":{"env":null,"levels":null}}`))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	claude, _ := registry.Lookup("claude")
	if len(claude.Env) != 0 {
		t.Fatalf("env = %v, want it cleared", claude.Env)
	}
	if claude.Levels.Declared() {
		t.Fatalf("levels = %v, want them cleared", claude.Levels)
	}
	if !claude.AcceptsLevel("blazing") {
		t.Fatal("a cleared allow-list should constrain nothing")
	}
}

// TestConfigRegistersANewAgent checks an unknown name adds an agent rather
// than being rejected for not being one of the built-ins.
func TestConfigRegistersANewAgent(t *testing.T) {
	registry, err := Load(definitions(t, `{"acme":{
		"binary":"acme",
		"session":{"assign":"none"},"output":{"format":"text"},
		"args":{"run":[{"args":["run","{prompt}"]}],"resume":[{"args":["run","{prompt}"]}]}
	}}`))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	requireRegistered(t, registry, "claude", "codex", "acme")
	acme, _ := registry.Lookup("acme")
	if got := acme.Render(ModeRun, Values{Prompt: "go"}); !reflect.DeepEqual(got, []string{"run", "go"}) {
		t.Fatalf("argv = %#v, want the configured template", got)
	}
}

// TestConfigErrorsNameTheAgentAndTheField checks every rejection is loud and
// specific. A definition dropped quietly looks exactly like a typo in an
// agent spec.
func TestConfigErrorsNameTheAgentAndTheField(t *testing.T) {
	for _, test := range []struct {
		name     string
		document string
		wantSubs []string
	}{
		{
			name:     "unknown field",
			document: `{"claude":{"binaries":"claude"}}`,
			wantSubs: []string{"cli_definitions", `agent "claude"`, `unknown field "binaries"`},
		},
		{
			name:     "invalid value",
			document: `{"claude":{"output":{"format":"yaml"}}}`,
			wantSubs: []string{`agent "claude"`, `"output.format"`},
		},
		{
			name:     "unknown condition",
			document: `{"claude":{"args":{"run":[{"when":"sandbox","args":["-x"]}],"resume":[{"args":["-x"]}]}}}`,
			wantSubs: []string{`agent "claude"`, `unknown condition "sandbox"`},
		},
		{
			name:     "key and name disagree",
			document: `{"acme":{"name":"cline"}}`,
			wantSubs: []string{`"acme"`, `"cline"`},
		},
		{
			name:     "not a definition",
			document: `{"acme":["run"]}`,
			wantSubs: []string{"cli_definitions"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			_, err := Load(definitions(t, test.document))
			if err == nil {
				t.Fatal("the definitions were accepted")
			}
			for _, want := range test.wantSubs {
				if !strings.Contains(err.Error(), want) {
					t.Fatalf("error = %v, want it to mention %s", err, want)
				}
			}
		})
	}
}

// TestConfigEmptyAllowListDeclaresNoValue checks the config can say what a
// built-in says: an empty list declares that the agent takes no value for
// that dimension, which is distinct from null, the documented way to clear an
// inherited list back to accepting anything.
func TestConfigEmptyAllowListDeclaresNoValue(t *testing.T) {
	registry, err := Load(definitions(t, `{"codex":{"levels":[]}}`))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	codex, _ := registry.Lookup("codex")
	if !codex.Levels.AcceptsNothing() {
		t.Fatalf("levels = %v, want an agent that takes none", codex.Levels.Values())
	}
	if codex.AcceptsLevel("high") {
		t.Fatal("a level was admitted by an agent that declares none")
	}
	// The rest of the built-in is still inherited through the merge.
	if codex.Binary != "codex" || !codex.Supports(ModeResume) {
		t.Fatalf("codex = %#v, want the built-in's other fields", codex)
	}
}

// TestConfigSetsAndDropsTheDefaultModel checks the config owns the managed
// default: it can point a built-in at another model, and can drop the
// inherited one with null so the agent's own CLI chooses again.
func TestConfigSetsAndDropsTheDefaultModel(t *testing.T) {
	replaced, err := Load(definitions(t, `{"codex":{"defaultModel":"gpt-5.4"}}`))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	codex, _ := replaced.Lookup("codex")
	if got := codex.ModelOrDefault(""); got != "gpt-5.4" {
		t.Fatalf("default model = %q, want the config's", got)
	}
	dropped, err := Load(definitions(t, `{"codex":{"defaultModel":null}}`))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	codex, _ = dropped.Lookup("codex")
	if got := codex.ModelOrDefault(""); got != "" {
		t.Fatalf("default model = %q, want none once the config dropped it", got)
	}
}

// TestConfigRejectsADefaultModelItsOwnAllowListDenies checks the config is
// told which field is wrong rather than aviary running a model the same
// definition says it does not accept.
func TestConfigRejectsADefaultModelItsOwnAllowListDenies(t *testing.T) {
	_, err := Load(definitions(t, `{"codex":{"models":["gpt-5.4"],"defaultModel":"gpt-5.6-sol"}}`))
	if err == nil {
		t.Fatal("Load() error = nil, want the conflicting default rejected")
	}
	if !strings.Contains(err.Error(), "defaultModel") {
		t.Fatalf("Load() error = %v, want it to name the field", err)
	}
}

// TestConfigRejectsDefinitionsThatCannotBeEncoded checks a section holding a
// value JSON has no form for is rejected and named, not dropped.
func TestConfigRejectsDefinitionsThatCannotBeEncoded(t *testing.T) {
	_, err := Load(map[string]any{"acme": map[string]any{"binary": make(chan int)}})
	if err == nil {
		t.Fatal("Load() error = nil, want the unencodable section rejected")
	}
	if !strings.HasPrefix(err.Error(), "cli_definitions: ") {
		t.Fatalf("Load() error = %v, want it to name cli_definitions", err)
	}
}

// TestConfigNullDefinitionKeepsTheBuiltin checks an agent key with no body,
// which YAML decodes to null, overrides nothing: the built-in stays as it was.
func TestConfigNullDefinitionKeepsTheBuiltin(t *testing.T) {
	builtin, err := Builtin()
	if err != nil {
		t.Fatalf("Builtin() error = %v", err)
	}
	want, _ := builtin.Lookup("claude")
	registry, err := Load(definitions(t, `{"claude":null}`))
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	got, ok := registry.Lookup("claude")
	if !ok {
		t.Fatal("claude was not registered")
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("claude = %#v, want the built-in unchanged", got)
	}
	requireRegistered(t, registry, "claude", "codex")
}

// TestConfigNullDefinitionForANewAgentIsRejected checks an unknown agent key
// with no body is not registered as an empty agent: it fails validation and
// names the agent.
func TestConfigNullDefinitionForANewAgentIsRejected(t *testing.T) {
	_, err := Load(definitions(t, `{"acme":null}`))
	if err == nil {
		t.Fatal("Load() error = nil, want the empty agent rejected")
	}
	if !strings.Contains(err.Error(), `agent "acme"`) {
		t.Fatalf("Load() error = %v, want it to name the agent", err)
	}
}

// TestConfigKeyNamesTheAgentWhenTheNameFieldIsUnusable checks a "name" field
// that is not a usable string cannot conflict with the key: the key is the
// agent's name, so the definition still overrides that agent.
func TestConfigKeyNamesTheAgentWhenTheNameFieldIsUnusable(t *testing.T) {
	for _, test := range []struct {
		name     string
		document string
	}{
		{name: "not a string", document: `{"claude":{"name":5,"binary":"/opt/claude"}}`},
		{name: "blank", document: `{"claude":{"name":"  ","binary":"/opt/claude"}}`},
		{name: "matches the key", document: `{"claude":{"name":"claude","binary":"/opt/claude"}}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			registry, err := Load(definitions(t, test.document))
			if err != nil {
				t.Fatalf("Load() error = %v", err)
			}
			claude, ok := registry.Lookup("claude")
			if !ok {
				t.Fatal("claude was not registered")
			}
			if claude.Name != "claude" || claude.Binary != "/opt/claude" {
				t.Fatalf("claude = name %q binary %q, want the key's name and the override", claude.Name, claude.Binary)
			}
			requireRegistered(t, registry, "claude", "codex")
		})
	}
}

// TestDocumentName checks the name a definition document declares, and the
// errors for each way it can fail to declare one.
func TestDocumentName(t *testing.T) {
	for _, test := range []struct {
		name    string
		fields  rawDefinition
		want    string
		wantErr string
	}{
		{name: "declared", fields: rawDefinition{"name": json.RawMessage(`"acme"`)}, want: "acme"},
		{name: "missing", fields: rawDefinition{}, wantErr: `field "name" is required`},
		{name: "not a string", fields: rawDefinition{"name": json.RawMessage(`5`)}, wantErr: `field "name": `},
		{name: "blank", fields: rawDefinition{"name": json.RawMessage(`" \t"`)}, wantErr: `field "name" is required`},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := documentName(test.fields)
			if test.wantErr != "" {
				if err == nil || !strings.HasPrefix(err.Error(), test.wantErr) {
					t.Fatalf("documentName() = %q, %v, want error %q", got, err, test.wantErr)
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("documentName() = %q, %v, want %q", got, err, test.want)
			}
		})
	}
}

// TestLoadReportsBuiltinsThatFailToLoad checks Load names a built-in set it
// cannot read instead of running with no agents at all.
func TestLoadReportsBuiltinsThatFailToLoad(t *testing.T) {
	registry, err := loadFrom(fstest.MapFS{}, definitions(t, `{"claude":{"binary":"/opt/claude"}}`))
	if err == nil {
		t.Fatalf("loadFrom() = %v, want an error", registry)
	}
	if registry != nil {
		t.Fatalf("loadFrom() registry = %v, want nil on error", registry)
	}
	if !strings.Contains(err.Error(), "read built-in agent definitions") {
		t.Fatalf("loadFrom() error = %v, want it to name the built-in definitions", err)
	}
}

// TestLoadRejectsDefinitionsThatAreNotObjects checks a definition written as
// something other than a mapping is refused with the shape the section needs.
func TestLoadRejectsDefinitionsThatAreNotObjects(t *testing.T) {
	_, err := Load(definitions(t, `{"claude":["binary","/opt/claude"]}`))
	if err == nil {
		t.Fatal("Load() error = nil, want the malformed definition refused")
	}
	if !strings.Contains(err.Error(), "cli_definitions must map agent names to definitions") {
		t.Fatalf("Load() error = %v, want the expected shape named", err)
	}
}

// TestMergeRejectsOverrideFieldsThatAreNotJSON checks merge reports an
// override field that is not valid JSON rather than registering a definition
// built from it.
func TestMergeRejectsOverrideFieldsThatAreNotJSON(t *testing.T) {
	registry, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	_, err = merge(registry, override{name: "claude", fields: rawDefinition{"binary": json.RawMessage(`{not json`)}})
	if err == nil {
		t.Fatal("merge() error = nil, want the invalid field refused")
	}
	claude, ok := registry.Lookup("claude")
	if !ok || claude.Binary == "{not json" {
		t.Fatalf("registry claude = %+v, want the built-in untouched", claude)
	}
}
