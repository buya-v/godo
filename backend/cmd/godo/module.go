package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strings"

	"godo/internal/db"
	"godo/internal/modules"
	"godo/internal/orm/registry"

	"github.com/rs/zerolog/log"
)

func handleModule(dbPool *db.Pool, args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: godo module <install|uninstall|list> [module_name]\n")
		os.Exit(1)
	}

	command := args[0]
	ctx := context.Background()

	// Discover modules
	modulePath := "./modules"
	if _, err := os.Stat(modulePath); os.IsNotExist(err) {
		modulePath = "./backend/modules"
	}
	if _, err := os.Stat(modulePath); os.IsNotExist(err) {
		modulePath = "/app/modules"
	}

	discoverer := modules.NewDiscoverer(modulePath)
	if err := discoverer.Discover(); err != nil {
		log.Fatal().Err(err).Msg("Failed to discover modules")
	}

	reg := registry.GetRegistry()
	moduleLoader := modules.NewLoader(discoverer, reg, dbPool)
	moduleInstaller := modules.NewInstaller(discoverer, moduleLoader, dbPool)
	stateManager := modules.NewStateManager(dbPool)

	switch command {
	case "install":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Usage: godo module install <module_name>\n")
			os.Exit(1)
		}
		moduleName := args[1]
		handleModuleInstall(ctx, moduleInstaller, moduleName)
	case "uninstall":
		if len(args) < 2 {
			fmt.Fprintf(os.Stderr, "Usage: godo module uninstall <module_name>\n")
			os.Exit(1)
		}
		moduleName := args[1]
		handleModuleUninstall(ctx, moduleInstaller, moduleName)
	case "list":
		handleModuleList(ctx, discoverer, stateManager)
	default:
		fmt.Fprintf(os.Stderr, "Unknown module command: %s\n", command)
		fmt.Fprintf(os.Stderr, "Usage: godo module <install|uninstall|list> [module_name]\n")
		os.Exit(1)
	}
}

func handleModuleInstall(ctx context.Context, installer *modules.Installer, moduleName string) {
	fmt.Printf("Installing module: %s\n", moduleName)

	if err := installer.Install(ctx, moduleName); err != nil {
		log.Fatal().Err(err).Str("module", moduleName).Msg("Failed to install module")
	}

	fmt.Printf("✓ Module %s installed successfully\n", moduleName)
}

func handleModuleUninstall(ctx context.Context, installer *modules.Installer, moduleName string) {
	fmt.Printf("Uninstalling module: %s\n", moduleName)

	if err := installer.Uninstall(ctx, moduleName); err != nil {
		log.Fatal().Err(err).Str("module", moduleName).Msg("Failed to uninstall module")
	}

	fmt.Printf("✓ Module %s uninstalled successfully\n", moduleName)
}

func handleModuleList(ctx context.Context, discoverer *modules.Discoverer, stateManager *modules.StateManager) {
	allModules := discoverer.ListModules()

	// Get installed modules from state manager
	installedModules, err := stateManager.ListInstalledModules(ctx)
	installedSet := make(map[string]bool)
	if err == nil {
		for _, name := range installedModules {
			installedSet[name] = true
		}
	}

	fmt.Println("Available Modules:")
	fmt.Println(strings.Repeat("-", 60))
	fmt.Printf("%-30s %-15s %s\n", "Module", "State", "Version")
	fmt.Println(strings.Repeat("-", 60))

	for _, module := range allModules {
		state := "Uninstalled"
		if installedSet[module.Name] {
			state = "Installed"
		}

		version := module.Manifest.Version
		if version == "" {
			version = "N/A"
		}

		fmt.Printf("%-30s %-15s %s\n", module.Name, state, version)
	}
}

