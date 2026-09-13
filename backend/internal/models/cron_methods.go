package models

import (
	"context"
	"fmt"

	"github.com/buya-v/godo/internal/cron"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// registerCronMethods registers the ir.cron methods the reference exposes over
// execute_kw. Odoo 18's ir.cron is a thin schedule around a linked
// ir.actions.server; only the manual trigger is a method on the cron itself.
//
// method_direct_trigger runs the cron immediately. godo has no action-server
// dispatcher, so the run goes through the existing scheduler (TriggerJob),
// which resolves godo's own model_name/code handler and records lastcall. The
// reference instead runs the linked action's code and leaves nextcall and
// failure_count untouched; those differences are pinned as divergences in
// internal/compatdiff/ir_cron_direct_trigger_differential_test.go rather than
// imitated here.
func registerCronMethods(dbPool *db.Pool, reg *registry.Registry) {
	methodRegistry := registry.GetMethodRegistry()

	methodRegistry.Register("ir.cron", "method_direct_trigger", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		scheduler := cron.GetSchedulerOrNil()
		if scheduler == nil {
			return nil, fmt.Errorf("cron scheduler is not initialized")
		}
		for _, id := range ids {
			if err := scheduler.TriggerJob(ctx, id); err != nil {
				return nil, err
			}
		}
		return true, nil
	})
}
