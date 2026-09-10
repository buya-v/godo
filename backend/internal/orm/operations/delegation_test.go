package operations

import (
	"context"
	"fmt"
	"testing"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// setupDelegationTest builds an isolated registry with a parent model
// (x.partner) and a child model (x.user) that delegates to it via partner_id,
// plus matching uniquely-named tables in the shared test database.
func setupDelegationTest(t *testing.T) (context.Context, *db.Pool, *registry.Registry, string, string) {
	t.Helper()

	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := testutil.UniqueID()
	partnerTable := fmt.Sprintf("x_partner_deleg_%d", suffix)
	userTable := fmt.Sprintf("x_user_deleg_%d", suffix)

	reg := registry.NewRegistry()
	if err := reg.Register(registry.NewModel("x.partner", partnerTable, "Partner", "", map[string]*registry.Field{
		"name":  registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"email": registry.NewField("email", "char", "Email", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Delegates("x.user", userTable, "User", "", map[string]string{"x.partner": "partner_id"}, map[string]*registry.Field{
		"login": registry.NewField("login", "char", "Login", true, false, true, "", "", "", "", nil),
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		email VARCHAR(255),
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	)`, partnerTable)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (
		id SERIAL PRIMARY KEY,
		login VARCHAR(255) NOT NULL,
		partner_id INTEGER,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	)`, userTable)); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", userTable))
		_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", partnerTable))
	})

	return ctx, pool, reg, partnerTable, userTable
}

// asInt64 coerces the int-like values returned by pgx when scanning into
// interface{} (int32 for INTEGER/SERIAL columns) into int64.
func asInt64(t *testing.T, v interface{}) int64 {
	t.Helper()
	switch n := v.(type) {
	case int64:
		return n
	case int32:
		return int64(n)
	case int:
		return int64(n)
	case float64:
		return int64(n)
	default:
		t.Fatalf("unexpected integer type %T (%v)", v, v)
		return 0
	}
}

func TestDelegationCreateReadWrite(t *testing.T) {
	ctx, pool, reg, partnerTable, userTable := setupDelegationTest(t)

	// Create a child record; delegated fields must create and link a parent.
	userID, err := Create(ctx, pool, reg, nil, nil, "x.user", userTable, map[string]interface{}{
		"name":  "Alice Example",
		"email": "alice@example.com",
		"login": "alice",
	})
	if err != nil {
		t.Fatalf("create delegated child: %v", err)
	}

	records, err := Read(ctx, pool, reg, "x.user", userTable, []int64{userID}, []string{"id", "name", "email", "login", "partner_id"})
	if err != nil {
		t.Fatalf("read delegated child: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 record, got %d", len(records))
	}
	r := records[0]
	if r["name"] != "Alice Example" {
		t.Errorf("delegated name = %v, want %q", r["name"], "Alice Example")
	}
	if r["email"] != "alice@example.com" {
		t.Errorf("delegated email = %v, want %q", r["email"], "alice@example.com")
	}
	if r["login"] != "alice" {
		t.Errorf("local login = %v, want %q", r["login"], "alice")
	}
	if got := asInt64(t, r["id"]); got != userID {
		t.Errorf("id = %d, want %d", got, userID)
	}

	parentID := asInt64(t, r["partner_id"])
	var parentName string
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT name FROM %s WHERE id = $1", partnerTable), parentID).Scan(&parentName); err != nil {
		t.Fatalf("query parent: %v", err)
	}
	if parentName != "Alice Example" {
		t.Errorf("parent name = %q, want %q", parentName, "Alice Example")
	}

	// Writing a delegated field must update the parent record, not the child.
	if err := Write(ctx, pool, reg, nil, nil, "x.user", userTable, []int64{userID}, map[string]interface{}{
		"name":  "Alice Updated",
		"login": "alice2",
	}); err != nil {
		t.Fatalf("write delegated child: %v", err)
	}

	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT name FROM %s WHERE id = $1", partnerTable), parentID).Scan(&parentName); err != nil {
		t.Fatalf("query parent after write: %v", err)
	}
	if parentName != "Alice Updated" {
		t.Errorf("parent name after write = %q, want %q", parentName, "Alice Updated")
	}

	var login string
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT login FROM %s WHERE id = $1", userTable), userID).Scan(&login); err != nil {
		t.Fatalf("query child after write: %v", err)
	}
	if login != "alice2" {
		t.Errorf("child login after write = %q, want %q", login, "alice2")
	}
}

func TestDelegationCreateWithExistingParent(t *testing.T) {
	ctx, pool, reg, partnerTable, userTable := setupDelegationTest(t)

	// Pre-create a parent record.
	var parentID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("INSERT INTO %s (name, email) VALUES ($1, $2) RETURNING id", partnerTable), "Existing Partner", "existing@example.com").Scan(&parentID); err != nil {
		t.Fatalf("create parent: %v", err)
	}

	// Supplying the delegate link must update the existing parent, not create one.
	userID, err := Create(ctx, pool, reg, nil, nil, "x.user", userTable, map[string]interface{}{
		"partner_id": parentID,
		"name":       "Updated Partner",
		"login":      "bob",
	})
	if err != nil {
		t.Fatalf("create delegated child with existing parent: %v", err)
	}

	var name, login string
	var linkID int64
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT name FROM %s WHERE id = $1", partnerTable), parentID).Scan(&name); err != nil {
		t.Fatalf("query parent: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT login, partner_id FROM %s WHERE id = $1", userTable), userID).Scan(&login, &linkID); err != nil {
		t.Fatalf("query child: %v", err)
	}

	if name != "Updated Partner" {
		t.Errorf("parent name = %q, want %q", name, "Updated Partner")
	}
	if login != "bob" {
		t.Errorf("child login = %q, want %q", login, "bob")
	}
	if linkID != parentID {
		t.Errorf("child partner_id = %d, want %d", linkID, parentID)
	}

	// Ensure no extra parent was created.
	var count int
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s", partnerTable)).Scan(&count); err != nil {
		t.Fatalf("count parents: %v", err)
	}
	if count != 1 {
		t.Errorf("expected 1 parent record, got %d", count)
	}
}

func TestDelegationUnlinkCascadesToParent(t *testing.T) {
	ctx, pool, reg, partnerTable, userTable := setupDelegationTest(t)

	// Create a child record; delegated fields create and link a parent.
	userID, err := Create(ctx, pool, reg, nil, nil, "x.user", userTable, map[string]interface{}{
		"name":  "Alice Example",
		"email": "alice@example.com",
		"login": "alice",
	})
	if err != nil {
		t.Fatalf("create delegated child: %v", err)
	}

	// Resolve the delegated parent before deletion.
	records, err := Read(ctx, pool, reg, "x.user", userTable, []int64{userID}, []string{"id", "partner_id"})
	if err != nil {
		t.Fatalf("read delegated child: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 child record, got %d", len(records))
	}
	parentID := asInt64(t, records[0]["partner_id"])

	// Deleting the child must also delete the linked parent (Odoo _inherits).
	if err := Unlink(ctx, pool, reg, nil, "x.user", userTable, []int64{userID}); err != nil {
		t.Fatalf("unlink delegated child: %v", err)
	}

	var childCount, parentCount int
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE id = $1", userTable), userID).Scan(&childCount); err != nil {
		t.Fatalf("count child rows: %v", err)
	}
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE id = $1", partnerTable), parentID).Scan(&parentCount); err != nil {
		t.Fatalf("count parent rows: %v", err)
	}
	if childCount != 0 {
		t.Errorf("child record still present after unlink (count=%d)", childCount)
	}
	if parentCount != 0 {
		t.Errorf("delegated parent record still present after child unlink (count=%d)", parentCount)
	}
}

// setupMultiParentDelegationTest builds an isolated registry with two parent
// models (x.name.mixin and x.contact.mixin) and a child model (x.composed)
// that delegates to both, mirroring Odoo's `_inherits` with multiple parents.
// Matching uniquely-named tables are created in the shared test database.
func setupMultiParentDelegationTest(t *testing.T) (context.Context, *db.Pool, *registry.Registry, string, string, string) {
	t.Helper()

	ctx := context.Background()
	pool := testutil.SharedTestDB(t)

	suffix := testutil.UniqueID()
	nameTable := fmt.Sprintf("x_name_mixin_deleg_%d", suffix)
	contactTable := fmt.Sprintf("x_contact_mixin_deleg_%d", suffix)
	composedTable := fmt.Sprintf("x_composed_deleg_%d", suffix)

	reg := registry.NewRegistry()
	if err := reg.Register(registry.NewModel("x.name.mixin", nameTable, "Name Mixin", "", map[string]*registry.Field{
		"name":       registry.NewField("name", "char", "Name", true, false, true, "", "", "", "", nil),
		"legal_name": registry.NewField("legal_name", "char", "Legal Name", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if err := reg.Register(registry.NewModel("x.contact.mixin", contactTable, "Contact Mixin", "", map[string]*registry.Field{
		"email": registry.NewField("email", "char", "Email", false, false, true, "", "", "", "", nil),
		"phone": registry.NewField("phone", "char", "Phone", false, false, true, "", "", "", "", nil),
	})); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Delegates("x.composed", composedTable, "Composed", "", map[string]string{
		"x.name.mixin":    "name_mixin_id",
		"x.contact.mixin": "contact_mixin_id",
	}, map[string]*registry.Field{
		"code": registry.NewField("code", "char", "Code", true, false, true, "", "", "", "", nil),
	}); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (
		id SERIAL PRIMARY KEY,
		name VARCHAR(255) NOT NULL,
		legal_name VARCHAR(255),
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	)`, nameTable)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (
		id SERIAL PRIMARY KEY,
		email VARCHAR(255),
		phone VARCHAR(255),
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	)`, contactTable)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE %s (
		id SERIAL PRIMARY KEY,
		code VARCHAR(255) NOT NULL,
		name_mixin_id INTEGER,
		contact_mixin_id INTEGER,
		create_date TIMESTAMP DEFAULT NOW(),
		write_date TIMESTAMP DEFAULT NOW()
	)`, composedTable)); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", composedTable))
		_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", contactTable))
		_, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", nameTable))
	})

	return ctx, pool, reg, nameTable, contactTable, composedTable
}

func TestDelegationMultipleParentsCreateReadWriteUnlink(t *testing.T) {
	ctx, pool, reg, nameTable, contactTable, composedTable := setupMultiParentDelegationTest(t)

	// Create a child that delegates fields to both parents.
	childID, err := Create(ctx, pool, reg, nil, nil, "x.composed", composedTable, map[string]interface{}{
		"code":       "C-100",
		"name":       "Acme",
		"legal_name": "Acme Corporation",
		"email":      "acme@example.com",
		"phone":      "555-0100",
	})
	if err != nil {
		t.Fatalf("create multi-parent delegated child: %v", err)
	}

	records, err := Read(ctx, pool, reg, "x.composed", composedTable, []int64{childID}, []string{
		"id", "code", "name", "legal_name", "email", "phone", "name_mixin_id", "contact_mixin_id",
	})
	if err != nil {
		t.Fatalf("read multi-parent delegated child: %v", err)
	}
	if len(records) != 1 {
		t.Fatalf("expected 1 child record, got %d", len(records))
	}
	r := records[0]
	for field, want := range map[string]string{
		"code":       "C-100",
		"name":       "Acme",
		"legal_name": "Acme Corporation",
		"email":      "acme@example.com",
		"phone":      "555-0100",
	} {
		if r[field] != want {
			t.Errorf("delegated/local field %s = %v, want %q", field, r[field], want)
		}
	}

	nameParentID := asInt64(t, r["name_mixin_id"])
	contactParentID := asInt64(t, r["contact_mixin_id"])

	var name, legalName string
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT name, legal_name FROM %s WHERE id = $1", nameTable), nameParentID).Scan(&name, &legalName); err != nil {
		t.Fatalf("query name parent: %v", err)
	}
	if name != "Acme" || legalName != "Acme Corporation" {
		t.Errorf("name parent row = (%q, %q), want (%q, %q)", name, legalName, "Acme", "Acme Corporation")
	}

	var email, phone string
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT email, phone FROM %s WHERE id = $1", contactTable), contactParentID).Scan(&email, &phone); err != nil {
		t.Fatalf("query contact parent: %v", err)
	}
	if email != "acme@example.com" || phone != "555-0100" {
		t.Errorf("contact parent row = (%q, %q), want (%q, %q)", email, phone, "acme@example.com", "555-0100")
	}

	// Writing delegated fields must update the matching parents independently.
	if err := Write(ctx, pool, reg, nil, nil, "x.composed", composedTable, []int64{childID}, map[string]interface{}{
		"name":  "Acme Updated",
		"phone": "555-9999",
	}); err != nil {
		t.Fatalf("write multi-parent delegated child: %v", err)
	}

	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT name FROM %s WHERE id = $1", nameTable), nameParentID).Scan(&name); err != nil {
		t.Fatalf("query name parent after write: %v", err)
	}
	if name != "Acme Updated" {
		t.Errorf("name parent after write = %q, want %q", name, "Acme Updated")
	}

	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT phone FROM %s WHERE id = $1", contactTable), contactParentID).Scan(&phone); err != nil {
		t.Fatalf("query contact parent after write: %v", err)
	}
	if phone != "555-9999" {
		t.Errorf("contact parent phone after write = %q, want %q", phone, "555-9999")
	}

	// The contact parent's email must be untouched by the name-only write.
	if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT email FROM %s WHERE id = $1", contactTable), contactParentID).Scan(&email); err != nil {
		t.Fatalf("query contact parent email after write: %v", err)
	}
	if email != "acme@example.com" {
		t.Errorf("contact parent email after write = %q, want %q", email, "acme@example.com")
	}

	// Unlinking the child cascades to every delegated parent.
	if err := Unlink(ctx, pool, reg, nil, "x.composed", composedTable, []int64{childID}); err != nil {
		t.Fatalf("unlink multi-parent delegated child: %v", err)
	}

	for _, q := range []struct {
		table string
		id    int64
		label string
	}{
		{composedTable, childID, "child"},
		{nameTable, nameParentID, "name parent"},
		{contactTable, contactParentID, "contact parent"},
	} {
		var count int
		if err := pool.QueryRow(ctx, fmt.Sprintf("SELECT COUNT(*) FROM %s WHERE id = $1", q.table), q.id).Scan(&count); err != nil {
			t.Fatalf("count %s rows: %v", q.label, err)
		}
		if count != 0 {
			t.Errorf("%s row still present after unlink (count=%d)", q.label, count)
		}
	}
}
