package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/modules"
	"github.com/buya-v/godo/internal/orm/registry"

	"github.com/rs/zerolog/log"
)

func handleModule(dbPool *db.Pool, args []string) {
	if len(args) < 1 {
		printModuleUsage()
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
	moduleInstaller := modules.NewInstaller(discoverer, moduleLoader, dbPool, reg)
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
	case "upgrade":
		handleModuleUpgrade(ctx, moduleInstaller, args[1:])
	case "check-upgrades":
		handleModuleCheckUpgrades(ctx, moduleInstaller)
	case "list":
		handleModuleList(ctx, discoverer, stateManager)
	default:
		fmt.Fprintf(os.Stderr, "Unknown module command: %s\n", command)
		printModuleUsage()
		os.Exit(1)
	}
}

func printModuleUsage() {
	fmt.Fprintf(os.Stderr, `Usage: godo module <command> [arguments]

Commands:
  install <name>     Install a module and its dependencies
  uninstall <name>   Uninstall a module
  upgrade [name]     Upgrade a module (or all modules if no name given)
  check-upgrades     Check for available module upgrades
  list               List all available modules and their status

Examples:
  godo module install base
  godo module uninstall crm
  godo module upgrade             # Upgrade all modules
  godo module upgrade crm         # Upgrade specific module
  godo module check-upgrades      # Check what needs upgrading
  godo module list
`)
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

func handleModuleUpgrade(ctx context.Context, installer *modules.Installer, args []string) {
	if len(args) > 0 {
		// Upgrade specific module
		moduleName := args[0]
		fmt.Printf("Upgrading module: %s\n", moduleName)

		if err := installer.Upgrade(ctx, moduleName); err != nil {
			if errors.Is(err, modules.ErrAlreadyUpToDate) {
				fmt.Printf("✓ Module %s is already up to date\n", moduleName)
				return
			}
			log.Fatal().Err(err).Str("module", moduleName).Msg("Failed to upgrade module")
		}

		fmt.Printf("✓ Module %s upgraded successfully\n", moduleName)
	} else {
		// Upgrade all modules
		fmt.Println("Checking for module upgrades...")

		upgraded, err := installer.UpgradeAll(ctx)
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to upgrade modules")
		}

		if len(upgraded) == 0 {
			fmt.Println("All modules are up to date.")
		} else {
			fmt.Printf("✓ Upgraded %d module(s):\n", len(upgraded))
			for _, name := range upgraded {
				fmt.Printf("  - %s\n", name)
			}
		}
	}
}

func handleModuleCheckUpgrades(ctx context.Context, installer *modules.Installer) {
	fmt.Println("Checking for available upgrades...")

	upgrades, err := installer.CheckForUpgrades(ctx)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to check for upgrades")
	}

	if len(upgrades) == 0 {
		fmt.Println("All modules are up to date.")
		return
	}

	fmt.Println()
	fmt.Println("Modules with available upgrades:")
	fmt.Println(strings.Repeat("-", 60))
	fmt.Printf("%-30s %-12s %s\n", "Module", "Installed", "Available")
	fmt.Println(strings.Repeat("-", 60))

	for _, info := range upgrades {
		fmt.Printf("%-30s %-12s %s\n", info.Name, info.InstalledVersion, info.LatestVersion)
	}

	fmt.Println()
	fmt.Printf("Run 'godo module upgrade' to upgrade all modules.\n")
	fmt.Printf("Run 'godo module upgrade <name>' to upgrade a specific module.\n")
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
