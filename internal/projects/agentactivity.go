package projects

import (
	"bytes"
	"io"
	"regexp"
	"strconv"
	"sync"
)

// agentActivityWriter passes an agent's raw stream through untouched while
// reporting what the board needs to know about the run at once (issue
// #2128): the agent's first output, which ends the job's Starting phase, and
// each pull request in the issue's repository whose URL the output names,
// such as the one gh pr create printed, so the engine reads the job's pull
// request back without waiting for its watch's next tick.
type agentActivityWriter struct {
	mu       sync.Mutex
	output   io.Writer
	buffer   []byte
	onUpdate func(AgentSession)
	// pullRequest matches a pull request URL in the issue's repository; nil
	// when the repository is unknown.
	pullRequest *regexp.Regexp
	active      bool
	seen        map[int]bool
}

func newAgentActivityWriter(output io.Writer, repository string, onUpdate func(AgentSession)) *agentActivityWriter {
	w := &agentActivityWriter{output: output, onUpdate: onUpdate, seen: map[int]bool{}}
	if repository != "" {
		w.pullRequest = regexp.MustCompile(`(?i)github\.com/` + regexp.QuoteMeta(repository) + `/pull/(\d+)`)
	}
	return w
}

func (w *agentActivityWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	if !w.active && len(bytes.TrimSpace(p)) > 0 {
		w.active = true
		w.onUpdate(AgentSession{Active: true})
	}
	w.buffer = append(w.buffer, p...)
	for {
		newline := bytes.IndexByte(w.buffer, '\n')
		if newline < 0 {
			break
		}
		w.scan(w.buffer[:newline])
		w.buffer = w.buffer[newline+1:]
	}
	w.mu.Unlock()
	return w.output.Write(p)
}

// Flush scans a final line the stream left without a newline.
func (w *agentActivityWriter) Flush() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.buffer) != 0 {
		w.scan(w.buffer)
		w.buffer = nil
	}
}

// scan reports each pull request one line names that it has not reported yet.
// w.mu must be held.
func (w *agentActivityWriter) scan(line []byte) {
	if w.pullRequest == nil {
		return
	}
	for _, match := range w.pullRequest.FindAllSubmatch(line, -1) {
		number, err := strconv.Atoi(string(match[1]))
		if err != nil || number <= 0 || w.seen[number] {
			continue
		}
		w.seen[number] = true
		w.onUpdate(AgentSession{PullRequest: number})
	}
}
