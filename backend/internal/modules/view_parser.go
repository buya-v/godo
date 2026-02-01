package modules

import (
	"context"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"
)

// EnhancedViewParser provides advanced XML view parsing capabilities
type EnhancedViewParser struct {
	dbPool *db.Pool
}

// NewEnhancedViewParser creates a new enhanced view parser
func NewEnhancedViewParser(dbPool *db.Pool) *EnhancedViewParser {
	return &EnhancedViewParser{
		dbPool: dbPool,
	}
}

// EnhancedViewData represents parsed view data with enhanced features
type EnhancedViewData struct {
	XMLName xml.Name             `xml:"odoo"`
	Records []EnhancedViewRecord `xml:"record"`
}

// EnhancedViewRecord represents a view record with enhanced attributes
type EnhancedViewRecord struct {
	ID    string          `xml:"id,attr"`
	Model string          `xml:"model,attr"`
	View  EnhancedViewDef `xml:"field"`
}

// EnhancedViewDef represents an enhanced view definition
type EnhancedViewDef struct {
	Name     string            `xml:"name,attr"`
	Type     string            `xml:"type,attr"`
	Priority int               `xml:"priority,attr"`
	Inherit  string            `xml:"inherit_id,attr"`
	Arch     *ArchField        `xml:"arch,attr"` // Can be attribute or nested element
	ArchElem *ArchFieldElement `xml:"arch"`      // Nested arch element
	Domain   string            `xml:"domain,attr"`
	Context  string            `xml:"context,attr"`
}

// ArchField represents the arch field which can be:
// 1. An attribute: <field name="arch" type="xml">...</field>
// 2. A nested element: <field name="arch" type="xml"><form>...</form></field>
type ArchField struct {
	Type string `xml:"type,attr"`
	Data string `xml:",chardata"`
}

// ArchFieldElement represents nested arch XML content
type ArchFieldElement struct {
	XMLName xml.Name
	Content string `xml:",innerxml"`
}

// ParseEnhancedView parses an enhanced XML view with support for:
// - Nested XML structures
// - eval attributes
// - ref attributes
// - domain and context attributes
func (p *EnhancedViewParser) ParseEnhancedView(ctx context.Context, xmlData []byte) (*EnhancedViewData, error) {
	var viewData EnhancedViewData
	if err := xml.Unmarshal(xmlData, &viewData); err != nil {
		return nil, fmt.Errorf("failed to parse XML: %w", err)
	}

	// Process each record to resolve refs, eval expressions, etc.
	for i := range viewData.Records {
		if err := p.processViewRecord(ctx, &viewData.Records[i]); err != nil {
			return nil, fmt.Errorf("failed to process view record %s: %w", viewData.Records[i].ID, err)
		}
	}

	return &viewData, nil
}

// processViewRecord processes a view record to resolve refs, eval expressions, etc.
func (p *EnhancedViewParser) processViewRecord(ctx context.Context, record *EnhancedViewRecord) error {
	// Get the arch content (from attribute or nested element)
	archContent := p.getArchContent(&record.View)

	// Process arch content for ref attributes
	archContent = p.resolveRefs(ctx, archContent)

	// Process arch content for eval attributes
	archContent, err := p.processEval(ctx, archContent)
	if err != nil {
		return fmt.Errorf("failed to process eval expressions: %w", err)
	}

	// Store processed arch
	if record.View.ArchElem != nil {
		record.View.ArchElem.Content = archContent
	} else if record.View.Arch != nil {
		record.View.Arch.Data = archContent
	}

	// Parse domain if present
	if record.View.Domain != "" {
		// Domain is already in string format, validate it
		_, err := dom.ParseString(record.View.Domain)
		if err != nil {
			return fmt.Errorf("invalid domain: %w", err)
		}
	}

	// Parse context if present (JSON-like format)
	if record.View.Context != "" {
		// Context parsing is handled at runtime, just validate format
		// For now, we just store it as-is
	}

	return nil
}

// getArchContent extracts arch content from either attribute or nested element
func (p *EnhancedViewParser) getArchContent(view *EnhancedViewDef) string {
	if view.ArchElem != nil && view.ArchElem.Content != "" {
		return view.ArchElem.Content
	}
	if view.Arch != nil && view.Arch.Data != "" {
		return view.Arch.Data
	}
	return ""
}

// resolveRefs resolves ref attributes in XML content
// Format: ref="module.external_id" -> resolves to actual record ID
func (p *EnhancedViewParser) resolveRefs(ctx context.Context, xmlContent string) string {
	// Use simple string replacement for MVP
	// In production, use proper XML parsing
	lines := strings.Split(xmlContent, "\n")
	var result []string

	for _, line := range lines {
		if strings.Contains(line, `ref="`) {
			// Extract ref value
			startIdx := strings.Index(line, `ref="`)
			if startIdx != -1 {
				startIdx += 5 // Skip `ref="`
				endIdx := strings.Index(line[startIdx:], `"`)
				if endIdx != -1 {
					refValue := line[startIdx : startIdx+endIdx]

					// Resolve ref
					resolved, err := p.resolveRef(ctx, refValue)
					if err == nil && resolved != "" {
						// Replace ref with resolved value
						oldRef := `ref="` + refValue + `"`
						newRef := `ref="` + resolved + `"`
						line = strings.Replace(line, oldRef, newRef, 1)
					}
				}
			}
		}
		result = append(result, line)
	}

	return strings.Join(result, "\n")
}

// resolveRef resolves a single ref reference
func (p *EnhancedViewParser) resolveRef(ctx context.Context, refStr string) (string, error) {
	// Format: "module.external_id"
	parts := strings.SplitN(refStr, ".", 2)
	if len(parts) != 2 {
		return "", fmt.Errorf("invalid ref format: %s", refStr)
	}

	module := parts[0]
	externalID := parts[1]

	// Query ir_model_data for the reference
	var resID int
	err := p.dbPool.QueryRow(ctx, `
		SELECT res_id
		FROM ir_model_data
		WHERE module = $1 AND name = $2
		LIMIT 1
	`, module, externalID).Scan(&resID)

	if err != nil {
		return "", fmt.Errorf("ref not found: %s", refStr)
	}

	// Return as string ID (for use in XML attributes)
	return strconv.Itoa(resID), nil
}

// processEval processes eval attributes in XML content
// Format: eval="[('field', '=', value)]" -> evaluates Python-like expressions
func (p *EnhancedViewParser) processEval(ctx context.Context, xmlContent string) (string, error) {
	// Find all eval attributes
	// Pattern: eval="expression"
	lines := strings.Split(xmlContent, "\n")
	var result []string

	for _, line := range lines {
		if strings.Contains(line, `eval="`) {
			// Extract eval value
			startIdx := strings.Index(line, `eval="`)
			if startIdx != -1 {
				startIdx += 6 // Skip `eval="`
				endIdx := strings.Index(line[startIdx:], `"`)
				if endIdx != -1 {
					evalExpr := line[startIdx : startIdx+endIdx]

					// Evaluate expression
					evaluated, err := p.evaluateExpression(ctx, evalExpr)
					if err == nil {
						// Replace eval with evaluated value
						oldEval := `eval="` + evalExpr + `"`
						// Remove eval attribute and replace with actual value
						// This is simplified - in production, we'd need proper XML parsing
						line = strings.Replace(line, oldEval, evaluated, 1)
					}
				}
			}
		}
		result = append(result, line)
	}

	return strings.Join(result, "\n"), nil
}

// evaluateExpression evaluates a Python-like expression
// Supports common patterns:
// - Lists: [1, 2, 3]
// - Tuples: ('field', '=', 'value')
// - Domain expressions: [('field', '=', value)]
// - Simple values: "string", 123, True, False
func (p *EnhancedViewParser) evaluateExpression(ctx context.Context, expr string) (string, error) {
	expr = strings.TrimSpace(expr)

	// Handle domain expressions: [('field', '=', 'value')]
	if strings.HasPrefix(expr, "[") && strings.HasSuffix(expr, "]") {
		// Parse domain
		domainStr := expr[1 : len(expr)-1] // Remove brackets

		// Try to parse as domain
		domain, err := dom.ParseString("[" + domainStr + "]")
		if err == nil {
			// Convert domain back to string (simplified)
			return fmt.Sprintf("%v", domain), nil
		}

		// If not a domain, treat as list
		return expr, nil
	}

	// Handle tuples: ('field', '=', 'value')
	if strings.HasPrefix(expr, "(") && strings.HasSuffix(expr, ")") {
		// Parse tuple
		tupleStr := expr[1 : len(expr)-1] // Remove parentheses
		parts := strings.Split(tupleStr, ",")

		// Clean up parts
		var cleaned []string
		for _, part := range parts {
			part = strings.TrimSpace(part)
			// Remove quotes if present
			if (strings.HasPrefix(part, `'`) && strings.HasSuffix(part, `'`)) ||
				(strings.HasPrefix(part, `"`) && strings.HasSuffix(part, `"`)) {
				part = part[1 : len(part)-1]
			}
			cleaned = append(cleaned, part)
		}

		// Return as space-separated string (simplified)
		return strings.Join(cleaned, " "), nil
	}

	// Handle simple values
	// Remove quotes if present
	if (strings.HasPrefix(expr, `'`) && strings.HasSuffix(expr, `'`)) ||
		(strings.HasPrefix(expr, `"`) && strings.HasSuffix(expr, `"`)) {
		return expr[1 : len(expr)-1], nil
	}

	// Handle booleans
	if expr == "True" {
		return "true", nil
	}
	if expr == "False" {
		return "false", nil
	}

	// Handle None
	if expr == "None" {
		return "", nil
	}

	// Return as-is for numbers and other values
	return expr, nil
}

// GetProcessedArch returns the processed arch content for a view
func (p *EnhancedViewParser) GetProcessedArch(view *EnhancedViewDef) string {
	return p.getArchContent(view)
}

// GetDomain returns the parsed domain for a view
func (p *EnhancedViewParser) GetDomain(view *EnhancedViewDef) (dom.Domain, error) {
	if view.Domain == "" {
		return dom.Domain{}, nil
	}
	return dom.ParseString(view.Domain)
}

// GetContext returns the context as a map (simplified - context is JSON-like)
func (p *EnhancedViewParser) GetContext(view *EnhancedViewDef) map[string]interface{} {
	// Context parsing is simplified - in production, use proper JSON parsing
	// For now, return empty map
	// Context is typically evaluated at runtime, not at parse time
	return make(map[string]interface{})
}
