package domain

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// ParseString parses a domain string (JSON format) into a Domain object
// Supports formats:
//   - JSON array: `[["field", "=", "value"]]`
//   - Python-like: `[('field', '=', 'value')]` (converted to JSON)
func ParseString(domainStr string) (Domain, error) {
	if domainStr == "" {
		return Domain{}, nil
	}

	// Try to parse as JSON first
	var domain Domain
	err := json.Unmarshal([]byte(domainStr), &domain)
	if err == nil {
		return domain, nil
	}

	// If JSON parsing fails, try to parse Python-like format
	// Format: [('field', '=', 'value')] or [["field", "=", "value"]]
	domainStr = strings.TrimSpace(domainStr)
	if !strings.HasPrefix(domainStr, "[") || !strings.HasSuffix(domainStr, "]") {
		return nil, fmt.Errorf("invalid domain format: must start with [ and end with ]")
	}

	// Remove outer brackets
	domainStr = domainStr[1 : len(domainStr)-1]
	domainStr = strings.TrimSpace(domainStr)

	if domainStr == "" {
		return Domain{}, nil
	}

	// Parse Python tuple format: ('field', '=', 'value')
	// This is a simple parser - for complex domains, use JSON format
	parts := strings.Split(domainStr, "),")
	domain = Domain{}

	for _, part := range parts {
		part = strings.TrimSpace(part)
		part = strings.TrimPrefix(part, "(")
		part = strings.TrimSuffix(part, ")")
		part = strings.TrimSpace(part)

		if part == "" {
			continue
		}

		// Split by comma, handling quoted strings
		fields := parseTupleFields(part)
		if len(fields) >= 3 {
			// Convert value to appropriate type
			value := parseValue(fields[2])
			domain = append(domain, []interface{}{fields[0], fields[1], value})
		}
	}

	return domain, nil
}

// parseTupleFields parses fields from a tuple string, handling quoted values
func parseTupleFields(tupleStr string) []string {
	var fields []string
	var current strings.Builder
	inQuotes := false
	quoteChar := byte(0)

	for i := 0; i < len(tupleStr); i++ {
		char := tupleStr[i]

		if !inQuotes {
			if char == '\'' || char == '"' {
				inQuotes = true
				quoteChar = char
				continue
			}
			if char == ',' {
				field := strings.TrimSpace(current.String())
				if field != "" {
					fields = append(fields, field)
				}
				current.Reset()
				continue
			}
		} else {
			if char == quoteChar {
				inQuotes = false
				quoteChar = 0
				continue
			}
		}

		current.WriteByte(char)
	}

	// Add last field
	field := strings.TrimSpace(current.String())
	if field != "" {
		fields = append(fields, field)
	}

	return fields
}

// parseValue converts a string value to appropriate type
func parseValue(valueStr string) interface{} {
	valueStr = strings.TrimSpace(valueStr)
	
	// Remove quotes
	if (strings.HasPrefix(valueStr, "'") && strings.HasSuffix(valueStr, "'")) ||
		(strings.HasPrefix(valueStr, `"`) && strings.HasSuffix(valueStr, `"`)) {
		valueStr = valueStr[1 : len(valueStr)-1]
		return valueStr
	}

	// Try to parse as number
	if num, err := strconv.ParseInt(valueStr, 10, 64); err == nil {
		return num
	}
	if num, err := strconv.ParseFloat(valueStr, 64); err == nil {
		return num
	}

	// Try to parse as boolean
	if valueStr == "True" || valueStr == "true" {
		return true
	}
	if valueStr == "False" || valueStr == "false" {
		return false
	}

	// Return as string
	return valueStr
}

