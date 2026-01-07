package modules

import (
	"testing"
)

func TestSimpleXPathParser_FindNode(t *testing.T) {
	parser := NewSimpleXPathParser()

	xmlContent := `<form>
		<field name="name"/>
		<field name="email"/>
		<div class="test">Content</div>
	</form>`

	tests := []struct {
		name      string
		xpath     string
		wantFound bool
	}{
		{
			name:      "field by name",
			xpath:     `//field[@name='name']`,
			wantFound: true,
		},
		{
			name:      "field by name with double quotes",
			xpath:     `//field[@name="email"]`,
			wantFound: true,
		},
		{
			name:      "div by class",
			xpath:     `//div[@class='test']`,
			wantFound: true,
		},
		{
			name:      "non-existent field",
			xpath:     `//field[@name='nonexistent']`,
			wantFound: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, _, err := parser.FindNode(xmlContent, tt.xpath)
			if tt.wantFound && err != nil {
				t.Errorf("FindNode() expected to find node, got error: %v", err)
			}
			if !tt.wantFound && err == nil {
				t.Errorf("FindNode() expected error for non-existent node")
			}
		})
	}
}

func TestSimpleXPathParser_ApplyModification(t *testing.T) {
	parser := NewSimpleXPathParser()

	xmlContent := `<form>
		<field name="name"/>
		<field name="email"/>
	</form>`

	tests := []struct {
		name     string
		xpath    string
		position string
		content  string
		wantErr  bool
	}{
		{
			name:     "replace field",
			xpath:    `//field[@name='name']`,
			position: "replace",
			content:  `<field name="name" required="1"/>`,
			wantErr:  false,
		},
		{
			name:     "inside field",
			xpath:    `//field[@name='name']`,
			position: "inside",
			content:  `<label for="name"/>`,
			wantErr:  false,
		},
		{
			name:     "after field",
			xpath:    `//field[@name='name']`,
			position: "after",
			content:  `<field name="phone"/>`,
			wantErr:  false,
		},
		{
			name:     "before field",
			xpath:    `//field[@name='email']`,
			position: "before",
			content:  `<field name="phone"/>`,
			wantErr:  false,
		},
		{
			name:     "invalid position",
			xpath:    `//field[@name='name']`,
			position: "invalid",
			content:  `<field name="test"/>`,
			wantErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := parser.ApplyModification(xmlContent, tt.xpath, tt.position, tt.content)
			if tt.wantErr {
				if err == nil {
					t.Errorf("ApplyModification() expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Errorf("ApplyModification() error = %v", err)
				return
			}
			if result == "" {
				t.Error("ApplyModification() returned empty result")
			}
		})
	}
}

func TestSimpleXPathParser_ValidateXPath(t *testing.T) {
	parser := NewSimpleXPathParser()

	tests := []struct {
		name    string
		xpath   string
		wantValid bool
	}{
		{
			name:     "valid field XPath",
			xpath:    `//field[@name='test']`,
			wantValid: true,
		},
		{
			name:     "valid field XPath with double quotes",
			xpath:    `//field[@name="test"]`,
			wantValid: true,
		},
		{
			name:     "valid div XPath",
			xpath:    `//div[@class='test']`,
			wantValid: true,
		},
		{
			name:     "invalid XPath (no @)",
			xpath:    `//field[name='test']`,
			wantValid: false,
		},
		{
			name:     "invalid XPath (wrong format)",
			xpath:    `/field[@name='test']`,
			wantValid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parser.ValidateXPath(tt.xpath)
			if got != tt.wantValid {
				t.Errorf("ValidateXPath() = %v, want %v", got, tt.wantValid)
			}
		})
	}
}

func TestSimpleXPathParser_ParseXMLForXPath(t *testing.T) {
	parser := NewSimpleXPathParser()

	xmlContent := `<form><field name="test"/></form>`

	// ParseXMLForXPath is a placeholder that returns nil, nil
	result, err := parser.ParseXMLForXPath(xmlContent, "//field[@name='test']")
	if err != nil {
		t.Errorf("ParseXMLForXPath() error = %v", err)
	}
	// Current implementation returns nil
	if result != nil {
		t.Logf("ParseXMLForXPath() returned non-nil result: %v", result)
	}
}

func TestSimpleXPathParser_FindNodeWithSelfClosing(t *testing.T) {
	parser := NewSimpleXPathParser()

	// Test with self-closing element
	xmlContent := `<form><field name="test"/></form>`

	match, start, end, err := parser.FindNode(xmlContent, "//field[@name='test']")
	if err != nil {
		t.Fatalf("FindNode() error = %v", err)
	}
	if match == "" {
		t.Error("FindNode() returned empty match")
	}
	if start < 0 || end < 0 || end <= start {
		t.Errorf("FindNode() invalid positions: start=%d, end=%d", start, end)
	}
}

func TestSimpleXPathParser_ExtractElementName(t *testing.T) {
	parser := NewSimpleXPathParser()

	tests := []struct {
		name     string
		element  string
		wantName string
	}{
		{"simple element", "<field/>", "field"},
		{"element with attr", `<field name="test"/>`, "field"},
		{"element with space", "<field />", "field"},
		{"empty element", "", ""},
		{"no open bracket", "field/>", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parser.extractElementName(tt.element)
			if got != tt.wantName {
				t.Errorf("extractElementName() = %v, want %v", got, tt.wantName)
			}
		})
	}
}

func TestSimpleXPathParser_FindElementByAttribute(t *testing.T) {
	parser := NewSimpleXPathParser()

	xmlContent := `<form>
		<field name="first"/>
		<field name="second"/>
		<field name="third"/>
	</form>`

	// Test finding specific field
	match, start, end, err := parser.findElementByAttribute(xmlContent, "field", "name", "second")
	if err != nil {
		t.Fatalf("findElementByAttribute() error = %v", err)
	}
	if match == "" {
		t.Error("findElementByAttribute() returned empty match")
	}
	if start < 0 || end < 0 {
		t.Errorf("findElementByAttribute() invalid positions: start=%d, end=%d", start, end)
	}

	// Test non-existent attribute value
	match, _, _, err = parser.findElementByAttribute(xmlContent, "field", "name", "nonexistent")
	if err == nil {
		t.Error("findElementByAttribute() should return error for non-existent")
	}
	if match != "" {
		t.Error("findElementByAttribute() should return empty match for non-existent")
	}
}

func TestSimpleXPathParser_ExtractAttributes(t *testing.T) {
	parser := NewSimpleXPathParser()

	tests := []struct {
		name     string
		xmlTag   string
		wantAttr string
	}{
		{"simple self-closing", "<field/>", ""},
		{"with name attr", `<field name="test"/>`, ` name="test"`},
		{"with multiple attrs", `<field name="test" class="col-6"/>`, ` name="test" class="col-6"`},
		{"with space before close", "<field />", ""},
		{"no close bracket", "<field name=", ""},
		{"empty string", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parser.extractAttributes(tt.xmlTag)
			if got != tt.wantAttr {
				t.Errorf("extractAttributes() = %q, want %q", got, tt.wantAttr)
			}
		})
	}
}

func TestSimpleXPathParser_FindElementEnd(t *testing.T) {
	parser := NewSimpleXPathParser()

	tests := []struct {
		name        string
		xmlContent  string
		startIdx    int
		elementName string
		wantEnd     int
	}{
		{
			name:        "self-closing element",
			xmlContent:  "<form><field name=\"test\"/></form>",
			startIdx:    6,
			elementName: "field",
			wantEnd:     26,
		},
		{
			name:        "element with closing tag",
			xmlContent:  "<form><div>content</div></form>",
			startIdx:    6,
			elementName: "div",
			wantEnd:     24,
		},
		{
			name:        "no closing tag found",
			xmlContent:  "<form><div>content</form>",
			startIdx:    6,
			elementName: "div",
			wantEnd:     11, // returns after opening tag (openTagEnd = 4 + 6 + 1 = 11)
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parser.findElementEnd(tt.xmlContent, tt.startIdx, tt.elementName)
			if got != tt.wantEnd {
				t.Errorf("findElementEnd() = %d, want %d", got, tt.wantEnd)
			}
		})
	}
}

func TestSimpleXPathParser_ApplyModificationEdgeCases(t *testing.T) {
	parser := NewSimpleXPathParser()

	// Test with element that has a closing tag
	xmlContent := `<form><div name="test">content</div></form>`

	// Test inside position with closing tag element
	result, err := parser.ApplyModification(xmlContent, `//div[@name='test']`, "inside", "<span>new</span>")
	if err != nil {
		t.Fatalf("ApplyModification() inside error = %v", err)
	}
	if result == "" {
		t.Error("ApplyModification() inside returned empty result")
	}

	// Test with non-existent XPath
	_, err = parser.ApplyModification(xmlContent, `//div[@name='nonexistent']`, "replace", "<new/>")
	if err == nil {
		t.Error("ApplyModification() expected error for non-existent element")
	}
}

