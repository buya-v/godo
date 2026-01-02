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

