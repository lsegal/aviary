package channels

import (
	"fmt"
	"testing"
	"time"
)

func TestReceiptsSeenEmptyKeyIsNeverSeenOrRecorded(t *testing.T) {
	var r receipts
	for i := 0; i < 3; i++ {
		if r.seen("") {
			t.Fatalf("seen(\"\") call %d = true, want false", i+1)
		}
	}
	if len(r.m) != 0 {
		t.Fatalf("empty key recorded: map has %d entries, want 0", len(r.m))
	}
}

func TestReceiptsSeenRecordsAndDetectsRedelivery(t *testing.T) {
	var r receipts
	if r.seen("a") {
		t.Fatal("first seen(a) = true, want false")
	}
	if !r.seen("a") {
		t.Fatal("second seen(a) = false, want true")
	}
	if r.seen("b") {
		t.Fatal("first seen(b) = true, want false")
	}
}

func TestReceiptsSeenExpiredKeyIsRecordedAgain(t *testing.T) {
	r := receipts{m: map[string]time.Time{"a": time.Now().Add(-receiptTTL - time.Second)}}
	before := r.m["a"]
	if r.seen("a") {
		t.Fatal("seen(a) after receiptTTL = true, want false")
	}
	if !r.m["a"].After(before) {
		t.Fatalf("expired key not re-recorded: timestamp %v, want after %v", r.m["a"], before)
	}
	if !r.seen("a") {
		t.Fatal("seen(a) right after re-recording = false, want true")
	}
}

func TestReceiptsSeenPrunesExpiredEntriesFirst(t *testing.T) {
	now := time.Now()
	r := receipts{m: make(map[string]time.Time, maxReceipts+1)}
	const expired = 10
	for i := 0; i < maxReceipts; i++ {
		at := now.Add(-time.Minute)
		if i < expired {
			at = now.Add(-receiptTTL - time.Minute)
		}
		r.m[fmt.Sprintf("old-%d", i)] = at
	}

	if r.seen("new") {
		t.Fatal("seen(new) = true, want false")
	}

	if got, want := len(r.m), maxReceipts+1-expired; got != want {
		t.Fatalf("map has %d entries after pruning, want %d", got, want)
	}
	for i := 0; i < maxReceipts; i++ {
		k := fmt.Sprintf("old-%d", i)
		_, ok := r.m[k]
		if i < expired && ok {
			t.Errorf("expired entry %s was kept", k)
		}
		if i >= expired && !ok {
			t.Errorf("fresh entry %s was pruned while expired entries could go", k)
		}
	}
	if _, ok := r.m["new"]; !ok {
		t.Error("new key was not recorded")
	}
}

func TestReceiptsSeenCapsMapAtMaxReceipts(t *testing.T) {
	now := time.Now()
	r := receipts{m: make(map[string]time.Time, maxReceipts+1)}
	for i := 0; i < maxReceipts; i++ {
		r.m[fmt.Sprintf("fresh-%d", i)] = now.Add(-time.Minute)
	}

	if r.seen("new") {
		t.Fatal("seen(new) = true, want false")
	}

	if got := len(r.m); got != maxReceipts {
		t.Fatalf("map has %d entries, want it capped at %d", got, maxReceipts)
	}
	for k, at := range r.m {
		if now.Sub(at) >= receiptTTL {
			t.Errorf("entry %s is expired but kept", k)
		}
	}
}
