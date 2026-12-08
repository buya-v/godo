"""No live doc, workflow or script may reference the retired compatibility docs
(run 2026-12-08-goal-reset, T5).

Run: python3 -m unittest scripts/tests/test_no_retired_doc_links.py
"""
import fnmatch
import os
import re
import subprocess
import unittest

ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
SELF = "scripts/tests/test_no_retired_doc_links.py"

RETIRED = re.compile(r"docs/compatibility/|MATRIX\.md|GODO_VS_ODOO_COMPARISON")

# Excluded explicitly: dated records (docs/completeness/), out-of-scope tooling
# (tasks/, scripts/oh-*), and .softhouse/ -- which mixes dated records with live
# pipeline config (patterns.md, worker-context.md, uat.md, protected-paths.txt);
# that live config is cleaned by the run's T6, not checked here.
EXCLUDED_PREFIXES = ("docs/completeness/", ".softhouse/", "tasks/")
EXCLUDED_GLOBS = ("scripts/oh-*", "backend/*/migrations/*", "backend/migrations/*")


def _scanned(path):
    if path == SELF or path.startswith(EXCLUDED_PREFIXES):
        return False
    if any(fnmatch.fnmatch(path, g) for g in EXCLUDED_GLOBS):
        return False
    base = os.path.basename(path)
    return base == "Makefile" or base.endswith((".md", ".yml", ".yaml", ".sh"))


class NoRetiredDocLinks(unittest.TestCase):
    def test_no_live_doc_links_to_retired_compat_docs(self):
        out = subprocess.run(
            ["git", "ls-files", "-z"], cwd=ROOT, check=True, capture_output=True, text=True
        ).stdout
        offenders = []
        for path in filter(None, out.split("\0")):
            if not _scanned(path):
                continue
            full = os.path.join(ROOT, path)
            if not os.path.isfile(full):  # tracked but deleted in the working tree
                continue
            with open(full, encoding="utf-8", errors="replace") as fh:
                for n, line in enumerate(fh, 1):
                    if RETIRED.search(line):
                        offenders.append(f"{path}:{n}: {line.strip()[:120]}")
        self.assertEqual(offenders, [], "references to retired docs:\n" + "\n".join(offenders))


if __name__ == "__main__":
    unittest.main()
