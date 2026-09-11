package computed

import (
	"context"
	"sync"
	"testing"
)

// One RecomputeManager is shared by every request the routers serve. Before
// the pending map was guarded, concurrent creates killed the whole server with
// "fatal error: concurrent map writes" -- found by running the browser specs
// for three browsers in parallel against one dev server. Run under -race this
// test reports the unguarded access; without -race it can still hit the fatal
// error. It needs no database: ProcessPending on an empty snapshot does no I/O.
func TestRecomputeManagerConcurrentMarkAndProcess(t *testing.T) {
	rm := NewRecomputeManager(nil)
	ctx := context.Background()

	var wg sync.WaitGroup
	for worker := 0; worker < 16; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				rm.MarkForRecompute("test.concurrent", "field", []int64{int64(worker*1000 + i)})
				rm.ClearPending("test.concurrent", "other")
				_ = rm.GetPending()
				if i%50 == 0 {
					// takePending is the locked snapshot ProcessPending uses;
					// calling it directly exercises the same path without a
					// registered compute method or a database.
					rm.takePending()
				}
			}
		}(worker)
	}
	wg.Wait()

	rm.ClearAllPending()
	if pending := rm.GetPending(); len(pending) != 0 {
		t.Fatalf("expected no pending work after ClearAllPending, got %d keys", len(pending))
	}
	_ = ctx
}

// GetPending must hand out a copy: mutating it must not reach the manager.
func TestRecomputeManagerGetPendingReturnsACopy(t *testing.T) {
	rm := NewRecomputeManager(nil)
	rm.MarkForRecompute("test.copy", "field", []int64{1})

	snapshot := rm.GetPending()
	snapshot["test.copy.field"][2] = true
	delete(snapshot, "test.copy.field")

	live := rm.GetPending()
	ids := live["test.copy.field"]
	if len(ids) != 1 || !ids[1] {
		t.Fatalf("mutating the GetPending result changed the manager: %v", live)
	}
}
