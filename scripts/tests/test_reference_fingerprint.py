"""Tests for scripts/reference_fingerprint.py (REF-001 reference-state check).

The pure aggregation and diff logic is exercised offline. One live test hits the
running reference and is skipped unless REFERENCE_FINGERPRINT_LIVE=1, so the
transport path can be checked with `REFERENCE_FINGERPRINT_LIVE=1 python3 -m
pytest scripts/tests/test_reference_fingerprint.py`.

Run: python3 -m pytest scripts/tests/test_reference_fingerprint.py
"""
import io
import os
import sys
import tempfile
import unittest

REPO_ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
sys.path.insert(0, os.path.join(REPO_ROOT, "scripts"))

import reference_fingerprint as rf  # noqa: E402


def state(**overrides):
    value = {
        "admin_groups": [],
        "base_group_user_implied_ids": [],
        "counts": {},
        "installed_modules": {},
    }
    value.update(overrides)
    return value


def document(**databases):
    return {"version": 1, "databases": databases}


class BuildStateTest(unittest.TestCase):
    def test_sorts_dedupes_and_keeps_missing_model_as_null(self):
        built = rf.build_state(
            ["base.group_system", "base.group_user", "base.group_user"],
            ["base.group_no_one", "base.group_multi_currency"],
            {"res.currency": 1, "product.pricelist": None, "res.company": 2},
            {"web": "18.0.1.0", "base": "18.0.1.3"},
        )
        self.assertEqual(built["admin_groups"], ["base.group_system", "base.group_user"])
        self.assertEqual(
            built["base_group_user_implied_ids"],
            ["base.group_multi_currency", "base.group_no_one"],
        )
        self.assertEqual(list(built["counts"]), ["product.pricelist", "res.company", "res.currency"])
        self.assertIsNone(built["counts"]["product.pricelist"])
        self.assertEqual(list(built["installed_modules"]), ["base", "web"])


class DiffFingerprintsTest(unittest.TestCase):
    def test_identical_fingerprints_have_no_differences(self):
        doc = document(godo_ref=state(
            admin_groups=["base.group_user"],
            counts={"res.company": 1, "product.pricelist": None, "res.currency": 1},
            installed_modules={"base": "18.0.1.3"},
        ))
        self.assertEqual(rf.diff_fingerprints(doc, doc), [])

    def test_admin_group_added_by_a_probe_is_reported(self):
        expected = document(godo_ref_apps=state(admin_groups=["base.group_user"]))
        actual = document(godo_ref_apps=state(
            admin_groups=["base.group_user", "product.group_product_pricelist"]))
        lines = rf.diff_fingerprints(expected, actual)
        self.assertTrue(any("product.group_product_pricelist" in line and "now has" in line
                            for line in lines), lines)

    def test_admin_group_removed_is_reported(self):
        expected = document(godo_ref_apps=state(
            admin_groups=["base.group_user", "base.group_multi_company"]))
        actual = document(godo_ref_apps=state(admin_groups=["base.group_user"]))
        lines = rf.diff_fingerprints(expected, actual)
        self.assertTrue(any("base.group_multi_company" in line and "is gone" in line
                            for line in lines), lines)

    def test_pricelist_rows_created_by_a_probe_are_reported(self):
        expected = document(godo_ref_apps=state(counts={"product.pricelist": 0}))
        actual = document(godo_ref_apps=state(counts={"product.pricelist": 2}))
        lines = rf.diff_fingerprints(expected, actual)
        self.assertEqual(lines, ["godo_ref_apps counts.product.pricelist: expected 0, reference now 2"])

    def test_installed_module_added_removed_or_updated_is_reported(self):
        expected = document(godo_ref_apps=state(
            installed_modules={"base": "18.0.1.3", "product": "18.0.1.2", "sale": "18.0.1.2"}))
        actual = document(godo_ref_apps=state(
            installed_modules={"base": "18.0.1.3", "product": "18.0.1.4"}))
        lines = rf.diff_fingerprints(expected, actual)
        self.assertTrue(any("installed_modules.product" in line and "18.0.1.4" in line
                            for line in lines), lines)
        self.assertTrue(any("installed_modules.sale" in line and "is gone" in line
                            for line in lines), lines)

    def test_missing_and_extra_database_are_reported(self):
        expected = document(godo_ref=state(), godo_ref_apps=state())
        actual = document(godo_ref=state(), extra_db=state())
        lines = rf.diff_fingerprints(expected, actual)
        self.assertTrue(any(line.startswith("godo_ref_apps: database no longer present")
                            for line in lines), lines)
        self.assertTrue(any(line.startswith("extra_db: database present")
                            for line in lines), lines)


class FileRoundTripTest(unittest.TestCase):
    def test_save_then_load_round_trips(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = os.path.join(tmp, "nested", "fingerprint.json")
            data = rf._fingerprint_document({"godo_ref": state()})
            rf.save_file(path, data)
            self.assertEqual(rf.load_file(path), data)

    def test_missing_file_reports_the_update_command(self):
        with tempfile.TemporaryDirectory() as tmp:
            out = io.StringIO()
            code = rf.run_check("http://127.0.0.1:1", ["godo_ref"],
                                os.path.join(tmp, "absent.json"), timeout=0.1, out=out)
            self.assertEqual(code, 1)
            self.assertIn("fingerprint --update", out.getvalue())


class CommittedFingerprintTest(unittest.TestCase):
    def test_committed_file_covers_both_databases(self):
        path = os.path.join(REPO_ROOT, "docs/compatibility/reference-fingerprint.json")
        data = rf.load_file(path)
        self.assertIsNotNone(data, "run scripts/odoo-reference.sh fingerprint --update")
        for db in ("godo_ref", "godo_ref_apps"):
            self.assertIn(db, data["databases"])
            entry = data["databases"][db]
            for key in ("admin_groups", "base_group_user_implied_ids", "counts",
                        "installed_modules"):
                self.assertIn(key, entry)
            self.assertIn("base.group_user", entry["admin_groups"])
            self.assertIn("base", entry["installed_modules"])
            for model in ("res.company", "product.pricelist", "res.currency"):
                self.assertIn(model, entry["counts"])


@unittest.skipUnless(os.environ.get("REFERENCE_FINGERPRINT_LIVE") == "1",
                     "set REFERENCE_FINGERPRINT_LIVE=1 with the reference running")
class LiveReferenceTest(unittest.TestCase):
    def test_live_reference_fetches_both_databases(self):
        url = os.environ.get("ODOO_REFERENCE_URL", rf.DEFAULT_URL)
        actual = rf.fingerprint(url, list(rf.DEFAULT_DATABASES))
        for db in rf.DEFAULT_DATABASES:
            self.assertIn(db, actual["databases"])
            self.assertTrue(actual["databases"][db]["admin_groups"])
            self.assertIn("base", actual["databases"][db]["installed_modules"])


if __name__ == "__main__":
    unittest.main()
