package projects

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/lsegal/aviary/internal/transcript"
)

// transcriptStore keeps every job's transcript, keyed by the job's
// "target#number" key, under one directory. It is shared by pointer between
// the engine, which records Code Loop's own events, and the runner, which
// records the CLI's output.
type transcriptStore struct {
	dir string
	// mu guards only the map: a transcript is read from disk under its own
	// entry, so opening a long one never holds up another job's.
	mu   sync.Mutex
	logs map[string]*transcriptEntry
	// tails holds the stored events Latest last read for each transcript
	// that is not open, at most maxTails of them, so a polling board reads
	// a finished job's once.
	tails map[string]transcriptTail
}

// maxTails covers the cards of a few dozen open boards.
const maxTails = 512

// transcriptTail is the last limit events of a stored transcript, as of its
// version.
type transcriptTail struct {
	version transcript.Version
	limit   int
	events  []transcript.Event
}

// transcriptEntry is one job's transcript, opened once on first use. log is
// nil until it is open.
type transcriptEntry struct {
	open sync.Once
	log  atomic.Pointer[transcript.Log]
}

// newTranscriptStore keeps transcripts under dir; an empty dir keeps them in
// memory only.
func newTranscriptStore(dir string) *transcriptStore {
	return &transcriptStore{dir: dir, logs: map[string]*transcriptEntry{}, tails: map[string]transcriptTail{}}
}

var unsafeKeyChars = regexp.MustCompile(`[^A-Za-z0-9._-]+`)

// transcriptDirName turns a job key such as "owner/repo#12" into a single
// directory name.
func transcriptDirName(key string) string {
	return strings.Trim(unsafeKeyChars.ReplaceAllString(key, "_"), "_")
}

// For returns the transcript of the job with key, opening it on first use. A
// nil store has no transcripts.
func (s *transcriptStore) For(key string) *transcript.Log {
	if s == nil || key == "" {
		return nil
	}
	s.mu.Lock()
	entry, ok := s.logs[key]
	if !ok {
		entry = &transcriptEntry{}
		s.logs[key] = entry
	}
	s.mu.Unlock()
	entry.open.Do(func() {
		log, err := transcript.Open(s.dirFor(key))
		if err != nil {
			log, _ = transcript.Open("")
		}
		entry.log.Store(log)
	})
	return entry.log.Load()
}

// dirFor is where the transcript of the job with key is stored, "" when
// transcripts are kept in memory only.
func (s *transcriptStore) dirFor(key string) string {
	if s.dir == "" {
		return ""
	}
	return filepath.Join(s.dir, transcriptDirName(key))
}

// Latest returns the last limit events of the job with key. Unlike For it
// does not open a transcript that is not open yet, which parses all of it and
// keeps it in memory: it reads the end of the stored file, so a board's cards
// cost the same however long their jobs ran (issue #2551).
func (s *transcriptStore) Latest(key string, limit int) []transcript.Event {
	if s == nil || key == "" {
		return []transcript.Event{}
	}
	s.mu.Lock()
	entry, tail := s.logs[key], s.tails[key]
	s.mu.Unlock()
	if entry != nil {
		if log := entry.log.Load(); log != nil {
			return log.Events(limit)
		}
	}
	dir := s.dirFor(key)
	version := transcript.StoredVersion(dir)
	if tail.events != nil && tail.limit == limit && tail.version == version {
		return tail.events
	}
	events := transcript.ReadLatest(dir, limit)
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.tails) >= maxTails {
		clear(s.tails)
	}
	s.tails[key] = transcriptTail{version: version, limit: limit, events: events}
	return events
}

// remove forgets the transcript of the job with key and deletes its stored
// copy, for a job cleared from the job store.
func (s *transcriptStore) remove(key string) {
	if s == nil || key == "" {
		return
	}
	s.mu.Lock()
	delete(s.logs, key)
	delete(s.tails, key)
	s.mu.Unlock()
	if s.dir != "" {
		_ = os.RemoveAll(filepath.Join(s.dir, transcriptDirName(key)))
	}
}

// Lookup returns the transcript of the job with key when this run has one,
// opening a stored one from an earlier run.
func (s *transcriptStore) Lookup(key string) *transcript.Log {
	return s.For(key)
}

// jobSystem records one of Code Loop's own events in a job's transcript.
func (w *Engine) jobSystem(key, text string) {
	w.Transcripts.For(key).System(text)
}

// jobEvents records events in a job's transcript.
func (w *Engine) jobEvents(key string, events ...transcript.Event) {
	w.Transcripts.For(key).Add(events...)
}

// transcriptRecorder returns the writer that records a run's raw output and
// its mapped events, or nil when the runner keeps no transcripts.
func (r CommandRunner) transcriptRecorder(issue Issue, format string) *transcript.Recorder {
	log := r.Transcripts.For(issueKey(issue))
	if log == nil {
		return nil
	}
	return log.Recorder(transcript.NewMapper(format))
}
