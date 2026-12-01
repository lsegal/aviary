package clidefs

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// TestModelsFromJSONReadsACatalogDocument checks a CLI that prints its whole
// catalog as one JSON object is read through the path the definition names,
// which is how codex answers `codex debug models`.
func TestModelsFromJSONReadsACatalogDocument(t *testing.T) {
	doctor := Doctor{Models: []string{"codex", "debug", "models"}, ModelsJSON: "models[].slug"}
	output := `{"models":[{"slug":"gpt-5.6-sol"},{"slug":"gpt-5.6-terra"}]}`
	if got := strings.Join(doctor.ModelsFrom(output), ","); got != "gpt-5.6-sol,gpt-5.6-terra" {
		t.Errorf("ModelsFrom() = %q, want both slugs in the order printed", got)
	}
}

// TestModelsFromJSONFiltersHiddenCatalogRows checks the key=value selector
// keeps the rows a catalog marks as listed, so a model the CLI hides from its
// own picker is not reported as one to write after --agent.
func TestModelsFromJSONFiltersHiddenCatalogRows(t *testing.T) {
	doctor := Doctor{Models: []string{"codex", "debug", "models"}, ModelsJSON: "models[visibility=list].slug"}
	output := `{"models":[{"slug":"hidden","visibility":"hide"},{"slug":"shown","visibility":"list"}]}`
	if got := strings.Join(doctor.ModelsFrom(output), ","); got != "shown" {
		t.Errorf("ModelsFrom() = %q, want only the listed row", got)
	}
}

// TestModelsFromJSONReadsOneResponseAmongMany checks a probe that talks a
// stdio protocol is read line by line: the answer arrives as one JSON-RPC
// response among a handshake and whatever else the agent prints.
func TestModelsFromJSONReadsOneResponseAmongMany(t *testing.T) {
	doctor := Doctor{
		Models:      []string{"cline", "--acp"},
		ModelsStdin: []string{`{"jsonrpc":"2.0","id":0,"method":"initialize"}`},
		ModelsJSON:  "result.models.availableModels[].modelId",
	}
	output := strings.Join([]string{
		"[acp] starting ACP mode over stdio",
		`{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":1}}`,
		`{"jsonrpc":"2.0","id":1,"result":{"models":{"availableModels":[{"modelId":"anthropic/claude-opus-5"},{"modelId":"openai/gpt-5.6-sol"}]}}}`,
	}, "\n")
	if got := strings.Join(doctor.ModelsFrom(output), ","); got != "anthropic/claude-opus-5,openai/gpt-5.6-sol" {
		t.Errorf("ModelsFrom() = %q, want the ids out of the one response that carries them", got)
	}
}

// TestModelsFromJSONIgnoresOutputThatIsNotTheAnswer checks noise, errors, and
// a document shaped differently produce no models rather than garbage: the
// report tells "listed nothing" from "listed something" and nothing else.
func TestModelsFromJSONIgnoresOutputThatIsNotTheAnswer(t *testing.T) {
	doctor := Doctor{Models: []string{"gemini", "--acp"}, ModelsJSON: "result.models.availableModels[].modelId"}
	for _, output := range []string{
		"",
		"not json at all",
		`{"jsonrpc":"2.0","id":1,"error":{"code":-32000,"message":"API key is missing"}}`,
		`{"jsonrpc":"2.0","id":1,"result":{"models":{"availableModels":[{"name":"no id here"}]}}}`,
	} {
		if models := doctor.ModelsFrom(output); len(models) != 0 {
			t.Errorf("ModelsFrom(%q) = %v, want nothing", output, models)
		}
	}
}

// TestModelsFromLinesStillReadsAPlainList checks the line reader is untouched
// by the JSON path: a CLI that prints one model per line is still read that
// way, filtered by its pattern.
func TestModelsFromLinesStillReadsAPlainList(t *testing.T) {
	doctor := Doctor{Models: []string{"opencode", "models"}, ModelPattern: `^[A-Za-z0-9._-]+/[A-Za-z0-9._/-]+$`}
	output := "Models:\nanthropic/claude-opus-5\nopenai/gpt-5.6-sol\n"
	if got := strings.Join(doctor.ModelsFrom(output), ","); got != "anthropic/claude-opus-5,openai/gpt-5.6-sol" {
		t.Errorf("ModelsFrom() = %q, want the decorated list read as before", got)
	}
}

// TestParseModelPathRejectsMalformedExpressions checks the parser names the
// segment it could not read, so a definition author is told which one is wrong
// rather than left with an empty model list.
func TestParseModelPathRejectsMalformedExpressions(t *testing.T) {
	for _, expr := range []string{"", "   ", "models[", "models[=list].slug", "models[bad].id", ".slug"} {
		if _, err := parseModelPath(expr); err == nil {
			t.Errorf("parseModelPath(%q) error = nil, want it rejected", expr)
		}
	}
}

// TestModelsFromReadsTheRealGeminiSessionResponse pins the answer
// `gemini --acp` actually gives to the handshake `gemini.json` writes, captured
// from gemini-cli 0.58.0. The response carries `modes` beside `models`, and the
// ids are one level under `availableModels`, so this holds the definition's
// `result.models.availableModels[].modelId` to the shape the CLI really sends
// rather than to the one it was inferred to send.
func TestModelsFromReadsTheRealGeminiSessionResponse(t *testing.T) {
	doctor := Doctor{Models: []string{"gemini", "--acp"}, ModelsJSON: "result.models.availableModels[].modelId"}
	output := strings.Join([]string{
		`{"jsonrpc":"2.0","id":0,"result":{"protocolVersion":1,"agentInfo":{"name":"gemini-cli","title":"Gemini CLI","version":"0.58.0"}}}`,
		`{"jsonrpc":"2.0","id":1,"result":{"sessionId":"cd61e326-d31c-44e8-8b35-59875bca8903","modes":{"availableModes":[{"id":"default","name":"Default","description":"Prompts for approval"},{"id":"yolo","name":"YOLO","description":"Auto-approves all tools"}],"currentModeId":"default"},"models":{"availableModels":[{"modelId":"auto","name":"Auto","description":"Let Gemini CLI decide the best model for the task: gemini-3.1-pro-preview, gemini-3.5-flash"},{"modelId":"gemini-3.1-pro-preview","name":"gemini-3.1-pro-preview"},{"modelId":"gemini-3-flash-preview","name":"gemini-3-flash-preview"},{"modelId":"gemini-2.5-pro","name":"gemini-2.5-pro"},{"modelId":"gemini-3.5-flash","name":"gemini-3.5-flash"},{"modelId":"gemini-3.1-flash-lite","name":"gemini-3.1-flash-lite"}],"currentModelId":"auto"}}}`,
	}, "\n")
	want := "auto,gemini-3.1-pro-preview,gemini-3-flash-preview,gemini-2.5-pro,gemini-3.5-flash,gemini-3.1-flash-lite"
	if got := strings.Join(doctor.ModelsFrom(output), ","); got != want {
		t.Errorf("ModelsFrom() = %q, want %q", got, want)
	}
}

// TestModelsFromReadsTheRealMuseCatalogResponse pins the answer `muse serve`
// gives to `model/list`, captured from Muse Code 1.0.2. The ids sit directly on
// the rows rather than under a nested catalog object, and the result carries
// `providerId`, `profileId`, and `source` beside them, so this holds the
// definition's `result.models[].modelId` to the wire shape muse publishes in
// the MSP schema its own binary exports.
func TestModelsFromReadsTheRealMuseCatalogResponse(t *testing.T) {
	doctor := Doctor{Models: []string{"muse", "serve"}, ModelsJSON: "result.models[].modelId"}
	output := strings.Join([]string{
		`{"jsonrpc":"2.0","id":0,"result":{"serverInfo":{"name":"muse","version":"1.0.2"},"sessionDurability":"durable"}}`,
		`{"jsonrpc":"2.0","id":1,"result":{"providerId":"meta","profileId":"tbh","source":"providerCatalog","models":[{"modelId":"muse-1","displayLabel":"muse-1","providerId":"meta","profileId":"tbh","isActive":true,"isDefault":false,"releaseDate":null,"contextLimit":null,"outputLimit":null,"description":null,"cost":null},{"modelId":"muse-1-mini","displayLabel":"muse-1-mini","providerId":"meta","profileId":"tbh","isActive":false,"isDefault":true,"releaseDate":null,"contextLimit":null,"outputLimit":null,"description":null,"cost":null}]}}`,
	}, "\n")
	if got := strings.Join(doctor.ModelsFrom(output), ","); got != "muse-1,muse-1-mini" {
		t.Errorf("ModelsFrom() = %q, want both catalog ids in the order muse lists them", got)
	}
}

// TestModelsFromReadsAnEmptyMuseCatalogAsNothing pins the other answer muse
// really gives, which is the one a machine signed out of the provider gets: the
// call succeeds and the catalog is empty, because muse composes a logged-out
// fallback rather than failing. That has to read as "listed nothing" so the
// report names the command that could not list it, and it is not a shape error
// -- muse's schema documents an empty `models` as a supported answer, and a row
// the catalog marks hidden never reaches the wire either.
func TestModelsFromReadsAnEmptyMuseCatalogAsNothing(t *testing.T) {
	doctor := Doctor{Models: []string{"muse", "serve"}, ModelsJSON: "result.models[].modelId"}
	output := `{"jsonrpc":"2.0","id":1,"result":{"providerId":"meta","profileId":"tbh","source":"bundledCatalog","models":[]}}`
	if models := doctor.ModelsFrom(output); len(models) != 0 {
		t.Errorf("ModelsFrom() = %v, want nothing from an empty catalog", models)
	}
}

// decodeFixture parses a small JSON fixture the way rankedValuesFromJSON
// would, failing the test on a malformed fixture.
func decodeFixture(t *testing.T, text string) any {
	t.Helper()
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		t.Fatalf("fixture %q: %v", text, err)
	}
	return value
}

// TestModelPathExtractWalksEveryShape checks extract on its own, apart from
// extractRanked: each branch of the walk either ends on the strings the path
// names or skips the value without reporting it.
func TestModelPathExtractWalksEveryShape(t *testing.T) {
	cases := []struct {
		name     string
		path     string
		document string
		want     []string
	}{
		{"string leaf is trimmed", "id", `{"id":"  m1  "}`, []string{"m1"}},
		{"blank string leaf is dropped", "id", `{"id":"   "}`, nil},
		{"boolean leaf is formatted", "auth.signedIn", `{"auth":{"signedIn":false}}`, []string{"false"}},
		{"number leaf is not a value", "id", `{"id":7}`, nil},
		{"non-object document", "id", `["m1"]`, nil},
		{"missing field", "id", `{"name":"m1"}`, nil},
		{"nested objects recurse", "result.model.id", `{"result":{"model":{"id":"m1"}}}`, []string{"m1"}},
		{"each over a non-array", "models[].id", `{"models":{"id":"m1"}}`, nil},
		{"each over every element", "models[].id", `{"models":[{"id":"m1"},{"id":"m2"},{"name":"m3"}]}`, []string{"m1", "m2"}},
		{"each over string elements", "models[]", `{"models":["m1"," ","m2"]}`, []string{"m1", "m2"}},
		{
			"filter keeps matching objects only",
			"models[visible=yes].id",
			`{"models":[{"id":"m1","visible":"yes"},"m2",{"id":"m3","visible":"no"},{"id":"m4","visible":true},{"id":"m5"},{"id":"m6","visible":"yes"}]}`,
			[]string{"m1", "m6"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path, err := parseModelPath(tc.path)
			if err != nil {
				t.Fatalf("parseModelPath(%q): %v", tc.path, err)
			}
			got := path.extract(decodeFixture(t, tc.document))
			if len(got) == 0 && len(tc.want) == 0 {
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("extract(%s) = %q, want %q", tc.document, got, tc.want)
			}
		})
	}
}

// TestModelStepSelectsOnlyMatchingObjects checks the filter on an element
// that is not an object is dropped, and an unfiltered step keeps anything.
func TestModelStepSelectsOnlyMatchingObjects(t *testing.T) {
	filtered := modelStep{field: "models", each: true, filterKey: "visible", filterValue: "yes"}
	for _, element := range []any{"yes", 1.0, nil, []any{"yes"}, map[string]any{"visible": "no"}} {
		if filtered.selects(element) {
			t.Errorf("filtered selects(%#v) = true, want false", element)
		}
	}
	if !filtered.selects(map[string]any{"visible": "yes"}) {
		t.Error("filtered selects(visible=yes) = false, want true")
	}
	if !(modelStep{field: "models", each: true}).selects("anything") {
		t.Error("unfiltered selects() = false, want true")
	}
}

// TestRankedValuesFromJSONSkipsWhatItCannotRead checks a malformed path reads
// nothing, a document that is not JSON falls back to its lines, and a line
// that looks like JSON but does not parse is skipped rather than ending the
// scan.
func TestRankedValuesFromJSONSkipsWhatItCannotRead(t *testing.T) {
	if got := rankedValuesFromJSON("models[", "", `{"models":[{"id":"m1"}]}`); got != nil {
		t.Errorf("malformed path = %q, want nil", got)
	}
	output := strings.Join([]string{
		"starting up",
		`{"result":{"models":[{"id":"m2","rank":2}]}`,
		`{"result": not json}`,
		`{"result":{"models":[{"id":"m1","rank":1},{"id":"m3"}]}}`,
		`{"result":{"models":"none"}}`,
	}, "\n")
	got := rankedValuesFromJSON("result.models[].id", "rank", output)
	if want := []string{"m1", "m3"}; !reflect.DeepEqual(got, want) {
		t.Errorf("rankedValuesFromJSON() = %q, want %q", got, want)
	}
}

// TestExtractRankedIgnoresUnusableElements checks the ranked walk drops what
// the plain walk drops: a non-object document, a missing field, an array that
// is not one, filtered-out elements, and a rank that is not a number.
func TestExtractRankedIgnoresUnusableElements(t *testing.T) {
	path, err := parseModelPath("data.models[listed=true]")
	if err != nil {
		t.Fatal(err)
	}
	for _, document := range []string{`"text"`, `{"other":1}`, `{"data":{"models":"m1"}}`, `{"data":[1]}`} {
		if got := path.extractRanked(decodeFixture(t, document), "rank", rankedValue{}); len(got) != 0 {
			t.Errorf("extractRanked(%s) = %v, want nothing", document, got)
		}
	}
	idPath, err := parseModelPath("data.models[listed=true].id")
	if err != nil {
		t.Fatal(err)
	}
	document := decodeFixture(t, `{"data":{"models":["m0",{"id":"m1","listed":"true","rank":"first"},{"id":"m2","listed":"true","rank":3},{"id":"m3","listed":"false","rank":0}]}}`)
	got := sortRanked(idPath.extractRanked(document, "rank", rankedValue{}))
	if want := []string{"m2", "m1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("ranked ids = %q, want %q", got, want)
	}
}
