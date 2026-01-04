package modules

import "testing"

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		v1       string
		v2       string
		expected int
	}{
		// Equal versions
		{"1.0.0", "1.0.0", 0},
		{"2.3.4", "2.3.4", 0},
		{"0.0.0", "0.0.0", 0},

		// v1 > v2
		{"2.0.0", "1.0.0", 1},
		{"1.1.0", "1.0.0", 1},
		{"1.0.1", "1.0.0", 1},
		{"1.10.0", "1.9.0", 1},
		{"2.0.0", "1.9.9", 1},

		// v1 < v2
		{"1.0.0", "2.0.0", -1},
		{"1.0.0", "1.1.0", -1},
		{"1.0.0", "1.0.1", -1},
		{"1.9.0", "1.10.0", -1},

		// Different lengths
		{"1.0", "1.0.0", 0},
		{"1", "1.0.0", 0},
		{"1.0.0", "1", 0},
		{"2.0", "1.0.0", 1},
		{"1.0.0", "2", -1},

		// With 'v' prefix
		{"v1.0.0", "1.0.0", 0},
		{"v2.0.0", "v1.0.0", 1},
		{"V1.0.0", "v1.0.0", 0},

		// With suffixes (ignores non-numeric parts)
		{"1.0.0-beta", "1.0.0", 0},
		{"1.0.0-rc1", "1.0.0-beta", 0},
		{"2.0.0-alpha", "1.0.0", 1},
	}

	for _, tt := range tests {
		result := CompareVersions(tt.v1, tt.v2)
		if result != tt.expected {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tt.v1, tt.v2, result, tt.expected)
		}
	}
}

func TestIsNewerVersion(t *testing.T) {
	tests := []struct {
		newVersion string
		oldVersion string
		expected   bool
	}{
		{"2.0.0", "1.0.0", true},
		{"1.1.0", "1.0.0", true},
		{"1.0.1", "1.0.0", true},
		{"1.0.0", "1.0.0", false},
		{"1.0.0", "2.0.0", false},
		{"1.0.0", "1.1.0", false},
	}

	for _, tt := range tests {
		result := IsNewerVersion(tt.newVersion, tt.oldVersion)
		if result != tt.expected {
			t.Errorf("IsNewerVersion(%q, %q) = %v, want %v", tt.newVersion, tt.oldVersion, result, tt.expected)
		}
	}
}

func TestNormalizeVersion(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"1.0.0", "1.0.0"},
		{"1.2.3", "1.2.3"},
		{"1.0", "1.0.0"},
		{"1", "1.0.0"},
		{"v1.0.0", "1.0.0"},
		{"", "0.0.0"},
		{"1.2.3.4", "1.2.3.4"},
	}

	for _, tt := range tests {
		result := NormalizeVersion(tt.input)
		if result != tt.expected {
			t.Errorf("NormalizeVersion(%q) = %q, want %q", tt.input, result, tt.expected)
		}
	}
}

func TestParseVersion(t *testing.T) {
	tests := []struct {
		input    string
		expected []int
	}{
		{"1.0.0", []int{1, 0, 0}},
		{"2.3.4", []int{2, 3, 4}},
		{"1.10.100", []int{1, 10, 100}},
		{"v1.0.0", []int{1, 0, 0}},
		{"1.0.0-beta", []int{1, 0, 0}},
		{"1.0", []int{1, 0}},
		{"1", []int{1}},
	}

	for _, tt := range tests {
		result := parseVersion(tt.input)
		if len(result) != len(tt.expected) {
			t.Errorf("parseVersion(%q) length = %d, want %d", tt.input, len(result), len(tt.expected))
			continue
		}
		for i := range result {
			if result[i] != tt.expected[i] {
				t.Errorf("parseVersion(%q)[%d] = %d, want %d", tt.input, i, result[i], tt.expected[i])
			}
		}
	}
}
