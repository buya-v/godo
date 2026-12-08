# godo — completeness review

Run `2026-12-08-completeness-review` (Softhouse 3.1.6), fork base `baa50a2`.
Six read-only audits measured the code against the project's goal; this is the synthesis.
Every P0 below was re-verified from the tree by the orchestrator. The evidence is in
`.softhouse/uat-evidence/2026-12-08-completeness-review/`.

## Verdict

godo is a substantial, working **framework**, not yet a usable **product**.

- **The framework layer works.** It has an ORM with domains, computes, constraints and savepoints, deny-by-default ACLs with record-rule composition, and an atomic module install/upgrade/rollback. It also has mail, activities, templates and a realtime bus, plus a generic React client for list, form, kanban, calendar, graph and pivot views. It builds, and 42 backend packages pass in CI on a fresh database.
- **Three things stand between it and the goal:**
  1. **It is not safe to deploy.** There are 11 distinct P0 defects, 8 of them in security: an unauthenticated translation API, revoked rights that stay active until restart, default logins re-enabled on every boot, a constant JWT fallback key, record rules and file/message access that fail open, and a default compose stack running in dev mode.
  2. **The business apps can't be driven from the UI.** The backend can confirm, validate, post and pay, but no module view has a button, the client's `callMethod` is a stub, and no business workflow is seeded. No user can complete scenarios 6–9 in the web client.
  3. **The goal's own yardstick is broken.** `SCOPE.md` still defines the goal as Odoo compatibility, certified against a pinned Odoo 18 reference. The owner dropped that requirement on 2026-09-30, and the reference environment no longer exists on this host. 62 ledger rows read "verified", and the audits found 19 of them that the code contradicts.

**Coverage across all areas:** 39 rows Complete, 93 Partial, 6 Missing, 3 Excluded, out of 141 scored rows. Some areas also score their MATRIX rows, so related items count twice. Read this as "about a quarter fully done, two thirds partly done, little absent", not as a precise percentage.

## Scorecard

| Area | Report | Complete | Partial | Missing | Excluded | P0 | P1 | P2 |
|---|---|---|---|---|---|---|---|---|
| T1 ORM, fields, model API | [orm-and-api.md](orm-and-api.md) | 11 | 13 | 1 | 0 | 0 | 3 | 7 |
| T2 Security, identity, base config | [security-and-base.md](security-and-base.md) | 2 | 16 | 2 | 0 | 6 | 4 | 4 |
| T3 Modules, actions, services, mail, bus | [modules-actions-services.md](modules-actions-services.md) | 10 | 28 | 1 | 1 | 2 | 8 | 2 |
| T4 Views, menus, web client | [views-and-web-client.md](views-and-web-client.md) | 12 | 13 | 0 | 1 | 0 | 3 | 4 |
| T5 Included applications and flows | [applications.md](applications.md) | 2 | 13 | 0 | 1 | 2 | 6 | 4 |
| T6 Open-source release readiness | [release-readiness.md](release-readiness.md) | 2 | 10 | 2 | 0 | 2 | 5 | 3 |

T6's P0 G2 and T2's P0 G3+G4 are one root cause (default credentials and secret in the shipped stack), so there are 11 distinct P0s, not 12.

## The goal statement needs restating

These findings are about the yardstick, not the code. They decide what "complete" means, so they come first.

1. **`SCOPE.md` contradicts a recorded owner decision.** It requires all four compatibility levels (behavioral, API, data, UI flow) against Odoo 18 (`docs/compatibility/SCOPE.md:25`). It includes "JSON-RPC model operations" (`SCOPE.md:35`). Its certification rule needs every capability "Verified" against the pinned reference (`SCOPE.md:87`). On 2026-09-30 the owner decided Odoo RPC compatibility is not a requirement and godo is its own system. The scope document was never updated, so the goal on paper is one the owner has abandoned.
2. **The quality baseline is gone.** The pinned reference (`godo-odoo-ref`) and the godo dev and test databases have no containers, volumes or images on this host. About 123 differential tests skip in CI. Every "Differentially verified" row (8) and every differential claim in the ledger can't be re-checked. The 2026-09-30 decision kept the differential suite as the main quality baseline, so it needs either restoring or deliberately retiring. That is an owner decision.
3. **The ledger overstates the code.** These 19 rows are contradicted by the tree:
   - ORM-003, ORM-004, ORM-010, RPC-001 (T1);
   - SEC-001, SEC-003, SEC-005, I18N-001, AUTH-001 (T2);
   - MOD-003, TECH-001, TECH-003, TECH-004, MAIL-001, BUS-001 (T3);
   - VIEW-001, VIEW-003, WEB-001 (T4);
   - APP-PROJ-001's evidence (T5).

   Evidence cells are append-only by rule, so the fix is an appended re-measurement, never an edit.

## Prioritized gaps

Deduplicated across areas, most severe first. Each links to the area report that holds its evidence.

### P0 — blocks deployment or an included flow

| # | Gap | Area |
|---|---|---|
| 1 | Translation API (`/api/v1/i18n/translation(s)`): writable, deletable and listable without login | [T2 G1](security-and-base.md) |
| 2 | Revoked privileges stay in force: group and user-info caches are never invalidated, tokens can't be revoked | [T2 G2](security-and-base.md) |
| 3 | Default logins (`test`/`test` re-enabled every boot, `admin`/`admin` created) and the compose stack runs with `GODO_DEV=1` | [T2 G3](security-and-base.md), [T6 G2](release-readiness.md) |
| 4 | JWT signing key falls back to a constant in the public source | [T2 G4](security-and-base.md) |
| 5 | A record rule whose domain doesn't parse is dropped, so the restriction fails open | [T2 G5](security-and-base.md) |
| 6 | Outside dev mode, non-superusers can read and write no fields; the documented override is dead code | [T2 G6](security-and-base.md) |
| 7 | Attachment read, download and delete ignore record rules and organisation scope | [T3 G1](modules-actions-services.md) |
| 8 | `mail.message` is fully readable and writable by internal users, regardless of the parent document | [T3 G2](modules-actions-services.md) |
| 9 | No UI path to any business transition: no view buttons, `callMethod` stub, no seeded workflows (blocks scenarios 6–9) | [T5 G1](applications.md), [T4 G3/G6](views-and-web-client.md) |
| 10 | Taxed sale invoices book the receivable ex-tax: amount due ≠ invoice total | [T5 G2](applications.md) |
| 11 | No security-reporting channel: `SECURITY.md` and the issue templates are Odoo's and route to odoo.com | [T6 G1](release-readiness.md) |

### P1 — a scope item is partial in a way users will hit

- **Security and identity:** no implied groups, and groups are matched by non-unique name (T2 G7). Record rules have no per-operation modes (T2 G8). No password change or token refresh (T2 G10). A non-dev first run leaves no usable admin (T6 G3).
- **Business flows:** fixed taxes ignored on the sale side (T5 G3). Taxes can't be created or applied from the UI (T5 G4). `stock.picking` has no list or form view (T5 G6). Invoicing ignores line discounts (T5 G7). No always-run test covers a full stateful flow, so the only end-to-end proof is the skipped differentials (T5 G5).
- **Client:** conditional `readonly`/`required` are ignored, so confirmed orders and posted invoices stay editable (T4 G1). Search-view arches are never loaded (T4 G2). Menu-bound server, client and report actions don't execute (T4 G3, T3 G6–G7).
- **Services:** uninstall cleanup is wrong for accounting, sales, inventory and coop (T3 G3). Crons linked to server actions never run, and the seeded cleanup cron fails hourly (T3 G4). No outgoing email (T3 G5). The bus has no record invalidation (T3 G9). Server-action `code` and `email` states are unusable (T3 G8). Mail threads cover 5 models (T3 G10, T5 G11).
- **Framework:** related fields don't exist (roadmap run 3, T1 G1). Stored-compute recomputation is brute force and swallows failures (T1 G2). `_inherits` delegation is used by no production model (T1 G3). Translations use the storage Odoo removed (roadmap run 4, T2 G9). `project.task` `state`/`priority` declare no options (T5 G8).
- **Release:** the quick starts don't work and disagree with each other and the compose file (T6 G4). Licensing is undocumented: root MIT, two LGPL-3 manifests, Odoo-derived templates (T6 G5). No versioning or changelog (T6 G6). Internal pipeline tooling, home paths and author metadata are public (T6 G7).

### P2 — depth and polish

These are listed in each area report: T1 G4–G10, T2 G11–G14, T3 G11–G12, T4 G4–G7, T5 G9–G12, T6 G8–G10.

## Strengths to protect

- **Atomic module lifecycle:** install, upgrade and failure rollback work, tested against real modules (T3).
- **Deny-by-default ACLs and record-rule composition** are applied on read, write, unlink and create-by-id; passwords are hashed and masked; company-membership isolation is tested (T2).
- **The ORM core is real:** domains, computes, constraints, savepoints and transactions. The JSON-RPC calls the client actually uses work (T1).
- **Mail, activities, templates and the realtime bus** go well beyond what the ledger records (T3).
- **A generic, arch-driven client** with reachable list, kanban, calendar, graph and pivot views, and forms built from arch groups (T4).
- **Every included application family** has models, views, actions, menus and real backend business methods. The gap is the last mile, not the engine (T5).

## Recommended next three runs

1. **Security hardening (protected; opus with independent review).** P0s 1–8, plus T6 G3 (a usable first-run admin, hashed). Remove the default logins from non-dev boots. Refuse to start without a configured secret outside dev. Fail closed on unparseable rules and invalidate caches on group or user change. Scope attachments and messages to their parent record. Fix the field-access default. Each fix gets an attacking test.
2. **Business-flow last mile.** P0s 9 and 10, plus T5 G3, G4, G6 and G7 and T4 G1. Add form-arch header buttons and a working method call from the client. Add the sale, picking, invoice, payment and lead transitions, with conditional readonly. Book the receivable at the taxed total and expose taxes in the UI. Add `stock.picking` list and form views. Add always-run tests for scenarios 6–8 against a local database, so the flows have proof that doesn't depend on the missing reference.
3. **Goal, ledger and release hygiene.** Restate `SCOPE.md` around the 2026-09-30 decision, append re-measurements to the 19 contradicted ledger rows, fix the quick starts and the compose defaults, consolidate CI, and replace `SECURITY.md` and the issue templates with godo's own.

## Owner decisions the next runs need

- **Security contact:** the address or GitHub private vulnerability reporting that `SECURITY.md` should name (P0 11).
- **The reference baseline:** rebuild the pinned Odoo 18 environment, or retire the differential suite as the quality baseline. Until decided, 8 "Differentially verified" rows can't be re-checked.
- **Licensing:** whether the MIT root licence stands alongside the LGPL-3 manifests and Odoo-derived templates (flagged, not adjudicated).
- **Public internal tooling:** whether `.softhouse/`, `tasks/`, `.claude/` and the OpenHands scripts stay in the public repo.
- **The restated goal:** what "complete" means now that Odoo compatibility is no longer required. This replaces `SCOPE.md`'s certification rule.

## How this was measured

- Six read-only audits each scored their area's line items from `SCOPE.md`, as amended by recorded owner decisions, plus the related MATRIX rows.
- Every status cites `path:line` or a command. A shared checker confirmed each cited location exists (476 citations across the six reports).
- The orchestrator re-verified every P0 against the code and spot-checked other claims. One citation was off by 14 lines and was corrected.
- No test suite, server or reference ran during the audit. Anything that needs the absent reference is marked unverified in the area reports.
- This is a code-grounded audit, not a live verification.
