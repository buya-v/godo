package main

import (
	"context"
	"fmt"
	"os"

	"github.com/buya-v/godo/internal/config"
	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/logger"

	"github.com/rs/zerolog/log"

	// Register every module's models, exactly as cmd/server does. The module
	// commands (install, upgrade) load XML data through the registry: without
	// these imports it held no models, so the data loader could not see that
	// ir.ui.menu.action is a reference field, passed a bare id into that text
	// column, and every module upgrade with a menu failed ("unable to encode
	// (*int) into text format for varchar"). The upgrade was also rolled back,
	// so new module migrations never reached an existing database.
	_ "github.com/buya-v/godo/modules/accounting"
	_ "github.com/buya-v/godo/modules/base"
	_ "github.com/buya-v/godo/modules/cooperative"
	_ "github.com/buya-v/godo/modules/crm"
	_ "github.com/buya-v/godo/modules/inventory"
	_ "github.com/buya-v/godo/modules/mail"
	_ "github.com/buya-v/godo/modules/product"
	_ "github.com/buya-v/godo/modules/project"
	_ "github.com/buya-v/godo/modules/sales"
)

const (
	version = "1.0.0"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	command := os.Args[1]

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load configuration: %v\n", err)
		os.Exit(1)
	}

	// Initialize logger
	if err := logger.Init(cfg.Logging.Level, cfg.Logging.Format, cfg.Logging.Output); err != nil {
		fmt.Fprintf(os.Stderr, "Failed to initialize logger: %v\n", err)
		os.Exit(1)
	}

	// Initialize database connection for commands that need it
	var dbPool *db.Pool
	needsDB := func(cmd string, args []string) bool {
		switch cmd {
		case "migrate":
			// migrate create doesn't need DB, but up/down/status do
			if len(args) > 0 && args[0] == "create" {
				return false
			}
			return true
		case "module", "db", "user", "shell", "seed":
			return true
		default:
			return false
		}
	}

	if needsDB(command, os.Args[2:]) {
		ctx := context.Background()
		dbPool, err = db.NewPool(ctx, &db.Config{
			Host:            cfg.Database.Host,
			Port:            cfg.Database.Port,
			User:            cfg.Database.User,
			Password:        cfg.Database.Password,
			Name:            cfg.Database.Name,
			SSLMode:         cfg.Database.SSLMode,
			MaxConnections:  cfg.Database.MaxConnections,
			MaxIdleConns:    cfg.Database.MaxIdleConns,
			ConnMaxLifetime: cfg.Database.ConnMaxLifetime,
		})
		if err != nil {
			log.Fatal().Err(err).Msg("Failed to initialize database")
		}
		defer dbPool.Close()
	}

	// Route to command handler
	switch command {
	case "version":
		handleVersion()
	case "migrate":
		handleMigrate(dbPool, os.Args[2:])
	case "module":
		handleModule(dbPool, os.Args[2:])
	case "db":
		handleDB(dbPool, os.Args[2:])
	case "user":
		handleUser(dbPool, os.Args[2:])
	case "shell":
		handleShell(dbPool)
	case "scaffold":
		handleScaffold(os.Args[2:])
	case "model":
		handleModel(os.Args[2:])
	case "field":
		handleField(os.Args[2:])
	case "test":
		handleTest(os.Args[2:])
	case "seed":
		handleSeed(dbPool, os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "Unknown command: %s\n\n", command)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `godo - godo CLI tool

Usage:
  godo <command> [arguments]

Commands:
  version              Show version information
  migrate              Run database migrations
  module               Manage modules (install, uninstall, list, upgrade)
  model                Add models to existing modules
  field                Add fields to existing models
  scaffold             Create a new module from template
  test                 Run tests with coverage
  seed                 Seed test/demo data
  db                   Database operations (reset)
  user                 User management (create)
  shell                Interactive shell

Examples:
  godo version
  godo migrate up
  godo module install base
  godo module list
  godo module upgrade
  godo module check-upgrades
  godo model add crm lead
  godo field add crm lead phone char
  godo scaffold crm --display-name "CRM" --author "My Company"
  godo test -v -c
  godo test --cover-html
  godo seed demo
  godo seed partners 100
  godo db reset
  godo user create --login admin --name "Admin User" --password secret
  godo shell

Use "godo <command> --help" for more information about a command.
`)
}

func handleVersion() {
	fmt.Printf("godo version %s\n", version)
}
