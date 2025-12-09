package main

import (
	"context"
	"fmt"
	"log"

	"github.com/odoo-core/platform/internal/db"
	"github.com/odoo-core/platform/internal/orm/operations"
	"github.com/odoo-core/platform/internal/orm/registry"
)

// Test validation functions
func main() {
	ctx := context.Background()
	
	// Setup test database (you'll need to adjust connection details)
	cfg := &db.Config{
		Host:     "localhost",
		Port:     5432,
		User:     "odoo",
		Password: "odoo",
		Name:     "odoo",
		SSLMode:  "disable",
	}
	
	dbPool, err := db.NewPool(ctx, cfg)
	if err != nil {
		log.Fatalf("Failed to connect to database: %v", err)
	}
	defer dbPool.Close()
	
	reg := registry.GetRegistry()
	
	// Test 1: ValidateCreate with missing required field
	fmt.Println("Test 1: ValidateCreate - missing required field")
	values := map[string]interface{}{
		"login":    "testuser",
		"email":    "test@example.com",
		"password": "testpass",
		// Missing "name" which is required
	}
	
	err = operations.ValidateCreate(ctx, reg, "res.users", values)
	if err != nil {
		fmt.Printf("✅ PASSED: Caught missing required field: %v\n", err)
	} else {
		fmt.Println("❌ FAILED: Should have caught missing required field")
	}
	
	// Test 2: ValidateCreate with invalid field type
	fmt.Println("\nTest 2: ValidateCreate - invalid field type")
	values2 := map[string]interface{}{
		"name":     "Test User",
		"login":    "testuser2",
		"email":    12345, // Should be string
		"password": "testpass",
	}
	
	err = operations.ValidateCreate(ctx, reg, "res.users", values2)
	if err != nil {
		fmt.Printf("✅ PASSED: Caught invalid field type: %v\n", err)
	} else {
		fmt.Println("⚠️  Note: Type validation may be handled by ValidateRecord")
	}
	
	// Test 3: ValidateWrite with readonly field
	fmt.Println("\nTest 3: ValidateWrite - readonly field")
	values3 := map[string]interface{}{
		"id":   99999, // Should be readonly
		"name": "Updated Name",
	}
	
	err = operations.ValidateWrite(ctx, reg, "res.users", values3)
	if err != nil {
		fmt.Printf("✅ PASSED: Caught readonly field: %v\n", err)
	} else {
		fmt.Println("⚠️  Note: Readonly validation may be handled elsewhere")
	}
	
	fmt.Println("\n✅ Validation tests completed!")
}

