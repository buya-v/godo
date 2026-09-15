package models

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buya-v/godo/internal/bus"
	"github.com/buya-v/godo/internal/db"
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

	// mailDefaultMessageType and mailDefaultSubtypeXMLID are the reference's
	// message_post defaults when the caller does not pass them.
	mailDefaultMessageType  = "comment"
	mailDefaultSubtypeXMLID = "mail.mt_comment"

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
		registerMailCreateAutoFollow(reg, model)
		registerMailUnlinkCleanup(reg, model)
		registerMailMessagePartnerIDsSearch(model)
	}
	if reg.Exists("mail.activity") {
		registerMailActivityMethods(dbPool, reg)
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
		var firstMessageID int64
		for i, id := range ids {
			if err := mailRequireDocumentAccess(ctx, pool, reg, model, id, security.PermWrite); err != nil {
				return nil, err
			}
			recordName, err := mailRecordDisplayName(ctx, pool, reg, model, id)
			if err != nil {
				return nil, err
			}
			var messageID int64
			if err := pool.QueryRow(ctx, `
				INSERT INTO `+mailMessageTable+`
					(model, res_id, body, message_type, subtype_id, author_id, date, record_name, create_uid, write_uid)
				VALUES ($1, $2, $3, $4, $5, $6, CURRENT_TIMESTAMP, $7, $8, $9)
				RETURNING id`,
				model, id, escapedBody, messageType, mailNullableID(subtypeID), mailNullableID(authorID), recordName,
				mailNullableID(uid), mailNullableID(uid),
			).Scan(&messageID); err != nil {
				return nil, fmt.Errorf("failed to create mail message: %w", err)
			}
			if i == 0 {
				firstMessageID = messageID
			}
			// The reference subscribes the author when the message is created,
			// but only if they are not a follower already.
			if authorID > 0 {
				if err := mailEnsureFollower(ctx, pool, model, id, authorID, nil); err != nil {
					return nil, err
				}
			}
			// BUS-001a: queue one realtime notification per follower, each on
			// the follower partner's own channel. The queue runs once the
			// post has committed, so a rollback leaves no notification.
			if err := publishMessageNotifications(ctx, dbPool, model, id, messageID, escapedBody, messageType); err != nil {
				return nil, err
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
			activityID, err := mailActivitySchedule(ctx, pool, model, id, args, kwargs)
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
	records, err := operations.Read(ctx, pool, reg, model, modelDef.Table(), []int64{id}, []string{"display_name", "name"})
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
func mailActivitySchedule(ctx context.Context, pool *db.Pool, model string, resID int64, args []interface{}, kwargs map[string]interface{}) (int64, error) {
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
	var activityID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO `+mailActivityTable+`
			(res_model, res_id, activity_type_id, summary, note, date_deadline, user_id, active, create_uid, write_uid)
		VALUES ($1, $2, $3, $4, $5, $6, $7, true, $8, $8)
		RETURNING id`,
		model, resID, mailNullableID(typeID), mailNullableString(summary), mailNullableString(note),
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
