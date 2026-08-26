package modules

import (
	"context"
	"database/sql"
	"encoding/xml"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/buya-v/godo/internal/db"
)

// ViewInheritanceManager handles view inheritance resolution and merging
type ViewInheritanceManager struct {
	dbPool      *db.Pool
	viewCache   *ViewCache
	xpathParser *SimpleXPathParser
}

// NewViewInheritanceManager creates a new view inheritance manager
func NewViewInheritanceManager(dbPool *db.Pool) *ViewInheritanceManager {
	return &ViewInheritanceManager{
		dbPool:      dbPool,
		viewCache:   NewViewCache(dbPool, 5*time.Minute),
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

// ResolveInheritance resolves all view inheritance chains and stores merged views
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

	// If this node has children, merge them
	if len(node.Children) > 0 {
		mergedArch := node.Arch

		// Sort children by priority (higher priority first)
		// Children are already sorted by priority from SQL query

		// Merge each child into the parent
		for _, child := range node.Children {
			var err error
			mergedArch, err = vim.mergeView(mergedArch, child.Arch, child.ViewID)
			if err != nil {
				return fmt.Errorf("failed to merge view %d into %d: %w", child.ViewID, node.ViewID, err)
			}
		}

		// Update the node's architecture with merged version
		_, err := vim.dbPool.Exec(ctx, `
			UPDATE ir_ui_view
			SET arch = $1, updated_at = CURRENT_TIMESTAMP
			WHERE id = $2
		`, mergedArch, node.ViewID)
		if err == nil {
			// Invalidate cache for this view
			vim.viewCache.InvalidateByID(node.ViewID)
			vim.viewCache.InvalidateByModel(node.Model)
		}
		if err != nil {
			return fmt.Errorf("failed to update merged view: %w", err)
		}
	}

	return nil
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
	var modifications []InheritanceModification

	// Parse the child view XML
	var childData struct {
		XMLName xml.Name `xml:"odoo"`
		XPath   []struct {
			Expr     string `xml:"expr,attr"`
			Position string `xml:"position,attr"`
			Content  string `xml:",innerxml"`
		} `xml:"xpath"`
		Fields []struct {
			Name     string `xml:"name,attr"`
			Position string `xml:"position,attr"`
			Content  string `xml:",innerxml"`
		} `xml:"field"`
	}

	decoder := xml.NewDecoder(strings.NewReader(childArch))
	if err := decoder.Decode(&childData); err != nil {
		// Try parsing as direct modifications (without odoo wrapper)
		return vim.parseDirectModifications(childArch)
	}

	// Extract XPath modifications
	for _, xp := range childData.XPath {
		modifications = append(modifications, InheritanceModification{
			XPath:    xp.Expr,
			Position: xp.Position,
			Content:  strings.TrimSpace(xp.Content),
		})
	}

	// Extract field-based modifications (simpler syntax)
	for _, field := range childData.Fields {
		if field.Position != "" {
			modifications = append(modifications, InheritanceModification{
				XPath:    fmt.Sprintf("//field[@name='%s']", field.Name),
				Position: field.Position,
				Content:  strings.TrimSpace(field.Content),
			})
		}
	}

	return modifications, nil
}

// parseDirectModifications parses modifications without odoo wrapper
func (vim *ViewInheritanceManager) parseDirectModifications(childArch string) ([]InheritanceModification, error) {
	var modifications []InheritanceModification

	// Normalize whitespace
	childArch = strings.TrimSpace(childArch)

	// Wrap in a temporary root element to handle multiple top-level elements
	wrappedXML := "<root>" + childArch + "</root>"

	var root struct {
		XPath []struct {
			Expr     string `xml:"expr,attr"`
			Position string `xml:"position,attr"`
			Content  string `xml:",innerxml"`
		} `xml:"xpath"`
		Fields []struct {
			Name     string `xml:"name,attr"`
			Position string `xml:"position,attr"`
			Content  string `xml:",innerxml"`
		} `xml:"field"`
	}

	decoder := xml.NewDecoder(strings.NewReader(wrappedXML))
	decoder.Strict = false // Allow more lenient parsing
	if err := decoder.Decode(&root); err != nil {
		// If parsing fails, try manual string extraction
		return vim.parseXPathElementsManually(childArch)
	}

	// Extract XPath modifications
	for _, xp := range root.XPath {
		if xp.Expr != "" {
			modifications = append(modifications, InheritanceModification{
				XPath:    xp.Expr,
				Position: xp.Position,
				Content:  strings.TrimSpace(xp.Content),
			})
		}
	}

	// Extract field-based modifications
	for _, field := range root.Fields {
		if field.Position != "" && field.Name != "" {
			modifications = append(modifications, InheritanceModification{
				XPath:    fmt.Sprintf("//field[@name='%s']", field.Name),
				Position: field.Position,
				Content:  strings.TrimSpace(field.Content),
			})
		}
	}

	return modifications, nil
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

		// Extract expr attribute
		exprStart := strings.Index(xpathElement, `expr="`)
		var expr string
		if exprStart != -1 {
			exprStart += len(`expr="`)
			exprEnd := strings.Index(xpathElement[exprStart:], `"`)
			if exprEnd != -1 {
				expr = xpathElement[exprStart : exprStart+exprEnd]
			}
		}

		// Extract position attribute
		posStart := strings.Index(xpathElement, `position="`)
		var position string
		if posStart != -1 {
			posStart += len(`position="`)
			posEnd := strings.Index(xpathElement[posStart:], `"`)
			if posEnd != -1 {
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
// Now supports XPath expressions via SimpleXPathParser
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
		closingTagIndex := strings.LastIndex(fieldElement, ">")
		if closingTagIndex == -1 {
			return parentArch, fmt.Errorf("invalid field element structure")
		}
		// Check if it's self-closing
		if closingTagIndex > 0 && fieldElement[closingTagIndex-1] == '/' {
			// Self-closing tag, convert to opening + content + closing
			fieldNameAttr := vim.extractFieldName(fieldElement)
			if fieldNameAttr == "" {
				fieldNameAttr = fieldName
			}
			newField := fmt.Sprintf(`<field name="%s">%s</field>`, fieldNameAttr, strings.TrimSpace(content))
			return parentArch[:fieldStart] + newField + parentArch[fieldEnd:], nil
		} else {
			// Has closing tag, insert before it
			return parentArch[:fieldStart] + fieldElement[:closingTagIndex+1] + strings.TrimSpace(content) + fieldElement[closingTagIndex+1:] + parentArch[fieldEnd:], nil
		}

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

	default:
		return parentArch, fmt.Errorf("unknown position: %s", position)
	}
}

// Helper functions for string-based XML manipulation
func (vim *ViewInheritanceManager) findFieldEnd(xml string, startIndex int) int {
	// Find the end of the field element
	// Look for either self-closing /> or closing </field>

	// First, check if it's self-closing
	selfCloseIndex := strings.Index(xml[startIndex:], "/>")
	if selfCloseIndex != -1 {
		return startIndex + selfCloseIndex + 2
	}

	// Otherwise, find the closing tag
	closingTag := "</field>"
	closingIndex := strings.Index(xml[startIndex:], closingTag)
	if closingIndex != -1 {
		return startIndex + closingIndex + len(closingTag)
	}

	// Fallback: return end of string (shouldn't happen)
	return len(xml)
}

func (vim *ViewInheritanceManager) extractFieldName(fieldElement string) string {
	// Extract name attribute from field element
	nameStart := strings.Index(fieldElement, `name="`)
	if nameStart == -1 {
		return ""
	}
	nameStart += 6 // len(`name="`)
	nameEnd := strings.Index(fieldElement[nameStart:], `"`)
	if nameEnd == -1 {
		return ""
	}
	return fieldElement[nameStart : nameStart+nameEnd]
}
