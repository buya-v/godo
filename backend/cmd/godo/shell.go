package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/buya-v/godo/internal/db"
	"github.com/buya-v/godo/internal/orm/computed"
	"github.com/buya-v/godo/internal/orm/constraint"
	dom "github.com/buya-v/godo/internal/orm/domain"
	"github.com/buya-v/godo/internal/orm/operations"
	"github.com/buya-v/godo/internal/orm/registry"
	"github.com/buya-v/godo/internal/security"
)

func handleShell(dbPool *db.Pool) {
	fmt.Println("godo Interactive Shell")
	fmt.Println("Type 'help' for available commands, 'exit' to quit")
	fmt.Println()

	reg := registry.GetRegistry()
	ctx := context.Background()

	// Create a superuser context for shell
	ctx = security.WithSuperuser(ctx, true)
	ctx = security.WithUserID(ctx, 1) // Default user ID

	scanner := bufio.NewScanner(os.Stdin)

	for {
		fmt.Print("godo> ")
		if !scanner.Scan() {
			break
		}

		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}

		if line == "exit" || line == "quit" {
			break
		}

		if line == "help" {
			printShellHelp()
			continue
		}

		// Parse command
		parts := strings.Fields(line)
		if len(parts) == 0 {
			continue
		}

		command := parts[0]
		args := parts[1:]

		switch command {
		case "search":
			handleShellSearch(ctx, dbPool, reg, args)
		case "read":
			handleShellRead(ctx, dbPool, reg, args)
		case "create":
			handleShellCreate(ctx, dbPool, reg, args)
		case "write":
			handleShellWrite(ctx, dbPool, reg, args)
		case "unlink":
			handleShellUnlink(ctx, dbPool, reg, args)
		case "models":
			handleShellModels(reg)
		default:
			fmt.Printf("Unknown command: %s. Type 'help' for available commands.\n", command)
		}
	}

	fmt.Println("Goodbye!")
}

func printShellHelp() {
	fmt.Println("Available commands:")
	fmt.Println("  search <model> [domain]  - Search records")
	fmt.Println("  read <model> <id>        - Read a record by ID")
	fmt.Println("  create <model> <field=value>... - Create a record")
	fmt.Println("  write <model> <id> <field=value>... - Update a record")
	fmt.Println("  unlink <model> <id>      - Delete a record")
	fmt.Println("  models                   - List all models")
	fmt.Println("  help                     - Show this help")
	fmt.Println("  exit                     - Exit shell")
}

func handleShellSearch(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, args []string) {
	if len(args) < 1 {
		fmt.Println("Usage: search <model> [domain]")
		return
	}

	model := args[0]
	modelDef, ok := reg.Get(model)
	if !ok {
		fmt.Printf("Model not found: %s\n", model)
		return
	}

	// Parse domain if provided
	var domDomain dom.Domain
	if len(args) > 1 {
		domainStr := strings.Join(args[1:], " ")
		parsedDomain, err := dom.ParseString(domainStr)
		if err != nil {
			fmt.Printf("Error parsing domain: %v\n", err)
			fmt.Println("Domain format: JSON array like [['field', '=', 'value']] or Python-like [('field', '=', 'value')]")
			return
		}
		domDomain = parsedDomain
	}

	ids, err := operations.Search(ctx, dbPool, model, modelDef.Table(), domDomain, 100, 0, "")
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	fmt.Printf("Found %d records\n", len(ids))
	if len(ids) > 0 {
		fmt.Printf("IDs: %v\n", ids)
	}
}

func handleShellRead(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, args []string) {
	if len(args) < 2 {
		fmt.Println("Usage: read <model> <id>")
		return
	}

	model := args[0]
	modelDef, ok := reg.Get(model)
	if !ok {
		fmt.Printf("Model not found: %s\n", model)
		return
	}

	var id int64
	if _, err := fmt.Sscanf(args[1], "%d", &id); err != nil {
		fmt.Printf("Invalid ID: %s\n", args[1])
		return
	}

	records, err := operations.Read(ctx, dbPool, reg, model, modelDef.Table(), []int64{id}, []string{})
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	if len(records) == 0 {
		fmt.Printf("Record not found\n")
		return
	}

	fmt.Println("Record:")
	for key, value := range records[0] {
		fmt.Printf("  %s: %v\n", key, value)
	}
}

func handleShellCreate(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, args []string) {
	if len(args) < 1 {
		fmt.Println("Usage: create <model> <field=value> [field=value]...")
		return
	}

	model := args[0]
	modelDef, ok := reg.Get(model)
	if !ok {
		fmt.Printf("Model not found: %s\n", model)
		return
	}

	// Parse field=value pairs
	values := make(map[string]interface{})
	for i := 1; i < len(args); i++ {
		parts := strings.SplitN(args[i], "=", 2)
		if len(parts) != 2 {
			fmt.Printf("Invalid field assignment: %s (expected field=value)\n", args[i])
			return
		}
		fieldName := strings.TrimSpace(parts[0])
		fieldValue := strings.TrimSpace(parts[1])

		// Try to convert to appropriate type
		field, ok := modelDef.Fields()[fieldName]
		if !ok {
			fmt.Printf("Field not found: %s\n", fieldName)
			return
		}

		// Simple type conversion based on field type
		switch field.Type() {
		case "integer":
			var intVal int64
			if _, err := fmt.Sscanf(fieldValue, "%d", &intVal); err != nil {
				fmt.Printf("Invalid integer value for %s: %s\n", fieldName, fieldValue)
				return
			}
			values[fieldName] = intVal
		case "boolean":
			values[fieldName] = fieldValue == "true" || fieldValue == "1"
		case "float":
			var floatVal float64
			if _, err := fmt.Sscanf(fieldValue, "%f", &floatVal); err != nil {
				fmt.Printf("Invalid float value for %s: %s\n", fieldName, fieldValue)
				return
			}
			values[fieldName] = floatVal
		default:
			values[fieldName] = fieldValue
		}
	}

	// Create recompute manager and constraint validator for shell operations
	recomputeMgr := computed.NewRecomputeManager(dbPool)
	constraintValidator := constraint.NewValidator(dbPool)

	id, err := operations.Create(ctx, dbPool, reg, recomputeMgr, constraintValidator, model, modelDef.Table(), values)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	fmt.Printf("✓ Record created with ID: %d\n", id)
}

func handleShellWrite(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, args []string) {
	if len(args) < 3 {
		fmt.Println("Usage: write <model> <id> <field=value> [field=value]...")
		return
	}

	model := args[0]
	modelDef, ok := reg.Get(model)
	if !ok {
		fmt.Printf("Model not found: %s\n", model)
		return
	}

	var id int64
	if _, err := fmt.Sscanf(args[1], "%d", &id); err != nil {
		fmt.Printf("Invalid ID: %s\n", args[1])
		return
	}

	// Parse field=value pairs
	values := make(map[string]interface{})
	for i := 2; i < len(args); i++ {
		parts := strings.SplitN(args[i], "=", 2)
		if len(parts) != 2 {
			fmt.Printf("Invalid field assignment: %s (expected field=value)\n", args[i])
			return
		}
		fieldName := strings.TrimSpace(parts[0])
		fieldValue := strings.TrimSpace(parts[1])

		// Try to convert to appropriate type
		field, ok := modelDef.Fields()[fieldName]
		if !ok {
			fmt.Printf("Field not found: %s\n", fieldName)
			return
		}

		// Simple type conversion based on field type
		switch field.Type() {
		case "integer":
			var intVal int64
			if _, err := fmt.Sscanf(fieldValue, "%d", &intVal); err != nil {
				fmt.Printf("Invalid integer value for %s: %s\n", fieldName, fieldValue)
				return
			}
			values[fieldName] = intVal
		case "boolean":
			values[fieldName] = fieldValue == "true" || fieldValue == "1"
		case "float":
			var floatVal float64
			if _, err := fmt.Sscanf(fieldValue, "%f", &floatVal); err != nil {
				fmt.Printf("Invalid float value for %s: %s\n", fieldName, fieldValue)
				return
			}
			values[fieldName] = floatVal
		default:
			values[fieldName] = fieldValue
		}
	}

	// Create recompute manager and constraint validator for shell operations
	recomputeMgr := computed.NewRecomputeManager(dbPool)
	constraintValidator := constraint.NewValidator(dbPool)

	err := operations.Write(ctx, dbPool, reg, recomputeMgr, constraintValidator, model, modelDef.Table(), []int64{id}, values)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	fmt.Printf("✓ Record %d updated successfully\n", id)
}

func handleShellUnlink(ctx context.Context, dbPool *db.Pool, reg *registry.Registry, args []string) {
	if len(args) < 2 {
		fmt.Println("Usage: unlink <model> <id> [id]...")
		return
	}

	model := args[0]
	modelDef, ok := reg.Get(model)
	if !ok {
		fmt.Printf("Model not found: %s\n", model)
		return
	}

	var ids []int64
	for i := 1; i < len(args); i++ {
		var id int64
		if _, err := fmt.Sscanf(args[i], "%d", &id); err != nil {
			fmt.Printf("Invalid ID: %s\n", args[i])
			return
		}
		ids = append(ids, id)
	}

	recomputeMgr := computed.NewRecomputeManager(dbPool)
	err := operations.Unlink(ctx, dbPool, reg, recomputeMgr, model, modelDef.Table(), ids)
	if err != nil {
		fmt.Printf("Error: %v\n", err)
		return
	}

	fmt.Printf("✓ %d record(s) deleted successfully\n", len(ids))
}

func handleShellModels(reg *registry.Registry) {
	models := reg.List()
	fmt.Printf("Available models (%d):\n", len(models))
	for _, model := range models {
		fmt.Printf("  - %s\n", model)
	}
}

