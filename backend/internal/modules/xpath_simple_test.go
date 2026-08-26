package modules

import (
	"strings"
	"testing"
)

func TestSimpleXPathParser_ValidateXPath(t *testing.T) {
	parser := NewSimpleXPathParser()

	tests := []struct {
		name      string
		xpath     string
		wantValid bool
	}{
		// Valid field XPaths
		{
			name:      "valid field XPath with single quotes",
			xpath:     `//field[@name='test']`,
			wantValid: true,
		},
		{
			name:      "valid field XPath with double quotes",
			xpath:     `//field[@name="test"]`,
			wantValid: true,
		},
		{
			name:      "valid field XPath with underscores and numbers",
			xpath:     `//field[@name='partner_id_2']`,
			wantValid: true,
		},
		// Valid div XPaths
		{
			name:      "valid div XPath with single quotes",
			xpath:     `//div[@class='oe_title']`,
			wantValid: true,
		},
		{
			name:      "valid div XPath with double quotes",
			xpath:     `//div[@class="container"]`,
			wantValid: true,
		},
		// Valid button XPaths
		{
			name:      "valid button XPath by name",
			xpath:     `//button[@name='action_confirm']`,
			wantValid: true,
		},
		{
			name:      "valid button XPath with double quotes",
			xpath:     `//button[@name="action_cancel"]`,
			wantValid: true,
		},
		// Valid group XPaths
		{
			name:      "valid group XPath by name",
			xpath:     `//group[@name='main_info']`,
			wantValid: true,
		},
		{
			name:      "valid group XPath with double quotes",
			xpath:     `//group[@name="group_col2"]`,
			wantValid: true,
		},
		// Valid notebook and page XPaths
		{
			name:      "valid notebook XPath",
			xpath:     `//notebook[@name='tabs']`,
			wantValid: true,
		},
		{
			name:      "valid page XPath",
			xpath:     `//page[@name='general_info']`,
			wantValid: true,
		},
		{
			name:      "valid header XPath",
			xpath:     `//header[@name='top_header']`,
			wantValid: true,
		},
		{
			name:      "valid filter XPath",
			xpath:     `//filter[@name='active_filter']`,
			wantValid: true,
		},
		{
			name:      "valid separator XPath",
			xpath:     `//separator[@name='notes_sep']`,
			wantValid: true,
		},
		{
			name:      "valid label XPath",
			xpath:     `//label[@for='partner_id']`,
			wantValid: true,
		},
		{
			name:      "valid XPath with leading/trailing whitespace",
			xpath:     `  //field[@name='test']  `,
			wantValid: true,
		},
		// Invalid XPaths
		{
			name:      "invalid XPath - single slash",
			xpath:     `/field[@name='test']`,
			wantValid: false,
		},
		{
			name:      "invalid XPath - triple slash",
			xpath:     `///field[@name='test']`,
			wantValid: false,
		},
		{
			name:      "invalid XPath - missing @",
			xpath:     `//field[name='test']`,
			wantValid: false,
		},
		{
			name:      "invalid XPath - missing value quotes",
			xpath:     `//field[@name=test]`,
			wantValid: false,
		},
		{
			name:      "invalid XPath - missing closing bracket",
			xpath:     `//field[@name='test'`,
			wantValid: false,
		},
		{
			name:      "invalid XPath - missing attribute name",
			xpath:     `//field[@='test']`,
			wantValid: false,
		},
		{
			name:      "invalid XPath - empty string",
			xpath:     "",
			wantValid: false,
		},
		{
			name:      "invalid XPath - whitespace only",
			xpath:     "   ",
			wantValid: false,
		},
		{
			name:      "invalid XPath - arbitrary text",
			xpath:     "not an xpath",
			wantValid: false,
		},
		{
			name:      "invalid XPath - nested sub-path",
			xpath:     `//field[@name='test']/span`,
			wantValid: false,
		},
		{
			name:      "invalid XPath - tag with hyphens",
			xpath:     `//custom-tag[@name='test']`,
			wantValid: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parser.ValidateXPath(tt.xpath)
			if got != tt.wantValid {
				t.Errorf("ValidateXPath(%q) = %v, want %v", tt.xpath, got, tt.wantValid)
			}
		})
	}
}

func TestSimpleXPathParser_FindNode(t *testing.T) {
	parser := NewSimpleXPathParser()

	xmlContent := `<form>
		<header>
			<button name="action_confirm" string="Confirm" class="btn-primary"/>
			<button name="action_cancel" string="Cancel"/>
		</header>
		<sheet>
			<div class="oe_title">
				<h1><field name="display_name"/></h1>
			</div>
			<group name="main_group">
				<group name="left_group">
					<field name="name"/>
					<field name='email'/>
					<field class="oe_inline" name="phone" required="1"/>
				</group>
				<group name="right_group">
					<field name="active"/>
				</group>
			</group>
			<notebook name="main_notebook">
				<page name="general_page" string="General">
					<field name="notes"/>
				</page>
				<page name="accounting_page" string="Accounting">
					<field name="account_id"/>
				</page>
			</notebook>
		</sheet>
	</form>`

	tests := []struct {
		name         string
		xpath        string
		wantFound    bool
		wantContains string
	}{
		{
			name:         "field by name with single quotes",
			xpath:        `//field[@name='name']`,
			wantFound:    true,
			wantContains: `name="name"`,
		},
		{
			name:         "field with single quotes in XML",
			xpath:        `//field[@name='email']`,
			wantFound:    true,
			wantContains: `name='email'`,
		},
		{
			name:         "field by name with double quotes in XPath",
			xpath:        `//field[@name="email"]`,
			wantFound:    true,
			wantContains: `name='email'`,
		},
		{
			name:         "field with attributes before name",
			xpath:        `//field[@name='phone']`,
			wantFound:    true,
			wantContains: `name="phone"`,
		},
		{
			name:         "div by class",
			xpath:        `//div[@class='oe_title']`,
			wantFound:    true,
			wantContains: `<div class="oe_title">`,
		},
		{
			name:         "button by name",
			xpath:        `//button[@name='action_confirm']`,
			wantFound:    true,
			wantContains: `name="action_confirm"`,
		},
		{
			name:         "group by name",
			xpath:        `//group[@name='left_group']`,
			wantFound:    true,
			wantContains: `<group name="left_group">`,
		},
		{
			name:         "notebook by name",
			xpath:        `//notebook[@name='main_notebook']`,
			wantFound:    true,
			wantContains: `<notebook name="main_notebook">`,
		},
		{
			name:         "page by name",
			xpath:        `//page[@name='accounting_page']`,
			wantFound:    true,
			wantContains: `<page name="accounting_page" string="Accounting">`,
		},
		{
			name:      "non-existent field",
			xpath:     `//field[@name='nonexistent']`,
			wantFound: false,
		},
		{
			name:      "non-existent group",
			xpath:     `//group[@name='missing_group']`,
			wantFound: false,
		},
		{
			name:      "unsupported xpath pattern",
			xpath:     `/form/field[@name='name']`,
			wantFound: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node, startIdx, endIdx, err := parser.FindNode(xmlContent, tt.xpath)
			if tt.wantFound {
				if err != nil {
					t.Fatalf("FindNode() expected to find node, got error: %v", err)
				}
				if startIdx < 0 || endIdx <= startIdx || endIdx > len(xmlContent) {
					t.Errorf("FindNode() invalid indices: start=%d, end=%d, len=%d", startIdx, endIdx, len(xmlContent))
				}
				if !strings.Contains(node, tt.wantContains) {
					t.Errorf("FindNode() node %q does not contain %q", node, tt.wantContains)
				}
				// Verify indices slice the exact node
				if xmlContent[startIdx:endIdx] != node {
					t.Errorf("FindNode() sliced content mismatch: got %q, expected node %q", xmlContent[startIdx:endIdx], node)
				}
			} else {
				if err == nil {
					t.Errorf("FindNode() expected error, got nil (node=%q)", node)
				}
			}
		})
	}
}

func TestSimpleXPathParser_FindElementByAttribute(t *testing.T) {
	parser := NewSimpleXPathParser()

	xmlContent := `<form>
		<field name="first"/>
		<field name='second'/>
		<field name="third">inner content</field>
	</form>`

	// Test finding double-quoted attribute
	match, start, end, err := parser.findElementByAttribute(xmlContent, "field", "name", "first")
	if err != nil {
		t.Fatalf("findElementByAttribute(first) error = %v", err)
	}
	if !strings.Contains(match, `name="first"`) {
		t.Errorf("expected match to contain 'name=\"first\"', got %q", match)
	}
	if start < 0 || end <= start {
		t.Errorf("invalid positions: start=%d, end=%d", start, end)
	}

	// Test finding single-quoted attribute
	match, start, end, err = parser.findElementByAttribute(xmlContent, "field", "name", "second")
	if err != nil {
		t.Fatalf("findElementByAttribute(second) error = %v", err)
	}
	if !strings.Contains(match, `name='second'`) {
		t.Errorf("expected match to contain \"name='second'\", got %q", match)
	}

	// Test finding element with body and closing tag
	match, start, end, err = parser.findElementByAttribute(xmlContent, "field", "name", "third")
	if err != nil {
		t.Fatalf("findElementByAttribute(third) error = %v", err)
	}
	if !strings.Contains(match, "inner content") || !strings.Contains(match, "</field>") {
		t.Errorf("expected full element with inner content, got %q", match)
	}

	// Test non-existent attribute value
	match, _, _, err = parser.findElementByAttribute(xmlContent, "field", "name", "nonexistent")
	if err == nil {
		t.Error("findElementByAttribute() expected error for non-existent attribute value")
	}
	if match != "" {
		t.Errorf("expected empty match for non-existent, got %q", match)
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
			name:        "self-closing element without space",
			xmlContent:  `<form><field name="test"/></form>`,
			startIdx:    6,
			elementName: "field",
			wantEnd:     26,
		},
		{
			name:        "self-closing element with space",
			xmlContent:  `<form><field name="test" /></form>`,
			startIdx:    6,
			elementName: "field",
			wantEnd:     27,
		},
		{
			name:        "element with closing tag",
			xmlContent:  `<form><div>content</div></form>`,
			startIdx:    6,
			elementName: "div",
			wantEnd:     24,
		},
		{
			name:        "nested element of different type",
			xmlContent:  `<form><group name="g1"><field name="f1"/></group></form>`,
			startIdx:    6,
			elementName: "group",
			wantEnd:     49,
		},
		{
			name:        "no closing tag found but opening tag closes",
			xmlContent:  `<form><div>content</form>`,
			startIdx:    6,
			elementName: "div",
			wantEnd:     11, // openTagEnd = 6 + index(">") + 1 = 11
		},
		{
			name:        "no closing bracket at all",
			xmlContent:  `<form><div unclosed`,
			startIdx:    6,
			elementName: "div",
			wantEnd:     19, // len(xmlContent)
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

func TestSimpleXPathParser_ExtractElementName(t *testing.T) {
	parser := NewSimpleXPathParser()

	tests := []struct {
		name     string
		element  string
		wantName string
	}{
		{"simple self-closing element", "<field/>", "field"},
		{"element with attr", `<field name="test"/>`, "field"},
		{"element with space before slash", "<field />", "field"},
		{"element opening tag with space", `<div class="test">`, "div"},
		{"button tag", `<button name="act" type="object"/>`, "button"},
		{"group tag", "<group>", "group"},
		{"empty string", "", ""},
		{"no open bracket", "field/>", ""},
		{"single open bracket", "<", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parser.extractElementName(tt.element)
			if got != tt.wantName {
				t.Errorf("extractElementName(%q) = %q, want %q", tt.element, got, tt.wantName)
			}
		})
	}
}

func TestSimpleXPathParser_ExtractAttributes(t *testing.T) {
	parser := NewSimpleXPathParser()

	tests := []struct {
		name     string
		xmlTag   string
		wantAttr string
	}{
		{"simple self-closing without attrs", "<field/>", ""},
		{"with name attr", `<field name="test"/>`, ` name="test"`},
		{"with multiple attrs", `<field name="test" class="col-6" required="1"/>`, ` name="test" class="col-6" required="1"`},
		{"with space before close", "<field />", ""},
		{"with attr and space before close", `<field name="x"   />`, ` name="x"`},
		{"non-self-closing tag with attrs", `<div class="oe_title">`, ` class="oe_title"`},
		{"tag without attrs", "<form>", ""},
		{"empty string", "", ""},
		{"no close bracket", "<field name=", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := parser.extractAttributes(tt.xmlTag)
			if got != tt.wantAttr {
				t.Errorf("extractAttributes(%q) = %q, want %q", tt.xmlTag, got, tt.wantAttr)
			}
		})
	}
}

func TestSimpleXPathParser_ApplyModification_Positions(t *testing.T) {
	parser := NewSimpleXPathParser()

	baseXML := `<form>
	<header>
		<button name="action_draft" string="Reset to Draft"/>
	</header>
	<sheet>
		<group name="main_info">
			<field name="name"/>
			<field name="email"/>
		</group>
		<group name="empty_group"/>
		<notebook name="tabs">
			<page name="notes_page" string="Notes">
				<field name="notes"/>
			</page>
		</notebook>
	</sheet>
</form>`

	t.Run("replace - replace self-closing field", func(t *testing.T) {
		res, err := parser.ApplyModification(baseXML, `//field[@name='email']`, "replace", `<field name="email" required="1" widget="email"/>`)
		if err != nil {
			t.Fatalf("ApplyModification error: %v", err)
		}
		if !strings.Contains(res, `widget="email"`) {
			t.Errorf("expected replaced field to have widget=\"email\", got:\n%s", res)
		}
		if strings.Contains(res, `<field name="email"/>`) {
			t.Errorf("old email field should not be present")
		}
	})

	t.Run("replace - replace button in header", func(t *testing.T) {
		res, err := parser.ApplyModification(baseXML, `//button[@name='action_draft']`, "replace", `<button name="action_confirm" string="Confirm" class="btn-primary"/>`)
		if err != nil {
			t.Fatalf("ApplyModification error: %v", err)
		}
		if !strings.Contains(res, `name="action_confirm"`) {
			t.Errorf("expected new button to be present")
		}
		if strings.Contains(res, `name="action_draft"`) {
			t.Errorf("old button should not be present")
		}
	})

	t.Run("replace - replace group with children", func(t *testing.T) {
		res, err := parser.ApplyModification(baseXML, `//group[@name='main_info']`, "replace", `<group name="new_info"><field name="code"/></group>`)
		if err != nil {
			t.Fatalf("ApplyModification error: %v", err)
		}
		if !strings.Contains(res, `<group name="new_info"><field name="code"/></group>`) {
			t.Errorf("expected new group to replace old group")
		}
		if strings.Contains(res, `name="main_info"`) {
			t.Errorf("old group should have been replaced")
		}
	})

	t.Run("inside - insert inside self-closing tag with attributes", func(t *testing.T) {
		res, err := parser.ApplyModification(baseXML, `//group[@name='empty_group']`, "inside", `<field name="vat"/>`)
		if err != nil {
			t.Fatalf("ApplyModification error: %v", err)
		}
		expectedSnippet := `<group name="empty_group"><field name="vat"/></group>`
		if !strings.Contains(res, expectedSnippet) {
			t.Errorf("expected %q, got:\n%s", expectedSnippet, res)
		}
	})

	t.Run("inside - insert inside container with existing children", func(t *testing.T) {
		res, err := parser.ApplyModification(baseXML, `//group[@name='main_info']`, "inside", `<field name="phone"/>`)
		if err != nil {
			t.Fatalf("ApplyModification error: %v", err)
		}
		if !strings.Contains(res, `<field name="phone"/>`) {
			t.Errorf("expected phone field inside group")
		}
		if !strings.Contains(res, `<field name="name"/>`) || !strings.Contains(res, `<field name="email"/>`) {
			t.Errorf("existing fields name and email should still be present")
		}
	})

	t.Run("inside - insert inside notebook to add page", func(t *testing.T) {
		res, err := parser.ApplyModification(baseXML, `//notebook[@name='tabs']`, "inside", `<page name="history" string="History"><field name="history"/></page>`)
		if err != nil {
			t.Fatalf("ApplyModification error: %v", err)
		}
		if !strings.Contains(res, `<page name="history" string="History">`) {
			t.Errorf("expected new page inside notebook")
		}
		if !strings.Contains(res, `<page name="notes_page" string="Notes">`) {
			t.Errorf("existing page should still be present")
		}
	})

	t.Run("inside - insert inside page to add field", func(t *testing.T) {
		res, err := parser.ApplyModification(baseXML, `//page[@name='notes_page']`, "inside", `<field name="internal_notes"/>`)
		if err != nil {
			t.Fatalf("ApplyModification error: %v", err)
		}
		if !strings.Contains(res, `<field name="internal_notes"/>`) {
			t.Errorf("expected internal_notes inside page")
		}
		if !strings.Contains(res, `<field name="notes"/>`) {
			t.Errorf("existing notes field should still be present")
		}
	})

	t.Run("after - insert field after target field", func(t *testing.T) {
		res, err := parser.ApplyModification(baseXML, `//field[@name='name']`, "after", `<field name="middle_name"/>`)
		if err != nil {
			t.Fatalf("ApplyModification error: %v", err)
		}
		nameIdx := strings.Index(res, `name="name"`)
		middleIdx := strings.Index(res, `name="middle_name"`)
		emailIdx := strings.Index(res, `name="email"`)

		if nameIdx == -1 || middleIdx == -1 || emailIdx == -1 {
			t.Fatalf("all fields must exist: name=%d, middle=%d, email=%d", nameIdx, middleIdx, emailIdx)
		}
		if !(nameIdx < middleIdx && middleIdx < emailIdx) {
			t.Errorf("incorrect order: expected name < middle < email, got name=%d, middle=%d, email=%d", nameIdx, middleIdx, emailIdx)
		}
	})

	t.Run("after - insert group after target group", func(t *testing.T) {
		res, err := parser.ApplyModification(baseXML, `//group[@name='main_info']`, "after", `<group name="extra_info"><field name="extra"/></group>`)
		if err != nil {
			t.Fatalf("ApplyModification error: %v", err)
		}
		mainIdx := strings.Index(res, `name="main_info"`)
		extraIdx := strings.Index(res, `name="extra_info"`)
		emptyIdx := strings.Index(res, `name="empty_group"`)

		if !(mainIdx < extraIdx && extraIdx < emptyIdx) {
			t.Errorf("expected main_info < extra_info < empty_group, got %d, %d, %d", mainIdx, extraIdx, emptyIdx)
		}
	})

	t.Run("before - insert field before target field", func(t *testing.T) {
		res, err := parser.ApplyModification(baseXML, `//field[@name='email']`, "before", `<field name="phone"/>`)
		if err != nil {
			t.Fatalf("ApplyModification error: %v", err)
		}
		nameIdx := strings.Index(res, `name="name"`)
		phoneIdx := strings.Index(res, `name="phone"`)
		emailIdx := strings.Index(res, `name="email"`)

		if !(nameIdx < phoneIdx && phoneIdx < emailIdx) {
			t.Errorf("expected name < phone < email, got name=%d, phone=%d, email=%d", nameIdx, phoneIdx, emailIdx)
		}
	})

	t.Run("before - insert group before target group", func(t *testing.T) {
		res, err := parser.ApplyModification(baseXML, `//group[@name='empty_group']`, "before", `<group name="middle_group"/>`)
		if err != nil {
			t.Fatalf("ApplyModification error: %v", err)
		}
		mainIdx := strings.Index(res, `name="main_info"`)
		midIdx := strings.Index(res, `name="middle_group"`)
		emptyIdx := strings.Index(res, `name="empty_group"`)

		if !(mainIdx < midIdx && midIdx < emptyIdx) {
			t.Errorf("expected main_info < middle_group < empty_group, got %d, %d, %d", mainIdx, midIdx, emptyIdx)
		}
	})

	t.Run("error - unsupported position", func(t *testing.T) {
		_, err := parser.ApplyModification(baseXML, `//field[@name='name']`, "unsupported_pos", `<field name="x"/>`)
		if err == nil {
			t.Error("expected error for unsupported position")
		}
	})

	t.Run("error - target node not found", func(t *testing.T) {
		_, err := parser.ApplyModification(baseXML, `//field[@name='nonexistent']`, "replace", `<field name="x"/>`)
		if err == nil {
			t.Error("expected error when target node not found")
		}
	})

	t.Run("error - invalid xpath expression", func(t *testing.T) {
		_, err := parser.ApplyModification(baseXML, `invalid xpath`, "after", `<field name="x"/>`)
		if err == nil {
			t.Error("expected error for invalid xpath")
		}
	})
}

func TestSimpleXPathParser_ParseXMLForXPath(t *testing.T) {
	parser := NewSimpleXPathParser()

	xmlContent := `<form><field name="test"/></form>`

	result, err := parser.ParseXMLForXPath(xmlContent, "//field[@name='test']")
	if err != nil {
		t.Errorf("ParseXMLForXPath() error = %v", err)
	}
	if result != nil {
		t.Logf("ParseXMLForXPath() returned: %v", result)
	}
}

func TestSimpleXPathParser_NestedElements(t *testing.T) {
	parser := NewSimpleXPathParser()

	xmlContent := `<form>
		<group name="outer_group">
			<group name="inner_group_1">
				<field name="f1"/>
			</group>
			<group name="inner_group_2">
				<field name="f2"/>
			</group>
		</group>
	</form>`

	t.Run("find outer group correctly spanning full inner groups", func(t *testing.T) {
		node, start, end, err := parser.FindNode(xmlContent, `//group[@name='outer_group']`)
		if err != nil {
			t.Fatalf("FindNode error: %v", err)
		}
		if !strings.Contains(node, "inner_group_1") || !strings.Contains(node, "inner_group_2") {
			t.Errorf("outer group should contain both inner groups, got: %s", node)
		}
		if !strings.HasSuffix(strings.TrimSpace(node), "</group>") {
			t.Errorf("outer group should end with </group>, got: %s", node)
		}
		if xmlContent[start:end] != node {
			t.Errorf("indices mismatch")
		}
	})

	t.Run("after outer group", func(t *testing.T) {
		res, err := parser.ApplyModification(xmlContent, `//group[@name='outer_group']`, "after", `<group name="second_outer"><field name="f3"/></group>`)
		if err != nil {
			t.Fatalf("ApplyModification error: %v", err)
		}
		outerIdx := strings.Index(res, `name="outer_group"`)
		secondIdx := strings.Index(res, `name="second_outer"`)
		formCloseIdx := strings.Index(res, `</form>`)

		if outerIdx == -1 || secondIdx == -1 || formCloseIdx == -1 {
			t.Fatalf("missing elements in result: %s", res)
		}
		if !(outerIdx < secondIdx && secondIdx < formCloseIdx) {
			t.Errorf("expected outer < second < formClose, got outer=%d, second=%d, formClose=%d", outerIdx, secondIdx, formCloseIdx)
		}
	})
}

