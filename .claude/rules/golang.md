---
paths: "backend/**/*.go"
---

# Go Code Rules

## Error Handling
- Always check and handle errors explicitly
- Return errors to caller, don't swallow them
- Use `fmt.Errorf("context: %w", err)` to wrap errors with context
- Log errors with zerolog: `log.Error().Err(err).Msg("description")`

## Context
- Pass `context.Context` as first parameter for I/O functions
- Use `ctx` as the variable name
- Check context cancellation for long operations

## Naming
- Use MixedCaps (PascalCase for exported, camelCase for unexported)
- Acronyms should be all caps: `userID`, `httpClient`, `apiURL`
- Interface names often end in `-er`: `Reader`, `Writer`, `Handler`

## Structs and Types
- Use explicit types, avoid empty interface `interface{}`
- Define types for domain concepts
- Use pointer receivers for methods that modify state

## Database Operations
- Always use parameterized queries to prevent SQL injection
- Use transactions for multi-step operations
- Close rows after iteration: `defer rows.Close()`

## Testing
- Use table-driven tests
- Test file should be `*_test.go` in same package
- Use `t.Run()` for subtests
- Use `testutil` helpers for common setup

## Security
- Check user permissions before operations
- Use `security.IsSuperuser(ctx)` for admin-only operations
- Apply record rules for row-level security

## Logging
```go
// Use structured logging
log.Info().
    Str("model", modelName).
    Int64("user_id", userID).
    Msg("Operation completed")

// Log errors with context
log.Error().Err(err).Str("model", modelName).Msg("Failed to create record")
```

## Common Patterns

### ORM Operations
```go
// Search records
records, err := operations.Search(ctx, dbPool, registry, model, domain, limit, offset)

// Read single record
record, err := operations.ReadOne(ctx, dbPool, registry, model, table, id, fields)

// Create record
id, err := operations.Create(ctx, dbPool, registry, model, table, values)
```

### API Handlers
```go
func (r *Router) HandlerName(c *gin.Context) {
    ctx := c.Request.Context()

    // Check authentication
    userID, ok := security.GetUserID(ctx)
    if !ok {
        r.respondWithError(c, 401, fmt.Errorf("not authenticated"))
        return
    }

    // Business logic...

    c.JSON(200, gin.H{"result": data})
}
```
