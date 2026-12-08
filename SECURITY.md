# Security Policy

godo is pre-release software and is not production-ready. Known security gaps are tracked in [docs/completeness/REPORT.md](docs/completeness/REPORT.md) and [docs/PRODUCT_SCOPE.md](docs/PRODUCT_SCOPE.md#current-gaps). The security architecture is described in [docs/SECURITY.md](docs/SECURITY.md).

## Supported Versions

There are no releases yet. Only the `main` branch is supported; fixes land there.

## Reporting a Vulnerability

Please report vulnerabilities privately using GitHub private vulnerability reporting:

- <https://github.com/buya-v/godo/security/advisories/new>, or
- the repository's **Security** tab, then **Report a vulnerability**.

**Do not open a public issue, pull request or discussion for a vulnerability.**

Please include:

- the affected commit SHA or branch, and the component (API endpoint, module, web client);
- clear steps to reproduce, ideally a text description with a proof-of-concept script or request;
- expected and actual results, and the impact you believe it has;
- any configuration needed (for example whether development mode was on).

## What to Expect

We aim to acknowledge a report within a few days, then triage it, keep you informed in the advisory, and credit you when the fix is published unless you prefer otherwise. Please give us reasonable time to fix the issue before disclosing it publicly.

Findings that are already listed as known gaps in the completeness report are still welcome, but may already be tracked.
