package models

import (
	"errors"
	"reflect"
	"testing"

	"github.com/buya-v/godo/internal/orm/operations"
)

func TestSaleCancelWarningDisabled(t *testing.T) {
	tests := []struct {
		name   string
		kwargs map[string]interface{}
		want   bool
	}{
		{"no kwargs", nil, false},
		{"no context", map[string]interface{}{"other": true}, false},
		{"context without the flag", map[string]interface{}{"context": map[string]interface{}{}}, false},
		{"flag false", map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": false}}, false},
		{"flag true", map[string]interface{}{"context": map[string]interface{}{"disable_cancel_warning": true}}, true},
	}
	for _, tt := range tests {
		if got := saleCancelWarningDisabled(tt.kwargs); got != tt.want {
			t.Errorf("%s: saleCancelWarningDisabled = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestSaleOrderCancelWizardNeeded(t *testing.T) {
	tests := []struct {
		name   string
		states []string
		want   bool
	}{
		{"no records", nil, false},
		{"draft only", []string{"draft"}, false},
		{"two drafts", []string{"draft", "draft"}, false},
		{"sent", []string{"sent"}, true},
		{"confirmed", []string{"sale"}, true},
		{"draft then confirmed", []string{"draft", "sale"}, true},
		{"cancelled", []string{"cancel"}, true},
	}
	for _, tt := range tests {
		if got := saleOrderCancelWizardNeeded(tt.states); got != tt.want {
			t.Errorf("%s: saleOrderCancelWizardNeeded(%v) = %v, want %v", tt.name, tt.states, got, tt.want)
		}
	}
}

func TestSaleOrderCancelAction(t *testing.T) {
	got := saleOrderCancelAction(42)
	want := map[string]interface{}{
		"name":      "Cancel Sales Order",
		"type":      "ir.actions.act_window",
		"res_model": "sale.order.cancel",
		"view_mode": "form",
		"target":    "new",
		"context": map[string]interface{}{
			"default_order_id":    int64(42),
			"mark_so_as_canceled": true,
			"model_description":   "Sales Order",
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("saleOrderCancelAction(42) = %v, want %v", got, want)
	}
}

func TestSaleOrderEnsureOne(t *testing.T) {
	if err := saleOrderEnsureOne([]int64{7}); err != nil {
		t.Fatalf("saleOrderEnsureOne([7]) = %v, want nil", err)
	}
	err := saleOrderEnsureOne([]int64{7, 8})
	if err == nil {
		t.Fatal("saleOrderEnsureOne([7, 8]) = nil, want an error")
	}
	var classified *operations.ClassifiedError
	if !errors.As(err, &classified) {
		t.Fatalf("saleOrderEnsureOne([7, 8]) error = %T, want *operations.ClassifiedError", err)
	}
	if classified.Class != operations.OdooValueError {
		t.Errorf("error class = %q, want %q", classified.Class, operations.OdooValueError)
	}
	if classified.Message != "Expected singleton: sale.order(7, 8)" {
		t.Errorf("error message = %q, want %q", classified.Message, "Expected singleton: sale.order(7, 8)")
	}
}
