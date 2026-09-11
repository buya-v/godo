package operations

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/auth"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// res.users.password must behave like the reference's non-stored computed
// field: hashed on create and write through any API, read back as "", ignored
// by a search, and refused as a sort or group key.

func TestNeutralizeCredentialLeaves(t *testing.T) {
	tests := []struct {
		name   string
		model  string
		domain dom.Domain
		want   dom.Domain
	}{
		{"leaf on password", "res.users",
			dom.Domain{[]interface{}{"password", "like", "a"}},
			dom.Domain{[]interface{}{"id", "!=", 0}}},
		{"nested under an operator", "res.users",
			dom.Domain{"|", []interface{}{"login", "=", "x"}, []interface{}{"password", "=", "y"}},
			dom.Domain{"|", []interface{}{"login", "=", "x"}, []interface{}{"id", "!=", 0}}},
		{"dotted path rooted at password", "res.users",
			dom.Domain{[]interface{}{"password.x", "=", "y"}},
			dom.Domain{[]interface{}{"id", "!=", 0}}},
		{"an in list that looks like a leaf is data", "res.users",
			dom.Domain{[]interface{}{"login", "in", []interface{}{"password", "=", "y"}}},
			dom.Domain{[]interface{}{"login", "in", []interface{}{"password", "=", "y"}}}},
		{"other models keep their password column", "res.partner",
			dom.Domain{[]interface{}{"password", "=", "y"}},
			dom.Domain{[]interface{}{"password", "=", "y"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := neutralizeCredentialLeaves(tt.model, tt.domain); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestCredentialOrderAndGroupingRejected(t *testing.T) {
	for _, order := range []string{"password", "password desc", "login asc, password"} {
		if err := checkCredentialOrder("res.users", order); err == nil || !strings.Contains(err.Error(), "not stored") {
			t.Errorf("order %q: got %v, want the not-stored error", order, err)
		}
	}
	if err := checkCredentialOrder("res.users", "login desc"); err != nil {
		t.Errorf("order on login: %v", err)
	}
	if err := checkCredentialGrouping("res.users", []string{"password"}, nil); err == nil {
		t.Error("group by password was accepted")
	}
	if err := checkCredentialGrouping("res.users", []string{"login"}, map[string]string{"password": "max"}); err == nil {
		t.Error("max(password) was accepted")
	}
	if err := checkCredentialGrouping("res.users", []string{"login"}, map[string]string{"id": "count"}); err != nil {
		t.Errorf("group by login: %v", err)
	}
}

func TestIntegration_UserPasswordIsHashedMaskedAndUnsearchable(t *testing.T) {
	ctx := context.Background()
	pool := testutil.SharedTestDB(t)
	reg := registry.GetRegistry()
	testutil.RegisterTestModels(t, reg)

	login := fmt.Sprintf("credential_%d", time.Now().UnixNano())
	id, err := Create(ctx, pool, reg, nil, nil, "res.users", "res_users", map[string]interface{}{
		"name": "Credential User", "login": login, "password": "first-secret", "active": true,
	})
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM res_users WHERE id = $1", id) })

	stored := func() string {
		t.Helper()
		var value string
		if err := pool.QueryRow(ctx, "SELECT password FROM res_users WHERE id = $1", id).Scan(&value); err != nil {
			t.Fatalf("query stored password: %v", err)
		}
		return value
	}
	verifies := func(hash, plain string) bool {
		t.Helper()
		ok, err := auth.VerifyPassword(plain, hash)
		if err != nil {
			t.Fatalf("verify %q against the stored value: %v", plain, err)
		}
		return ok
	}

	firstHash := stored()
	if !strings.HasPrefix(firstHash, passwordHashPrefix) || !verifies(firstHash, "first-secret") {
		t.Fatalf("create stored %q, want an argon2id hash of the password", firstHash)
	}

	// Every read answers "", with or without an explicit field list.
	for _, fields := range [][]string{{"login", "password"}, nil} {
		records, err := Read(ctx, pool, reg, "res.users", "res_users", []int64{id}, fields)
		if err != nil || len(records) != 1 {
			t.Fatalf("read fields %v: %v (%d records)", fields, err, len(records))
		}
		if value, present := records[0]["password"]; present && value != "" {
			t.Errorf("read fields %v returned password %q, want \"\"", fields, value)
		}
	}

	// A search leaf on the password matches as if absent: the correct and a
	// wrong guess select the same rows, so the domain reveals nothing.
	for _, guess := range []string{firstHash[:12], "no-such-prefix"} {
		ids, err := Search(ctx, pool, "res.users", "res_users", dom.Domain{
			[]interface{}{"login", "=", login},
			[]interface{}{"password", "like", guess + "%"},
		}, 0, 0, "")
		if err != nil {
			t.Fatalf("search with a password leaf: %v", err)
		}
		if len(ids) != 1 || ids[0] != id {
			t.Errorf("password guess %q selected %v, want [%d] regardless of the guess", guess, ids, id)
		}
	}
	if _, err := Search(ctx, pool, "res.users", "res_users", dom.Domain{[]interface{}{"login", "=", login}}, 0, 0, "password"); err == nil {
		t.Error("ordering by password was accepted")
	}

	// A blank password on write keeps the credential; a new one is hashed.
	if err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{id}, map[string]interface{}{"password": ""}); err != nil {
		t.Fatalf("write blank password: %v", err)
	}
	if stored() != firstHash {
		t.Fatal("writing a blank password changed the stored credential")
	}
	if err := Write(ctx, pool, reg, nil, nil, "res.users", "res_users", []int64{id}, map[string]interface{}{"password": "second-secret"}); err != nil {
		t.Fatalf("write new password: %v", err)
	}
	secondHash := stored()
	if !strings.HasPrefix(secondHash, passwordHashPrefix) || !verifies(secondHash, "second-secret") || verifies(secondHash, "first-secret") {
		t.Fatalf("write stored %q, want an argon2id hash of the new password only", secondHash)
	}
}
