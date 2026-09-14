package models

import (
	"context"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

// res.users.on_change_login is Odoo's only onchange on a core model godo
// currently registers: if the typed login is a single well-formed email, it
// becomes the email. These cases were checked against the pinned reference
// (execute_kw res.users onchange) before being written.
func TestResUsersOnchangeEffects(t *testing.T) {
	cases := []struct {
		name    string
		values  map[string]interface{}
		changed []string
		want    map[string]interface{}
	}{
		{
			name:    "email login fills an empty email",
			values:  map[string]interface{}{"login": "orm007a@example.com"},
			changed: []string{"login"},
			want:    map[string]interface{}{"email": "orm007a@example.com"},
		},
		{
			name:    "email login overwrites a preset email",
			values:  map[string]interface{}{"login": "orm007b@example.com", "email": "stale@example.com"},
			changed: []string{"login"},
			want:    map[string]interface{}{"email": "orm007b@example.com"},
		},
		{
			name:    "non-email login is ignored",
			values:  map[string]interface{}{"login": "admin", "email": "keep@example.com"},
			changed: []string{"login"},
			want:    nil,
		},
		{
			name:    "empty login is ignored",
			values:  map[string]interface{}{"login": ""},
			changed: []string{"login"},
			want:    nil,
		},
		{
			name:    "another field being edited does nothing",
			values:  map[string]interface{}{"login": "orm007cd@example.com"},
			changed: []string{"name"},
			want:    nil,
		},
		{
			name:    "login not among the changed fields does nothing",
			values:  map[string]interface{}{"login": "orm007d@example.com"},
			changed: nil,
			want:    nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := resUsersOnchangeEffects(tc.values, tc.changed)
			if len(got) != len(tc.want) {
				t.Fatalf("resUsersOnchangeEffects() = %v, want %v", got, tc.want)
			}
			for key, want := range tc.want {
				if got[key] != want {
					t.Errorf("resUsersOnchangeEffects()[%q] = %v, want %v", key, got[key], want)
				}
			}
		})
	}
}

// The model hook layers on_change_login over the generic computed-field hook,
// so a form that triggers both returns both sets of changed values.
func TestResUsersOnchangeLayersOverGeneric(t *testing.T) {
	genericCalled := false
	generic := func(_ context.Context, _ map[string]interface{}, _ []string, _ map[string]interface{}) (map[string]interface{}, map[string]interface{}, interface{}, error) {
		genericCalled = true
		return map[string]interface{}{"display_name": "Computed"}, nil, nil, nil
	}

	hook := resUsersOnchange(generic)
	updated, _, _, err := hook(context.Background(),
		map[string]interface{}{"login": "orm007e@example.com"}, []string{"login"}, map[string]interface{}{})
	if err != nil {
		t.Fatalf("resUsersOnchange hook: %v", err)
	}
	if !genericCalled {
		t.Error("generic computed-field handler was not run")
	}
	if updated["display_name"] != "Computed" {
		t.Errorf("generic result lost: display_name = %v", updated["display_name"])
	}
	if updated["email"] != "orm007e@example.com" {
		t.Errorf("on_change_login result missing: email = %v", updated["email"])
	}
}

// registerOnchangeHandlers must attach the composed hook to res.users with no
// extra wiring, since that is the only place the model's onchange is set.
func TestRegisterOnchangeHandlersAttachesResUsersHook(t *testing.T) {
	reg := registry.NewRegistry()
	fields := map[string]*registry.Field{
		"login": registry.NewField("login", "char", "Login", true, false, false, "", "", "", "", nil),
		"email": registry.NewField("email", "char", "Email", false, false, false, "", "", "", "", nil),
	}
	if err := reg.Register(registry.NewModel("res.users", "res_users", "Users", "", fields)); err != nil {
		t.Fatalf("register res.users: %v", err)
	}

	registerOnchangeHandlers(nil, reg)

	model, ok := reg.Get("res.users")
	if !ok {
		t.Fatal("res.users missing from registry")
	}
	if model.Onchange() == nil {
		t.Fatal("registerOnchangeHandlers did not attach a hook to res.users")
	}
	updated, _, _, err := model.Onchange()(context.Background(),
		map[string]interface{}{"login": "orm007f@example.com"}, []string{"login"}, map[string]interface{}{})
	if err != nil {
		t.Fatalf("res.users onchange hook: %v", err)
	}
	if updated["email"] != "orm007f@example.com" {
		t.Errorf("res.users hook did not run on_change_login: got %v", updated)
	}
}
