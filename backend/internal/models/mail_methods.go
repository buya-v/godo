package models

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"strings"

	"github.com/jackc/pgx/v5"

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
)

// mailThreadModels are the models that carry the reference's mail.thread mixin
// in the slice this task covers. res.partner always exists once base is
// installed; the transactional models are registered only when their module
// registered them.
var mailThreadModels = []string{"res.partner", "crm.lead", "sale.order", "project.task"}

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
	}
}

// registerMailUnlinkCleanup installs the post-delete step the reference's
// mail.thread.unlink runs: deleting a record removes the thread that hangs off
// it, so its mail_message and mail_followers rows (matched by model/res_model
// and res_id) never outlive the record. godo's mail tables carry no foreign key
// on the generic res_id, so nothing cascades those rows and without this step
// every create-then-delete leaves follower rows behind. The step runs inside
// the caller's unlink transaction.
func registerMailUnlinkCleanup(reg *registry.Registry, model string) {
	operations.RegisterUnlinkPostDelete(model, nil, func(ctx context.Context, pool *db.Pool, _ *registry.Registry, ids []int64, _ interface{}) error {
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
		return nil
	})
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
		}
		return firstMessageID, nil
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
