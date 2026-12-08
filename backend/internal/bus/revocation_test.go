package bus_test

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/buya-v/godo/internal/api/middleware"
	"github.com/buya-v/godo/internal/bus"
	"github.com/buya-v/godo/internal/security"
)

// TestBusStreamClosesAfterRevocation: an SSE stream opened with a valid token
// is re-checked while it is open. Once the user's security_version is bumped
// (logout, a rights change) the stream closes and delivers nothing further.
func TestBusStreamClosesAfterRevocation(t *testing.T) {
	pool := busTestPool(t)
	gin.SetMode(gin.TestMode)

	streamer := bus.NewStreamer(pool)
	streamer.PollInterval = 50 * time.Millisecond
	streamer.HeartbeatInterval = 50 * time.Millisecond
	engine := gin.New()
	engine.GET(bus.StreamPath, middleware.AuthMiddleware(), streamer.Handler())
	srv := httptest.NewServer(engine)
	t.Cleanup(srv.Close)

	userID, partnerID, token := userWithPartner(t, pool)
	channel := bus.PartnerChannel(partnerID)
	events := openStream(t, srv, token, "")

	// The stream works before the revocation.
	first := publish(t, pool, channel, "before revocation")
	select {
	case ev, ok := <-events:
		if !ok || ev.ID != first {
			t.Fatalf("before revocation: got %+v (open=%v), want event %d", ev, ok, first)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("before revocation: no event delivered")
	}

	if err := security.BumpSecurityVersion(context.Background(), pool, []int64{userID}); err != nil {
		t.Fatalf("bump: %v", err)
	}
	publish(t, pool, channel, "after revocation")

	deadline := time.After(3 * time.Second)
	for {
		select {
		case ev, ok := <-events:
			if !ok {
				return // closed: the revoked stream ended
			}
			t.Fatalf("revoked stream delivered event %d", ev.ID)
		case <-deadline:
			t.Fatal("revoked stream is still open 3s after the revocation")
		}
	}
}
