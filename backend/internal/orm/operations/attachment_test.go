package operations

import (
	"bytes"
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"testing"
)

// textFixture is a 21-byte text payload with no filename extension; the
// reference stores text/plain for it and computes the sha1 of the bytes.
var textFixture = []byte("ZQ7 attachment text!\n")

// pngFixture is a 70-byte 1x1 PNG.
var pngFixture = []byte{
	0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d,
	0x49, 0x48, 0x44, 0x52, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
	0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89, 0x00, 0x00, 0x00,
	0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0xda, 0x63, 0xfc, 0xcf, 0xc0, 0x50,
	0x0f, 0x00, 0x04, 0x85, 0x01, 0x80, 0x84, 0xa9, 0x8c, 0x21, 0x00, 0x00,
	0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42, 0x60, 0x82,
}

func sha1Hex(t *testing.T, content []byte) string {
	t.Helper()
	sum := sha1.Sum(content)
	return hex.EncodeToString(sum[:])
}

func TestNormalizeAttachmentValuesBinary(t *testing.T) {
	values := map[string]interface{}{
		"name":     "ZQ7-ATT-text.bin",
		"datas":    base64.StdEncoding.EncodeToString(textFixture),
		"mimetype": "application/x-caller-said-so",
	}
	if err := normalizeAttachmentValues(values); err != nil {
		t.Fatalf("normalizeAttachmentValues: %v", err)
	}
	if got := values["type"]; got != "binary" {
		t.Errorf("type = %#v, want binary", got)
	}
	if got, ok := values["datas"].([]byte); !ok || !bytes.Equal(got, textFixture) {
		t.Errorf("datas = %#v, want the decoded %d bytes", values["datas"], len(textFixture))
	}
	if got := values["file_size"]; got != int64(len(textFixture)) {
		t.Errorf("file_size = %#v, want %d", got, len(textFixture))
	}
	if got := values["checksum"]; got != sha1Hex(t, textFixture) {
		t.Errorf("checksum = %#v, want %s", got, sha1Hex(t, textFixture))
	}
	if got := values["mimetype"]; got != "text/plain" {
		t.Errorf("mimetype = %#v, want text/plain (guessed from content, not the caller)", got)
	}
}

func TestNormalizeAttachmentValuesGuessesMimetypeFromContent(t *testing.T) {
	cases := []struct {
		name    string
		content []byte
		want    string
	}{
		{"png", pngFixture, "image/png"},
		{"text", textFixture, "text/plain"},
		{"unknown", []byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05}, "application/octet-stream"},
	}
	for _, tc := range cases {
		values := map[string]interface{}{"datas": base64.StdEncoding.EncodeToString(tc.content)}
		if err := normalizeAttachmentValues(values); err != nil {
			t.Fatalf("%s: normalizeAttachmentValues: %v", tc.name, err)
		}
		if got := values["mimetype"]; got != tc.want {
			t.Errorf("%s mimetype = %#v, want %q", tc.name, got, tc.want)
		}
		if got := values["file_size"]; got != int64(len(tc.content)) {
			t.Errorf("%s file_size = %#v, want %d", tc.name, got, len(tc.content))
		}
	}
}

func TestNormalizeAttachmentValuesAcceptsRawBytes(t *testing.T) {
	values := map[string]interface{}{"datas": append([]byte(nil), pngFixture...)}
	if err := normalizeAttachmentValues(values); err != nil {
		t.Fatalf("normalizeAttachmentValues: %v", err)
	}
	if got := values["mimetype"]; got != "image/png" {
		t.Errorf("mimetype = %#v, want image/png", got)
	}
	if got := values["file_size"]; got != int64(len(pngFixture)) {
		t.Errorf("file_size = %#v, want %d", got, len(pngFixture))
	}
}

func TestNormalizeAttachmentValuesLeavesUrlUntouched(t *testing.T) {
	values := map[string]interface{}{"name": "link", "type": "url", "url": "https://example.com/x"}
	if err := normalizeAttachmentValues(values); err != nil {
		t.Fatalf("normalizeAttachmentValues: %v", err)
	}
	for _, key := range []string{"datas", "file_size", "checksum", "mimetype"} {
		if _, present := values[key]; present {
			t.Errorf("url attachment gained %q = %#v, want no derived value", key, values[key])
		}
	}
	if got := values["type"]; got != "url" {
		t.Errorf("type = %#v, want url", got)
	}
}

func TestNormalizeAttachmentValuesEmptyAndInvalidDatas(t *testing.T) {
	values := map[string]interface{}{"datas": ""}
	if err := normalizeAttachmentValues(values); err != nil {
		t.Fatalf("empty datas: %v", err)
	}
	if _, present := values["checksum"]; present {
		t.Errorf("empty datas computed a checksum: %#v", values["checksum"])
	}
	if err := normalizeAttachmentValues(map[string]interface{}{"datas": "not base64!!"}); err == nil {
		t.Errorf("invalid base64 datas did not error")
	}
}
