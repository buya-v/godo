package mail

import (
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
)

// TestMailModelsRegistered asserts that importing the module registers the
// three mail models and that every column-backed field is a stored field of
// the expected type, requiredness and relation. The blank import in mail.go
// runs the models package init(), so the global registry is already populated.
func TestMailModelsRegistered(t *testing.T) {
	reg := registry.GetRegistry()

	subtype := requireModel(t, reg, "mail.message.subtype", "mail_message_subtype")
	requireField(t, subtype, "name", "char", true, "")
	requireField(t, subtype, "description", "text", false, "")
	requireField(t, subtype, "internal", "boolean", false, "")
	requireField(t, subtype, "default", "boolean", false, "")
	requireField(t, subtype, "sequence", "integer", false, "")

	message := requireModel(t, reg, "mail.message", "mail_message")
	requireField(t, message, "model", "char", false, "")
	requireField(t, message, "res_id", "integer", false, "")
	requireField(t, message, "body", "text", false, "")
	messageType := requireField(t, message, "message_type", "selection", true, "")
	requireField(t, message, "subtype_id", "many2one", false, "mail.message.subtype")
	requireField(t, message, "author_id", "many2one", false, "res.partner")
	requireField(t, message, "date", "datetime", false, "")
	requireField(t, message, "record_name", "char", false, "")
	// MAIL-001j: the reference's mail.message.needaction is a computed boolean
	// that never backs a column (mail_message.py: compute='_compute_needaction').
	needaction := requireField(t, message, "needaction", "boolean", false, "")
	if needaction.Store() {
		t.Errorf("mail.message.needaction is computed from mail.notification and must not be stored")
	}

	wantTypes := []string{"email", "comment", "email_outgoing", "notification", "auto_comment", "user_notification", "sms", "snailmail"}
	gotTypes := make([]string, 0, len(messageType.Selection()))
	for _, option := range messageType.Selection() {
		gotTypes = append(gotTypes, option.Value)
	}
	if len(gotTypes) != len(wantTypes) {
		t.Fatalf("message_type selection = %v, want %v", gotTypes, wantTypes)
	}
	for i, want := range wantTypes {
		if gotTypes[i] != want {
			t.Errorf("message_type selection[%d] = %q, want %q", i, gotTypes[i], want)
		}
	}

	followers := requireModel(t, reg, "mail.followers", "mail_followers")
	requireField(t, followers, "res_model", "char", true, "")
	requireField(t, followers, "res_id", "integer", false, "")
	requireField(t, followers, "partner_id", "many2one", true, "res.partner")
	subtypeIDs := requireField(t, followers, "subtype_ids", "many2many", false, "mail.message.subtype")
	if table, own, other := subtypeIDs.RelationTable(); table != "mail_followers_mail_message_subtype_rel" || own != "mail_followers_id" || other != "mail_message_subtype_id" {
		t.Errorf("mail.followers.subtype_ids relation = (%q, %q, %q), want (mail_followers_mail_message_subtype_rel, mail_followers_id, mail_message_subtype_id)", table, own, other)
	}

	// MAIL-001j: needaction is the one declared non-stored field; every other
	// field on these models backs a column.
	nonStored := map[string]bool{"mail.message.needaction": true}
	for _, model := range []*registry.Model{subtype, message, followers} {
		for name, field := range model.Fields() {
			if nonStored[model.Name()+"."+name] {
				if field.Store() {
					t.Errorf("%s.%s is declared NON-STORED but the field says stored", model.Name(), name)
				}
				continue
			}
			if !field.Store() {
				t.Errorf("%s.%s is not a stored field", model.Name(), name)
			}
		}
	}
}

func requireModel(t *testing.T, reg *registry.Registry, name, table string) *registry.Model {
	t.Helper()
	model, ok := reg.Get(name)
	if !ok {
		t.Fatalf("model %q is not registered", name)
	}
	if model.Table() != table {
		t.Errorf("model %q table = %q, want %q", name, model.Table(), table)
	}
	return model
}

func requireField(t *testing.T, model *registry.Model, name, typ string, required bool, relation string) *registry.Field {
	t.Helper()
	field, ok := model.Fields()[name]
	if !ok {
		t.Fatalf("%s.%s is not registered", model.Name(), name)
	}
	if field.Type() != typ {
		t.Errorf("%s.%s type = %q, want %q", model.Name(), name, field.Type(), typ)
	}
	if field.Required() != required {
		t.Errorf("%s.%s required = %v, want %v", model.Name(), name, field.Required(), required)
	}
	if field.Relation() != relation {
		t.Errorf("%s.%s relation = %q, want %q", model.Name(), name, field.Relation(), relation)
	}
	return field
}
