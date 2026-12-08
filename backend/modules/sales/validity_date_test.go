package sales

import (
	"context"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// TestSaleOrderValidityDateRegistry pins the registry side of the VIEW-001
// slice: validity_date must be a stored computed field that depends on
// company_id (the reference's @api.depends('company_id')) and stay writable,
// and its input field must exist on res.company.
func TestSaleOrderValidityDateRegistry(t *testing.T) {
	t.Parallel()
	reg := registry.GetRegistry()

	order, ok := reg.Get("sale.order")
	if !ok {
		t.Fatal("sale.order model not registered")
	}
	field, ok := order.Fields()["validity_date"]
	if !ok {
		t.Fatal("sale.order.validity_date not registered")
	}
	if got := field.Compute(); got != "_compute_validity_date" {
		t.Errorf("validity_date compute = %q, want _compute_validity_date", got)
	}
	if !field.Store() {
		t.Error("validity_date must be stored (reference store=True)")
	}
	if field.Readonly() {
		t.Error("validity_date must be writable (reference readonly=False)")
	}
	depends := field.Depends()
	if len(depends) != 1 || depends[0] != "company_id" {
		t.Errorf("validity_date depends = %v, want [company_id]", depends)
	}

	company, ok := reg.Get("res.company")
	if !ok {
		t.Fatal("res.company model not registered")
	}
	validity, ok := company.Fields()["quotation_validity_days"]
	if !ok {
		t.Fatal("res.company.quotation_validity_days not registered")
	}
	if validity.Type() != "integer" || !validity.Store() {
		t.Errorf("quotation_validity_days = type %q store %v, want integer/stored", validity.Type(), validity.Store())
	}
}

// TestSaleOrderValidityDateFromCompany drives the real create + recompute path:
// a sale.order whose company configures N days must be stamped with today + N
// (reference _compute_validity_date), while 0 days and a missing company leave
// it NULL.
func TestSaleOrderValidityDateFromCompany(t *testing.T) {
	// Not parallel: createTables drops and recreates sale_order and
	// sale_order_line, which races with any other test doing the same.
	pool := testutil.SharedTestDB(t)
	createTables(t, pool)

	ctx := context.Background()
	reg := registry.GetRegistry()
	recomputeMgr := computed.NewRecomputeManager(pool)
	e := env.New(ctx, pool, 1)
	ctx = env.WithEnv(ctx, e)

	insertCompany := func(name string, days int) int64 {
		var id int64
		err := pool.QueryRow(ctx,
			`INSERT INTO res_company (name, quotation_validity_days) VALUES ($1, $2) RETURNING id`,
			name, days).Scan(&id)
		if err != nil {
			t.Fatalf("insert company: %v", err)
		}
		t.Cleanup(func() {
			_, _ = pool.Exec(context.Background(), `DELETE FROM res_company WHERE id = $1`, id)
		})
		return id
	}

	createOrder := func(vals map[string]interface{}) int64 {
		id, err := operations.Create(ctx, pool, reg, recomputeMgr, nil, "sale.order", "sale_order", vals)
		if err != nil {
			t.Fatalf("create sale.order: %v", err)
		}
		return id
	}

	readValidity := func(id int64) *time.Time {
		var got *time.Time
		if err := pool.QueryRow(ctx, `SELECT validity_date FROM sale_order WHERE id = $1`, id).Scan(&got); err != nil {
			t.Fatalf("read validity_date: %v", err)
		}
		return got
	}

	today := time.Now().UTC().Truncate(24 * time.Hour)

	t.Run("positive company validity", func(t *testing.T) {
		companyID := insertCompany("VIEW-001 validity 17", 17)
		orderID := createOrder(map[string]interface{}{"name": "SO-VAL-17", "company_id": companyID})
		got := readValidity(orderID)
		if got == nil {
			t.Fatal("validity_date is NULL, want today+17")
		}
		want := today.AddDate(0, 0, 17).Format("2006-01-02")
		if got.Format("2006-01-02") != want {
			t.Errorf("validity_date = %s, want %s", got.Format("2006-01-02"), want)
		}
	})

	t.Run("zero company validity disables expiration", func(t *testing.T) {
		companyID := insertCompany("VIEW-001 validity 0", 0)
		orderID := createOrder(map[string]interface{}{"name": "SO-VAL-0", "company_id": companyID})
		if got := readValidity(orderID); got != nil {
			t.Errorf("validity_date = %v, want NULL when company validity is 0", got)
		}
	})

	t.Run("an explicit validity_date on create is kept", func(t *testing.T) {
		companyID := insertCompany("VIEW-001 validity explicit", 17)
		orderID := createOrder(map[string]interface{}{"name": "SO-VAL-EXPLICIT", "company_id": companyID, "validity_date": "2031-01-15"})
		got := readValidity(orderID)
		if got == nil || got.Format("2006-01-02") != "2031-01-15" {
			t.Errorf("validity_date = %v, want the explicit 2031-01-15 (the reference keeps a value given to create)", got)
		}
	})

	t.Run("missing company leaves it NULL", func(t *testing.T) {
		orderID := createOrder(map[string]interface{}{"name": "SO-VAL-NOCOMPANY"})
		if got := readValidity(orderID); got != nil {
			t.Errorf("validity_date = %v, want NULL without company", got)
		}
	})
}
