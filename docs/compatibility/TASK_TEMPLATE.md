# Capability implementation task

Use one copy of this template per `MATRIX.md` capability ID.

For unattended local execution, run `scripts/run-next-compat-task.sh` from a
supervised scheduler (for example, a daily launchd/cron job). The launcher
uses a repository lock, requires OpenHands' LLM approval mode, and stops when
the agent reports a blocker.

## Scope

- Capability ID:
- Odoo 18 behavior to replicate:
- Explicit exclusions:
- In-scope backend/API/UI surfaces:

## Acceptance tests

- Unit tests:
- PostgreSQL integration tests:
- Differential fixture (Odoo vs godo):
- Browser scenario:
- Security/rollback/concurrency cases:

## Implementation checklist

- [ ] Read the relevant Odoo reference behavior.
- [ ] Add or update the compatibility-ledger row.
- [ ] Implement the smallest vertical slice.
- [ ] Add failing tests before or with the implementation.
- [ ] Run focused tests and inspect failures.
- [ ] Run `go test -race ./...` when backend code changes.
- [ ] Run frontend tests/lint/build when frontend code changes.
- [ ] Preserve logs/traces for browser failures.
- [ ] Document unsupported behavior and follow-up gaps.

## Completion evidence

- Commands run:
- Results:
- Remaining risks:
- Matrix status change:
