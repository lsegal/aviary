package projects

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

func TestReservedSlotStaysFreeForItsProject(t *testing.T) {
	sem := newConcurrencySemaphore(4)
	sem.setProjectReserves(map[string]int{"o/quiet": 1})
	mustAcquire(t, sem, "o/busy", 3)
	if sem.tryAcquire("o/busy") {
		t.Fatal("a busy project took the slot reserved for o/quiet")
	}
	held, reason := sem.heldForOthers("o/busy")
	if !held || reason != "waits for a free slot: the 1 free slot(s) are reserved for other projects, such as o/quiet" {
		t.Fatalf("heldForOthers = %v, %q", held, reason)
	}
	// The quiet project starts at once, though every other slot is busy.
	mustAcquire(t, sem, "o/quiet", 1)
	if sem.tryAcquire("o/quiet") {
		t.Fatal("a fifth job took a slot under a global limit of 4")
	}
	if held, _ := sem.heldForOthers("o/busy"); held {
		t.Fatal("o/busy waits on the global limit once every slot is in use, not on a reservation")
	}
}

func TestReservedProjectUsesSharedSlotsPastItsReserve(t *testing.T) {
	sem := newConcurrencySemaphore(4)
	sem.setProjectReserves(map[string]int{"o/quiet": 1})
	// Past its reserve the project shares the unreserved slots like any
	// other, and a project with a reservation is not held back by it.
	mustAcquire(t, sem, "o/quiet", 4)
	if got := sem.usage([]string{"o/quiet"})["o/quiet"]; got != (core.ProjectSlots{Running: 4, Limit: 4, Reserved: 1}) {
		t.Fatalf("usage = %+v", got)
	}
}

func TestReservationWithProjectAndGlobalLimits(t *testing.T) {
	sem := newConcurrencySemaphore(6)
	sem.setProjectLimits(map[string]int{"o/a": 2, "o/busy": 6})
	sem.setProjectReserves(map[string]int{"o/a": 5, "o/b": 1})
	// o/a's reserve is capped at its own limit of 2, so with o/b's 1, three
	// slots are held back from o/busy.
	mustAcquire(t, sem, "o/busy", 3)
	if sem.tryAcquire("o/busy") {
		t.Fatal("o/busy took a reserved slot")
	}
	mustAcquire(t, sem, "o/a", 2)
	if sem.tryAcquire("o/a") {
		t.Fatal("o/a went past its own limit")
	}
	if full, _ := sem.projectFull("o/a"); !full {
		t.Fatal("o/a should wait on its own limit")
	}
	if held, _ := sem.heldForOthers("o/a"); held {
		t.Fatal("o/a waits on its own limit, not on a reservation")
	}
	mustAcquire(t, sem, "o/b", 1)
	if got := sem.free(); got != 0 {
		t.Fatalf("free = %d, want 0", got)
	}
	usage := sem.usage([]string{"o/a", "o/b", "o/busy"})
	if usage["o/a"].Reserved != 2 || usage["o/b"].Reserved != 1 || usage["o/busy"].Reserved != 0 {
		t.Fatalf("usage = %+v", usage)
	}
}

func TestWaiterPassedOverForReservedSlot(t *testing.T) {
	sem := newConcurrencySemaphore(2)
	sem.setProjectReserves(map[string]int{"o/quiet": 1})
	mustAcquire(t, sem, "o/busy", 1)
	busy := sem.wait("o/busy")
	select {
	case <-busy.ready:
		t.Fatal("o/busy's waiter took the reserved slot")
	default:
	}
	// A later waiter of the reserved project goes ahead of the older one.
	quiet := sem.wait("o/quiet")
	select {
	case <-quiet.ready:
	case <-time.After(time.Second):
		t.Fatal("o/quiet's waiter did not get its reserved slot")
	}
	// Once o/busy's job ends, its waiter gets the unreserved slot.
	sem.release("o/busy")
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := sem.await(ctx, busy); err != nil {
		t.Fatalf("o/busy's waiter never got the freed slot: %v", err)
	}
}

func TestRemovingReservationFreesSlot(t *testing.T) {
	sem := newConcurrencySemaphore(2)
	sem.setProjectReserves(map[string]int{"o/quiet": 1})
	mustAcquire(t, sem, "o/busy", 1)
	waiter := sem.wait("o/busy")
	sem.setProjectReserves(nil)
	select {
	case <-waiter.ready:
	case <-time.After(time.Second):
		t.Fatal("removing the reservation did not hand the slot to the waiter")
	}
}

func TestNoReservationKeepsBehavior(t *testing.T) {
	sem := newConcurrencySemaphore(3)
	sem.setProjectReserves(map[string]int{})
	mustAcquire(t, sem, "o/a", 3)
	if held, reason := sem.heldForOthers("o/a"); held || reason != "" {
		t.Fatalf("heldForOthers = %v, %q", held, reason)
	}
	if got := sem.usage([]string{"o/a"})["o/a"].String(); got != "3/3 (global)" {
		t.Fatalf("String = %q", got)
	}
}

func TestReservedWaitMarkedAndExplained(t *testing.T) {
	sem := newConcurrencySemaphore(2)
	sem.setProjectReserves(map[string]int{"o/quiet": 1})
	mustAcquire(t, sem, "o/busy", 1)
	list := []JobSnapshot{{Target: "o/busy", Status: "queued"}}
	markProjectSlotWaits(list, sem)
	if !strings.Contains(list[0].WaitReason, "reserved for other projects, such as o/quiet") {
		t.Fatalf("WaitReason = %q", list[0].WaitReason)
	}
	text := explainJob(list[0], core.Snapshot{Running: 1, Concurrency: 2})
	if !strings.Contains(text, "reservation keeps those slots free") || !strings.Contains(text, "o/quiet") {
		t.Fatalf("explain = %q", text)
	}
	if got := (core.ProjectSlots{Running: 0, Limit: 2, Reserved: 1}).String(); got != "0/2 (global), 1 reserved" {
		t.Fatalf("String = %q", got)
	}
}

func TestProjectSlotsReportReserve(t *testing.T) {
	slots := projectSlots(4, map[string]int{"o/a": 1}, map[string]int{"o/a": 3, "o/b": 2}, core.Snapshot{}, []string{"o/a", "o/b", "o/c"})
	if slots["o/a"].Reserved != 1 || slots["o/b"].Reserved != 2 || slots["o/c"].Reserved != 0 {
		t.Fatalf("projectSlots = %+v", slots)
	}
}
