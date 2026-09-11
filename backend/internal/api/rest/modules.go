package rest

import (
	"net/http"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/security"

	"github.com/gin-gonic/gin"
	"github.com/rs/zerolog/log"
)

// ModuleRouter handles module management routes
type ModuleRouter struct {
	discoverer      *modules.Discoverer
	installer       *modules.Installer
	dbPool          *db.Pool
	securityService *security.Service
}

// NewModuleRouter creates a new module router
func NewModuleRouter(discoverer *modules.Discoverer, installer *modules.Installer, dbPool *db.Pool, securityService *security.Service) *ModuleRouter {
	return &ModuleRouter{
		discoverer:      discoverer,
		installer:       installer,
		dbPool:          dbPool,
		securityService: securityService,
	}
}

// SetupModuleRoutes sets up module management routes
func (mr *ModuleRouter) SetupModuleRoutes(router *gin.RouterGroup) {
	modules := router.Group("/modules")
	{
		modules.GET("", mr.ListModules)
		modules.GET("/:name", mr.GetModule)
		modules.POST("/:name/install", mr.InstallModule)
		modules.POST("/:name/uninstall", mr.UninstallModule)
		modules.GET("/:name/status", mr.GetModuleStatus)
	}
}

// ModuleInfo represents module information for API responses
type ModuleInfo struct {
	Name         string   `json:"name"`
	Version      string   `json:"version"`
	Description  string   `json:"description"`
	Author       string   `json:"author"`
	Website      string   `json:"website"`
	Category     string   `json:"category"`
	License      string   `json:"license"`
	Application  bool     `json:"application"`
	AutoInstall  bool     `json:"auto_install"`
	Depends      []string `json:"depends"`
	State        string   `json:"state"`
	Installed    bool     `json:"installed"`
	CanUninstall bool     `json:"can_uninstall"`
	Dependents   []string `json:"dependents,omitempty"`
}

// ListModules lists all available modules
func (mr *ModuleRouter) ListModules(c *gin.Context) {
	ctx := c.Request.Context()

	// Check if user is authenticated (any authenticated user can view modules)
	userID, hasUserID := security.GetUserID(ctx)
	if !hasUserID || userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "authentication required",
		})
		return
	}

	// Get all discovered modules
	allModules := mr.discoverer.ListModules()

	// Get installed modules from database
	stateManager := modules.NewStateManager(mr.dbPool)
	installedModules, err := stateManager.ListInstalledModules(ctx)
	if err != nil {
		log.Error().Err(err).Msg("Failed to list installed modules")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error": "Failed to list installed modules",
		})
		return
	}

	// Create a map of installed modules for quick lookup
	installedMap := make(map[string]bool)
	for _, name := range installedModules {
		installedMap[name] = true
	}

	// Get dependents for each module
	dependentsMap := make(map[string][]string)
	for _, mod := range allModules {
		// Check which modules depend on this one
		for _, otherMod := range allModules {
			if otherMod.Name == mod.Name {
				continue
			}
			for _, dep := range otherMod.Manifest.Depends {
				if dep == mod.Name {
					if installedMap[otherMod.Name] {
						dependentsMap[mod.Name] = append(dependentsMap[mod.Name], otherMod.Name)
					}
				}
			}
		}
	}

	// Build response
	modulesList := make([]ModuleInfo, 0, len(allModules))
	for _, mod := range allModules {
		installed := installedMap[mod.Name]

		// Get module state
		state, err := stateManager.GetState(ctx, mod.Name)
		if err != nil {
			state = modules.StateUninstalled
		}

		// Check if can be uninstalled (no dependents and not base module)
		canUninstall := installed && len(dependentsMap[mod.Name]) == 0 && mod.Name != "base"

		moduleInfo := ModuleInfo{
			Name:         mod.Name,
			Version:      mod.Manifest.Version,
			Description:  mod.Manifest.Description,
			Author:       mod.Manifest.Author,
			Website:      mod.Manifest.Website,
			Category:     mod.Manifest.Category,
			License:      mod.Manifest.License,
			Application:  mod.Manifest.Application,
			AutoInstall:  mod.Manifest.AutoInstall,
			Depends:      mod.Manifest.Depends,
			State:        string(state),
			Installed:    installed,
			CanUninstall: canUninstall,
		}

		// Add dependents if any
		if len(dependentsMap[mod.Name]) > 0 {
			moduleInfo.Dependents = dependentsMap[mod.Name]
		}

		modulesList = append(modulesList, moduleInfo)
	}

	// Filter by category if provided
	category := c.Query("category")
	if category != "" {
		filtered := make([]ModuleInfo, 0)
		for _, mod := range modulesList {
			if mod.Category == category {
				filtered = append(filtered, mod)
			}
		}
		modulesList = filtered
	}

	// Filter by state if provided
	stateFilter := c.Query("state")
	if stateFilter != "" {
		filtered := make([]ModuleInfo, 0)
		for _, mod := range modulesList {
			if mod.State == stateFilter {
				filtered = append(filtered, mod)
			}
		}
		modulesList = filtered
	}

	c.JSON(http.StatusOK, gin.H{
		"modules": modulesList,
		"count":   len(modulesList),
	})
}

// GetModule returns information about a specific module
func (mr *ModuleRouter) GetModule(c *gin.Context) {
	ctx := c.Request.Context()
	moduleName := c.Param("name")

	// Check if user is authenticated
	userID, hasUserID := security.GetUserID(ctx)
	if !hasUserID || userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "authentication required",
		})
		return
	}

	// Get module
	module, err := mr.discoverer.GetModule(moduleName)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{
			"error": "Module not found",
		})
		return
	}

	// Get state
	stateManager := modules.NewStateManager(mr.dbPool)
	state, err := stateManager.GetState(ctx, moduleName)
	if err != nil {
		state = modules.StateUninstalled
	}

	// Check dependents
	var dependents []string
	allModules := mr.discoverer.ListModules()
	installedModules, _ := stateManager.ListInstalledModules(ctx)
	installedMap := make(map[string]bool)
	for _, name := range installedModules {
		installedMap[name] = true
	}

	for _, otherMod := range allModules {
		if otherMod.Name == moduleName {
			continue
		}
		for _, dep := range otherMod.Manifest.Depends {
			if dep == moduleName && installedMap[otherMod.Name] {
				dependents = append(dependents, otherMod.Name)
			}
		}
	}

	moduleInfo := ModuleInfo{
		Name:         module.Name,
		Version:      module.Manifest.Version,
		Description:  module.Manifest.Description,
		Author:       module.Manifest.Author,
		Website:      module.Manifest.Website,
		Category:     module.Manifest.Category,
		License:      module.Manifest.License,
		Application:  module.Manifest.Application,
		AutoInstall:  module.Manifest.AutoInstall,
		Depends:      module.Manifest.Depends,
		State:        string(state),
		Installed:    state == modules.StateInstalled,
		CanUninstall: state == modules.StateInstalled && len(dependents) == 0 && moduleName != "base",
		Dependents:   dependents,
	}

	c.JSON(http.StatusOK, moduleInfo)
}

// InstallModule installs a module
func (mr *ModuleRouter) InstallModule(c *gin.Context) {
	ctx := c.Request.Context()
	moduleName := c.Param("name")

	// Check if user is superuser
	if !security.IsSuperuser(ctx) {
		c.JSON(http.StatusForbidden, gin.H{
			"error": "Only superusers can install modules",
		})
		return
	}

	// Install module
	err := mr.installer.Install(ctx, moduleName)
	if err != nil {
		log.Error().Err(err).Str("module", moduleName).Msg("Failed to install module")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to install module",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Module installed successfully",
		"module":  moduleName,
	})
}

// UninstallModule uninstalls a module
func (mr *ModuleRouter) UninstallModule(c *gin.Context) {
	ctx := c.Request.Context()
	moduleName := c.Param("name")

	// Check if user is superuser
	if !security.IsSuperuser(ctx) {
		c.JSON(http.StatusForbidden, gin.H{
			"error": "Only superusers can uninstall modules",
		})
		return
	}

	// Prevent uninstalling the base module
	if moduleName == "base" {
		c.JSON(http.StatusForbidden, gin.H{
			"error": "The base module cannot be uninstalled",
		})
		return
	}

	// Uninstall module
	err := mr.installer.Uninstall(ctx, moduleName)
	if err != nil {
		log.Error().Err(err).Str("module", moduleName).Msg("Failed to uninstall module")
		c.JSON(http.StatusInternalServerError, gin.H{
			"error":   "Failed to uninstall module",
			"details": err.Error(),
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Module uninstalled successfully",
		"module":  moduleName,
	})
}

// GetModuleStatus returns the installation status of a module
func (mr *ModuleRouter) GetModuleStatus(c *gin.Context) {
	ctx := c.Request.Context()
	moduleName := c.Param("name")

	// Check if user is authenticated
	userID, hasUserID := security.GetUserID(ctx)
	if !hasUserID || userID <= 0 {
		c.JSON(http.StatusUnauthorized, gin.H{
			"error": "authentication required",
		})
		return
	}

	stateManager := modules.NewStateManager(mr.dbPool)
	state, err := stateManager.GetState(ctx, moduleName)
	if err != nil {
		state = modules.StateUninstalled
	}

	c.JSON(http.StatusOK, gin.H{
		"module":    moduleName,
		"state":     state,
		"installed": state == modules.StateInstalled,
	})
}
