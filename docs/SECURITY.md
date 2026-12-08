# GODO Security Documentation

> **Status:** this describes the intended security architecture of a pre-release system. Several P0 gaps exist today (for example default development logins, a built-in JWT fallback key, and the field-access default not working as described below); they are tracked in [completeness/REPORT.md](completeness/REPORT.md) and [PRODUCT_SCOPE.md](PRODUCT_SCOPE.md#current-gaps). Do not treat godo as production-ready. To report a vulnerability, see the root [SECURITY.md](../SECURITY.md).

**Last Updated:** January 29, 2026

---

## Table of Contents

1. [Authentication](#authentication)
2. [Authorization](#authorization)
3. [Field-Level Access Control](#field-level-access-control)
4. [Record Rules (Row-Level Security)](#record-rules)
5. [Development Mode](#development-mode)
6. [Configuration Reference](#configuration-reference)
7. [Production Deployment Checklist](#production-deployment-checklist)
8. [API Security](#api-security)

---

## Authentication

GODO uses **JWT (JSON Web Tokens)** for stateless authentication.

### Login Flow

1. Client sends `POST /auth/login` with `{ "login": "...", "password": "..." }`
2. Server verifies credentials against `res_users` table
3. Password is verified using **Argon2id** hashing (via `VerifyPassword`)
4. On success, a JWT token is returned with user ID, login, and email claims
5. Client includes `Authorization: Bearer <token>` on subsequent requests

### Password Hashing

- **Algorithm**: Argon2id (memory-hard, resistant to GPU attacks)
- **Hash prefix**: `$argon2id$` — passwords stored with this prefix are hashed
- **Plaintext fallback**: Only accepted when `Security.Development` is `true`. In production, passwords without the `$argon2id$` prefix are **rejected**. A warning is logged whenever a plaintext match is attempted.
- **Cost parameter**: Configurable via `security.password_cost` (default: 10)

### Token Configuration

| Setting | Default | Description |
|---------|---------|-------------|
| `security.secret_key` | empty | JWT signing key. **Required outside development mode**: the server refuses to start if it is empty or a published default. In development mode a random per-process key is used. |
| `security.token_expiry` | `24h` | Token lifetime |

### Rate Limiting

- Auth endpoints (`/auth/*`) have stricter rate limiting than general API endpoints
- Prevents brute-force password attacks
- Failed login attempts are logged to the audit trail

### Audit Logging

All authentication events are recorded:
- Successful logins (user ID, IP, user agent)
- Failed login attempts (IP, user agent)
- Logouts (user ID, IP, user agent)

---

## Authorization

GODO implements a **three-layer authorization model**:

### Layer 1: Model Access Rights (`ir.model.access`)

Controls CRUD permissions per model per security group.

| Column | Type | Description |
|--------|------|-------------|
| `model` | string | Model name (e.g., `res.partner`) |
| `group_id` | int | Security group ID (NULL = applies to all users) |
| `perm_read` | bool | Read permission |
| `perm_write` | bool | Write permission |
| `perm_create` | bool | Create permission |
| `perm_unlink` | bool | Delete permission |

**Evaluation**: If any matching rule grants the requested permission, access is allowed. If no rules match, access is denied.

### Layer 2: Record Rules (`ir.rule`)

Row-level security using domain expressions. See [Record Rules](#record-rules).

### Layer 3: Field-Level Access (`ir.model.fields.access`)

Per-field permissions. See [Field-Level Access Control](#field-level-access-control).

### Superuser Bypass

- User ID 1 is the superuser and bypasses all security checks
- Internal operations can use `security.IsSuperuser(ctx)` to check
- The `OptionalAuthMiddleware` sets `uid=0` for unauthenticated requests, which the security layer denies

### Security Groups

Groups are defined in `res.groups` and assigned to users via `res_groups_users_rel`. Groups are referenced by XML ID (e.g., `base.group_user`, `base.group_system`).

Module security data files (`data/security.xml`) define:
- Group definitions
- Model access rights per group
- Record rules per group

---

## Field-Level Access Control

Field-level access restricts which fields a user can read, write, or create on a model.

### How It Works

1. Field access rights are loaded from `ir.model.fields.access` at startup
2. On each read/write/create, the accessible fields are filtered based on the user's groups
3. Restricted fields are silently excluded from responses (no error)

### Default Policy

Field access is **allow unless restricted** (owner decision 2026-12-08):

- A field with **no** `ir.model.fields.access` row is decided by `security.field_access_default_allow` (env `FIELD_ACCESS_DEFAULT_ALLOW`). Its default is `true` in **every** mode: the field is accessible whenever the model ACL (`ir.model.access`) grants the model. Development mode does **not** change this value.
- A field **with** one or more active rows is accessible only if a row that applies to the user (a global row, or a row for one of the user's groups) grants the permission (read, write or create). Otherwise it is denied, whatever the default. Rows therefore restrict in every mode.
- Superusers bypass field access.

| `field_access_default_allow` | Field without rows | Field with rows |
|------------------------------|--------------------|-----------------|
| `true` (default) | Allowed (model ACL still applies) | Allowed only by an applicable granting row |
| `false` | **Denied** to every non-superuser (only `id` is returned on read) | Allowed only by an applicable granting row |

A `FIELD_ACCESS_DEFAULT_ALLOW` value that is not a boolean fails closed to `false` and prints a warning at startup. The configured value is applied by every load path: service start, `LoadFieldAccessRights`, and the `Reload` that follows any ACL or rule edit.

To hide a sensitive field, add a row for it: a row for the groups that may see it, or a global row with the permission off to hide it from everyone but the superuser.

### Defining Field Access Rules

In module `data/security.xml`:

```xml
<record id="field_access_partner_phone" model="ir.model.fields.access">
    <field name="model">res.partner</field>
    <field name="field_name">phone</field>
    <field name="group">base.group_user</field>
    <field name="perm_read">true</field>
    <field name="perm_write">false</field>
    <field name="perm_create">true</field>
    <field name="active">true</field>
</record>
```

---

## Record Rules

Record rules provide **row-level security** by appending domain filters to queries.

### How It Works

1. Record rules are defined in `ir.rule` with a domain expression
2. Before every search/read/write/delete, the domain is merged with the user's applicable rules
3. Users can only access records that match at least one of their rules

### Rule Types

| Type | `global` | Behavior |
|------|----------|----------|
| Global | `true` | Applied to all users, rules are ANDed together |
| Group-based | `false` | Applied only to users in the rule's group, rules are ORed within a group |

### Example

```xml
<!-- Users can only see their own partners -->
<record id="rule_partner_own" model="ir.rule">
    <field name="name">Own Partners</field>
    <field name="model_id" ref="model_res_partner"/>
    <field name="domain">[["user_id", "=", user.id]]</field>
    <field name="groups" eval="[(4, ref('base.group_user'))]"/>
    <field name="perm_read">true</field>
    <field name="perm_write">true</field>
</record>
```

### Domain Functions

Record rule domains support dynamic functions:
- `user.id` — Current user's ID
- `user.company_id` — Current user's company ID
- `today()` — Current date
- `now()` — Current timestamp

---

## Development Mode

Development mode relaxes security for local development. It is enabled when **any** of the following is true:

| Condition | Example |
|-----------|---------|
| `DEVELOPMENT` env var is truthy | `DEVELOPMENT=true` |
| `security.development` config is `true` | In `config.yaml` |
| `GO_ENV` equals `development` | `GO_ENV=development` |
| `GODO_DEV` equals `1` | `GODO_DEV=1` |
| `GODO_TEST` equals `1` | `GODO_TEST=1` |

### What Development Mode Enables

- Plaintext password authentication (passwords not starting with `$argon2id$`)
- Debug logging features (request/response body logging)

Development mode does not change the field-access default; see [Default Policy](#default-policy).

### Safety Guardrail

If `GO_ENV=production` is set but development mode would otherwise be enabled, the server **forces development mode OFF** and logs a critical warning. This prevents accidental misconfiguration in production.

---

## Configuration Reference

All security-related configuration options:

```yaml
security:
  # JWT signing key. Required outside development mode (no default; the server
  # refuses to start without it). Prefer the SECRET_KEY environment variable.
  secret_key: ""

  # JWT token lifetime
  token_expiry: "24h"

  # Argon2id cost parameter for password hashing
  password_cost: 10

  # Enable CORS
  enable_cors: true

  # Allowed CORS origins
  allowed_origins:
    - "*"

  # Development mode (relaxed security)
  development: false

  # Policy for a field with no ir.model.fields.access row, in every mode:
  # true (default) = allowed when the model ACL allows the model; rows restrict
  # false = denied to every non-superuser
  field_access_default_allow: true
```

### Environment Variables

| Variable | Config Key | Description |
|----------|-----------|-------------|
| `SECRET_KEY` | `security.secret_key` | JWT signing secret (`JWT_SECRET` takes precedence). Required outside development mode |
| `GODO_ADMIN_PASSWORD` | — | Initial admin password on first run outside development mode (min. 12 characters); unset = one-time generated password in the log |
| `DEVELOPMENT` | `security.development` | Enable development mode |
| `FIELD_ACCESS_DEFAULT_ALLOW` | `security.field_access_default_allow` | Field access policy for fields without rows (default `true`; a non-boolean value means `false`) |
| `GO_ENV` | — | Set to `production` to prevent dev mode |
| `GODO_DEV` | — | Set to `1` for development mode |
| `GODO_TEST` | — | Set to `1` for test mode. It enables development mode: never set it in production |

---

## Production Deployment Checklist

Before deploying to production, verify the following:

### Critical

- [ ] **Set `SECRET_KEY`** to a strong, unique value (at least 32 random characters)
- [ ] **Ensure `DEVELOPMENT` is not set** (or set to `false`)
- [ ] **Ensure `GO_ENV` is set to `production`** (safety guardrail against dev mode)
- [ ] **Ensure `GODO_DEV` is not set** to `1`
- [ ] **Hash all user passwords** with Argon2id (no plaintext passwords in `res_users`)
- [ ] **Set `database.sslmode`** to `require` or `verify-full`

### Recommended

- [ ] **Set `allowed_origins`** to specific domains (not `*`)
- [ ] **Review field access rules** — ensure sensitive fields have explicit access rights
- [ ] **Review record rules** — ensure row-level security is appropriate for multi-tenant setups
- [ ] **Enable audit logging** for compliance
- [ ] **Set `database.log_queries`** to `false` (avoid logging sensitive data)
- [ ] **Configure `slow_query_threshold`** for performance monitoring
- [ ] **Use HTTPS termination** via reverse proxy (nginx, Caddy, etc.)
- [ ] **Add `ir.model.fields.access` rows for sensitive fields** — fields without rows are readable by anyone the model ACL admits (`field_access_default_allow=true`, the default); set it to `false` only if every needed field has a granting row

### Monitoring

- [ ] Monitor startup logs for `WARNING` and `CRITICAL` messages
- [ ] Monitor audit logs for failed login patterns
- [ ] Set up alerting on rate limit hits on `/auth/login`

---

## API Security

### Request Authentication

All API endpoints under `/api/v1/` require a valid JWT token in the `Authorization: Bearer <token>` header, except:
- `GET /health` — Health check (unauthenticated)
- `GET /ready` — Readiness probe (unauthenticated)
- `POST /auth/login` — Login (unauthenticated)
- `GET /api/v1/i18n/*` — Translation endpoints (optional auth)

### Input Validation

- All database queries use **parameterized queries** (no SQL injection)
- Domain expressions are parsed and validated before execution
- Request bodies are validated via Gin's binding framework
- File uploads (attachments) are validated for size and type

### Rate Limiting

| Endpoint Group | Limit | Purpose |
|---------------|-------|---------|
| Auth endpoints | Strict | Prevent brute-force |
| General API | Standard | Prevent abuse |

### CORS

CORS is enabled by default with configurable origins. In production, set `security.allowed_origins` to your specific frontend domain(s).

### HTTP Headers

- `X-Request-ID` — Request correlation for log tracing
- `ETag` / `If-None-Match` — HTTP caching with 304 Not Modified support
- `X-Response-Time` — Response timing for monitoring
