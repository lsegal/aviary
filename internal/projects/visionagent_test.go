package projects

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
)

// visionAgentHelperEnv makes TestVisionAgentHelperProcess act as the agent
// RunAgent starts; its value is the exit code the helper ends with.
const visionAgentHelperEnv = "AVIARY_VISION_AGENT_HELPER"

// TestVisionAgentHelperProcess is the stand-in agent: it writes its working
// directory to stdout and a marker to stderr, then exits with the code the
// test asked for.
func TestVisionAgentHelperProcess(_ *testing.T) {
	code := os.Getenv(visionAgentHelperEnv)
	if code == "" {
		return
	}
	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	fmt.Printf("cwd=%s\n", cwd)
	fmt.Fprintln(os.Stderr, "stderr-marker")
	if code == "1" {
		os.Exit(1)
	}
	os.Exit(0)
}

func runVisionAgentHelper(t *testing.T, code string) (string, error) {
	t.Helper()
	t.Setenv(visionAgentHelperEnv, code)
	args := []string{"-test.run=^TestVisionAgentHelperProcess$"}
	return visionAgentRunner{}.RunAgent(context.Background(), os.Args[0], args)
}

// assertVisionAgentOutput checks the output holds both streams and that the
// agent ran in the system temp directory, outside any checkout.
func assertVisionAgentOutput(t *testing.T, output string) {
	t.Helper()
	if !strings.Contains(output, "stderr-marker") {
		t.Fatalf("output is missing stderr: %q", output)
	}
	var cwd string
	for line := range strings.SplitSeq(output, "\n") {
		if value, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "cwd="); ok {
			cwd = value
		}
	}
	if cwd == "" {
		t.Fatalf("output is missing stdout: %q", output)
	}
	got, err := os.Stat(cwd)
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.Stat(os.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(got, want) {
		t.Fatalf("agent ran in %q, want %q", cwd, os.TempDir())
	}
}

func TestVisionAgentRunAgentReturnsBothStreams(t *testing.T) {
	output, err := runVisionAgentHelper(t, "0")
	if err != nil {
		t.Fatalf("RunAgent: %v (output %q)", err, output)
	}
	assertVisionAgentOutput(t, output)
}

func TestVisionAgentRunAgentReportsFailingExit(t *testing.T) {
	output, err := runVisionAgentHelper(t, "1")
	if err == nil {
		t.Fatalf("RunAgent succeeded for an agent that exited 1 (output %q)", output)
	}
	assertVisionAgentOutput(t, output)
}
