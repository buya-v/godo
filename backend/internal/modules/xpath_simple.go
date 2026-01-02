package modules

import (
	"fmt"
	"regexp"
	"strings"
)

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
	pattern := regexp.MustCompile(`^//(\w+)\[@(\w+)=['"]([^'"]+)['"]\]$`)
	matches := pattern.FindStringSubmatch(xpathExpr)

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
	// Try both single and double quotes
	patterns := []string{
		fmt.Sprintf(`<%s %s="%s"`, elementName, attrName, attrValue),
		fmt.Sprintf(`<%s %s='%s'`, elementName, attrName, attrValue),
		fmt.Sprintf(`<%s %s="%s">`, elementName, attrName, attrValue),
		fmt.Sprintf(`<%s %s='%s'>`, elementName, attrName, attrValue),
	}

	var startIdx = -1

	for _, pattern := range patterns {
		idx := strings.Index(xmlContent, pattern)
		if idx != -1 {
			startIdx = idx
			break
		}
	}

	if startIdx == -1 {
		return "", -1, -1, fmt.Errorf("element <%s %s='%s'> not found", elementName, attrName, attrValue)
	}

	// Find the end of the element
	endIdx := xp.findElementEnd(xmlContent, startIdx, elementName)

	// Extract the element
	element := xmlContent[startIdx:endIdx]

	return element, startIdx, endIdx, nil
}

// findElementEnd finds the end index of an XML element
func (xp *SimpleXPathParser) findElementEnd(xmlContent string, startIdx int, elementName string) int {
	// Check if it's self-closing
	selfCloseIdx := strings.Index(xmlContent[startIdx:], "/>")
	if selfCloseIdx != -1 {
		// Check if there's a space before />
		beforeSlash := xmlContent[startIdx : startIdx+selfCloseIdx]
		if strings.Contains(beforeSlash, "<"+elementName) {
			return startIdx + selfCloseIdx + 2
		}
	}

	// Find opening tag end
	openTagEnd := strings.Index(xmlContent[startIdx:], ">")
	if openTagEnd == -1 {
		return len(xmlContent)
	}
	openTagEnd += startIdx + 1

	// Find closing tag
	closingTag := "</" + elementName + ">"
	closingIdx := strings.Index(xmlContent[openTagEnd:], closingTag)
	if closingIdx == -1 {
		// Self-closing or malformed, return after opening tag
		return openTagEnd
	}

	return openTagEnd + closingIdx + len(closingTag)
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
		if strings.HasSuffix(element, "/>") || strings.HasSuffix(element, ">") && !strings.Contains(element, "</") {
			// Self-closing tag, convert to opening + content + closing
			elementName := xp.extractElementName(element)
			attributes := xp.extractAttributes(element)
			newElement := fmt.Sprintf("<%s%s>%s</%s>", elementName, attributes, strings.TrimSpace(newContent), elementName)
			return xmlContent[:startIdx] + newElement + xmlContent[endIdx:], nil
		} else {
			// Has closing tag, insert before it
			closingTagIdx := strings.LastIndex(element, "</")
			if closingTagIdx == -1 {
				return "", fmt.Errorf("invalid element structure")
			}
			beforeClosing := element[:closingTagIdx]
			afterClosing := element[closingTagIdx:]
			newElement := beforeClosing + strings.TrimSpace(newContent) + afterClosing
			return xmlContent[:startIdx] + newElement + xmlContent[endIdx:], nil
		}

	case "after":
		// Insert content after the element
		return xmlContent[:endIdx] + strings.TrimSpace(newContent) + xmlContent[endIdx:], nil

	case "before":
		// Insert content before the element
		return xmlContent[:startIdx] + strings.TrimSpace(newContent) + xmlContent[startIdx:], nil

	default:
		return "", fmt.Errorf("unsupported position: %s", position)
	}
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
	pattern := regexp.MustCompile(`^//(\w+)\[@(\w+)=['"]([^'"]+)['"]\]$`)
	return pattern.MatchString(strings.TrimSpace(xpathExpr))
}

// ParseXMLForXPath parses XML content and extracts nodes matching XPath
// This is a placeholder for future enhancement with full XML tree parsing
func (xp *SimpleXPathParser) ParseXMLForXPath(xmlContent string, xpathExpr string) (interface{}, error) {
	// For now, return empty - this is a placeholder for future enhancement
	// The current implementation uses string-based matching
	return nil, nil
}
