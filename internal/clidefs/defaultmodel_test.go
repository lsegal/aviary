package clidefs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestModelsPriorityJSONOrdersTheList checks a ranked catalog comes back in
// rank order, lowest first, with unranked rows after the ranked ones.
func TestModelsPriorityJSONOrdersTheList(t *testing.T) {
	doctor := Doctor{Models: []string{"x"}, ModelsJSON: "models[visibility=list].slug", ModelsPriorityJSON: "priority"}
	output := `{"models":[
		{"slug":"c","visibility":"list","priority":3},
		{"slug":"z","visibility":"list"},
		{"slug":"hidden","visibility":"hide","priority":0},
		{"slug":"a","visibility":"list","priority":1},
		{"slug":"b","visibility":"list","priority":2}]}`
	if got := strings.Join(doctor.ModelsFrom(output), ","); got != "a,b,c,z" {
		t.Errorf("models = %q, want a,b,c,z", got)
	}
	doctor.ModelsPriorityJSON = ""
	if got := strings.Join(doctor.ModelsFrom(output), ","); got != "c,z,a,b" {
		t.Errorf("unranked models = %q, want the printed order", got)
	}
}

// TestDefaultModelConfigValidation checks the new doctor fields reject the
// combinations that would silently do nothing.
func TestDefaultModelConfigValidation(t *testing.T) {
	codex := func() Definition {
		definition, ok := MustBuiltin().Lookup("codex")
		if !ok {
			t.Fatal("no built-in codex")
		}
		return definition
	}
	for name, mutate := range map[string]func(*Definition){
		"priority without modelsJSON": func(d *Definition) { d.Doctor.ModelsJSON = "" },
		"config without configHome":   func(d *Definition) { d.ConfigHome = nil },
		"config without key":          func(d *Definition) { d.Doctor.DefaultModelConfig = &DefaultModelConfig{File: "config.toml"} },
		"config of unknown format": func(d *Definition) {
			d.Doctor.DefaultModelConfig = &DefaultModelConfig{File: "config.yaml", Key: "model"}
		},
	} {
		definition := codex()
		mutate(&definition)
		if err := definition.Validate(); err == nil {
			t.Errorf("%s: Validate() = nil, want an error", name)
		}
	}
	if err := codex().Validate(); err != nil {
		t.Errorf("built-in codex: %v", err)
	}
}

// TestConfiguredModelReadsTopLevelKey checks ConfiguredModel reads the key
// from a TOML or JSON file in the config home, and is empty when the file is
// missing or does not set it.
func TestConfiguredModelReadsTopLevelKey(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FAKE_HOME_1914", dir)
	definition := Definition{
		ConfigHome: &ConfigHome{Env: "FAKE_HOME_1914", Default: "~/.fake"},
		Doctor:     Doctor{DefaultModelConfig: &DefaultModelConfig{File: "config.toml", Key: "model"}},
	}
	if got := definition.ConfiguredModel(); got != "" {
		t.Errorf("missing file = %q, want empty", got)
	}
	write := func(name, body string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("config.toml", "[profiles.x]\nmodel = \"other\"\n")
	if got := definition.ConfiguredModel(); got != "" {
		t.Errorf("profile-only model = %q, want empty", got)
	}
	write("config.toml", "model = \"gpt-6-astra\"\n[profiles.x]\nmodel = \"other\"\n")
	if got := definition.ConfiguredModel(); got != "gpt-6-astra" {
		t.Errorf("toml model = %q", got)
	}
	write("settings.json", `{"model":"m-json"}`)
	definition.Doctor.DefaultModelConfig = &DefaultModelConfig{File: "settings.json", Key: "model"}
	if got := definition.ConfiguredModel(); got != "m-json" {
		t.Errorf("json model = %q", got)
	}
}
