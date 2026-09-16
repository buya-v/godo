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
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog/log"

	"github.com/buya-v/godo/internal/cron"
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

	// redisPattern is what the single process-wide subscriber listens on. One
	// PSUBSCRIBE covers every bus channel, so opening a stream costs a registry
	// entry rather than a Redis connection.
	redisPattern = redisPrefix + "*"

	// DefaultGCRetention mirrors the reference's DEFAULT_GC_RETENTION_SECONDS
	// (addons/bus/models/bus.py: 60 * 60 * 24 = 24h). The reference's
	// _gc_messages deletes every bus row older than this; an
	// ir.config_parameter can raise or lower it, which godo does not model.
	DefaultGCRetention = 24 * time.Hour

	// GCMethod is the model.method of the ir_cron row migration 000062 inserts
	// and RegisterCron binds to GC. It mirrors the reference's bus.bus model
	// and its _gc_messages garbage-collection method.
	GCMethod = "bus.bus._gc_messages"
)

// PartnerChannel renders the bus channel a res.partner listens on. The
// reference names a channel as a (model, id) pair; godo stores it as
// "res.partner,<id>" so a channel string is self-describing.
func PartnerChannel(partnerID int64) string {
	return "res.partner," + strconv.FormatInt(partnerID, 10)
}

// PresenceSubchannel is the subchannel a partner's presence updates are
// published on.
const PresenceSubchannel = "presence"

// PresenceChannel renders the per-partner subchannel bus.presence publishes on.
// The reference sends on the channel [db, "res.partner", partner_id, "presence"]
// (bus/models/bus_presence.py:_send_status_updated_notification); godo's
// channels are comma strings (PartnerChannel), so the same subchannel is
// "res.partner,<partner_id>,presence".
func PresenceChannel(partnerID int64) string {
	return PartnerChannel(partnerID) + "," + PresenceSubchannel
}

// PresenceMessage is the body of a presence notification, the reference's
// bus.bus._sendone(..., "bus.bus/im_status_updated", payload) wrapped with the
// notification type.
type PresenceMessage struct {
	Type    string          `json:"type"`
	Payload PresencePayload `json:"payload"`
}

// PresencePayload is the payload of a bus.bus/im_status_updated notification.
// presence_status is the status the update wrote ("online" or "away"); im_status
// is the partner's computed im_status, which for a partner with one user is the
// presence row's own status.
type PresencePayload struct {
	PresenceStatus string `json:"presence_status"`
	IMStatus       string `json:"im_status"`
	PartnerID      int64  `json:"partner_id"`
}

var (
	redisMu      sync.RWMutex
	redisDefault *redis.Client
	hub          *busHub
)

// busHub owns the single process-wide Redis pattern subscriber. Every open
// stream registers its wake channel here instead of opening a Redis
// subscription of its own, so N streams cost one connection and one PSUBSCRIBE.
// A wake-up is fanned out to every stream registered on the channel; streams
// unregister when they close.
type busHub struct {
	pubsub *redis.PubSub
	cancel context.CancelFunc

	mu        sync.Mutex
	listeners map[string]map[chan struct{}]struct{}
}

// InitRedis installs the Redis client Publish wakes subscribers with and starts
// the process-wide subscriber on the bus key prefix. A nil client disables
// wake-ups; streams then fall back to polling the table, which is correct but
// slower. main wires it from the redis.* configuration, but only when the
// client pinged successfully.
func InitRedis(client *redis.Client) {
	redisMu.Lock()
	defer redisMu.Unlock()
	if hub != nil {
		hub.close()
		hub = nil
	}
	redisDefault = client
	if client != nil {
		hub = startHub(client)
	}
}

// Redis returns the installed client, or nil when none was installed.
func Redis() *redis.Client {
	redisMu.RLock()
	defer redisMu.RUnlock()
	return redisDefault
}

// startHub opens the one PSubscribe connection and waits for the server to
// confirm it before returning, so a notification published after InitRedis
// cannot slip through the gap between subscribing and listening. On failure
// there is no hub and every stream's table poll is the safety net.
func startHub(client *redis.Client) *busHub {
	ctx, cancel := context.WithCancel(context.Background())
	pubsub := client.PSubscribe(ctx, redisPattern)
	if _, err := pubsub.Receive(ctx); err != nil {
		log.Warn().Err(err).Str("pattern", redisPattern).Msg("bus: pattern subscribe failed; streams will poll")
		_ = pubsub.Close()
		cancel()
		return nil
	}
	h := &busHub{
		pubsub:    pubsub,
		cancel:    cancel,
		listeners: make(map[string]map[chan struct{}]struct{}),
	}
	go h.run()
	return h
}

// run fans every wake-up on the bus key prefix out to the streams registered on
// that channel. go-redis reconnects and re-subscribes the pattern underneath, so
// the loop resumes after a Redis restart; a wake-up missed in the gap is caught
// by the stream's table poll.
func (h *busHub) run() {
	for msg := range h.pubsub.Channel() {
		channel := strings.TrimPrefix(msg.Channel, redisPrefix)
		if channel == msg.Channel {
			continue
		}
		h.dispatch(channel)
	}
}

func (h *busHub) dispatch(channel string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for wake := range h.listeners[channel] {
		select {
		case wake <- struct{}{}:
		default: // a wake-up is already pending; coalescing is enough
		}
	}
}

func (h *busHub) register(channels []string, wake chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, channel := range channels {
		if h.listeners[channel] == nil {
			h.listeners[channel] = make(map[chan struct{}]struct{})
		}
		h.listeners[channel][wake] = struct{}{}
	}
}

func (h *busHub) unregister(channels []string, wake chan struct{}) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, channel := range channels {
		set := h.listeners[channel]
		if set == nil {
			continue
		}
		delete(set, wake)
		if len(set) == 0 {
			delete(h.listeners, channel)
		}
	}
}

func (h *busHub) close() {
	if h.cancel != nil {
		h.cancel()
	}
	if h.pubsub != nil {
		_ = h.pubsub.Close()
	}
	h.mu.Lock()
	h.listeners = make(map[string]map[chan struct{}]struct{})
	h.mu.Unlock()
}

// SubscriberCount reports how many open streams are registered on channel. It
// exposes the process-wide registry to tests and diagnostics.
func SubscriberCount(channel string) int {
	redisMu.RLock()
	h := hub
	redisMu.RUnlock()
	if h == nil {
		return 0
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.listeners[channel])
}

// GC deletes every bus notification older than retention and returns how many
// rows it removed. A non-positive retention uses DefaultGCRetention, mirroring
// the reference's bus.bus._gc_messages, which the base autovacuum cron runs and
// which expires rows at DEFAULT_GC_RETENTION_SECONDS unless
// bus.gc_retention_seconds overrides it.
func GC(ctx context.Context, pool *db.Pool, retention time.Duration) (int64, error) {
	if retention <= 0 {
		retention = DefaultGCRetention
	}
	tag, err := pool.Exec(ctx,
		`DELETE FROM `+Table+` WHERE create_date < $1`,
		time.Now().Add(-retention))
	if err != nil {
		return 0, fmt.Errorf("bus: gc notifications: %w", err)
	}
	return tag.RowsAffected(), nil
}

// RegisterCron binds the ir_cron row migration 000062 inserts (GCMethod) to
// GC. Called once by main after the scheduler is initialized and the pool is
// open. The scheduler passes the job through unchanged; retention comes from
// the reference default.
func RegisterCron(scheduler *cron.Scheduler, pool *db.Pool) {
	if scheduler == nil || pool == nil {
		return
	}
	scheduler.RegisterHandler(GCMethod, func(ctx context.Context, _ *cron.CronJob) error {
		removed, err := GC(ctx, pool, DefaultGCRetention)
		if err != nil {
			return err
		}
		if removed > 0 {
			log.Info().Int64("removed", removed).Msg("bus: pruned old notifications")
		}
		return nil
	})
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

// Watch registers a stream on the process-wide subscriber and returns a channel
// that receives one value per notification published on any of the given bus
// channels, plus a stop function. Registering is a map insert: the single
// process-wide PSUBSCRIBE already covers every bus channel, so N streams share
// one Redis connection. With no Redis client installed, or no channels, the
// returned channel is nil and never fires: a nil channel blocks forever in a
// select, and the caller must still poll the table so a lost wake-up cannot
// strand it. stop is idempotent and is also run when ctx is cancelled, so a
// stream unregisters whether it exits through stop or through its request
// context.
func Watch(ctx context.Context, channels []string) (<-chan struct{}, func()) {
	redisMu.RLock()
	h := hub
	redisMu.RUnlock()
	if h == nil || len(channels) == 0 {
		return nil, func() {}
	}
	wake := make(chan struct{}, 1)
	h.register(channels, wake)
	var once sync.Once
	stop := func() { once.Do(func() { h.unregister(channels, wake) }) }
	go func() {
		<-ctx.Done()
		stop()
	}()
	return wake, stop
}
