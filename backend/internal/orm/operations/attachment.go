package operations

import (
	"crypto/sha1"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
)

// normalizeAttachmentValues reproduces the reference's ir.attachment
// derivation before the INSERT. Odoo accepts file content as a base64 `datas`
// string and derives the stored type, mimetype, byte size and sha1 checksum
// from the decoded bytes; writing the base64 text straight into the bytea
// column left the derived columns at their defaults, so a JSON-RPC read
// answered an octet-stream mimetype, size 0 and no checksum. A url attachment
// carries no content and is left untouched.
func normalizeAttachmentValues(values map[string]interface{}) error {
	if values == nil {
		return nil
	}
	raw, hasDatas := values["datas"]
	if !hasDatas {
		return nil
	}
	content, present, err := decodeAttachmentDatas(raw)
	if err != nil {
		return err
	}
	if !present {
		return nil
	}
	sum := sha1.Sum(content)
	values["type"] = "binary"
	values["datas"] = content
	values["file_size"] = int64(len(content))
	values["checksum"] = hex.EncodeToString(sum[:])
	values["mimetype"] = detectAttachmentMimetype(content)
	return nil
}

// decodeAttachmentDatas accepts the reference's base64 `datas` string, or raw
// bytes from an in-process caller. An empty value means "no content" so the
// derived columns stay at their defaults.
func decodeAttachmentDatas(raw interface{}) ([]byte, bool, error) {
	switch value := raw.(type) {
	case string:
		if value == "" {
			return nil, false, nil
		}
		cleaned := strings.Map(func(r rune) rune {
			switch r {
			case '\n', '\r', ' ', '\t':
				return -1
			}
			return r
		}, value)
		decoded, err := base64.StdEncoding.DecodeString(cleaned)
		if err != nil {
			return nil, false, fmt.Errorf("invalid base64 attachment content: %w", err)
		}
		return decoded, true, nil
	case []byte:
		if len(value) == 0 {
			return nil, false, nil
		}
		return value, true, nil
	default:
		return nil, false, nil
	}
}

// detectAttachmentMimetype guesses the media type from the file content, the
// way the reference's guess_mimetype does, and drops the charset parameter
// DetectContentType appends so a text file reads "text/plain" rather than
// "text/plain; charset=utf-8".
func detectAttachmentMimetype(content []byte) string {
	mime := http.DetectContentType(content)
	if idx := strings.IndexByte(mime, ';'); idx >= 0 {
		mime = mime[:idx]
	}
	mime = strings.TrimSpace(mime)
	if mime == "" {
		return "application/octet-stream"
	}
	return mime
}
