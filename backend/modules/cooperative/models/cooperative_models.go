package models

import (
	"github.com/buya-v/godo/internal/orm/registry"
)

func init() {
	reg := registry.GetRegistry()

	// ==========================================================================
	// coop.cooperative - Main Cooperative Entity
	// ==========================================================================
	cooperativeFields := map[string]*registry.Field{
		"id":                    registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"name":                  registry.NewField("name", "char", "Name", true, false, false, "", "", "Cooperative name", "", nil),
		"registration_number":   registry.NewField("registration_number", "char", "Registration Number", false, false, false, "", "", "Official registration number", "", nil),
		"type":                  registry.NewField("type", "selection", "Type", true, false, false, "", "", "primary=Primary Cooperative,joint=Joint Cooperative", "", nil),
		"date_established":      registry.NewField("date_established", "date", "Date Established", false, false, false, "", "", "Founding date", "", nil),
		"address":               registry.NewField("address", "text", "Address", false, false, false, "", "", "Physical address", "", nil),
		"phone":                 registry.NewField("phone", "char", "Phone", false, false, false, "", "", "Contact phone number", "", nil),
		"email":                 registry.NewField("email", "char", "Email", false, false, false, "", "", "Contact email", "", nil),
		"website":               registry.NewField("website", "char", "Website", false, false, false, "", "", "Website URL", "", nil),
		"active":                registry.NewField("active", "boolean", "Active", false, false, false, "", "", "Is cooperative active", "", nil),
		"parent_cooperative_id": registry.NewField("parent_cooperative_id", "many2one", "Parent Cooperative", false, false, false, "coop.cooperative", "", "Parent cooperative for Joint membership", "", nil),
		"child_cooperative_ids": registry.NewField("child_cooperative_ids", "one2many", "Member Cooperatives", false, false, false, "coop.cooperative,parent_cooperative_id", "", "Child cooperatives (members if Joint type)", "", nil),
		"member_ids":            registry.NewField("member_ids", "one2many", "Members", false, false, false, "coop.member,cooperative_id", "", "Membership records", "", nil),
		"total_members":         registry.NewField("total_members", "integer", "Total Members", false, true, false, "", "", "Count of active members", "_compute_total_members", []string{"member_ids"}),
		"manager_id":            registry.NewField("manager_id", "many2one", "Manager", false, false, false, "res.users", "", "Primary manager", "", nil),
	}
	reg.Register(registry.NewModel("coop.cooperative", "coop_cooperative", "Cooperatives", "", cooperativeFields))

	// ==========================================================================
	// coop.member - Membership Records
	// ==========================================================================
	memberFields := map[string]*registry.Field{
		"id":                    registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"cooperative_id":        registry.NewField("cooperative_id", "many2one", "Cooperative", true, false, false, "coop.cooperative", "", "Parent cooperative", "", nil),
		"partner_id":            registry.NewField("partner_id", "many2one", "Individual Member", false, false, false, "res.partner", "", "Individual member (res.partner)", "", nil),
		"member_cooperative_id": registry.NewField("member_cooperative_id", "many2one", "Cooperative Member", false, false, false, "coop.cooperative", "", "Cooperative member (for Joint type)", "", nil),
		"member_type":           registry.NewField("member_type", "selection", "Member Type", true, false, false, "", "", "individual=Individual,cooperative=Cooperative", "", nil),
		"role":                  registry.NewField("role", "selection", "Role", true, false, false, "", "", "manager=Manager,officer=Officer,member=Member", "", nil),
		"membership_number":     registry.NewField("membership_number", "char", "Membership Number", false, true, false, "", "", "Auto-generated unique ID", "", nil),
		"date_applied":          registry.NewField("date_applied", "date", "Date Applied", false, false, false, "", "", "Application date", "", nil),
		"date_joined":           registry.NewField("date_joined", "date", "Date Joined", false, false, false, "", "", "Approval/join date", "", nil),
		"date_left":             registry.NewField("date_left", "date", "Date Left", false, false, false, "", "", "Exit date", "", nil),
		"state":                 registry.NewField("state", "selection", "Status", true, false, false, "", "", "draft=Draft,pending=Pending,approved=Approved,active=Active,suspended=Suspended,rejected=Rejected,terminated=Terminated", "", nil),
		"exit_reason":           registry.NewField("exit_reason", "text", "Exit Reason", false, false, false, "", "", "Reason for leaving", "", nil),
		"notes":                 registry.NewField("notes", "text", "Notes", false, false, false, "", "", "Internal notes", "", nil),
	}
	reg.Register(registry.NewModel("coop.member", "coop_member", "Members", "", memberFields))

	// ==========================================================================
	// coop.meeting - Meeting Management
	// ==========================================================================
	meetingFields := map[string]*registry.Field{
		"id":             registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"cooperative_id": registry.NewField("cooperative_id", "many2one", "Cooperative", true, false, false, "coop.cooperative", "", "Parent cooperative", "", nil),
		"name":           registry.NewField("name", "char", "Meeting Title", true, false, false, "", "", "Meeting title", "", nil),
		"meeting_type":   registry.NewField("meeting_type", "selection", "Meeting Type", true, false, false, "", "", "agm=Annual General Meeting,board=Board Meeting,committee=Committee Meeting,special=Special Meeting", "", nil),
		"date":           registry.NewField("date", "datetime", "Date & Time", true, false, false, "", "", "Meeting date and time", "", nil),
		"location":       registry.NewField("location", "char", "Location", false, false, false, "", "", "Meeting venue", "", nil),
		"state":          registry.NewField("state", "selection", "Status", true, false, false, "", "", "draft=Draft,scheduled=Scheduled,in_progress=In Progress,completed=Completed,cancelled=Cancelled", "", nil),
		"agenda":         registry.NewField("agenda", "text", "Agenda", false, false, false, "", "", "Meeting agenda", "", nil),
		"minutes":        registry.NewField("minutes", "text", "Minutes", false, false, false, "", "", "Meeting minutes", "", nil),
		"attendee_ids":   registry.NewField("attendee_ids", "many2many", "Attendees", false, false, false, "coop.member", "", "Meeting attendees", "", nil).SetRelationTable("coop_meeting_coop_member_attendee_ids_rel", "meeting_id", "member_id"),
		"resolution_ids": registry.NewField("resolution_ids", "one2many", "Resolutions", false, false, false, "coop.resolution,meeting_id", "", "Meeting resolutions", "", nil),
	}
	reg.Register(registry.NewModel("coop.meeting", "coop_meeting", "Meetings", "", meetingFields))

	// ==========================================================================
	// coop.resolution - Meeting Resolutions
	// ==========================================================================
	resolutionFields := map[string]*registry.Field{
		"id":              registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"meeting_id":      registry.NewField("meeting_id", "many2one", "Meeting", true, false, false, "coop.meeting", "", "Parent meeting", "", nil),
		"name":            registry.NewField("name", "char", "Resolution Title", true, false, false, "", "", "Resolution title", "", nil),
		"description":     registry.NewField("description", "text", "Description", false, false, false, "", "", "Full resolution text", "", nil),
		"resolution_type": registry.NewField("resolution_type", "selection", "Type", true, false, false, "", "", "ordinary=Ordinary,special=Special", "", nil),
		"votes_for":       registry.NewField("votes_for", "integer", "Votes For", false, false, false, "", "", "Votes in favor", "", nil),
		"votes_against":   registry.NewField("votes_against", "integer", "Votes Against", false, false, false, "", "", "Votes against", "", nil),
		"votes_abstain":   registry.NewField("votes_abstain", "integer", "Abstentions", false, false, false, "", "", "Abstentions", "", nil),
		"state":           registry.NewField("state", "selection", "Status", true, false, false, "", "", "draft=Draft,proposed=Proposed,passed=Passed,rejected=Rejected", "", nil),
	}
	reg.Register(registry.NewModel("coop.resolution", "coop_resolution", "Resolutions", "", resolutionFields))

	// ==========================================================================
	// coop.position - Governance Positions
	// ==========================================================================
	positionFields := map[string]*registry.Field{
		"id":             registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"cooperative_id": registry.NewField("cooperative_id", "many2one", "Cooperative", true, false, false, "coop.cooperative", "", "Parent cooperative", "", nil),
		"name":           registry.NewField("name", "char", "Position Title", true, false, false, "", "", "Position title (e.g., Chairperson, Treasurer)", "", nil),
		"position_type":  registry.NewField("position_type", "selection", "Position Type", true, false, false, "", "", "elected=Elected,appointed=Appointed", "", nil),
		"term_months":    registry.NewField("term_months", "integer", "Term (Months)", false, false, false, "", "", "Term duration in months", "", nil),
		"max_terms":      registry.NewField("max_terms", "integer", "Max Terms", false, false, false, "", "", "Maximum consecutive terms (0 = unlimited)", "", nil),
		"active":         registry.NewField("active", "boolean", "Active", false, false, false, "", "", "Position is active", "", nil),
	}
	reg.Register(registry.NewModel("coop.position", "coop_position", "Positions", "", positionFields))

	// ==========================================================================
	// coop.election - Elections
	// ==========================================================================
	electionFields := map[string]*registry.Field{
		"id":             registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"cooperative_id": registry.NewField("cooperative_id", "many2one", "Cooperative", true, false, false, "coop.cooperative", "", "Parent cooperative", "", nil),
		"position_id":    registry.NewField("position_id", "many2one", "Position", true, false, false, "coop.position", "", "Position being elected", "", nil),
		"meeting_id":     registry.NewField("meeting_id", "many2one", "Meeting", false, false, false, "coop.meeting", "", "Election meeting", "", nil),
		"date":           registry.NewField("date", "date", "Election Date", true, false, false, "", "", "Election date", "", nil),
		"state":          registry.NewField("state", "selection", "Status", true, false, false, "", "", "draft=Draft,nominations=Nominations Open,voting=Voting,completed=Completed,cancelled=Cancelled", "", nil),
		"winner_id":      registry.NewField("winner_id", "many2one", "Winner", false, false, false, "coop.member", "", "Elected member", "", nil),
		"candidate_ids":  registry.NewField("candidate_ids", "many2many", "Candidates", false, false, false, "coop.member", "", "Nominated candidates", "", nil).SetRelationTable("coop_election_coop_member_candidate_ids_rel", "election_id", "member_id"),
	}
	reg.Register(registry.NewModel("coop.election", "coop_election", "Elections", "", electionFields))

	// ==========================================================================
	// coop.document - Document Management
	// ==========================================================================
	documentFields := map[string]*registry.Field{
		"id":             registry.NewField("id", "integer", "ID", false, true, false, "", "", "", "", nil),
		"cooperative_id": registry.NewField("cooperative_id", "many2one", "Cooperative", true, false, false, "coop.cooperative", "", "Parent cooperative", "", nil),
		"name":           registry.NewField("name", "char", "Document Name", true, false, false, "", "", "Document name", "", nil),
		"document_type":  registry.NewField("document_type", "selection", "Document Type", true, false, false, "", "", "bylaw=Bylaw,policy=Policy,certificate=Certificate,minutes=Minutes,report=Report,other=Other", "", nil),
		"file":           registry.NewField("file", "binary", "File", false, false, false, "", "", "Document file", "", nil),
		"filename":       registry.NewField("filename", "char", "Filename", false, false, false, "", "", "Original filename", "", nil),
		"version":        registry.NewField("version", "char", "Version", false, false, false, "", "", "Version number", "", nil),
		"date":           registry.NewField("date", "date", "Date", false, false, false, "", "", "Document date", "", nil),
		"active":         registry.NewField("active", "boolean", "Current Version", false, false, false, "", "", "Is this the current/active version", "", nil),
	}
	reg.Register(registry.NewModel("coop.document", "coop_document", "Documents", "", documentFields))
}
