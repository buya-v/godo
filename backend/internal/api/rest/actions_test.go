package rest

import (
	"testing"
)

func TestParseID(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    int64
		wantErr bool
	}{
		{"valid positive", "123", 123, false},
		{"valid large", "9223372036854775807", 9223372036854775807, false},
		{"valid one", "1", 1, false},
		{"valid zero", "0", 0, false},
		{"negative", "-5", -5, false},
		{"empty string", "", 0, true},
		{"non-numeric", "abc", 0, true},
		{"mixed", "123abc", 123, false}, // Sscanf parses until non-digit
		{"float", "123.45", 123, false}, // Sscanf parses until decimal
		{"whitespace", " 123", 123, false}, // Sscanf handles leading whitespace
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseID(tt.input)
			if (err != nil) != tt.wantErr {
				t.Errorf("parseID(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
				return
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("parseID(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}
