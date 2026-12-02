// Command fakeagent stands in for a vendor agent CLI in aviary's own tests.
//
// The real CLIs cannot be exercised in CI: they are not installed on the
// runners and most of them need credentials, so a definition's claim about the
// argv, environment, session ID, and output stream of the agent it describes
// would otherwise be untested. This program is invoked in their place. It
// records every invocation it receives -- argv, working directory, and the
// environment variables it was told to watch -- as one JSON object per line in
// the file named by AVIARY_FAKE_AGENT_RECORD, and then behaves as that
// invocation was configured to.
//
// Everything it does is driven by the environment rather than by flags,
// because the argv is the thing under test and has to arrive exactly as the
// definition rendered it.
//
//	AVIARY_FAKE_AGENT_RECORD   file the invocation records are appended to (required)
//	AVIARY_FAKE_AGENT_STDOUT   text written to stdout, with \n understood
//	AVIARY_FAKE_AGENT_SESSION  session ID announced as "session id: <value>"
//	AVIARY_FAKE_AGENT_CHECKOUT directory announced as AVIARY_CHECKOUT_DIRECTORY=
//	AVIARY_FAKE_AGENT_ENV      comma-separated variables to record
//	AVIARY_FAKE_AGENT_MISSING  0-based invocation that reports a missing session
//	AVIARY_FAKE_AGENT_MISSING_TEXT  what that invocation prints, so a definition
//	                          naming its own missing-session phrase is exercised
//	AVIARY_FAKE_AGENT_FAIL     0-based invocation that exits non-zero
//	AVIARY_FAKE_AGENT_FAIL_TEXT  what that invocation prints, such as a quota
//	                          error
//	AVIARY_FAKE_AGENT_HANG     0-based invocation that keeps running, as an agent
//	                          mid-turn does, until it is killed or
//	                          AVIARY_FAKE_AGENT_HANG_FOR (a Go duration,
//	                          default 30s) passes, then exits cleanly
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// record is one invocation, as the test reads it back.
type record struct {
	Args []string          `json:"args"`
	Dir  string            `json:"dir"`
	Env  map[string]string `json:"env"`
}

func main() {
	path := os.Getenv("AVIARY_FAKE_AGENT_RECORD")
	if path == "" {
		fmt.Fprintln(os.Stderr, "fakeagent: AVIARY_FAKE_AGENT_RECORD is required")
		os.Exit(2)
	}
	index, err := appendRecord(path)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fakeagent:", err)
		os.Exit(2)
	}
	if session := os.Getenv("AVIARY_FAKE_AGENT_SESSION"); session != "" {
		fmt.Printf("session id: %s\n", session)
	}
	if checkout := os.Getenv("AVIARY_FAKE_AGENT_CHECKOUT"); checkout != "" {
		fmt.Printf("AVIARY_CHECKOUT_DIRECTORY=%s\n", checkout)
	}
	if text := os.Getenv("AVIARY_FAKE_AGENT_STDOUT"); text != "" {
		fmt.Println(strings.ReplaceAll(text, `\n`, "\n"))
	}
	if matchesInvocation("AVIARY_FAKE_AGENT_MISSING", index) {
		// The wording is one of the messages aviary watches for when a resume
		// names a session the agent no longer holds, or the one the agent's
		// own definition says it prints instead.
		missing := os.Getenv("AVIARY_FAKE_AGENT_MISSING_TEXT")
		if missing == "" {
			missing = "error: session not found"
		}
		fmt.Fprintln(os.Stderr, missing)
		os.Exit(1)
	}
	if matchesInvocation("AVIARY_FAKE_AGENT_FAIL", index) {
		text := os.Getenv("AVIARY_FAKE_AGENT_FAIL_TEXT")
		if text == "" {
			text = "fakeagent: failing as instructed"
		}
		fmt.Fprintln(os.Stderr, text)
		os.Exit(3)
	}
	if matchesInvocation("AVIARY_FAKE_AGENT_HANG", index) {
		hang, err := time.ParseDuration(os.Getenv("AVIARY_FAKE_AGENT_HANG_FOR"))
		if err != nil {
			hang = 30 * time.Second
		}
		time.Sleep(hang)
	}
}

// appendRecord writes this invocation to the record file and returns how many
// invocations came before it.
func appendRecord(path string) (int, error) {
	index, err := countRecords(path)
	if err != nil {
		return 0, err
	}
	dir, err := os.Getwd()
	if err != nil {
		return 0, err
	}
	entry := record{Args: os.Args[1:], Dir: dir, Env: map[string]string{}}
	for _, name := range strings.Split(os.Getenv("AVIARY_FAKE_AGENT_ENV"), ",") {
		if name = strings.TrimSpace(name); name != "" {
			entry.Env[name] = os.Getenv(name)
		}
	}
	encoded, err := json.Marshal(entry)
	if err != nil {
		return 0, err
	}
	file, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, err
	}
	defer file.Close()
	if _, err := file.Write(append(encoded, '\n')); err != nil {
		return 0, err
	}
	return index, nil
}

func countRecords(path string) (int, error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	defer file.Close()
	count := 0
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		if strings.TrimSpace(scanner.Text()) != "" {
			count++
		}
	}
	return count, scanner.Err()
}

// matchesInvocation reports whether a behaviour configured for a particular
// 0-based invocation applies to this one.
func matchesInvocation(name string, index int) bool {
	value := strings.TrimSpace(os.Getenv(name))
	if value == "" {
		return false
	}
	want, err := strconv.Atoi(value)
	if err != nil {
		return false
	}
	return want == index
}
