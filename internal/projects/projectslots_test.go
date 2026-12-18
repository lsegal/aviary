package projects

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/lsegal/aviary/internal/projects/core"
)

func mustAcquire(t *testing.T, sem *concurrencySemaphore, project string, n int) {
	t.Helper()
	for i := range n {
		if !sem.tryAcquire(project) {
			t.Fatalf("acquire %d of %s failed", i+1, project)
		}
	}
}

func TestProjectLimitCapsOneProject(t *testing.T) {
	sem := newConcurrencySemaphore(20)
	sem.setProjectLimits(map[string]int{"o/busy": 3})
	mustAcquire(t, sem, "o/busy", 3)
	if sem.tryAcquire("o/busy") {
		t.Fatal("a fourth job of a project limited to 3 took a slot")
	}
	full, reason := sem.projectFull("o/busy")
	if !full || reason != "waits for a free slot in o/busy (3/3 running)" {
		t.Fatalf("projectFull = %v, %q", full, reason)
	}
	// Another project still takes the free global slots.
	mustAcquire(t, sem, "o/quiet", 5)
	if got := sem.free(); got != 12 {
		t.Fatalf("free = %d, want 12", got)
	}
}

func TestProjectLimitsStayUnderGlobalLimit(t *testing.T) {
	sem := newConcurrencySemaphore(20)
	sem.setProjectLimits(map[string]int{"o/a": 15, "o/b": 15})
	mustAcquire(t, sem, "o/a", 15)
	mustAcquire(t, sem, "o/b", 5)
	if sem.tryAcquire("o/b") {
		t.Fatal("a 21st job took a slot under a global limit of 20")
	}
	if full, _ := sem.projectFull("o/b"); full {
		t.Fatal("o/b is waiting on the global limit, not its own")
	}
}

func TestProjectWithoutLimitFallsBackToGlobal(t *testing.T) {
	sem := newConcurrencySemaphore(4)
	sem.setProjectLimits(map[string]int{"o/other": 1})
	mustAcquire(t, sem, "o/plain", 4)
	if sem.tryAcquire("o/plain") {
		t.Fatal("a project without its own limit went past the global limit")
	}
	if full, reason := sem.projectFull("o/plain"); full || reason != "" {
		t.Fatalf("a project without its own limit reported full: %q", reason)
	}
	usage := sem.usage([]string{"o/plain", "o/other"})
	if got := usage["o/plain"]; got != (core.ProjectSlots{Running: 4, Limit: 4}) || got.String() != "4/4 (global)" {
		t.Fatalf("o/plain usage = %+v (%s)", got, got)
	}
	if got := usage["o/other"]; got != (core.ProjectSlots{Running: 0, Limit: 1, Own: true}) || got.String() != "0/1 running" {
		t.Fatalf("o/other usage = %+v (%s)", got, got)
	}
}

func TestProjectLimitAboveGlobalActsAsGlobal(t *testing.T) {
	sem := newConcurrencySemaphore(2)
	sem.setProjectLimits(map[string]int{"o/a": 10})
	if got := sem.usage([]string{"o/a"})["o/a"]; got.Limit != 2 || !got.Own {
		t.Fatalf("usage = %+v, want limit 2 of its own", got)
	}
}

func TestWaitingProjectJobStartsWhenItsProjectFrees(t *testing.T) {
	sem := newConcurrencySemaphore(20)
	sem.setProjectLimits(map[string]int{"o/busy": 1})
	mustAcquire(t, sem, "o/busy", 1)
	acquired := make(chan error, 1)
	go func() { acquired <- sem.acquire(context.Background(), "o/busy") }()
	// A waiting job of a full project does not hold up other projects.
	done := make(chan struct{})
	go func() {
		_ = sem.acquire(context.Background(), "o/quiet")
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("another project's job waited behind a full project")
	}
	select {
	case err := <-acquired:
		t.Fatalf("the full project's job started before a slot of it freed (err: %v)", err)
	case <-time.After(20 * time.Millisecond):
	}
	// Another project's slot freeing does not start it.
	sem.release("o/quiet")
	select {
	case err := <-acquired:
		t.Fatalf("the full project's job started when another project's slot freed (err: %v)", err)
	case <-time.After(20 * time.Millisecond):
	}
	sem.release("o/busy")
	select {
	case err := <-acquired:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("the waiting job did not start once its project's slot freed")
	}
}

func TestRaisingProjectLimitStartsWaitingJob(t *testing.T) {
	sem := newConcurrencySemaphore(20)
	sem.setProjectLimits(map[string]int{"o/busy": 1})
	mustAcquire(t, sem, "o/busy", 1)
	acquired := make(chan error, 1)
	go func() { acquired <- sem.acquire(context.Background(), "o/busy") }()
	time.Sleep(20 * time.Millisecond)
	sem.setProjectLimits(map[string]int{"o/busy": 2})
	select {
	case err := <-acquired:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("raising the project's limit did not start its waiting job")
	}
}

func TestSetProjectConcurrencyAppliesToRunningEngine(t *testing.T) {
	w := &Engine{}
	w.SetProjectConcurrency(map[string]int{"o/a": 2, "o/zero": 0})
	sem := newConcurrencySemaphore(5)
	w.useSlots(sem)
	if got := sem.usage([]string{"o/a", "o/zero"}); !got["o/a"].Own || got["o/zero"].Own {
		t.Fatalf("usage = %+v", got)
	}
	w.SetProjectConcurrency(nil)
	if got := sem.usage([]string{"o/a"}); got["o/a"].Own {
		t.Fatal("clearing the limits left o/a's own")
	}
}

func TestMarkProjectSlotWaitsNamesProjectLimit(t *testing.T) {
	sem := newConcurrencySemaphore(20)
	sem.setProjectLimits(map[string]int{"o/busy": 3})
	mustAcquire(t, sem, "o/busy", 3)
	list := []JobSnapshot{
		{Target: "o/busy", Number: 1, Status: "queued"},
		{Target: "o/busy", Number: 2, Status: "active"},
		{Target: "o/quiet", Number: 3, Status: "queued"},
		{Target: "o/busy", Number: 4, Status: "queued", WaitReason: "already says why"},
	}
	markProjectSlotWaits(list, sem)
	if list[0].WaitReason != "waits for a free slot in o/busy (3/3 running)" {
		t.Fatalf("queued job of a full project: %q", list[0].WaitReason)
	}
	if list[1].WaitReason != "" || list[2].WaitReason != "" || list[3].WaitReason != "already says why" {
		t.Fatalf("other jobs changed: %+v", list[1:])
	}
}

func TestExplainQueuedJobTellsProjectLimitFromGlobal(t *testing.T) {
	snapshot := core.Snapshot{Running: 5, Concurrency: 20, ProjectSlots: map[string]core.ProjectSlots{
		"o/busy":  {Running: 3, Limit: 3, Own: true},
		"o/quiet": {Running: 2, Limit: 20},
	}}
	project := explainJob(core.JobSnapshot{Target: "o/busy", Status: "queued"}, snapshot)
	if !strings.Contains(project, "waits for a free slot in o/busy (3/3 running)") || !strings.Contains(project, "project's own job limit") {
		t.Fatalf("project limit explanation = %q", project)
	}
	global := explainJob(core.JobSnapshot{Target: "o/quiet", Status: "queued"}, snapshot)
	if strings.Contains(global, "o/quiet (") || !strings.Contains(global, "global limit; 5 of 20") {
		t.Fatalf("global limit explanation = %q", global)
	}
}

func TestProjectSlotsUsesOwnLimitOrGlobalFallback(t *testing.T) {
	snapshot := core.Snapshot{ProjectSlots: map[string]core.ProjectSlots{"o/a": {Running: 2}}}
	slots := projectSlots(20, map[string]int{"o/a": 4, "o/big": 50}, nil, snapshot, []string{"o/a", "o/b", "o/big"})
	want := map[string]core.ProjectSlots{
		"o/a":   {Running: 2, Limit: 4, Own: true},
		"o/b":   {Running: 0, Limit: 20},
		"o/big": {Running: 0, Limit: 20, Own: true},
	}
	for target, use := range want {
		if slots[target] != use {
			t.Errorf("%s = %+v, want %+v", target, slots[target], use)
		}
	}
}

func TestFreedSlotsGoToWaitersInOrderPassingOverFullProjects(t *testing.T) {
	sem := newConcurrencySemaphore(2)
	sem.setProjectLimits(map[string]int{"o/busy": 1})
	mustAcquire(t, sem, "o/busy", 1)
	mustAcquire(t, sem, "o/quiet", 1)
	busy := sem.wait("o/busy")
	first := sem.wait("o/quiet")
	second := sem.wait("o/quiet")
	isReady := func(w *slotWaiter) bool {
		select {
		case <-w.ready:
			return true
		default:
			return false
		}
	}
	// o/quiet's slot frees: the busy project's older waiter is passed over
	// for the oldest o/quiet one.
	sem.release("o/quiet")
	if isReady(busy) || !isReady(first) || isReady(second) {
		t.Fatalf("ready busy=%v first=%v second=%v", isReady(busy), isReady(first), isReady(second))
	}
	// A fresh tryAcquire does not jump the queue.
	sem.release("o/quiet")
	if sem.tryAcquire("o/other") {
		t.Fatal("tryAcquire took a slot a waiter could use")
	}
	if !isReady(second) {
		t.Fatal("the second waiter did not get the freed slot")
	}
	sem.release("o/busy")
	sem.release("o/quiet")
	if !isReady(busy) {
		t.Fatal("the busy project's waiter did not start once its slot freed")
	}
	// A waiter given up on returns any slot it was granted.
	late := sem.wait("o/late")
	sem.cancel(late)
	if sem.free() != 1 || len(sem.waiters) != 0 {
		t.Fatalf("free = %d, waiters = %d", sem.free(), len(sem.waiters))
	}
}
