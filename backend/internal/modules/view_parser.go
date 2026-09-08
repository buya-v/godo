package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/db"
	dom "github.com/buya-v/godo/internal/orm/domain"
)

// EnhancedViewParser provides advanced XML view parsing capabilities
type EnhancedViewParser struct {
	dbPool db.Querier
}

// NewEnhancedViewParser creates a new enhanced view parser
func NewEnhancedViewParser(dbPool db.Querier) *EnhancedViewParser {
	return &EnhancedViewParser{
		dbPool: dbPool,
	}
}

// EnhancedViewData represents parsed view data with enhanced features
type EnhancedViewData struct {
	XMLName xml.Name             `xml:"odoo"`
	Records []EnhancedViewRecord `xml:"record"`
}

// UnmarshalXML implements custom XML unmarshaling to support <odoo>, <data>, and nested structures
func (v *EnhancedViewData) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	v.XMLName = start.Name
	v.Records = make([]EnhancedViewRecord, 0)

	for {
		tok, err := d.Token()
		if err != nil {
			if err == io.EOF {
				break
			}
			return err
		}

		switch elem := tok.(type) {
		case xml.StartElement:
			if elem.Name.Local == "record" {
				var raw rawRecord
				if err := d.DecodeElement(&raw, &elem); err != nil {
					return err
				}
				v.Records = append(v.Records, convertRawRecord(raw))
			}
		case xml.EndElement:
			if elem.Name == start.Name {
				return nil
			}
		}
	}
	return nil
}

// rawRecord represents an intermediate record representation for flexible field parsing
type rawRecord struct {
	ID     string     `xml:"id,attr"`
	Model  string     `xml:"model,attr"`
	Fields []rawField `xml:"field"`
}

// rawField represents a raw field tag inside a record
type rawField struct {
	Name     string `xml:"name,attr"`
	Type     string `xml:"type,attr"`
	Ref      string `xml:"ref,attr"`
	Eval     string `xml:"eval,attr"`
	Domain   string `xml:"domain,attr"`
	Context  string `xml:"context,attr"`
	Inherit  string `xml:"inherit_id,attr"`
	Priority string `xml:"priority,attr"`
	Value    string `xml:",chardata"`
	InnerXML string `xml:",innerxml"`
}

func convertRawRecord(raw rawRecord) EnhancedViewRecord {
	rec := EnhancedViewRecord{
		ID:    raw.ID,
		Model: raw.Model,
	}

	for _, f := range raw.Fields {
		// Populate direct attributes if present
		if f.Domain != "" {
			rec.View.Domain = f.Domain
		}
		if f.Context != "" {
			rec.View.Context = f.Context
		}
		if f.Inherit != "" {
			rec.View.Inherit = f.Inherit
		}
		if f.Type != "" && f.Type != "xml" && rec.View.Type == "" {
			rec.View.Type = f.Type
		}
		if f.Priority != "" {
			if p, err := strconv.Atoi(strings.TrimSpace(f.Priority)); err == nil {
				rec.View.Priority = p
			}
		}

		switch f.Name {
		case "name":
			val := strings.TrimSpace(f.Value)
			if val != "" {
				rec.View.Name = val
			} else if f.Eval != "" {
				rec.View.Name = f.Eval
			}
			// If field contains inner XML (e.g. <tree><field name="name"/></tree>)
			if strings.TrimSpace(f.InnerXML) != "" && rec.View.ArchElem == nil {
				rec.View.ArchElem = &ArchFieldElement{Content: f.InnerXML}
				rec.View.Arch = &ArchField{Type: "xml", Data: f.InnerXML}
			}
		case "model":
			val := strings.TrimSpace(f.Value)
			if val != "" {
				rec.View.Model = val
			} else if f.Eval != "" {
				rec.View.Model = f.Eval
			}
		case "type":
			val := strings.TrimSpace(f.Value)
			if val != "" {
				rec.View.Type = val
			} else if f.Eval != "" {
				rec.View.Type = f.Eval
			}
		case "priority":
			if f.Eval != "" {
				if p, err := strconv.Atoi(strings.TrimSpace(f.Eval)); err == nil {
					rec.View.Priority = p
				}
			} else if f.Value != "" {
				if p, err := strconv.Atoi(strings.TrimSpace(f.Value)); err == nil {
					rec.View.Priority = p
				}
			}
		case "inherit_id":
			if f.Ref != "" {
				rec.View.Inherit = f.Ref
			} else if f.Value != "" {
				rec.View.Inherit = strings.TrimSpace(f.Value)
			}
		case "domain":
			if f.Domain != "" {
				rec.View.Domain = f.Domain
			} else if f.Eval != "" {
				rec.View.Domain = f.Eval
			} else if f.Value != "" {
				rec.View.Domain = strings.TrimSpace(f.Value)
			}
		case "context":
			if f.Context != "" {
				rec.View.Context = f.Context
			} else if f.Eval != "" {
				rec.View.Context = f.Eval
			} else if f.Value != "" {
				rec.View.Context = strings.TrimSpace(f.Value)
			}
		case "arch":
			rec.View.ArchElem = &ArchFieldElement{Content: f.InnerXML}
			rec.View.Arch = &ArchField{Type: f.Type, Data: f.InnerXML}
		default:
			if rec.View.Name == "" && f.Name != "" {
				rec.View.Name = f.Name
			}
			if strings.TrimSpace(f.InnerXML) != "" && rec.View.ArchElem == nil {
				rec.View.ArchElem = &ArchFieldElement{Content: f.InnerXML}
				rec.View.Arch = &ArchField{Type: "xml", Data: f.InnerXML}
			}
		}
	}

	// Ensure Arch and ArchElem are synchronized
	if rec.View.ArchElem != nil && rec.View.Arch == nil {
		rec.View.Arch = &ArchField{Type: "xml", Data: rec.View.ArchElem.Content}
	} else if rec.View.Arch != nil && rec.View.ArchElem == nil {
		rec.View.ArchElem = &ArchFieldElement{Content: rec.View.Arch.Data}
	}

	return rec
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
	Model    string            `xml:"model,attr"` // Target model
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
	// First validate XML structure
	decoder := xml.NewDecoder(bytes.NewReader(xmlData))
	for {
		_, err := decoder.Token()
		if err != nil {
			if err == io.EOF {
				break
			}
			return nil, fmt.Errorf("failed to parse XML: %w", err)
		}
	}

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
	var err error
	archContent, err = p.processEval(ctx, archContent)
	if err != nil {
		return fmt.Errorf("failed to process eval expressions: %w", err)
	}

	// Store processed arch
	if record.View.ArchElem != nil {
		record.View.ArchElem.Content = archContent
	} else if record.View.Arch != nil {
		record.View.Arch.Data = archContent
	} else if archContent != "" {
		record.View.ArchElem = &ArchFieldElement{Content: archContent}
	}

	// Parse domain if present
	if record.View.Domain != "" {
		_, err := p.GetDomain(&record.View)
		if err != nil {
			return fmt.Errorf("invalid domain: %w", err)
		}
	}

	// Parse context if present
	if record.View.Context != "" {
		_ = p.GetContext(&record.View)
	}

	return nil
}

// getArchContent extracts arch content from either attribute or nested element
func (p *EnhancedViewParser) getArchContent(view *EnhancedViewDef) string {
	if view == nil {
		return ""
	}
	if view.ArchElem != nil && view.ArchElem.Content != "" {
		return view.ArchElem.Content
	}
	if view.Arch != nil && view.Arch.Data != "" {
		return view.Arch.Data
	}
	return ""
}

var (
	refDoubleQuoteRegex = regexp.MustCompile(`\bref="([^"]+)"`)
	refSingleQuoteRegex = regexp.MustCompile(`\bref='([^']+)'`)
)

// resolveRefs resolves ref attributes in XML content
// Format: ref="module.external_id" -> resolves to actual record ID
func (p *EnhancedViewParser) resolveRefs(ctx context.Context, xmlContent string) string {
	if !strings.Contains(xmlContent, "ref=") {
		return xmlContent
	}

	res := refDoubleQuoteRegex.ReplaceAllStringFunc(xmlContent, func(m string) string {
		sub := refDoubleQuoteRegex.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		refVal := sub[1]
		resolved, err := p.resolveRef(ctx, refVal)
		if err == nil && resolved != "" {
			return `ref="` + resolved + `"`
		}
		return m
	})

	res = refSingleQuoteRegex.ReplaceAllStringFunc(res, func(m string) string {
		sub := refSingleQuoteRegex.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		refVal := sub[1]
		resolved, err := p.resolveRef(ctx, refVal)
		if err == nil && resolved != "" {
			return `ref='` + resolved + `'`
		}
		return m
	})

	return res
}

// resolveRef resolves a single ref reference
func (p *EnhancedViewParser) resolveRef(ctx context.Context, refStr string) (string, error) {
	parts := strings.SplitN(refStr, ".", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return "", fmt.Errorf("invalid ref format: %s", refStr)
	}

	module := parts[0]
	externalID := parts[1]

	if p.dbPool == nil {
		return "", fmt.Errorf("database pool not available")
	}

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

	return strconv.Itoa(resID), nil
}

var (
	evalDoubleQuoteRegex = regexp.MustCompile(`\beval="([^"]*)"`)
	evalSingleQuoteRegex = regexp.MustCompile(`\beval='([^']*)'`)
)

// processEval processes eval attributes in XML content
// Format: eval="[('field', '=', value)]" -> evaluates Python-like expressions
func (p *EnhancedViewParser) processEval(ctx context.Context, xmlContent string) (string, error) {
	if !strings.Contains(xmlContent, "eval=") {
		return xmlContent, nil
	}

	var evalErr error
	replaceFn := func(match string, expr string) string {
		if evalErr != nil {
			return match
		}
		evaluated, err := p.evaluateExpression(ctx, expr)
		if err != nil {
			evalErr = err
			return match
		}
		return evaluated
	}

	res := evalDoubleQuoteRegex.ReplaceAllStringFunc(xmlContent, func(m string) string {
		sub := evalDoubleQuoteRegex.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return replaceFn(m, sub[1])
	})
	if evalErr != nil {
		return "", evalErr
	}

	res = evalSingleQuoteRegex.ReplaceAllStringFunc(res, func(m string) string {
		sub := evalSingleQuoteRegex.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return replaceFn(m, sub[1])
	})
	if evalErr != nil {
		return "", evalErr
	}

	return res, nil
}

var refCallRegex = regexp.MustCompile(`ref\s*\(\s*['"]([^'"]+)['"]\s*\)`)

// evaluateExpression evaluates a Python-like expression
// Supports common patterns:
// - Lists: [1, 2, 3]
// - Tuples: ('field', '=', 'value')
// - Domain expressions: [('field', '=', value)]
// - Simple values: "string", 123, True, False
func (p *EnhancedViewParser) evaluateExpression(ctx context.Context, expr string) (string, error) {
	expr = strings.TrimSpace(expr)

	// Resolve any ref('module.id') calls inside expression
	if p.dbPool != nil && strings.Contains(expr, "ref(") {
		expr = refCallRegex.ReplaceAllStringFunc(expr, func(m string) string {
			sub := refCallRegex.FindStringSubmatch(m)
			if len(sub) >= 2 {
				if resID, err := p.resolveRef(ctx, sub[1]); err == nil {
					return resID
				}
			}
			return m
		})
	}

	// Handle booleans
	if expr == "True" || expr == "true" {
		return "true", nil
	}
	if expr == "False" || expr == "false" {
		return "false", nil
	}

	// Handle None / nil / null
	if expr == "None" || expr == "null" || expr == "nil" {
		return "", nil
	}

	// Handle quoted strings: "test" or 'hello world'
	if (strings.HasPrefix(expr, "'") && strings.HasSuffix(expr, "'") && len(expr) >= 2) ||
		(strings.HasPrefix(expr, `"`) && strings.HasSuffix(expr, `"`) && len(expr) >= 2) {
		return expr[1 : len(expr)-1], nil
	}

	// Handle numbers (integers, negative numbers, floats)
	if _, err := strconv.ParseFloat(expr, 64); err == nil {
		return expr, nil
	}

	// Handle tuples: ('field', '=', 'value')
	if strings.HasPrefix(expr, "(") && strings.HasSuffix(expr, ")") {
		tupleStr := expr[1 : len(expr)-1]
		parts := splitTupleParts(tupleStr)
		var cleaned []string
		for _, part := range parts {
			part = strings.TrimSpace(part)
			if (strings.HasPrefix(part, `'`) && strings.HasSuffix(part, `'`) && len(part) >= 2) ||
				(strings.HasPrefix(part, `"`) && strings.HasSuffix(part, `"`) && len(part) >= 2) {
				part = part[1 : len(part)-1]
			}
			cleaned = append(cleaned, part)
		}
		return strings.Join(cleaned, " "), nil
	}

	// Handle domain expressions: [('field', '=', value)] or lists
	if strings.HasPrefix(expr, "[") && strings.HasSuffix(expr, "]") {
		domain, err := dom.ParseString(expr)
		if err == nil && len(domain) > 0 {
			return fmt.Sprintf("%v", domain), nil
		}
		return expr, nil
	}

	// Handle simple arithmetic e.g. "10 + 5"
	if res, ok := evaluateSimpleArithmetic(expr); ok {
		return res, nil
	}

	return expr, nil
}

func splitTupleParts(tupleStr string) []string {
	var parts []string
	var current strings.Builder
	inQuotes := false
	quoteChar := byte(0)

	for i := 0; i < len(tupleStr); i++ {
		char := tupleStr[i]
		if !inQuotes {
			if char == '\'' || char == '"' {
				inQuotes = true
				quoteChar = char
				current.WriteByte(char)
				continue
			}
			if char == ',' {
				part := strings.TrimSpace(current.String())
				if part != "" {
					parts = append(parts, part)
				}
				current.Reset()
				continue
			}
		} else {
			if char == quoteChar {
				inQuotes = false
				quoteChar = 0
			}
		}
		current.WriteByte(char)
	}
	part := strings.TrimSpace(current.String())
	if part != "" {
		parts = append(parts, part)
	}
	return parts
}

func evaluateSimpleArithmetic(expr string) (string, bool) {
	expr = strings.TrimSpace(expr)
	operators := []string{"+", "-", "*", "/"}
	for _, op := range operators {
		if idx := strings.Index(expr, op); idx > 0 && idx < len(expr)-1 {
			leftStr := strings.TrimSpace(expr[:idx])
			rightStr := strings.TrimSpace(expr[idx+len(op):])
			left, err1 := strconv.ParseFloat(leftStr, 64)
			right, err2 := strconv.ParseFloat(rightStr, 64)
			if err1 == nil && err2 == nil {
				var res float64
				switch op {
				case "+":
					res = left + right
				case "-":
					res = left - right
				case "*":
					res = left * right
				case "/":
					if right != 0 {
						res = left / right
					}
				}
				if res == float64(int64(res)) {
					return strconv.FormatInt(int64(res), 10), true
				}
				return strconv.FormatFloat(res, 'f', -1, 64), true
			}
		}
	}
	return "", false
}

// GetProcessedArch returns the processed arch content for a view
func (p *EnhancedViewParser) GetProcessedArch(view *EnhancedViewDef) string {
	return p.getArchContent(view)
}

// GetDomain returns the parsed domain for a view
func (p *EnhancedViewParser) GetDomain(view *EnhancedViewDef) (dom.Domain, error) {
	if view == nil || strings.TrimSpace(view.Domain) == "" {
		return dom.Domain{}, nil
	}
	return dom.ParseString(view.Domain)
}

// GetContext returns the context as a map
func (p *EnhancedViewParser) GetContext(view *EnhancedViewDef) map[string]interface{} {
	if view == nil || strings.TrimSpace(view.Context) == "" {
		return make(map[string]interface{})
	}
	ctxMap, err := parseContextDict(view.Context)
	if err != nil || ctxMap == nil {
		return make(map[string]interface{})
	}
	return ctxMap
}

// parseContextDict parses a Python-like or JSON dictionary string into map[string]interface{}
func parseContextDict(s string) (map[string]interface{}, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "{}" {
		return make(map[string]interface{}), nil
	}

	// Try standard JSON first
	var result map[string]interface{}
	if err := json.Unmarshal([]byte(s), &result); err == nil {
		return result, nil
	}

	// Parse Python dict literal
	parser := &pythonLiteralParser{src: []rune(s)}
	val, err := parser.parseValue()
	if err != nil {
		return make(map[string]interface{}), err
	}
	if dict, ok := val.(map[string]interface{}); ok {
		return dict, nil
	}
	return make(map[string]interface{}), nil
}

type pythonLiteralParser struct {
	src []rune
	pos int
}

func (p *pythonLiteralParser) skipWhitespace() {
	for p.pos < len(p.src) && (p.src[p.pos] == ' ' || p.src[p.pos] == '\t' || p.src[p.pos] == '\n' || p.src[p.pos] == '\r') {
		p.pos++
	}
}

func (p *pythonLiteralParser) peek() rune {
	p.skipWhitespace()
	if p.pos >= len(p.src) {
		return 0
	}
	return p.src[p.pos]
}

func (p *pythonLiteralParser) parseValue() (interface{}, error) {
	p.skipWhitespace()
	if p.pos >= len(p.src) {
		return nil, io.EOF
	}

	ch := p.src[p.pos]
	switch ch {
	case '{':
		return p.parseDict()
	case '[':
		return p.parseList()
	case '(':
		return p.parseTuple()
	case '\'', '"':
		return p.parseString()
	default:
		return p.parsePrimitive()
	}
}

func (p *pythonLiteralParser) parseDict() (map[string]interface{}, error) {
	if p.peek() != '{' {
		return nil, fmt.Errorf("expected '{'")
	}
	p.pos++ // consume '{'

	res := make(map[string]interface{})
	p.skipWhitespace()
	if p.peek() == '}' {
		p.pos++
		return res, nil
	}

	for {
		p.skipWhitespace()
		if p.peek() == '}' {
			p.pos++
			break
		}

		// Parse key
		keyVal, err := p.parseValue()
		if err != nil {
			return res, err
		}
		keyStr := fmt.Sprintf("%v", keyVal)

		p.skipWhitespace()
		if p.peek() != ':' {
			return res, fmt.Errorf("expected ':' after key %s", keyStr)
		}
		p.pos++ // consume ':'

		// Parse value
		val, err := p.parseValue()
		if err != nil {
			return res, err
		}
		res[keyStr] = val

		p.skipWhitespace()
		if p.peek() == ',' {
			p.pos++
			p.skipWhitespace()
			if p.peek() == '}' {
				p.pos++
				break
			}
		} else if p.peek() == '}' {
			p.pos++
			break
		} else {
			break
		}
	}

	return res, nil
}

func (p *pythonLiteralParser) parseList() ([]interface{}, error) {
	if p.peek() != '[' {
		return nil, fmt.Errorf("expected '['")
	}
	p.pos++ // consume '['

	var res []interface{}
	p.skipWhitespace()
	if p.peek() == ']' {
		p.pos++
		return res, nil
	}

	for {
		p.skipWhitespace()
		if p.peek() == ']' {
			p.pos++
			break
		}

		val, err := p.parseValue()
		if err != nil {
			return res, err
		}
		res = append(res, val)

		p.skipWhitespace()
		if p.peek() == ',' {
			p.pos++
			p.skipWhitespace()
			if p.peek() == ']' {
				p.pos++
				break
			}
		} else if p.peek() == ']' {
			p.pos++
			break
		} else {
			break
		}
	}

	return res, nil
}

func (p *pythonLiteralParser) parseTuple() ([]interface{}, error) {
	if p.peek() != '(' {
		return nil, fmt.Errorf("expected '('")
	}
	p.pos++ // consume '('

	var res []interface{}
	p.skipWhitespace()
	if p.peek() == ')' {
		p.pos++
		return res, nil
	}

	for {
		p.skipWhitespace()
		if p.peek() == ')' {
			p.pos++
			break
		}

		val, err := p.parseValue()
		if err != nil {
			return res, err
		}
		res = append(res, val)

		p.skipWhitespace()
		if p.peek() == ',' {
			p.pos++
			p.skipWhitespace()
			if p.peek() == ')' {
				p.pos++
				break
			}
		} else if p.peek() == ')' {
			p.pos++
			break
		} else {
			break
		}
	}

	return res, nil
}

func (p *pythonLiteralParser) parseString() (string, error) {
	quote := p.src[p.pos]
	p.pos++ // consume quote

	var sb strings.Builder
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if ch == '\\' && p.pos+1 < len(p.src) {
			p.pos++
			next := p.src[p.pos]
			switch next {
			case 'n':
				sb.WriteRune('\n')
			case 't':
				sb.WriteRune('\t')
			case 'r':
				sb.WriteRune('\r')
			case '\\':
				sb.WriteRune('\\')
			case '\'':
				sb.WriteRune('\'')
			case '"':
				sb.WriteRune('"')
			default:
				sb.WriteRune('\\')
				sb.WriteRune(next)
			}
			p.pos++
			continue
		}
		if ch == quote {
			p.pos++ // consume closing quote
			return sb.String(), nil
		}
		sb.WriteRune(ch)
		p.pos++
	}

	return sb.String(), nil
}

func (p *pythonLiteralParser) parsePrimitive() (interface{}, error) {
	p.skipWhitespace()
	start := p.pos
	for p.pos < len(p.src) {
		ch := p.src[p.pos]
		if ch == ',' || ch == '}' || ch == ']' || ch == ')' || ch == ':' || ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			break
		}
		p.pos++
	}
	token := string(p.src[start:p.pos])

	if token == "True" || token == "true" {
		return true, nil
	}
	if token == "False" || token == "false" {
		return false, nil
	}
	if token == "None" || token == "null" || token == "nil" {
		return nil, nil
	}
	if i, err := strconv.ParseInt(token, 10, 64); err == nil {
		return i, nil
	}
	if f, err := strconv.ParseFloat(token, 64); err == nil {
		return f, nil
	}
	return token, nil
}
