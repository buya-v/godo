package types

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/field"
)

func TestCharField(t *testing.T) {
	f := Char("name")

	if f.Name != "name" {
		t.Errorf("expected name 'name', got '%s'", f.Name)
	}
	if f.Type != field.TypeChar {
		t.Errorf("expected type TypeChar, got '%s'", f.Type)
	}
}

func TestTextField(t *testing.T) {
	f := Text("description")

	if f.Name != "description" {
		t.Errorf("expected name 'description', got '%s'", f.Name)
	}
	if f.Type != field.TypeText {
		t.Errorf("expected type TypeText, got '%s'", f.Type)
	}
}

func TestHTMLField(t *testing.T) {
	f := HTML("body")

	if f.Name != "body" {
		t.Errorf("expected name 'body', got '%s'", f.Name)
	}
	if f.Type != field.TypeHTML {
		t.Errorf("expected type TypeHTML, got '%s'", f.Type)
	}
}

func TestIntegerField(t *testing.T) {
	f := Integer("quantity")

	if f.Name != "quantity" {
		t.Errorf("expected name 'quantity', got '%s'", f.Name)
	}
	if f.Type != field.TypeInteger {
		t.Errorf("expected type TypeInteger, got '%s'", f.Type)
	}
}

func TestFloatField(t *testing.T) {
	f := Float("price")

	if f.Name != "price" {
		t.Errorf("expected name 'price', got '%s'", f.Name)
	}
	if f.Type != field.TypeFloat {
		t.Errorf("expected type TypeFloat, got '%s'", f.Type)
	}
}

func TestMonetaryField(t *testing.T) {
	f := Monetary("amount")

	if f.Name != "amount" {
		t.Errorf("expected name 'amount', got '%s'", f.Name)
	}
	if f.Type != field.TypeMonetary {
		t.Errorf("expected type TypeMonetary, got '%s'", f.Type)
	}
}

func TestBooleanField(t *testing.T) {
	f := Boolean("active")

	if f.Name != "active" {
		t.Errorf("expected name 'active', got '%s'", f.Name)
	}
	if f.Type != field.TypeBoolean {
		t.Errorf("expected type TypeBoolean, got '%s'", f.Type)
	}
}

func TestDateField(t *testing.T) {
	f := Date("date")

	if f.Name != "date" {
		t.Errorf("expected name 'date', got '%s'", f.Name)
	}
	if f.Type != field.TypeDate {
		t.Errorf("expected type TypeDate, got '%s'", f.Type)
	}
}

func TestDateTimeField(t *testing.T) {
	f := DateTime("created_at")

	if f.Name != "created_at" {
		t.Errorf("expected name 'created_at', got '%s'", f.Name)
	}
	if f.Type != field.TypeDateTime {
		t.Errorf("expected type TypeDateTime, got '%s'", f.Type)
	}
}

func TestBinaryField(t *testing.T) {
	f := Binary("attachment")

	if f.Name != "attachment" {
		t.Errorf("expected name 'attachment', got '%s'", f.Name)
	}
	if f.Type != field.TypeBinary {
		t.Errorf("expected type TypeBinary, got '%s'", f.Type)
	}
}

func TestSelectionField(t *testing.T) {
	options := []field.SelectionItem{
		{Value: "draft", Label: "Draft"},
		{Value: "confirmed", Label: "Confirmed"},
		{Value: "done", Label: "Done"},
	}
	f := Selection("state", options)

	if f.Name != "state" {
		t.Errorf("expected name 'state', got '%s'", f.Name)
	}
	if f.Type != field.TypeSelection {
		t.Errorf("expected type TypeSelection, got '%s'", f.Type)
	}
	if len(f.Selection) != 3 {
		t.Errorf("expected 3 selection options, got %d", len(f.Selection))
	}
}

func TestJSONField(t *testing.T) {
	f := JSON("metadata")

	if f.Name != "metadata" {
		t.Errorf("expected name 'metadata', got '%s'", f.Name)
	}
	if f.Type != field.TypeJSON {
		t.Errorf("expected type TypeJSON, got '%s'", f.Type)
	}
}

func TestMany2oneField(t *testing.T) {
	f := Many2one("partner_id", "res.partner")

	if f.Name != "partner_id" {
		t.Errorf("expected name 'partner_id', got '%s'", f.Name)
	}
	if f.Type != field.TypeMany2one {
		t.Errorf("expected type TypeMany2one, got '%s'", f.Type)
	}
	if f.Relation != "res.partner" {
		t.Errorf("expected relation 'res.partner', got '%s'", f.Relation)
	}
}

func TestOne2manyField(t *testing.T) {
	f := One2many("order_lines", "sale.order.line", "order_id")

	if f.Name != "order_lines" {
		t.Errorf("expected name 'order_lines', got '%s'", f.Name)
	}
	if f.Type != field.TypeOne2many {
		t.Errorf("expected type TypeOne2many, got '%s'", f.Type)
	}
	if f.Relation != "sale.order.line" {
		t.Errorf("expected relation 'sale.order.line', got '%s'", f.Relation)
	}
}

func TestMany2manyField(t *testing.T) {
	f := Many2many("tag_ids", "res.tag")

	if f.Name != "tag_ids" {
		t.Errorf("expected name 'tag_ids', got '%s'", f.Name)
	}
	if f.Type != field.TypeMany2many {
		t.Errorf("expected type TypeMany2many, got '%s'", f.Type)
	}
	if f.Relation != "res.tag" {
		t.Errorf("expected relation 'res.tag', got '%s'", f.Relation)
	}
}

func TestFieldsWithChainedMethods(t *testing.T) {
	// Test that type helpers return fields that support chaining
	f := Char("name").
		WithDescription("Partner Name").
		SetRequired().
		WithIndex("btree")

	if f.Name != "name" {
		t.Errorf("expected name 'name', got '%s'", f.Name)
	}
	if f.Description != "Partner Name" {
		t.Errorf("expected description 'Partner Name', got '%s'", f.Description)
	}
	if !f.Required {
		t.Error("expected Required to be true")
	}
	if f.Index != "btree" {
		t.Errorf("expected index 'btree', got '%s'", f.Index)
	}
}

func TestAllFieldTypesHaveCorrectDefaults(t *testing.T) {
	fields := []*field.Field{
		Char("test"),
		Text("test"),
		HTML("test"),
		Integer("test"),
		Float("test"),
		Monetary("test"),
		Boolean("test"),
		Date("test"),
		DateTime("test"),
		Binary("test"),
		JSON("test"),
		Many2one("test", "res.partner"),
		One2many("test", "res.partner", "partner_id"),
		Many2many("test", "res.partner"),
	}

	for _, f := range fields {
		// All fields should have Store=true by default
		if !f.Store {
			t.Errorf("field %s should have Store=true by default", f.Name)
		}
		// All fields should have Required=false by default
		if f.Required {
			t.Errorf("field %s should have Required=false by default", f.Name)
		}
		// All fields should have Readonly=false by default
		if f.Readonly {
			t.Errorf("field %s should have Readonly=false by default", f.Name)
		}
	}
}
