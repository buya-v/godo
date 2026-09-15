// Package bus implements godo's realtime notification bus.
//
// bus_bus stores one row per notification (channel, message, create_date) and
// Redis pub/sub wakes the streams that are waiting on a channel. The stored row
// is the source of truth: a stream that missed a wake-up still finds the row
// when it polls, so a Redis publish failure delays delivery, it does not lose
// it.
//
// This is the backend first slice of BUS-001. It carries the channels a mail
// post notifies -- each follower's own res.partner channel -- and an
// authenticated caller may read only its own channel. Frontend consumption,
// presence and record-invalidation channels are later slices.
package bus

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"sync"

	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
)

const (
	// Table is the bus storage table created by migration 000061_bus_bus.
	Table = "bus_bus"

	// StreamPath is the authenticated SSE endpoint. main excludes it from
	// compression and ETag, both of which buffer a response to transform it.
	StreamPath = "/api/v1/bus/stream"

	// redisPrefix namespaces godo's bus wake-up channels inside Redis so they
	// cannot collide with other Redis users.
	redisPrefix = "godo:bus:"
)

// PartnerChannel renders the bus channel a res.partner listens on. The
// reference names a channel as a (model, id) pair; godo stores it as
// "res.partner,<id>" so a channel string is self-describing.
func PartnerChannel(partnerID int64) string {
	return "res.partner," + strconv.FormatInt(partnerID, 10)
}

var (
	redisMu      sync.RWMutex
	redisDefault *redis.Client
)

// InitRedis installs the Redis client Publish wakes subscribers with. A nil
// client disables wake-ups; streams then fall back to polling the table, which
// is correct but slower. main wires it from the redis.* configuration.
func InitRedis(client *redis.Client) {
	redisMu.Lock()
	redisDefault = client
	redisMu.Unlock()
}

// Redis returns the installed client, or nil when none was installed.
func Redis() *redis.Client {
	redisMu.RLock()
	defer redisMu.RUnlock()
	return redisDefault
}

// Publish inserts one notification on channel and wakes the streams waiting on
// it. It returns the stored row id, which a reconnecting client passes as
// last_id. The row is written first: if the Redis publish fails, the
// notification is still delivered by a stream's next table poll.
func Publish(ctx context.Context, pool *db.Pool, channel string, message interface{}) (int64, error) {
	payload, err := json.Marshal(message)
	if err != nil {
		return 0, fmt.Errorf("bus: encode message: %w", err)
	}
	var id int64
	if err := pool.QueryRow(ctx,
		`INSERT INTO `+Table+` (channel, message) VALUES ($1, $2) RETURNING id`,
		channel, string(payload)).Scan(&id); err != nil {
		return 0, fmt.Errorf("bus: insert notification: %w", err)
	}
	Wake(ctx, channel, id)
	return id, nil
}

// PublishAfterCommit publishes on channel once the caller's unit of work has
// committed, or immediately when the caller is not inside one. mail_methods
// uses it so a notification can never announce a message a rollback removed.
// pool must be the root pool: the effect runs after the transaction ends, when
// a transaction-scoped pool is no longer usable.
func PublishAfterCommit(ctx context.Context, pool *db.Pool, channel string, message interface{}) {
	operations.AfterCommitEffect(ctx, func(effectCtx context.Context) {
		if _, err := Publish(effectCtx, pool, channel, message); err != nil {
			log.Error().Err(err).Str("channel", channel).Msg("bus: publish after commit failed")
		}
	})
}

// Wake publishes id on channel's Redis wake-up channel. It never fails the
// caller: the notification row is already stored, so a missed wake-up costs a
// poll, not a notification.
func Wake(ctx context.Context, channel string, id int64) {
	client := Redis()
	if client == nil {
		return
	}
	if err := client.Publish(ctx, redisPrefix+channel, strconv.FormatInt(id, 10)).Err(); err != nil {
		log.Warn().Err(err).Str("channel", channel).Msg("bus: wake-up publish failed")
	}
}

// Watch returns a stream that receives one value per notification published on
// any of the given bus channels, plus a stop function. With no Redis client
// installed, or no channels, the returned channel is nil and never fires: a
// nil channel blocks forever in a select, and the caller must still poll the
// table so a lost wake-up cannot strand it.
func Watch(ctx context.Context, channels []string) (<-chan struct{}, func()) {
	client := Redis()
	if client == nil || len(channels) == 0 {
		return nil, func() {}
	}
	keys := make([]string, len(channels))
	for i, channel := range channels {
		keys[i] = redisPrefix + channel
	}
	sub := client.Subscribe(ctx, keys...)
	// Wait for the server to confirm the subscription before returning, so a
	// notification published after Watch returns cannot slip through the gap
	// between Subscribe and the server actually listening. On failure there is
	// no waker and the caller's table poll is the safety net.
	if _, err := sub.Receive(ctx); err != nil {
		log.Warn().Err(err).Strs("channels", channels).Msg("bus: subscribe failed")
		_ = sub.Close()
		return nil, func() {}
	}
	wake := make(chan struct{}, 1)
	go func() {
		defer close(wake)
		defer func() { _ = sub.Close() }()
		messages := sub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case _, ok := <-messages:
				if !ok {
					return
				}
				select {
				case wake <- struct{}{}:
				default: // a wake-up is already pending; coalescing is enough
				}
			}
		}
	}()
	var once sync.Once
	stop := func() { once.Do(func() { _ = sub.Close() }) }
	return wake, stop
}
