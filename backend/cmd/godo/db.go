package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/buya-v/godo/internal/db"
	"github.com/rs/zerolog/log"
)

func handleDB(dbPool *db.Pool, args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: godo db <reset>\n")
		os.Exit(1)
	}

	command := args[0]
	ctx := context.Background()

	switch command {
	case "reset":
		handleDBReset(ctx, dbPool, args[1:])
	default:
		fmt.Fprintf(os.Stderr, "Unknown db command: %s\n", command)
		fmt.Fprintf(os.Stderr, "Usage: godo db <reset>\n")
		os.Exit(1)
	}
}

func handleDBReset(ctx context.Context, dbPool *db.Pool, args []string) {
	fs := flag.NewFlagSet("db reset", flag.ExitOnError)
	confirm := fs.Bool("confirm", false, "Confirm database reset (required)")
	fs.Parse(args)

	if !*confirm {
		fmt.Fprintf(os.Stderr, "WARNING: This will drop all tables and data!\n")
		fmt.Fprintf(os.Stderr, "Use --confirm flag to proceed\n")
		os.Exit(1)
	}

	fmt.Println("Resetting database...")

	// Get list of all tables
	query := `
		SELECT tablename 
		FROM pg_tables 
		WHERE schemaname = 'public'
		AND tablename NOT LIKE 'pg_%'
		AND tablename != 'schema_migrations'
	`

	rows, err := dbPool.Query(ctx, query)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to query tables")
	}
	defer rows.Close()

	var tables []string
	for rows.Next() {
		var tableName string
		if err := rows.Scan(&tableName); err != nil {
			continue
		}
		tables = append(tables, tableName)
	}

	if len(tables) == 0 {
		fmt.Println("No tables to drop")
		return
	}

	// Drop all tables
	tx, err := dbPool.Begin(ctx)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to begin transaction")
	}
	defer tx.Rollback(ctx)

	for _, table := range tables {
		fmt.Printf("Dropping table: %s\n", table)
		if _, err := tx.Exec(ctx, fmt.Sprintf("DROP TABLE IF EXISTS %s CASCADE", table)); err != nil {
			log.Fatal().Err(err).Str("table", table).Msg("Failed to drop table")
		}
	}

	if err := tx.Commit(ctx); err != nil {
		log.Fatal().Err(err).Msg("Failed to commit transaction")
	}

	fmt.Println("✓ Database reset successfully")
	fmt.Println("Run 'godo migrate up' to recreate schema")
}

