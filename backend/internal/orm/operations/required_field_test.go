package operations

import (
	"errors"
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/jackc/pgx/v5/pgconn"
)

func testRequiredModel() *registry.Model {
	return registry.NewModel("sale.order.line", "sale_order_line", "Sales Order Line", "base",
		map[string]*registry.Field{
			"name":     registry.NewField("name", "char", "Description", true, false, false, "", "", "", "", nil),
			"order_id": registry.NewField("order_id", "many2one", "Order Reference", true, false, false, "sale.order", "", "", "", nil),
			"sequence": registry.NewField("sequence", "integer", "Sequence", false, false, false, "", "", "", "", nil),
		})
}

func notNullViolation(column string) *pgconn.PgError {
	return &pgconn.PgError{Code: "23502", ColumnName: column, Message: `null value in column "` + column + `" violates not-null constraint`}
}

func TestRequiredFieldViolationNamesModelAndField(t *testing.T) {
	modelDef := testRequiredModel()
	err := requiredFieldViolation(notNullViolation("name"), "sale.order.line", modelDef)
	if err == nil {
		t.Fatal("expected a required-field error for a NOT NULL violation on a declared column")
	}
	var classified *ClassifiedError
	if !errors.As(err, &classified) {
		t.Fatalf("expected a *ClassifiedError, got %T", err)
	}
	if classified.Class != OdooValidationError {
		t.Errorf("class = %q, want %q", classified.Class, OdooValidationError)
	}
	for _, want := range []string{"Create/update: a mandatory field is not set", "Model: Sales Order Line (sale.order.line)", "Field: Description (name)"} {
		if !strings.Contains(classified.Message, want) {
			t.Errorf("message %q does not contain %q", classified.Message, want)
		}
	}
	if !errors.Is(err, classified.Cause) {
		t.Errorf("the original error is not retained as the cause")
	}
}

func TestRequiredFieldViolationResolvesMany2oneColumn(t *testing.T) {
	modelDef := testRequiredModel()
	err := requiredFieldViolation(notNullViolation("order_id"), "sale.order.line", modelDef)
	if err == nil {
		t.Fatalf("expected the order_id column to resolve to the many2one field")
	}
	if !strings.Contains(err.Error(), "Field: Order Reference (order_id)") {
		t.Errorf("message %q does not name the many2one field and its column", err.Error())
	}
}

func TestRequiredFieldViolationIgnoresOtherErrors(t *testing.T) {
	modelDef := testRequiredModel()
	cases := []struct {
		name string
		err  error
	}{
		{"non database error", errors.New("boom")},
		{"different SQLSTATE", &pgconn.PgError{Code: "23503", ColumnName: "name"}},
		{"unknown column", notNullViolation("not_a_field")},
		{"empty column", &pgconn.PgError{Code: "23502"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := requiredFieldViolation(tc.err, "sale.order.line", modelDef); err != nil {
				t.Errorf("requiredFieldViolation(%v) = %v, want nil", tc.err, err)
			}
		})
	}
	if err := requiredFieldViolation(notNullViolation("name"), "sale.order.line", nil); err != nil {
		t.Errorf("requiredFieldViolation with a nil model = %v, want nil", err)
	}
}
