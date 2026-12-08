# Open-source release readiness — completeness review

Run 2026-12-08-completeness-review, task T6, fork base 5ed12e3.

## Verdict
The repository is public and CI is green, but a stranger cloning it today meets a project that still presents itself as an Odoo checkout in its policy files and as an unfinished scaffold in its README. The only path that works end to end is `docker compose up -d`, which boots in development mode with plaintext default logins and a constant JWT fallback secret (found by other audits; referenced here only as the defaults a stranger deploys with). README and QUICK_START give commands that do not exist (`make migrate-up`) and credentials and ports that do not match docker-compose. SECURITY.md routes vulnerability reports to Odoo S.A., so godo has no real reporting channel. The single most important gap is that SECURITY.md plus the issue and PR templates are verbatim Odoo files, which sends reports and contributors to the wrong organisation. The licensing question (MIT root licence, LGPL-3 module manifests, Odoo-derived templates and reference scenarios) is flagged, not adjudicated.
Scope items: 2 complete, 10 partial, 2 missing, 0 excluded/out of scope (14 readiness items scored; this task has no SCOPE.md line items).

## Scope coverage
| Item | Source | Status | Evidence | Notes |
|---|---|---|---|---|
| README accuracy | readiness item | Partial | `README.md:52` `README.md:55` `backend/Makefile:7` | Tells the reader to run `make migrate-up`; the Makefile has no such target (targets start at `test`, line 7; grep `migrate-up` backend/Makefile -> 0 hits). Says Go 1.21+ (`README.md:23`) while `backend/go.mod:3` requires 1.24.0. Describes no modules, scope or status. Project-structure tree and licence line are accurate. |
| Fresh-clone quick start | readiness item | Partial | `docker-compose.yml:50` `QUICK_START.md:94` `docs/GETTING_STARTED.md:30` | `docker compose up -d` works statically: Postgres is created with the right DB (`docker-compose.yml:10`), the server runs migrations itself (`backend/cmd/server/main.go:112`). But QUICK_START uses DB `odoo/odoo` on 5432 and backend port 8080, GETTING_STARTED says frontend 5173 and backend 8080 (`docs/GETTING_STARTED.md:29-30`); compose publishes backend 8081 (`docker-compose.yml:41`) and frontend 4000 (`docker-compose.yml:70`). CONTRIBUTING starts a service `db` that does not exist (`CONTRIBUTING.md:25`) and clones `yourorg/godo` (`CONTRIBUTING.md:18`). |
| First-run bootstrap | readiness item | Partial | `backend/cmd/server/main.go:199` `backend/internal/models/bootstrap.go:33` `backend/internal/auth/login.go:93` | Empty DB works: migrations, model bootstrap, admin user and a test user are created on start (`main.go:199`, `main.go:234`). The admin password is stored plaintext (`bootstrap.go:33`) and plaintext logins are accepted only when development mode is on (`login.go:93-101`). Outside dev mode the seeded admin cannot log in, so a non-dev first run has no usable account; no documented way to set an initial password (CLI `user create` exists, `docs/GETTING_STARTED.md:142`). |
| CI coverage | readiness item | Partial | `.github/workflows/tests.yml:52` `.github/workflows/test.yml:49` `.github/workflows/tests.yml:83` | Two overlapping workflows run backend tests on every push and PR (`tests.yml` Go 1.21, `test.yml` Go 1.24); frontend job runs vitest and a build. Not run in CI: Playwright e2e (`grep -n 'e2e\|playwright' .github/workflows/*` -> 0 hits), lint, `tsc` separately, and every differential test (they skip: `backend/internal/compatdiff/lifecycle_differential_test.go:100`). Go 1.21 job vs `go.mod` 1.24.0 relies on toolchain auto-download. Duplicate workflows double CI time. |
| Test health | readiness item | Partial | `backend/internal/compatdiff/lifecycle_differential_test.go:100` `.github/workflows/tests.yml:19` | Measured by grep: 2317 `func Test` in `backend/**/*_test.go`; 302 `t.Skip` calls in 83 files; compatdiff package has 98 files, all skipping without the Odoo reference. CI runs with `TEST_DB_REQUIRED=true` so DB tests cannot silently skip (`tests.yml:19`). Passing count is not measured here (no suites run). |
| Docs currency | readiness item | Partial | `HANDOFF.md:1` `DEVELOPMENT_PLAN.md:3` `IMPROVEMENT_PLAN.md:3` `docs/compatibility/CURRENT_STATUS.md:1` | Tracked root files HANDOFF.md (last commit 2026-01-10), DEVELOPMENT_PLAN.md ("Last Updated: February 1, 2026", Status: Active Development), IMPROVEMENT_PLAN.md (Revised 2026-09-01) are dated plans from earlier phases. CURRENT_STATUS.md file mtime is Sep 14 while the run is Dec 2026. plan.txt, ui-plan.txt are not tracked (`git ls-files plan.txt ui-plan.txt` -> empty) so a stranger does not see them. |
| Contribution path | readiness item | Partial | `CONTRIBUTING.md:18` `.github/ISSUE_TEMPLATE/config.yml:4` `.github/PULL_REQUEST_TEMPLATE.md:13` | CONTRIBUTING.md exists (304 lines) with real make targets but a placeholder clone URL. The issue template config sends all contact links to odoo.com help, forum, Transifex and security (`config.yml:4-22`); the bug form is titled "[18.0] module" and asks for the Odoo version (`1_bug_form.yml:4`); the PR template requires an Odoo CLA (`PULL_REQUEST_TEMPLATE.md:13`). Blank issues are disabled (`config.yml:1`), so a stranger can only file an Odoo-styled bug. |
| Security policy | readiness item | Missing | `SECURITY.md:15` `SECURITY.md:24` `SECURITY.md:35` | The file is Odoo's policy: supported versions 18.0/17.0/16.0 (`SECURITY.md:7-9`) are Odoo releases, not godo's; the reporting link and disclosure page are odoo.com (`SECURITY.md:15`, `:24`) and the text speaks of "the Odoo Cloud" (`:35`). No godo contact exists, so there is no real channel for godo vulnerabilities. A second `docs/SECURITY.md` exists (`docs/SECURITY.md:1`); grep for report|contact|@ in it -> 0 hits, so it names no contact either. |
| Licensing | readiness item | Partial | `LICENSE:1` `backend/modules/product/__manifest__.json:15` `backend/modules/cooperative/__manifest__.json:19` | Root LICENSE is MIT (`LICENSE:1`), copyright "GODO Contributors". Two module manifests declare LGPL-3 (`product/__manifest__.json:15`, `cooperative/__manifest__.json:19`), as does the module scaffold template (`.claude/commands/module.md:40`); 2 of the manifests carry a licence field (grep count). Odoo-derived content: SECURITY.md and the .github templates copied from Odoo; `.weblate.json:6` maps Odoo `addons/*/i18n/*.po` paths; MATRIX and scenarios are written against Odoo 18. Whether MIT + LGPL-3 + Odoo-derived text is compatible is flagged for the owner, not decided here. Bundled fonts carry their own licence (`backend/internal/report/fonts/LICENSE:4`). No NOTICE / third-party file exists. |
| Repo hygiene | readiness item | Partial | `.gitignore:25` `docs/compatibility/MATRIX.md:33` `start.sh:12` | Binaries/logs from before PR #1 are ignored now (`.gitignore:25` `*.log`, plus `odoo/`, `test-results/`, `.oh-runs/`, `.softfactory/` ignored) and the tracked file list (1400 files) has none of them, but history was not rewritten. Internal tooling is tracked and public: `.softhouse/` (19 briefs, 19 handoffs, run state), `tasks/` (agent executor), `.claude/`, root `settings.json`, `claude-config-README.md`, `scripts/oh-*.sh` OpenHands drivers. Absolute home-directory paths appear in 16 tracked files (e.g. `docs/compatibility/MATRIX.md:33`, `.softhouse/briefs/` files). Personal data: git author metadata on 1109 commits carries a personal email address of kind "gmail" (location: `git log` author field, value withheld); history is public. `start.sh:12` runs `lsof ... | xargs kill -9` on ports 8080 and 3000 of the stranger's machine. |
| Configuration and secrets defaults | readiness item | Partial | `docker-compose.yml:9` `docker-compose.yml:46` `backend/internal/auth/jwt.go:42` `backend/internal/config/config.go:86` | Compose sets DB credentials to a trivially guessable pair (`docker-compose.yml:9`, `:46`) and publishes Postgres 5434, Redis 6380 on all interfaces (`:12`, `:25`), Redis without a password. Compose runs `GODO_DEV=1` (`:50`) so dev mode (plaintext logins) is the default deployment and no secret is supplied. Config falls back to the constant JWT secret when none is set (`jwt.go:42`; other audits own the finding), and only prints a warning (`config.go:86`). CORS defaults to `*` (`config.go:223`; example config `backend/config.yaml.example:38`). `.env`/`config.yaml` are gitignored (`.gitignore:16` `.gitignore:38`). GETTING_STARTED says `JWT_SECRET` is "(required)" (`docs/GETTING_STARTED.md:424`) but the code does not require it. Default admin and test logins: `bootstrap.go:33`, `main.go:235`, advertised in the docs (`docs/GETTING_STARTED.md:34-35`). |
| Release artefacts | readiness item | Missing | `frontend/package.json:3` `backend/go.mod:1` | No git tags (`git tag | wc -l` -> 0), no CHANGELOG (`ls CHANGELOG.md` -> not found), no version constant for the backend; frontend `package.json` says 1.0.0 (`:3`) while SECURITY.md lists 16-18.0 as supported. No release workflow in `.github/workflows/`. Container images are not published; users must build. |
| Frontend/Docker run path | readiness item | Complete | `docker-compose.yml:58` `backend/Dockerfile:16` `backend/Dockerfile:28` | Backend image builds a stripped static binary and ships modules and migrations (`Dockerfile:16`, `:28-29`); frontend service installs and runs vite (`docker-compose.yml:74`). One command boots Postgres, Redis, backend and frontend with healthchecks gating the backend (`:51-55`). Dev-mode only, no production compose. |
| Licence file presence | readiness item | Complete | `LICENSE:1` `README.md:93` | A licence file exists, is standard MIT text, and README states MIT (`README.md:93-95`). |

## Gaps
### G1. SECURITY.md and contribution templates are Odoo's, with no godo reporting channel — P0
- **What is missing:** A godo security contact and disclosure process. SECURITY.md, `.github/ISSUE_TEMPLATE/config.yml`, `1_bug_form.yml` and the PR template are Odoo files and point reporters and contributors to Odoo S.A.
- **Evidence:** `SECURITY.md:15` (odoo.com report link), `SECURITY.md:35` ("Odoo Cloud"), `.github/ISSUE_TEMPLATE/config.yml:4` (odoo.com support), `.github/PULL_REQUEST_TEMPLATE.md:13` (Odoo CLA).
- **Why it matters:** Now that the repo is public, anyone finding the default-credential or JWT-secret defects has no godo channel and will either report to Odoo (wrong organisation, misleading) or disclose publicly. Also misrepresents affiliation.
- **Size:** S: rewrite SECURITY.md with a real contact (GitHub private vulnerability reporting is enough), replace the templates.

### G2. Default deployment is dev mode with default logins and constant secret — P0
- **What is missing:** A safe-by-default or clearly guarded first run. `docker compose up -d` enables `GODO_DEV=1`, seeds `admin` and `test` accounts with trivial passwords, and signs tokens with a constant fallback when no secret is set. Docs advertise the logins.
- **Evidence:** `docker-compose.yml:50`, `backend/internal/models/bootstrap.go:33`, `backend/cmd/server/main.go:235`, `backend/internal/auth/jwt.go:42`, `docs/GETTING_STARTED.md:34`.
- **Why it matters:** Strangers will expose the compose stack; tokens are forgeable by anyone who read the public source. Location and kind only; other audits own the detail (not re-audited here).
- **Size:** M: require `SECRET_KEY` outside dev, make the seeded accounts opt-in or force a first-login password, bind compose ports to 127.0.0.1, add a README warning.

### G3. Non-dev first run leaves no usable admin — P1
- **What is missing:** A bootstrap path for production mode. The admin row is written with a plaintext password and plaintext logins are rejected unless dev mode is on, so removing `GODO_DEV` locks everyone out.
- **Evidence:** `backend/internal/models/bootstrap.go:33`, `backend/internal/auth/login.go:93`, `backend/internal/auth/login.go:99`.
- **Why it matters:** The only documented path (compose) hides this; the first operator to try a real deployment hits a dead login with no documentation.
- **Size:** S-M: hash the seeded password (or take an initial password from env) and document the CLI alternative.

### G4. README and quick-start instructions do not work or disagree with each other — P1
- **What is missing:** A single accurate quick start. README uses a non-existent make target; QUICK_START targets DB `odoo` and port 8080; GETTING_STARTED says frontend 5173; compose publishes 8081 and 4000; CONTRIBUTING references a compose service `db` and a placeholder repo URL; Go version stated as 1.21+ while go.mod needs 1.24.
- **Evidence:** `README.md:55`, `backend/Makefile:7`, `QUICK_START.md:94`, `docs/GETTING_STARTED.md:29`, `docker-compose.yml:41`, `CONTRIBUTING.md:25`, `backend/go.mod:3`.
- **Why it matters:** First impression and the only onboarding path; every manual route fails or needs guesswork.
- **Size:** S: one pass over four documents with compose as the source of truth.

### G5. Licensing posture is unresolved and undocumented — P1
- **What is missing:** A decision and notice covering MIT root licence versus LGPL-3 module manifests versus Odoo-derived templates, Odoo-path references and Odoo-written scenarios. No NOTICE or third-party list.
- **Evidence:** `LICENSE:1`, `backend/modules/product/__manifest__.json:15`, `backend/modules/cooperative/__manifest__.json:19`, `.weblate.json:6`, `SECURITY.md:35`.
- **Why it matters:** Public redistribution of copied Odoo text and mixed licences is a legal question for the owner. Flagged, not adjudicated.
- **Size:** S to decide and add a NOTICE; larger only if code replacement is needed.

### G6. No versioning, tags, changelog or release process — P1
- **What is missing:** A first tagged release, CHANGELOG, backend version constant and release workflow; supported-versions table is for Odoo.
- **Evidence:** `git tag | wc -l` -> 0; `ls CHANGELOG.md` -> No such file; `frontend/package.json:3` (1.0.0); `SECURITY.md:7`.
- **Why it matters:** Users cannot pin or report a version; the security policy has nothing to refer to.
- **Size:** S.

### G7. Internal pipeline tooling and personal paths are public — P1
- **What is missing:** A decision about whether `.softhouse/`, `tasks/`, `.claude/`, root `settings.json`, `claude-config-README.md` and `scripts/oh-*.sh` belong in a public repo; scrubbing of absolute home paths and the author email in history.
- **Evidence:** `git ls-files | grep '^.softhouse' | wc -l` shows 19 briefs and 19 handoffs plus state files; `git grep -l '/Users/buv'` -> 16 files incl. `docs/compatibility/MATRIX.md:33`; `scripts/oh-pipeline.sh` and `tasks/START_HERE.md` tracked; 1109 commits carry a personal gmail-kind author address (value withheld).
- **Why it matters:** Noise for contributors, leaks of workstation layout, permanent author metadata in public history; MATRIX.md is protected so path scrubbing there needs the owner.
- **Size:** M: removal is quick, history rewrite is an owner decision; MATRIX path scrub is protected-file work.

### G8. Stale plan documents at repo root — P2
- **What is missing:** Archival or labelling of HANDOFF.md, DEVELOPMENT_PLAN.md, IMPROVEMENT_PLAN.md, claude-config-README.md and `docs/compatibility/CURRENT_STATUS.md`.
- **Evidence:** `HANDOFF.md:1` (Jan 2026), `DEVELOPMENT_PLAN.md:3-4` (Feb 2026, "Active Development"), `IMPROVEMENT_PLAN.md:3`.
- **Why it matters:** A stranger cannot tell current from historical; the root looks abandoned or contradictory.
- **Size:** S.

### G9. CI is duplicated, partial and only proves backend/unit level — P2
- **What is missing:** One workflow; Go version matching go.mod; frontend lint and typecheck; an e2e job; a visible note that differentials are skipped.
- **Evidence:** `.github/workflows/tests.yml:42` (Go 1.21) vs `.github/workflows/test.yml:41` (1.24) vs `backend/go.mod:3`; `.github/workflows/tests.yml:83` (vitest only); no e2e in workflows.
- **Why it matters:** Green CI says less than it appears to: 302 skip calls, all Odoo-differential evidence absent, no browser flows.
- **Size:** M for an e2e job; S for consolidation.

### G10. start.sh kills processes by port on the user's machine — P2
- **What is missing:** Guarding of destructive process-kill in the convenience scripts.
- **Evidence:** `start.sh:12` (`lsof ... | xargs kill -9` on 8080 and 3000), `start.sh:10` (`pkill -f "npm run dev"`).
- **Why it matters:** Running the documented "Option 2" can kill unrelated user processes.
- **Size:** S.

## Strengths worth keeping
- Docker path is coherent: healthchecked Postgres/Redis, stripped static build, modules and migrations shipped in the image (`backend/Dockerfile:16`, `docker-compose.yml:51-55`).
- Server applies migrations and bootstraps models itself on an empty database (`backend/cmd/server/main.go:112`, `:193`), so no manual migrate step is needed.
- Config warns loudly on default secret and dev mode (`backend/internal/config/config.go:82`, `:86`) and forces dev off when `GO_ENV=production` (`config.go:90`).
- Secrets files (`.env`, `backend/config.yaml`) are ignored (`.gitignore:16` `.gitignore:38`); binaries, logs and scratch dirs are untracked after PR #1.
- CI fails rather than skips when the test DB is missing (`.github/workflows/tests.yml:19`).
- Large test base: 2317 test functions measured by grep; frontend e2e specs present under `frontend/e2e`.

## Ledger contradictions
none found (this task did not test MATRIX rows; `docs/compatibility/MATRIX.md` was only read for path references).

## Unverified
- GitHub-side private vulnerability reporting may be enabled even though no file mentions it; only the repository settings page verifies.
- That `docker compose up -d` actually starts a working system on a clean machine: not run (docker forbidden). Static reading only; a clean-machine run verifies.
- Counts of passing tests and that CI is currently green: taken from the run's brief, not measured; `gh run list` would verify.
- Licence compatibility of MIT, LGPL-3 and Odoo-derived text: flagged, a legal reading is required.
- Whether the Playwright suite passes: not run; no CI evidence either way.
- Whether the personal email address and home paths also exist in blobs of old commits beyond author fields: not searched with `git log -S`.
- GitHub-side settings (private vulnerability reporting, branch protection, Discussions): not visible from the tree.
