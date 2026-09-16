package modules

import (
	"context"
	"database/sql"
	"encoding/xml"
	"fmt"
	"sort"
	"strings"

	"github.com/buya-v/godo/internal/db"
)

// ViewInheritanceManager handles view inheritance resolution and merging
type ViewInheritanceManager struct {
	dbPool      db.Querier
	xpathParser *SimpleXPathParser
}

// NewViewInheritanceManager creates a new view inheritance manager
func NewViewInheritanceManager(dbPool db.Querier) *ViewInheritanceManager {
	return &ViewInheritanceManager{
		dbPool:      dbPool,
		xpathParser: NewSimpleXPathParser(),
	}
}

// InheritanceNode represents a view in the inheritance graph
type InheritanceNode struct {
	ViewID     int
	ExternalID string // module.view_id format
	Model      string
	Type       string
	Arch       string
	Priority   int
	InheritID  *int // Database ID of parent view
	Children   []*InheritanceNode
	Processed  bool
}

// ResolveInheritance walks every view inheritance chain so an unsupported
// XPath or a dangling parent fails the install early. It no longer writes the
// merged result back into the parent's arch: the reference stores each view's
// authored arch and combines the chain when the view is read (get_views), and
// persisting the merge here made resolution non-idempotent -- the next run
// merged the children into their own previous output and the parent arch grew
// without bound. The combined arch is produced on demand by CombinedArch.
func (vim *ViewInheritanceManager) ResolveInheritance(ctx context.Context) error {
	// Step 1: Load all views with inheritance information
	nodes, err := vim.loadInheritanceGraph(ctx)
	if err != nil {
		return fmt.Errorf("failed to load inheritance graph: %w", err)
	}

	// Step 2: Build inheritance tree
	rootNodes, err := vim.buildInheritanceTree(ctx, nodes)
	if err != nil {
		return fmt.Errorf("failed to build inheritance tree: %w", err)
	}

	// Step 3: Process each inheritance chain (topological order)
	for _, root := range rootNodes {
		if err := vim.processInheritanceChain(ctx, root); err != nil {
			return fmt.Errorf("failed to process inheritance chain for view %d: %w", root.ViewID, err)
		}
	}

	return nil
}

// loadInheritanceGraph loads all views and their inheritance relationships
func (vim *ViewInheritanceManager) loadInheritanceGraph(ctx context.Context) (map[int]*InheritanceNode, error) {
	query := `
		SELECT 
			v.id,
			COALESCE(imd.module || '.' || imd.name, '') as external_id,
			v.model,
			v.type,
			v.arch,
			v.priority,
			v.inherit_id
		FROM ir_ui_view v
		LEFT JOIN ir_model_data imd ON imd.res_id = v.id AND imd.model = 'ir.ui.view'
		WHERE v.active = true
		ORDER BY v.priority DESC, v.id ASC
	`

	rows, err := vim.dbPool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query views: %w", err)
	}
	defer rows.Close()

	nodes := make(map[int]*InheritanceNode)
	for rows.Next() {
		var node InheritanceNode
		var inheritID sql.NullInt64
		var externalID sql.NullString

		err := rows.Scan(
			&node.ViewID,
			&externalID,
			&node.Model,
			&node.Type,
			&node.Arch,
			&node.Priority,
			&inheritID,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan view: %w", err)
		}

		if externalID.Valid {
			node.ExternalID = externalID.String
		}
		if inheritID.Valid {
			id := int(inheritID.Int64)
			node.InheritID = &id
		}

		node.Children = []*InheritanceNode{}
		nodes[node.ViewID] = &node
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating rows: %w", err)
	}

	return nodes, nil
}

// buildInheritanceTree builds the inheritance tree structure
func (vim *ViewInheritanceManager) buildInheritanceTree(ctx context.Context, nodes map[int]*InheritanceNode) ([]*InheritanceNode, error) {
	// Link children to parents
	for _, node := range nodes {
		if node.InheritID != nil {
			parent, exists := nodes[*node.InheritID]
			if !exists {
				// Parent view not found - this is an error
				return nil, fmt.Errorf("parent view %d not found for view %d", *node.InheritID, node.ViewID)
			}
			parent.Children = append(parent.Children, node)
		}
	}

	// Sort children of each node by priority (higher priority first)
	for _, node := range nodes {
		if len(node.Children) > 1 {
			sort.SliceStable(node.Children, func(i, j int) bool {
				if node.Children[i].Priority != node.Children[j].Priority {
					return node.Children[i].Priority > node.Children[j].Priority
				}
				return node.Children[i].ViewID < node.Children[j].ViewID
			})
		}
	}

	// Find root nodes (views without inherit_id)
	var rootNodes []*InheritanceNode
	for _, node := range nodes {
		if node.InheritID == nil {
			rootNodes = append(rootNodes, node)
		}
	}

	// Sort root nodes deterministically by ViewID
	sort.SliceStable(rootNodes, func(i, j int) bool {
		return rootNodes[i].ViewID < rootNodes[j].ViewID
	})

	return rootNodes, nil
}

// processInheritanceChain processes a single inheritance chain (depth-first)
func (vim *ViewInheritanceManager) processInheritanceChain(ctx context.Context, node *InheritanceNode) error {
	// Process children first (they inherit from this node)
	for _, child := range node.Children {
		if err := vim.processInheritanceChain(ctx, child); err != nil {
			return err
		}
	}

	// If this node has children, merge them in memory only. The merged arch is
	// deliberately not persisted; readers combine the chain with CombinedArch.
	if len(node.Children) > 0 {
		mergedArch := node.Arch
		for _, child := range node.Children {
			var err error
			mergedArch, err = vim.mergeView(mergedArch, child.Arch, child.ViewID)
			if err != nil {
				return fmt.Errorf("failed to merge view %d into %d: %w", child.ViewID, node.ViewID, err)
			}
		}
		node.Arch = mergedArch
	}

	return nil
}

// CombinedArch returns the arch a reader should serve for the given view: the
// view's own module-loaded arch with every active view that inherits from it
// applied in priority order (higher priority first, then id ascending). This
// mirrors the reference, which keeps each view's authored arch (arch_db) and
// combines the inheritance chain at read time instead of overwriting the
// parent. A view with no inheriting children is returned byte-for-byte
// unchanged, so views that use no inheritance -- all of today's module views
// -- are unaffected.
func CombinedArch(ctx context.Context, q db.Querier, viewID int) (string, error) {
	vim := &ViewInheritanceManager{dbPool: q, xpathParser: NewSimpleXPathParser()}
	return vim.combinedArch(ctx, viewID, make(map[int]bool))
}

// combinedArch loads viewID's own arch and recursively merges its inheriting
// children. seen guards against an inheritance cycle, which would otherwise
// recurse forever.
func (vim *ViewInheritanceManager) combinedArch(ctx context.Context, viewID int, seen map[int]bool) (string, error) {
	if seen[viewID] {
		return "", fmt.Errorf("inheritance cycle detected at view %d", viewID)
	}
	seen[viewID] = true
	defer delete(seen, viewID)

	var arch string
	err := vim.dbPool.QueryRow(ctx, `
		SELECT arch FROM ir_ui_view WHERE id = $1 AND active = true
	`, viewID).Scan(&arch)
	if err != nil {
		return "", err
	}

	childIDs, err := vim.inheritingViewIDs(ctx, viewID)
	if err != nil {
		return "", err
	}
	for _, childID := range childIDs {
		childArch, err := vim.combinedArch(ctx, childID, seen)
		if err != nil {
			return "", err
		}
		arch, err = vim.mergeView(arch, childArch, childID)
		if err != nil {
			return "", fmt.Errorf("failed to merge view %d into %d: %w", childID, viewID, err)
		}
	}

	return arch, nil
}

// inheritingViewIDs returns the active views whose inherit_id is viewID in the
// same order buildInheritanceTree merges them.
func (vim *ViewInheritanceManager) inheritingViewIDs(ctx context.Context, viewID int) ([]int, error) {
	rows, err := vim.dbPool.Query(ctx, `
		SELECT id FROM ir_ui_view
		WHERE inherit_id = $1 AND active = true
		ORDER BY priority DESC, id ASC
	`, viewID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// mergeView merges a child view's modifications into a parent view
func (vim *ViewInheritanceManager) mergeView(parentArch, childArch string, childViewID int) (string, error) {
	// Parse child view XML to extract modifications
	childMods, err := vim.parseInheritanceModifications(childArch)
	if err != nil {
		return "", fmt.Errorf("failed to parse child view modifications: %w", err)
	}

	// Start with parent architecture
	mergedArch := parentArch

	// Apply each modification
	for _, mod := range childMods {
		var mergeErr error
		mergedArch, mergeErr = vim.applyModification(mergedArch, mod)
		if mergeErr != nil {
			return "", fmt.Errorf("failed to apply modification: %w", mergeErr)
		}
	}

	return mergedArch, nil
}

// InheritanceModification represents a single view modification
type InheritanceModification struct {
	XPath    string // XPath expression or field name
	Position string // inside, replace, after, before
	Content  string // XML content to insert/replace
}

// parseInheritanceModifications parses child view XML to extract modifications
func (vim *ViewInheritanceManager) parseInheritanceModifications(childArch string) ([]InheritanceModification, error) {
	childArch = strings.TrimSpace(childArch)
	if childArch == "" {
		return nil, nil
	}

	// Wrap in a temporary root element to ensure valid single-root XML
	wrappedXML := "<root>" + childArch + "</root>"
	decoder := xml.NewDecoder(strings.NewReader(wrappedXML))
	decoder.Strict = false

	var modifications []InheritanceModification

	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}

		se, ok := token.(xml.StartElement)
		if !ok {
			continue
		}

		if se.Name.Local == "xpath" {
			var expr, position string
			for _, attr := range se.Attr {
				if attr.Name.Local == "expr" {
					expr = attr.Value
				} else if attr.Name.Local == "position" {
					position = attr.Value
				}
			}

			var elem struct {
				Content string `xml:",innerxml"`
			}
			if err := decoder.DecodeElement(&elem, &se); err == nil {
				if expr != "" && position != "" {
					modifications = append(modifications, InheritanceModification{
						XPath:    expr,
						Position: position,
						Content:  strings.TrimSpace(elem.Content),
					})
				}
			}
		} else if se.Name.Local == "field" {
			var name, position string
			for _, attr := range se.Attr {
				if attr.Name.Local == "name" {
					name = attr.Value
				} else if attr.Name.Local == "position" {
					position = attr.Value
				}
			}

			if position != "" {
				var elem struct {
					Content string `xml:",innerxml"`
				}
				if err := decoder.DecodeElement(&elem, &se); err == nil {
					if name != "" {
						modifications = append(modifications, InheritanceModification{
							XPath:    fmt.Sprintf("//field[@name='%s']", name),
							Position: position,
							Content:  strings.TrimSpace(elem.Content),
						})
					}
				}
			}
		}
	}

	if len(modifications) > 0 {
		return modifications, nil
	}

	// Fallback to manual string parsing if XML decoder found nothing (e.g. malformed or partial XML)
	return vim.parseXPathElementsManually(childArch)
}

// parseDirectModifications parses modifications without odoo wrapper (delegates to parseInheritanceModifications)
func (vim *ViewInheritanceManager) parseDirectModifications(childArch string) ([]InheritanceModification, error) {
	return vim.parseInheritanceModifications(childArch)
}

// parseXPathElementsManually extracts xpath elements using string matching (fallback)
func (vim *ViewInheritanceManager) parseXPathElementsManually(childArch string) ([]InheritanceModification, error) {
	var modifications []InheritanceModification

	// Look for <xpath> elements
	remaining := childArch
	for {
		startIdx := strings.Index(remaining, "<xpath")
		if startIdx == -1 {
			break
		}

		// Find the closing tag
		endIdx := strings.Index(remaining[startIdx:], "</xpath>")
		if endIdx == -1 {
			break
		}
		endIdx += startIdx + len("</xpath>")

		xpathElement := remaining[startIdx:endIdx]

		// Extract expr attribute (handles double and single quotes)
		var expr string
		if exprStart := strings.Index(xpathElement, `expr="`); exprStart != -1 {
			exprStart += len(`expr="`)
			if exprEnd := strings.Index(xpathElement[exprStart:], `"`); exprEnd != -1 {
				expr = xpathElement[exprStart : exprStart+exprEnd]
			}
		} else if exprStart := strings.Index(xpathElement, `expr='`); exprStart != -1 {
			exprStart += len(`expr='`)
			if exprEnd := strings.Index(xpathElement[exprStart:], `'`); exprEnd != -1 {
				expr = xpathElement[exprStart : exprStart+exprEnd]
			}
		}

		// Extract position attribute (handles double and single quotes)
		var position string
		if posStart := strings.Index(xpathElement, `position="`); posStart != -1 {
			posStart += len(`position="`)
			if posEnd := strings.Index(xpathElement[posStart:], `"`); posEnd != -1 {
				position = xpathElement[posStart : posStart+posEnd]
			}
		} else if posStart := strings.Index(xpathElement, `position='`); posStart != -1 {
			posStart += len(`position='`)
			if posEnd := strings.Index(xpathElement[posStart:], `'`); posEnd != -1 {
				position = xpathElement[posStart : posStart+posEnd]
			}
		}

		// Extract content between > and </xpath>
		contentStart := strings.Index(xpathElement, ">")
		contentEnd := strings.LastIndex(xpathElement, "</xpath>")
		var content string
		if contentStart != -1 && contentEnd != -1 && contentEnd > contentStart {
			content = strings.TrimSpace(xpathElement[contentStart+1 : contentEnd])
		}

		if expr != "" && position != "" {
			modifications = append(modifications, InheritanceModification{
				XPath:    expr,
				Position: position,
				Content:  content,
			})
		}

		// Move past this element
		remaining = remaining[endIdx:]
	}

	return modifications, nil
}

// applyModification applies a single modification to the parent XML string
// Supports XPath expressions via SimpleXPathParser
func (vim *ViewInheritanceManager) applyModification(parentArch string, mod InheritanceModification) (string, error) {
	// Try XPath parser first (supports common patterns)
	if vim.xpathParser.ValidateXPath(mod.XPath) {
		result, err := vim.xpathParser.ApplyModification(parentArch, mod.XPath, mod.Position, mod.Content)
		if err == nil {
			return result, nil
		}
		// If XPath parsing fails, fall through to field-based matching
	}

	// Fallback: Simple field-based matching (for backward compatibility)
	if strings.HasPrefix(mod.XPath, "//field[@name='") && strings.HasSuffix(mod.XPath, "']") {
		fieldName := strings.TrimPrefix(strings.TrimSuffix(mod.XPath, "']"), "//field[@name='")
		return vim.applyFieldModification(parentArch, fieldName, mod.Position, mod.Content)
	}

	// If both fail, return error
	return parentArch, fmt.Errorf("unsupported XPath expression: %s", mod.XPath)
}

// applyFieldModification applies a field-based modification using string manipulation
func (vim *ViewInheritanceManager) applyFieldModification(
	parentArch string,
	fieldName string,
	position string,
	content string,
) (string, error) {
	// Normalize whitespace in parentArch for better matching
	parentArch = strings.TrimSpace(parentArch)

	// Find the target field in the XML - try multiple patterns
	fieldPatterns := []string{
		fmt.Sprintf(`<field name="%s"`, fieldName),
		fmt.Sprintf(`<field name='%s'`, fieldName),
		fmt.Sprintf(`<field name="%s">`, fieldName),
		fmt.Sprintf(`<field name='%s'>`, fieldName),
	}

	var fieldIndex = -1
	for _, pattern := range fieldPatterns {
		idx := strings.Index(parentArch, pattern)
		if idx != -1 {
			fieldIndex = idx
			break
		}
	}

	if fieldIndex == -1 {
		return parentArch, fmt.Errorf("field '%s' not found in parent view", fieldName)
	}

	// Find the closing tag for this field
	fieldStart := fieldIndex
	fieldEnd := vim.findFieldEnd(parentArch, fieldStart)

	// Extract the field element
	fieldElement := parentArch[fieldStart:fieldEnd]

	// Apply modification based on position
	switch position {
	case "replace":
		// Replace the entire field element
		return parentArch[:fieldStart] + content + parentArch[fieldEnd:], nil

	case "inside":
		// Insert content inside the field element (before closing tag)
		firstGt := strings.Index(fieldElement, ">")
		if firstGt != -1 {
			opening := fieldElement[:firstGt+1]
			trimmed := strings.TrimSpace(opening[:len(opening)-1])
			if strings.HasSuffix(trimmed, "/") {
				// Self-closing tag, convert to opening + content + closing
				fieldNameAttr := vim.extractFieldName(fieldElement)
				if fieldNameAttr == "" {
					fieldNameAttr = fieldName
				}
				newField := fmt.Sprintf(`<field name="%s">%s</field>`, fieldNameAttr, strings.TrimSpace(content))
				return parentArch[:fieldStart] + newField + parentArch[fieldEnd:], nil
			}
		}

		closeTagIdx := strings.LastIndex(fieldElement, "</field>")
		if closeTagIdx != -1 {
			return parentArch[:fieldStart] + fieldElement[:closeTagIdx] + strings.TrimSpace(content) + fieldElement[closeTagIdx:] + parentArch[fieldEnd:], nil
		}
		closingTagIndex := strings.LastIndex(fieldElement, ">")
		if closingTagIndex == -1 {
			return parentArch, fmt.Errorf("invalid field element structure")
		}
		return parentArch[:fieldStart] + fieldElement[:closingTagIndex+1] + strings.TrimSpace(content) + fieldElement[closingTagIndex+1:] + parentArch[fieldEnd:], nil

	case "after":
		// Insert content after the field element
		return parentArch[:fieldEnd] + strings.TrimSpace(content) + parentArch[fieldEnd:], nil

	case "before":
		// Insert content before the field element
		insertedContent := strings.TrimSpace(content)
		if insertedContent != "" {
			return parentArch[:fieldStart] + "\n\t\t" + insertedContent + fieldElement + parentArch[fieldEnd:], nil
		}
		return parentArch, nil

	case "attributes":
		// Set or remove attributes on the field element (position="attributes").
		newField, err := vim.xpathParser.applyAttributesToElement(fieldElement, content)
		if err != nil {
			return parentArch, err
		}
		return parentArch[:fieldStart] + newField + parentArch[fieldEnd:], nil

	default:
		return parentArch, fmt.Errorf("unknown position: %s", position)
	}
}

// Helper functions for string-based XML manipulation
func (vim *ViewInheritanceManager) findFieldEnd(xml string, startIndex int) int {
	// Find the end of the field element
	firstGt := strings.Index(xml[startIndex:], ">")
	if firstGt == -1 {
		return len(xml)
	}

	openingTag := xml[startIndex : startIndex+firstGt+1]
	trimmedOpeningTag := strings.TrimSpace(openingTag[:len(openingTag)-1])
	if strings.HasSuffix(trimmedOpeningTag, "/") {
		return startIndex + firstGt + 1
	}

	// Not self-closing; find matching </field> taking nested <field> into account
	openTagEnd := startIndex + firstGt + 1
	depth := 1
	pos := openTagEnd

	for pos < len(xml) {
		idx := strings.Index(xml[pos:], "<")
		if idx == -1 {
			break
		}
		tagStart := pos + idx

		if strings.HasPrefix(xml[tagStart:], "</field") {
			rem := xml[tagStart+len("</field"):]
			remTrimmed := strings.TrimLeft(rem, " \t\r\n")
			if strings.HasPrefix(remTrimmed, ">") {
				gtIdx := strings.Index(xml[tagStart:], ">")
				if gtIdx != -1 {
					tagEnd := tagStart + gtIdx + 1
					depth--
					if depth == 0 {
						return tagEnd
					}
					pos = tagEnd
					continue
				}
			}
		}

		if strings.HasPrefix(xml[tagStart:], "<field") {
			afterNameIdx := tagStart + len("<field")
			if afterNameIdx < len(xml) {
				ch := xml[afterNameIdx]
				if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '/' || ch == '>' {
					gtIdx := strings.Index(xml[tagStart:], ">")
					if gtIdx != -1 {
						tagEnd := tagStart + gtIdx + 1
						tagStr := xml[tagStart:tagEnd]
						trimmedTag := strings.TrimSpace(tagStr[:len(tagStr)-1])
						if !strings.HasSuffix(trimmedTag, "/") {
							depth++
						}
						pos = tagEnd
						continue
					}
				}
			}
		}

		pos = tagStart + 1
	}

	// Fallback: return end of opening tag
	return openTagEnd
}

func (vim *ViewInheritanceManager) extractFieldName(fieldElement string) string {
	// Extract name attribute from field element
	nameStart := strings.Index(fieldElement, `name="`)
	if nameStart == -1 {
		nameStart = strings.Index(fieldElement, `name='`)
		if nameStart == -1 {
			return ""
		}
		nameStart += 6
		nameEnd := strings.Index(fieldElement[nameStart:], `'`)
		if nameEnd == -1 {
			return ""
		}
		return fieldElement[nameStart : nameStart+nameEnd]
	}
	nameStart += 6 // len(`name="`)
	nameEnd := strings.Index(fieldElement[nameStart:], `"`)
	if nameEnd == -1 {
		return ""
	}
	return fieldElement[nameStart : nameStart+nameEnd]
}
