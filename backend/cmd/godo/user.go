package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/buya-v/godo/internal/auth"
	"github.com/buya-v/godo/internal/db"
	"github.com/rs/zerolog/log"
)

func handleUser(dbPool *db.Pool, args []string) {
	if len(args) < 1 {
		fmt.Fprintf(os.Stderr, "Usage: godo user <create>\n")
		os.Exit(1)
	}

	command := args[0]
	ctx := context.Background()

	switch command {
	case "create":
		handleUserCreate(ctx, dbPool, args[1:])
	default:
		fmt.Fprintf(os.Stderr, "Unknown user command: %s\n", command)
		fmt.Fprintf(os.Stderr, "Usage: godo user <create>\n")
		os.Exit(1)
	}
}

func handleUserCreate(ctx context.Context, dbPool *db.Pool, args []string) {
	fs := flag.NewFlagSet("user create", flag.ExitOnError)
	login := fs.String("login", "", "User login (required)")
	name := fs.String("name", "", "User name (required)")
	password := fs.String("password", "", "User password (required)")
	email := fs.String("email", "", "User email")
	isSuperuser := fs.Bool("superuser", false, "Make user a superuser")
	active := fs.Bool("active", true, "User is active")

	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "Error parsing flags: %v\n", err)
		os.Exit(1)
	}

	if *login == "" || *name == "" || *password == "" {
		fmt.Fprintf(os.Stderr, "Error: login, name, and password are required\n")
		fs.Usage()
		os.Exit(1)
	}

	// Hash password
	hashedPassword, err := auth.HashPassword(*password)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to hash password")
	}

	// Create user
	query := `
		INSERT INTO res_users (login, password, name, email, is_superuser, active, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, NOW(), NOW())
		RETURNING id
	`

	var userID int64
	err = dbPool.QueryRow(ctx, query, *login, hashedPassword, *name, *email, *isSuperuser, *active).Scan(&userID)
	if err != nil {
		log.Fatal().Err(err).Msg("Failed to create user")
	}

	fmt.Printf("✓ User created successfully\n")
	fmt.Printf("  ID: %d\n", userID)
	fmt.Printf("  Login: %s\n", *login)
	fmt.Printf("  Name: %s\n", *name)
	if *isSuperuser {
		fmt.Printf("  Superuser: Yes\n")
	}
}

