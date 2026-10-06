package models

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buya-v/godo/internal/bus"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/env"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
)

const (
	mailMessageTable     = "mail_message"
	mailFollowersTable   = "mail_followers"
	mailIRModelDataTable = "ir_model_data"

	// mailMessageSubtypeTable and the follower/subtype junction mirror the
	// reference's mail.message.subtype and mail.followers.subtype_ids relation
	// (migration 000002_mail_followers_subtypes).
	mailMessageSubtypeTable     = "mail_message_subtype"
	mailFollowerSubtypeRelTable = "mail_followers_mail_message_subtype_rel"
	mailFollowerSubtypeRelOwn   = "mail_followers_id"
	mailFollowerSubtypeRelOther = "mail_message_subtype_id"

	// MAIL-001c: mail.notification, the recipient rows a posted message
	// creates (migration 000010).
	mailNotificationTable = "mail_notification"

	// MAIL-001d: the reference's non-stored needaction counters on the
	// mail.thread models (mail.thread._compute_message_needaction).
	mailNeedactionField        = "message_needaction"
	mailNeedactionCounterField = "message_needaction_counter"

	// MAIL-001j: the reference's non-stored mail.message.needaction
	// (mail.message._compute_needaction).
	mailMessageNeedactionField = "needaction"

	// MAIL-001b: the reference's mail.message.attachment_ids junction and its
	// columns, measured on the pinned reference (migration 000009).
	mailMessageAttachmentRelTable = "message_attachment_rel"
	mailMessageAttachmentRelOwn   = "message_id"
	mailMessageAttachmentRelOther = "attachment_id"

	// mailDefaultMessageType and mailDefaultSubtypeXMLID are the reference's
	// message_post defaults when the caller does not pass them.
	mailDefaultMessageType  = "comment"
	mailDefaultSubtypeXMLID = "mail.mt_comment"

	// MAIL-002d: message_post_with_source defaults to a notification on the
	// internal note subtype, and mail.template is the source model it resolves.
	mailNotificationMessageType  = "notification"
	mailNotificationSubtypeXMLID = "mail.mt_note"
	mailTemplateTable            = "mail_template"
	mailInlineTemplateEngine     = "inline_template"
	mailQWebRenderEngine         = "qweb"
	mailQWebViewRenderEngine     = "qweb_view"

	// MAIL-002i: the reference's mail.template.attachment_ids junction and its
	// columns, measured on the pinned reference (migration 000012), plus the
	// recipient columns message_post_with_source reads from the template.
	mailTemplateAttachmentRelTable = "email_template_attachment_rel"
	mailTemplateAttachmentRelOwn   = "email_template_id"
	mailTemplateAttachmentRelOther = "attachment_id"

	// MAIL-002a: mail.activity tables and the reference's subtype and default
	// type. Completing an activity posts on the record with the internal
	// Activities subtype; activity_schedule with no type falls back to To-Do.
	mailActivityTable            = "mail_activity"
	mailActivityTypeTable        = "mail_activity_type"
	mailActivitiesSubtypeXMLID   = "mail.mt_activities"
	mailDefaultActivityTypeXMLID = "mail.mail_activity_data_todo"
)

// mailThreadModels are the models that carry the reference's mail.thread mixin
// in the slice this task covers. res.partner always exists once base is
// installed; the transactional models are registered only when their module
// registered them. project.project is a mail.thread in the reference, which is
// what lets the followers-only record rules keep a non-follower out of a
// private project.
var mailThreadModels = []string{"res.partner", "crm.lead", "sale.order", "project.project", "project.task"}

// mailMessagePartnerIDsField is the reference's non-stored mail.thread field
// behind the followers-only record rules. Its search is a function over
// mail.followers, not a column, so it is registered with the ORM's
// function-search facility instead of the field registry: a domain leaf on it
// is rewritten into an id membership test before the parser compiles SQL.
const mailMessagePartnerIDsField = "message_partner_ids"

// registerMailThreadMethods wires the mail.thread methods godo models so far:
// message_post, message_subscribe and message_unsubscribe. A method is only
// registered for models the registry knows about, so a build without crm or
// sale simply gets the res.partner methods. The reference behaviour is
// implemented for a single record call (the common RPC shape); a multi-record
// call posts one message per record and returns the first message id.
func registerMailThreadMethods(dbPool *db.Pool, reg *registry.Registry) {
	if reg == nil {
		return
	}
	for _, model := range mailThreadModels {
		if !reg.Exists(model) {
			continue
		}
		registerMailThreadModel(dbPool, reg, model)
		registerMailNeedactionFields(dbPool, reg, model)
		registerMailCreateAutoFollow(reg, model)
		registerMailUnlinkCleanup(reg, model)
		registerMailMessagePartnerIDsSearch(model)
	}
	// MAIL-001j: mail.message.needaction, the per-message non-stored compute.
	if reg.Exists("mail.message") {
		registerMailMessageNeedaction(dbPool, reg)
	}
	if reg.Exists("mail.activity") {
		registerMailActivityMethods(dbPool, reg)
		registerMailActivityState(dbPool, reg)
		registerMailActivityResName(dbPool, reg)
	}
	// MAIL-002j: the composition wizard's comment mode.
	if reg.Exists(mailComposeMessageModel) {
		registerMailComposeMessageMethods(dbPool, reg)
	}
}

// registerMailMessagePartnerIDsSearch exposes the reference's non-stored
// mail.thread.message_partner_ids field as a searchable field on a mail-thread
// model. The followers-only record rules are written against it, so without the
// registration their domain would reach the parser as an unknown column.
func registerMailMessagePartnerIDsSearch(model string) {
	operations.RegisterFunctionSearch(model, mailMessagePartnerIDsField, mailMessagePartnerIDsSearch)
}

// mailMessagePartnerIDsSearch searches message_partner_ids: the records of the
// model followed by any of the given partners, read from mail.followers. The
// value is the rule's right-hand side, normally the token ["user.partner_id"]
// the reference's followers-only domains use.
func mailMessagePartnerIDsSearch(ctx context.Context, pool *db.Pool, model, _ string, value interface{}) ([]int64, error) {
	partnerIDs, err := mailSearchPartnerIDs(ctx, pool, value)
	if err != nil {
		return nil, err
	}
	if len(partnerIDs) == 0 {
		return nil, nil
	}
	rows, err := pool.Query(ctx,
		`SELECT DISTINCT res_id FROM `+mailFollowersTable+`
		 WHERE res_model = $1 AND res_id IS NOT NULL AND partner_id = ANY($2)`,
		model, partnerIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to search %s on %s: %w", mailMessagePartnerIDsField, model, err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// mailSearchPartnerIDs resolves the right-hand side of a message_partner_ids
// leaf to partner ids. A domain written the way the reference writes it carries
// the token "user.partner_id", which resolves to the calling user's partner;
// numeric ids and lists of either are also accepted so the field behaves like
// the reference's many2many search, which takes an id or a list of ids.
func mailSearchPartnerIDs(ctx context.Context, pool *db.Pool, value interface{}) ([]int64, error) {
	switch typed := value.(type) {
	case nil:
		return nil, nil
	case string:
		if typed == "user.partner_id" || typed == "user_id.partner_id" {
			partnerID, err := mailAuthorPartnerID(ctx, pool)
			if err != nil || partnerID <= 0 {
				return nil, err
			}
			return []int64{partnerID}, nil
		}
		if id, err := strconv.ParseInt(strings.TrimSpace(typed), 10, 64); err == nil {
			return []int64{id}, nil
		}
		return nil, nil
	case int:
		return []int64{int64(typed)}, nil
	case int64:
		return []int64{typed}, nil
	case float64:
		return []int64{int64(typed)}, nil
	case []int64:
		return typed, nil
	case []interface{}:
		var ids []int64
		for _, item := range typed {
			itemIDs, err := mailSearchPartnerIDs(ctx, pool, item)
			if err != nil {
				return nil, err
			}
			ids = append(ids, itemIDs...)
		}
		return ids, nil
	}
	return nil, nil
}

// registerMailUnlinkCleanup installs the post-delete step the reference's
// mail.thread.unlink runs: deleting a record removes the thread that hangs off
// it, so its mail_message and mail_followers rows (matched by model/res_model
// and res_id) never outlive the record. The reference's mail.activity rows hang
// off the same generic res_model/res_id and go with the record too, so they are
// deleted in the same step. godo's mail tables carry no foreign key on the
// generic res_id, so nothing cascades those rows and without this step every
// create-then-delete leaves follower rows behind. The step runs inside the
// caller's unlink transaction.
//
// project.task.project_id is a database foreign key ON DELETE CASCADE onto
// project.project, so PostgreSQL deletes a project's tasks inside the project's
// own DELETE and project.task's own post-delete step never runs for them: their
// mail_followers, mail_message and mail_activity rows would survive the tasks.
// The reference unlinks the tasks through the ORM, which removes their thread
// rows with them, so the project's pre-delete step captures the task ids and
// its post-delete step cleans their thread rows after the cascade.
func registerMailUnlinkCleanup(reg *registry.Registry, model string) {
	hasActivities := reg != nil && reg.Exists("mail.activity")
	cascadeModel := ""
	if model == "project.project" && reg != nil && reg.Exists("project.task") {
		cascadeModel = "project.task"
	}
	var preDelete operations.UnlinkPreDeleteFunc
	if cascadeModel != "" {
		preDelete = func(ctx context.Context, pool *db.Pool, _ *registry.Registry, ids []int64) (interface{}, error) {
			return mailCascadedThreadIDs(ctx, pool, reg, cascadeModel, "project_id", ids)
		}
	}
	operations.RegisterUnlinkPostDelete(model, preDelete, func(ctx context.Context, pool *db.Pool, _ *registry.Registry, ids []int64, pre interface{}) error {
		if err := mailDeleteThreadRows(ctx, pool, model, ids, hasActivities); err != nil {
			return err
		}
		if cascadeModel == "" {
			return nil
		}
		cascadeIDs, _ := pre.([]int64)
		return mailDeleteThreadRows(ctx, pool, cascadeModel, cascadeIDs, hasActivities)
	})
}

// mailCascadedThreadIDs reads the ids of childTable rows whose fkColumn points
// at one of the parent ids. It runs before the parent DELETE, while the
// cascade's victims can still be found; the same ids cannot be read afterwards
// because PostgreSQL removes them inside the DELETE.
func mailCascadedThreadIDs(ctx context.Context, pool *db.Pool, reg *registry.Registry, childModel, fkColumn string, parentIDs []int64) ([]int64, error) {
	if len(parentIDs) == 0 || reg == nil {
		return nil, nil
	}
	child, ok := reg.Get(childModel)
	if !ok {
		return nil, nil
	}
	rows, err := pool.Query(ctx,
		`SELECT id FROM `+child.Table()+` WHERE `+fkColumn+` = ANY($1)`, parentIDs)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s rows cascaded from unlink: %w", childModel, err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// mailDeleteThreadRows removes the thread rows (followers, messages and, when
// the mail.activity table exists, activities) that hang off the given record
// ids of one model.
func mailDeleteThreadRows(ctx context.Context, pool *db.Pool, model string, ids []int64, hasActivities bool) error {
	if len(ids) == 0 {
		return nil
	}
	if _, err := pool.Exec(ctx,
		`DELETE FROM `+mailFollowersTable+` WHERE res_model = $1 AND res_id = ANY($2)`,
		model, ids); err != nil {
		return fmt.Errorf("failed to delete mail followers of %s records: %w", model, err)
	}
	if _, err := pool.Exec(ctx,
		`DELETE FROM `+mailMessageTable+` WHERE model = $1 AND res_id = ANY($2)`,
		model, ids); err != nil {
		return fmt.Errorf("failed to delete mail messages of %s records: %w", model, err)
	}
	if hasActivities {
		if _, err := pool.Exec(ctx,
			`DELETE FROM `+mailActivityTable+` WHERE res_model = $1 AND res_id = ANY($2)`,
			model, ids); err != nil {
			return fmt.Errorf("failed to delete mail activities of %s records: %w", model, err)
		}
	}
	return nil
}

// registerMailCreateAutoFollow installs the after-create hook the reference's
// mail.thread.create runs: creating a record subscribes the creating user's
// partner as a follower, so the creator sees the record's thread. The follower
// is linked to the default non-internal subtypes the reference computes, which
// on res.partner is the Discussions subtype (mail.mt_comment). A creator with
// no res_users.partner_id subscribes nobody.
func registerMailCreateAutoFollow(reg *registry.Registry, model string) {
	operations.RegisterCreatePost(model, func(ctx context.Context, pool *db.Pool, _ *registry.Registry, hookModel string, ids []int64) error {
		partnerID, err := mailAuthorPartnerID(ctx, pool)
		if err != nil {
			return err
		}
		if partnerID <= 0 {
			return nil
		}
		for _, id := range ids {
			if err := mailEnsureFollower(ctx, pool, hookModel, id, partnerID, nil); err != nil {
				return err
			}
		}
		return nil
	})
}

// mailRequireDocumentAccess enforces the reference's mail.thread access
// contract before a thread method acts on a document: the caller must hold the
// given model ACL on the document, and a record the caller's record rules or
// company scope hide is refused with the reference's AccessError instead of
// being acted on. message_post and message_subscribe use it with write, the
// permission the reference checks on the document; reading a document's
// messages is gated by the mail.message read ACL that the mail module migration
// grants to base.group_user.
//
// A call with no security service in its context, or a superuser call, is
// exempt, mirroring operations.RequireModelAccess.
func mailRequireDocumentAccess(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, model string, id int64, permission security.Permission) error {
	if err := operations.RequireModelAccess(ctx, model, permission); err != nil {
		return err
	}
	if _, hasSecurity := security.FromContext(ctx); !hasSecurity || security.IsSuperuser(ctx) {
		return nil
	}
	userID, _ := security.GetUserID(ctx)
	if userID <= 0 || reg == nil {
		return nil
	}
	modelDef, ok := reg.Get(model)
	if !ok {
		return nil
	}
	visible, err := operations.Search(ctx, dbPool, model, modelDef.Table(),
		dom.Domain{[]interface{}{"id", "=", id}}, 0, 0, "")
	if err != nil {
		return err
	}
	for _, visibleID := range visible {
		if visibleID == id {
			return nil
		}
	}
	// The record exists but the caller cannot reach it; the reference raises
	// AccessError rather than letting the thread method touch it.
	existing, err := operations.ExistingIDs(ctx, dbPool, modelDef.Table(), []int64{id})
	if err != nil {
		return err
	}
	if len(existing) == 0 {
		return nil
	}
	return &operations.ClassifiedError{
		Class:   operations.OdooAccessError,
		Message: fmt.Sprintf("access denied: no %s permission on %s record %d", permission, model, id),
	}
}

// mailRequireReadableAttachments enforces the reference's contract for
// message_post's attachment_ids: the caller must hold the ir.attachment read
// ACL, and an attachment whose record rules or company scope hide it is refused
// with the reference's AccessError instead of being linked to the message. An
// id that does not exist at all is left alone, mirroring operations
// .RequireReadable's treatment of missing records.
func mailRequireReadableAttachments(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, attachmentIDs []int64) error {
	if len(attachmentIDs) == 0 {
		return nil
	}
	if err := operations.RequireModelAccess(ctx, "ir.attachment", security.PermRead); err != nil {
		return err
	}
	if _, hasSecurity := security.FromContext(ctx); !hasSecurity || security.IsSuperuser(ctx) || reg == nil {
		return nil
	}
	modelDef, ok := reg.Get("ir.attachment")
	if !ok {
		return nil
	}
	inValues := make([]interface{}, 0, len(attachmentIDs))
	for _, id := range attachmentIDs {
		inValues = append(inValues, id)
	}
	visible, err := operations.Search(ctx, dbPool, "ir.attachment", modelDef.Table(),
		dom.Domain{[]interface{}{"id", "in", inValues}}, 0, 0, "")
	if err != nil {
		return err
	}
	allowed := make(map[int64]bool, len(visible))
	for _, id := range visible {
		allowed[id] = true
	}
	var hidden []int64
	for _, id := range attachmentIDs {
		if !allowed[id] {
			hidden = append(hidden, id)
		}
	}
	if len(hidden) == 0 {
		return nil
	}
	existing, err := operations.ExistingIDs(ctx, dbPool, modelDef.Table(), hidden)
	if err != nil {
		return err
	}
	if len(existing) > 0 {
		return &operations.ClassifiedError{
			Class:   operations.OdooAccessError,
			Message: fmt.Sprintf("access denied: you are not allowed to read ir.attachment records %v", existing),
		}
	}
	return nil
}

// mailLinkMessageAttachments links the attachments to a message through the
// reference's message_attachment_rel junction. It runs inside the caller's
// transaction, so a later failure rolls the links back with the message.
func mailLinkMessageAttachments(ctx context.Context, pool *db.Pool, messageID int64, attachmentIDs []int64) error {
	for _, attachmentID := range attachmentIDs {
		if _, err := pool.Exec(ctx,
			`INSERT INTO `+mailMessageAttachmentRelTable+` (`+mailMessageAttachmentRelOwn+`, `+mailMessageAttachmentRelOther+`)
			 VALUES ($1, $2) ON CONFLICT DO NOTHING`, messageID, attachmentID); err != nil {
			return fmt.Errorf("failed to link attachment %d to mail message %d: %w", attachmentID, messageID, err)
		}
	}
	return nil
}

func registerMailThreadModel(dbPool *db.Pool, reg *registry.Registry, model string) {
	methodRegistry := registry.GetMethodRegistry()

	methodRegistry.Register(model, "message_post", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		if len(ids) == 0 {
			return nil, nil
		}
		pool := poolFor(ctx, dbPool)

		body := mailStringArgument(args, kwargs, 0, "body")
		messageType := mailStringArgumentDefault(args, kwargs, 1, "message_type", mailDefaultMessageType)
		subtypeXMLID := mailStringArgumentDefault(args, kwargs, 2, "subtype_xmlid", mailDefaultSubtypeXMLID)

		subtypeID, err := mailSubtypeIDByXMLID(ctx, pool, subtypeXMLID)
		if err != nil {
			return nil, err
		}
		authorID, err := mailAuthorPartnerID(ctx, pool)
		if err != nil {
			return nil, err
		}
		uid := mailEnvironmentUID(ctx)

		escapedBody := "<p>" + html.EscapeString(body) + "</p>"
		// MAIL-001b: the reference links the existing ir.attachment records the
		// caller passes in attachment_ids to the posted message, refusing an
		// attachment the caller may not read.
		attachmentIDs := mailAttachmentIDsArgument(kwargs)
		if err := mailRequireReadableAttachments(ctx, pool, reg, attachmentIDs); err != nil {
			return nil, err
		}
		var firstMessageID int64
		for i, id := range ids {
			messageID, err := mailPostRecordMessage(ctx, pool, dbPool, reg, model, id, escapedBody, messageType, subtypeID, authorID, uid, "")
			if err != nil {
				return nil, err
			}
			if err := mailLinkMessageAttachments(ctx, pool, messageID, attachmentIDs); err != nil {
				return nil, err
			}
			if i == 0 {
				firstMessageID = messageID
			}
		}
		return firstMessageID, nil
	})

	// MAIL-002d: the reference's mail.thread.message_post_with_source renders a
	// mail.template onto the record and posts the result. The reference renders
	// the subject with the inline-template engine ({{ object.field }}
	// placeholders) and the body with QWeb by default; QWeb rendering is an
	// accepted exclusion (user decision 2026-09-14, TECH-004), so this slice
	// implements only the placeholder engine and refuses a template whose
	// render_engine is qweb/qweb_view with a clear error. The reference's
	// render_values, email sending and mass-mailing are not built.
	//
	// MAIL-002i: the template's attachment_ids are carried onto the posted
	// message through the mail.message.attachment_ids junction MAIL-001b added,
	// as the reference does. The template's partner_to/email_to/use_default_to
	// are read but not resolved: the reference turns them into mail.mail
	// recipients only at send time (partner_to rendered and resolved to
	// partner_ids, email_to split into addresses, use_default_to filling the
	// record's defaults), and godo has no outgoing mail. Delivery is therefore
	// recorded, not implemented.
	methodRegistry.Register(model, "message_post_with_source", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		if len(ids) == 0 {
			return nil, nil
		}
		pool := poolFor(ctx, dbPool)

		template, err := mailResolvePostSourceTemplate(ctx, pool, mailSourceRefArgument(args, kwargs))
		if err != nil {
			return nil, err
		}
		if err := mailRequireInlineTemplateEngine(template); err != nil {
			return nil, err
		}
		// The reference's message_post_with_source defaults to a notification
		// on the internal NOTE subtype (mail.mt_note), not message_post's
		// comment/mt_comment pair.
		messageType := mailStringArgumentDefault(args, kwargs, 2, "message_type", mailNotificationMessageType)
		subtypeXMLID := mailStringArgumentDefault(args, kwargs, 3, "subtype_xmlid", mailNotificationSubtypeXMLID)
		subtypeID, err := mailSubtypeIDByXMLID(ctx, pool, subtypeXMLID)
		if err != nil {
			return nil, err
		}
		authorID, err := mailAuthorPartnerID(ctx, pool)
		if err != nil {
			return nil, err
		}
		uid := mailEnvironmentUID(ctx)

		var firstMessageID int64
		for i, id := range ids {
			renderedSubject, err := mailRenderInlineTemplate(ctx, pool, reg, model, id, template.Subject)
			if err != nil {
				return nil, err
			}
			renderedBody, err := mailRenderInlineTemplate(ctx, pool, reg, model, id, template.BodyHTML)
			if err != nil {
				return nil, err
			}
			messageID, err := mailPostRecordMessage(ctx, pool, dbPool, reg, model, id, renderedBody, messageType, subtypeID, authorID, uid, renderedSubject)
			if err != nil {
				return nil, err
			}
			// MAIL-002i: the reference copies the template's attachments onto
			// the posted message (mail.message.attachment_ids), so the message
			// links every ir.attachment the template carries. The links run in
			// this transaction and roll back with the message.
			if err := mailLinkMessageAttachments(ctx, pool, messageID, template.AttachmentIDs); err != nil {
				return nil, err
			}
			if i == 0 {
				firstMessageID = messageID
			}
		}
		return firstMessageID, nil
	})

	// MAIL-002a: the reference's mail.thread.activity_schedule creates a
	// mail.activity attached to this record through res_model/res_id. Only the
	// stored fields godo models are set: the type (defaulting to To-Do), the
	// summary and note (defaulting to the type's), the assigned user
	// (defaulting to the type's default_user_id, then the caller) and the
	// deadline (defaulting to today plus the type's delay). The reference's
	// chaining/trigger, calendar-event and reminder behaviour is not built.
	methodRegistry.Register(model, "activity_schedule", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		var firstActivityID int64
		// Schedule inside the call's transaction, as message_post does, so a
		// failing call leaves no activity behind.
		pool := poolFor(ctx, dbPool)
		for i, id := range ids {
			// The reference refuses activity_schedule when the caller cannot
			// write the document the activity is attached to (a lead another
			// salesman owns is hidden by the Personal Leads rule, so the
			// activity create is refused with AccessError).
			if err := mailRequireDocumentAccess(ctx, pool, reg, model, id, security.PermWrite); err != nil {
				return nil, err
			}
			activityID, err := mailActivitySchedule(ctx, pool, reg, model, id, args, kwargs)
			if err != nil {
				return nil, err
			}
			if i == 0 {
				firstActivityID = activityID
			}
		}
		return firstActivityID, nil
	})

	methodRegistry.Register(model, "message_subscribe", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		if len(ids) == 0 {
			return nil, nil
		}
		partnerIDs := mailPartnerIDsArgument(args, kwargs)
		subtypeIDs := mailSubtypeIDsArgument(args, kwargs)
		pool := poolFor(ctx, dbPool)
		for _, id := range ids {
			if err := mailRequireDocumentAccess(ctx, pool, reg, model, id, security.PermWrite); err != nil {
				return nil, err
			}
			for _, partnerID := range partnerIDs {
				if err := mailEnsureFollower(ctx, pool, model, id, partnerID, subtypeIDs); err != nil {
					return nil, err
				}
			}
		}
		return nil, nil
	})

	methodRegistry.Register(model, "message_unsubscribe", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		if len(ids) == 0 {
			return nil, nil
		}
		partnerIDs := mailPartnerIDsArgument(args, kwargs)
		if len(partnerIDs) == 0 {
			return nil, nil
		}
		pool := poolFor(ctx, dbPool)
		for _, id := range ids {
			if _, err := pool.Exec(ctx,
				`DELETE FROM `+mailFollowersTable+`
				 WHERE res_model = $1 AND res_id = $2 AND partner_id = ANY($3)`,
				model, id, partnerIDs); err != nil {
				return nil, fmt.Errorf("failed to remove mail followers: %w", err)
			}
		}
		return nil, nil
	})
}

// publishMessageNotifications queues one bus notification per follower of a
// posted message, on each follower partner's own channel. It runs after the
// caller's unit of work commits (or immediately when there is none), so a
// notification can never announce a message a rollback removed.
func publishMessageNotifications(ctx context.Context, dbPool *db.Pool, model string, resID, messageID int64, body, messageType string) error {
	rows, err := poolFor(ctx, dbPool).Query(ctx,
		`SELECT DISTINCT partner_id FROM `+mailFollowersTable+`
		  WHERE res_model = $1 AND res_id = $2`, model, resID)
	if err != nil {
		return fmt.Errorf("failed to read message followers: %w", err)
	}
	defer rows.Close()

	payload := map[string]interface{}{
		"type":         "mail.message",
		"model":        model,
		"res_id":       resID,
		"message_id":   messageID,
		"message_type": messageType,
		"body":         body,
	}
	for rows.Next() {
		var partnerID int64
		if err := rows.Scan(&partnerID); err != nil {
			return fmt.Errorf("failed to scan message follower: %w", err)
		}
		bus.PublishAfterCommit(ctx, dbPool, bus.PartnerChannel(partnerID), payload)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("failed to iterate message followers: %w", err)
	}
	return nil
}

// registerMailNeedactionFields exposes the reference's non-stored
// message_needaction and message_needaction_counter on a mail-thread model.
// The reference's mail.thread._compute_message_needaction counts, for the
// current user's partner, the mail.messages of this record that carry an
// unread (is_read false/null) mail.notification -- excluding
// user_notification messages -- and sets the boolean to counter > 0. Both
// fields are non-stored, so no column and no migration are involved.
func registerMailNeedactionFields(dbPool *db.Pool, reg *registry.Registry, model string) {
	modelDef, ok := reg.Get(model)
	if !ok {
		return
	}
	fields := map[string]*registry.Field{
		mailNeedactionField:        registry.NewField(mailNeedactionField, "boolean", "Action Needed", false, true, false, "", "", "If checked, new messages require your attention.", "_compute_message_needaction", nil),
		mailNeedactionCounterField: registry.NewField(mailNeedactionCounterField, "integer", "Number of Actions", false, true, false, "", "", "Number of messages requiring action", "_compute_message_needaction", nil),
	}
	if err := reg.Extend(model, fields); err != nil {
		return
	}

	counterCompute := func(ctx context.Context, recordID int64, _ map[string]interface{}) (interface{}, error) {
		count, err := mailNeedactionForRecord(ctx, dbPool, model, recordID)
		if err != nil {
			return 0, err
		}
		return count, nil
	}
	needactionCompute := func(ctx context.Context, recordID int64, _ map[string]interface{}) (interface{}, error) {
		count, err := mailNeedactionForRecord(ctx, dbPool, model, recordID)
		if err != nil {
			return false, err
		}
		return count > 0, nil
	}
	// One query resolves the whole read's counts; the context carries them to
	// the per-record compute, which falls back to a single-record query when
	// the context has none (onchange, direct compute).
	prepare := func(ctx context.Context, records []map[string]interface{}) (context.Context, error) {
		ids := make([]int64, 0, len(records))
		for _, record := range records {
			if id := mailToInt64(record["id"]); id > 0 {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return ctx, nil
		}
		partnerID, err := mailAuthorPartnerID(ctx, poolFor(ctx, dbPool))
		if err != nil {
			return ctx, err
		}
		counts, err := mailNeedactionCounts(ctx, poolFor(ctx, dbPool), model, partnerID, ids)
		if err != nil {
			return ctx, err
		}
		return withMailNeedactionCounts(ctx, counts), nil
	}

	if err := computed.RegisterComputedField(modelDef, mailNeedactionCounterField, "_compute_message_needaction", nil, counterCompute); err != nil {
		return
	}
	if err := computed.RegisterComputedField(modelDef, mailNeedactionField, "_compute_message_needaction", nil, needactionCompute); err != nil {
		return
	}
	computed.RegisterPrepare(modelDef, mailNeedactionCounterField, prepare)
	computed.RegisterPrepare(modelDef, mailNeedactionField, prepare)
}

// registerMailMessageNeedaction wires the reference's non-stored
// mail.message.needaction (mail_message.py: compute='_compute_needaction').
// Unlike the mail.thread counters, the reference's message-level compute is
// exact: it counts mail.notification rows for the current user's partner whose
// is_read is strictly false -- a NULL is_read does not count -- and it does not
// exclude user_notification messages. The field is declared in the mail module;
// this only registers the compute against the live model.
func registerMailMessageNeedaction(dbPool *db.Pool, reg *registry.Registry) {
	modelDef, ok := reg.Get("mail.message")
	if !ok {
		return
	}
	if _, ok := modelDef.Fields()[mailMessageNeedactionField]; !ok {
		return
	}
	if err := computed.RegisterComputedField(modelDef, mailMessageNeedactionField, "_compute_needaction", nil,
		func(ctx context.Context, recordID int64, _ map[string]interface{}) (interface{}, error) {
			return mailMessageNeedactionForRecord(ctx, poolFor(ctx, dbPool), recordID)
		}); err != nil {
		return
	}
}

// mailMessageNeedactionForRecord answers the reference's per-message
// _compute_needaction lookup: does the calling user's partner have a
// mail.notification row for this message whose is_read is false?
func mailMessageNeedactionForRecord(ctx context.Context, pool *db.Pool, messageID int64) (bool, error) {
	if pool == nil || messageID <= 0 {
		return false, nil
	}
	partnerID, err := mailAuthorPartnerID(ctx, pool)
	if err != nil {
		return false, err
	}
	if partnerID <= 0 {
		return false, nil
	}
	var needaction bool
	if err := pool.QueryRow(ctx,
		`SELECT EXISTS (
		   SELECT 1 FROM `+mailNotificationTable+`
		    WHERE mail_message_id = $1 AND res_partner_id = $2 AND is_read = false)`,
		messageID, partnerID).Scan(&needaction); err != nil {
		return false, fmt.Errorf("failed to compute mail.message.needaction: %w", err)
	}
	return needaction, nil
}

// mailNeedactionCtxKey carries a read-wide res_id -> unread-notification count
// map from a needaction prepare to its per-record compute.
type mailNeedactionCtxKey struct{}

func withMailNeedactionCounts(ctx context.Context, counts map[int64]int64) context.Context {
	return context.WithValue(ctx, mailNeedactionCtxKey{}, counts)
}

func mailNeedactionCountsFromContext(ctx context.Context) (map[int64]int64, bool) {
	counts, ok := ctx.Value(mailNeedactionCtxKey{}).(map[int64]int64)
	return counts, ok
}

// mailNeedactionForRecord mirrors the reference's per-record lookup: the
// prepared read-wide count when a Read prepared one, else a single query.
func mailNeedactionForRecord(ctx context.Context, dbPool *db.Pool, model string, recordID int64) (int64, error) {
	if counts, ok := mailNeedactionCountsFromContext(ctx); ok {
		return counts[recordID], nil
	}
	partnerID, err := mailAuthorPartnerID(ctx, poolFor(ctx, dbPool))
	if err != nil {
		return 0, err
	}
	counts, err := mailNeedactionCounts(ctx, poolFor(ctx, dbPool), model, partnerID, []int64{recordID})
	if err != nil {
		return 0, err
	}
	return counts[recordID], nil
}

// mailNeedactionCounts counts, per record id, the messages of the model that
// the given partner has an unread notification for, the reference's
// _compute_message_needaction inputs: mail.notification rows for the partner
// whose is_read is false or null, on messages that are not user_notifications.
func mailNeedactionCounts(ctx context.Context, pool *db.Pool, model string, partnerID int64, ids []int64) (map[int64]int64, error) {
	counts := make(map[int64]int64, len(ids))
	if pool == nil || partnerID <= 0 || len(ids) == 0 {
		return counts, nil
	}
	rows, err := pool.Query(ctx,
		`SELECT msg.res_id, COUNT(*)
		   FROM `+mailMessageTable+` msg
		   JOIN `+mailNotificationTable+` n ON n.mail_message_id = msg.id
		  WHERE n.res_partner_id = $1
		    AND (n.is_read = false OR n.is_read IS NULL)
		    AND msg.model = $2
		    AND msg.res_id = ANY($3)
		    AND msg.message_type <> 'user_notification'
		  GROUP BY msg.res_id`,
		partnerID, model, ids)
	if err != nil {
		return nil, fmt.Errorf("failed to count unread notifications: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var resID, count int64
		if err := rows.Scan(&resID, &count); err != nil {
			return nil, fmt.Errorf("failed to scan unread notification count: %w", err)
		}
		counts[resID] = count
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate unread notification counts: %w", err)
	}
	return counts, nil
}

// mailCreateNotifications creates one mail.notification row per recipient of a
// posted message, reproducing the pinned reference's rule measured for
// MAIL-001c/MAIL-001d: a recipient is a follower of the record subscribed to
// the message's subtype (the reference's _notify_get_recipients), the author is
// excluded (message_post notifies nobody by default), inactive partners are
// skipped and a message with no subtype notifies nobody.
//
// MAIL-001d: the reference partitions the recipients by their chosen
// notification type. _notify_get_recipients classifies a partner with an active
// user as 'inbox' and everyone else as 'email'; _notify_thread_by_inbox then
// creates the inbox row in the 'sent' state with is_read/read_date unset
// (unread), while _notify_thread_by_email creates an already-read 'email' row
// ('ready', is_read true, read_date stamped) that never counts as needaction.
// godo does not model the per-user notification preference, so a follower whose
// partner has an active res.users row gets the inbox row the measured reference
// creates for an inbox-preferring user, and a partner without a user keeps the
// e-mail row. Outgoing e-mail is still out of scope.
func mailCreateNotifications(ctx context.Context, pool *db.Pool, model string, resID, messageID, subtypeID, authorID int64) error {
	if subtypeID <= 0 {
		return nil
	}
	recipients, err := pool.Query(ctx,
		`SELECT DISTINCT f.partner_id,
		        EXISTS (
		            SELECT 1 FROM res_users u
		             WHERE u.partner_id = f.partner_id AND u.active IS NOT FALSE
		        ) AS has_user
		   FROM `+mailFollowersTable+` f
		   JOIN `+mailFollowerSubtypeRelTable+` rel
		     ON rel.`+mailFollowerSubtypeRelOwn+` = f.id
		    AND rel.`+mailFollowerSubtypeRelOther+` = $3
		   JOIN res_partner p ON p.id = f.partner_id AND p.active IS NOT FALSE
		  WHERE f.res_model = $1 AND f.res_id = $2 AND f.partner_id <> $4`,
		model, resID, subtypeID, authorID)
	if err != nil {
		return fmt.Errorf("failed to read message notification recipients: %w", err)
	}
	defer recipients.Close()

	type mailRecipient struct {
		partnerID int64
		hasUser   bool
	}
	rows := []mailRecipient{}
	for recipients.Next() {
		var recipient mailRecipient
		if err := recipients.Scan(&recipient.partnerID, &recipient.hasUser); err != nil {
			return fmt.Errorf("failed to scan message notification recipient: %w", err)
		}
		rows = append(rows, recipient)
	}
	if err := recipients.Err(); err != nil {
		return fmt.Errorf("failed to iterate message notification recipients: %w", err)
	}
	for _, recipient := range rows {
		var (
			status   string
			kind     string
			isRead   bool
			readDate interface{}
		)
		if recipient.hasUser {
			// The reference's _notify_thread_by_inbox row: sent, unread.
			status, kind, isRead, readDate = "sent", "inbox", false, nil
		} else {
			// The reference's _notify_thread_by_email row: ready, already read.
			status, kind, isRead, readDate = "ready", "email", true, time.Now()
		}
		if _, err := pool.Exec(ctx,
			`INSERT INTO `+mailNotificationTable+`
				(author_id, mail_message_id, notification_status, notification_type, res_partner_id, is_read, read_date)
			 VALUES ($1, $2, $3, $4, $5, $6, $7)`,
			mailNullableID(authorID), messageID, status, kind, recipient.partnerID, isRead, readDate); err != nil {
			return fmt.Errorf("failed to create mail notification for partner %d: %w", recipient.partnerID, err)
		}
	}
	return nil
}

// mailEnsureFollower inserts a mail_followers row unless the partner already
// follows the record, and links the follower to its subtypes.
//
// subtypeIDs mirrors the reference's message_subscribe subtype_ids: an empty
// list is the reference's "no subtypes given" case, so a new follower is linked
// to the default non-internal subtypes (mail.message.subtype.default = true)
// and an existing follower is left untouched; a non-empty list replaces the
// follower's subtypes with exactly those ids (the reference's 'replace' policy
// when subtypes are given).
func mailEnsureFollower(ctx context.Context, pool *db.Pool, model string, resID, partnerID int64, subtypeIDs []int64) error {
	var followerID int64
	err := pool.QueryRow(ctx,
		`SELECT id FROM `+mailFollowersTable+`
		  WHERE res_model = $1 AND res_id = $2 AND partner_id = $3`,
		model, resID, partnerID).Scan(&followerID)
	if err == nil {
		if len(subtypeIDs) == 0 {
			return nil
		}
		return mailReplaceFollowerSubtypes(ctx, pool, followerID, subtypeIDs)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("failed to check mail follower: %w", err)
	}
	if err := pool.QueryRow(ctx,
		`INSERT INTO `+mailFollowersTable+` (res_model, res_id, partner_id) VALUES ($1, $2, $3) RETURNING id`,
		model, resID, partnerID).Scan(&followerID); err != nil {
		return fmt.Errorf("failed to add mail follower: %w", err)
	}
	if len(subtypeIDs) == 0 {
		return mailLinkDefaultFollowerSubtypes(ctx, pool, followerID)
	}
	return mailReplaceFollowerSubtypes(ctx, pool, followerID, subtypeIDs)
}

// mailLinkDefaultFollowerSubtypes links a follower to the reference's default
// subtypes: every mail.message.subtype with default = true and internal =
// false. On a res.partner follower that is the Discussions subtype
// (mail.mt_comment).
func mailLinkDefaultFollowerSubtypes(ctx context.Context, pool *db.Pool, followerID int64) error {
	if _, err := pool.Exec(ctx,
		`INSERT INTO `+mailFollowerSubtypeRelTable+` (`+mailFollowerSubtypeRelOwn+`, `+mailFollowerSubtypeRelOther+`)
		 SELECT $1, id FROM `+mailMessageSubtypeTable+` WHERE internal = false AND "default" = true
		 ON CONFLICT DO NOTHING`, followerID); err != nil {
		return fmt.Errorf("failed to link default mail follower subtypes: %w", err)
	}
	return nil
}

// mailReplaceFollowerSubtypes replaces a follower's subtype links with exactly
// the given ids, the reference's 'replace' policy for message_subscribe.
func mailReplaceFollowerSubtypes(ctx context.Context, pool *db.Pool, followerID int64, subtypeIDs []int64) error {
	if _, err := pool.Exec(ctx,
		`DELETE FROM `+mailFollowerSubtypeRelTable+` WHERE `+mailFollowerSubtypeRelOwn+` = $1`, followerID); err != nil {
		return fmt.Errorf("failed to clear mail follower subtypes: %w", err)
	}
	for _, subtypeID := range subtypeIDs {
		if _, err := pool.Exec(ctx,
			`INSERT INTO `+mailFollowerSubtypeRelTable+` (`+mailFollowerSubtypeRelOwn+`, `+mailFollowerSubtypeRelOther+`)
			 VALUES ($1, $2) ON CONFLICT DO NOTHING`, followerID, subtypeID); err != nil {
			return fmt.Errorf("failed to link mail follower subtype %d: %w", subtypeID, err)
		}
	}
	return nil
}

// mailSubtypeIDByXMLID resolves an ir_model_data xmlid such as
// "mail.mt_comment" to the mail.message.subtype id it points at. An unknown
// xmlid yields 0, which is stored as NULL, matching an unset subtype.
func mailSubtypeIDByXMLID(ctx context.Context, pool *db.Pool, xmlid string) (int64, error) {
	module, name, ok := strings.Cut(xmlid, ".")
	if !ok || module == "" || name == "" {
		return 0, nil
	}
	var subtypeID sql.NullInt64
	if err := pool.QueryRow(ctx,
		`SELECT res_id FROM `+mailIRModelDataTable+` WHERE module = $1 AND name = $2`,
		module, name).Scan(&subtypeID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("failed to resolve subtype xmlid %q: %w", xmlid, err)
	}
	return subtypeID.Int64, nil
}

// mailAuthorPartnerID is the calling user's partner (res_users.partner_id).
// A call without an environment or from a user with no partner yields 0, which
// is stored as NULL.
func mailAuthorPartnerID(ctx context.Context, pool *db.Pool) (int64, error) {
	uid := mailEnvironmentUID(ctx)
	if uid <= 0 {
		return 0, nil
	}
	var partnerID sql.NullInt64
	if err := pool.QueryRow(ctx, `SELECT partner_id FROM res_users WHERE id = $1`, uid).Scan(&partnerID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("failed to resolve author partner: %w", err)
	}
	return partnerID.Int64, nil
}

// mailRecordDisplayName returns the record's display name the way the
// reference stamps record_name. display_name is a computed field for
// res.partner and friends, so it goes through the ORM read; a plain name
// column is the fallback when no compute is registered.
func mailRecordDisplayName(ctx context.Context, pool *db.Pool, reg *registry.Registry, model string, id int64) (string, error) {
	modelDef, ok := reg.Get(model)
	if !ok {
		return "", nil
	}
	records, err := operations.Read(ctx, pool, reg, model, modelDef.Table(), []int64{id}, operations.LabelReadFields(modelDef))
	if err == nil && len(records) > 0 {
		if name, _ := records[0]["display_name"].(string); name != "" {
			return name, nil
		}
		if name, _ := records[0]["name"].(string); name != "" {
			return name, nil
		}
	}
	var name sql.NullString
	if err := pool.QueryRow(ctx, fmt.Sprintf(`SELECT name FROM %s WHERE id = $1`, modelDef.Table()), id).Scan(&name); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("failed to resolve record name: %w", err)
	}
	return name.String, nil
}

// mailEnvironmentUID is the uid of the environment bound to the context.
func mailEnvironmentUID(ctx context.Context) int64 {
	envObj, ok := env.FromContext(ctx)
	if !ok || envObj == nil {
		return 0
	}
	return envObj.UID()
}

// mailStringArgument reads a positional argument, falling back to the kwarg.
func mailStringArgument(args []interface{}, kwargs map[string]interface{}, index int, key string) string {
	if len(args) > index {
		if s, ok := args[index].(string); ok {
			return s
		}
	}
	if kwargs != nil {
		if s, ok := kwargs[key].(string); ok {
			return s
		}
	}
	return ""
}

// mailStringArgumentDefault reads a positional argument, then the kwarg, then
// the reference default.
func mailStringArgumentDefault(args []interface{}, kwargs map[string]interface{}, index int, key, fallback string) string {
	if value := mailStringArgument(args, kwargs, index, key); value != "" {
		return value
	}
	return fallback
}

// mailPartnerIDsArgument reads message_subscribe/message_unsubscribe's
// partner_ids from either the positional argument or the kwarg.
func mailPartnerIDsArgument(args []interface{}, kwargs map[string]interface{}) []int64 {
	if len(args) > 0 {
		if id := mailToInt64(args[0]); id > 0 {
			return []int64{id}
		}
		if ids := mailToInt64List(args[0]); len(ids) > 0 {
			return ids
		}
	}
	if kwargs != nil {
		if ids := mailToInt64List(kwargs["partner_ids"]); len(ids) > 0 {
			return ids
		}
	}
	return nil
}

// mailSubtypeIDsArgument reads message_subscribe's optional subtype_ids from
// the second positional argument or the subtype_ids kwarg. An absent or empty
// value means the reference computes the default subtypes; a non-empty list is
// stored as given and replaces the follower's existing subtypes.
func mailSubtypeIDsArgument(args []interface{}, kwargs map[string]interface{}) []int64 {
	if len(args) > 1 {
		if ids := mailToInt64List(args[1]); len(ids) > 0 {
			return ids
		}
	}
	if kwargs != nil {
		if ids := mailToInt64List(kwargs["subtype_ids"]); len(ids) > 0 {
			return ids
		}
	}
	return nil
}

// mailAttachmentIDsArgument reads message_post's attachment_ids, the reference's
// argument for attaching existing ir.attachment records, from the kwarg. The
// reference's legacy `attachments` (a list of [name, datas] pairs) is also
// accepted when it carries numeric ids; the non-numeric pair form is ignored,
// because godo stores attachments through ir.attachment, not inline.
func mailAttachmentIDsArgument(kwargs map[string]interface{}) []int64 {
	if kwargs == nil {
		return nil
	}
	if ids := mailToInt64List(kwargs["attachment_ids"]); len(ids) > 0 {
		return ids
	}
	return mailToInt64List(kwargs["attachments"])
}

func mailToInt64List(value interface{}) []int64 {
	items, ok := value.([]interface{})
	if !ok {
		if ids, ok := value.([]int64); ok {
			return ids
		}
		return nil
	}
	ids := make([]int64, 0, len(items))
	for _, item := range items {
		if id := mailToInt64(item); id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

func mailToInt64(value interface{}) int64 {
	switch v := value.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case float64:
		return int64(v)
	case float32:
		return int64(v)
	}
	return 0
}

func mailNullableID(id int64) interface{} {
	if id <= 0 {
		return nil
	}
	return id
}

func mailNullableString(value string) interface{} {
	if value == "" {
		return nil
	}
	return value
}

// mailActivityTypeDefaults is the stored slice of a mail.activity.type row that
// activity_schedule needs to fill an activity's defaults.
type mailActivityTypeDefaults struct {
	ID            int64
	Name          string
	Summary       string
	DefaultNote   string
	DefaultUserID int64
	DelayCount    int64
	DelayUnit     string
	KeepDone      bool
}

// mailActivityTypeIDByXMLID resolves an ir_model_data xmlid such as
// "mail.mail_activity_data_todo" to the mail.activity.type id it points at. An
// unknown xmlid yields 0.
func mailActivityTypeIDByXMLID(ctx context.Context, pool *db.Pool, xmlid string) (int64, error) {
	module, name, ok := strings.Cut(xmlid, ".")
	if !ok || module == "" || name == "" {
		return 0, nil
	}
	var id sql.NullInt64
	if err := pool.QueryRow(ctx,
		`SELECT res_id FROM `+mailIRModelDataTable+` WHERE module = $1 AND name = $2 AND model = 'mail.activity.type'`,
		module, name).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("failed to resolve activity type xmlid %q: %w", xmlid, err)
	}
	return id.Int64, nil
}

// mailActivityTypeFacts reads the stored defaults of an activity type.
func mailActivityTypeFacts(ctx context.Context, pool *db.Pool, typeID int64) (mailActivityTypeDefaults, error) {
	var facts mailActivityTypeDefaults
	var summary, note sql.NullString
	var defaultUserID sql.NullInt64
	var delayUnit sql.NullString
	if err := pool.QueryRow(ctx, `
		SELECT id, name, summary, default_note, default_user_id, COALESCE(delay_count, 0), delay_unit, COALESCE(keep_done, false)
		FROM `+mailActivityTypeTable+` WHERE id = $1`, typeID).Scan(
		&facts.ID, &facts.Name, &summary, &note, &defaultUserID, &facts.DelayCount, &delayUnit, &facts.KeepDone,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return facts, nil
		}
		return facts, fmt.Errorf("failed to read activity type %d: %w", typeID, err)
	}
	facts.Summary = summary.String
	facts.DefaultNote = note.String
	facts.DefaultUserID = defaultUserID.Int64
	facts.DelayUnit = delayUnit.String
	return facts, nil
}

// mailIDArgument reads a many2one id from a positional argument or the kwarg.
func mailIDArgument(args []interface{}, kwargs map[string]interface{}, index int, key string) int64 {
	if len(args) > index {
		if id := mailToInt64(args[index]); id > 0 {
			return id
		}
	}
	if kwargs != nil {
		if id := mailToInt64(kwargs[key]); id > 0 {
			return id
		}
	}
	return 0
}

// mailActivitySchedule implements the stored slice of the reference's
// mail.thread.activity_schedule. The reference takes act_type_xmlid,
// date_deadline, summary, note, res_id and user_id; the same values are read
// from the kwargs or the matching positional slots.
func mailActivitySchedule(ctx context.Context, pool *db.Pool, reg *registry.Registry, model string, resID int64, args []interface{}, kwargs map[string]interface{}) (int64, error) {
	typeXMLID := mailStringArgument(args, kwargs, 0, "act_type_xmlid")
	var typeID int64
	var err error
	if typeXMLID != "" {
		// The reference resolves the xmlid and silently falls back to the
		// default type when it does not exist (ir.model.data._xmlid_to_res_id
		// with raise_if_not_found=False).
		typeID, err = mailActivityTypeIDByXMLID(ctx, pool, typeXMLID)
		if err != nil {
			return 0, err
		}
	} else if kwargs != nil {
		typeID = mailToInt64(kwargs["activity_type_id"])
	}
	if typeID == 0 {
		typeID, err = mailActivityTypeIDByXMLID(ctx, pool, mailDefaultActivityTypeXMLID)
		if err != nil {
			return 0, err
		}
	}
	if typeID == 0 {
		return 0, &operations.ClassifiedError{Class: operations.OdooUserError,
			Message: "no mail.activity.type available"}
	}
	facts, err := mailActivityTypeFacts(ctx, pool, typeID)
	if err != nil {
		return 0, err
	}

	summary := mailStringArgument(args, kwargs, 2, "summary")
	if summary == "" {
		summary = facts.Summary
	}
	note := mailStringArgument(args, kwargs, 3, "note")
	if note == "" {
		note = facts.DefaultNote
	}
	userID := mailIDArgument(args, kwargs, 5, "user_id")
	if userID <= 0 {
		userID = facts.DefaultUserID
	}
	if userID <= 0 {
		userID = mailEnvironmentUID(ctx)
	}

	deadline := mailStringArgument(args, kwargs, 1, "date_deadline")
	// The reference defaults a missing date_deadline to today (fields.Date.context_today),
	// not to today + the type's delay; delay drives the reminder cron, which godo
	// does not build. godo uses UTC where the reference uses the user's timezone.
	dueDate := time.Now().UTC()
	if deadline != "" {
		parsed, parseErr := time.Parse("2006-01-02", deadline)
		if parseErr != nil {
			parsed, parseErr = time.Parse(time.RFC3339, deadline)
		}
		if parseErr != nil {
			return 0, &operations.ClassifiedError{Class: operations.OdooValidationError,
				Message: fmt.Sprintf("invalid date_deadline %q", deadline)}
		}
		dueDate = parsed
	}

	uid := mailEnvironmentUID(ctx)
	// MAIL-002l: the reference stores res_name, the display name of the record
	// the activity is attached to, computed when the activity is created. This
	// path inserts with raw SQL, so the ORM's stored-computed lifecycle does
	// not run; resolve and store the value here.
	resName, err := mailRecordDisplayName(ctx, pool, reg, model, resID)
	if err != nil {
		return 0, err
	}
	var activityID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO `+mailActivityTable+`
			(res_model, res_id, res_name, activity_type_id, summary, note, date_deadline, user_id, active, create_uid, write_uid)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, true, $9, $9)
		RETURNING id`,
		model, resID, mailNullableString(resName), mailNullableID(typeID), mailNullableString(summary), mailNullableString(note),
		dueDate, mailNullableID(userID), mailNullableID(uid),
	).Scan(&activityID); err != nil {
		return 0, fmt.Errorf("failed to create mail activity: %w", err)
	}
	return activityID, nil
}

// registerMailActivityMethods wires mail.activity's action_feedback, the
// reference method that completes one or more activities: it posts the
// activity's feedback on the attached record, follows the author, and either
// deletes the activity or keeps it inactive with date_done set when the type's
// keep_done is true. The reference's "next activity" chaining, the calendar
// event and the reschedule flow are not built.
func registerMailActivityMethods(dbPool *db.Pool, reg *registry.Registry) {
	methodRegistry := registry.GetMethodRegistry()
	if methodRegistry == nil {
		return
	}
	methodRegistry.Register("mail.activity", "action_feedback", func(ctx context.Context, ids []int64, args []interface{}, kwargs map[string]interface{}) (interface{}, error) {
		if len(ids) == 0 {
			return nil, nil
		}
		feedback := mailStringArgument(args, kwargs, 0, "feedback")
		pool := poolFor(ctx, dbPool)
		subtypeID, err := mailSubtypeIDByXMLID(ctx, pool, mailActivitiesSubtypeXMLID)
		if err != nil {
			return nil, err
		}
		authorID, err := mailAuthorPartnerID(ctx, pool)
		if err != nil {
			return nil, err
		}
		uid := mailEnvironmentUID(ctx)

		var firstMessageID int64
		for i, id := range ids {
			var resModel string
			var resID, typeID, assigneeID int64
			var summary, note sql.NullString
			if err := pool.QueryRow(ctx, `
				SELECT COALESCE(res_model, ''), COALESCE(res_id, 0), COALESCE(activity_type_id, 0), COALESCE(user_id, 0), summary, note
				FROM `+mailActivityTable+` WHERE id = $1`, id).Scan(&resModel, &resID, &typeID, &assigneeID, &summary, &note); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return nil, &operations.ClassifiedError{Class: operations.OdooUserError,
						Message: fmt.Sprintf("mail.activity %d does not exist", id)}
				}
				return nil, fmt.Errorf("failed to read mail activity %d: %w", id, err)
			}

			// The reference exempts the activity's assignee (who can reach the
			// activity even when the document itself is hidden, e.g. a lead
			// another salesman owns) and otherwise checks the caller's access
			// to the document before completing the activity.
			if assigneeID != uid && resModel != "" && resID > 0 {
				if err := mailRequireDocumentAccess(ctx, pool, reg, resModel, resID, security.PermWrite); err != nil {
					return nil, err
				}
			}

			typeName := ""
			keepDone := false
			if typeID > 0 {
				facts, err := mailActivityTypeFacts(ctx, pool, typeID)
				if err != nil {
					return nil, err
				}
				typeName = facts.Name
				keepDone = facts.KeepDone
			}

			recordName := ""
			if resModel != "" && resID > 0 {
				recordName, err = mailRecordDisplayName(ctx, pool, reg, resModel, resID)
				if err != nil {
					return nil, err
				}
			}

			body := mailActivityFeedbackBody(typeName, summary.String, note.String, feedback)
			var messageID int64
			if err := pool.QueryRow(ctx, `
				INSERT INTO `+mailMessageTable+`
					(model, res_id, body, message_type, subtype_id, author_id, date, record_name, create_uid, write_uid)
				VALUES ($1, $2, $3, 'notification', $4, $5, CURRENT_TIMESTAMP, $6, $7, $7)
				RETURNING id`,
				resModel, resID, body, mailNullableID(subtypeID), mailNullableID(authorID), recordName, mailNullableID(uid),
			).Scan(&messageID); err != nil {
				return nil, fmt.Errorf("failed to post the activity feedback message: %w", err)
			}
			if authorID > 0 && resModel != "" && resID > 0 {
				if err := mailEnsureFollower(ctx, pool, resModel, resID, authorID, nil); err != nil {
					return nil, err
				}
			}

			if keepDone {
				if _, err := pool.Exec(ctx,
					`UPDATE `+mailActivityTable+` SET active = false, date_done = CURRENT_DATE, write_date = CURRENT_TIMESTAMP WHERE id = $1`,
					id); err != nil {
					return nil, fmt.Errorf("failed to mark mail activity %d done: %w", id, err)
				}
			} else {
				if _, err := pool.Exec(ctx, `DELETE FROM `+mailActivityTable+` WHERE id = $1`, id); err != nil {
					return nil, fmt.Errorf("failed to complete mail activity %d: %w", id, err)
				}
			}
			if i == 0 {
				firstMessageID = messageID
			}
		}
		if firstMessageID == 0 {
			return false, nil
		}
		return firstMessageID, nil
	})
}

// registerMailActivityState wires the reference's non-stored mail.activity.state
// compute (mail_activity.py:149). The field is declared in the mail module with
// the reference's four values and order; this only registers the compute against
// the live model. No column is written and no migration is involved.
func registerMailActivityState(dbPool *db.Pool, reg *registry.Registry) {
	modelDef, ok := reg.Get("mail.activity")
	if !ok {
		return
	}
	if _, ok := modelDef.Fields()["state"]; !ok {
		return
	}
	_ = computed.RegisterComputedField(modelDef, "state", "_compute_state", []string{"active", "date_deadline"},
		func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
			return mailActivityStateForRecord(ctx, poolFor(ctx, dbPool), recordID, record)
		})
}

// registerMailActivityResName wires the reference's stored mail.activity.res_name
// compute (mail_activity.py:68,144):
//
//	res_name = fields.Char('Document Name', compute='_compute_res_name',
//	                       compute_sudo=True, store=True)
//
//	@api.depends('res_model', 'res_id')
//	def _compute_res_name(self):
//	    for activity in self:
//	        activity.res_name = activity.res_model and \
//	            self.env[activity.res_model].browse(activity.res_id).display_name
//
// The field declaration (char, "Document Name", readonly, store, depends on
// res_model/res_id) lives in modules/mail/models/mail_models.go and migration
// 000014 adds its column. Measured on the pinned reference: res_name is the
// related record's display_name at create time; renaming the related record
// afterwards leaves it stale, because res_model/res_id did not change. The
// reference recomputes only when those two fields are written, which the stored
// compute's dependencies reproduce here.
//
// Recorded divergence: godo's write path marks every stored computed field on
// any write to mail.activity, so an unrelated write (for example summary) also
// refreshes res_name, while the reference leaves the stale value until
// res_model/res_id changes. And where the reference raises MissingError when
// res_name is recomputed against a res_id that names no record, godo's
// mailRecordDisplayName yields "" and this compute writes NULL; that path is
// only reachable when res_id points at a deleted record and is recorded rather
// than reproduced.
func registerMailActivityResName(dbPool *db.Pool, reg *registry.Registry) {
	modelDef, ok := reg.Get("mail.activity")
	if !ok {
		return
	}
	if _, ok := modelDef.Fields()["res_name"]; !ok {
		return
	}
	_ = computed.RegisterComputedField(modelDef, "res_name", "_compute_res_name", []string{"res_model", "res_id"},
		func(ctx context.Context, recordID int64, record map[string]interface{}) (interface{}, error) {
			model, _ := record["res_model"].(string)
			if model == "" {
				return nil, nil
			}
			resID := relationID(record["res_id"])
			if resID <= 0 {
				return nil, nil
			}
			name, err := mailRecordDisplayName(ctx, poolFor(ctx, dbPool), reg, model, resID)
			if err != nil {
				return nil, err
			}
			if name == "" {
				return nil, nil
			}
			return name, nil
		})
}

// mailActivityStateForRecord answers the reference's _compute_state: 'done' for
// an archived activity (active is false) and otherwise a comparison of
// date_deadline with today -- 'overdue' before today, 'today' on it, 'planned'
// after it. Measured on the pinned reference: yesterday/today/tomorrow give
// overdue/today/planned, writing date_done leaves the state unchanged, and
// active=false gives 'done'.
//
// The reference resolves "today" in the assigned user's timezone when
// user_id.tz is set (_compute_state_from_date with record.user_id.sudo().tz), so
// a deadline that is yesterday in UTC reads 'today' for an assignee in
// Pacific/Midway. The reference also declares a stored related mail.activity
// user_tz. godo has a res.users.tz column but no mail.activity.user_tz, and this
// compute ignores tz entirely, so it can only resolve in UTC. That is the
// reference's own fallback when tz is unset -- the pinned admin's tz is NULL on
// both sides, which is what the differential pins -- but an activity assigned to
// a user with a non-UTC tz diverges; recorded, not built here.
func mailActivityStateForRecord(ctx context.Context, pool *db.Pool, recordID int64, record map[string]interface{}) (interface{}, error) {
	active, activeOK := mailActivityActiveValue(record["active"])
	deadline, deadlineOK := mailActivityDeadlineValue(record["date_deadline"])
	if !activeOK || !deadlineOK {
		if pool == nil || recordID <= 0 {
			return nil, nil
		}
		var activeColumn sql.NullBool
		var deadlineColumn sql.NullString
		err := pool.QueryRow(ctx,
			`SELECT active, date_deadline::text FROM `+mailActivityTable+` WHERE id = $1`, recordID).
			Scan(&activeColumn, &deadlineColumn)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, fmt.Errorf("failed to compute mail.activity.state: %w", err)
		}
		if !activeOK {
			// The reference defaults active to True; a NULL column is treated
			// the same way rather than as an archived row.
			active = !activeColumn.Valid || activeColumn.Bool
		}
		if !deadlineOK {
			deadline = deadlineColumn.String
		}
	}
	if !active {
		return "done", nil
	}
	if deadline == "" {
		// The reference's _compute_state only assigns a state to records whose
		// date_deadline is set; godo's column is required, so this is a guard.
		return nil, nil
	}
	due, err := time.Parse("2006-01-02", deadline)
	if err != nil {
		return nil, nil
	}
	now := time.Now().UTC()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	diff := int(due.Sub(today).Hours() / 24)
	switch {
	case diff == 0:
		return "today", nil
	case diff < 0:
		return "overdue", nil
	default:
		return "planned", nil
	}
}

// mailActivityActiveValue interprets a record's active as the reference's
// boolean, reporting whether the value was present at all.
func mailActivityActiveValue(value interface{}) (bool, bool) {
	switch typed := value.(type) {
	case bool:
		return typed, true
	case string:
		return typed != "" && typed != "false" && typed != "False", true
	case []byte:
		return mailActivityActiveValue(string(typed))
	default:
		return false, false
	}
}

// mailActivityDeadlineValue normalizes a record's date_deadline to its calendar
// day ("YYYY-MM-DD"), reporting whether the value was present at all.
func mailActivityDeadlineValue(value interface{}) (string, bool) {
	switch typed := value.(type) {
	case string:
		if typed == "" || typed == "false" || typed == "False" {
			return "", true
		}
		if len(typed) >= 10 {
			return typed[:10], true
		}
		return typed, true
	case []byte:
		return mailActivityDeadlineValue(string(typed))
	case time.Time:
		if typed.IsZero() {
			return "", true
		}
		return typed.Format("2006-01-02"), true
	default:
		return "", false
	}
}

// mailActivityFeedbackBody renders the body action_feedback posts. It mirrors
// the visible structure of the reference's mail.message_activity_done template
// ("<type> done[: summary]", then "Original note:" and "Feedback:" sections)
// so the posted message reads the same. The reference's icon span and its
// "originally assigned to <user>" suffix when the assignee is not the actor are
// not built; godo stores the same text content, not byte-identical markup.
func mailActivityFeedbackBody(typeName, summary, note, feedback string) string {
	var builder strings.Builder
	builder.WriteString("<div><p>")
	builder.WriteString(html.EscapeString(typeName))
	builder.WriteString(" done")
	if summary != "" {
		builder.WriteString(": ")
		builder.WriteString(html.EscapeString(summary))
	}
	builder.WriteString("</p>")
	trimmedNote := strings.TrimSpace(note)
	if trimmedNote != "" && trimmedNote != "<p><br></p>" {
		builder.WriteString("<div>Original note:</div><div>")
		builder.WriteString(note)
		builder.WriteString("</div>")
	}
	if trimmedFeedback := strings.TrimSpace(feedback); trimmedFeedback != "" {
		builder.WriteString("<div>Feedback:</div><div>")
		builder.WriteString(html.EscapeString(trimmedFeedback))
		builder.WriteString("</div>")
	}
	builder.WriteString("</div>")
	return builder.String()
}

// MAIL-002d: mail.template rendering for message_post_with_source.

// mailTemplateData is the subset of mail.template message_post_with_source
// needs: the subject and body templates, the engine they ask for, the stored
// recipients and the attachments to carry onto the posted message.
type mailTemplateData struct {
	ID           int64
	Name         string
	Model        string
	Subject      string
	BodyHTML     string
	RenderEngine string

	// MAIL-002i: the reference's recipient fields, stored and reported but not
	// delivered. partner_to is the raw char the reference keeps -- a
	// comma-separated list of partner ids, rendered with the inline engine and
	// resolved to partner_ids at send time; email_to is the raw comma-separated
	// address char; use_default_to asks the send path to fall back to the
	// record's default recipients. Once outgoing mail exists these drive the
	// mail.mail recipients (rendered partner_to -> partner_ids, email_to ->
	// email addresses with use_default_to filling what partner_to/email_to did
	// not supply); with no send path they are read only so a later slice does
	// not have to re-measure them.
	EmailTo       string
	PartnerTo     string
	UseDefaultTo  bool
	AttachmentIDs []int64
}

// mailPostRecordMessage writes one mail.message on (model, id) inside the
// caller's transaction and performs the subscriber and realtime side effects
// message_post and message_post_with_source share. subject is stored when
// non-empty (message_post leaves it NULL, the reference's behaviour when no
// template is involved).
func mailPostRecordMessage(ctx context.Context, pool, dbPool *db.Pool, reg *registry.Registry, model string, id int64, body, messageType string, subtypeID, authorID, uid int64, subject string) (int64, error) {
	if err := mailRequireDocumentAccess(ctx, pool, reg, model, id, security.PermWrite); err != nil {
		return 0, err
	}
	recordName, err := mailRecordDisplayName(ctx, pool, reg, model, id)
	if err != nil {
		return 0, err
	}
	var messageID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO `+mailMessageTable+`
			(model, res_id, body, message_type, subtype_id, author_id, date, record_name, create_uid, write_uid)
		VALUES ($1, $2, $3, $4, $5, $6, CURRENT_TIMESTAMP, $7, $8, $9)
		RETURNING id`,
		model, id, body, messageType, mailNullableID(subtypeID), mailNullableID(authorID), recordName,
		mailNullableID(uid), mailNullableID(uid),
	).Scan(&messageID); err != nil {
		return 0, fmt.Errorf("failed to create mail message: %w", err)
	}
	if subject != "" {
		if _, err := pool.Exec(ctx,
			`UPDATE `+mailMessageTable+` SET subject = $1 WHERE id = $2`, subject, messageID); err != nil {
			return 0, fmt.Errorf("failed to store the mail message subject: %w", err)
		}
	}
	// The reference subscribes the author when the message is created, but only
	// if they are not a follower already.
	if authorID > 0 {
		if err := mailEnsureFollower(ctx, pool, model, id, authorID, nil); err != nil {
			return 0, err
		}
	}
	// MAIL-001c: notify the record's followers subscribed to the message's
	// subtype, excluding the author, as the reference's _notify_thread does.
	if err := mailCreateNotifications(ctx, pool, model, id, messageID, subtypeID, authorID); err != nil {
		return 0, err
	}
	// BUS-001a: queue one realtime notification per follower, each on the
	// follower partner's own channel. The queue runs once the post has
	// committed, so a rollback leaves no notification.
	if err := publishMessageNotifications(ctx, dbPool, model, id, messageID, body, messageType); err != nil {
		return 0, err
	}
	return messageID, nil
}

// mailSourceRefArgument reads message_post_with_source's source_ref from the
// first positional argument or the source_ref kwarg.
func mailSourceRefArgument(args []interface{}, kwargs map[string]interface{}) interface{} {
	if len(args) > 0 && args[0] != nil {
		return args[0]
	}
	if kwargs != nil {
		if value, ok := kwargs["source_ref"]; ok && value != nil {
			return value
		}
	}
	return nil
}

// mailTemplateIDFromRef resolves a source_ref to a mail.template id. Over RPC
// a recordset arrives as its id (a JSON number) and a caller may also pass the
// template's external id, the reference's other supported source. The
// reference also accepts an ir.ui.view xmlid; godo only implements template
// sources, so anything else is a clear error.
func mailTemplateIDFromRef(ctx context.Context, pool *db.Pool, ref interface{}) (int64, error) {
	switch typed := ref.(type) {
	case nil:
		return 0, errors.New("message_post_with_source requires a mail.template source_ref")
	case string:
		module, name, ok := strings.Cut(typed, ".")
		if !ok || module == "" || name == "" {
			return 0, fmt.Errorf("message_post_with_source source_ref %q is not a mail.template xmlid (module.name)", typed)
		}
		var id int64
		err := pool.QueryRow(ctx,
			`SELECT res_id FROM `+mailIRModelDataTable+` WHERE module = $1 AND name = $2 AND model = 'mail.template'`,
			module, name).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, fmt.Errorf("message_post_with_source found no mail.template external id %q", typed)
		}
		if err != nil {
			return 0, fmt.Errorf("failed to resolve mail template xmlid %q: %w", typed, err)
		}
		return id, nil
	case float64:
		return int64(typed), nil
	case int64:
		return typed, nil
	case int:
		return int64(typed), nil
	case []interface{}:
		if len(typed) == 0 {
			return 0, errors.New("message_post_with_source requires a mail.template source_ref")
		}
		return mailTemplateIDFromRef(ctx, pool, typed[0])
	case map[string]interface{}:
		return mailTemplateIDFromRef(ctx, pool, typed["id"])
	default:
		return 0, fmt.Errorf("message_post_with_source source_ref has unsupported type %T; pass a mail.template id or xmlid", ref)
	}
}

// mailResolvePostSourceTemplate reads the template behind a source_ref.
func mailResolvePostSourceTemplate(ctx context.Context, pool *db.Pool, ref interface{}) (*mailTemplateData, error) {
	id, err := mailTemplateIDFromRef(ctx, pool, ref)
	if err != nil {
		return nil, err
	}
	var (
		name, subject, body, engine, tplModel, emailTo, partnerTo sql.NullString
		modelID                                                   sql.NullInt64
		useDefaultTo                                              sql.NullBool
	)
	err = pool.QueryRow(ctx, `
		SELECT name, subject, body_html, render_engine, model, model_id,
		       email_to, partner_to, use_default_to
		  FROM `+mailTemplateTable+`
		 WHERE id = $1`, id).Scan(&name, &subject, &body, &engine, &tplModel, &modelID, &emailTo, &partnerTo, &useDefaultTo)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("mail template with id %d does not exist", id)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to read mail template %d: %w", id, err)
	}
	attachmentIDs, err := mailTemplateAttachmentIDs(ctx, pool, id)
	if err != nil {
		return nil, err
	}
	return &mailTemplateData{
		ID:            id,
		Name:          name.String,
		Model:         tplModel.String,
		Subject:       subject.String,
		BodyHTML:      body.String,
		RenderEngine:  engine.String,
		EmailTo:       emailTo.String,
		PartnerTo:     partnerTo.String,
		UseDefaultTo:  useDefaultTo.Bool,
		AttachmentIDs: attachmentIDs,
	}, nil
}

// mailTemplateAttachmentIDs reads the ir.attachment ids a template carries
// through the reference's email_template_attachment_rel junction. A template
// with no attachments returns nil.
func mailTemplateAttachmentIDs(ctx context.Context, pool *db.Pool, templateID int64) ([]int64, error) {
	rows, err := pool.Query(ctx,
		`SELECT `+mailTemplateAttachmentRelOther+`
		   FROM `+mailTemplateAttachmentRelTable+`
		  WHERE `+mailTemplateAttachmentRelOwn+` = $1
		  ORDER BY `+mailTemplateAttachmentRelOther, templateID)
	if err != nil {
		return nil, fmt.Errorf("failed to read the attachments of mail template %d: %w", templateID, err)
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var attachmentID int64
		if err := rows.Scan(&attachmentID); err != nil {
			return nil, fmt.Errorf("failed to scan the attachments of mail template %d: %w", templateID, err)
		}
		ids = append(ids, attachmentID)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read the attachments of mail template %d: %w", templateID, err)
	}
	return ids, nil
}

// mailRequireInlineTemplateEngine refuses the QWeb engines. The reference
// renders mail.template.body_html with QWeb by default; QWeb template
// rendering is an accepted exclusion (user decision 2026-09-14, TECH-004), so
// a template that asks for it fails loudly instead of posting an unrendered
// body.
func mailRequireInlineTemplateEngine(template *mailTemplateData) error {
	engine := strings.TrimSpace(template.RenderEngine)
	switch engine {
	case "", mailInlineTemplateEngine:
		return nil
	case mailQWebRenderEngine, mailQWebViewRenderEngine:
		return fmt.Errorf("cannot render mail template %q: render_engine %q renders its body with QWeb, which is an accepted exclusion (TECH-004); only the %q placeholder engine is implemented",
			template.Name, engine, mailInlineTemplateEngine)
	default:
		return fmt.Errorf("cannot render mail template %q: unsupported render_engine %q; only %q is implemented",
			template.Name, engine, mailInlineTemplateEngine)
	}
}

// mailInlineTemplateRegex matches the inline-template placeholder {{ ... }}.
var mailInlineTemplateRegex = regexp.MustCompile(`(?s)\{\{(.*?)\}\}`)

// mailRenderInlineTemplate substitutes every {{ object.<field> }} placeholder
// in source with the field's value read through the ORM for the given record.
// Placeholder values are HTML-escaped so a template cannot inject markup
// through a record's text field. The reference's broader Python-expression
// support is not implemented and a placeholder that is not that direct form is
// an error rather than a silent empty string.
func mailRenderInlineTemplate(ctx context.Context, pool *db.Pool, reg *registry.Registry, model string, id int64, source string) (string, error) {
	if source == "" {
		return "", nil
	}
	matches := mailInlineTemplateRegex.FindAllStringSubmatchIndex(source, -1)
	if len(matches) == 0 {
		return source, nil
	}
	var builder strings.Builder
	last := 0
	for _, match := range matches {
		builder.WriteString(source[last:match[0]])
		expression := strings.TrimSpace(source[match[2]:match[3]])
		value, err := mailRenderInlineExpression(ctx, pool, reg, model, id, expression)
		if err != nil {
			return "", err
		}
		builder.WriteString(html.EscapeString(value))
		last = match[1]
	}
	builder.WriteString(source[last:])
	return builder.String(), nil
}

// mailRenderInlineExpression resolves a single placeholder expression. Only
// the reference's direct {{ object.field }} form is implemented; the
// reference's broader Python expression support is an accepted limitation and
// a missing field is an error rather than an empty string, so a typo cannot
// silently post an empty subject.
func mailRenderInlineExpression(ctx context.Context, pool *db.Pool, reg *registry.Registry, model string, id int64, expression string) (string, error) {
	const prefix = "object."
	if !strings.HasPrefix(expression, prefix) || expression == prefix {
		return "", fmt.Errorf("cannot render inline-template placeholder %q: only {{ object.<field> }} placeholders are implemented", expression)
	}
	fieldName := expression[len(prefix):]
	if strings.ContainsAny(fieldName, ". [](){}") {
		return "", fmt.Errorf("cannot render inline-template placeholder %q: only a direct {{ object.<field> }} placeholder is implemented", expression)
	}
	modelDef, ok := reg.Get(model)
	if !ok {
		return "", fmt.Errorf("cannot render inline-template placeholder %q: model %q is not registered", expression, model)
	}
	if _, ok := modelDef.Fields()[fieldName]; !ok {
		return "", fmt.Errorf("cannot render inline-template placeholder %q: %s has no field %q", expression, model, fieldName)
	}
	record, err := operations.ReadOne(ctx, pool, reg, model, modelDef.Table(), id, []string{fieldName})
	if err != nil {
		return "", fmt.Errorf("cannot render inline-template placeholder %q: %w", expression, err)
	}
	value, ok := record[fieldName]
	if !ok {
		return "", fmt.Errorf("cannot render inline-template placeholder %q: %s record %d has no value for %q", expression, model, id, fieldName)
	}
	return mailInlineValueString(value), nil
}

// mailInlineValueString formats an ORM value the way the reference's inline
// engine stringifies it: NULL is empty, a boolean is Python's True/False, and
// a many2one is its display name.
func mailInlineValueString(value interface{}) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case []byte:
		return string(typed)
	case bool:
		if typed {
			return "True"
		}
		return "False"
	case time.Time:
		return typed.Format("2006-01-02 15:04:05")
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case []interface{}:
		if len(typed) >= 2 && typed[1] != nil {
			return fmt.Sprint(typed[1])
		}
		return ""
	default:
		return fmt.Sprint(value)
	}
}
