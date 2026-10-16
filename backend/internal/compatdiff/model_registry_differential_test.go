package compatdiff

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/buya-v/godo/internal/orm/registry"

	// MAIL-002g: import the production modules so registry.GetRegistry() holds
	// the exact declared labels the server bootstraps into ir_model. This is
	// the same import set as cmd/server/main.go.
	_ "github.com/buya-v/godo/modules/accounting"
	_ "github.com/buya-v/godo/modules/base"
	_ "github.com/buya-v/godo/modules/cooperative"
	_ "github.com/buya-v/godo/modules/crm"
	_ "github.com/buya-v/godo/modules/inventory"
	_ "github.com/buya-v/godo/modules/mail"
	_ "github.com/buya-v/godo/modules/product"
	_ "github.com/buya-v/godo/modules/project"
	_ "github.com/buya-v/godo/modules/sales"
)

// registeredModelLabels is one shared model's recorded ir.model.name on each
// side. godo populates the label from model.Description(); the reference
// populates it from each model's _description.
type registeredModelLabels struct {
	godo      string
	reference string
}

// ORM-001d: the registered-model set and the ir.model.name divergence map.
//
// ORM-001a found that model existence in ir.model was compared only
// incidentally and per model. TestDifferentialActionFieldSurface requires
// exactly one ir.model row for a report's binding model on BOTH sides, and
// mail_access_differential_test.go's mailModelID SKIPS when either side lacks
// the model, so a model present on only one side was hidden rather than failed.
// ir.model.name, which godo populates from model.Description() and the
// reference from each model's _description, was compared nowhere.
//
// This fixture closes both holes for the models the two registries share:
//
//  1. The SHARED-MODEL SET is pinned by exact technical name (the keys of
//     recordedSharedModels). Every pinned model must still be registered on
//     BOTH sides, and a model that becomes registered on both sides but is not
//     pinned fails too -- so a model appearing or disappearing is named and
//     fails rather than being skipped over.
//
//  2. The ir.model.name LABEL MAP for exactly those shared models is pinned,
//     godo label and reference label separately, as a RECORDED DIVERGENCE MAP
//     -- NOT an equality assertion between the two sides. 33 of the 73 shared
//     models carry different labels (mostly singular/plural or a naming
//     convention), and aligning godo's labels with Odoo's is an owner-level
//     decision and explicitly out of scope. A label that moves on either side
//     fails and names the model.
//
// godo-only models (70 of the 143 godo models) and reference-only models (410
// of the 483 reference models) are deliberately kept OUT of the map: they have
// no same-name counterpart to compare against. Their counts are logged so the
// shape of the two registries is on record.
//
// Measured 2026-09-20 against the pinned reference (godo_ref_apps) and the
// isolated godo server: godo 143 models, reference 483, shared 73, of which 41
// agree on ir.model.name and 32 differ.
//
// ORM-001e (2026-09-20) re-measured after the owner-approved display rename of
// godo's tenant entity from "Company" to "Organisation": godo 143, reference
// 483, shared 73, of which 40 agree and 33 differ. res.company moved from the
// agreeing set to the differing set (godo "Organisations", reference
// "Companies"); no model entered or left the shared set.
//
// A failure names the model that moved. Re-measure against the pinned
// reference (read-only JSON-RPC) and the isolated server, confirm the change is
// intended, and update recordedSharedModels in the same commit.
func TestDifferentialRegisteredModelMetadata(t *testing.T) {
	refURL := envOr("ODOO_REFERENCE_URL", "http://localhost:8070")
	refDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	if _, err := pinnedReferenceVersion(refURL); err != nil {
		t.Skipf("pinned Odoo reference is not reachable at %s (common.version failed: %v); "+
			"skipping registered-model differential. Start it with ./scripts/odoo-reference.sh", refURL, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}
	h.odoo = &OdooAdapter{BaseURL: refURL, DB: refDB}
	if _, err := h.odoo.Authenticate(ctx, "admin", "admin"); err != nil {
		t.Skipf("Odoo reference database %q is not reachable or admin login failed: %v", refDB, err)
	}

	// Exact recorded map, re-measured 2026-09-20 against godo_ref_apps (81
	// installed) and the isolated godo server. The keys are the pinned shared
	// model set; every value records both sides' ir.model.name verbatim.
	recordedSharedModels := map[string]registeredModelLabels{
		"account.account":              {godo: "Account", reference: "Account"},
		"account.bank.statement":       {godo: "Bank Statement", reference: "Bank Statement"},
		"account.bank.statement.line":  {godo: "Bank Statement Line", reference: "Bank Statement Line"},
		"account.incoterms":            {godo: "Incoterms", reference: "Incoterms"},
		"account.journal":              {godo: "Journal", reference: "Journal"},
		"account.move":                 {godo: "Journal Entry", reference: "Journal Entry"},
		"account.move.line":            {godo: "Journal Item", reference: "Journal Item"},
		"account.partial.reconcile":    {godo: "Partial Reconcile", reference: "Partial Reconcile"},
		"account.payment":              {godo: "Payment", reference: "Payments"},
		"account.payment.method":       {godo: "Payment Method", reference: "Payment Methods"},
		"account.payment.register":     {godo: "Pay", reference: "Pay"},
		"account.payment.term":         {godo: "Payment Terms", reference: "Payment Terms"},
		"account.payment.term.line":    {godo: "Payment Terms Line", reference: "Payment Terms Line"},
		"account.tax":                  {godo: "Tax", reference: "Tax"},
		"bus.presence":                 {godo: "User Presence", reference: "User Presence"},
		"crm.lead":                     {godo: "Leads/Opportunities", reference: "Lead/Opportunity"},
		"crm.lost.reason":              {godo: "Lost Reasons", reference: "Opp. Lost Reason"},
		"crm.stage":                    {godo: "CRM Stages", reference: "CRM Stages"},
		"crm.tag":                      {godo: "CRM Tags", reference: "CRM Tag"},
		"crm.team":                     {godo: "Sales Teams", reference: "Sales Team"},
		"ir.actions.act_window":        {godo: "Window Action", reference: "Action Window"},
		"ir.actions.report":            {godo: "Report Action", reference: "Report Action"},
		"ir.actions.server":            {godo: "Server Action", reference: "Server Action"},
		"ir.attachment":                {godo: "Attachment", reference: "Attachment"},
		"ir.config_parameter":          {godo: "System Parameter", reference: "System Parameter"},
		"ir.cron":                      {godo: "Scheduled Action", reference: "Scheduled Actions"},
		"ir.filters":                   {godo: "Saved Filters", reference: "Filters"},
		"ir.model":                     {godo: "Models", reference: "Models"},
		"ir.model.access":              {godo: "Access Rights", reference: "Model Access"},
		"ir.model.data":                {godo: "External ID", reference: "Model Data"},
		"ir.model.fields":              {godo: "Model Fields", reference: "Fields"},
		"ir.module.module":             {godo: "Modules", reference: "Module"},
		"ir.rule":                      {godo: "Record Rules", reference: "Record Rule"},
		"ir.sequence":                  {godo: "Sequence", reference: "Sequence"},
		"ir.sequence.date_range":       {godo: "Sequence Date Range", reference: "Sequence Date Range"},
		"ir.ui.menu":                   {godo: "Menu", reference: "Menu"},
		"mail.activity":                {godo: "Activity", reference: "Activity"},
		"mail.activity.type":           {godo: "Activity Type", reference: "Activity Type"},
		"mail.compose.message":         {godo: "Email composition wizard", reference: "Email composition wizard"},
		"mail.followers":               {godo: "Followers", reference: "Document Followers"},
		"mail.message":                 {godo: "Messages", reference: "Message"},
		"mail.message.subtype":         {godo: "Message Subtypes", reference: "Message subtypes"},
		"mail.notification":            {godo: "Message Notifications", reference: "Message Notifications"},
		"mail.template":                {godo: "Email Templates", reference: "Email Templates"},
		"product.category":             {godo: "Product Categories", reference: "Product Category"},
		"product.product":              {godo: "Products", reference: "Product Variant"},
		"project.project":              {godo: "Project", reference: "Project"},
		"project.task":                 {godo: "Task", reference: "Task"},
		"res.company":                  {godo: "Organisations", reference: "Companies"},
		"res.country":                  {godo: "Countries", reference: "Country"},
		"res.country.state":            {godo: "Country States", reference: "Country state"},
		"res.currency":                 {godo: "Currency", reference: "Currency"},
		"res.groups":                   {godo: "User Groups", reference: "Access Groups"},
		"res.lang":                     {godo: "Languages", reference: "Languages"},
		"res.partner":                  {godo: "Partners", reference: "Contact"},
		"res.partner.industry":         {godo: "Industries", reference: "Industry"},
		"res.users":                    {godo: "Users", reference: "User"},
		"sale.advance.payment.inv":     {godo: "Invoice Order", reference: "Sales Advance Payment Invoice"},
		"sale.order":                   {godo: "Sales Order", reference: "Sales Order"},
		"sale.order.cancel":            {godo: "Sales Order Cancel", reference: "Sales Order Cancel"},
		"sale.order.line":              {godo: "Sales Order Line", reference: "Sales Order Line"},
		"stock.backorder.confirmation": {godo: "Backorder Confirmation", reference: "Backorder Confirmation"},
		"stock.location":               {godo: "Stock Location", reference: "Inventory Locations"},
		"stock.move":                   {godo: "Stock Move", reference: "Stock Move"},
		"stock.picking":                {godo: "Transfer", reference: "Transfer"},
		"stock.picking.type":           {godo: "Picking Type", reference: "Picking Type"},
		"stock.quant":                  {godo: "Stock Quant", reference: "Quants"},
		"stock.return.picking":         {godo: "Return Picking", reference: "Return Picking"},
		"stock.return.picking.line":    {godo: "Return Picking Line", reference: "Return Picking Line"},
		"stock.warehouse":              {godo: "Stock Warehouse", reference: "Warehouse"},
		"utm.campaign":                 {godo: "UTM Campaigns", reference: "UTM Campaign"},
		"utm.medium":                   {godo: "UTM Mediums", reference: "UTM Medium"},
		"utm.source":                   {godo: "UTM Sources", reference: "UTM Source"},
	}

	// godo: ir.model.search_read over JSON-RPC. The limit is explicit so the
	// full registry is returned regardless of any server-side default.
	godoRaw, err := h.godoRPC(t, "ir.model", "search_read",
		[]interface{}{[]interface{}{}, []interface{}{"model", "name"}},
		map[string]interface{}{"limit": 5000})
	if err != nil {
		t.Fatalf("godo ir.model.search_read failed: %v", err)
	}
	godoRecords := asRecordList(t, "godo ir.model.search_read", godoRaw)

	// reference: the same read over read-only JSON-RPC. Nothing is installed,
	// written or created.
	var refRecords []map[string]interface{}
	if err := h.odoo.ExecuteKW(ctx, "ir.model", "search_read",
		[]interface{}{[]interface{}{}, []interface{}{"model", "name"}},
		map[string]interface{}{"limit": 5000}, &refRecords); err != nil {
		t.Fatalf("reference ir.model.search_read failed: %v", err)
	}

	godoLabels := map[string]string{}
	for _, record := range godoRecords {
		model, _ := record["model"].(string)
		if model == "" {
			t.Fatalf("godo ir.model row %#v has no model technical name", record)
		}
		label, _ := record["name"].(string)
		godoLabels[model] = label
	}
	refLabels := map[string]string{}
	for _, record := range refRecords {
		model, _ := record["model"].(string)
		if model == "" {
			t.Fatalf("reference ir.model row %#v has no model technical name", record)
		}
		label, _ := record["name"].(string)
		refLabels[model] = label
	}

	sharedObserved := map[string]bool{}
	for model := range godoLabels {
		if _, ok := refLabels[model]; ok {
			sharedObserved[model] = true
		}
	}
	agree, differ := 0, 0
	for model := range sharedObserved {
		if godoLabels[model] == refLabels[model] {
			agree++
		} else {
			differ++
		}
	}
	t.Logf("registry shape: godo=%d models, reference=%d models, shared=%d (agree on ir.model.name=%d, differ=%d), godo-only=%d, reference-only=%d",
		len(godoLabels), len(refLabels), len(sharedObserved), agree, differ,
		len(godoLabels)-len(sharedObserved), len(refLabels)-len(sharedObserved))

	pinnedNames := make([]string, 0, len(recordedSharedModels))
	for model := range recordedSharedModels {
		pinnedNames = append(pinnedNames, model)
	}
	sort.Strings(pinnedNames)

	// (1) Pin the shared-model set by exact technical name. A pinned model
	// missing from either side fails; so does a model newly registered on both
	// sides. Neither is skipped over.
	for _, model := range pinnedNames {
		godoLabel, godoPresent := godoLabels[model]
		refLabel, refPresent := refLabels[model]
		if !godoPresent {
			t.Errorf("godo no longer registers shared model %q; it is in the pinned shared-model set, so the registered-model set moved. Re-measure against the isolated server and the pinned reference, confirm the change is intended, and update recordedSharedModels in the same commit", model)
			continue
		}
		if !refPresent {
			t.Errorf("the reference no longer registers shared model %q; it is in the pinned shared-model set, so the registered-model set moved. Re-measure against the pinned reference and the isolated server, confirm the change is intended, and update recordedSharedModels in the same commit", model)
			continue
		}
		// (2) Pin each side's ir.model.name. Recorded divergence, not equality.
		want := recordedSharedModels[model]
		if godoLabel != want.godo {
			t.Errorf("ir.model.name for godo model %q = %q, want recorded baseline %q; the model label map moved. Re-measure against the isolated server and the pinned reference, confirm the change is intended, and update recordedSharedModels in the same commit", model, godoLabel, want.godo)
		}
		if refLabel != want.reference {
			t.Errorf("ir.model.name for reference model %q = %q, want recorded baseline %q; the model label map moved. Re-measure against the pinned reference and the isolated server, confirm the change is intended, and update recordedSharedModels in the same commit", model, refLabel, want.reference)
		}
		if godoLabel != refLabel {
			t.Logf("recorded divergence: model %q godo label %q vs reference label %q (naming convention, not a defect)", model, godoLabel, refLabel)
		}
	}

	// A model registered on both sides that is not pinned means the shared set
	// moved in the other direction too; name it rather than letting it pass.
	unpinned := make([]string, 0)
	for model := range sharedObserved {
		if _, ok := recordedSharedModels[model]; !ok {
			unpinned = append(unpinned, model)
		}
	}
	sort.Strings(unpinned)
	for _, model := range unpinned {
		t.Errorf("model %q is now registered on BOTH sides but is not in the pinned shared-model set; the registered-model set moved. Re-measure against the pinned reference and the isolated server, confirm the change is intended, and update recordedSharedModels in the same commit", model)
	}
}

// MAIL-002g: the label-drift guard.
//
// BOTH PREMISES THIS GUARD WAS BUILT ON ARE NOW GONE, as of 2026-10-15. It
// originally read: ir_model.name is UNIQUE (ir_model_name_key) and each row is
// written by bootstrap with ON CONFLICT (model) DO NOTHING, so a declared label
// that already belongs to another model's row -- or that differs from a row
// seeded earlier by a migration -- can never take effect. Since then:
//   - migration 000066 DROPPED ir_model_name_key. The pinned Odoo 18 never had
//     it (its only unique constraint on ir_model is UNIQUE (model)) and carries
//     four duplicate en_US labels of its own, so two models sharing a label is
//     legal there and is now legal here.
//   - bootstrap_models.go is now ON CONFLICT (model) DO UPDATE, so a changed
//     declared label DOES reach ir_model.name on the next start. That is what
//     the mirror was fixed to do.
//
// So check (2) below is now satisfiable by design rather than by contortion,
// and check (1) enforces a database constraint that no longer exists.
//
// mail.activity/mail.activity.type remain the historical case: the code says
// "Activity"/"Activity Type" while crm.activity/crm.activity.type hold the
// plurals -- labels chosen to dodge the dropped constraint, and diverging from
// the reference, which uses the plurals.
//
// THAT OWNER DECISION IS ANSWERED (user, 2026-10-16): godo KEEPS ir_model.name
// unique BY CONVENTION. So check (1) below is deliberate and stays: it is a
// house rule enforced here, not a mirror of a database constraint, and it is
// the ONLY thing enforcing it now that 000066 has dropped
// ir_model_name_key. Do not "fix" it by relaxing it to match the reference --
// the reference's four duplicate labels are legal there and would be legal in
// the database here; they are refused by this project's choice. The
// consequence accepted with that choice is that mail.activity keeps
// "Activity" against the reference's plural, permanently. Recorded in
// docs/compatibility/MATRIX.md under MAIL-002g.
//
// This guard makes the invariant enforceable: every registered model must have
// an ir_model row whose name equals its declared label, and no two distinct
// registered models may declare the same label. It reads ir.model over
// JSON-RPC from the isolated godo server; the pinned reference is not needed.
// A missing row and a differing name both fail and name the model. Perturbing
// one declared label fails here, naming that model, with no database change --
// which is the point: the code, not the data, is what must hold.
func TestRegisteredModelLabelsMatchServedIRModel(t *testing.T) {
	godoURL := envOr("GODO_URL", "http://localhost:8081")

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	h := &diffHarness{ctx: ctx, logf: t.Logf}
	h.godo = &GodoAdapter{BaseURL: godoURL}
	if _, err := h.godo.Login(ctx, "admin", "admin"); err != nil {
		t.Skipf("godo backend is not reachable or admin login failed at %s: %v", godoURL, err)
	}

	raw, err := h.godoRPC(t, "ir.model", "search_read",
		[]interface{}{[]interface{}{}, []interface{}{"model", "name"}},
		map[string]interface{}{"limit": 5000})
	if err != nil {
		t.Fatalf("godo ir.model.search_read failed: %v", err)
	}
	served := map[string]string{}
	for _, record := range asRecordList(t, "godo ir.model.search_read", raw) {
		model, _ := record["model"].(string)
		if model == "" {
			t.Fatalf("godo ir.model row %#v has no model technical name", record)
		}
		label, _ := record["name"].(string)
		served[model] = label
	}

	reg := registry.GetRegistry()
	models := reg.List() // non-abstract and sorted; includes transient models

	// (1) No two distinct registered models may declare the same label: if they
	// do, ir_model.name cannot equal both declarations.
	byLabel := map[string][]string{}
	for _, model := range models {
		m, ok := reg.Get(model)
		if !ok {
			t.Fatalf("registry.List returned %q but Get does not know it", model)
		}
		byLabel[m.Description()] = append(byLabel[m.Description()], model)
	}
	collisions := 0
	for label, ms := range byLabel {
		if len(ms) > 1 {
			collisions++
			t.Errorf("declared ir_model.name %q is shared by %d distinct registered models %v. NOTE: the database no longer forbids this -- migration 000066 dropped ir_model_name_key, and the pinned reference carries four duplicate labels of its own -- so this is a godo CONVENTION, not a constraint. It is still enforced because whether to allow duplicates is an open owner decision (see the comment above). If the answer is yes, relax this check and record it under MAIL-002g; until then give the models distinct labels. Do NOT seed the technical name to work around it: that substitution was removed from the installer precisely because it writes an identifier where a human label belongs", label, len(ms), ms)
		}
	}

	// (2) Every registered model must have an ir_model row whose name equals
	// its declared label.
	mismatches := 0
	for _, model := range models {
		m, _ := reg.Get(model)
		want := m.Description()
		got, ok := served[model]
		if !ok {
			mismatches++
			t.Errorf("registered model %q has no ir_model row; bootstrap should create one. If the model was just added, register it for installation (mail migration 000006 is the pattern)", model)
			continue
		}
		if got != want {
			mismatches++
			t.Errorf("ir_model.name for registered model %q = %q, but the registry declares %q. Since 2026-10-15 the mirror is ON CONFLICT (model) DO UPDATE, so a declared label DOES reach ir_model.name on the next server start -- which means this mismatch is now most likely a STALE SERVER rather than a wrong declaration. Restart the reviewer server from this tree and re-run; if it persists, the declaration and the served row genuinely disagree", model, got, want)
		}
	}

	t.Logf("model label drift guard: %d registered models, %d duplicate declared labels, %d mismatched ir_model rows", len(models), collisions, mismatches)
}
