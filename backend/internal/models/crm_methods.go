package models

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/jackc/pgx/v5"
)

// CRM lead conversion. This is the narrow godo counterpart of two reference
// entry points:
//
//   - crm.lead.convert_opportunity (crm/models/crm_lead.py), the model method
//     that flips type to 'opportunity', links (or clears) the customer, and
//     assigns the first team stage when none is set. The reference wizard
//     crm.lead2opportunity.partner adds one thing on top: when the lead has no
//     customer it creates one (crm.lead._create_customer) and links it.
//   - sale_crm's crm.lead.action_new_quotation, which returns the "new
//     quotation" window action carrying the opportunity's defaults so the
//     created sale.order points back at the opportunity's partner.
//
// Only the fields godo models are touched; the omitted reference fields are
// recorded as gaps in the APP-CRM-001 ledger row rather than silently invented.

const (
	crmLeadModel       = "crm.lead"
	crmLeadTable       = "crm_lead"
	crmLostReasonModel = "crm.lost.reason"
	crmStageTable      = "crm_stage"
	crmPartnerModel    = "res.partner"
	crmPartnerTable    = "res_partner"
	quotationModel     = "sale.order"
	quotationViewMode  = "form,list,graph" // the reference action's view_mode
)

// registerCRMMethods wires the crm.lead conversion methods into the model
// method registry. It is a no-op when the CRM module is not loaded.
func registerCRMMethods(dbPool *db.Pool, reg *registry.Registry) {
	if !reg.Exists(crmLeadModel) {
		return
	}
	methodRegistry := registry.GetMethodRegistry()
	methodRegistry.Register(crmLeadModel, "convert_opportunity", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		return convertOpportunities(ctx, poolFor(ctx, dbPool), reg, ids, args, kwargs)
	})
	methodRegistry.Register(crmLeadModel, "action_new_quotation", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		return newQuotationAction(ctx, poolFor(ctx, dbPool), reg, ids)
	})
	methodRegistry.Register(crmLeadModel, "action_set_lost", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		return setLostLeads(ctx, poolFor(ctx, dbPool), reg, ids, kwargs)
	})
	methodRegistry.Register(crmLeadModel, "action_set_won", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		return setWonLeads(ctx, poolFor(ctx, dbPool), reg, ids)
	})

	// crm.lost.reason methods: action_lost_leads returns the window action over
	// the reason's leads, and leads_count is a non-stored compute.
	reason, ok := reg.Get(crmLostReasonModel)
	if !ok {
		return
	}
	methodRegistry.Register(crmLostReasonModel, "action_lost_leads", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		return lostReasonLeadsAction(ids), nil
	})
	if _, ok := reason.Fields()["leads_count"]; !ok {
		return
	}
	if err := computed.RegisterComputedField(reason, "leads_count", "_compute_leads_count", nil,
		func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
			return lostReasonLeadsCount(ctx, poolFor(ctx, dbPool), recordID)
		}); err != nil {
		panic(err)
	}
}

// crmLeadConversion holds the lead columns the conversion reads. partnerID,
// stageID and teamID are 0 when the column is NULL.
type crmLeadConversion struct {
	id          int64
	name        string
	active      bool
	probability float64
	partnerID   int64
	stageID     int64
	teamID      int64
	userID      int64
	contactName string
	emailFrom   string
	phone       string
	companyID   int64
}

// readCRMLeadConversion loads the conversion inputs for one lead.
func readCRMLeadConversion(ctx context.Context, pool *db.Pool, id int64) (crmLeadConversion, error) {
	lead := crmLeadConversion{id: id}
	err := pool.QueryRow(ctx, `
		SELECT COALESCE(name, ''), COALESCE(active, true),
		       COALESCE(probability, 0)::float8,
		       COALESCE(partner_id, 0), COALESCE(stage_id, 0), COALESCE(team_id, 0),
		       COALESCE(user_id, 0),
		       COALESCE(contact_name, ''), COALESCE(email_from, ''), COALESCE(phone, ''),
		       COALESCE(company_id, 0)
		FROM `+crmLeadTable+` WHERE id = $1`, id).Scan(
		&lead.name, &lead.active, &lead.probability,
		&lead.partnerID, &lead.stageID, &lead.teamID, &lead.userID,
		&lead.contactName, &lead.emailFrom, &lead.phone, &lead.companyID,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return lead, fmt.Errorf("crm.lead record %d does not exist", id)
		}
		return lead, fmt.Errorf("read crm.lead %d: %w", id, err)
	}
	return lead, nil
}

// crmPartnerArgument reads convert_opportunity's first positional argument
// (the customer) and reports whether the caller supplied one at all. A
// supplied falsy value means "clear the customer", exactly like the
// reference's `customer = partner if partner else self.env['res.partner']`.
func crmPartnerArgument(args []interface{}, kwargs map[string]interface{}) (int64, bool) {
	var raw interface{}
	if len(args) > 0 {
		raw, _ = args[0], true
	} else if kwargs != nil {
		if value, ok := kwargs["partner_id"]; ok {
			raw = value
		} else if value, ok := kwargs["partner"]; ok {
			raw = value
		} else {
			return 0, false
		}
	} else {
		return 0, false
	}
	if raw == nil || raw == false {
		return 0, true
	}
	switch typed := raw.(type) {
	case int:
		return int64(typed), true
	case int64:
		return typed, true
	case float64:
		return int64(typed), true
	default:
		return 0, true
	}
}

// crmCustomerName mirrors crm.lead._create_customer's name choice: prefer the
// contact name, then the local part of the lead's email, then the lead title.
// The reference also prefers partner_name (a company name); godo does not
// model that field yet.
func crmCustomerName(contactName, emailFrom, leadName string) string {
	if name := strings.TrimSpace(contactName); name != "" {
		return name
	}
	if email := strings.TrimSpace(emailFrom); email != "" {
		if at := strings.Index(email, "@"); at > 0 {
			return email[:at]
		}
		return email
	}
	return leadName
}

// createPartnerFromLead is the core of the reference's _create_customer for a
// lead: a non-company partner named after the lead, carrying the lead's email
// and phone. Fields the reference would also copy (street, country, title and
// friends) have no godo column on the partner, so they are left out.
func createPartnerFromLead(ctx context.Context, pool *db.Pool, reg *registry.Registry, lead crmLeadConversion) (int64, error) {
	values := map[string]interface{}{
		"name":       crmCustomerName(lead.contactName, lead.emailFrom, lead.name),
		"is_company": false,
	}
	if strings.TrimSpace(lead.emailFrom) != "" {
		values["email"] = strings.TrimSpace(lead.emailFrom)
	}
	if strings.TrimSpace(lead.phone) != "" {
		values["phone"] = strings.TrimSpace(lead.phone)
	}
	partnerID, err := operations.Create(ctx, pool, reg, nil, nil, crmPartnerModel, crmPartnerTable, values)
	if err != nil {
		return 0, fmt.Errorf("create customer for lead %d: %w", lead.id, err)
	}
	return partnerID, nil
}

// crmFirstStageID mirrors crm.lead._stage_find for a lead without a stage:
// the first stage by sequence, preferring a stage bound to the lead's team and
// falling back to the shared (team-less) stages. Returns 0 when no stage is
// configured.
func crmFirstStageID(ctx context.Context, pool *db.Pool, teamID int64) (int64, error) {
	query := `SELECT id FROM ` + crmStageTable + ` WHERE team_id IS NULL ORDER BY sequence, id LIMIT 1`
	args := []interface{}{}
	if teamID > 0 {
		query = `SELECT id FROM ` + crmStageTable + ` WHERE team_id = $1 OR team_id IS NULL ORDER BY sequence, id LIMIT 1`
		args = append(args, teamID)
	}
	var stageID int64
	err := pool.QueryRow(ctx, query, args...).Scan(&stageID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("find stage for team %d: %w", teamID, err)
	}
	return stageID, nil
}

// convertOneLead applies the reference's convert_opportunity to a single lead.
func convertOneLead(ctx context.Context, pool *db.Pool, reg *registry.Registry, id, partnerID int64, partnerProvided bool) error {
	lead, err := readCRMLeadConversion(ctx, pool, id)
	if err != nil {
		return err
	}
	// The reference skips archived leads and leads already at 100%.
	if !lead.active || lead.probability == 100 {
		return nil
	}

	values := map[string]interface{}{"type": "opportunity"}

	// Resolve the customer exactly as the reference does when a partner is
	// passed, and as the wizard does when none is: link the given partner,
	// clear it, or create one from the lead's own details.
	targetPartner := lead.partnerID
	switch {
	case partnerProvided:
		targetPartner = partnerID
	case lead.partnerID == 0:
		created, err := createPartnerFromLead(ctx, pool, reg, lead)
		if err != nil {
			return err
		}
		targetPartner = created
	}
	if targetPartner != lead.partnerID {
		if targetPartner > 0 {
			values["partner_id"] = targetPartner
		} else {
			values["partner_id"] = nil
		}
	}

	if lead.stageID == 0 {
		stageID, err := crmFirstStageID(ctx, pool, lead.teamID)
		if err != nil {
			return err
		}
		if stageID > 0 {
			values["stage_id"] = stageID
		}
	}

	if err := operations.Write(ctx, pool, reg, nil, nil, crmLeadModel, crmLeadTable, []int64{id}, values); err != nil {
		return fmt.Errorf("convert lead %d: %w", id, err)
	}
	return nil
}

// convertOpportunities is the convert_opportunity handler.
func convertOpportunities(ctx context.Context, pool *db.Pool, reg *registry.Registry, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("convert_opportunity requires at least one lead id")
	}
	partnerID, partnerProvided := crmPartnerArgument(args, kwargs)
	for _, id := range ids {
		if err := convertOneLead(ctx, pool, reg, id, partnerID, partnerProvided); err != nil {
			return nil, err
		}
	}
	return true, nil
}

// newQuotationAction mirrors sale_crm's crm.lead.action_new_quotation: it
// returns the window action that opens a new quotation pre-filled from the
// opportunity. godo's sale.order shares partner_id, company_id, user_id,
// opportunity_id and origin with the reference's context, so those defaults are
// returned; team_id, campaign_id, medium_id, source_id and tag_ids still have
// no sale.order column (and the reference's search_default_opportunity_id names
// a search filter godo does not model).
func newQuotationAction(ctx context.Context, pool *db.Pool, reg *registry.Registry, ids []int64) (interface{}, error) {
	if len(ids) != 1 {
		return nil, fmt.Errorf("action_new_quotation expects exactly one opportunity")
	}
	lead, err := readCRMLeadConversion(ctx, pool, ids[0])
	if err != nil {
		return nil, err
	}
	companyID := lead.companyID
	if companyID == 0 {
		if defaultCompany, err := defaultCompanyID(ctx, pool); err == nil {
			companyID = defaultCompany
		}
	}
	contextValues := newQuotationContext(lead, companyID)
	return map[string]interface{}{
		"type":      "ir.actions.act_window",
		"name":      "New Quotation",
		"res_model": quotationModel,
		"view_mode": quotationViewMode,
		"target":    "current",
		"context":   contextValues,
	}, nil
}

// newQuotationContext builds the default_* keys sale_crm's quotation form
// applies. It records where the quotation came from: opportunity_id links back
// to the lead and origin carries the opportunity's name.
func newQuotationContext(lead crmLeadConversion, companyID int64) map[string]interface{} {
	context := map[string]interface{}{
		"default_partner_id":     lead.partnerID,
		"default_company_id":     companyID,
		"default_opportunity_id": lead.id,
		"default_origin":         lead.name,
	}
	// The reference's action carries self.user_id as default_user_id because its
	// crm.lead defaults the salesperson to the current user on create. godo's
	// lead user_id has no such default, so an unset one is left out rather than
	// sent as 0, which is not a res.users id and would violate sale.order's
	// user_id foreign key.
	if lead.userID != 0 {
		context["default_user_id"] = lead.userID
	}
	return context
}

// defaultCompanyID returns godo's single active company, standing in for the
// reference's env.company.
func defaultCompanyID(ctx context.Context, pool *db.Pool) (int64, error) {
	var companyID int64
	err := pool.QueryRow(ctx, `SELECT id FROM res_company ORDER BY id LIMIT 1`).Scan(&companyID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, err
	}
	return companyID, nil
}

// setLostLeads mirrors crm.lead.action_set_lost. The reference calls
// action_archive, whose base toggle_active archives only the currently active
// records, and crm's toggle_active override writes probability 0 on the records
// it archives; the keyword arguments are then written on top of every record in
// self. The method returns None (base toggle_active has no return value), so
// godo answers a nil result.
//
// Measured on the pinned reference before implementing: a lead with
// probability 25 and lost_reason_id False moved to active=false,
// probability=0, lost_reason_id=[reason, name] after
// action_set_lost(lost_reason_id=reason), and re-calling it on the already
// archived lead changed neither active nor probability.
func setLostLeads(ctx context.Context, pool *db.Pool, reg *registry.Registry, ids []int64, additional map[string]interface{}) (interface{}, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("action_set_lost requires at least one lead")
	}
	activeIDs, err := activeCRMLeadIDs(ctx, pool, ids)
	if err != nil {
		return nil, err
	}
	if len(activeIDs) > 0 {
		values := map[string]interface{}{"active": false, "probability": float64(0)}
		if err := operations.Write(ctx, pool, reg, nil, nil, crmLeadModel, crmLeadTable, activeIDs, values); err != nil {
			return nil, fmt.Errorf("archive lost leads: %w", err)
		}
	}
	if len(additional) > 0 {
		if err := operations.Write(ctx, pool, reg, nil, nil, crmLeadModel, crmLeadTable, ids, additional); err != nil {
			return nil, fmt.Errorf("write lost-lead values: %w", err)
		}
	}
	return nil, nil
}

// activeCRMLeadIDs returns the subset of ids whose active column is true, the
// records action_archive would toggle.
func activeCRMLeadIDs(ctx context.Context, pool *db.Pool, ids []int64) ([]int64, error) {
	rows, err := pool.Query(ctx, `SELECT id FROM `+crmLeadTable+` WHERE id = ANY($1) AND COALESCE(active, true) ORDER BY id`, ids)
	if err != nil {
		return nil, fmt.Errorf("read active crm.lead: %w", err)
	}
	defer rows.Close()
	var active []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		active = append(active, id)
	}
	return active, rows.Err()
}

// setWonLeads mirrors crm.lead.action_set_won. The reference first unarchives
// any archived record (action_unarchive clears lost_reason_id), finds the won
// stage with _stage_find(is_won=True), then writes stage_id and probability
// 100. Its write override stamps date_closed whenever probability reaches 100,
// except when the lead moves from one won stage to another (the stage_is_won
// branch pops date_closed). It returns True, including for an empty recordset.
//
// Measured on the pinned reference before implementing:
//   - a fresh lead (New) becomes stage [Won], probability 100, active true and
//     date_closed now;
//   - re-calling it on a lead already in the won stage restamps date_closed;
//   - an archived lead is restored (active true), its lost_reason_id cleared,
//     and moved to the won stage at probability 100;
//   - with two won stages it picks the first by sequence above the lead's
//     current stage, not the team's; a lead already in a won stage moves to the
//     next one without restamping date_closed.
func setWonLeads(ctx context.Context, pool *db.Pool, reg *registry.Registry, ids []int64) (interface{}, error) {
	for _, id := range ids {
		if err := setOneWonLead(ctx, pool, reg, id); err != nil {
			return nil, err
		}
	}
	return true, nil
}

// setOneWonLead applies action_set_won to a single lead.
func setOneWonLead(ctx context.Context, pool *db.Pool, reg *registry.Registry, id int64) error {
	var teamID, stageID int64
	var active bool
	err := pool.QueryRow(ctx, `
		SELECT COALESCE(team_id, 0), COALESCE(stage_id, 0), COALESCE(active, true)
		FROM `+crmLeadTable+` WHERE id = $1`, id).Scan(&teamID, &stageID, &active)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("crm.lead record %d does not exist", id)
		}
		return fmt.Errorf("read crm.lead %d: %w", id, err)
	}

	currentSeq := int64(0)
	currentWon := false
	if stageID != 0 {
		if err := pool.QueryRow(ctx, `SELECT COALESCE(sequence, 0), COALESCE(is_won, false) FROM `+crmStageTable+` WHERE id = $1`, stageID).Scan(&currentSeq, &currentWon); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("read current crm.stage %d: %w", stageID, err)
		}
	}

	wonStageID, err := crmWonStageID(ctx, pool, teamID, currentSeq)
	if err != nil {
		return err
	}

	values := map[string]interface{}{"probability": float64(100)}
	if wonStageID > 0 {
		values["stage_id"] = wonStageID
	} else {
		values["stage_id"] = nil
	}
	if !active {
		values["active"] = true
		values["lost_reason_id"] = nil
	}
	// The reference only keeps the existing date_closed when the lead moves
	// from one won stage to a different one; every other path stamps it now.
	// date_closed is readonly in the registry (as it is in the reference's
	// fields_get), so operations.Write would drop it; the reference sets it
	// inside its own write override, so stamp the column directly afterwards.
	stampDateClosed := !(currentWon && wonStageID > 0 && wonStageID != stageID)

	if err := operations.Write(ctx, pool, reg, nil, nil, crmLeadModel, crmLeadTable, []int64{id}, values); err != nil {
		return fmt.Errorf("set lead %d won: %w", id, err)
	}
	if stampDateClosed {
		now := time.Now().UTC()
		if _, err := pool.Exec(ctx, `UPDATE `+crmLeadTable+` SET date_closed = $1, write_date = $1 WHERE id = $2`, now, id); err != nil {
			return fmt.Errorf("stamp lead %d date_closed: %w", id, err)
		}
	}
	return nil
}

// crmWonStageID mirrors crm.lead._stage_find(is_won=True): the won stages bound
// to the lead's team or shared, ordered by sequence and id. It returns the
// first stage with a sequence above the lead's current one, falling back to the
// last, and 0 when no won stage is configured.
func crmWonStageID(ctx context.Context, pool *db.Pool, teamID, currentSeq int64) (int64, error) {
	rows, err := pool.Query(ctx, `
		SELECT id, COALESCE(sequence, 0)
		FROM `+crmStageTable+`
		WHERE COALESCE(is_won, false) AND (team_id IS NULL OR $1 = 0 OR team_id = $1)
		ORDER BY sequence, id`, teamID)
	if err != nil {
		return 0, fmt.Errorf("find won stage for team %d: %w", teamID, err)
	}
	defer rows.Close()
	var ids []int64
	var seqs []int64
	for rows.Next() {
		var stageID, seq int64
		if err := rows.Scan(&stageID, &seq); err != nil {
			return 0, err
		}
		ids = append(ids, stageID)
		seqs = append(seqs, seq)
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	if len(ids) == 0 {
		return 0, nil
	}
	for i, seq := range seqs {
		if seq > currentSeq {
			return ids[i], nil
		}
	}
	return ids[len(ids)-1], nil
}

// lostReasonLeadsAction mirrors crm.lost.reason.action_lost_leads: a window
// action over crm.lead whose domain lists the leads pointing at any of the
// reason's own ids, with create disabled and active_test off so archived leads
// are included. Measured on the pinned reference: the domain carries the
// recordset's ids in the order given (even for a reason with no leads, where it
// is a one-element list), and context is exactly {create: False,
// active_test: False}.
func lostReasonLeadsAction(ids []int64) map[string]interface{} {
	idList := make([]int64, 0, len(ids))
	idList = append(idList, ids...)
	return map[string]interface{}{
		"type":      "ir.actions.act_window",
		"name":      "Leads",
		"res_model": crmLeadModel,
		"view_mode": "list,form",
		"domain":    []interface{}{[]interface{}{"lost_reason_id", "in", idList}},
		"context":   map[string]interface{}{"create": false, "active_test": false},
	}
}

// lostReasonLeadsCount counts every lead pointing at the reason. The reference
// computes it with active_test=False, so archived leads are included.
func lostReasonLeadsCount(ctx context.Context, pool *db.Pool, reasonID int64) (interface{}, error) {
	var count int64
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM `+crmLeadTable+` WHERE lost_reason_id = $1`, reasonID).Scan(&count); err != nil {
		return nil, fmt.Errorf("count leads for lost reason %d: %w", reasonID, err)
	}
	return count, nil
}
