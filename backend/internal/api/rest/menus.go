package rest

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// MenuItem represents a menu item in the response
type MenuItem struct {
	ID         int64                  `json:"id"`
	Name       string                 `json:"name"`
	ParentID   *int64                 `json:"parent_id,omitempty"`
	ActionRef  string                 `json:"action_ref,omitempty"`  // the stored "<model>,<id>" reference
	ActionID   *int64                 `json:"action_id,omitempty"`   // derived from ActionRef
	ActionType string                 `json:"action_type,omitempty"` // derived from ActionRef
	Sequence   int                    `json:"sequence"`
	Children   []MenuItem             `json:"children,omitempty"`
	Action     map[string]interface{} `json:"action,omitempty"`
	GroupsIDs  []int64                `json:"groups_id,omitempty"` // Groups that can access this menu
}

// GetMenus returns the menu hierarchy for the current user
func (r *Router) GetMenus(c *gin.Context) {
	ctx := c.Request.Context()

	// Get user ID
	userID, ok := security.GetUserID(ctx)
	if !ok {
		r.respondWithError(c, 401, fmt.Errorf("user not authenticated"))
		return
	}

	// Check if superuser - if so, show all menus
	isSuperuser := security.IsSuperuser(ctx)

	// Get all active menus
	menus, err := r.loadAllMenus(ctx)
	if err != nil {
		r.respondWithError(c, 500, fmt.Errorf("failed to load menus: %w", err))
		return
	}

	log.Info().Int("count", len(menus)).Msg("Loaded menus from database")
	for _, m := range menus {
		log.Info().Int64("id", m.ID).Str("name", m.Name).Interface("parent_id", m.ParentID).Msg("Menu item")
	}

	// Build hierarchy (returns pointers for efficient modification)
	menuTree := r.buildMenuTree(menus)

	log.Info().Int("root_count", len(menuTree)).Msg("Built menu tree")
	for _, m := range menuTree {
		log.Info().Int64("id", m.ID).Str("name", m.Name).Int("children", len(m.Children)).Msg("Root menu")
	}

	// Load actions for menus recursively (handles both old and new format)
	// We need actions loaded for the frontend to know what to display
	var loadActionsRecursive func(*MenuItem)
	loadActionsRecursive = func(menu *MenuItem) {
		r.loadMenuAction(ctx, menu)
		for i := range menu.Children {
			loadActionsRecursive(&menu.Children[i])
		}
	}

	for i := range menuTree {
		loadActionsRecursive(&menuTree[i])
	}

	log.Info().Bool("is_superuser", isSuperuser).Int("menus_to_return", len(menuTree)).Msg("After loading actions")

	// Filter menus by model availability (applies to all users, including superusers)
	// This removes menus whose models aren't registered (e.g., module not installed)
	menuTree = r.filterMenusByModelAvailability(menuTree)

	// If superuser, return menus (skip access filtering, but model availability already applied)
	if isSuperuser {
		log.Info().Msg("Returning menus for superuser (filtered by model availability)")
		c.JSON(200, gin.H{
			"menus": menuTree,
		})
		return
	}

	// Filter menus based on access rights AFTER loading actions
	menuTree, err = r.filterMenusByAccess(ctx, menuTree, isSuperuser, userID)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to filter menus by access")
	}

	c.JSON(200, gin.H{
		"menus": menuTree,
	})
}

// loadAllMenus loads all active menus from database
// Menus are system-level data, so we use direct database queries to bypass permission checks
func (r *Router) loadAllMenus(ctx context.Context) ([]MenuItem, error) {
	// Direct database query to bypass permission checks (menus are system-level)
	rows, dbErr := r.dbPool.Query(ctx, `
		SELECT id, name, parent_id, sequence, active,
		       COALESCE(action, '') as action,
		       groups_id
		FROM ir_ui_menu
		WHERE active = true
		ORDER BY sequence, id
		LIMIT 1000
	`)
	if dbErr != nil {
		return nil, fmt.Errorf("failed to query menus: %w", dbErr)
	}
	defer rows.Close()

	records := make([]map[string]interface{}, 0)
	for rows.Next() {
		var id, sequence int64
		var name string
		var parentID sql.NullInt64
		var actionRef string
		var active bool
		var groupsIDs []int64 // PostgreSQL array

		if scanErr := rows.Scan(&id, &name, &parentID, &sequence, &active, &actionRef, &groupsIDs); scanErr != nil {
			log.Warn().Err(scanErr).Msg("Failed to scan menu row")
			continue
		}

		record := map[string]interface{}{
			"id":       id,
			"name":     name,
			"sequence": sequence,
			"active":   active,
		}
		if parentID.Valid {
			record["parent_id"] = parentID.Int64
		}
		if actionRef != "" {
			record["action"] = actionRef
		}
		if len(groupsIDs) > 0 {
			record["groups_id"] = groupsIDs
		}
		records = append(records, record)
	}

	menus := make([]MenuItem, 0, len(records))
	for _, record := range records {
		menu := MenuItem{
			ID:       getInt64(record["id"]),
			Name:     getString(record["name"]),
			Sequence: getInt(record["sequence"]),
		}

		// Handle parent_id
		if pid, ok := record["parent_id"]; ok && pid != nil {
			parentID := getInt64(pid)
			if parentID > 0 {
				menu.ParentID = &parentID
			}
		}

		// The stored field is a single "<model>,<id>" reference. The action
		// kind and id are derived from it for the web client, which addresses
		// the action-execution route by kind and id.
		if ref, ok := record["action"].(string); ok && ref != "" {
			menu.ActionRef = ref
			if kind, actionID, ok := parseActionReference(ref); ok {
				menu.ActionType = kind
				menu.ActionID = &actionID
			}
		}

		// Handle groups_id
		if groupsIDs, ok := record["groups_id"].([]int64); ok && len(groupsIDs) > 0 {
			menu.GroupsIDs = groupsIDs
		}

		menus = append(menus, menu)
	}

	return menus, nil
}

// getUserGroups gets all group IDs for a user
func (r *Router) getUserGroups(ctx context.Context, userID int64) ([]int64, error) {
	query := "SELECT gid FROM res_groups_users_rel WHERE uid = $1"
	rows, err := r.dbPool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groupIDs []int64
	for rows.Next() {
		var gid int64
		if err := rows.Scan(&gid); err != nil {
			return nil, err
		}
		groupIDs = append(groupIDs, gid)
	}

	return groupIDs, nil
}

// filterMenusByAccess filters menus based on user groups and access rights to the associated models
// In Odoo style: menus are filtered by:
// 1. Menu groups_id: if menu has groups_id, user must be in at least one of those groups
// 2. Action model access: if menu has an action with a model, user must have read access to that model
func (r *Router) filterMenusByAccess(ctx context.Context, menus []MenuItem, isSuperuser bool, userID int64) ([]MenuItem, error) {
	if isSuperuser {
		// Superusers see all menus
		return menus, nil
	}

	securityService, hasSecurity := security.FromContext(ctx)
	if !hasSecurity {
		// No security context - show all menus (shouldn't happen in production)
		return menus, nil
	}

	// Get user's group IDs for menu group checking
	userGroupIDs, err := r.getUserGroups(ctx, userID)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to get user groups for menu filtering")
		userGroupIDs = []int64{} // Empty - user won't see group-restricted menus
	}

	// Create a set for efficient group ID lookup
	userGroupIDSet := make(map[int64]bool)
	for _, gid := range userGroupIDs {
		userGroupIDSet[gid] = true
	}

	// Filter menus recursively
	var filterMenu func(MenuItem) (MenuItem, bool)
	filterMenu = func(menu MenuItem) (MenuItem, bool) {
		// Check menu groups: if menu has groups_id, user must be in at least one group
		hasMenuGroupAccess := true
		if len(menu.GroupsIDs) > 0 {
			hasMenuGroupAccess = false
			for _, menuGroupID := range menu.GroupsIDs {
				if userGroupIDSet[menuGroupID] {
					hasMenuGroupAccess = true
					break
				}
			}
		}
		// If no groups_id set, menu is visible to everyone (Odoo behavior)

		// Check if user has access to this menu's model (if menu has an action)
		hasModelAccess := true
		var resModel string

		// Get the model from the menu's action (check both new and old format)
		if menu.Action != nil {
			if model, ok := menu.Action["res_model"].(string); ok && model != "" {
				resModel = model
			}
		}

		// If no model found in Action, derive it from the action reference
		if resModel == "" && menu.ActionID != nil && menu.ActionType == "window" {
			actionData, err := r.loadMenuActionData(ctx, menu.ActionID, menu.ActionType)
			if err == nil {
				if model, ok := actionData["res_model"].(string); ok && model != "" {
					resModel = model
				}
			}
		}

		// Check access to the model (if menu has an action with a model)
		if resModel != "" {
			hasModelAccessVal, err := securityService.CheckAccess(ctx, resModel, security.PermRead, userID)
			if err != nil {
				log.Debug().Err(err).Str("model", resModel).Int64("menu_id", menu.ID).Msg("Failed to check menu model access")
				hasModelAccess = false
			} else {
				hasModelAccess = hasModelAccessVal
			}
		}
		// If menu has no action or no model, it's a parent menu (keep it if it has accessible children)

		// Menu is accessible if:
		// - User has menu group access (or menu has no groups)
		// - AND (menu has no action/model OR user has model access)
		hasAccess := hasMenuGroupAccess && hasModelAccess

		// Filter children recursively
		filteredChildren := []MenuItem{}
		if menu.Children != nil {
			for _, child := range menu.Children {
				if filteredChild, childHasAccess := filterMenu(child); childHasAccess {
					filteredChildren = append(filteredChildren, filteredChild)
				}
			}
		}

		// If this menu has no access and no accessible children, filter it out
		if !hasAccess && len(filteredChildren) == 0 {
			return menu, false
		}

		// Update menu with filtered children
		menu.Children = filteredChildren
		// Keep parent menus even if they have no direct access, as long as they have accessible children
		return menu, true
	}

	// Filter all menus
	filteredMenus := []MenuItem{}
	for _, menu := range menus {
		if filteredMenu, hasAccess := filterMenu(menu); hasAccess {
			filteredMenus = append(filteredMenus, filteredMenu)
		}
	}

	return filteredMenus, nil
}

// filterMenusByModelAvailability filters menus based on whether their model's module is installed
// This is used to hide menus for modules that are not installed
func (r *Router) filterMenusByModelAvailability(menus []MenuItem) []MenuItem {
	// Build a map of model -> module installed status
	// Models from uninstalled modules should be hidden
	installedModels := r.getInstalledModuleModels()

	var filterMenu func(MenuItem) (MenuItem, bool)
	filterMenu = func(menu MenuItem) (MenuItem, bool) {
		// Check if menu's model is from an installed module
		modelAvailable := true
		if menu.Action != nil {
			if resModel, ok := menu.Action["res_model"].(string); ok && resModel != "" {
				// Check if this model's module is installed
				// Core models (res.*, ir.*) are always available
				if !isCorModel(resModel) {
					if installed, found := installedModels[resModel]; found {
						modelAvailable = installed
						if !installed {
							log.Debug().Str("model", resModel).Str("menu", menu.Name).Msg("Menu model's module not installed, hiding menu")
						}
					}
				}
			}
		}

		// Filter children recursively
		filteredChildren := []MenuItem{}
		if menu.Children != nil {
			for _, child := range menu.Children {
				if filteredChild, childAvailable := filterMenu(child); childAvailable {
					filteredChildren = append(filteredChildren, filteredChild)
				}
			}
		}

		// If model is not available and no accessible children, filter out
		if !modelAvailable && len(filteredChildren) == 0 {
			return menu, false
		}

		// Update menu with filtered children
		menu.Children = filteredChildren
		return menu, true
	}

	// Filter all menus
	filteredMenus := []MenuItem{}
	for _, menu := range menus {
		if filteredMenu, available := filterMenu(menu); available {
			filteredMenus = append(filteredMenus, filteredMenu)
		}
	}

	return filteredMenus
}

// isCorModel checks if a model is a core model (always available)
func isCorModel(model string) bool {
	// Core models are always available regardless of module state
	coreModelPrefixes := []string{"res.", "ir."}
	for _, prefix := range coreModelPrefixes {
		if len(model) >= len(prefix) && model[:len(prefix)] == prefix {
			return true
		}
	}
	return false
}

// getInstalledModuleModels returns a map of model names to their installation status
func (r *Router) getInstalledModuleModels() map[string]bool {
	result := make(map[string]bool)

	// Query modules and their associated models
	// For now, we'll use a simple mapping based on module name prefix
	// In a full implementation, this would query ir_model and ir_module_module
	ctx := context.Background()

	// Get all modules and their states
	rows, err := r.dbPool.Query(ctx, `
		SELECT name, state FROM ir_module_module
	`)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to query module states for menu filtering")
		return result
	}
	defer rows.Close()

	moduleStates := make(map[string]string)
	for rows.Next() {
		var name, state string
		if err := rows.Scan(&name, &state); err != nil {
			continue
		}
		moduleStates[name] = state
	}

	// Map module names to their model prefixes
	// This is a simplified mapping - in production, use ir_model.module_id
	moduleModelMapping := map[string][]string{
		"product": {"product.product", "product.category", "product.uom", "product.uom.categ"},
		"crm":     {"crm.lead", "crm.stage", "crm.team", "crm.tag", "crm.activity", "crm.lost.reason"},
		"sales":   {"sale.order", "sale.order.line"},
	}

	for moduleName, models := range moduleModelMapping {
		state, found := moduleStates[moduleName]
		installed := found && state == "installed"
		for _, model := range models {
			result[model] = installed
		}
	}

	return result
}

// buildMenuTree builds a hierarchical menu structure
func (r *Router) buildMenuTree(menus []MenuItem) []MenuItem {
	// Create a map to store menu items by ID (using pointers to allow modification)
	menuMap := make(map[int64]*MenuItem)

	// First pass: create menu items and store pointers in map
	for i := range menus {
		menus[i].Children = []MenuItem{} // Initialize children slice
		menuMap[menus[i].ID] = &menus[i]
	}

	// Second pass: identify root menus and build parent-child relationships
	var rootMenus []*MenuItem
	childrenByParent := make(map[int64][]*MenuItem)

	for i := range menus {
		menu := menuMap[menus[i].ID]
		if menus[i].ParentID != nil {
			// Has parent - track this relationship
			parentID := *menus[i].ParentID
			childrenByParent[parentID] = append(childrenByParent[parentID], menu)
		} else {
			// Root menu
			rootMenus = append(rootMenus, menu)
		}
	}

	// Third pass: recursively build the tree from leaves up
	var buildChildren func(parentID int64) []MenuItem
	buildChildren = func(parentID int64) []MenuItem {
		children := childrenByParent[parentID]
		result := make([]MenuItem, len(children))
		for i, child := range children {
			result[i] = *child
			result[i].Children = buildChildren(child.ID)
		}
		return result
	}

	// Build children for all root menus
	for _, root := range rootMenus {
		root.Children = buildChildren(root.ID)
	}

	// Sort children by sequence for each menu recursively
	var sortChildren func(*MenuItem)
	sortChildren = func(menu *MenuItem) {
		// Sort children by sequence
		if len(menu.Children) > 1 {
			for i := 0; i < len(menu.Children)-1; i++ {
				for j := i + 1; j < len(menu.Children); j++ {
					if menu.Children[i].Sequence > menu.Children[j].Sequence {
						menu.Children[i], menu.Children[j] = menu.Children[j], menu.Children[i]
					}
				}
			}
		}
		// Recursively sort grandchildren
		for i := range menu.Children {
			sortChildren(&menu.Children[i])
		}
	}

	// Sort all root menus and their children
	for _, menu := range rootMenus {
		sortChildren(menu)
	}

	// Convert pointers to values for return
	result := make([]MenuItem, len(rootMenus))
	for i, menu := range rootMenus {
		result[i] = *menu
	}

	return result
}

// loadMenuActionData loads action data for access checking (without modifying the menu)
func (r *Router) loadMenuActionData(ctx context.Context, actionID *int64, actionType string) (map[string]interface{}, error) {
	var action map[string]interface{}
	var err error

	switch actionType {
	case "window":
		action, err = operations.ReadOne(ctx, r.dbPool, r.registry,
			"ir.actions.act_window", "ir_actions_act_window", *actionID, []string{"res_model"})
	case "server":
		action, err = operations.ReadOne(ctx, r.dbPool, r.registry,
			"ir.actions.server", "ir_actions_server", *actionID, []string{"model_id"})
	case "url":
		// URL actions don't have models, so they're always accessible
		return map[string]interface{}{}, nil
	default:
		return nil, fmt.Errorf("unknown action type: %s", actionType)
	}

	if err != nil {
		return nil, err
	}

	return action, nil
}

// loadMenuAction loads the action for a menu item
// The action is addressed by the kind and id parsed from the menu's
// "<model>,<id>" reference.
func (r *Router) loadMenuAction(ctx context.Context, menu *MenuItem) {
	// If action is already set (old format), we're done
	if menu.Action != nil {
		return
	}

	// Load the action named by the parsed reference
	if menu.ActionID == nil || menu.ActionType == "" {
		return
	}

	// Use superuser context to bypass security - actions are system data
	suCtx := security.WithSuperuser(ctx, true)

	var action map[string]interface{}
	var err error

	switch menu.ActionType {
	case "window":
		action, err = operations.ReadOne(suCtx, r.dbPool, r.registry,
			"ir.actions.act_window", "ir_actions_act_window", *menu.ActionID, nil)
	case "server":
		action, err = operations.ReadOne(suCtx, r.dbPool, r.registry,
			"ir.actions.server", "ir_actions_server", *menu.ActionID, nil)
	case "url":
		action, err = operations.ReadOne(suCtx, r.dbPool, r.registry,
			"ir.actions.url", "ir_actions_url", *menu.ActionID, nil)
	default:
		return
	}

	if err != nil {
		log.Warn().Err(err).Int64("menu_id", menu.ID).Msg("Failed to load menu action")
		return
	}

	// Parse domain and context if they're JSON strings
	if domainStr, ok := action["domain"].(string); ok && domainStr != "" {
		var domain interface{}
		if err := json.Unmarshal([]byte(domainStr), &domain); err == nil {
			action["domain"] = domain
		}
	}

	if contextStr, ok := action["context"].(string); ok && contextStr != "" {
		var contextData map[string]interface{}
		if err := json.Unmarshal([]byte(contextStr), &contextData); err == nil {
			action["context"] = contextData
		}
	}

	menu.Action = action
}

// Helper functions
func getInt64(v interface{}) int64 {
	switch val := v.(type) {
	case int64:
		return val
	case int:
		return int64(val)
	case float64:
		return int64(val)
	default:
		return 0
	}
}

func getInt(v interface{}) int {
	return int(getInt64(v))
}

func getString(v interface{}) string {
	if v == nil {
		return ""
	}
	return fmt.Sprintf("%v", v)
}

// actionModelToKind maps an action model name to the short kind used by the
// action-execution route (/actions/:type/:id) and by loadMenuAction.
var actionModelToKind = map[string]string{
	"ir.actions.act_window": "window",
	"ir.actions.server":     "server",
	"ir.actions.url":        "url",
}

// parseActionReference splits an ir.ui.menu.action reference of the form
// "<model>,<id>" into the short action kind and the record id. It reports
// false for an empty, malformed or unknown-model reference, in which case the
// menu is treated as having no action rather than a broken one.
func parseActionReference(ref string) (kind string, id int64, ok bool) {
	model, idPart, found := strings.Cut(ref, ",")
	if !found {
		return "", 0, false
	}
	kind, known := actionModelToKind[strings.TrimSpace(model)]
	if !known {
		return "", 0, false
	}
	id, err := strconv.ParseInt(strings.TrimSpace(idPart), 10, 64)
	if err != nil || id <= 0 {
		return "", 0, false
	}
	return kind, id, true
}
