package compatdiff

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"testing"
	"time"
)

// TestDifferentialMultiCompanyIsolation builds the same two-company fixture on
// the pinned reference and on godo -- companies A and B, a user allowed only
// A, a partner in each company and one shared partner with no company -- and
// compares what that user can do. Before this suite godo hid the shared
// partner, answered a read of company B's partner with [] (or with only the
// permitted rows of a mixed batch) instead of AccessError, reported every
// company refusal in the generic -32000 envelope, and dropped "id" from every
// non-superuser read.
func TestDifferentialMultiCompanyIsolation(t *testing.T) {
	h := setupRecordAPIHarness(t)
	prefix := fmt.Sprintf("%s-SEC4-%d", seedPrefix, time.Now().UnixNano())
	login, password := strings.ToLower(prefix)+"-user", "Sec4-diff-pass"

	ref := newReferenceMultiCompanyFixture(t, h, prefix, login, password)
	godo := newGodoMultiCompanyFixture(t, h, prefix, login, password)

	nameDomain := []interface{}{[]interface{}{"name", "like", prefix + " P"}}
	nameFields := map[string]interface{}{"fields": []interface{}{"name"}}

	t.Run("search_read shows the own company's and the shared partner", func(t *testing.T) {
		godoRows, godoErr := godo.call(t, "search_read", []interface{}{nameDomain}, nameFields)
		refRows, refErr := ref.call(t, "search_read", []interface{}{nameDomain}, nameFields)
		requireNoRPCError(t, godoErr, refErr)
		h.compareRecordResult(t, "multicompany-search_read", sortedNames(godoRows), sortedNames(refRows))
		requireIDs(t, "godo search_read", godoRows)
	})

	t.Run("search_count agrees", func(t *testing.T) {
		godoCount, godoErr := godo.call(t, "search_count", []interface{}{nameDomain}, nil)
		refCount, refErr := ref.call(t, "search_count", []interface{}{nameDomain}, nil)
		requireNoRPCError(t, godoErr, refErr)
		h.compareRecordResult(t, "multicompany-search_count", godoCount, refCount)
	})

	t.Run("reading the shared partner is allowed", func(t *testing.T) {
		godoRows, godoErr := godo.call(t, "read", []interface{}{[]interface{}{godo.shared}}, nameFields)
		refRows, refErr := ref.call(t, "read", []interface{}{[]interface{}{ref.shared}}, nameFields)
		requireNoRPCError(t, godoErr, refErr)
		h.compareRecordResult(t, "multicompany-read-shared", sortedNames(godoRows), sortedNames(refRows))
		requireIDs(t, "godo read", godoRows)
	})

	refusals := []struct {
		scenario string
		method   string
		args     func(f *multiCompanyFixture) []interface{}
		kwargs   map[string]interface{}
	}{
		{"read-other-company", "read", func(f *multiCompanyFixture) []interface{} {
			return []interface{}{[]interface{}{f.partnerB}}
		}, nameFields},
		{"read-own-and-other-company", "read", func(f *multiCompanyFixture) []interface{} {
			return []interface{}{[]interface{}{f.partnerA, f.partnerB}}
		}, nameFields},
		{"create-in-other-company", "create", func(f *multiCompanyFixture) []interface{} {
			return []interface{}{map[string]interface{}{"name": prefix + " PX", "company_id": f.companyB}}
		}, nil},
		{"write-other-company", "write", func(f *multiCompanyFixture) []interface{} {
			return []interface{}{[]interface{}{f.partnerB}, map[string]interface{}{"name": prefix + " PB renamed"}}
		}, nil},
		{"unlink-other-company", "unlink", func(f *multiCompanyFixture) []interface{} {
			return []interface{}{[]interface{}{f.partnerB}}
		}, nil},
	}
	for _, refusal := range refusals {
		t.Run(refusal.scenario, func(t *testing.T) {
			_, godoErr := godo.call(t, refusal.method, refusal.args(godo), refusal.kwargs)
			_, refErr := ref.call(t, refusal.method, refusal.args(ref), refusal.kwargs)
			if refErr == nil || refErr.Name != "odoo.exceptions.AccessError" {
				t.Fatalf("%s: the pinned reference no longer raises AccessError: %+v", refusal.scenario, refErr)
			}
			if godoErr == nil {
				t.Fatalf("%s: godo allowed what the reference refuses", refusal.scenario)
			}
			if godoErr.Name != refErr.Name || godoErr.Code != refErr.Code {
				t.Errorf("%s diverges: godo %s (code %d) vs reference %s (code %d)", refusal.scenario, godoErr.Name, godoErr.Code, refErr.Name, refErr.Code)
				return
			}
			t.Logf("equivalent: %s raises %s on both systems", refusal.scenario, godoErr.Name)
		})
	}

	// The refusals must not have changed anything.
	t.Run("company B's partner is untouched", func(t *testing.T) {
		for side, f := range map[string]*multiCompanyFixture{"godo": godo, "reference": ref} {
			rows, errClass := f.adminCall(t, "read", []interface{}{[]interface{}{f.partnerB}}, nameFields)
			if errClass != nil {
				t.Fatalf("%s admin read of company B's partner: %+v", side, errClass)
			}
			if names := sortedNames(rows); len(names) != 1 || names[0] != prefix+" PB" {
				t.Errorf("%s: company B's partner is now %v", side, names)
			}
		}
	})

	// SEC-004: Odoo scopes a read to every company named in the call context's
	// allowed_company_ids (defaulting to all of the user's companies), where
	// godo scopes to the one environment company. The two-company user makes
	// the difference observable. Cases: no context, [A], and [A, B].
	refA, refB := ref.companyA.(int64), ref.companyB.(int64)
	godoA, godoB := godo.companyA.(int64), godo.companyB.(int64)
	searchWithScope := func(t *testing.T, f *multiCompanyFixture, ids []int64) interface{} {
		t.Helper()
		kwargs := map[string]interface{}{"fields": []interface{}{"name"}}
		if ids != nil {
			kwargs["context"] = map[string]interface{}{"allowed_company_ids": ids}
		}
		rows, class := f.allowedCall(t, "search_read", []interface{}{nameDomain}, kwargs)
		if class != nil {
			t.Fatalf("search_read allowed_company_ids=%v: %+v", ids, class)
		}
		return rows
	}

	t.Run("SEC-004 allowed_company_ids absent: reference reads all allowed companies, godo one", func(t *testing.T) {
		godoRows := searchWithScope(t, godo, nil)
		refRows := searchWithScope(t, ref, nil)
		if !namesEqual(refRows, prefix+" PA", prefix+" PB", prefix+" PS") {
			t.Fatalf("the pinned reference no longer defaults allowed_company_ids to both companies: %v", sortedNames(refRows))
		}
		if got := sortedNames(godoRows); !namesEqual(godoRows, prefix+" PA", prefix+" PS") {
			t.Fatalf("godo's default-company read changed: got %v, want [PA PS]", got)
		}
		t.Logf("KNOWN DIVERGENCE (recorded in SEC-004): reference reads %v across its allowed companies; godo reads %v for its one environment company", sortedNames(refRows), sortedNames(godoRows))
	})

	t.Run("SEC-004 allowed_company_ids [A] matches godo's default-company scope", func(t *testing.T) {
		godoRows := searchWithScope(t, godo, []int64{godoA})
		refRows := searchWithScope(t, ref, []int64{refA})
		h.compareRecordResult(t, "allowed_company_ids-a", sortedNames(godoRows), sortedNames(refRows))
		if !namesEqual(refRows, prefix+" PA", prefix+" PS") {
			t.Fatalf("reference [A] read = %v", sortedNames(refRows))
		}
		t.Logf("equivalent: allowed_company_ids [A] yields %v on both systems", sortedNames(refRows))
	})

	t.Run("SEC-004 allowed_company_ids [A, B] matches godo's explicit multi-company scope", func(t *testing.T) {
		godoRows := searchWithScope(t, godo, []int64{godoA, godoB})
		refRows := searchWithScope(t, ref, []int64{refA, refB})
		h.compareRecordResult(t, "allowed_company_ids-ab", sortedNames(godoRows), sortedNames(refRows))
		if !namesEqual(refRows, prefix+" PA", prefix+" PB", prefix+" PS") {
			t.Fatalf("reference [A, B] read = %v", sortedNames(refRows))
		}
		t.Logf("equivalent: allowed_company_ids [A, B] yields %v on both systems", sortedNames(refRows))
	})

	// KNOWN DIVERGENCE, pinned so a change on either side is noticed: the
	// reference lets the user move their own company's partner into a company
	// they are not a member of (res.partner's rule only checks the record as it
	// was), after which they can no longer see it. godo refuses the move --
	// "ORM writes reject assigning companies outside caller memberships" is a
	// deliberate SEC-004 guard, and the stricter behaviour is kept.
	t.Run("moving an own partner into the other company", func(t *testing.T) {
		move := func(f *multiCompanyFixture) []interface{} {
			return []interface{}{[]interface{}{f.partnerA}, map[string]interface{}{"company_id": f.companyB}}
		}
		refResult, refErr := ref.call(t, "write", move(ref), nil)
		if refErr != nil || refResult != true {
			t.Fatalf("the pinned reference no longer allows the move: %v %+v", refResult, refErr)
		}
		_, godoErr := godo.call(t, "write", move(godo), nil)
		if godoErr == nil || godoErr.Name != "odoo.exceptions.AccessError" {
			t.Fatalf("godo no longer refuses the move with AccessError: %+v", godoErr)
		}
		t.Logf("known divergence: the reference moves the partner, godo refuses with %s", godoErr.Name)
	})

	// --- SEC-004b: the four application models' global company rules -------
	//
	// res.partner's rule admits company_id = False and the tests above cover
	// it. The reference's global rules for the four models SEC-004b names are
	// not uniform, and three of them live in the apps database only: crm.lead
	// ('CRM Lead Multi-Company'), project.project ('Project: multi-company')
	// and project.task ('Project/Task: multi-company') admit company_id =
	// False; sale.order ('Sales Order multi-company') does not, and the
	// reference makes sale.order.company_id required, so a company-less order
	// cannot exist there at all. The restricted user is an internal sales and
	// project user, so crm.lead's and sale.order's personal rules also apply;
	// every seeded record is assigned to that user on both sides so only the
	// company rule can differ.
	t.Run("SEC-004b application model company scope", func(t *testing.T) {
		appsDB := envOr("ODOO_REFERENCE_APPS_DB", "godo_ref_apps")
		appsRef := newReferenceMultiCompanyFixtureOn(t, h, appsDB, prefix+"-apps", login+"-apps", password,
			[]string{"base.group_user", "sales_team.group_sale_salesman", "project.group_project_user"})

		refA, refB := appsRef.companyA.(int64), appsRef.companyB.(int64)
		godoA, godoB := godo.companyA.(int64), godo.companyB.(int64)
		refCompanies := map[string]interface{}{"A": refA, "B": refB}
		godoCompanies := map[string]interface{}{"A": godoA, "B": godoB}
		refPartners := map[string]int64{"A": appsRef.partnerA.(int64), "B": appsRef.partnerB.(int64), "N": appsRef.shared.(int64)}
		godoPartners := map[string]int64{"A": godo.partnerA.(int64), "B": godo.partnerB.(int64), "N": godo.shared.(int64)}

		// Every scope is probed as the A-only user, which is what the item
		// asks for: absent, [A], and the user naming [A, B] themselves. Odoo
		// validates the named companies against the caller's memberships, so
		// naming B is refused on both sides before any rule runs; that guard is
		// part of the comparison, and the res.partner cases above keep using
		// the two-company user where an [A, B] read has to succeed.
		scopes := []struct {
			label   string
			ref     rpcSession
			godo    rpcSession
			refIDs  []int64
			godoIDs []int64
		}{
			{"absent", appsRef.modelCall, godo.modelCall, nil, nil},
			{"[A]", appsRef.modelCall, godo.modelCall, []int64{refA}, []int64{godoA}},
			{"[A,B]", appsRef.modelCall, godo.modelCall, []int64{refA, refB}, []int64{godoA, godoB}},
		}
		shortModel := map[string]string{
			"crm.lead": "lead", "sale.order": "order", "project.project": "project", "project.task": "task",
		}
		labels := []string{"A", "B", "N"}

		for _, model := range []string{"crm.lead", "sale.order", "project.project", "project.task"} {
			model := model
			t.Run(model, func(t *testing.T) {
				godoIDs, godoCreateErr, godoCleanup := seedModelScopeRows(t, "godo", model, prefix,
					godo.modelAdminCall, godoCompanies, godoPartners, godo.userID.(int64))
				t.Cleanup(godoCleanup)
				refIDs, refCreateErr, refCleanup := seedModelScopeRows(t, "reference", model, prefix,
					appsRef.modelAdminCall, refCompanies, refPartners, appsRef.userID.(int64))
				t.Cleanup(refCleanup)

				for _, scope := range scopes {
					for _, label := range labels {
						scenario := fmt.Sprintf("multicompany-%s-%s-scope-%s", shortModel[model], label, scope.label)
						godoObs := observeModelScope(t, scope.godo, model, godoIDs, godoCreateErr, label, scope.godoIDs)
						refObs := observeModelScope(t, scope.ref, model, refIDs, refCreateErr, label, scope.refIDs)
						t.Logf("diagnostic shape %s: godo=%+v ref=%+v", scenario, godoObs.shape(), refObs.shape())
						if refObs.createErr != "" && godoObs.createErr == "" {
							// The reference cannot hold this record at all, so only
							// godo's scope can be checked against the reference's
							// rule: a model whose rule omits False must hide it.
							if godoObs.visible || godoObs.count != 0 || godoObs.readOK {
								t.Errorf("%s: godo exposes a company-less %s the reference's rule hides (reference create: %s): %+v",
									scenario, model, refObs.createErr, godoObs)
							}
							continue
						}
						h.compareRecordResult(t, scenario, godoObs.shape(), refObs.shape())
					}

					// One aggregate search_count over every label id both
					// sides hold, so a scope that admits part of the fixture
					// and not the rest is compared as a number and not only
					// record by record. Both sides answer in the absent and
					// [A] scopes; in [A, B] both refuse the scope itself
					// before any rule runs, which is compared as its error
					// class. args[0] must be a domain, so the leaf is wrapped
					// twice; a bare leaf makes both systems read "id" as a
					// two-character condition and refuse the call.
					var refList, godoList []interface{}
					for _, label := range labels {
						if _, ok := refIDs[label]; !ok {
							continue
						}
						if _, ok := godoIDs[label]; !ok {
							continue
						}
						refList = append(refList, refIDs[label])
						godoList = append(godoList, godoIDs[label])
					}
					if len(refList) > 0 {
						refCount := countIDs(t, scope.ref, model, refList, scope.refIDs)
						godoCount := countIDs(t, scope.godo, model, godoList, scope.godoIDs)
						_, refRefused := refCount.(string)
						_, godoRefused := godoCount.(string)
						if refRefused && godoRefused {
							t.Logf("note: both systems refuse the aggregate search_count over %v for the restricted user (reference %v, godo %v), so the compared values are the refusal classes", refList, refCount, godoCount)
						}
						h.compareRecordResult(t, fmt.Sprintf("multicompany-%s-count-scope-%s", shortModel[model], scope.label), godoCount, refCount)
					}
				}

				// The reference refuses a company-less sale.order, so the
				// no-False clause of its rule is exercised on godo's copy of
				// the record: it must stay hidden in every scope.
				if model == "sale.order" {
					if _, ok := godoIDs["N"]; ok {
						for _, scope := range scopes {
							obs := observeModelScope(t, scope.godo, model, godoIDs, godoCreateErr, "N", scope.godoIDs)
							if obs.visible || obs.count != 0 || obs.readOK {
								t.Errorf("sale.order scope %s exposes the company-less order: %+v", scope.label, obs)
							}
						}
						t.Logf("equivalent to the reference's rule: godo hides a company-less sale.order in every scope, while the reference refuses to create one")
					}
				}
			})
		}
		// --- SEC-004c: company_id defaulting -----------------------------
		//
		// SEC-004a named company_id DEFAULTING as an uncompared half of the
		// differential: every restricted-user create above names company_id B
		// to test refusal and every other create runs as admin with an explicit
		// company, so nothing measures what each side assigns when the caller
		// omits it. Each probe creates as the restricted A-only user with
		// company_id absent, reads the assigned value back as that user, and
		// compares it with the user's own company: agreement is asserted as an
		// equivalence, and a difference is pinned on each side as a recorded
		// divergence instead.
		t.Run("SEC-004c company_id defaulting for the restricted A-only user", func(t *testing.T) {
			// readAssigned reads company_id back through one session and normalizes it
			// against the session's own company: "unset" for Odoo's False, "own" when the
			// value is the caller's company, and the fixture-specific label otherwise.
			readAssigned := func(t *testing.T, side, model string, session rpcSession, id int64, own any) string {
				t.Helper()
				rows, class := session(t, model, "read", []interface{}{[]interface{}{id}}, map[string]interface{}{"fields": []interface{}{"company_id"}})
				if class != nil {
					t.Fatalf("%s read %s %d company_id: %s: %s", side, model, id, class.Name, class.Message)
				}
				row := firstRecord(t, side+" "+model, rows)
				pair, _ := row["company_id"].([]interface{})
				if len(pair) < 2 {
					return "unset"
				}
				if asInt64(pair[0]) == asInt64(own) {
					return "own"
				}
				return fmt.Sprint(pair[1])
			}

			// probe pins what each side assigns when the restricted A-only user omits
			// company_id. wantGodo and wantRef are the values measured when this slice
			// was written; a change on either side fails the suite. When the two differ
			// the probe records a divergence instead of asserting equivalence.
			probe := func(t *testing.T, label string, values map[string]interface{},
				godoModel string, godoSession, godoAdmin rpcSession, godoOwn any, wantGodo string,
				refModel string, refSession, refAdmin rpcSession, refOwn any, wantRef string) {
				t.Helper()
				create := func(side, model string, session, adminSession rpcSession, own any) (string, string) {
					result, class := session(t, model, "create", []interface{}{values}, nil)
					if class != nil {
						t.Fatalf("%s create %s without company_id: %s: %s", side, model, class.Name, class.Message)
					}
					id := firstID(result)
					t.Cleanup(func() {
						if _, unlinkClass := adminSession(t, model, "unlink", []interface{}{[]interface{}{id}}, nil); unlinkClass != nil {
							t.Logf("%s cleanup: unlink %s %d: %s: %s", side, model, id, unlinkClass.Name, unlinkClass.Message)
						}
					})
					caller := readAssigned(t, side, model, session, id, own)
					stored := readAssigned(t, side, model, adminSession, id, own)
					t.Logf("%s %s: restricted caller reads company_id=%s, admin reads company_id=%s", side, model, caller, stored)
					return caller, stored
				}
				godoCaller, godoStored := create("godo", godoModel, godoSession, godoAdmin, godoOwn)
				refCaller, refStored := create("reference", refModel, refSession, refAdmin, refOwn)
				if godoStored != wantGodo || refStored != wantRef {
					t.Errorf("%s defaulting changed: godo stores %s (want %s), reference stores %s (want %s)", label, godoStored, wantGodo, refStored, wantRef)
					return
				}
				if wantGodo == wantRef {
					h.compareRecordResult(t, "multicompany-default-company-"+label,
						[]interface{}{godoCaller, godoStored}, []interface{}{refCaller, refStored})
					t.Logf("equivalent: a %s created by the restricted A-only user with company_id omitted defaults to their own company on both systems (godo %s, reference %s)", label, godoStored, refStored)
					return
				}
				if godoCaller != wantGodo || refCaller != wantRef {
					t.Errorf("%s caller-visible defaulting changed: godo reads %s (want %s), reference reads %s (want %s)", label, godoCaller, wantGodo, refCaller, wantRef)
				}
				t.Logf("RECORDED DIVERGENCE (SEC-004c): a %s created by the restricted A-only user with company_id omitted stores %s on godo and %s on the reference", label, godoStored, refStored)
			}

			// The reference's res.partner.company_id carries no default at all
			// (odoo/addons/base/models/res_partner.py declares it bare), so a
			// create that omits it stores False, while godo's create path
			// assigns the environment company: recorded divergence. crm.lead
			// agrees because its company_id is a stored computed field that
			// falls back to env.company on both systems.
			probe(t, "res.partner", map[string]interface{}{"name": prefix + " PD"},
				"res.partner", godo.modelCall, godo.modelAdminCall, godo.companyA, "own",
				"res.partner", ref.modelCall, ref.modelAdminCall, ref.companyA, "unset")
			probe(t, "crm.lead", map[string]interface{}{"name": prefix + " LeadD"},
				"crm.lead", godo.modelCall, godo.modelAdminCall, godoA, "own",
				"crm.lead", appsRef.modelCall, appsRef.modelAdminCall, appsRef.companyA, "own")
		})
	})
}

// modelScopeObservation is one restricted-user probe of one seeded record:
// whether a search surfaced it, its name and count, and whether a direct read
// was allowed. createErr records a refused create instead.
type modelScopeObservation struct {
	createErr string
	visible   bool
	count     int64
	name      string
	readErr   string
	readOK    bool
	readName  string
}

func (o modelScopeObservation) shape() []interface{} {
	return []interface{}{o.createErr, o.visible, o.count, o.name, o.readErr, o.readOK, o.readName}
}

// seedModelScopeRows creates the SEC-004b fixture for one model on one side:
// one record in company A, one in company B and one with no company, assigned
// to the restricted user where the model has an assignment field so the
// reference's personal rules (Personal Leads, Personal Orders, which all admit
// user_id = False) match them. The reference's crm.lead company check refuses a
// company-B lead assigned to a company-A user, so that one record is left
// unassigned; the personal rule still admits it and only the company rule can
// hide it. ids is label -> id and omits a label whose create was refused (the
// reference refuses a company-less sale.order, whose company_id is mandatory).
// project.task needs a project per label, created here and removed by cleanup.
func seedModelScopeRows(t *testing.T, side, model, prefix string, admin rpcSession, companies map[string]interface{}, partners map[string]int64, userID int64) (map[string]int64, map[string]*rpcErrorClass, func()) {
	t.Helper()
	ids := map[string]int64{}
	createErr := map[string]*rpcErrorClass{}
	companyOf := func(label string) interface{} {
		if label == "N" {
			return false
		}
		return companies[label]
	}
	nameOf := func(label string) string {
		return fmt.Sprintf("%s %s %s", prefix, model, label)
	}

	projects := map[string]int64{}
	var supporting []interface{}
	if model == "project.task" {
		for _, label := range []string{"A", "B", "N"} {
			result, class := admin(t, "project.project", "create", []interface{}{map[string]interface{}{
				"name": nameOf(label) + " project", "company_id": companyOf(label),
			}}, nil)
			if class != nil {
				t.Fatalf("%s project.project create for %s: %+v", side, label, class)
			}
			projects[label] = firstID(result)
			supporting = append(supporting, projects[label])
		}
	}

	for _, label := range []string{"A", "B", "N"} {
		values := map[string]interface{}{"name": nameOf(label), "company_id": companyOf(label)}
		switch model {
		case "crm.lead":
			// The reference's crm.lead company check rejects a lead in
			// company B assigned to a user of company A ("Incompatible
			// companies on records ... belongs to another company"), so the
			// company-B lead stays unassigned. crm.lead's Personal Leads rule
			// is ['|', ('user_id','=',user.id), ('user_id','=',False)], so the
			// unassigned lead is still within reach of the personal rule and
			// the global company rule is the only one that can hide it.
			if label != "B" {
				values["user_id"] = userID
			}
		case "sale.order":
			values["partner_id"] = partners[label]
			values["user_id"] = userID
		case "project.task":
			values["project_id"] = projects[label]
		}
		result, class := admin(t, model, "create", []interface{}{values}, nil)
		if class != nil {
			t.Logf("diagnostic %s %s create refused for %s: %s: %s", side, model, label, class.Name, class.Message)
			createErr[label] = class
			continue
		}
		ids[label] = firstID(result)
	}

	cleanup := func() {
		var list []interface{}
		for _, label := range []string{"A", "B", "N"} {
			if id, ok := ids[label]; ok {
				list = append(list, id)
			}
		}
		if len(list) > 0 {
			admin(t, model, "unlink", []interface{}{list}, nil)
		}
		if len(supporting) > 0 {
			admin(t, "project.project", "unlink", []interface{}{supporting}, nil)
		}
	}
	return ids, createErr, cleanup
}

func observeModelScope(t *testing.T, session rpcSession, model string, ids map[string]int64, createErr map[string]*rpcErrorClass, label string, scope []int64) modelScopeObservation {
	t.Helper()
	var obs modelScopeObservation
	if class := createErr[label]; class != nil {
		obs.createErr = class.Name
		return obs
	}
	id, ok := ids[label]
	if !ok {
		obs.createErr = "not-created"
		return obs
	}
	searchDomain := []interface{}{[]interface{}{"id", "in", []interface{}{id}}}
	readKwargs := map[string]interface{}{"fields": []interface{}{"name"}}
	countKwargs := map[string]interface{}{}
	if scope != nil {
		readKwargs["context"] = map[string]interface{}{"allowed_company_ids": scope}
		countKwargs["context"] = map[string]interface{}{"allowed_company_ids": scope}
	}
	rows, class := session(t, model, "search_read", []interface{}{searchDomain}, readKwargs)
	if class != nil {
		obs.readErr = class.Name
		t.Logf("diagnostic %s search_read %s: %s: %s", model, label, class.Name, class.Message)
		return obs
	}
	if names := sortedNames(rows); len(names) > 0 {
		obs.visible = true
		obs.name = fmt.Sprint(names[0])
	}
	count, class := session(t, model, "search_count", []interface{}{searchDomain}, countKwargs)
	if class != nil {
		obs.readErr = class.Name
		t.Logf("diagnostic %s search_count %s: %s: %s", model, label, class.Name, class.Message)
		return obs
	}
	obs.count = asInt64(count)
	readRows, class := session(t, model, "read", []interface{}{[]interface{}{id}}, readKwargs)
	if class != nil {
		obs.readErr = class.Name
		t.Logf("diagnostic %s read %s: %s: %s", model, label, class.Name, class.Message)
		return obs
	}
	obs.readOK = true
	if names := sortedNames(readRows); len(names) > 0 {
		obs.readName = fmt.Sprint(names[0])
	}
	return obs
}

func countIDs(t *testing.T, session rpcSession, model string, ids []interface{}, scope []int64) interface{} {
	t.Helper()
	kwargs := map[string]interface{}{}
	if scope != nil {
		kwargs["context"] = map[string]interface{}{"allowed_company_ids": scope}
	}
	domain := []interface{}{[]interface{}{"id", "in", ids}}
	payload, _ := json.Marshal(domain)
	t.Logf("diagnostic %s marshalled domain: %s", model, payload)
	count, class := session(t, model, "search_count", []interface{}{domain}, kwargs)
	if class != nil {
		t.Logf("diagnostic %s search_count aggregate %#v: %s: %s\n%s", model, domain, class.Name, class.Message, class.Debug)
		return class.Name
	}
	return count
}

// rpcSession is one JSON-RPC session that can drive any model.
type rpcSession func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass)

// multiCompanyFixture is one side's two-company world and the restricted
// user's JSON-RPC session on it.
type multiCompanyFixture struct {
	companyA, companyB         any
	partnerA, partnerB, shared any
	// userID is the A-only restricted user, used to assign seeded records so
	// the reference's personal record rules match them.
	userID    any
	call      func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass)
	adminCall func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass)
	// allowedCall is a second restricted user whose memberships are both
	// company A and company B, with A as the default company. It exercises
	// SEC-004's allowed_company_ids read scope.
	allowedCall func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass)
	// modelCall, modelAllowedCall and modelAdminCall are the same three
	// sessions, parameterized by model, for SEC-004b's four application models.
	modelCall        rpcSession
	modelAllowedCall rpcSession
	modelAdminCall   rpcSession
}

func newReferenceMultiCompanyFixture(t *testing.T, h *diffHarness, prefix, login, password string) *multiCompanyFixture {
	t.Helper()
	return newReferenceMultiCompanyFixtureOn(t, h, h.odoo.DB, prefix, login, password, nil)
}

// newReferenceMultiCompanyFixtureOn builds the same two-company world against
// an explicit reference database. SEC-004b's four application models live in
// the apps database (crm, sale and project are installed there) while
// res.partner's fixture uses the base one; extraGroups names the module.xmlid
// groups the restricted users need to reach those models, on top of
// base.group_user. Each name must be a prefix of the reference's rules, so the
// recorded divergences stay attributable to company scope.
func newReferenceMultiCompanyFixtureOn(t *testing.T, h *diffHarness, db, prefix, login, password string, extraGroups []string) *multiCompanyFixture {
	t.Helper()
	adminAdapter := h.odoo
	if db != h.odoo.DB {
		adminAdapter = &OdooAdapter{BaseURL: h.odoo.BaseURL, DB: db}
		if _, err := adminAdapter.Authenticate(h.ctx, "admin", "admin"); err != nil {
			t.Fatalf("reference admin login on %s: %v", db, err)
		}
	}
	admin := func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		if kwargs == nil {
			kwargs = map[string]interface{}{}
		}
		result, class, err := h.rawJSONRPC(t, strings.TrimRight(adminAdapter.BaseURL, "/")+"/jsonrpc", "", map[string]interface{}{
			"jsonrpc": "2.0", "method": "call", "id": 1,
			"params": map[string]interface{}{
				"service": "object", "method": "execute_kw",
				"args": []interface{}{adminAdapter.DB, adminAdapter.UID, adminAdapter.APIKey, model, method, args, kwargs},
			},
		})
		if err != nil {
			t.Fatalf("reference %s.%s transport failure: %v", model, method, err)
		}
		return result, class
	}
	mustCreate := func(model string, values map[string]interface{}) int64 {
		t.Helper()
		result, class := admin(t, model, "create", []interface{}{values}, nil)
		if class != nil {
			t.Fatalf("reference create %s %v: %+v", model, values, class)
		}
		return firstID(result)
	}
	var groupIDs []interface{}
	for _, xmlid := range extraGroups {
		module, name, ok := strings.Cut(xmlid, ".")
		if !ok {
			t.Fatalf("group %q is not a module.xmlid", xmlid)
		}
		rows, class := admin(t, "ir.model.data", "search_read", []interface{}{
			[]interface{}{[]interface{}{"module", "=", module}, []interface{}{"name", "=", name}},
		}, map[string]interface{}{"fields": []interface{}{"res_id"}})
		if class != nil || resultLen(rows) != 1 {
			t.Fatalf("reference group %s lookup: %v %+v", xmlid, rows, class)
		}
		groupIDs = append(groupIDs, asInt64(firstRecord(t, "reference "+xmlid, rows)["res_id"]))
	}

	// res.company.create links the new company to the creating user and to the
	// superuser (res_company.py) and res.users.write then links
	// base.group_multi_company as soon as a user holds more than one company
	// (res_users.py). Deleting the probe's companies does not undo that link, so
	// an unguarded run leaves the reference's admin in the multi-company group:
	// a group change on a shared reference, which drifts
	// scripts/odoo-reference.sh fingerprint (it records admin's groups).
	// Snapshot the creating user's groups before the first company exists and
	// write the snapshot back after the probe's records are gone.
	readAdminGroups := func(when string) []int64 {
		rows, class := admin(t, "res.users", "read", []interface{}{[]interface{}{adminAdapter.UID}}, map[string]interface{}{"fields": []interface{}{"groups_id"}})
		if class != nil || resultLen(rows) != 1 {
			t.Fatalf("reference res.users %d groups_id %s: %v %+v", adminAdapter.UID, when, rows, class)
		}
		raw, _ := firstRecord(t, "reference res.users", rows)["groups_id"].([]interface{})
		ids := make([]int64, 0, len(raw))
		for _, id := range raw {
			ids = append(ids, asInt64(id))
		}
		return ids
	}
	sameGroups := func(a, b []int64) bool {
		if len(a) != len(b) {
			return false
		}
		sorted := func(in []int64) []int64 {
			out := append([]int64(nil), in...)
			sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
			return out
		}
		x, y := sorted(a), sorted(b)
		for i := range x {
			if x[i] != y[i] {
				return false
			}
		}
		return true
	}
	adminGroupsBefore := readAdminGroups("before the probe")
	t.Cleanup(func() {
		if sameGroups(readAdminGroups("during cleanup"), adminGroupsBefore) {
			return
		}
		values := make([]interface{}, 0, len(adminGroupsBefore))
		for _, id := range adminGroupsBefore {
			values = append(values, id)
		}
		_, class := admin(t, "res.users", "write", []interface{}{[]interface{}{adminAdapter.UID}, map[string]interface{}{
			"groups_id": []interface{}{[]interface{}{6, 0, values}},
		}}, nil)
		if class != nil {
			t.Errorf("reference res.users %d groups_id restore refused: %s", adminAdapter.UID, class.Name)
			return
		}
		if restored := readAdminGroups("after the restore"); !sameGroups(restored, adminGroupsBefore) {
			t.Errorf("reference res.users %d groups_id not restored: %v, want %v", adminAdapter.UID, restored, adminGroupsBefore)
		}
	})

	f := &multiCompanyFixture{}
	companyA := mustCreate("res.company", map[string]interface{}{"name": prefix + " CoA"})
	companyB := mustCreate("res.company", map[string]interface{}{"name": prefix + " CoB"})
	userValues := map[string]interface{}{
		"name": prefix + " User", "login": login, "password": password,
		"company_id": companyA, "company_ids": []interface{}{[]interface{}{6, 0, []interface{}{companyA}}},
	}
	userAllValues := map[string]interface{}{
		"name": prefix + " User AB", "login": login + "-ab", "password": password,
		"company_id": companyA, "company_ids": []interface{}{[]interface{}{6, 0, []interface{}{companyA, companyB}}},
	}
	if len(groupIDs) > 0 {
		userValues["groups_id"] = []interface{}{[]interface{}{6, 0, groupIDs}}
		userAllValues["groups_id"] = []interface{}{[]interface{}{6, 0, groupIDs}}
	}
	userID := mustCreate("res.users", userValues)
	userAllID := mustCreate("res.users", userAllValues)
	partnerA := mustCreate("res.partner", map[string]interface{}{"name": prefix + " PA", "company_id": companyA})
	partnerB := mustCreate("res.partner", map[string]interface{}{"name": prefix + " PB", "company_id": companyB})
	shared := mustCreate("res.partner", map[string]interface{}{"name": prefix + " PS"})
	f.companyA, f.companyB, f.partnerA, f.partnerB, f.shared = companyA, companyB, partnerA, partnerB, shared
	f.userID = userID

	t.Cleanup(func() {
		// Deleting a user or company leaves its partner behind; remove those too.
		var extraPartners []interface{}
		collect := func(model string, id int64) {
			rows, _ := admin(t, model, "read", []interface{}{[]interface{}{id}}, map[string]interface{}{"fields": []interface{}{"partner_id"}})
			if list, ok := rows.([]interface{}); ok && len(list) == 1 {
				if pair, ok := list[0].(map[string]interface{})["partner_id"].([]interface{}); ok && len(pair) > 0 {
					extraPartners = append(extraPartners, pair[0])
				}
			}
		}
		collect("res.users", userID)
		collect("res.users", userAllID)
		collect("res.company", companyA)
		collect("res.company", companyB)
		admin(t, "res.partner", "unlink", []interface{}{[]interface{}{partnerA, partnerB, shared}}, nil)
		admin(t, "res.users", "unlink", []interface{}{[]interface{}{userID, userAllID}}, nil)
		admin(t, "res.company", "unlink", []interface{}{[]interface{}{companyA, companyB}}, nil)
		admin(t, "res.partner", "unlink", []interface{}{extraPartners}, nil)
	})

	user := &OdooAdapter{BaseURL: h.odoo.BaseURL, DB: db}
	if _, err := user.Authenticate(h.ctx, login, password); err != nil {
		t.Fatalf("reference login as the restricted user: %v", err)
	}
	userAll := &OdooAdapter{BaseURL: h.odoo.BaseURL, DB: db}
	if _, err := userAll.Authenticate(h.ctx, login+"-ab", password); err != nil {
		t.Fatalf("reference login as the two-company user: %v", err)
	}
	executeOn := func(adapter *OdooAdapter) rpcSession {
		return func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			t.Helper()
			if kwargs == nil {
				kwargs = map[string]interface{}{}
			}
			result, class, err := h.rawJSONRPC(t, strings.TrimRight(adapter.BaseURL, "/")+"/jsonrpc", "", map[string]interface{}{
				"jsonrpc": "2.0", "method": "call", "id": 1,
				"params": map[string]interface{}{
					"service": "object", "method": "execute_kw",
					"args": []interface{}{adapter.DB, adapter.UID, adapter.APIKey, model, method, args, kwargs},
				},
			})
			if err != nil {
				t.Fatalf("reference %s.%s transport failure: %v", model, method, err)
			}
			return result, class
		}
	}
	bindPartner := func(fn rpcSession) func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		return func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			t.Helper()
			return fn(t, "res.partner", method, args, kwargs)
		}
	}
	f.modelCall = executeOn(user)
	f.modelAllowedCall = executeOn(userAll)
	f.modelAdminCall = executeOn(adminAdapter)
	f.call = bindPartner(f.modelCall)
	f.adminCall = bindPartner(f.modelAdminCall)
	f.allowedCall = bindPartner(f.modelAllowedCall)
	return f
}

func newGodoMultiCompanyFixture(t *testing.T, h *diffHarness, prefix, login, password string) *multiCompanyFixture {
	t.Helper()
	admin := func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		t.Helper()
		result, class, err := h.godoExecuteKW(t, model, method, args, kwargs)
		if err != nil {
			t.Fatalf("godo %s.%s transport failure: %v", model, method, err)
		}
		return result, class
	}
	mustCreate := func(model string, values map[string]interface{}) int64 {
		t.Helper()
		result, class := admin(t, model, "create", []interface{}{values}, nil)
		if class != nil {
			t.Fatalf("godo create %s %v: %+v", model, values, class)
		}
		return firstID(result)
	}

	f := &multiCompanyFixture{}
	companyA := mustCreate("res.company", map[string]interface{}{"name": prefix + " CoA"})
	companyB := mustCreate("res.company", map[string]interface{}{"name": prefix + " CoB"})

	// godo has no base.group_user: give the user a group that may use
	// res.partner, as the reference's default internal-user group does, plus the
	// four application models SEC-004b covers.
	groupID := mustCreate("res.groups", map[string]interface{}{"name": prefix + " partner users"})
	var accessIDs []interface{}
	for _, model := range []string{"res.partner", "crm.lead", "sale.order", "project.project", "project.task"} {
		models, class := admin(t, "ir.model", "search", []interface{}{[]interface{}{[]interface{}{"model", "=", model}}}, nil)
		if class != nil || resultLen(models) != 1 {
			t.Fatalf("godo ir.model lookup for %s: %v %+v", model, models, class)
		}
		accessIDs = append(accessIDs, mustCreate("ir.model.access", map[string]interface{}{
			"name": prefix + " " + model + " access", "model_id": firstID(models), "group_id": groupID,
			"perm_read": true, "perm_write": true, "perm_create": true, "perm_unlink": true,
		}))
	}
	userID := mustCreate("res.users", map[string]interface{}{
		"name": prefix + " User", "login": login, "password": password, "active": true,
		"company_id": companyA, "groups_id": []interface{}{[]interface{}{6, 0, []interface{}{groupID}}},
	})
	// godo keeps memberships outside res.users (there is no company_ids field).
	if err := h.godo.ModelRequest(h.ctx, http.MethodPut, fmt.Sprintf("/api/v1/user-memberships/user/%d", userID),
		map[string]interface{}{"company_ids": []int64{companyA}}, nil); err != nil {
		t.Fatalf("godo set memberships: %v", err)
	}
	userAllID := mustCreate("res.users", map[string]interface{}{
		"name": prefix + " User AB", "login": login + "-ab", "password": password, "active": true,
		"company_id": companyA, "groups_id": []interface{}{[]interface{}{6, 0, []interface{}{groupID}}},
	})
	if err := h.godo.ModelRequest(h.ctx, http.MethodPut, fmt.Sprintf("/api/v1/user-memberships/user/%d", userAllID),
		map[string]interface{}{"company_ids": []int64{companyA, companyB}}, nil); err != nil {
		t.Fatalf("godo set two-company memberships: %v", err)
	}
	partnerA := mustCreate("res.partner", map[string]interface{}{"name": prefix + " PA", "company_id": companyA})
	partnerB := mustCreate("res.partner", map[string]interface{}{"name": prefix + " PB", "company_id": companyB})
	shared := mustCreate("res.partner", map[string]interface{}{"name": prefix + " PS"})
	f.companyA, f.companyB, f.partnerA, f.partnerB, f.shared = companyA, companyB, partnerA, partnerB, shared
	f.userID = userID

	t.Cleanup(func() {
		// godo's res.users unlink leaves the user's partner behind (the
		// reference's removes it), so collect those partners first and delete
		// them last: without this every run leaks two ZQ7 partners that later
		// searches over res.partner can match. The lookup goes through the
		// user's display name, which the create derived from "name", because the
		// partner_id read is not the same shape on every path.
		var userPartners []interface{}
		rows, class := admin(t, "res.partner", "search_read", []interface{}{
			[]interface{}{[]interface{}{"name", "in", []interface{}{prefix + " User", prefix + " User AB"}}},
		}, map[string]interface{}{"fields": []interface{}{"name"}})
		if class != nil {
			t.Logf("cleanup: searching the fixture users' partners: %s: %s", class.Name, class.Message)
		} else if list, ok := rows.([]interface{}); ok {
			for _, row := range list {
				if record, ok := row.(map[string]interface{}); ok {
					userPartners = append(userPartners, record["id"])
				}
			}
		}
		admin(t, "res.partner", "unlink", []interface{}{[]interface{}{partnerA, partnerB, shared}}, nil)
		admin(t, "res.users", "unlink", []interface{}{[]interface{}{userID, userAllID}}, nil)
		admin(t, "ir.model.access", "unlink", []interface{}{[]interface{}{accessIDs}}, nil)
		admin(t, "res.groups", "unlink", []interface{}{[]interface{}{groupID}}, nil)
		admin(t, "res.company", "unlink", []interface{}{[]interface{}{companyA, companyB}}, nil)
		if len(userPartners) > 0 {
			// One flat id list: a nested list is rejected with "-32000 record ID
			// must be numeric" and silently leaves the partners behind.
			if _, unlinkClass := admin(t, "res.partner", "unlink", []interface{}{userPartners}, nil); unlinkClass != nil {
				t.Logf("cleanup: unlinking the fixture users' partners %v: %s: %s", userPartners, unlinkClass.Name, unlinkClass.Message)
			}
		}
	})

	user := &GodoAdapter{BaseURL: h.godo.BaseURL}
	if _, err := user.Login(h.ctx, login, password); err != nil {
		t.Fatalf("godo login as the restricted user: %v", err)
	}
	userAll := &GodoAdapter{BaseURL: h.godo.BaseURL}
	if _, err := userAll.Login(h.ctx, login+"-ab", password); err != nil {
		t.Fatalf("godo login as the two-company user: %v", err)
	}
	execute := func(adapter *GodoAdapter, query string) rpcSession {
		return func(t *testing.T, model, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			t.Helper()
			if kwargs == nil {
				kwargs = map[string]interface{}{}
			}
			result, class, err := h.rawJSONRPC(t, adapter.BaseURL+"/jsonrpc"+query, adapter.Token, map[string]interface{}{
				"jsonrpc": "2.0", "method": "call", "id": 1,
				"params": map[string]interface{}{
					"service": "object", "method": "execute_kw",
					"args": []interface{}{"godo", 2, "session", model, method, args, kwargs},
				},
			})
			if err != nil {
				t.Fatalf("godo %s.%s transport failure: %v", model, method, err)
			}
			return result, class
		}
	}
	bindPartner := func(fn rpcSession) func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
		return func(t *testing.T, method string, args []interface{}, kwargs map[string]interface{}) (interface{}, *rpcErrorClass) {
			t.Helper()
			return fn(t, "res.partner", method, args, kwargs)
		}
	}
	f.modelCall = execute(user, "")
	// The two-company user's default company is A; a JSON-RPC context can widen
	// or narrow the read scope via allowed_company_ids (SEC-004).
	f.modelAllowedCall = execute(userAll, "")
	// A godo superuser is scoped to one company at a time, chosen with the
	// company_id query parameter; the seeding and cleanup run unscoped.
	f.modelAdminCall = execute(h.godo, "")
	f.call = bindPartner(f.modelCall)
	f.allowedCall = bindPartner(f.modelAllowedCall)
	// The admin checks look at company B's record.
	f.adminCall = bindPartner(execute(h.godo, fmt.Sprintf("?company_id=%d", companyB)))
	return f
}

func requireNoRPCError(t *testing.T, godoErr, refErr *rpcErrorClass) {
	t.Helper()
	if godoErr != nil || refErr != nil {
		t.Fatalf("expected both calls to succeed, got godo=%+v reference=%+v", godoErr, refErr)
	}
}

// sortedNames projects read rows to their sorted names; ids differ between
// the systems and are never compared.
func sortedNames(rows interface{}) []interface{} {
	list, _ := rows.([]interface{})
	names := make([]string, 0, len(list))
	for _, row := range list {
		if record, ok := row.(map[string]interface{}); ok {
			names = append(names, fmt.Sprint(record["name"]))
		}
	}
	sort.Strings(names)
	out := make([]interface{}, len(names))
	for i, name := range names {
		out[i] = name
	}
	return out
}

// namesEqual reports whether the read rows project to exactly the wanted names,
// ignoring order.
func namesEqual(rows interface{}, want ...string) bool {
	got := sortedNames(rows)
	if len(got) != len(want) {
		return false
	}
	sorted := append([]string(nil), want...)
	sort.Strings(sorted)
	for i := range sorted {
		if got[i] != sorted[i] {
			return false
		}
	}
	return true
}

// requireIDs fails when a row lacks its id; the reference always returns it.
func requireIDs(t *testing.T, label string, rows interface{}) {
	t.Helper()
	list, _ := rows.([]interface{})
	for _, row := range list {
		if record, ok := row.(map[string]interface{}); ok {
			if _, has := record["id"]; !has {
				t.Errorf("%s returned a row without its id: %v", label, record)
			}
		}
	}
}
