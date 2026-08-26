package models

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

func TestRegisterMethods_NilDB(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()

	// RegisterMethods should not panic with nil dbPool when models don't exist
	err := RegisterMethods(nil, reg)
	if err != nil {
		t.Errorf("RegisterMethods() error = %v, want nil", err)
	}
}

func TestRegisterMethods_MethodsRegistered(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()

	// Register sale.order model if not present
	if !reg.Exists("sale.order") {
		fields := map[string]*registry.Field{
			"id":    registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"name":  registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
			"state": registry.NewField("state", "selection", "State", false, false, false, "", "", "", "", nil),
		}
		reg.Register(registry.NewModel("sale.order", "sale_order", "Sales Order", "", fields))
	}

	err := RegisterMethods(nil, reg)
	if err != nil {
		t.Fatalf("RegisterMethods() error = %v", err)
	}

	mr := registry.GetMethodRegistry()

	// Check that methods were registered
	if !mr.Has("sale.order", "action_confirm") {
		t.Error("Expected action_confirm to be registered for sale.order")
	}
	if !mr.Has("sale.order", "action_cancel") {
		t.Error("Expected action_cancel to be registered for sale.order")
	}

	// Register ir.sequence model if not present
	if !reg.Exists("ir.sequence") {
		seqFields := map[string]*registry.Field{
			"id":   registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
			"name": registry.NewField("name", "char", "Name", true, false, false, "", "", "", "", nil),
			"code": registry.NewField("code", "char", "Code", true, false, false, "", "", "", "", nil),
		}
		reg.Register(registry.NewModel("ir.sequence", "ir_sequence", "Sequence", "", seqFields))
	}

	err = RegisterMethods(nil, reg)
	if err != nil {
		t.Fatalf("RegisterMethods() error = %v", err)
	}

	if !mr.Has("ir.sequence", "next_by_code") {
		t.Error("Expected next_by_code to be registered for ir.sequence")
	}
	if !mr.Has("ir.sequence", "next") {
		t.Error("Expected next to be registered for ir.sequence")
	}
}
