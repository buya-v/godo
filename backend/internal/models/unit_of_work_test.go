package models

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
)

func TestPoolForPrefersTheEnvironmentPool(t *testing.T) {
	captured, unitOfWork := &db.Pool{}, &db.Pool{}

	if got := poolFor(context.Background(), captured); got != captured {
		t.Fatalf("without an environment poolFor = %p, want the captured pool %p", got, captured)
	}
	ctx := env.WithEnv(context.Background(), env.New(context.Background(), unitOfWork, 1))
	if got := poolFor(ctx, captured); got != unitOfWork {
		t.Fatalf("with an environment poolFor = %p, want the environment's pool %p", got, unitOfWork)
	}
	ctx = env.WithEnv(context.Background(), env.New(context.Background(), nil, 1))
	if got := poolFor(ctx, captured); got != captured {
		t.Fatalf("with an environment without a pool poolFor = %p, want the captured pool %p", got, captured)
	}
}
