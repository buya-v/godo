package models

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/jackc/pgx/v5"
)

// MAIL-002j: mail.compose.message in comment mode.
//
// The reference's wizard is a transient record whose create copies the related
// document (default_model/default_res_ids), the composer's values and, when a
// template is selected, the template's rendered subject/body, its partner_to
// recipients and its attachments. In comment mode action_send_mail posts the
// composed note on every target record through mail.thread.message_post and
// answers ir.actions.act_window_close; no mail is delivered.
//
// Measured on the pinned Odoo 18 reference (godo_ref_apps) with a ZQ7 composer
// probe: creating a wizard with context {default_model, default_res_ids,
// default_composition_mode: 'comment'} stores composition_mode 'comment',
// message_type 'comment', subtype mail.mt_comment, the caller's partner as
// author, record_name = the targets' display names joined with ", " and res_ids
// as the Python repr of the id list ("[24729]"). With template_id set it fills
// the subject (rendered with the inline engine), the body (rendered with the
// template's engine) and the template's partner_to/attachment_ids when the
// caller left them empty. action_send_mail then posts one message per target
// with that body, subject, subtype and author, carrying the attachments.
//
// GATED, not built: the send / mass-mail / email composition mode and every
// column it needs (email_from, email_to, reply_to, mail_server_id,
// scheduled_date, force_send, auto_delete and friends) depend on the
// outgoing-mail decision (mail.mail delivery and the MTA) that is still open.
// A composer in a mode other than comment is refused with an error naming the
// gate instead of being silently created without the fields it needs.

const (
	mailComposeMessageModel = "mail.compose.message"
	mailComposeMessageTable = "mail_compose_message"

	// The reference's composition_mode values. Only comment mode (posting a
	// note on a document) is built.
	mailComposeMessageCommentMode  = "comment"
	mailComposeMessageMassMailMode = "mass_mail"

	// The wizard's attachment junction and columns, measured on the reference.
	mailComposeMessageAttachmentRelTable = "mail_compose_message_ir_attachments_rel"
	mailComposeMessageAttachmentRelOwn   = "wizard_id"
	mailComposeMessageAttachmentRelOther = "attachment_id"

	mailComposeMessageCloseAction = "ir.actions.act_window_close"
)

// registerMailComposeMessageMethods wires the wizard's create-time computation
// and its comment-mode send. It is a no-op when the registry has no
// mail.compose.message, so a build without the mail module stays unaffected.
func registerMailComposeMessageMethods(dbPool *db.Pool, reg *registry.Registry) {
	if reg == nil || !reg.Exists(mailComposeMessageModel) {
		return
	}
	operations.RegisterCreateDefaults(mailComposeMessageModel, mailComposeMessageCreateDefaults)

	registry.GetMethodRegistry().Register(mailComposeMessageModel, "action_send_mail", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		pool := poolFor(ctx, dbPool)
		for _, id := range ids {
			composer, err := mailLoadComposeMessage(ctx, pool, id)
			if err != nil {
				return nil, err
			}
			if composer.CompositionMode != mailComposeMessageCommentMode {
				return nil, fmt.Errorf("mail.compose.message %d: %w", id, mailComposeMessageModeGate(composer.CompositionMode))
			}
			if composer.Model == "" || len(composer.ResIDs) == 0 {
				continue
			}
			messageType := composer.MessageType
			if messageType == "" {
				messageType = mailDefaultMessageType
			}
			subtypeID := composer.SubtypeID
			if subtypeID == 0 {
				if subtypeID, err = mailSubtypeIDByXMLID(ctx, pool, mailDefaultSubtypeXMLID); err != nil {
					return nil, err
				}
			}
			authorID := composer.AuthorID
			if authorID == 0 {
				if authorID, err = mailAuthorPartnerID(ctx, pool); err != nil {
					return nil, err
				}
			}
			uid := mailEnvironmentUID(ctx)
			for _, resID := range composer.ResIDs {
				// The post runs through the same path message_post uses, so the
				// document access check, the follower and notification side
				// effects and the realtime publish are the ones MAIL-001
				// measured, not a second implementation.
				messageID, err := mailPostRecordMessage(ctx, pool, dbPool, reg, composer.Model, resID,
					composer.Body, messageType, subtypeID, authorID, uid, composer.Subject)
				if err != nil {
					return nil, err
				}
				if err := mailLinkMessageAttachments(ctx, pool, messageID, composer.AttachmentIDs); err != nil {
					return nil, err
				}
			}
		}
		return map[string]interface{}{"type": mailComposeMessageCloseAction}, nil
	})
}

// mailComposeMessageCreateDefaults fills the wizard's stored fields the way the
// reference's create does. values arrives after the caller's payload and the
// default_<field> context entries were merged, so default_model, default_res_ids
// and default_composition_mode are already present as model, res_ids and
// composition_mode.
func mailComposeMessageCreateDefaults(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, values map[string]interface{}) error {
	pool := poolFor(ctx, dbPool)

	// The client sends res_ids as a list of ids; the reference stores the list's
	// Python repr (measured "[24729]") and parses it back with literal_eval, so
	// godo normalizes the value to the same stored text.
	resIDs := mailComposeMessageResIDs(values["res_ids"])
	values["res_ids"] = mailComposeMessageResIDsText(resIDs)

	mode := mailComposeMessageString(values["composition_mode"])
	if mode != mailComposeMessageCommentMode {
		return mailComposeMessageModeGate(mode)
	}

	if !mailComposeMessageValueSet(values, "message_type") {
		values["message_type"] = mailDefaultMessageType
	}
	if !mailComposeMessageValueSet(values, "subtype_id") {
		subtypeID, err := mailSubtypeIDByXMLID(ctx, pool, mailDefaultSubtypeXMLID)
		if err != nil {
			return err
		}
		if subtypeID > 0 {
			values["subtype_id"] = subtypeID
		}
	}
	if !mailComposeMessageValueSet(values, "author_id") {
		authorID, err := mailAuthorPartnerID(ctx, pool)
		if err != nil {
			return err
		}
		if authorID > 0 {
			values["author_id"] = authorID
		}
	}

	model := mailComposeMessageString(values["model"])
	if !mailComposeMessageValueSet(values, "record_name") && model != "" && len(resIDs) > 0 {
		names := make([]string, 0, len(resIDs))
		for _, resID := range resIDs {
			name, err := mailRecordDisplayName(ctx, pool, reg, model, resID)
			if err != nil {
				return err
			}
			names = append(names, name)
		}
		values["record_name"] = strings.Join(names, ", ")
	}

	if !mailComposeMessageValueSet(values, "template_id") {
		return nil
	}
	return mailComposeMessageApplyTemplate(ctx, pool, reg, values, model, resIDs)
}

// mailComposeMessageApplyTemplate copies the selected template onto the wizard,
// but only into the fields the caller left empty, as the reference's create
// does. The template is rendered against the first target document, which is
// the record the wizard's subject and body describe.
func mailComposeMessageApplyTemplate(ctx context.Context, pool *db.Pool, reg *registry.Registry, values map[string]interface{}, model string, resIDs []int64) error {
	template, err := mailResolvePostSourceTemplate(ctx, pool, values["template_id"])
	if err != nil {
		return err
	}
	var renderID int64
	if len(resIDs) > 0 {
		renderID = resIDs[0]
	}

	// The reference renders mail.template.subject with the inline engine
	// whatever the template's body engine is (measured: a placeholder subject
	// is substituted on a template whose body is QWeb).
	if !mailComposeMessageValueSet(values, "subject") && template.Subject != "" {
		rendered, err := mailRenderInlineTemplate(ctx, pool, reg, model, renderID, template.Subject)
		if err != nil {
			return err
		}
		values["subject"] = rendered
	}
	if !mailComposeMessageValueSet(values, "body") && template.BodyHTML != "" {
		// The reference renders the body with the template's own engine
		// (measured: a qweb <t t-out="object.name"/> is substituted when the
		// wizard is created). godo implements the placeholder engine only and
		// refuses QWeb with the recorded exclusion error.
		if err := mailRequireInlineTemplateEngine(template); err != nil {
			return err
		}
		rendered, err := mailRenderInlineTemplate(ctx, pool, reg, model, renderID, template.BodyHTML)
		if err != nil {
			return err
		}
		values["body"] = rendered
	}
	// The reference renders partner_to with the inline engine and resolves it
	// to its partner ids; delivery to those partners is part of the gated send
	// path, so the wizard stores them and nothing is addressed.
	if !mailComposeMessageValueSet(values, "partner_ids") && template.PartnerTo != "" {
		partnerIDs, err := mailComposeMessagePartnerToIDs(ctx, pool, reg, model, renderID, template.PartnerTo)
		if err != nil {
			return err
		}
		if len(partnerIDs) > 0 {
			values["partner_ids"] = mailComposeMessageLinkCommand(partnerIDs)
		}
	}
	if !mailComposeMessageValueSet(values, "attachment_ids") && len(template.AttachmentIDs) > 0 {
		values["attachment_ids"] = mailComposeMessageLinkCommand(template.AttachmentIDs)
	}
	return nil
}

// mailComposeMessageRecord is the stored wizard as action_send_mail needs it.
type mailComposeMessageRecord struct {
	CompositionMode string
	Model           string
	ResIDs          []int64
	Subject         string
	Body            string
	MessageType     string
	SubtypeID       int64
	AuthorID        int64
	PartnerIDs      []int64
	AttachmentIDs   []int64
}

// mailLoadComposeMessage reads one wizard row and its attachment junction.
func mailLoadComposeMessage(ctx context.Context, pool *db.Pool, id int64) (*mailComposeMessageRecord, error) {
	var (
		mode, model, resIDs, subject, body, messageType *string
		subtypeID, authorID                             *int64
	)
	err := pool.QueryRow(ctx, `
		SELECT composition_mode, model, res_ids, subject, body, message_type, subtype_id, author_id
		  FROM `+mailComposeMessageTable+`
		 WHERE id = $1`, id).Scan(&mode, &model, &resIDs, &subject, &body, &messageType, &subtypeID, &authorID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("mail.compose.message %d does not exist", id)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read mail.compose.message %d: %w", id, err)
	}
	partnerIDs, err := mailComposeMessageRelationIDs(ctx, pool, "mail_compose_message_res_partner_rel", "wizard_id", "partner_id", id)
	if err != nil {
		return nil, err
	}
	attachmentIDs, err := mailComposeMessageRelationIDs(ctx, pool, mailComposeMessageAttachmentRelTable, mailComposeMessageAttachmentRelOwn, mailComposeMessageAttachmentRelOther, id)
	if err != nil {
		return nil, err
	}
	return &mailComposeMessageRecord{
		CompositionMode: mailComposeMessageDerefString(mode),
		Model:           mailComposeMessageDerefString(model),
		ResIDs:          mailComposeMessageResIDs(mailComposeMessageDerefString(resIDs)),
		Subject:         mailComposeMessageDerefString(subject),
		Body:            mailComposeMessageDerefString(body),
		MessageType:     mailComposeMessageDerefString(messageType),
		SubtypeID:       mailComposeMessageDerefInt(subtypeID),
		AuthorID:        mailComposeMessageDerefInt(authorID),
		PartnerIDs:      partnerIDs,
		AttachmentIDs:   attachmentIDs,
	}, nil
}

// mailComposeMessageRelationIDs reads one wizard junction's other column.
func mailComposeMessageRelationIDs(ctx context.Context, pool *db.Pool, table, ownColumn, otherColumn string, ownID int64) ([]int64, error) {
	rows, err := pool.Query(ctx,
		`SELECT `+otherColumn+` FROM `+table+` WHERE `+ownColumn+` = $1 ORDER BY `+otherColumn, ownID)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s for mail.compose.message %d: %w", table, ownID, err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan %s for mail.compose.message %d: %w", table, ownID, err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read %s for mail.compose.message %d: %w", table, ownID, err)
	}
	return ids, nil
}

// mailComposeMessagePartnerToIDs renders the template's partner_to and resolves
// the comma-separated result to partner ids. The reference resolves the same
// expression with the inline engine at create time and raises on a token it
// cannot read, so a bad template fails loudly here too.
func mailComposeMessagePartnerToIDs(ctx context.Context, pool *db.Pool, reg *registry.Registry, model string, id int64, partnerTo string) ([]int64, error) {
	rendered, err := mailRenderInlineTemplate(ctx, pool, reg, model, id, partnerTo)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for _, token := range strings.Split(rendered, ",") {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		partnerID, err := strconv.ParseInt(token, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("cannot resolve mail template recipient list %q: %q is not a partner id", partnerTo, token)
		}
		ids = append(ids, partnerID)
	}
	return ids, nil
}

// mailComposeMessageLinkCommand builds the many2many replace command the ORM
// expects ([[6, 0, ids]]).
func mailComposeMessageLinkCommand(ids []int64) []interface{} {
	values := make([]interface{}, 0, len(ids))
	for _, id := range ids {
		values = append(values, float64(id))
	}
	return []interface{}{[]interface{}{6, 0, values}}
}

// mailComposeMessageResIDs parses a res_ids value: the list of ids a client
// sends, or the stored Python repr of one the reference keeps ("[24729]").
func mailComposeMessageResIDs(value interface{}) []int64 {
	switch typed := value.(type) {
	case string:
		return mailComposeMessageResIDsFromText(typed)
	case []interface{}, []int64:
		ids := mailToInt64List(typed)
		if len(ids) == 0 {
			return nil
		}
		return ids
	default:
		return nil
	}
}

// mailComposeMessageResIDsFromText parses the stored repr "[1, 2]" (or a bare
// "1") back to ids; tokens that are not numbers are ignored, as the reference's
// literal_eval of a bad value leaves the wizard unbound.
func mailComposeMessageResIDsFromText(text string) []int64 {
	trimmed := strings.TrimSpace(text)
	trimmed = strings.TrimPrefix(trimmed, "[")
	trimmed = strings.TrimSuffix(trimmed, "]")
	var ids []int64
	for _, token := range strings.Split(trimmed, ",") {
		token = strings.TrimSpace(token)
		if token == "" {
			continue
		}
		if id, err := strconv.ParseInt(token, 10, 64); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

// mailComposeMessageResIDsText renders ids the way the reference stores them.
func mailComposeMessageResIDsText(ids []int64) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, strconv.FormatInt(id, 10))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// mailComposeMessageModeGate is the recorded gate for every composition mode
// other than comment: they need the outgoing-mail path that is still an open
// decision.
func mailComposeMessageModeGate(mode string) error {
	if mode == "" {
		return errors.New("mail.compose.message requires composition_mode; only \"comment\" (posting a note on a document) is implemented")
	}
	return fmt.Errorf("mail.compose.message composition_mode %q is gated: only %q (posting a note on a document) is implemented, because the email and mass-mailing modes depend on the outgoing-mail decision (mail.mail delivery and the MTA) that is still open",
		mode, mailComposeMessageCommentMode)
}

// mailComposeMessageValueSet reports whether the caller supplied a usable value
// for a field: the reference treats a missing, false or empty value as unset
// and lets the wizard's create fill it.
func mailComposeMessageValueSet(values map[string]interface{}, field string) bool {
	value, ok := values[field]
	if !ok || value == nil {
		return false
	}
	if flag, isBool := value.(bool); isBool {
		return flag
	}
	if text, isString := value.(string); isString {
		return strings.TrimSpace(text) != ""
	}
	// A many2one/x2many value of 0 or an empty list is the wire's empty form,
	// which the reference reads as unset.
	switch typed := value.(type) {
	case float64:
		return typed != 0
	case int:
		return typed != 0
	case int64:
		return typed != 0
	case []interface{}:
		return len(typed) > 0
	}
	return true
}

func mailComposeMessageString(value interface{}) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	case bool:
		return ""
	default:
		return strings.TrimSpace(fmt.Sprint(value))
	}
}

func mailComposeMessageDerefString(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func mailComposeMessageDerefInt(value *int64) int64 {
	if value == nil {
		return 0
	}
	return *value
}
