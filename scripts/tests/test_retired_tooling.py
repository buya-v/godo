"""Guards for the retired Odoo reference / ledger tooling (run 2026-12-08-goal-reset, T4).

Run: python3 -m unittest scripts/tests/test_retired_tooling.py
"""
import glob
import os
import re
import unittest

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))

# Record names of every leg the gate must keep (the `step`/`record` first argument).
KEPT_LEGS = [
    "go build",
    "go vet",
    "reviewer server :8081",
    "backend integration",
    "frontend tsc",
    "frontend vitest",
    "frontend lint",
    "frontend build",
    "browser specs",
]
# The browser-spec leg must still run the always-on specs.
KEPT_SPECS = [
    "e2e/view-arch.spec.ts",
    "e2e/relational-widgets.spec.ts",
    "e2e/action-stack.spec.ts",
]
RETIRED_LEGS = [
    "reference residue",
    "reference state",
    "ledger shape",
    "ledger criteria",
    "ledger evidence",
]

SCRIPT_RE = re.compile(r"(?:\$repo_root/|\$\{repo_root\}/|\./|\"\$repo_root\"/|\s|\"|')(scripts/[A-Za-z0-9_./-]+)")


def read(rel):
    with open(os.path.join(ROOT, rel), encoding="utf-8") as fh:
        return fh.read()


def script_paths(text):
    found = set()
    for line in text.splitlines():
        if line.lstrip().startswith("#"):
            continue
        for m in SCRIPT_RE.finditer(" " + line):
            found.add(m.group(1).rstrip(".,;:)\"'"))
    return found


class RetiredToolingTest(unittest.TestCase):
    def test_verify_run_invokes_only_existing_scripts(self):
        paths = script_paths(read("scripts/verify-run.sh"))
        self.assertTrue(paths, "parser found no scripts/ paths in verify-run.sh")
        missing = sorted(p for p in paths if not os.path.exists(os.path.join(ROOT, p)))
        self.assertEqual(missing, [], "verify-run.sh invokes missing scripts")
        for name in RETIRED_LEGS:
            self.assertNotIn('"%s"' % name, read("scripts/verify-run.sh"), "retired leg still recorded: " + name)
        self.assertNotIn("matrix-head", read("scripts/verify-run.sh"))

    def test_verify_run_keeps_non_reference_legs(self):
        text = read("scripts/verify-run.sh")
        for name in KEPT_LEGS:
            self.assertRegex(text, r'(step|record) "%s"' % re.escape(name), "leg missing: " + name)
        for spec in KEPT_SPECS:
            self.assertIn(spec, text, "browser spec missing: " + spec)
        self.assertIn("npx playwright test", text)
        self.assertIn("test-summary.py", text)

    def test_ci_invokes_only_existing_scripts(self):
        files = sorted(glob.glob(os.path.join(ROOT, ".github", "workflows", "*.yml")))
        self.assertTrue(files, "no workflows found")
        for f in files:
            with open(f, encoding="utf-8") as fh:
                text = fh.read()
            for m in re.finditer(r"\./(scripts/[A-Za-z0-9_./-]+)", text):
                self.assertTrue(os.path.exists(os.path.join(ROOT, m.group(1))),
                                "%s references missing %s" % (os.path.basename(f), m.group(1)))
            self.assertNotIn("compatibility-summary", text)


if __name__ == "__main__":
    unittest.main()
