package main

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"time"

	"github.com/buya-v/godo/internal/db"
	"github.com/rs/zerolog/log"
)

func handleSeed(dbPool *db.Pool, args []string) {
	if len(args) < 1 {
		printSeedUsage()
		os.Exit(1)
	}

	command := args[0]
	ctx := context.Background()

	switch command {
	case "demo":
		handleSeedDemo(ctx, dbPool)
	case "users":
		count := 10
		if len(args) > 1 {
			fmt.Sscanf(args[1], "%d", &count)
		}
		handleSeedUsers(ctx, dbPool, count)
	case "partners":
		count := 50
		if len(args) > 1 {
			fmt.Sscanf(args[1], "%d", &count)
		}
		handleSeedPartners(ctx, dbPool, count)
	case "products":
		count := 100
		if len(args) > 1 {
			fmt.Sscanf(args[1], "%d", &count)
		}
		handleSeedProducts(ctx, dbPool, count)
	case "all":
		handleSeedAll(ctx, dbPool)
	case "clean":
		handleSeedClean(ctx, dbPool)
	default:
		fmt.Fprintf(os.Stderr, "Unknown seed command: %s\n", command)
		printSeedUsage()
		os.Exit(1)
	}
}

func printSeedUsage() {
	fmt.Fprintf(os.Stderr, `Usage: godo seed <command> [arguments]

Commands:
  demo              Seed demo data (small dataset for development)
  users [count]     Seed test users (default: 10)
  partners [count]  Seed partner/contact records (default: 50)
  products [count]  Seed product records (default: 100)
  all               Seed all test data
  clean             Remove all seed data (dangerous!)

Examples:
  godo seed demo              # Create small demo dataset
  godo seed users 100         # Create 100 test users
  godo seed partners 500      # Create 500 test partners
  godo seed products 1000     # Create 1000 test products
  godo seed all               # Create all test data
  godo seed clean             # Remove all seed data
`)
}

func handleSeedDemo(ctx context.Context, dbPool *db.Pool) {
	fmt.Println("Seeding demo data...")

	// Seed some users
	handleSeedUsers(ctx, dbPool, 5)

	// Seed some partners
	handleSeedPartners(ctx, dbPool, 20)

	// Seed some products (if table exists)
	handleSeedProducts(ctx, dbPool, 10)

	fmt.Println()
	fmt.Println("✓ Demo data seeded successfully")
}

func handleSeedAll(ctx context.Context, dbPool *db.Pool) {
	fmt.Println("Seeding all test data...")

	handleSeedUsers(ctx, dbPool, 50)
	handleSeedPartners(ctx, dbPool, 200)
	handleSeedProducts(ctx, dbPool, 500)

	fmt.Println()
	fmt.Println("✓ All test data seeded successfully")
}

func handleSeedUsers(ctx context.Context, dbPool *db.Pool, count int) {
	fmt.Printf("Seeding %d test users...\n", count)

	// Check if res_users table exists
	var exists bool
	err := dbPool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT FROM information_schema.tables
			WHERE table_schema = 'public'
			AND table_name = 'res_users'
		)
	`).Scan(&exists)
	if err != nil || !exists {
		fmt.Println("  ⚠ res_users table not found, skipping")
		return
	}

	created := 0
	for i := 0; i < count; i++ {
		login := fmt.Sprintf("user%d", rand.Intn(100000))
		name := fmt.Sprintf("Test User %d", i+1)
		email := fmt.Sprintf("%s@example.com", login)

		_, err := dbPool.Exec(ctx, `
			INSERT INTO res_users (login, name, email, active, password, created_at, updated_at)
			VALUES ($1, $2, $3, true, '$argon2id$v=19$m=65536,t=1,p=4$r/T9c7xvWcUaIT274xxxMg$Jb/S5gv+6AFmyn19/apMvJ2KAhomXNtlMvuKCh0bpcE', NOW(), NOW())
			ON CONFLICT (login) DO NOTHING
		`, login, name, email)
		if err != nil {
			log.Debug().Err(err).Str("login", login).Msg("Failed to create user")
			continue
		}
		created++
	}

	fmt.Printf("  ✓ Created %d users\n", created)
}

func handleSeedPartners(ctx context.Context, dbPool *db.Pool, count int) {
	fmt.Printf("Seeding %d test partners...\n", count)

	// Check if res_partner table exists
	var exists bool
	err := dbPool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT FROM information_schema.tables
			WHERE table_schema = 'public'
			AND table_name = 'res_partner'
		)
	`).Scan(&exists)
	if err != nil || !exists {
		fmt.Println("  ⚠ res_partner table not found, skipping")
		return
	}

	companies := []string{"Acme Corp", "TechStart Inc", "Global Solutions", "DataDriven Ltd", "CloudFirst"}
	domains := []string{"acme.com", "techstart.io", "globalsol.com", "datadriven.co", "cloudfirst.net"}
	cities := []string{"New York", "San Francisco", "London", "Berlin", "Tokyo", "Sydney", "Paris", "Toronto"}
	countries := []string{"US", "UK", "DE", "JP", "AU", "FR", "CA"}

	created := 0
	for i := 0; i < count; i++ {
		isCompany := rand.Float32() < 0.3 // 30% are companies
		var name, email, phone, city, country string

		if isCompany {
			name = fmt.Sprintf("%s %d", companies[rand.Intn(len(companies))], rand.Intn(1000))
			email = fmt.Sprintf("info@%s%d.com", domains[rand.Intn(len(domains))], rand.Intn(100))
		} else {
			firstNames := []string{"John", "Jane", "Mike", "Sarah", "David", "Lisa", "Tom", "Emma", "Alex", "Maria"}
			lastNames := []string{"Smith", "Johnson", "Williams", "Brown", "Jones", "Garcia", "Miller", "Davis", "Wilson", "Taylor"}
			name = fmt.Sprintf("%s %s", firstNames[rand.Intn(len(firstNames))], lastNames[rand.Intn(len(lastNames))])
			email = fmt.Sprintf("%s.%s%d@%s",
				firstNames[rand.Intn(len(firstNames))],
				lastNames[rand.Intn(len(lastNames))],
				rand.Intn(100),
				domains[rand.Intn(len(domains))])
		}

		phone = fmt.Sprintf("+1-%03d-%03d-%04d", rand.Intn(999), rand.Intn(999), rand.Intn(9999))
		city = cities[rand.Intn(len(cities))]
		country = countries[rand.Intn(len(countries))]

		_, err := dbPool.Exec(ctx, `
			INSERT INTO res_partner (name, email, phone, city, country, is_company, active, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, true, NOW(), NOW())
		`, name, email, phone, city, country, isCompany)
		if err != nil {
			log.Debug().Err(err).Str("name", name).Msg("Failed to create partner")
			continue
		}
		created++
	}

	fmt.Printf("  ✓ Created %d partners\n", created)
}

func handleSeedProducts(ctx context.Context, dbPool *db.Pool, count int) {
	fmt.Printf("Seeding %d test products...\n", count)

	// Check if product_product table exists
	var exists bool
	err := dbPool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT FROM information_schema.tables
			WHERE table_schema = 'public'
			AND table_name = 'product_product'
		)
	`).Scan(&exists)
	if err != nil || !exists {
		fmt.Println("  ⚠ product_product table not found, skipping")
		return
	}

	categories := []string{"Electronics", "Clothing", "Books", "Home & Garden", "Sports", "Toys", "Food", "Health"}
	adjectives := []string{"Premium", "Professional", "Basic", "Deluxe", "Ultimate", "Classic", "Modern", "Eco"}
	nouns := []string{"Widget", "Gadget", "Tool", "Device", "Kit", "Set", "Pack", "Bundle"}

	created := 0
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("%s %s %s %d",
			adjectives[rand.Intn(len(adjectives))],
			categories[rand.Intn(len(categories))],
			nouns[rand.Intn(len(nouns))],
			rand.Intn(1000))

		price := float64(rand.Intn(10000)) / 100.0 + 0.99 // $0.99 - $100.99
		cost := price * (0.4 + rand.Float64()*0.3)        // 40-70% of price
		sku := fmt.Sprintf("SKU-%06d", rand.Intn(999999))

		_, err := dbPool.Exec(ctx, `
			INSERT INTO product_product (name, default_code, list_price, standard_price, active, type, created_at, updated_at)
			VALUES ($1, $2, $3, $4, true, 'product', NOW(), NOW())
		`, name, sku, price, cost)
		if err != nil {
			log.Debug().Err(err).Str("name", name).Msg("Failed to create product")
			continue
		}
		created++
	}

	fmt.Printf("  ✓ Created %d products\n", created)
}

func handleSeedClean(ctx context.Context, dbPool *db.Pool) {
	fmt.Println("⚠ WARNING: This will remove ALL seed data!")
	fmt.Println()
	fmt.Print("Type 'yes' to confirm: ")

	var confirm string
	fmt.Scanln(&confirm)
	if confirm != "yes" {
		fmt.Println("Aborted.")
		return
	}

	fmt.Println()
	fmt.Println("Cleaning seed data...")

	// Delete seeded products (by SKU pattern)
	result, _ := dbPool.Exec(ctx, `DELETE FROM product_product WHERE default_code LIKE 'SKU-%'`)
	fmt.Printf("  ✓ Removed %d products\n", result.RowsAffected())

	// Delete seeded partners (except system partners)
	result, _ = dbPool.Exec(ctx, `DELETE FROM res_partner WHERE id > 10`)
	fmt.Printf("  ✓ Removed %d partners\n", result.RowsAffected())

	// Delete seeded users (except admin and test)
	result, _ = dbPool.Exec(ctx, `DELETE FROM res_users WHERE login LIKE 'user%'`)
	fmt.Printf("  ✓ Removed %d users\n", result.RowsAffected())

	fmt.Println()
	fmt.Println("✓ Seed data cleaned")
}

func init() {
	// Seed random number generator
	rand.Seed(time.Now().UnixNano())
}
