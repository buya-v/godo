# Test API Endpoint

Test or debug API: $ARGUMENTS

## Authentication

```bash
# Login and get token
curl -s -X POST http://localhost:8081/auth/login \
  -H "Content-Type: application/json" \
  -d '{"login":"admin","password":"admin"}' | jq '.token'

# Set token for subsequent requests
TOKEN="<token_from_above>"
```

## Common API Endpoints

### Model Operations
```bash
# Search and read records
curl -X POST "http://localhost:8081/api/v1/<model>/search_read" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"domain": [], "fields": [], "limit": 10}'

# Create record
curl -X POST "http://localhost:8081/api/v1/<model>/create" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"values": {"name": "Test"}}'

# Update record
curl -X POST "http://localhost:8081/api/v1/<model>/write" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"ids": [1], "values": {"name": "Updated"}}'

# Delete record
curl -X POST "http://localhost:8081/api/v1/<model>/unlink" \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"ids": [1]}'
```

### System Endpoints
```bash
# Health check
curl http://localhost:8081/health

# Get menus
curl "http://localhost:8081/api/v1/menus" \
  -H "Authorization: Bearer $TOKEN"

# List modules
curl "http://localhost:8081/api/v1/modules" \
  -H "Authorization: Bearer $TOKEN"

# Execute action
curl "http://localhost:8081/api/v1/actions/window/1" \
  -H "Authorization: Bearer $TOKEN"
```

## Domain Syntax

Domains filter records using tuples: `[field, operator, value]`

```json
{
  "domain": [
    ["active", "=", true],
    ["name", "ilike", "test"],
    "|", ["type", "=", "a"], ["type", "=", "b"]
  ]
}
```

Operators: `=`, `!=`, `>`, `<`, `>=`, `<=`, `like`, `ilike`, `in`, `not in`

## Debugging

```bash
# Check backend logs
docker compose logs -f backend

# Direct database query
docker exec godo-postgres psql -U godo -d godo -c "SELECT * FROM <table> LIMIT 5;"
```
