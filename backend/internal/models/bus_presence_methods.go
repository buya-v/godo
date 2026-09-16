package models

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buya-v/godo/internal/bus"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
)

// busPresenceAwayTimerMS mirrors the reference's AWAY_TIMER (1800 seconds) in
// the millisecond unit update_presence receives. An inactivity period longer
// than this records "away"; anything else records "online". There is no timer:
// the reference computes away at write time from the client-reported inactivity
// and derives "offline" at read time from the absence of a bus.presence row.
const busPresenceAwayTimerMS = 1800 * 1000

// registerBusPresenceMethods wires bus.presence.update_presence, the explicit
// call the reference's bus.presence publishes presence from. It is registered
// only when the model is installed, like the mail thread methods.
func registerBusPresenceMethods(dbPool *db.Pool, reg *registry.Registry) {
	if !reg.Exists("bus.presence") {
		return
	}
	methodRegistry := registry.GetMethodRegistry()
	methodRegistry.Register("bus.presence", "update_presence", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		pool := poolFor(ctx, dbPool)

		// The reference signature is update_presence(inactivity_period,
		// identity_field, identity_value) with the identity defaulting to the
		// current user; the websocket path calls it as the user being polled.
		inactivityMS := busPresenceIntArgument(args, kwargs, 0, "inactivity_period")
		identityField := busPresenceStringArgument(args, kwargs, 1, "identity_field")
		identityValue := busPresenceIntArgument(args, kwargs, 2, "identity_value")

		if identityField != "" && identityField != "user_id" {
			return nil, fmt.Errorf("bus.presence.update_presence: unsupported identity field %q (godo has no mail.guest)", identityField)
		}
		userID := identityValue
		if userID == 0 {
			userID = mailEnvironmentUID(ctx)
		}
		if userID == 0 {
			return nil, errors.New("bus.presence.update_presence: no user to record presence for")
		}

		status := "online"
		if inactivityMS > busPresenceAwayTimerMS {
			status = "away"
		}
		now := time.Now().UTC()
		lastPresence := now
		if inactivityMS > 0 {
			lastPresence = now.Add(-time.Duration(inactivityMS) * time.Millisecond)
		}

		var partnerID sql.NullInt64
		if err := pool.QueryRow(ctx, `SELECT partner_id FROM res_users WHERE id = $1`, userID).Scan(&partnerID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return nil, fmt.Errorf("bus.presence.update_presence: user %d does not exist", userID)
			}
			return nil, fmt.Errorf("bus.presence.update_presence: read user partner: %w", err)
		}
		if !partnerID.Valid {
			return nil, fmt.Errorf("bus.presence.update_presence: user %d has no partner", userID)
		}

		// The reference searches by the identity field and creates or writes
		// the single row the unique index allows. A write whose status did not
		// change stores the new poll/presence times but sends nothing, so a
		// status is only broadcast when it changed (or on the first write).
		var presenceID int64
		var currentStatus string
		err := pool.QueryRow(ctx, `SELECT id, status FROM bus_presence WHERE user_id = $1`, userID).Scan(&presenceID, &currentStatus)
		created := false
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if err := pool.QueryRow(ctx,
				`INSERT INTO bus_presence (user_id, status, last_poll, last_presence)
				 VALUES ($1, $2, $3, $4) RETURNING id`,
				userID, status, now, lastPresence).Scan(&presenceID); err != nil {
				return nil, fmt.Errorf("bus.presence.update_presence: create presence: %w", err)
			}
			created = true
		case err != nil:
			return nil, fmt.Errorf("bus.presence.update_presence: read presence: %w", err)
		default:
			if _, err := pool.Exec(ctx,
				`UPDATE bus_presence SET status = $2, last_poll = $3, last_presence = $4 WHERE id = $1`,
				presenceID, status, now, lastPresence); err != nil {
				return nil, fmt.Errorf("bus.presence.update_presence: write presence: %w", err)
			}
		}

		if created || status != currentStatus {
			message := bus.PresenceMessage{
				Type: "bus.bus/im_status_updated",
				Payload: bus.PresencePayload{
					PresenceStatus: status,
					IMStatus:       status,
					PartnerID:      partnerID.Int64,
				},
			}
			// Published inside the caller's transaction, as the reference's
			// presence write and its bus send share one cursor and commit.
			if _, err := bus.Publish(ctx, pool, bus.PresenceChannel(partnerID.Int64), message); err != nil {
				return nil, err
			}
		}
		return nil, nil
	})
}

// busPresenceIntArgument reads an integer positional argument or kwarg. JSON
// numbers arrive as float64; an explicit Go int is accepted for direct callers.
func busPresenceIntArgument(args []interface{}, kwargs map[string]interface{}, index int, key string) int64 {
	if len(args) > index {
		if v, ok := busPresenceIntValue(args[index]); ok {
			return v
		}
	}
	if kwargs != nil {
		if v, ok := busPresenceIntValue(kwargs[key]); ok {
			return v
		}
	}
	return 0
}

func busPresenceIntValue(value interface{}) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case int:
		return int64(v), true
	case float64:
		return int64(v), true
	default:
		return 0, false
	}
}

// busPresenceStringArgument reads a string positional argument or kwarg.
func busPresenceStringArgument(args []interface{}, kwargs map[string]interface{}, index int, key string) string {
	if len(args) > index {
		if s, ok := args[index].(string); ok {
			return s
		}
	}
	if kwargs != nil {
		if s, ok := kwargs[key].(string); ok {
			return s
		}
	}
	return ""
}
