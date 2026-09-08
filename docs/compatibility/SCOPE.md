# Odoo Compatibility Scope

**Status:** Active baseline definition

## Reference

- **Edition:** Odoo Community
- **Major version:** 18.0
- **Source:** official `odoo/odoo` repository, branch `18.0`
- **Pinned commit:** `4cadc97d771824843449550b31250220b856218d` (2026-08-31)
- **Database:** PostgreSQL 15
- **Language/locale baseline:** `en_US`, UTC

A moving branch is not a valid certification target. The commit is recorded in `reference/odoo-18.commit`; CI must refuse differential certification if that file is absent or differs from the provisioned reference checkout.

## Compatibility levels

| Level | Required meaning |
|---|---|
| Behavioral | The same operation produces equivalent values, ordering, errors, access decisions, side effects, and transaction outcome. |
| API | Included public ORM/RPC operations accept and return the documented compatible shapes. |
| Data | Included models/fields and import/export fixtures can be mapped without semantic loss. |
| UI flow | Included user workflows achieve equivalent outcomes; pixel identity is not required. |

The goal requires all four levels for included capabilities unless an explicit exception is listed below.

## Included framework scope

- `base` model registry, fields, environments, recordsets, CRUD, domains, computed/related fields, constraints, defaults, onchange, inheritance, transactions, cache and recomputation
- users, groups, ACLs, record rules, companies, languages, translations, external IDs and configuration
- module discovery, dependency resolution, install, data loading, upgrade, restart recovery and uninstall
- menus; list, form, kanban, calendar, graph, pivot and search views; view inheritance and modifiers
- window, URL, client, server and report actions
- attachments, sequences, scheduled actions and reports
- JSON-RPC model operations used by the included web client
- mail threads, messages, followers, activities, templates and notifications required by included applications
- realtime notifications/invalidation required by included applications
- generic web-client navigation, actions, dialogs, errors, relational widgets, import/export and localization

## Included application scope

These Community application families are included because godo already claims corresponding modules:

- Contacts/Product
- CRM
- Sales
- Inventory
- Accounting/Invoicing
- Project

Their transitive Community dependencies are included when required for an end-to-end flow.

## Deferred application scope

The following are not part of the first compatibility release. They must not be described as complete:

- Purchase
- Manufacturing
- HR, Recruitment, Time Off and Expenses
- Website, E-commerce and Portal beyond flows required by included applications
- Point of Sale
- Events, Surveys and Marketing applications
- Maintenance and Repairs

## Explicit protocol/product exclusions

- XML-RPC is excluded from the first compatibility release.
- Odoo Enterprise-only features are excluded.
- Pixel-identical OWL/QWeb implementation is excluded; behavioral UI equivalence is required.
- Running arbitrary Python addon code inside godo is excluded. Compatible outcomes must be implemented through safe, typed Go extension points.
- Odoo Studio and the Odoo app marketplace are excluded.

## Required reference scenarios

1. Model inheritance, defaults, onchange, relational commands, constraints and rollback.
2. ACL/record-rule/field access across users, groups and two companies.
3. Module install, data/external IDs, upgrade, failure rollback and uninstall.
4. View inheritance and action resolution.
5. Attachment, sequence, cron, server action and report behavior.
6. Lead-to-quotation-to-order.
7. Receipt-to-reservation-to-delivery and return.
8. Invoice posting, payment and reconciliation.
9. Project task/activity/timesheet flow where supported by the scoped Odoo Community addons.

## Certification rule

“Odoo core replication complete” may be published only when every included capability in [MATRIX.md](MATRIX.md) is marked **Verified**, all required scenarios pass against the pinned reference, and every deviation is listed here as an accepted exclusion.
