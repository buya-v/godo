package main

import (
	"context"
	"fmt"
	"os"

	"godo/internal/config"
	"godo/internal/db"
	"godo/internal/logger"

	"github.com/rs/zerolog/log"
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
	logger.Init(cfg.Logging.Level, cfg.Logging.Format, cfg.Logging.Output)

	// Initialize database connection for commands that need it
	var dbPool *db.Pool
	needsDB := map[string]bool{
		"migrate":  true,
		"module":   true,
		"db":       true,
		"user":     true,
		"shell":    true,
		"scaffold": false, // scaffold doesn't need DB
	}

	if needsDB[command] {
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
  module               Manage modules (install, uninstall, list)
  scaffold             Create a new module from template
  db                   Database operations (reset)
  user                 User management (create)
  shell                Interactive shell

Examples:
  godo version
  godo migrate up
  godo module install base
  godo module list
  godo scaffold crm --display-name "CRM" --author "My Company"
  godo db reset
  godo user create --login admin --name "Admin User" --password secret
  godo shell

Use "godo <command> --help" for more information about a command.
`)
}

func handleVersion() {
	fmt.Printf("godo version %s\n", version)
}

