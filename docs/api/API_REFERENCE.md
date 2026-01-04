# Godo API Reference

Godo provides both REST and JSON-RPC APIs for interacting with business data.

## Base URL

```
http://localhost:8080
```

## Authentication

### Login

Obtain a JWT token for authenticated requests.

```http
POST /auth/login
Content-Type: application/json

{
  "login": "admin",
  "password": "admin"
}
```

**Response (200 OK):**
```json
{
  "access_token": "eyJhbGciOiJIUzI1NiIs...",
  "token_type": "Bearer",
  "expires_in": 86400,
  "user_id": 1,
  "name": "Administrator"
}
```

**Error Response (401 Unauthorized):**
```json
{
  "error": "Invalid credentials"
}
```

### Using the Token

Include the token in the `Authorization` header:

```http
GET /api/v1/res.partner
Authorization: Bearer eyJhbGciOiJIUzI1NiIs...
```

### Logout

```http
POST /auth/logout
Authorization: Bearer <token>
```

---

## REST API

### List Records

Retrieve a list of records with optional filtering and pagination.

```http
GET /api/v1/:model
```

**Query Parameters:**

| Parameter | Type | Description |
|-----------|------|-------------|
| `limit` | int | Max records to return (default: 80) |
| `offset` | int | Records to skip (default: 0) |
| `order` | string | Sort order (e.g., "name asc", "created_at desc") |
| `fields` | string | Comma-separated field names |
| `include_total` | bool | Include total count in response |
| `<field>` | any | Filter by field value |

**Examples:**

```bash
# Basic list
curl http://localhost:8080/api/v1/res.partner

# With pagination
curl "http://localhost:8080/api/v1/res.partner?limit=10&offset=20"

# With total count
curl "http://localhost:8080/api/v1/res.partner?limit=10&include_total=true"

# Filter by field
curl "http://localhost:8080/api/v1/res.partner?is_company=true"

# Specific fields only
curl "http://localhost:8080/api/v1/res.partner?fields=id,name,email"

# With ordering
curl "http://localhost:8080/api/v1/res.partner?order=name%20asc"
```

**Response (200 OK):**
```json
{
  "records": [
    {
      "id": 1,
      "name": "Acme Corp",
      "email": "contact@acme.com",
      "is_company": true,
      "active": true
    },
    {
      "id": 2,
      "name": "John Doe",
      "email": "john@example.com",
      "is_company": false,
      "active": true
    }
  ],
  "pagination": {
    "total": 150,
    "limit": 10,
    "offset": 0,
    "has_next": true,
    "has_prev": false
  }
}
```

---

### Get Single Record

Retrieve a single record by ID.

```http
GET /api/v1/:model/:id
```

**Query Parameters:**

| Parameter | Type | Description |
|-----------|------|-------------|
| `fields` | string | Comma-separated field names |

**Example:**

```bash
curl http://localhost:8080/api/v1/res.partner/1
```

**Response (200 OK):**
```json
{
  "id": 1,
  "name": "Acme Corp",
  "email": "contact@acme.com",
  "phone": "+1-555-0100",
  "is_company": true,
  "active": true,
  "country_id": 1,
  "created_at": "2024-01-15T10:30:00Z",
  "updated_at": "2024-01-15T10:30:00Z"
}
```

**Error Response (404 Not Found):**
```json
{
  "error": "Record not found"
}
```

---

### Create Record

Create a new record.

```http
POST /api/v1/:model
Content-Type: application/json

{
  "field1": "value1",
  "field2": "value2"
}
```

**Example:**

```bash
curl -X POST http://localhost:8080/api/v1/res.partner \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <token>" \
  -d '{
    "name": "New Partner",
    "email": "partner@example.com",
    "is_company": true
  }'
```

**Response (201 Created):**
```json
{
  "id": 10,
  "name": "New Partner",
  "email": "partner@example.com",
  "is_company": true,
  "active": true,
  "created_at": "2024-01-20T14:30:00Z",
  "updated_at": "2024-01-20T14:30:00Z"
}
```

**Error Response (400 Bad Request):**
```json
{
  "error": "Validation failed: name is required"
}
```

---

### Update Record

Update an existing record.

```http
PUT /api/v1/:model/:id
Content-Type: application/json

{
  "field1": "new_value"
}
```

**Example:**

```bash
curl -X PUT http://localhost:8080/api/v1/res.partner/10 \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <token>" \
  -d '{
    "email": "updated@example.com",
    "phone": "+1-555-0200"
  }'
```

**Response (200 OK):**
```json
{
  "id": 10,
  "name": "New Partner",
  "email": "updated@example.com",
  "phone": "+1-555-0200",
  "is_company": true,
  "active": true,
  "updated_at": "2024-01-20T15:00:00Z"
}
```

---

### Delete Record

Delete a record.

```http
DELETE /api/v1/:model/:id
```

**Example:**

```bash
curl -X DELETE http://localhost:8080/api/v1/res.partner/10 \
  -H "Authorization: Bearer <token>"
```

**Response (200 OK):**
```json
{
  "message": "Record deleted successfully"
}
```

---

### Search Read

Search records with domain filters and return specific fields.

```http
POST /api/v1/:model/search_read
Content-Type: application/json

{
  "domain": [["field", "operator", "value"]],
  "fields": ["field1", "field2"],
  "limit": 20,
  "offset": 0,
  "order": "name asc"
}
```

**Domain Operators:**

| Operator | Description | Example |
|----------|-------------|---------|
| `=` | Equals | `["active", "=", true]` |
| `!=` | Not equals | `["state", "!=", "cancelled"]` |
| `>` | Greater than | `["amount", ">", 100]` |
| `>=` | Greater or equal | `["date", ">=", "2024-01-01"]` |
| `<` | Less than | `["quantity", "<", 10]` |
| `<=` | Less or equal | `["priority", "<=", 2]` |
| `like` | Contains (case-sensitive) | `["name", "like", "Corp"]` |
| `ilike` | Contains (case-insensitive) | `["email", "ilike", "@gmail"]` |
| `in` | In list | `["state", "in", ["draft", "sent"]]` |
| `not in` | Not in list | `["id", "not in", [1, 2, 3]]` |

**Combining Conditions:**

Use `&` (AND) and `|` (OR) operators:

```json
{
  "domain": [
    "&",
    ["is_company", "=", true],
    "|",
    ["country_id", "=", 1],
    ["country_id", "=", 2]
  ]
}
```

**Example:**

```bash
curl -X POST http://localhost:8080/api/v1/res.partner/search_read \
  -H "Content-Type: application/json" \
  -d '{
    "domain": [
      "&",
      ["is_company", "=", true],
      ["active", "=", true]
    ],
    "fields": ["id", "name", "email", "country_id"],
    "limit": 10,
    "order": "name asc"
  }'
```

**Response (200 OK):**
```json
{
  "records": [
    {
      "id": 1,
      "name": "Acme Corp",
      "email": "contact@acme.com",
      "country_id": 1
    }
  ],
  "length": 1
}
```

---

### Call Method

Call a custom method on a model.

```http
POST /api/v1/:model/call_kw/:method
Content-Type: application/json

{
  "args": [],
  "kwargs": {}
}
```

**Example:**

```bash
curl -X POST http://localhost:8080/api/v1/sale.order/call_kw/action_confirm \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer <token>" \
  -d '{
    "args": [[1, 2, 3]],
    "kwargs": {}
  }'
```

---

## JSON-RPC API

### Single Request

```http
POST /jsonrpc
Content-Type: application/json

{
  "jsonrpc": "2.0",
  "method": "call",
  "params": {
    "model": "res.partner",
    "method": "search_read",
    "args": [[["active", "=", true]]],
    "kwargs": {
      "fields": ["name", "email"],
      "limit": 10
    }
  },
  "id": 1
}
```

**Response:**
```json
{
  "jsonrpc": "2.0",
  "id": 1,
  "result": [
    {"id": 1, "name": "Acme Corp", "email": "contact@acme.com"},
    {"id": 2, "name": "John Doe", "email": "john@example.com"}
  ]
}
```

### Batch Request

```http
POST /jsonrpc/batch
Content-Type: application/json

[
  {
    "jsonrpc": "2.0",
    "method": "call",
    "params": {
      "model": "res.partner",
      "method": "search_count",
      "args": [[["is_company", "=", true]]]
    },
    "id": 1
  },
  {
    "jsonrpc": "2.0",
    "method": "call",
    "params": {
      "model": "res.users",
      "method": "search_count",
      "args": [[["active", "=", true]]]
    },
    "id": 2
  }
]
```

### Available Methods

| Method | Description |
|--------|-------------|
| `search` | Return record IDs matching domain |
| `search_read` | Search and return record data |
| `search_count` | Count records matching domain |
| `read` | Read specific records by IDs |
| `create` | Create new record(s) |
| `write` | Update record(s) |
| `unlink` | Delete record(s) |
| `name_get` | Get display names for IDs |
| `fields_get` | Get model field definitions |

---

## Module API

### List Modules

```http
GET /api/v1/modules
```

**Response:**
```json
{
  "modules": [
    {
      "name": "base",
      "display_name": "Base",
      "version": "1.0.0",
      "installed": true,
      "description": "Core module"
    },
    {
      "name": "crm",
      "display_name": "CRM",
      "version": "1.0.0",
      "installed": false,
      "description": "Customer Relationship Management"
    }
  ]
}
```

### Install Module

```http
POST /api/v1/modules/:name/install
Authorization: Bearer <admin_token>
```

### Uninstall Module

```http
POST /api/v1/modules/:name/uninstall
Authorization: Bearer <admin_token>
```

---

## Views API

### Get View

```http
GET /api/v1/views/:model/:type
```

**Example:**

```bash
curl http://localhost:8080/api/v1/views/res.partner/list
```

**Response:**
```json
{
  "model": "res.partner",
  "type": "list",
  "arch": "<list>...</list>",
  "fields": {
    "name": {"type": "char", "string": "Name"},
    "email": {"type": "char", "string": "Email"}
  }
}
```

---

## Menus API

### Get Menus

```http
GET /api/v1/menus
```

**Response:**
```json
{
  "menus": [
    {
      "id": 1,
      "name": "CRM",
      "parent_id": null,
      "sequence": 20,
      "action": "crm_lead_action",
      "children": [
        {
          "id": 2,
          "name": "Pipeline",
          "parent_id": 1,
          "sequence": 10,
          "action": "crm_lead_action_pipeline"
        }
      ]
    }
  ]
}
```

---

## Actions API

### Get Action

```http
GET /api/v1/actions/:id
```

**Response:**
```json
{
  "id": 1,
  "name": "Leads",
  "type": "ir.actions.act_window",
  "res_model": "crm.lead",
  "view_mode": "list,form,kanban",
  "domain": "[('type', '=', 'lead')]",
  "context": "{}"
}
```

---

## Health & Monitoring

### Health Check (Simple)

```http
GET /health
```

**Response (200 OK):**
```json
{
  "status": "healthy"
}
```

### Health Check (Detailed)

```http
GET /health/detailed
```

**Response:**
```json
{
  "status": "healthy",
  "version": "1.0.0",
  "uptime": "2h30m15s",
  "database": {
    "status": "connected",
    "latency_ms": 2
  },
  "memory": {
    "alloc_mb": 45,
    "sys_mb": 120
  }
}
```

### Readiness Check

```http
GET /ready
```

---

## Asset Manifest

Get static assets for all modules.

```http
GET /api/v1/assets/manifest
```

**Response:**
```json
{
  "crm": {
    "css": ["/static/crm/css/crm.css"],
    "js": ["/static/crm/js/crm.js"]
  },
  "product": {
    "css": ["/static/product/css/product.css"],
    "js": []
  }
}
```

---

## Error Responses

All errors follow this format:

```json
{
  "error": "Error message here"
}
```

### HTTP Status Codes

| Code | Description |
|------|-------------|
| 200 | Success |
| 201 | Created |
| 400 | Bad Request (validation error) |
| 401 | Unauthorized (missing/invalid token) |
| 403 | Forbidden (insufficient permissions) |
| 404 | Not Found |
| 409 | Conflict (duplicate, constraint violation) |
| 422 | Unprocessable Entity |
| 429 | Too Many Requests (rate limited) |
| 500 | Internal Server Error |

---

## Rate Limiting

API endpoints are rate-limited:

- **Standard API**: 100 requests per minute per IP
- **Auth endpoints**: 10 requests per minute per IP

When rate limited, you'll receive:

```http
HTTP/1.1 429 Too Many Requests
Retry-After: 60

{
  "error": "Rate limit exceeded. Try again in 60 seconds."
}
```

---

## Response Compression

The API supports gzip compression. Include the `Accept-Encoding` header:

```bash
curl -H "Accept-Encoding: gzip" http://localhost:8080/api/v1/res.partner
```

Responses larger than 1KB are automatically compressed.

---

## Request ID

Every request includes a unique `X-Request-ID` header for tracing:

```http
X-Request-ID: 550e8400-e29b-41d4-a716-446655440000
```

You can also provide your own:

```bash
curl -H "X-Request-ID: my-custom-id" http://localhost:8080/api/v1/res.partner
```

---

## CORS

The API allows cross-origin requests from configured origins. Default development origins:

- `http://localhost:5173`
- `http://localhost:3000`
- `http://localhost:8080`

Configure additional origins via environment variables or config file.
