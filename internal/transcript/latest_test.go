package transcript

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadLatestMatchesAnOpenedLog(t *testing.T) {
	for _, tc := range []struct{ events, size, limit int }{
		{events: 3, size: 10, limit: 40},
		{events: 40, size: 10, limit: 40},
		{events: 41, size: 10, limit: 40},
		{events: 500, size: 10, limit: 1},
		// The events asked for take several chunks.
		{events: 200, size: latestChunk / 10, limit: 40},
		{events: 3, size: 2 * latestChunk, limit: 2},
	} {
		t.Run(fmt.Sprintf("%+v", tc), func(t *testing.T) {
			dir := t.TempDir()
			log, err := Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			for i := range tc.events {
				log.System(fmt.Sprintf("%d %s", i, strings.Repeat("x", tc.size)))
			}
			want, got := log.Events(tc.limit), ReadLatest(dir, tc.limit)
			if len(got) != len(want) {
				t.Fatalf("got %d events, want %d", len(got), len(want))
			}
			for i := range want {
				if got[i].Text != want[i].Text {
					t.Fatalf("event %d = %.20q, want %.20q", i, got[i].Text, want[i].Text)
				}
			}
		})
	}
}

func TestReadLatestSkipsAPartLine(t *testing.T) {
	dir := t.TempDir()
	log, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	log.System("one")
	log.System("two")
	f, err := os.OpenFile(filepath.Join(dir, eventsFile), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString(`{"kind":"sys`)
	_ = f.Close()
	if got := ReadLatest(dir, 2); len(got) != 2 || got[0].Text != "one" || got[1].Text != "two" {
		t.Errorf("got %v, want both whole events", got)
	}
}

func TestReadLatestWithoutATranscript(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	for _, dir := range []string{"", missing} {
		if got := ReadLatest(dir, 5); got == nil || len(got) != 0 {
			t.Errorf("ReadLatest(%q) = %v, want an empty list", dir, got)
		}
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Error("reading created the directory")
	}
}
