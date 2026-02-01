//go:build ignore

package main

import (
    "context"
    "fmt"
    "os"
    "github.com/buya-v/godo/internal/db"
)

func main() {
    ctx := context.Background()
    pool, err := db.NewPool(ctx, "localhost", 5433, "godo", "godo", "godo_test")
    if err != nil {
        fmt.Println("Error:", err)
        os.Exit(1)
    }
    defer pool.Close()
    
    // Create table
    _, _ = pool.Exec(ctx, `DROP TABLE IF EXISTS res_partner3`)
    _, err = pool.Exec(ctx, `
        CREATE TABLE res_partner3 (
            id SERIAL PRIMARY KEY,
            name VARCHAR(255),
            email VARCHAR(255)
        )
    `)
    if err != nil {
        fmt.Println("Create error:", err)
        return
    }
    
    // Insert record
    var recordID int64
    err = pool.QueryRow(ctx, `
        INSERT INTO res_partner3 (name, email)
        VALUES ($1, $2)
        RETURNING id
    `, "John Doe", "john@example.com").Scan(&recordID)
    if err != nil {
        fmt.Println("Insert error:", err)
        return
    }
    fmt.Printf("Inserted record ID: %d (type: %T)\n", recordID, recordID)
    
    // Now check what the unique query would return
    sql := `SELECT COUNT(*) FROM "res_partner3" WHERE "email" = $1 AND id != $2`
    var count int
    err = pool.QueryRow(ctx, sql, "john@example.com", recordID).Scan(&count)
    if err != nil {
        fmt.Println("Query error:", err)
        return
    }
    fmt.Printf("Count of duplicate emails (excluding our record): %d\n", count)
}
