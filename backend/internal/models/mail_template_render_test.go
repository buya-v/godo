package models

import (
	"context"
	"strings"
	"testing"

	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/testutil"
)

// MAIL-002d: the inline-template renderer behind message_post_with_source. The
// tests exercise the renderer directly against a real res_partner; the
// engine-guard test is pure.

func TestMailRenderInlineTemplateMissingFieldFails(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ensureMailTestSchema(t, pool)
	ensureMailTestPartnerModel(t)
	ctx := context.Background()

	partnerID := testutil.GetTestPartnerID(ctx, pool, t)

	_, err := mailRenderInlineTemplate(ctx, pool, registry.GetRegistry(), mailTestModel, partnerID, "Hello {{ object.zq7_not_a_field }}")
	if err == nil {
		t.Fatal("mailRenderInlineTemplate() with an unknown field = nil error, want an error")
	}
	if !strings.Contains(err.Error(), "zq7_not_a_field") {
		t.Errorf("error = %q, want it to name the missing field zq7_not_a_field", err)
	}

	// A placeholder that is not the supported direct {{ object.field }} form
	// is refused rather than silently rendered empty.
	if _, err := mailRenderInlineTemplate(ctx, pool, registry.GetRegistry(), mailTestModel, partnerID, "{{ object.name + object.email }}"); err == nil {
		t.Fatal("mailRenderInlineTemplate() with a non-field expression = nil error, want an error")
	}
}

func TestMailRenderInlineTemplateEmptyValue(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ensureMailTestSchema(t, pool)
	ensureMailTestPartnerModel(t)
	ctx := context.Background()

	partnerID := testutil.GetTestPartnerID(ctx, pool, t)
	if _, err := pool.Exec(ctx, `UPDATE res_partner SET email = NULL WHERE id = $1`, partnerID); err != nil {
		t.Fatalf("failed to clear the test partner email: %v", err)
	}

	rendered, err := mailRenderInlineTemplate(ctx, pool, registry.GetRegistry(), mailTestModel, partnerID,
		"To: [{{ object.email }}]")
	if err != nil {
		t.Fatalf("mailRenderInlineTemplate() error = %v", err)
	}
	want := "To: []"
	if rendered != want {
		t.Errorf("rendered = %q, want %q", rendered, want)
	}
}

func TestMailRenderInlineTemplateEscapesHTML(t *testing.T) {
	pool := testutil.SharedTestDB(t)
	ensureMailTestSchema(t, pool)
	ensureMailTestPartnerModel(t)
	ctx := context.Background()

	partnerID := testutil.GetTestPartnerID(ctx, pool, t)
	const name = `<b>ZQ7 & "quoted"</b>`
	if _, err := pool.Exec(ctx, `UPDATE res_partner SET name = $1 WHERE id = $2`, name, partnerID); err != nil {
		t.Fatalf("failed to set the test partner name: %v", err)
	}

	rendered, err := mailRenderInlineTemplate(ctx, pool, registry.GetRegistry(), mailTestModel, partnerID, "{{ object.name }}")
	if err != nil {
		t.Fatalf("mailRenderInlineTemplate() error = %v", err)
	}
	want := "&lt;b&gt;ZQ7 &amp; &#34;quoted&#34;&lt;/b&gt;"
	if rendered != want {
		t.Errorf("rendered = %q, want the HTML-escaped %q", rendered, want)
	}
}

func TestMailRequireInlineTemplateEngineRefusesQWeb(t *testing.T) {
	for _, engine := range []string{"qweb", "qweb_view"} {
		err := mailRequireInlineTemplateEngine(&mailTemplateData{Name: "ZQ7 template", RenderEngine: engine})
		if err == nil {
			t.Fatalf("mailRequireInlineTemplateEngine(%q) = nil error, want the QWeb exclusion error", engine)
		}
		if !strings.Contains(err.Error(), "QWeb") || !strings.Contains(err.Error(), "TECH-004") {
			t.Errorf("mailRequireInlineTemplateEngine(%q) error = %q, want it to name the QWeb exclusion", engine, err)
		}
	}

	for _, engine := range []string{"", "inline_template"} {
		if err := mailRequireInlineTemplateEngine(&mailTemplateData{RenderEngine: engine}); err != nil {
			t.Errorf("mailRequireInlineTemplateEngine(%q) error = %v, want nil", engine, err)
		}
	}
}
