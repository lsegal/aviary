package clidefs

import (
	"errors"
	"reflect"
	"testing"
)

// stubExecutable replaces the running-executable lookup for one test.
func stubExecutable(t *testing.T, path string, err error) {
	t.Helper()
	previous := executable
	executable = func() (string, error) { return path, err }
	t.Cleanup(func() { executable = previous })
}

// TestWithAviaryExecutableKeepsBinaryOverride checks an aviary definition that
// names its own binary is returned as given, without consulting the running
// executable.
func TestWithAviaryExecutableKeepsBinaryOverride(t *testing.T) {
	stubExecutable(t, "", errors.New("must not be called"))
	definitions := map[string]any{
		Aviary: map[string]any{"binary": "/opt/aviary", "args": []any{"x"}},
		"mine": map[string]any{"binary": "mine"},
	}
	got := withAviaryExecutable(definitions)
	want := map[string]any{
		Aviary: map[string]any{"binary": "/opt/aviary", "args": []any{"x"}},
		"mine": map[string]any{"binary": "mine"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("withAviaryExecutable = %#v, want %#v", got, want)
	}
}

// TestWithAviaryExecutableMergesOverride checks an aviary override without a
// binary keeps its other fields beside the running executable, copies the
// other definitions, and leaves the caller's map untouched.
func TestWithAviaryExecutableMergesOverride(t *testing.T) {
	stubExecutable(t, "/bin/aviary-test", nil)
	mine := map[string]any{"binary": "mine"}
	definitions := map[string]any{
		Aviary: map[string]any{"args": []any{"--flag"}, "binary": nil},
		"mine": mine,
	}
	got := withAviaryExecutable(definitions)
	want := map[string]any{
		Aviary: map[string]any{"binary": "/bin/aviary-test", "args": []any{"--flag"}},
		"mine": mine,
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("withAviaryExecutable = %#v, want %#v", got, want)
	}
	if input := definitions[Aviary]; !reflect.DeepEqual(input, map[string]any{"args": []any{"--flag"}, "binary": nil}) {
		t.Fatalf("input aviary definition was modified: %#v", input)
	}
}

// TestWithAviaryExecutableNoOverride checks definitions without an aviary
// entry gain one pointing at the running executable.
func TestWithAviaryExecutableNoOverride(t *testing.T) {
	stubExecutable(t, "/bin/aviary-test", nil)
	got := withAviaryExecutable(nil)
	want := map[string]any{Aviary: map[string]any{"binary": "/bin/aviary-test"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("withAviaryExecutable(nil) = %#v, want %#v", got, want)
	}
}

// TestWithAviaryExecutableLookupError checks a failed executable lookup leaves
// the definitions unchanged.
func TestWithAviaryExecutableLookupError(t *testing.T) {
	stubExecutable(t, "", errors.New("no executable"))
	definitions := map[string]any{"mine": map[string]any{"binary": "mine"}}
	got := withAviaryExecutable(definitions)
	if !reflect.DeepEqual(got, map[string]any{"mine": map[string]any{"binary": "mine"}}) {
		t.Fatalf("withAviaryExecutable = %#v, want definitions unchanged", got)
	}
	if _, ok := got[Aviary]; ok {
		t.Fatalf("aviary entry added despite lookup error: %#v", got[Aviary])
	}
}

// TestFromConfigAviaryUsesRunningExecutable checks the loaded registry's
// aviary definition runs the running executable.
func TestFromConfigAviaryUsesRunningExecutable(t *testing.T) {
	stubExecutable(t, "/bin/aviary-test", nil)
	registry, err := FromConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	aviary, ok := registry.Lookup(Aviary)
	if !ok {
		t.Fatal("aviary definition missing")
	}
	if aviary.Binary != "/bin/aviary-test" {
		t.Fatalf("aviary binary = %q, want /bin/aviary-test", aviary.Binary)
	}
}
