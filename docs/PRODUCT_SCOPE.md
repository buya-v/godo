# godo Product Scope

**Status:** Active. Adopted 2026-12-08. Replaces the retired compatibility scope document as the definition of what godo is and when it is complete.

## Vision

godo is a **fully open, single-binary business suite for public bodies, NGOs and cooperatives**. Cooperative and membership management is the flagship. The other application families exist to serve those organisations well, not to win a feature race with specialist tools.

**Who it is for.**

- **Cooperatives and federations** that need a member register, share capital, general-assembly governance and member refunds in the same system as their sales, stock and invoices.
- **NGOs and associations** that need contacts, members, projects and simple invoicing on a stack they can run and audit themselves.
- **Public bodies** that need a self-hosted, sovereign system with a licence that will not change under them.

**Why godo.** Four differentiators, in this order:

1. **One binary to self-host (target).** godo is built to ship as a single Go executable plus PostgreSQL: no interpreter, no Node runtime, no separate PDF tool, no package manager on the server. It does not yet (see Current gaps).
2. **A fully open licence with no enterprise tier (target).** The intent is that every feature in this document ships in the open edition, with no paid tier. Which open licence applies is not yet decided (release-readiness G5).
3. **Typed Go modules with safe, bundled upgrades.** Modules are compiled Go with a typed model registry, not runtime monkey-patching. The target is that each release carries its own migrations and an upgrade either applies completely or rolls back; versioned releases do not exist yet (see Current gaps).
4. **Cooperatives as a first-class domain.** Member equity, assembly votes and patronage refunds are built in, not bolted on through a third-party addon.

Performance is a supporting point: a compiled server with a small footprint is cheaper to run. It is never the headline.

**What these users would otherwise pick, and why godo.**

| Alternative | Why users pick it | Where godo is the better fit |
|---|---|---|
| ERPNext / Frappe | Fully open, very broad | Heavy operations stack (Python, Node, MariaDB, Redis, bench) and frequent breaking upgrades |
| Open-core suites (the market leader and newer TypeScript tools) | Polish, ecosystem | Features drift into paid tiers; upgrades between major versions are fragile |
| Dolibarr | Easy PHP hosting, Members module | Dated UI; its own wiki says Members suits only small foundations |
| CiviCRM | Owns NGO CRM | Lives inside a PHP CMS; no sales, stock or invoicing |
| Twenty, Huly | Best-in-class CRM and project UX | Stand-alone; no shared contact, product and organisation model across families |
| Corteza, IOTA SDK (Go) | Go stack | Low-code without accounting/stock, or a single-maintainer project without releases |
| Zoho One, Business Central, SAP B1 | Breadth, localisation | Proprietary, per-user pricing (roughly USD 30 to 110 per user per month), not self-hostable |

The evidence and sources are in [docs/research/MARKET_ALTERNATIVES.md](research/MARKET_ALTERNATIVES.md).

**Terminology.** The scoping entity is an **Organisation** in every user-facing text. The data model's heritage comes from Odoo, so some wire identifiers (`res.company`, `company_id`, `allowed_company_ids`) keep their historical names; renaming them is a separate decision (see Out of scope).

## Included applications

Each row says what a user can do, entirely from the web client, when the family is complete.

| Family | Modules | What a user can do when it is complete |
|---|---|---|
| **Contacts / Product** | `base`, `product` | Create people and organisations with addresses and tags; link people to their organisation; maintain products and services with categories, units of measure, prices and taxes; share one contact and product list across every other family. |
| **CRM** | `crm` | Capture a lead → qualify it into an opportunity → move it through pipeline stages → mark it won or lost with a reason → open a quotation pre-filled from the opportunity. "Integrated, good enough": a shared pipeline, not a stand-alone CRM. |
| **Sales** | `sales` | Draft a quotation with lines, discounts and taxes → send it → confirm it into an order → see the delivery it creates → invoice it → see the invoice paid. The order shows its delivery and invoice status at every step. |
| **Inventory** | `inventory` | See stock per location; receive goods (receipt → validate → stock increases); deliver goods for a confirmed order (picking → validate → stock decreases); return a delivery; adjust stock by inventory count; browse pickings in list, form and kanban. |
| **Accounting / Invoicing** | `accounting` | Deliberately narrow. Create a customer invoice from an order or by hand → post it → register a full or partial payment → see it reconciled and marked paid; issue a credit note; define percent and fixed taxes and apply them on lines; keep a basic chart of accounts and journals with a general ledger; export invoices, payments and ledger lines (CSV) to a dedicated accounting or e-invoicing system. |
| **Project** | `project` | Create a project → add tasks with stages, priority, deadline and several assignees → move tasks on a kanban board → discuss them in the task's chatter; restrict a project to its followers. "Integrated, good enough", no feature race with dedicated PM tools. Timesheets are out of scope. |
| **Mail / Discuss** | `mail` | Post messages and log notes on any business record; follow records and receive notifications; schedule and complete activities; render templates; send real email to external recipients; chat in channels with presence; see other users' changes appear live through the realtime bus. |
| **Cooperative** (FLAGSHIP) | `cooperative` (`coop.*`) | See "Cooperative: target and current state" below. |
| **Workflow engine** | `base` (`ir.workflow.*`), `internal/workflow` | Define states and transitions for any model from data, with domain conditions and group restrictions; trigger a transition from a button on the record's form; let a transition update fields, call a model method or notify by email; see each record's transition history. |

### Cooperative: target and current state

**Target flows when complete:**

1. **Member register.** Apply → review → approve → active member with a membership number; suspend, terminate with an exit reason; individual and organisation members; a register printable for the regulator.
2. **Share capital.** Subscribe to shares (share types, nominal value, minimum holding) → invoice and pay the subscription through Accounting → issue a share certificate; transfer and redeem shares on exit, with the capital movement booked in the ledger; a share register with each member's balance.
3. **General assembly.** Convene an assembly with an agenda → record attendance and proxies against quorum rules → vote each resolution one member one vote (or by share where the statutes say so) → close the vote with the result computed, not typed → publish minutes.
4. **Elections and positions.** Define board positions with term limits → nominate candidates → elect, with the winner recorded and the term tracked.
5. **Dividends and patronage refunds.** Declare a distribution for a period → compute each member's amount from shares held or from their purchases through Sales → book and pay it through Accounting.
6. **Federation / multi-organisation.** A joint (second-tier) cooperative sees its member cooperatives, each running as its own Organisation; consolidated member and capital figures across the federation.

**Current state (verified in code 2026-12-08):** the module registers seven models, `coop.cooperative`, `coop.member`, `coop.meeting`, `coop.resolution`, `coop.position`, `coop.election` and `coop.document` (`backend/modules/cooperative/models/cooperative_models.go:30`–`:129`), with views, actions, menus and access rights in `backend/modules/cooperative/data/`. What exists:

- a member lifecycle as a state field (draft, pending, approved, active, suspended, rejected, terminated; `backend/modules/cooperative/migrations/000001_create_cooperative_tables.up.sql:51`), but no transition methods or seeded workflow;
- meetings with attendees and resolutions, but votes are three typed integer counters (`cooperative_models.go:79`–`:81`), not ballots by members;
- positions and elections with candidates and a winner;
- a parent/child link between primary and joint cooperatives (`cooperative_models.go:24`–`:25`), but no link to an Organisation (`res.company`), so cooperatives are not Organisation-scoped;
- a `total_members` compute declared as `_compute_total_members` (`cooperative_models.go:27`) with no implementation anywhere in `backend/`.

What does not exist: any share, share type, subscription, redemption or certificate model; any dividend or patronage-refund model; any link to Accounting or Sales; any test (`find backend/modules/cooperative -name "*_test.go"` → 0 files). The flagship is today a data-entry register, roughly flows 1 and 4 without their transitions.

## Platform capabilities

What "complete" means for each part of the platform.

| Capability | Complete means |
|---|---|
| **ORM** | Typed models with stored, computed and related fields, constraints, defaults and onchange; domains; transactions and savepoints; incremental recomputation that reports failures instead of swallowing them. |
| **Security** | Deny-by-default access rights per group, row-level record rules that fail closed and apply per operation, field-level access with a working default, Organisation isolation, revocation that takes effect immediately, no default credentials and no built-in secrets. |
| **Modules** | Discover, install, upgrade and uninstall modules atomically, with dependency resolution, data loading and correct cleanup of every model a module owns. |
| **Views / web client** | List, form, kanban, calendar, graph, pivot and search views driven by their definitions; form buttons that call model methods; conditional readonly/required/invisible honoured; relational widgets; import and export. |
| **Mail and bus** | Threads, followers, activities and templates on every business model that needs them; outgoing email through SMTP; a realtime bus carrying messages, presence and record invalidation. |
| **Actions** | Window, URL, server and report actions all execute from a menu or a button; scheduled actions run on time and report failures. |
| **Reports** | PDF and on-screen reports for invoices, orders, deliveries and the cooperative registers, in godo's own layout, generated from the web client. |
| **i18n** | User-facing strings translatable per language; English is a real language; record translations stored in one place; locale-aware formats and right-to-left support. |
| **API** | A documented, versioned HTTP API for model operations and business methods, authenticated, with stable error shapes. |
| **Upgrades / migrations** | Every schema change ships as a migration inside the release; an upgrade from the previous release runs unattended, is atomic, and has a published compatibility window and deprecation policy. |
| **Deployment** | One executable that carries its migrations, module data and web client, starts against an empty PostgreSQL database, and refuses to start insecurely outside development mode. |

## Out of scope

Not built in godo. Where users need these, godo integrates or exports instead.

- **Manufacturing / MRP.**
- **Point of sale.**
- **E-commerce and website builder.**
- **HR and payroll.**
- **Deep localisation, bank feeds and e-invoicing networks.** godo exports clean data; country packs, bank synchronisation and network submission belong to specialist systems.
- **Timesheets.**
- **QWeb templating and CJK report fonts.** Reports keep godo's own layout.
- **Odoo compatibility** at any level: behavioural, API, data or UI flow. The data model's heritage is not a target.
- **Renaming wire identifiers** (`res.company`, `res_company`, `company_id`, `company_ids`, `allowed_company_ids`, any table, column or model name). That is a separate owner decision; until it is made, only user-facing text says Organisation.

## Definition of done

A capability or flow in this document is done only when all four hold:

1. **Secure by default.** It works with a production configuration (no dev mode, no default logins, a configured secret), enforces access rights, record rules and Organisation scope, and fails closed.
2. **Drivable from the web client.** A user with the right group completes it end to end in the browser, without the API or the database.
3. **Covered by always-run tests in CI on a fresh database.** At least one scenario test exercises the whole flow against a newly migrated database, in CI on every push, and cannot skip.
4. **Documented.** The user guide describes the flow, and any API it exposes is documented.

## How completeness is measured

Completeness is measured by **always-run scenario tests in CI**, one per flow in "Included applications" (for example: lead → quotation → order → delivery → invoice → payment; member application → approval → share subscription → payment → certificate). Each runs against a freshly migrated database, through the same business methods the web client calls, and asserts the end state of every record it touches. A flow counts as complete when its scenario test passes and the other three Definition-of-done conditions hold.

These scenario tests replace the retired Odoo differentials, which compared godo against an external reference that no longer exists on this host and skipped in CI.

**Until the scenario tests exist, no end-to-end flow has automated proof.** Unit and integration tests cover the framework and individual business methods, but no always-run test today carries a sale, delivery, invoice or payment through its full life ([applications.md G5](completeness/applications.md)).

## Current gaps

The 2026-12-08 completeness review ([docs/completeness/REPORT.md](completeness/REPORT.md)) re-read under this scope. Pointers are taken from the area reports, not re-derived.

### P0 — 9 of 11 closed

The 2026-12-08 security hardening run closed P0s 1–8; run 1 closed P0 11. P0s 9 and 10 (business-flow last mile) remain open. Closed rows keep their original evidence and say what closed them.

| # | Gap | Evidence (from the area reports) |
|---|---|---|
| 1 | ~~Translation API writable, deletable and listable without login~~ **Closed:** login required; writes need write access to a readable record; term translations superuser-only (T4). | `backend/internal/api/rest/router_i18n.go:85`, `:258`, `:296` ([security-and-base G1](completeness/security-and-base.md)) |
| 2 | ~~Revoked privileges stay in force: group and user-info caches never invalidated, tokens not revocable~~ **Closed:** per-user security version checked on every request and live stream; caches keyed by it; logout ends every session (T7). | `backend/internal/security/service.go:376`, `:632`; `backend/internal/api/middleware/security.go:55` (G2) |
| 3 | ~~Default logins (`test`/`test` re-enabled each boot, `admin`/`admin`) and compose runs with `GODO_DEV=1`~~ **Closed:** no default logins outside dev mode; first-run admin from `GODO_ADMIN_PASSWORD` or a one-time password, hashed; compose ports bound to localhost (T3, T10). | `backend/cmd/server/main.go:235`, `backend/internal/models/bootstrap.go:30`, `docker-compose.yml:50` (G3; [release-readiness G2](completeness/release-readiness.md)) |
| 4 | ~~JWT signing key falls back to a constant in the source~~ **Closed:** no constant key; the server refuses to start outside dev mode without a configured secret (T2). | `backend/internal/auth/jwt.go:42`, `backend/internal/config/config.go:85` (G4) |
| 5 | ~~A record rule whose domain does not parse is dropped: fails open~~ **Closed:** an unparseable rule denies; rule reloads build first and swap (T5). | `backend/internal/security/service.go:343`, `:349` (G5) |
| 6 | ~~Outside dev mode non-superusers can read or write no fields; the documented override is dead~~ **Closed:** field access is allow-unless-restricted by default, configurable (T6). | `backend/internal/security/service.go:42`, `backend/internal/security/field_access.go:36`, `:219` (G6) |
| 7 | ~~Attachment read, download and delete ignore record rules and Organisation scope~~ **Closed:** attachments follow their parent record's rules and Organisation scope on every route; share tokens masked (T8, T9). | `backend/internal/api/rest/attachments.go:248`, `:301`, `:357` ([modules-actions-services G1](completeness/modules-actions-services.md)) |
| 8 | ~~`mail.message` readable and writable regardless of the parent document~~ **Closed:** mail messages, followers and activities scoped to readable parent documents in the ORM (T9). Also closed: JSON-RPC onchange returned fields of unreadable records (T12). | `backend/modules/mail/migrations/000003_mail_internal_user_access.up.sql:24` (G2) |
| 9 | No UI path to any business transition: no form buttons, `callMethod` stub, no seeded workflows | `frontend/src/services/model/modelService.ts:57`, `frontend/src/pages/ModelForm.tsx:286` ([applications G1](completeness/applications.md)) |
| 10 | Taxed sale invoices book the receivable ex-tax: amount due ≠ invoice total | `backend/internal/models/sale_invoice_methods.go:289`, `:291`, `:356` (G2) |
| 11 | ~~No godo security-reporting channel in the repository. GitHub private vulnerability reporting was enabled on 2026-12-08, but `SECURITY.md` and the issue/PR templates still route reporters to another project's channel and list its version numbers~~ **Closed (run 1):** `SECURITY.md` and the issue template route to GitHub private vulnerability reporting. | `SECURITY.md:15`, `.github/ISSUE_TEMPLATE/config.yml:4`, `.github/PULL_REQUEST_TEMPLATE.md:13` ([release-readiness G1](completeness/release-readiness.md)) |

### P1 — kept

- **Security:** implied groups and unique group matching (security G7); per-operation record-rule modes (G8); password change and token refresh (G10); ~~a usable first-run admin outside dev mode (release G3)~~ closed by T3.
- **Business flows:** fixed taxes on the sale side (applications G3); taxes creatable and applicable from the UI (G4); always-run flow tests (G5, see the measurement section); `stock.picking` list and form views (G6); line discounts on invoices (G7); task `state`/`priority` options (G8).
- **Client:** conditional readonly/required (views G1); search views loaded from their arch (G2); server, client and report actions from menus (views G3, services G6–G7).
- **Services:** uninstall cleanup for accounting, sales, inventory and cooperative (services G3); crons running server actions (G4); outgoing email (G5); bus record invalidation (G9); server-action `code`/`email` states (G8); mail threads beyond 5 models (G10).
- **Framework:** related fields (ORM G1); incremental, non-silent recompute (G2); translations: dead storage, English not a language, `res.lang` disconnected (security G9).
- **Release:** working quick starts (release G4); a decided, documented licence (G5); versioning and changelog (G6); internal tooling and personal paths in the public tree (G7).

P2 items stay as listed in each area report, except those dropped below.

### Dropped under this scope

| Item | Why dropped |
|---|---|
| REPORT "goal statement" finding 1: `SCOPE.md` contradicts the owner decision | Resolved by this document. |
| REPORT finding 2: the reference baseline is gone, differentials skip | The differentials are retired; replaced by scenario tests (see measurement section). |
| REPORT finding 3: 19 ledger rows contradicted by the code | The compatibility ledger no longer defines completeness; the underlying defects that matter are already in P0/P1 above. |
| ORM G8: `fields_get` emits 13 of the reference's 35 attribute keys | Parity count; godo's client reads metadata from `/views`. |
| ORM G9: missing `any` / `not any` domain operators | Parity with another product's operator set; no godo flow needs them. |
| ORM G3: `_inherits` delegation unused by production models | Parity of model shape. The one real symptom (user and contact names can diverge) is unverified and should be re-raised as its own bug if confirmed. |
| Every row marked "unverified, needs reference" (e.g. the "Differentially verified" ORM/RPC rows, view and action differentials) | The reference is not a yardstick any more; these get re-measured by scenario tests. |
| Owner decision "rebuild the reference or retire the differentials" | Decided: retired (2026-12-08). |

### Added by the positioning (verified in code)

| Gap | Evidence |
|---|---|
| **Cooperative flagship is a register, not a cooperative system.** No share capital, subscriptions, redemptions, certificates, dividends or patronage refunds; votes are typed counters; no transitions; not linked to an Organisation, Accounting or Sales; no tests. | `backend/modules/cooperative/models/cooperative_models.go:30`–`:129`, `:79`–`:81`; `find backend/modules/cooperative -name "*_test.go"` → 0 files |
| **`coop.cooperative.total_members` has no compute function.** | Declared at `cooperative_models.go:27`; `grep -rn _compute_total_members backend` finds only the declaration |
| **Not a single binary yet.** Migrations and module data are read from disk at runtime, the image copies them beside the executable, and the web client runs as a separate container. Only report fonts are embedded. | `backend/cmd/server/main.go:108`–`:112`, `:123`–`:130`; `backend/Dockerfile:28`–`:29`; `docker-compose.yml:58`; the only `go:embed` is `backend/internal/report/pdf_fonts.go:15` |
| **Upgrade safety is not yet a product feature.** No release versions or changelog exist, so there is no compatibility window to publish; module upgrade itself is atomic. | release-readiness G6 (`git tag` → 0); module lifecycle strength in REPORT "Strengths to protect" |
