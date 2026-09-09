package models

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

// groups_ids was never registered on res.users, even though the relational
// loader carries the queries for it (res_groups_users_rel, uid/gid) and the
// REST layer writes it. Read cannot classify an unregistered name as many2many,
// so both paths were dead code: read([uid], ["login","groups_ids"]) returned
// only id and login for a user that genuinely had a group row.
func TestResUsersRegistersGroupsIDs(t *testing.T) {
	model, ok := registry.GetRegistry().Get("res.users")
	if !ok {
		t.Fatal("res.users is not registered")
	}

	field, ok := model.Fields()["groups_ids"]
	if !ok {
		t.Fatal("res.users must register groups_ids; the relational loader and the REST write path both depend on it")
	}
	if got := field.Type(); got != "many2many" {
		t.Errorf("groups_ids type = %q, want many2many", got)
	}
	if got := field.Relation(); got != "res.groups" {
		t.Errorf("groups_ids relation = %q, want res.groups", got)
	}
	if field.Store() {
		t.Error("groups_ids is a relation through res_groups_users_rel, not a stored column")
	}
}
