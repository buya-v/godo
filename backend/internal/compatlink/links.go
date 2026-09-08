// Package compatlink implements the traceability contract between
// implementation tasks/pull requests and the capability IDs recorded in the
// compatibility ledger (docs/compatibility/MATRIX.md).
//
// A task or pull request is considered linked when its body declares the
// capability it touches using one of the supported forms:
//
//	Capability ID: ORM-008
//	Capability IDs: ORM-008, SEC-001
//	[ORM-008] fixes the inheritance conflict check
//
// The canonical set of valid IDs is the first column of the ledger.
package compatlink

import (
	"bufio"
	"fmt"
	"os"
	"regexp"
	"strings"
)

// capabilityIDRE matches a single valid capability ID token. Ledger IDs use an
// uppercase prefix followed by one or more dash-separated segments
// (for example ORM-008, E2E-PERM-001, APP-CRM-001).
var capabilityIDRE = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:-[A-Z0-9]+)+$`)

// capabilityFieldRE matches a "Capability ID(s):" declaration on its own line.
var capabilityFieldRE = regexp.MustCompile(`(?im)^\s*capability\s+ids?\s*:\s*(.+?)\s*$`)

// bracketedRefRE matches bracketed capability ID tags such as [ORM-008].
var bracketedRefRE = regexp.MustCompile(`(?i)\[([A-Z][A-Z0-9]*(?:-[A-Z0-9]+)+)\]`)

// idTokenRE matches capability-ID-shaped tokens inside a declaration value.
// It is case-insensitive so lowercase references normalize to the canonical
// uppercase form.
var idTokenRE = regexp.MustCompile(`(?i)[A-Z][A-Z0-9]*(?:-[A-Z0-9]+)+`)

// IsValidID reports whether id matches the canonical capability ID shape.
func IsValidID(id string) bool {
	return capabilityIDRE.MatchString(id)
}

// ExtractIDs reads the compatibility ledger and returns the set of capability
// IDs declared in its first column. Non-table lines, the header row, and rows
// without an ID-shaped first column are ignored.
func ExtractIDs(ledgerPath string) (map[string]bool, error) {
	file, err := os.Open(ledgerPath)
	if err != nil {
		return nil, fmt.Errorf("open ledger: %w", err)
	}
	defer file.Close()

	ids := make(map[string]bool)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		columns := strings.Split(line, "|")
		if len(columns) < 2 {
			continue
		}
		id := strings.TrimSpace(columns[1])
		if id == "" || id == "ID" || !IsValidID(id) {
			continue
		}
		ids[id] = true
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read ledger: %w", err)
	}
	return ids, nil
}

// ParseReferences extracts capability ID references from a task or pull
// request body. It recognizes both the explicit "Capability ID(s):" field and
// bracketed [ID] tags, normalizes them to uppercase, and returns them in
// order of first appearance with duplicates removed.
func ParseReferences(body string) []string {
	seen := make(map[string]bool)
	var refs []string

	add := func(id string) {
		id = strings.ToUpper(strings.TrimSpace(id))
		if id == "" || !IsValidID(id) || seen[id] {
			return
		}
		seen[id] = true
		refs = append(refs, id)
	}

	for _, match := range capabilityFieldRE.FindAllStringSubmatch(body, -1) {
		for _, token := range idTokenRE.FindAllString(match[1], -1) {
			add(token)
		}
	}
	for _, match := range bracketedRefRE.FindAllStringSubmatch(body, -1) {
		add(match[1])
	}

	return refs
}

// Check validates a task or pull request body against the ledger. It returns
// the referenced IDs, any referenced IDs that are not present in the ledger,
// and whether the body is missing a capability reference entirely.
func Check(body string, valid map[string]bool) (refs []string, invalid []string, missing bool) {
	refs = ParseReferences(body)
	if len(refs) == 0 {
		return nil, nil, true
	}
	for _, id := range refs {
		if !valid[id] {
			invalid = append(invalid, id)
		}
	}
	return refs, invalid, false
}
