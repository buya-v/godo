package bus

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/security"
)

// Default stream timings. The poll interval is a safety net for a lost or
// unavailable Redis wake-up, not the delivery path: normally a wake-up arrives
// within milliseconds.
const (
	defaultPollInterval      = time.Second
	defaultWakePollInterval  = 30 * time.Second
	defaultHeartbeatInterval = 15 * time.Second
	defaultReplayLimit       = 1000

	// defaultReplayWindow limits how much history a fresh subscriber is sent.
	// The reference's bus.bus._poll, when the client reports last=0, reads only
	// rows created within TIMEOUT (50s) rather than the whole retained backlog;
	// a reconnect (last>0) still returns every row with id > last. Mirroring
	// the window keeps a fresh tab from being starved by a long-lived
	// database's history (see addons/bus/models/bus.py: TIMEOUT = 50).
	defaultReplayWindow = 50 * time.Second
)

// Event is one stored notification as the stream sends it.
type Event struct {
	ID         int64           `json:"id"`
	Channel    string          `json:"channel"`
	Message    json.RawMessage `json:"message"`
	CreateDate time.Time       `json:"create_date"`
}

// Streamer serves the authenticated SSE endpoint. It reads only the channels
// the caller may see; the caller's identity comes from the request context
// (the normal Authorization header), never from a request parameter.
type Streamer struct {
	pool *db.Pool

	// PollInterval is how often the stream re-reads the table on its own when
	// no Redis wake-up is available: then the poll is the delivery path.
	PollInterval time.Duration
	// WakePollInterval is the safety re-read used while Redis wake-ups work.
	// It only catches a lost wake-up, so it is long: every open stream polls,
	// and a one-second poll per stream is one query per second per open tab.
	WakePollInterval time.Duration
	// HeartbeatInterval is how often a comment line is written to keep the
	// connection alive through proxies.
	HeartbeatInterval time.Duration
	// ReplayLimit caps how many rows are sent per table read.
	ReplayLimit int
	// ReplayWindow bounds the history a fresh subscriber (no last_id) is sent.
	// It is the reference's first-poll window; a reconnect with a last id is
	// not bounded by it.
	ReplayWindow time.Duration
}

// NewStreamer returns a Streamer reading from pool.
func NewStreamer(pool *db.Pool) *Streamer {
	return &Streamer{
		pool:              pool,
		PollInterval:      defaultPollInterval,
		WakePollInterval:  defaultWakePollInterval,
		HeartbeatInterval: defaultHeartbeatInterval,
		ReplayLimit:       defaultReplayLimit,
		ReplayWindow:      defaultReplayWindow,
	}
}

// Handler returns the gin handler for GET /api/v1/bus/stream. The caller must
// already be authenticated by the route's middleware.
func (s *Streamer) Handler() gin.HandlerFunc {
	return func(c *gin.Context) {
		uid := requestUserID(c)
		if uid <= 0 {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}

		ctx := c.Request.Context()

		// A stream outlives the request that opened it, so the revocation
		// check the request middleware makes once is repeated here: at
		// connect, on every heartbeat, and before every delivery. One
		// primary-key query each time; a revoked session or a failed lookup
		// ends the stream.
		_, fromToken := c.Get("token")
		rawVersion, _ := c.Get(security.TokenSecurityVersionKey)
		tokenVersion, _ := rawVersion.(int64)
		sessionValid := func() bool {
			_, err := security.VerifySession(ctx, s.pool, uid, fromToken, tokenVersion)
			return err == nil
		}
		if _, err := security.VerifySession(ctx, s.pool, uid, fromToken, tokenVersion); err != nil {
			if errors.Is(err, security.ErrSessionRevoked) {
				c.JSON(http.StatusUnauthorized, gin.H{"error": "Session is no longer valid"})
				return
			}
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Unable to resolve user context"})
			return
		}

		channel, err := PartnerChannelForUser(ctx, s.pool, uid)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to resolve caller channel"})
			return
		}

		// The channels a caller may see are derived from its own identity. Any
		// client-supplied channel parameter is ignored: there is no way to ask
		// for another user's channel.
		channels := []string{}
		if channel != "" {
			channels = append(channels, channel)
		}

		// A stream outlives the server's WriteTimeout by design; clear the write
		// deadline for this response only, so the server does not cut every
		// stream when the timeout elapses. A writer that cannot change its
		// deadline (a test recorder, some proxies) keeps the server default,
		// and the client's reconnect with last_id still loses nothing.
		if err := http.NewResponseController(c.Writer).SetWriteDeadline(time.Time{}); err != nil && !errors.Is(err, http.ErrNotSupported) {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to prepare the stream"})
			return
		}

		last := replayStart(c)
		wake, stop := Watch(ctx, channels)
		defer stop()

		header := c.Writer.Header()
		header.Set("Content-Type", "text/event-stream")
		header.Set("Cache-Control", "no-cache")
		header.Set("Connection", "keep-alive")
		header.Set("X-Accel-Buffering", "no")
		c.Writer.WriteHeader(http.StatusOK)
		c.Writer.Flush()

		// Replay everything newer than the last id the client saw, in order.
		if events, err := s.eventsAfter(ctx, channels, last); err != nil {
			return
		} else if len(events) > 0 {
			last = writeEvents(c.Writer, events)
		}

		poll := time.NewTicker(s.pollIntervalFor(wake != nil))
		defer poll.Stop()
		heartbeat := time.NewTicker(s.heartbeatInterval())
		defer heartbeat.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-heartbeat.C:
				if !sessionValid() {
					return
				}
				if _, err := fmt.Fprint(c.Writer, ": keepalive\n\n"); err != nil {
					return
				}
				c.Writer.Flush()
				continue
			case <-poll.C:
			case <-wake:
			}

			events, err := s.eventsAfter(ctx, channels, last)
			if err != nil {
				if ctx.Err() != nil {
					return
				}
				continue
			}
			if len(events) > 0 {
				if !sessionValid() {
					return
				}
				last = writeEvents(c.Writer, events)
			}
		}
	}
}

// pollIntervalFor returns the table re-read interval: the short PollInterval
// when no Redis wake-up is available (the poll delivers), the long
// WakePollInterval when one is (the poll only backs up a lost wake-up).
func (s *Streamer) pollIntervalFor(hasWake bool) time.Duration {
	if hasWake {
		if s.WakePollInterval > 0 {
			return s.WakePollInterval
		}
		return defaultWakePollInterval
	}
	if s.PollInterval > 0 {
		return s.PollInterval
	}
	return defaultPollInterval
}

func (s *Streamer) heartbeatInterval() time.Duration {
	if s.HeartbeatInterval > 0 {
		return s.HeartbeatInterval
	}
	return defaultHeartbeatInterval
}

func (s *Streamer) replayWindow() time.Duration {
	if s.ReplayWindow > 0 {
		return s.ReplayWindow
	}
	return defaultReplayWindow
}

// eventsAfter returns every stored notification on channels with an id greater
// than after, ascending, so a reconnect replays exactly the rows it missed and
// nothing twice. A fresh subscriber (after == 0) is additionally bounded to the
// replay window, mirroring the reference's first poll; a reconnect (after > 0)
// is not, so it still receives every row it missed.
func (s *Streamer) eventsAfter(ctx context.Context, channels []string, after int64) ([]Event, error) {
	if len(channels) == 0 {
		return nil, nil
	}
	limit := s.ReplayLimit
	if limit <= 0 {
		limit = defaultReplayLimit
	}
	// A zero cutoff compares below every stored row, so a reconnecting client
	// replays the whole backlog it missed. Only a fresh subscriber is held to
	// the reference's first-poll window.
	cutoff := time.Time{}
	if after == 0 {
		cutoff = time.Now().Add(-s.replayWindow())
	}
	rows, err := s.pool.Query(ctx,
		`SELECT id, channel, message, create_date
		   FROM `+Table+`
		  WHERE channel = ANY($1) AND id > $2 AND create_date > $3
		  ORDER BY id ASC
		  LIMIT $4`, channels, after, cutoff, limit)
	if err != nil {
		return nil, fmt.Errorf("bus: read notifications: %w", err)
	}
	defer rows.Close()

	events := []Event{}
	for rows.Next() {
		var event Event
		var message []byte
		if err := rows.Scan(&event.ID, &event.Channel, &message, &event.CreateDate); err != nil {
			return nil, fmt.Errorf("bus: scan notification: %w", err)
		}
		event.Message = message
		events = append(events, event)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("bus: iterate notifications: %w", err)
	}
	return events, nil
}

// PartnerChannelForUser returns the bus channel a user's own partner listens
// on. A user without a partner has no channel and receives nothing.
func PartnerChannelForUser(ctx context.Context, pool *db.Pool, userID int64) (string, error) {
	if pool == nil || userID <= 0 {
		return "", nil
	}
	var partnerID sql.NullInt64
	if err := pool.QueryRow(ctx, `SELECT partner_id FROM res_users WHERE id = $1`, userID).Scan(&partnerID); err != nil {
		// The pgx pool reports a missing row as pgx.ErrNoRows, not
		// database/sql's sql.ErrNoRows, so a user with no row must be matched
		// against the pgx sentinel.
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("bus: resolve partner for user %d: %w", userID, err)
	}
	if !partnerID.Valid || partnerID.Int64 <= 0 {
		return "", nil
	}
	return PartnerChannel(partnerID.Int64), nil
}

func writeEvents(w http.ResponseWriter, events []Event) int64 {
	var last int64
	for _, event := range events {
		data, err := json.Marshal(event)
		if err != nil {
			continue
		}
		if _, err := fmt.Fprintf(w, "id: %d\nevent: message\ndata: %s\n\n", event.ID, data); err != nil {
			return last
		}
		last = event.ID
	}
	flush(w)
	return last
}

func flush(w http.ResponseWriter) {
	if flusher, ok := w.(http.Flusher); ok {
		flusher.Flush()
	}
}

// replayStart reads the id the client last saw, from the last_id query
// parameter or the standard Last-Event-ID header. An absent or invalid value
// means "from the beginning".
func replayStart(c *gin.Context) int64 {
	raw := c.Query("last_id")
	if raw == "" {
		raw = c.GetHeader("Last-Event-ID")
	}
	if raw == "" {
		return 0
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id < 0 {
		return 0
	}
	return id
}

// requestUserID reads the authenticated user id set by the auth middleware.
func requestUserID(c *gin.Context) int64 {
	switch v := c.Value("uid").(type) {
	case int64:
		return v
	case int:
		return int64(v)
	default:
		return 0
	}
}
