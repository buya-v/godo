package operations

import (
	"context"
	"sync"
)

type afterCommitKey struct{}

// AfterCommit collects the side effects of a unit of work that must not happen
// until its transaction has committed: evicting cached records and reloading
// the security service's in-memory rules.
//
// Both run on connections of their own. Inside an open transaction an eviction
// lets a concurrent request re-cache the old row before the commit, and a
// security reload reads the rules as they were before the call -- so an
// access right created over JSON-RPC would stay missing from memory. The
// caller that owns the transaction runs the collected effects after Commit and
// drops them on Rollback.
type AfterCommit struct {
	mu      sync.Mutex
	effects []func(context.Context)
}

// WithAfterCommit returns a context whose ORM side effects are deferred to the
// returned collector.
func WithAfterCommit(ctx context.Context) (context.Context, *AfterCommit) {
	collector := &AfterCommit{}
	return context.WithValue(ctx, afterCommitKey{}, collector), collector
}

// Run performs the collected effects in order and clears them.
func (a *AfterCommit) Run(ctx context.Context) {
	a.mu.Lock()
	effects := a.effects
	a.effects = nil
	a.mu.Unlock()
	for _, effect := range effects {
		effect(ctx)
	}
}

// AfterCommitEffect defers effect to the context's collector, or runs it now
// when the caller is not inside a unit of work. It is the exported form of
// afterCommit for code outside the ORM that has to wait for a caller-owned
// transaction: the realtime bus publishes a mail notification only once the
// mail post has committed.
func AfterCommitEffect(ctx context.Context, effect func(context.Context)) {
	afterCommit(ctx, effect)
}

// afterCommit defers effect to the context's collector, or runs it now when
// the caller is not inside a unit of work.
func afterCommit(ctx context.Context, effect func(context.Context)) {
	if collector, ok := ctx.Value(afterCommitKey{}).(*AfterCommit); ok && collector != nil {
		collector.mu.Lock()
		collector.effects = append(collector.effects, effect)
		collector.mu.Unlock()
		return
	}
	effect(ctx)
}
