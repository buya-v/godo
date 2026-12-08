# Security, identity and base configuration — completeness review

Run 2026-12-08-completeness-review, task T2, fork base baa50a2 (`git diff --stat baa50a2 HEAD -- backend frontend` is empty, so every citation holds at HEAD too).

## Verdict
The building blocks are in place. Model ACLs, global/group record rules with correct union/AND composition, by-id rule enforcement on read/write/unlink/create, credential masking, company-membership isolation, external IDs and config parameters all exist and have DB-backed tests. The layer around them is not safe to ship, though. Five security defects are live in shipped behaviour. The translation write/delete/list API needs no login. Revoked groups, archived users and demoted superusers keep their access until a restart, because two in-process caches are never invalidated. Every boot resets a `test`/`test` login. The JWT signing key falls back to a constant committed in the repo. A record rule whose domain does not parse is skipped, so it fails open. Separately, outside development mode field-level access denies every field to non-superusers, which makes the product unusable for ordinary users. The single most important gap is G2 (privilege revocation never takes effect in the running process), because it undermines every other control in this area. Two other areas are missing or unbuilt: implied groups are absent, and translations still use the dead `ir_translation` design (roadmap run 4).
Scope items: C 2, P 16, M 2, X 0.

## Scope coverage
| Item | Source | Status | Evidence | Notes |
|---|---|---|---|---|
| Users (`res.users`) | SCOPE §framework 2 | Partial | `backend/modules/base/models/res_users_model.go:13`, `backend/internal/orm/operations/credentials_test.go:73`, `frontend/e2e/users.spec.ts:102` | CRUD, hashed/masked password and group m2m exist. Holes: group/active/superuser changes are not honoured by the running process (G2); no self-service change-password or token refresh (G10); boot-time default `test`/`test` and `admin`/`admin` accounts (G3). |
| Groups incl. implied groups | SCOPE §framework 2 | Partial | `backend/modules/base/models/security_models.go:7`, `backend/modules/base/data/security.xml:11` | `res.groups` has only id/name/comment/audit fields. There is no `implied_ids` and no `users` field, although the form view renders both (`backend/modules/base/data/views.xml:184`). Membership is matched on a non-unique group **name** (G7). |
| ACLs (`ir.model.access`) | SCOPE §framework 2 | Complete | `backend/internal/security/access_rights.go:50`, `backend/internal/security/service.go:436`, test `backend/internal/security/access_rights_groups_test.go:23` | Deny-by-default when a model has no rows (`access_rights.go:52`); union across groups. Caveat: group membership is read from a stale cache (G2). |
| Record rules: global vs group, multi-company | SCOPE §framework 2 | Partial | `backend/internal/security/record_rules.go:148`, `backend/internal/orm/operations/read_access.go:58`, test `backend/internal/security/record_rules_composition_test.go:155` | Global rules are ANDed and group rules are unioned, and the same rules gate read/write/unlink/create by id. Holes: an unparseable rule is skipped and fails open (G5); there are no per-operation `perm_*` flags (G8); company scoping is a separate env mechanism rather than ir.rule (by design). |
| Field-level access (`ir.model.fields.access`) | SCOPE §framework 2; CORE_IMPLEMENTATION_DECISIONS "DECIDE" | Partial | `backend/internal/security/field_access.go:123`, `backend/internal/orm/operations/read.go:148`, `backend/internal/orm/operations/write.go:186`, test `backend/internal/security/field_access_test.go:168` | Enforced on read/write/create. In non-development mode it denies every field without a row, and the documented `FIELD_ACCESS_DEFAULT_ALLOW` override is ignored (G6). The core-decisions doc still lists whether godo ships the feature as an open owner decision (`docs/architecture/CORE_IMPLEMENTATION_DECISIONS.md:360`). |
| Companies / Organisations, multi-company switching | SCOPE §framework 2 | Partial | `backend/internal/api/middleware/security.go:61`, `backend/internal/security/service.go:693`, test `backend/internal/orm/operations/company_isolation_test.go:143`, e2e `frontend/e2e/multi-company.spec.ts:173` | The switcher works through a `company_id` override that is checked against membership, and there are create/write guards and read scope. One active company at a time, with no multi-select `allowed_company_ids` set from the UI (P2). The membership/default change invalidates the cache (`service.go:775`), but other user edits do not (G2). |
| Languages (`res.lang`) | SCOPE §framework 2 | Partial | `backend/modules/base/models/res_lang_model.go:1`, `backend/migrations/000048_res_lang.up.sql:1`, user lang honoured at `backend/internal/api/middleware/security.go:85` | Model and 11 seeded rows exist. `res.lang.active` drives nothing: the available languages come from distinct `ir_translation.lang` (`backend/internal/i18n/translator.go:393`) and the locales from a hardcoded map (`backend/internal/i18n/locale.go:405`) (G9). |
| Translations | SCOPE §framework 2; roadmap run 4 | Partial | `backend/internal/i18n/translator.go:304`, `backend/internal/orm/operations/read.go:542`, `backend/internal/orm/translation/translation.go:14`, test `backend/internal/orm/translation/translation_test.go:16` | The row-based `ir_translation` design, which the reference deleted in v16. Errors are discarded, `en_US` is the absence of translation, there are 14 translatable fields across 9 files and 0 module translation files. The write API is unauthenticated (G1, G9). |
| External IDs (`ir.model.data`) | SCOPE §framework 2 | Complete | `backend/internal/modules/data_loader.go:185`, `backend/internal/modules/data_loader.go:624`, test `backend/internal/modules/data_loader_reload_test.go:26`, `backend/internal/modules/installer_test.go:146` | Registration on load and `noupdate` handling exist, plus lookup helpers used by mail (`backend/internal/models/mail_methods.go:1019`). Module-lifecycle depth is T3's area. |
| Configuration parameters (`ir.config_parameter`) | SCOPE §framework 2 | Partial | `backend/internal/config/parameters.go:38`, `backend/internal/api/rest/config_parameters.go:111`, test `backend/internal/config/parameters_test.go:85` | Store, ACL-guarded REST and admin page (`frontend/src/pages/SystemParameters.tsx`). No business code reads a parameter (the only `GetParam` caller is the REST handler), and `res.config.settings` is absent (G11). |
| Authentication: login, JWT/session, password handling | SCOPE §framework 2 (identity); brief | Partial | `backend/internal/auth/login.go:31`, `backend/internal/auth/password.go:60`, `backend/internal/auth/jwt.go:61`, test `backend/internal/auth/login_test.go:260` | argon2id with constant-time compare and an auth rate limit (`backend/cmd/server/main.go:369`). Holes: a fallback JWT secret (G4); a 24 h token with no revocation and a no-op logout (G2); `SessionManager` exists but is not used anywhere (`backend/internal/auth/session.go:33`); default credentials (G3). |
| ACL/record-rule/field access across users, groups and two companies | SCOPE scenario 2 | Partial | `backend/internal/compatdiff/security_acl_differential_test.go:1481`, `backend/internal/compatdiff/multicompany_differential_test.go:21` | Differentials exist but skip without the reference, which is absent on this host. Local unit/integration coverage exists per leg. Field access has no differential leg (the reference has no such table). |
| Model ACLs | MATRIX SEC-001 | Partial | `backend/internal/security/access_rights.go:50`, `backend/internal/compatdiff/security_acl_differential_test.go:63` | Ledger says "Differentially verified". The evaluation is sound, but membership is cached past revocation (G2), groups are name-keyed (G7) and implied groups are absent. |
| Record rules | MATRIX SEC-002 | Partial | `backend/internal/security/record_rules.go:148`, `backend/internal/security/service.go:343` | Composition is fixed and tested. Fail-open on a bad domain (G5), no `perm_*` modes (G8). |
| Field access | MATRIX SEC-003 | Partial | `backend/internal/orm/operations/credentials_test.go:73`, `backend/internal/security/service.go:592` | The credential leg is solid. The default policy is broken outside dev mode (G6). |
| Multi-company isolation | MATRIX SEC-004 | Partial | `backend/internal/api/middleware/security.go:66`, `backend/internal/orm/operations/company_read_scope_test.go:50` | Isolation guards are tested. The cached user info (default company, superuser) is not invalidated on a `res.users` write (G2). |
| Security-management UI flows | MATRIX SEC-005 | Partial | `frontend/e2e/groups.spec.ts:72`, `frontend/e2e/groups.spec.ts:173` | Pages exist (Groups, AccessRights, RecordRules, FieldAccessRights). Edit/delete/toggle specs pass vacuously when their control is absent, and the group form shows unregistered `users`/`implied_ids` (G7, G12). |
| Internal authentication/session | MATRIX AUTH-001 | Partial | `backend/internal/auth/login.go:41`, `backend/cmd/server/main.go:396` | NULL-email login is fixed. The row itself defers revocation and token policy, and the defaults are unsafe (G2–G4). |
| Languages/locales/translations | MATRIX I18N-001 | Missing | `backend/internal/api/rest/router_i18n.go:296`, `backend/internal/i18n/translator.go:398` | The translatable-field/extraction/RTL criterion is not met. Storage is the dead table, nothing is extracted, and the write API is open (G1, G9). |
| Implied-group expansion (sub-item of groups) | SCOPE §framework 2 | Missing | `backend/modules/base/data/security.xml:11`, `backend/modules/crm/migrations/000007_crm_lead_salesman_rules.up.sql:7` | Every group carries a hand-flattened copy of the reference's implied chain. Search: `grep -rn implied backend/internal --include='*.go'` → 0 non-test hits. |

## Gaps

### G1. Translation API is writable and readable without authentication — P0
- **What is missing:** `POST /api/v1/i18n/translation`, `DELETE /api/v1/i18n/translation/:id` and `GET /api/v1/i18n/translations` have no uid or permission check. The global `OptionalAuthMiddleware` lets anonymous requests through as uid 0.
- **Evidence:** `backend/internal/api/rest/router_i18n.go:85` (SetTranslation, no check), `backend/internal/api/rest/router_i18n.go:258` (raw `DELETE FROM ir_translation`), `backend/internal/api/rest/router_i18n.go:157` (List), `backend/internal/api/rest/router_i18n.go:296` (routes), `backend/cmd/server/main.go:352`. Contrast: config params check uid at `backend/internal/api/rest/config_parameters.go:30`.
- **Exploit path (one line):** an anonymous client upserts an `ir_translation` row for any `model,field`/res_id. `TranslateFields` (`backend/internal/orm/operations/read.go:542`) then serves that value as the record's field to every non-en_US user, and the list endpoint returns translated record values while bypassing ACLs, rules and company scope.
- **Why it matters:** this is a correctness and security defect in shipped behaviour, and it lets anyone tamper with stored content.
- **Size:** S. Add the same uid/`checkPermission` guard the config-parameter routes use.

### G2. Revoked privileges stay in force: group, user-info and token caches are never invalidated — P0
- **What is missing:** `GetUserGroups` and `GetUserInfo` cache per user for the process lifetime. Nothing invalidates them on a `res.users` write or a group-membership change. Only `ir.rule`/`ir.model.access`/`ir.model.fields.access` writes clear the groups cache, and only `SetUserOrganisations` clears user info. JWTs live 24 h, carry no revocation, and logout is a no-op.
- **Evidence:** `backend/internal/security/service.go:376` (groups cache), `backend/internal/security/service.go:632` (user-info cache incl. `IsSuperuser`), `backend/internal/api/rest/router.go:533` and `backend/internal/api/rest/router.go:1337` (group rewrite, no invalidation), `backend/internal/orm/operations/security_cache.go:13` (only three models trigger reload), `backend/internal/api/middleware/security.go:55` (cached superuser becomes `ctx` superuser, short-circuiting `backend/internal/security/service.go:438`), `backend/internal/auth/jwt.go:22`, `backend/cmd/server/main.go:404`. `grep -rn 'InvalidateUserInfoCache\|InvalidateUserGroupsCache'` outside `service.go` → 0 hits.
- **Exploit path (one line):** a user who is removed from a group, archived or stripped of `is_superuser` keeps the old rights until the server restarts (groups: until someone edits an ACL/rule), using any token issued within the last 24 h.
- **Why it matters:** offboarding and demotion do not work, which defeats SCOPE scenario 2 in a running system.
- **Size:** M. Invalidate on `res.users`/`res_groups_users_rel` writes, add a token revocation epoch (e.g. a per-user `token_valid_after`), and cover multiple processes (the caches are per process).

### G3. Every boot re-enables a `test`/`test` account and ensures `admin`/`admin` — P0
- **What is missing:** `SetupTestSecurity` runs unconditionally at startup (it is not gated on development mode). It resets user `test`'s password to `test`, reactivates it, and grants it read on partners and write on `res.company`. `BootstrapDefaultUser` creates superuser `admin` with password `admin` when absent.
- **Evidence:** `backend/cmd/server/main.go:235`, `backend/internal/models/test_security.go:12`, `backend/internal/models/test_security.go:115`, `backend/internal/models/bootstrap.go:30`.
- **Exploit path (one line):** anyone who can reach `/auth/login` signs in as `test`/`test` on any deployment after its next restart, even if an admin changed or archived that account.
- **Why it matters:** this is a known-credential account on every install, and it cannot be durably disabled.
- **Size:** S. Gate test-user setup behind development/test mode. Require an admin password from configuration or force a change on first login.

### G4. JWT signing key falls back to a constant in the source tree — P0
- **What is missing:** when neither `JWT_SECRET` nor a non-default `SECRET_KEY` is set, tokens are signed with a hardcoded string. Startup only prints a warning.
- **Evidence:** `backend/internal/auth/jwt.go:42`, `backend/internal/config/config.go:85`, `backend/internal/config/config.go:219`; `grep -n SECRET_KEY docker-compose*.yml` → 0 hits.
- **Exploit path (one line):** on a deployment without the env var, anyone who has read the repository can mint a token for any uid, including the superuser.
- **Why it matters:** it bypasses authentication completely.
- **Size:** S. Refuse to start outside development mode when the secret is unset or default.

### G5. A record rule whose domain does not parse is silently dropped — fails open — P0
- **What is missing:** `LoadRecordRules` logs and `continue`s on a parse or validation error, so the rule is never enforced. Nothing validates `domain_force` when a rule is created or written.
- **Evidence:** `backend/internal/security/service.go:343`, `backend/internal/security/service.go:349`; `backend/modules/base/models/security_models.go:74` (plain text field); `grep -rn domain_force backend/internal --include='*.go'` → no write-time validator.
- **Exploit path (one line):** a restriction an admin authors in Odoo syntax that godo cannot parse (or a typo) leaves the restricted group seeing every row of the model, with only a server log line.
- **Why it matters:** record rules are the row-level control for SCOPE scenario 2.
- **Size:** S. Validate on write, and on a load failure deny the model for the rule's groups instead of skipping the rule.

### G6. Outside development mode, non-superusers can read or write no fields; the documented override is dead — P0
- **What is missing:** `NewService` and `Reload` set `fieldAccessChecker.DefaultAllow = cfg.Security.Development`, overwriting the constructor's `FieldAccessDefaultAllow || Development`. With 0 `ir.model.fields.access` rows (per the core-decisions audit), every non-superuser read returns only `id` and every write is refused. Development mode, the only working configuration, also accepts plaintext passwords (`backend/internal/auth/login.go:94`).
- **Evidence:** `backend/internal/security/service.go:42`, `backend/internal/security/service.go:592`, `backend/internal/security/field_access.go:36`, `backend/internal/security/field_access.go:219`, `docs/SECURITY.md:124` (documents the override as the fix).
- **Why it matters:** no production-mode deployment is usable by ordinary users, so field access as shipped makes every included app unusable for non-admins.
- **Size:** S. Honour the config flag in both places. The owner still has to decide the default (core-decisions "DECIDE").

### G7. No implied groups; groups are matched by non-unique name; group form shows unregistered fields — P1
- **What is missing:** there is no `implied_ids`, so each module hand-flattens the reference's chains. ACLs, field access and rules key on `res_groups.name`, which has a non-unique index only. The group form view renders `users` and `implied_ids`, which are not registered on `res.groups`.
- **Evidence:** `backend/internal/security/service.go:61` (`rg.name` as the key), `backend/internal/security/access_rights.go:73`, `backend/migrations/000001_initial_schema.up.sql:96`, `backend/migrations/000001_initial_schema.up.sql:105`, `backend/modules/base/models/security_models.go:7`, `backend/modules/base/data/views.xml:187`, `backend/modules/sales/migrations/000011_sale_order_salesman_rules.up.sql:14`.
- **Why it matters:** an admin cannot model "Manager implies User". Two groups sharing a name (base already ships a group named plain "Administrator") share each other's rights. The Users and Implied Groups panes of the group form cannot work.
- **Size:** M. Add the implied relation with transitive expansion in `GetUserGroups`, and key rights on group id.

### G8. Record rules have no per-operation modes — P1
- **What is missing:** `ir_rule` has no `perm_read/perm_write/perm_create/perm_unlink` columns, so every rule applies to every operation. The reference has rules that are read-only, e.g. the project follower rule noted in `backend/modules/project/migrations/000009_project_followers_only_rules.up.sql:29`.
- **Evidence:** `backend/migrations/000001_initial_schema.up.sql:136`, `backend/internal/security/record_rules.go:10` (struct has no mode).
- **Why it matters:** a rule meant to narrow writes also hides rows from reads, or the reverse, so reference rule sets cannot be expressed faithfully.
- **Size:** M. Needs a migration, the loader, and threading the operation through `ApplyRecordRules`/`RequireRecordRules`.

### G9. Translations: dead storage, English is not a language, `res.lang` is disconnected — P1
- **What is missing:** this is roadmap run 4, still open. Storage is `ir_translation`, which the reference deleted. The read error is discarded, `en_US` short-circuits translation, the language list comes from translation rows rather than `res.lang.active`, and no module ships a translation file.
- **Evidence:** `backend/internal/orm/operations/read.go:542`, `backend/internal/orm/translation/translation.go:14`, `backend/internal/orm/operations/write.go:263`, `backend/internal/i18n/translator.go:398`, `backend/migrations/000008_add_translations.up.sql:1`; `find backend/modules -path '*i18n*' -type f` → 0 files; `grep -rn '"en_US"' backend/internal backend/modules --include='*.go' | grep -v _test | wc -l` → 43.
- **Why it matters:** a non-English deployment cannot translate record data or source strings, and activating a language in `res.lang` has no effect.
- **Size:** L. Needs a jsonb migration per translatable column plus the read/write path, as planned in run 4.

### G10. No self-service password change, token refresh or session model — P1
- **What is missing:** there is no endpoint or UI to change one's own password, no refresh or sliding expiry, and the `SessionManager`/`SessionStore` code is never constructed.
- **Evidence:** `grep -rli 'change.\?password' frontend/src backend/internal` → 0 hits; `backend/internal/auth/session.go:33` (no callers: `grep -rn NewSessionManager backend --include='*.go'` → definition only); `backend/internal/auth/jwt.go:22`.
- **Why it matters:** users are logged out every 24 h, and only an admin with `res.users` write can reset a credential.
- **Size:** M.

### G11. Configuration parameters are stored but nothing consumes them; no settings model — P2
- **What is missing:** the only `ParameterService.GetParam` caller is the REST handler, and `res.config.settings` does not exist.
- **Evidence:** `backend/internal/api/rest/config_parameters.go:87`; `grep -rn 'res.config.settings\|res_config_settings' backend/internal backend/modules --include='*.go'` → 0 non-test hits; `backend/internal/bus/bus.go:52`.
- **Why it matters:** "configuration" works as a key/value table only. App settings cannot be toggled the way the reference toggles them.
- **Size:** M.

### G12. Security-management e2e specs pass vacuously — P2
- **What is missing:** the group edit, group delete, permission-toggle and user edit/delete specs `console.log` and return when their control is absent. The edit assertion `success || redirected || noError` is true whenever no error text is visible.
- **Evidence:** `frontend/e2e/groups.spec.ts:72`, `frontend/e2e/groups.spec.ts:117`, `frontend/e2e/groups.spec.ts:173`, `frontend/e2e/users.spec.ts:102`, `frontend/e2e/users.spec.ts:157`.
- **Why it matters:** SEC-005's "15/15 passed" includes tests that cannot fail, which is the hard-gate defect class.
- **Size:** S.

### G13. `user.partner_id` in a rule domain resolves to the user id — P2
- **What is missing:** the domain function context returns `fc.UserID` for `user.partner_id` ("Simplified").
- **Evidence:** `backend/internal/orm/domain/functions.go:248`. The project follower rules use `"user.partner_id"` (`backend/modules/project/migrations/000009_project_followers_only_rules.up.sql:81`) and rely on the `message_partner_ids` function-search to resolve it instead.
- **Why it matters:** this is latent. Any rule using `user.partner_id` on an ordinary many2one would compare against the wrong id. Whether today's rules ever reach this branch is unverified.
- **Size:** S.

### G14. Unauthenticated asset-cache clear — P2
- **What is missing:** `POST /api/v1/assets/clear-cache` has no auth or permission check.
- **Evidence:** `backend/cmd/server/main.go:463`.
- **Exploit path (one line):** an anonymous client can repeatedly flush the static asset cache, a cheap load amplifier.
- **Size:** S.

## Strengths worth keeping
- Record-rule composition is correct and tested on generated SQL. Global rules are ANDed and group rules are unioned as a pairwise prefix OR (`backend/internal/security/record_rules.go:186`; tests `backend/internal/security/record_rules_composition_test.go:51`–`:207`).
- By-id rule enforcement covers read, write, unlink and create (`backend/internal/orm/operations/read_access.go:58`; callers `backend/internal/orm/operations/write.go:97`, `backend/internal/orm/operations/unlink.go:39`, `backend/internal/orm/operations/create.go:281`).
- Credential handling: argon2id with constant-time compare (`backend/internal/auth/password.go:107`); the password is hashed on every create/write path, blanked on read, and neutralised as a search leaf (`backend/internal/orm/operations/credentials_test.go:73`).
- Security middleware fails closed when user context cannot be resolved, and refuses a company override outside membership (`backend/internal/api/middleware/security.go:48`, `backend/internal/api/middleware/security.go:66`).
- ACLs are deny-by-default (`backend/internal/security/access_rights.go:52`). Rule/ACL edits through the ORM reload the cache (`backend/internal/orm/operations/security_cache.go:37`).
- Company isolation on create/write has DB-backed tests (`backend/internal/orm/operations/company_isolation_test.go:143`) and a five-case browser spec (`frontend/e2e/multi-company.spec.ts:158`).

## Ledger contradictions
- **SEC-001 (Differentially verified):** the code does not enforce group revocation in a running process (G2), and the differential that backs the status skips on this host. The status overstates current state.
- **SEC-003 (Locally verified, "every read/write/export/report path"):** this holds only in development mode. In production mode the default policy denies all fields and the documented override is ignored (G6, `backend/internal/security/service.go:42`).
- **SEC-005 (Locally verified, "15/15 passed"):** several of the 15 pass vacuously (G12), and the group form renders unregistered fields (G7).
- **I18N-001 (Locally verified; criterion "translatable fields/extraction/RTL"):** there is no extraction (0 module translation files), and storage is the design the reference removed (G9). The ledger's res.lang work is real, but it is disconnected from behaviour (`backend/internal/i18n/translator.go:398`).
- **AUTH-001:** the row lists revocation and token policy as "not claimed", which is consistent with the code. It does not record the default `test`/`test` reset or the JWT secret fallback (G3, G4).
- **Code comment contradiction (not ledger):** `backend/modules/base/models/res_users_model.go:36` says the user's `lang` preference "does not yet change behaviour". The middleware does use it (`backend/internal/api/middleware/security.go:87`), so the comment is stale.

## Unverified
- Whether the dev stack's `.env` sets `SECRET_KEY`/`JWT_SECRET`. I did not read it, per the safety rules. G4 stands for any deployment without it.
- Whether a deactivated user who has not been cached hits a 503 rather than a clean 401. `GetUserInfo` compares against `sql.ErrNoRows` (`backend/internal/security/service.go:659`) on a pgx pool, which returns `pgx.ErrNoRows`. Running the middleware against an inactive user would settle it.
- Whether any current rule reaches the `user.partner_id` → user-id branch (G13). Needs a targeted test of the project follower rule with a user whose partner id ≠ user id.
- All differential claims (SEC-001, SEC-002, SEC-004, I18N-001 res.lang) are `[UNVERIFIED — needs reference]`. The pinned Odoo reference is absent on this host and those tests skip.
- I did not audit every REST route for missing auth. G1 and G14 come from reading the i18n routes and `main.go`. A route-by-route sweep of `backend/internal/api/rest/*.go` for handlers without `checkPermission` would close this.
- Multi-process behaviour of the in-memory caches (G2) is inferred from the code. I did not run more than one server.
