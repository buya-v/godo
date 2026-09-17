package bus_test

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"

	"github.com/buya-v/godo/internal/api/middleware"
	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/bus"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/testutil"
)

// These tests run against the shared PostgreSQL test database (TEST_DB_NAME).
// Each test creates its own users and partners, so every bus channel it uses
// belongs to that test alone.

// sseEvent is one server-sent event: the id line and the raw data line.
type sseEvent struct {
	ID   int64
	Data []byte
}

// busTestPool returns the shared test pool with the real BUS-001a migration
// applied. testutil.SharedTestDB maintains its own inline schema and does not
// run backend/migrations, so the test applies the migration file the backend
// ships; it is idempotent, so repeating it across tests is safe.
func busTestPool(t *testing.T) *db.Pool {
	t.Helper()
	pool := testutil.SharedTestDB(t)
	migration, err := os.ReadFile("../../migrations/000061_bus_bus.up.sql")
	if err != nil {
		t.Fatalf("read bus migration: %v", err)
	}
	if _, err := pool.Exec(context.Background(), string(migration)); err != nil {
		t.Fatalf("apply bus migration: %v", err)
	}
	return pool
}

// newBusServer starts an httptest server whose /api/v1/bus/stream route is
// guarded by the real Authorization-header middleware. poll overrides the
// safety-net table poll so tests can isolate the Redis wake-up path; a poll of
// zero keeps the package default.
func newBusServer(t *testing.T, pool *db.Pool, poll time.Duration) *httptest.Server {
	t.Helper()
	gin.SetMode(gin.TestMode)

	streamer := bus.NewStreamer(pool)
	if poll > 0 {
		streamer.PollInterval = poll
	}
	streamer.HeartbeatInterval = time.Hour

	engine := gin.New()
	engine.GET(bus.StreamPath, middleware.AuthMiddleware(), streamer.Handler())

	srv := httptest.NewServer(engine)
	t.Cleanup(srv.Close)
	return srv
}

// userWithPartner creates a partner and a user pointing at it, and returns the
// user id plus a token valid for the real auth middleware.
func userWithPartner(t *testing.T, pool *db.Pool) (int64, int64, string) {
	t.Helper()
	ctx := context.Background()
	partnerID := testutil.GetTestPartnerID(ctx, pool, t)
	userID := testutil.GetTestUserID(ctx, pool, t)
	if _, err := pool.Exec(ctx, `UPDATE res_users SET partner_id = $1 WHERE id = $2`, partnerID, userID); err != nil {
		t.Fatalf("link user %d to partner %d: %v", userID, partnerID, err)
	}
	token, err := auth.GenerateToken(userID, fmt.Sprintf("bus_test_%d", userID), "bus-test@example.com")
	if err != nil {
		t.Fatalf("generate token for user %d: %v", userID, err)
	}
	return userID, partnerID, token
}

// openStream connects to the bus stream with the given token and optional query
// string. It returns once the server has flushed the response headers, which
// happens after the handler has confirmed its channel subscription and replayed
// older rows.
func openStream(t *testing.T, srv *httptest.Server, token, query string) <-chan sseEvent {
	t.Helper()
	events, _ := openStreamWithCancel(t, srv, token, query)
	return events
}

// openStreamWithCancel is openStream plus the request's cancel function, so a
// test can close just this stream (and assert the handler unregisters it)
// without waiting for cleanup.
func openStreamWithCancel(t *testing.T, srv *httptest.Server, token, query string) (<-chan sseEvent, func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+bus.StreamPath+query, nil)
	if err != nil {
		cancel()
		t.Fatalf("build stream request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		t.Fatalf("open stream: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		cancel()
		t.Fatalf("open stream: status %d, body %s", resp.StatusCode, body)
	}
	t.Cleanup(func() {
		cancel()
		resp.Body.Close()
	})
	return readSSE(resp.Body), cancel
}

// waitForSubscribers blocks until the process-wide subscriber has exactly want
// streams registered on channel, so a test does not race the handler's
// asynchronous registration and unregistration.
func waitForSubscribers(t *testing.T, channel string, want int) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if got := bus.SubscriberCount(channel); got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("subscriber count for %s = %d, want %d", channel, bus.SubscriberCount(channel), want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// readSSE parses id/data pairs out of an event stream.
func readSSE(r io.Reader) <-chan sseEvent {
	events := make(chan sseEvent, 32)
	go func() {
		defer close(events)
		scanner := bufio.NewScanner(r)
		var id int64
		var data string
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case line == "":
				if data != "" {
					events <- sseEvent{ID: id, Data: []byte(data)}
					data = ""
					id = 0
				}
			case strings.HasPrefix(line, "id: "):
				id, _ = strconv.ParseInt(strings.TrimPrefix(line, "id: "), 10, 64)
			case strings.HasPrefix(line, "data: "):
				data = strings.TrimPrefix(line, "data: ")
			}
		}
	}()
	return events
}

// publish writes one notification and returns its stored id.
func publish(t *testing.T, pool *db.Pool, channel, body string) int64 {
	t.Helper()
	id, err := bus.Publish(context.Background(), pool, channel, map[string]string{
		"type": "mail.message",
		"body": body,
	})
	if err != nil {
		t.Fatalf("publish on %s: %v", channel, err)
	}
	return id
}

// waitEvent blocks until the next event arrives or fails the test.
func waitEvent(t *testing.T, events <-chan sseEvent, timeout time.Duration, what string) sseEvent {
	t.Helper()
	select {
	case ev, ok := <-events:
		if !ok {
			t.Fatalf("%s: stream closed before any event", what)
		}
		return ev
	case <-time.After(timeout):
		t.Fatalf("%s: timed out after %s waiting for an event", what, timeout)
		return sseEvent{}
	}
}

// expectNoEvent fails if any event arrives within d.
func expectNoEvent(t *testing.T, events <-chan sseEvent, d time.Duration, what string) {
	t.Helper()
	select {
	case ev, ok := <-events:
		if ok {
			t.Fatalf("%s: received an unexpected event id=%d data=%s", what, ev.ID, ev.Data)
		}
	case <-time.After(d):
	}
}

// assertEvent checks the id, channel and body of a delivered notification.
func assertEvent(t *testing.T, ev sseEvent, wantID int64, wantChannel, wantBody string) {
	t.Helper()
	if ev.ID != wantID {
		t.Fatalf("event id = %d, want %d (data %s)", ev.ID, wantID, ev.Data)
	}
	var payload bus.Event
	if err := json.Unmarshal(ev.Data, &payload); err != nil {
		t.Fatalf("decode event data %s: %v", ev.Data, err)
	}
	if payload.Channel != wantChannel {
		t.Fatalf("event channel = %q, want %q", payload.Channel, wantChannel)
	}
	var message map[string]string
	if err := json.Unmarshal(payload.Message, &message); err != nil {
		t.Fatalf("decode event message %s: %v", payload.Message, err)
	}
	if message["body"] != wantBody {
		t.Fatalf("event body = %q, want %q", message["body"], wantBody)
	}
}

func uniqueBody(t *testing.T) string {
	t.Helper()
	return fmt.Sprintf("bus-test-%d-%d", os.Getpid(), time.Now().UnixNano())
}

// TestStreamDeliversOnlyOwnersChannel checks multi-client delivery and
// isolation: two clients of different users each receive their own partner's
// notifications and never the other user's.
func TestStreamDeliversOnlyOwnersChannel(t *testing.T) {
	pool := busTestPool(t)
	srv := newBusServer(t, pool, 100*time.Millisecond)

	_, partnerA, tokenA := userWithPartner(t, pool)
	_, partnerB, tokenB := userWithPartner(t, pool)

	eventsA := openStream(t, srv, tokenA, "")
	eventsB := openStream(t, srv, tokenB, "")

	bodyA := uniqueBody(t)
	idA := publish(t, pool, bus.PartnerChannel(partnerA), bodyA)
	evA := waitEvent(t, eventsA, 3*time.Second, "client A")
	assertEvent(t, evA, idA, bus.PartnerChannel(partnerA), bodyA)
	expectNoEvent(t, eventsB, 700*time.Millisecond, "client B must not see A's channel")

	bodyB := uniqueBody(t)
	idB := publish(t, pool, bus.PartnerChannel(partnerB), bodyB)
	evB := waitEvent(t, eventsB, 3*time.Second, "client B")
	assertEvent(t, evB, idB, bus.PartnerChannel(partnerB), bodyB)
	expectNoEvent(t, eventsA, 700*time.Millisecond, "client A must not see B's channel")
}

// TestStreamReplayRespectsLastID checks reconnect: a client that comes back
// with last_id receives exactly the notifications it missed, once.
func TestStreamReplayRespectsLastID(t *testing.T) {
	pool := busTestPool(t)
	srv := newBusServer(t, pool, 100*time.Millisecond)

	_, partner, token := userWithPartner(t, pool)
	channel := bus.PartnerChannel(partner)

	body1, body2, body3 := uniqueBody(t), uniqueBody(t), uniqueBody(t)
	id1 := publish(t, pool, channel, body1)
	id2 := publish(t, pool, channel, body2)
	id3 := publish(t, pool, channel, body3)

	// The client had seen id2 and reconnects: it must get id3 and nothing else.
	reconnected := openStream(t, srv, token, fmt.Sprintf("?last_id=%d", id2))
	ev := waitEvent(t, reconnected, 3*time.Second, "reconnected client")
	assertEvent(t, ev, id3, channel, body3)
	expectNoEvent(t, reconnected, 1500*time.Millisecond, "reconnected client must not repeat or reorder")

	// A fresh client (no last_id) replays the recent rows in id order; all
	// three were published just now, inside the replay window.
	fresh := openStream(t, srv, token, "")
	for _, want := range []struct {
		id   int64
		body string
	}{{id1, body1}, {id2, body2}, {id3, body3}} {
		assertEvent(t, waitEvent(t, fresh, 3*time.Second, "fresh client"), want.id, channel, want.body)
	}
}

// TestStreamFreshSubscriberIsBoundedByReplayWindow checks that a fresh
// subscriber (no last_id) is not handed a channel's whole retained backlog.
// The reference's bus.bus._poll reads, for last == 0, only rows created within
// its 50s longpolling window (addons/bus/models/bus.py: TIMEOUT = 50), while a
// reconnect with a last id returns every row newer than it. godo mirrors both:
// without the window the fresh subscriber replays every row still retained
// (24h of a busy channel), which starves the live notification behind the
// backlog. The channel here holds far more rows older than the window than it
// holds inside it.
func TestStreamFreshSubscriberIsBoundedByReplayWindow(t *testing.T) {
	pool := busTestPool(t)
	srv := newBusServer(t, pool, 100*time.Millisecond)

	_, partner, token := userWithPartner(t, pool)
	channel := bus.PartnerChannel(partner)

	// Seed a backlog older than the window, oldest id first so the ids ascend
	// with create_date.
	const backlog = 25
	oldestID := int64(0)
	for i := 0; i < backlog; i++ {
		created := time.Now().Add(-2*time.Hour - time.Duration(backlog-i)*time.Second)
		id := insertBusRow(t, pool, channel, created)
		if i == 0 {
			oldestID = id
		}
	}

	body := uniqueBody(t)
	freshID := publish(t, pool, channel, body)

	// A fresh client must see only the row published inside the window, never
	// the older backlog, even though it is still retained and readable.
	fresh := openStream(t, srv, token, "")
	assertEvent(t, waitEvent(t, fresh, 3*time.Second, "fresh client"), freshID, channel, body)
	expectNoEvent(t, fresh, 1500*time.Millisecond, "fresh client must not replay the backlog outside the window")

	// A reconnect that names the oldest backlog row still gets the backlog it
	// missed: the window bounds only the fresh first poll.
	reconnected := openStream(t, srv, token, fmt.Sprintf("?last_id=%d", oldestID))
	ev := waitEvent(t, reconnected, 3*time.Second, "reconnected client")
	if ev.ID != oldestID+1 {
		t.Fatalf("reconnected client first event id = %d, want %d (backlog must be replayed on reconnect)", ev.ID, oldestID+1)
	}
}

// TestStreamCannotSubscribeToAnotherUsersChannel checks that the stream
// ignores client-supplied channel parameters and serves only the caller's own
// partner channel.
func TestStreamCannotSubscribeToAnotherUsersChannel(t *testing.T) {
	pool := busTestPool(t)
	srv := newBusServer(t, pool, 100*time.Millisecond)

	_, partnerA, tokenA := userWithPartner(t, pool)
	_, partnerB, tokenB := userWithPartner(t, pool)

	eventsB := openStream(t, srv, tokenB, "")

	// Client A explicitly asks for B's channel; the server must ignore it.
	query := "?channel=" + url.QueryEscape(bus.PartnerChannel(partnerB)) +
		"&channels=" + url.QueryEscape(bus.PartnerChannel(partnerB)) +
		"&last_id=0"
	eventsA := openStream(t, srv, tokenA, query)

	bodyB := uniqueBody(t)
	idB := publish(t, pool, bus.PartnerChannel(partnerB), bodyB)
	assertEvent(t, waitEvent(t, eventsB, 3*time.Second, "owner B"), idB, bus.PartnerChannel(partnerB), bodyB)
	expectNoEvent(t, eventsA, 700*time.Millisecond, "A must not receive B's channel")

	// A's own channel still works after the rejected request.
	bodyA := uniqueBody(t)
	idA := publish(t, pool, bus.PartnerChannel(partnerA), bodyA)
	assertEvent(t, waitEvent(t, eventsA, 3*time.Second, "A's own channel"), idA, bus.PartnerChannel(partnerA), bodyA)
}

// TestStreamRequiresAuthentication checks the endpoint refuses a request with
// no Authorization header instead of falling back to a default user.
func TestStreamRequiresAuthentication(t *testing.T) {
	pool := busTestPool(t)
	srv := newBusServer(t, pool, 100*time.Millisecond)

	resp, err := http.Get(srv.URL + bus.StreamPath)
	if err != nil {
		t.Fatalf("request stream without token: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
	}
}

// TestStreamWakesOnRedisPublish exercises the Redis wake-up path: with the
// table poll effectively disabled, a notification can only arrive if the
// publish woke the waiting subscription. It skips when Redis is unreachable.
func TestStreamWakesOnRedisPublish(t *testing.T) {
	client := redisTestClient(t)
	bus.InitRedis(client)
	t.Cleanup(func() {
		bus.InitRedis(nil)
		client.Close()
	})

	pool := busTestPool(t)
	srv := newBusServer(t, pool, time.Hour)

	_, partner, token := userWithPartner(t, pool)
	events := openStream(t, srv, token, "")

	body := uniqueBody(t)
	id := publish(t, pool, bus.PartnerChannel(partner), body)
	assertEvent(t, waitEvent(t, events, 3*time.Second, "redis wake-up"), id, bus.PartnerChannel(partner), body)
}

// TestStreamTwoStreamsShareSubscriberAndUnregister checks the single
// process-wide subscriber: two open streams on one channel both wake from one
// publish, and a stream that closes is removed from the registry.
func TestStreamTwoStreamsShareSubscriberAndUnregister(t *testing.T) {
	client := redisTestClient(t)
	bus.InitRedis(client)
	t.Cleanup(func() {
		bus.InitRedis(nil)
		client.Close()
	})

	pool := busTestPool(t)
	srv := newBusServer(t, pool, time.Hour)

	_, partner, token := userWithPartner(t, pool)
	channel := bus.PartnerChannel(partner)

	eventsA, cancelA := openStreamWithCancel(t, srv, token, "")
	eventsB, cancelB := openStreamWithCancel(t, srv, token, "")
	defer cancelB()

	waitForSubscribers(t, channel, 2)

	body := uniqueBody(t)
	id := publish(t, pool, channel, body)
	assertEvent(t, waitEvent(t, eventsA, 3*time.Second, "stream A"), id, channel, body)
	assertEvent(t, waitEvent(t, eventsB, 3*time.Second, "stream B"), id, channel, body)

	cancelA()
	waitForSubscribers(t, channel, 1)
}

// redisTestClient connects to the Redis instance the bus wake-up uses and skips
// the test when it is unreachable, so the Redis-dependent tests do not fail on
// a machine without one.
func redisTestClient(t *testing.T) *redis.Client {
	t.Helper()
	addr := net.JoinHostPort(envOr("REDIS_HOST", "localhost"), envOr("REDIS_PORT", "6380"))
	client := redis.NewClient(&redis.Options{Addr: addr})
	pingCtx, cancelPing := context.WithTimeout(context.Background(), 2*time.Second)
	err := client.Ping(pingCtx).Err()
	cancelPing()
	if err != nil {
		client.Close()
		t.Skipf("Redis not available at %s: %v", addr, err)
	}
	return client
}

// TestPartnerChannelForUserMissingUser checks the no-row branch: the pgx pool
// reports a missing row as pgx.ErrNoRows, so an id with no res_users row must
// resolve to no channel and no error. Before the fix the sql.ErrNoRows
// sentinel never matched and the handler returned a wrapped query error.
func TestPartnerChannelForUserMissingUser(t *testing.T) {
	pool := busTestPool(t)
	ctx := context.Background()
	var missingID int64
	if err := pool.QueryRow(ctx, `SELECT COALESCE(MAX(id), 0) + 1 FROM res_users`).Scan(&missingID); err != nil {
		t.Fatalf("pick a missing user id: %v", err)
	}
	channel, err := bus.PartnerChannelForUser(ctx, pool, missingID)
	if err != nil {
		t.Fatalf("missing user %d should not error: %v", missingID, err)
	}
	if channel != "" {
		t.Fatalf("channel for missing user = %q, want empty", channel)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
