#!/usr/bin/env python3
"""Summarise a `go test -json` event log.

Counts test-level results AND package-level ones. A package that panics or hits
the test binary's timeout emits a package-level "fail" with no Test field and
takes every test in it down with it, so a summary that counts only test events
reports "0 fail" for a run that never finished. That happened, so this reports
both and exits non-zero if either is non-empty.
"""
import json
import sys
import collections

path = sys.argv[1] if len(sys.argv) > 1 else "test-results/backend/integration.json"

passed = failed = skipped = 0
test_failures = []
package_failures = []
package_output = collections.defaultdict(list)

for line in open(path):
    try:
        event = json.loads(line)
    except ValueError:
        continue
    action = event.get("Action")
    test = event.get("Test")
    package = event.get("Package", "")

    if action == "output":
        package_output[package].append(event.get("Output", ""))
        continue
    if test:
        if action == "pass":
            passed += 1
        elif action == "fail":
            failed += 1
            test_failures.append((package, test))
        elif action == "skip":
            skipped += 1
    elif action == "fail":
        package_failures.append(package)

print(f"pass={passed} fail={failed} skip={skipped} package_failures={len(package_failures)}")

for package, test in test_failures[:40]:
    print(f"  FAIL {package} {test}")

for package in package_failures:
    text = "".join(package_output[package])
    reason = "unknown"
    if "test timed out" in text:
        i = text.find("test timed out")
        reason = text[i:i + 60].splitlines()[0]
        running = text.find("running tests:")
        if running >= 0:
            reason += " | " + " ".join(text[running:running + 200].splitlines()[1:3]).strip()
    elif "panic:" in text:
        reason = text[text.find("panic:"):][:120].splitlines()[0]
    elif "build failed" in text or "[build failed]" in text:
        reason = "build failed"
    print(f"  PACKAGE FAIL {package}: {reason}")

sys.exit(1 if (test_failures or package_failures) else 0)
