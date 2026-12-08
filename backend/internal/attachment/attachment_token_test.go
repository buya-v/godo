package attachment

import (
	"context"
	"errors"
	"testing"
)

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("entropy unavailable") }

func TestAccessTokenFailsClosedWhenRandomFails(t *testing.T) {
	saved := tokenRandom
	tokenRandom = failingReader{}
	t.Cleanup(func() { tokenRandom = saved })

	if token, err := newAccessToken(); err == nil || token != "" {
		t.Fatalf("newAccessToken() = %q, %v; want \"\" and an error", token, err)
	}
	if token := generateAccessToken(); token != "" {
		t.Fatalf("generateAccessToken() = %q; want \"\"", token)
	}
	// Create refuses before touching the database or the filestore: the
	// service has no pool, so reaching either would panic.
	svc := &AttachmentService{}
	if id, err := svc.Create(context.Background(), &Attachment{Name: "x.txt", Datas: []byte("x")}); err == nil || id != 0 {
		t.Fatalf("Create() = %d, %v; want 0 and an error", id, err)
	}
}
