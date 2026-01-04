package modules

import (
	"strconv"
	"strings"
)

// CompareVersions compares two semantic version strings.
// Returns:
//
//	1 if v1 > v2
//	0 if v1 == v2
//	-1 if v1 < v2
//
// Supports versions like "1.0.0", "1.2.3", "2.0", "1"
func CompareVersions(v1, v2 string) int {
	if v1 == v2 {
		return 0
	}

	parts1 := parseVersion(v1)
	parts2 := parseVersion(v2)

	// Compare each part
	maxLen := len(parts1)
	if len(parts2) > maxLen {
		maxLen = len(parts2)
	}

	for i := 0; i < maxLen; i++ {
		var p1, p2 int
		if i < len(parts1) {
			p1 = parts1[i]
		}
		if i < len(parts2) {
			p2 = parts2[i]
		}

		if p1 > p2 {
			return 1
		}
		if p1 < p2 {
			return -1
		}
	}

	return 0
}

// parseVersion parses a version string into integer parts
func parseVersion(v string) []int {
	// Remove any prefix like "v" or "V"
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")

	// Split on dots
	parts := strings.Split(v, ".")
	result := make([]int, 0, len(parts))

	for _, part := range parts {
		// Handle parts with suffixes like "1-beta", "2-rc1"
		// Just take the numeric prefix
		numStr := ""
		for _, c := range part {
			if c >= '0' && c <= '9' {
				numStr += string(c)
			} else {
				break
			}
		}

		if numStr != "" {
			num, err := strconv.Atoi(numStr)
			if err == nil {
				result = append(result, num)
			}
		}
	}

	return result
}

// IsNewerVersion returns true if newVersion is newer than oldVersion
func IsNewerVersion(newVersion, oldVersion string) bool {
	return CompareVersions(newVersion, oldVersion) > 0
}

// NormalizeVersion normalizes a version string to a standard format
func NormalizeVersion(v string) string {
	parts := parseVersion(v)
	if len(parts) == 0 {
		return "0.0.0"
	}

	// Ensure at least 3 parts
	for len(parts) < 3 {
		parts = append(parts, 0)
	}

	result := make([]string, len(parts))
	for i, p := range parts {
		result[i] = strconv.Itoa(p)
	}

	return strings.Join(result, ".")
}
