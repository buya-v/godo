package operations

import (
	"context"
	"testing"
)

func TestAfterCommitDefersEffectsUntilRun(t *testing.T) {
	var ran []string
	record := func(name string) func(context.Context) {
		return func(context.Context) { ran = append(ran, name) }
	}

	// Outside a unit of work an effect runs at once.
	afterCommit(context.Background(), record("immediate"))
	if len(ran) != 1 {
		t.Fatalf("effect outside a unit of work did not run immediately: %v", ran)
	}

	ctx, collector := WithAfterCommit(context.Background())
	afterCommit(ctx, record("first"))
	afterCommit(ctx, record("second"))
	if len(ran) != 1 {
		t.Fatalf("effects ran before the commit: %v", ran)
	}
	collector.Run(context.Background())
	if len(ran) != 3 || ran[1] != "first" || ran[2] != "second" {
		t.Fatalf("effects after Run = %v, want immediate, first, second", ran)
	}
	collector.Run(context.Background())
	if len(ran) != 3 {
		t.Fatalf("Run repeated effects: %v", ran)
	}
}
