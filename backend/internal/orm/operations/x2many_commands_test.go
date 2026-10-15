package operations

import "testing"

func TestX2manyCommandOpcodeValues(t *testing.T) {
	tests := []struct {
		name string
		got  int
		want int
	}{
		{"cmdCreate", cmdCreate, 0},
		{"cmdUpdate", cmdUpdate, 1},
		{"cmdDelete", cmdDelete, 2},
		{"cmdUnlink", cmdUnlink, 3},
		{"cmdLink", cmdLink, 4},
		{"cmdClear", cmdClear, 5},
		{"cmdSet", cmdSet, 6},
	}
	for _, tt := range tests {
		if tt.got != tt.want {
			t.Errorf("%s = %d, want %d", tt.name, tt.got, tt.want)
		}
	}
}
