package modules

import (
	"encoding/xml"
	"fmt"
	"regexp"
	"strings"
)

// xpathPattern matches the XPath subset this parser supports:
// //element[@attribute='value'], with either quote style. Compiled once at
// package level; the previous per-call regexp.MustCompile ran on every
// ValidateXPath and FindNode call.
var xpathPattern = regexp.MustCompile(`^//(\w+)\[@(\w+)=['"]([^'"]+)['"]\]$`)

// SimpleXPathParser provides XPath-like expression evaluation for common Odoo patterns
// This is a simplified implementation that handles the most common XPath patterns
// used in Odoo view inheritance without requiring external dependencies
type SimpleXPathParser struct{}

// NewSimpleXPathParser creates a new simple XPath parser
func NewSimpleXPathParser() *SimpleXPathParser {
	return &SimpleXPathParser{}
}

// FindNode finds XML nodes matching an XPath-like expression
// Supports common patterns:
// - //field[@name='field_name']
// - //field[@name="field_name"]
// - //div[@class='class_name']
// - //button[@name='button_name']
// - //group[@name='group_name']
// - //notebook[@name='notebook_name']
// - //page[@name='page_name']
func (xp *SimpleXPathParser) FindNode(xmlContent string, xpathExpr string) (string, int, int, error) {
	// Normalize XPath expression
	xpathExpr = strings.TrimSpace(xpathExpr)

	// Handle common XPath patterns
	// Pattern: //element[@attribute='value']
	matches := xpathPattern.FindStringSubmatch(xpathExpr)

	if len(matches) != 4 {
		return "", -1, -1, fmt.Errorf("unsupported XPath pattern: %s", xpathExpr)
	}

	elementName := matches[1]
	attributeName := matches[2]
	attributeValue := matches[3]

	// Find the element in XML
	return xp.findElementByAttribute(xmlContent, elementName, attributeName, attributeValue)
}

// findElementByAttribute finds an XML element by attribute value
func (xp *SimpleXPathParser) findElementByAttribute(xmlContent, elementName, attrName, attrValue string) (string, int, int, error) {
	escapedVal := regexp.QuoteMeta(attrValue)
	rePattern := fmt.Sprintf(`<%s(?:\s+[^>]*?)?\s+%s=['"]%s['"][^>]*>`, elementName, attrName, escapedVal)
	re, err := regexp.Compile(rePattern)
	if err != nil {
		return "", -1, -1, fmt.Errorf("invalid regex for element <%s %s='%s'>: %w", elementName, attrName, attrValue, err)
	}

	loc := re.FindStringIndex(xmlContent)
	if loc == nil {
		return "", -1, -1, fmt.Errorf("element <%s %s='%s'> not found", elementName, attrName, attrValue)
	}

	startIdx := loc[0]

	// Find the end of the element
	endIdx := xp.findElementEnd(xmlContent, startIdx, elementName)

	// Extract the element
	element := xmlContent[startIdx:endIdx]

	return element, startIdx, endIdx, nil
}

// findElementEnd finds the end index of an XML element
func (xp *SimpleXPathParser) findElementEnd(xmlContent string, startIdx int, elementName string) int {
	// Find the end of the opening tag
	firstGt := strings.Index(xmlContent[startIdx:], ">")
	if firstGt == -1 {
		return len(xmlContent)
	}

	// Check if the opening tag itself is self-closing (e.g. <field ... />)
	openingTag := xmlContent[startIdx : startIdx+firstGt+1]
	trimmedOpeningTag := strings.TrimSpace(openingTag[:len(openingTag)-1])
	if strings.HasSuffix(trimmedOpeningTag, "/") {
		return startIdx + firstGt + 1
	}

	// Not self-closing; find the matching closing tag </elementName> taking into account nested elements
	openTagEnd := startIdx + firstGt + 1
	depth := 1
	pos := openTagEnd

	for pos < len(xmlContent) {
		idx := strings.Index(xmlContent[pos:], "<")
		if idx == -1 {
			break
		}
		tagStart := pos + idx

		// Check if it's a closing tag: </elementName>
		if strings.HasPrefix(xmlContent[tagStart:], "</"+elementName) {
			rem := xmlContent[tagStart+2+len(elementName):]
			remTrimmed := strings.TrimLeft(rem, " \t\r\n")
			if strings.HasPrefix(remTrimmed, ">") {
				gtIdx := strings.Index(xmlContent[tagStart:], ">")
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

		// Check if it's an opening tag of the same element name: <elementName
		if strings.HasPrefix(xmlContent[tagStart:], "<"+elementName) {
			afterNameIdx := tagStart + 1 + len(elementName)
			if afterNameIdx < len(xmlContent) {
				ch := xmlContent[afterNameIdx]
				if ch == ' ' || ch == '\t' || ch == '\r' || ch == '\n' || ch == '/' || ch == '>' {
					gtIdx := strings.Index(xmlContent[tagStart:], ">")
					if gtIdx != -1 {
						tagEnd := tagStart + gtIdx + 1
						tagStr := xmlContent[tagStart:tagEnd]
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

	// Malformed or no closing tag found, return after opening tag
	return openTagEnd
}

// ApplyModification applies an XPath-based modification to XML content
func (xp *SimpleXPathParser) ApplyModification(xmlContent string, xpathExpr string, position string, newContent string) (string, error) {
	// Find the target node
	element, startIdx, endIdx, err := xp.FindNode(xmlContent, xpathExpr)
	if err != nil {
		return "", fmt.Errorf("failed to find node: %w", err)
	}

	// Apply modification based on position
	switch position {
	case "replace":
		// Replace the entire element
		return xmlContent[:startIdx] + newContent + xmlContent[endIdx:], nil

	case "inside":
		// Insert content inside the element (before closing tag)
		// Check if it's self-closing
		firstGt := strings.Index(element, ">")
		if firstGt != -1 {
			opening := element[:firstGt+1]
			trimmed := strings.TrimSpace(opening[:len(opening)-1])
			if strings.HasSuffix(trimmed, "/") {
				// Self-closing tag, convert to opening + content + closing
				elementName := xp.extractElementName(element)
				attributes := xp.extractAttributes(element)
				newElement := fmt.Sprintf("<%s%s>%s</%s>", elementName, attributes, strings.TrimSpace(newContent), elementName)
				return xmlContent[:startIdx] + newElement + xmlContent[endIdx:], nil
			}
		}

		// Has closing tag, insert before closing tag
		closingTagIdx := strings.LastIndex(element, "</")
		if closingTagIdx == -1 {
			return "", fmt.Errorf("invalid element structure")
		}
		beforeClosing := element[:closingTagIdx]
		afterClosing := element[closingTagIdx:]
		newElement := beforeClosing + strings.TrimSpace(newContent) + afterClosing
		return xmlContent[:startIdx] + newElement + xmlContent[endIdx:], nil

	case "after":
		// Insert content after the element
		return xmlContent[:endIdx] + strings.TrimSpace(newContent) + xmlContent[endIdx:], nil

	case "before":
		// Insert content before the element
		return xmlContent[:startIdx] + strings.TrimSpace(newContent) + xmlContent[startIdx:], nil

	case "attributes":
		// Apply <attribute name="...">value</attribute> instructions to the
		// matched element's opening tag, as the reference's position="attributes"
		// does: a non-empty value sets (or overwrites) the attribute and an empty
		// value removes it.
		newElement, err := xp.applyAttributesToElement(element, newContent)
		if err != nil {
			return "", err
		}
		return xmlContent[:startIdx] + newElement + xmlContent[endIdx:], nil

	default:
		return "", fmt.Errorf("unsupported position: %s", position)
	}
}

// attributeModification is one <attribute name="...">value</attribute>
// instruction inside a position="attributes" modification.
type attributeModification struct {
	Name  string
	Value string
}

// parseAttributeModifications extracts the attribute instructions from the
// position="attributes" content. An empty value means "remove the attribute".
func parseAttributeModifications(content string) []attributeModification {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil
	}
	decoder := xml.NewDecoder(strings.NewReader("<attributes>" + content + "</attributes>"))
	decoder.Strict = false
	var mods []attributeModification
	for {
		token, err := decoder.Token()
		if err != nil {
			break
		}
		se, ok := token.(xml.StartElement)
		if !ok || se.Name.Local != "attribute" {
			continue
		}
		var name string
		for _, attr := range se.Attr {
			if attr.Name.Local == "name" {
				name = attr.Value
			}
		}
		var body struct {
			Value string `xml:",chardata"`
		}
		if err := decoder.DecodeElement(&body, &se); err != nil || name == "" {
			continue
		}
		mods = append(mods, attributeModification{Name: name, Value: strings.TrimSpace(body.Value)})
	}
	return mods
}

// applyAttributesToElement rewrites the opening tag of a single XML element
// according to the position="attributes" instructions, leaving the element's
// children untouched.
func (xp *SimpleXPathParser) applyAttributesToElement(element, content string) (string, error) {
	mods := parseAttributeModifications(content)
	if len(mods) == 0 {
		return element, nil
	}
	openEnd := strings.Index(element, ">")
	if openEnd == -1 {
		return "", fmt.Errorf("invalid element structure")
	}
	opening := element[:openEnd+1]
	for _, mod := range mods {
		opening = setElementAttribute(opening, mod.Name, mod.Value)
	}
	return opening + element[openEnd+1:], nil
}

// openingAttr describes one attribute inside an opening tag, with the byte
// offsets needed to rewrite its value or remove it in place.
type openingAttr struct {
	nameStart, nameEnd   int
	valueStart, valueEnd int
	attrEnd              int
	quoted               bool
}

// scanOpeningAttributes lists the attributes of an opening tag without
// decoding their values, so untouched attributes keep their exact bytes.
func scanOpeningAttributes(opening string) []openingAttr {
	limit := len(opening) - 1 // index of the final '>'
	i := 1
	for i < limit && !isSpaceByte(opening[i]) && opening[i] != '/' {
		i++
	}
	var attrs []openingAttr
	for i < limit {
		for i < limit && isSpaceByte(opening[i]) {
			i++
		}
		if i >= limit || opening[i] == '/' {
			break
		}
		start := i
		for i < limit && opening[i] != '=' && !isSpaceByte(opening[i]) {
			i++
		}
		nameEnd := i
		if nameEnd == start {
			i++
			continue
		}
		afterName := i
		for i < limit && isSpaceByte(opening[i]) {
			i++
		}
		if i < limit && opening[i] == '=' {
			i++
			for i < limit && isSpaceByte(opening[i]) {
				i++
			}
			if i < limit && (opening[i] == '"' || opening[i] == '\'') {
				quote := opening[i]
				i++
				valueStart := i
				for i < limit && opening[i] != quote {
					i++
				}
				valueEnd := i
				if i < limit {
					i++
				}
				attrs = append(attrs, openingAttr{
					nameStart: start, nameEnd: nameEnd,
					valueStart: valueStart, valueEnd: valueEnd,
					attrEnd: i, quoted: true,
				})
				continue
			}
		}
		i = afterName
		attrs = append(attrs, openingAttr{nameStart: start, nameEnd: nameEnd, attrEnd: nameEnd})
	}
	return attrs
}

// setElementAttribute sets or removes one attribute on an opening tag,
// appending it when it does not exist yet.
func setElementAttribute(opening, name, value string) string {
	for _, attr := range scanOpeningAttributes(opening) {
		if opening[attr.nameStart:attr.nameEnd] != name {
			continue
		}
		if value == "" {
			start := attr.nameStart
			if start > 0 && isSpaceByte(opening[start-1]) {
				start--
			}
			return opening[:start] + opening[attr.attrEnd:]
		}
		if attr.quoted {
			return opening[:attr.valueStart] + escapeAttributeValue(value) + opening[attr.valueEnd:]
		}
		return opening[:attr.nameStart] + name + `="` + escapeAttributeValue(value) + `"` + opening[attr.attrEnd:]
	}
	if value == "" {
		return opening
	}
	insert := len(opening) - 1
	if strings.HasSuffix(opening[:insert], "/") {
		insert--
	}
	return opening[:insert] + ` ` + name + `="` + escapeAttributeValue(value) + `"` + opening[insert:]
}

func escapeAttributeValue(value string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
	)
	return replacer.Replace(value)
}

func isSpaceByte(b byte) bool {
	return b == ' ' || b == '\t' || b == '\r' || b == '\n'
}

// extractElementName extracts the element name from an XML tag
func (xp *SimpleXPathParser) extractElementName(xmlTag string) string {
	// Find the opening tag
	start := strings.Index(xmlTag, "<")
	if start == -1 {
		return ""
	}
	start++

	// Find the end of the tag name (space, >, or /)
	end := start
	for end < len(xmlTag) {
		if xmlTag[end] == ' ' || xmlTag[end] == '>' || xmlTag[end] == '/' {
			break
		}
		end++
	}

	return xmlTag[start:end]
}

// extractAttributes extracts attributes from an XML tag
func (xp *SimpleXPathParser) extractAttributes(xmlTag string) string {
	// Find the opening tag
	start := strings.Index(xmlTag, "<")
	if start == -1 {
		return ""
	}

	// Find the end of the tag name
	tagNameEnd := start + 1
	for tagNameEnd < len(xmlTag) {
		if xmlTag[tagNameEnd] == ' ' || xmlTag[tagNameEnd] == '>' || xmlTag[tagNameEnd] == '/' {
			break
		}
		tagNameEnd++
	}

	// Find the end of the opening tag
	tagEnd := strings.Index(xmlTag[tagNameEnd:], ">")
	if tagEnd == -1 {
		return ""
	}
	tagEnd += tagNameEnd

	// Extract attributes (everything between tag name and closing)
	attributes := strings.TrimSpace(xmlTag[tagNameEnd:tagEnd])

	// Remove trailing / if self-closing
	attributes = strings.TrimSuffix(attributes, "/")
	attributes = strings.TrimSpace(attributes)

	if attributes == "" {
		return ""
	}

	return " " + attributes
}

// ValidateXPath validates if an XPath expression is supported
func (xp *SimpleXPathParser) ValidateXPath(xpathExpr string) bool {
	// Pattern: //element[@attribute='value']
	return xpathPattern.MatchString(strings.TrimSpace(xpathExpr))
}

// ParseXMLForXPath parses XML content and extracts nodes matching XPath
// This is a placeholder for future enhancement with full XML tree parsing
func (xp *SimpleXPathParser) ParseXMLForXPath(xmlContent string, xpathExpr string) (interface{}, error) {
	// For now, return empty - this is a placeholder for future enhancement
	// The current implementation uses string-based matching
	return nil, nil
}
