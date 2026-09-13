package models

import (
	"context"
	"fmt"
	"time"

	"github.com/buya-v/godo/internal/actions"
	"github.com/buya-v/godo/internal/cron"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
)

// registerCronMethods registers the ir.cron methods the reference exposes over
// execute_kw. Odoo 18's ir.cron is a thin schedule around a linked
// ir.actions.server; only the manual trigger is a method on the cron itself.
//
// method_direct_trigger runs the cron's linked ir.actions.server through the
// shared action executor (internal/actions), the same path the REST action
// route uses. The reference runs the action, then stamps lastcall and returns
// True; it never recomputes nextcall and never touches failure_count or
// first_failure_date. When the action raises, the exception propagates out of
// the method and the cron row is left untouched, so godo reports the action's
// error as UserError and stamps lastcall only after a successful run.
//
// godo cannot execute a Python `code` action (the executor has no Python
// engine), so that state stays a recorded divergence in
// internal/compatdiff/ir_cron_direct_trigger_differential_test.go. The states
// the executor handles (object_create, object_write, and any others it gains)
// run through it.
func registerCronMethods(dbPool *db.Pool, reg *registry.Registry) {
	methodRegistry := registry.GetMethodRegistry()

	methodRegistry.Register("ir.cron", "method_direct_trigger", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		for _, id := range ids {
			actionID, err := cronLinkedServerActionID(ctx, poolFor(ctx, dbPool), id)
			if err != nil {
				return nil, err
			}
			if actionID <= 0 {
				// A legacy godo cron with no linked ir.actions.server: keep the
				// scheduler path so existing rows still trigger. The reference
				// cannot represent this state, ir_actions_server_id is required.
				scheduler := cron.GetSchedulerOrNil()
				if scheduler == nil {
					return nil, &operations.ClassifiedError{
						Class:   operations.OdooUserError,
						Message: fmt.Sprintf("cron %d has no linked server action", id),
					}
				}
				if err := scheduler.TriggerJob(ctx, id); err != nil {
					return nil, err
				}
				continue
			}

			executor := actions.GetServerActionExecutorOrNil()
			if executor == nil {
				return nil, fmt.Errorf("server action executor is not initialized")
			}
			if _, err := executor.Execute(ctx, actionID, cronTriggerActionContext(ctx)); err != nil {
				// The reference lets the action's exception propagate out of
				// method_direct_trigger before it stamps lastcall, so nothing
				// is recorded for a failed run. Report it as UserError.
				return nil, &operations.ClassifiedError{
					Class:   operations.OdooUserError,
					Message: err.Error(),
					Cause:   err,
				}
			}
			if err := cronStampLastCall(ctx, poolFor(ctx, dbPool), id); err != nil {
				return nil, err
			}
		}
		return true, nil
	})
}

// cronLinkedServerActionID reads the ir.actions.server a cron delegates to.
// A nil link (a legacy godo row) answers 0.
func cronLinkedServerActionID(ctx context.Context, pool *db.Pool, id int64) (int64, error) {
	var actionID *int64
	if err := pool.QueryRow(ctx, `SELECT ir_actions_server_id FROM ir_cron WHERE id = $1`, id).Scan(&actionID); err != nil {
		return 0, fmt.Errorf("cron %d not found: %w", id, err)
	}
	if actionID == nil {
		return 0, nil
	}
	return *actionID, nil
}

// cronStampLastCall records a successful run. Only lastcall and write_date
// change: the reference leaves nextcall and the failure bookkeeping alone on a
// direct trigger.
func cronStampLastCall(ctx context.Context, pool *db.Pool, id int64) error {
	_, err := pool.Exec(ctx, `UPDATE ir_cron SET lastcall = $1, write_date = NOW() WHERE id = $2`, time.Now().UTC(), id)
	return err
}

// cronTriggerActionContext carries the caller's active-record context into the
// action, matching the run() contract (active_id / active_model / active_ids).
func cronTriggerActionContext(ctx context.Context) *actions.ActionContext {
	actionCtx := &actions.ActionContext{}
	envObj, ok := env.FromContext(ctx)
	if !ok || envObj == nil {
		return actionCtx
	}
	actionCtx.UserID = envObj.UID()
	actionCtx.CompanyID = envObj.Company()
	actionCtx.ActiveModel = envObj.GetContextString("active_model")
	actionCtx.ActiveID = cronContextInt64(envObj, "active_id")
	actionCtx.ActiveIDs = cronContextInt64Slice(envObj, "active_ids")
	if actionCtx.ActiveID == 0 && len(actionCtx.ActiveIDs) > 0 {
		actionCtx.ActiveID = actionCtx.ActiveIDs[0]
	}
	// The reference defaults active_ids to [active_id] when only the singular
	// key is present.
	if len(actionCtx.ActiveIDs) == 0 && actionCtx.ActiveID > 0 {
		actionCtx.ActiveIDs = []int64{actionCtx.ActiveID}
	}
	return actionCtx
}

func cronContextInt64(envObj *env.Environment, key string) int64 {
	value, ok := envObj.GetContext(key)
	if !ok {
		return 0
	}
	return cronCoerceInt64(value)
}

func cronContextInt64Slice(envObj *env.Environment, key string) []int64 {
	value, ok := envObj.GetContext(key)
	if !ok {
		return nil
	}
	raw, ok := value.([]interface{})
	if !ok {
		return nil
	}
	ids := make([]int64, 0, len(raw))
	for _, item := range raw {
		if id := cronCoerceInt64(item); id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

func cronCoerceInt64(value interface{}) int64 {
	switch typed := value.(type) {
	case int64:
		return typed
	case int:
		return int64(typed)
	case int32:
		return int64(typed)
	case float64:
		return int64(typed)
	case float32:
		return int64(typed)
	}
	return 0
}
