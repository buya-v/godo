package computed

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/buya-v/godo/internal/testutil"
)

// requestContextKey tags a context with the request that owns it, so a compute
// method can record which request ran it.
type requestContextKey struct{}

// TestConcurrentRequestsKeepSeparatePendingWork is the no-database half of the
// ORM-010 fix: each request gets its own manager, so taking pending work never
// sees another request's marks. It holds every mark until all requests have
// marked, which is the window in which a single shared pending map would let
// the first taker drain everyone else's work.
func TestConcurrentRequestsKeepSeparatePendingWork(t *testing.T) {
	const requests = 8
	const marksPerRequest = 200

	managers := make([]*RecomputeManager, requests)
	for i := range managers {
		managers[i] = NewRecomputeManager(nil)
	}

	var marked sync.WaitGroup
	marked.Add(requests)
	release := make(chan struct{})
	var done sync.WaitGroup
	done.Add(requests)
	errs := make(chan string, requests)

	for i := range managers {
		go func(i int) {
			defer done.Done()
			for j := 0; j < marksPerRequest; j++ {
				managers[i].MarkForRecompute("test.request_isolation", "field", []int64{int64(i*1000 + j)})
			}
			marked.Done()
			<-release

			// takePending is the locked snapshot ProcessPending uses.
			_, taken := managers[i].takePending()
			ids := taken["test.request_isolation.field"]
			if len(ids) != marksPerRequest {
				errs <- fmt.Sprintf("request %d took %d marks, want %d", i, len(ids), marksPerRequest)
				return
			}
			seen := make(map[int64]bool, len(ids))
			for _, id := range ids {
				seen[id] = true
			}
			for j := 0; j < marksPerRequest; j++ {
				if !seen[int64(i*1000+j)] {
					errs <- fmt.Sprintf("request %d is missing its own mark %d", i, i*1000+j)
					return
				}
			}
		}(i)
	}

	marked.Wait()
	close(release)
	done.Wait()
	close(errs)
	for msg := range errs {
		t.Error(msg)
	}
}

// TestConcurrentRequestsProcessOnlyTheirOwnMarks runs two requests, each with
// its own manager, that each mark a record and then recompute concurrently.
// The compute method records which request's context ran it. With one shared
// manager the first ProcessPending drains both marks and the other record's
// compute runs under the wrong request; with a manager per request each runs
// under its own context. PostgreSQL is required because ProcessPending reads
// and writes the records.
func TestConcurrentRequestsProcessOnlyTheirOwnMarks(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	requests := []struct {
		manager *RecomputeManager
		model   string
		table   string
		name    string
		id      int64
	}{
		{manager: NewRecomputeManager(pool), model: "test.req_iso_a", table: "test_req_iso_a", name: "A"},
		{manager: NewRecomputeManager(pool), model: "test.req_iso_b", table: "test_req_iso_b", name: "B"},
	}

	methods := GetMethodRegistry()
	var mu sync.Mutex
	ranUnder := map[string]string{} // "model:id" -> request name that computed it

	for i := range requests {
		req := &requests[i]
		if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (id SERIAL PRIMARY KEY, seed INTEGER, total INTEGER)`, req.table)); err != nil {
			t.Fatalf("create %s: %v", req.table, err)
		}
		if err := pool.QueryRow(ctx, fmt.Sprintf(`INSERT INTO %s (seed) VALUES (1) RETURNING id`, req.table)).Scan(&req.id); err != nil {
			t.Fatalf("insert into %s: %v", req.table, err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), fmt.Sprintf(`DROP TABLE IF EXISTS %s`, req.table))
		})
		methods.Register(req.model, "total", func(computeCtx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
			who, _ := computeCtx.Value(requestContextKey{}).(string)
			mu.Lock()
			ranUnder[fmt.Sprintf("%s:%d", req.model, recordID)] = who
			mu.Unlock()
			return int64(7), nil
		})
		req.manager.MarkForRecompute(req.model, "total", []int64{req.id})
	}

	// Both requests mark before either processes; a shared pending map would
	// then hand the first caller both requests' records.
	var wg sync.WaitGroup
	for i := range requests {
		req := &requests[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			runCtx := context.WithValue(ctx, requestContextKey{}, req.name)
			if err := req.manager.ProcessPending(runCtx, req.model, req.table, 10); err != nil {
				t.Errorf("request %s ProcessPending: %v", req.name, err)
			}
		}()
	}
	wg.Wait()

	for i := range requests {
		req := &requests[i]
		key := fmt.Sprintf("%s:%d", req.model, req.id)
		if got := ranUnder[key]; got != req.name {
			t.Errorf("record %s was recomputed under request %q, want %q", key, got, req.name)
		}
	}
}

// A RecomputeManager's own pending map can be touched concurrently by the
// operations running inside one request (or one CLI shell command). Before the
// pending map was guarded, concurrent writes killed the whole server with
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
