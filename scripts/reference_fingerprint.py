#!/usr/bin/env python3
"""Record and compare the pinned Odoo reference's settings fingerprint (REF-001).

The pinned reference (godo_ref, godo_ref_apps) is shared by every differential
run. Probes may create and delete ZQ7-prefixed records there, but must never
change its settings, groups, companies, currencies, pricelists or installed
modules: on 2026-09-14 a probe switched on the Pricelists setting, which added
product.group_product_pricelist to admin and created two 'Default'
product.pricelist rows, and six unrelated view differentials failed an hour
later. This module records a fingerprint of the reference state that changes what
it serves -- the settings/groups/modules above, and the exact row counts of the
tables godo's differentials write on it -- so a deliberate change is recorded
explicitly with `scripts/odoo-reference.sh fingerprint --update` and any
accidental change, including leaked stock rows, fails `verify` with a precise
diff that names the table and both counts.

Usage (normally through scripts/odoo-reference.sh):
    scripts/reference_fingerprint.py check
    scripts/reference_fingerprint.py update

Only reads are issued against the reference.
"""
from __future__ import annotations

import argparse
import json
import os
import sys
import urllib.error
import urllib.request

DEFAULT_URL = "http://localhost:8070"
DEFAULT_DATABASES = ("godo_ref", "godo_ref_apps")
DEFAULT_FILE = "docs/compatibility/reference-fingerprint.json"
DEFAULT_LOGIN = "admin"
DEFAULT_PASSWORD = "admin"

# The state the fingerprint covers. These are the settings that change what the
# reference serves to a differential: admin's groups decide what it can see,
# base.group_user's implied groups decide the default access every internal
# user gets, and the installed module list catches a module installed to
# satisfy one probe.
#
# The row counts are pinned EXACTLY, not recorded as a reported delta. An
# inequality ("at least N rows") lets a silent drift pass, which is precisely
# how the stock residue grew unnoticed: `fingerprint` covered no data rows at
# all, so it reported "matches" while 90% of stock_picking was differential
# residue, and again after 12,380 rows were purged. The stock differentials
# validate the pickings they seed, Odoo refuses to unlink a 'done' picking, so
# the harness cannot clean them up and the pinned reference grows by roughly 80
# pickings per full gate run. Pinning the counts exactly turns every such leak
# into an immediate, named failure ("counts.stock_picking: expected N,
# reference now M") instead of a clean "matches"; a deliberate change is
# recorded by purging the residue
# (scripts/purge-reference-test-residue.sh) and running
# `scripts/odoo-reference.sh fingerprint --update`.
GROUP_USER_XMLID = ("base", "group_user")
# (fingerprint label = PostgreSQL table name, Odoo model for search_count,
# domain). The label is the table name the differentials write, so the failure
# message names the table ("counts.stock_picking: expected N, reference now M");
# the model is what JSON-RPC resolves. The row counts are read with
# active_test=False so archived residue (every pinned ZQ7 product is archived
# rather than deleted) still counts -- the reference hid its residue behind the
# default active filter as well as behind a fingerprint that read no rows.
COUNTED_MODELS = (
    ("res_company", "res.company", []),
    ("product_pricelist", "product.pricelist", []),
    ("res_currency", "res.currency", [["active", "=", True]]),
    # Tables godo's differentials write on the reference. Every run of the
    # stock suites creates pickings, moves, move lines, valuation layers,
    # products, partners and (sometimes) sale orders, and can only clean up the
    # non-'done' residue through the ORM, so any unexpected change in these
    # counts is a leak the fingerprint must fail on rather than pass silently.
    # A model a database does not install is recorded as None (for example the
    # base-only godo_ref has no stock, product or account models).
    ("stock_picking", "stock.picking", []),
    ("stock_move", "stock.move", []),
    ("stock_move_line", "stock.move.line", []),
    ("stock_valuation_layer", "stock.valuation.layer", []),
    ("stock_quant", "stock.quant", []),
    ("account_move", "account.move", []),
    ("sale_order", "sale.order", []),
    ("res_partner", "res.partner", []),
    ("product_product", "product.product", []),
    ("product_template", "product.template", []),
)


class ReferenceError(RuntimeError):
    """Raised when the reference answers a JSON-RPC call with an error."""


def _post(url: str, payload: dict, timeout: float) -> dict:
    request = urllib.request.Request(
        url.rstrip("/") + "/jsonrpc",
        data=json.dumps(payload).encode(),
        headers={"Content-Type": "application/json"},
    )
    try:
        with urllib.request.urlopen(request, timeout=timeout) as response:
            return json.load(response)
    except (urllib.error.URLError, OSError) as exc:  # network/HTTP failure
        raise ReferenceError("reference unreachable at %s: %s" % (url, exc))


class Reference:
    """A read-only JSON-RPC client for one database on the reference server."""

    def __init__(self, url, database, login=DEFAULT_LOGIN, password=DEFAULT_PASSWORD,
                 timeout=30.0):
        self.url = url
        self.database = database
        self.login = login
        self.password = password
        self.timeout = timeout
        self.uid = None

    def authenticate(self):
        result = self._call(
            {"service": "common", "method": "authenticate",
             "args": [self.database, self.login, self.password, {}]}
        )
        if not result:
            raise ReferenceError(
                "reference rejected JSON-RPC authentication for %s" % self.database
            )
        self.uid = result
        return result

    def _call(self, params):
        response = _post(
            self.url,
            {"jsonrpc": "2.0", "method": "call", "id": 1, "params": params},
            self.timeout,
        )
        if "error" in response:
            data = response["error"].get("data") or {}
            raise ReferenceError(
                data.get("message") or response["error"].get("message") or "reference error"
            )
        return response.get("result")

    def execute(self, model, method, args, kwargs=None):
        if self.uid is None:
            raise ReferenceError("authenticate() must be called before execute()")
        return self._call(
            {"service": "object", "method": "execute_kw",
             "args": [self.database, self.uid, self.password, model, method, args,
                      kwargs or {}]}
        )

    def optional_count(self, model, domain):
        """search_count, or None when the model does not exist in this database.

        active_test is disabled so archived rows count: the reference archives a
        product a done move pins instead of deleting it, and the default active
        filter would hide exactly that residue.
        """
        try:
            return self.execute(model, "search_count", [domain],
                                {"context": {"active_test": False}})
        except ReferenceError as exc:
            if "doesn't exist" in str(exc):
                return None
            raise

    def group_xmlids(self, group_ids):
        ids = [gid for gid in group_ids if gid]
        if not ids:
            return []
        rows = self.execute(
            "ir.model.data", "search_read",
            [[["model", "=", "res.groups"], ["res_id", "in", ids]]],
            {"fields": ["module", "name"]},
        )
        return sorted("%s.%s" % (row["module"], row["name"]) for row in rows)

    def group_res_id(self, module, name):
        rows = self.execute(
            "ir.model.data", "search_read",
            [[["model", "=", "res.groups"], ["module", "=", module],
              ["name", "=", name]]],
            {"fields": ["res_id"]},
        )
        return rows[0]["res_id"] if rows else None

    def installed_modules(self):
        rows = self.execute(
            "ir.module.module", "search_read",
            [[["state", "=", "installed"]]],
            {"fields": ["name", "installed_version", "latest_version"]},
        )
        modules = {}
        for row in rows:
            version = row.get("installed_version") or row.get("latest_version") or ""
            modules[row["name"]] = version
        return modules


def build_state(admin_groups, implied_xmlids, counts, installed_modules):
    """Normalise a state into the deterministic fingerprint shape."""
    return {
        "admin_groups": sorted(set(admin_groups)),
        "base_group_user_implied_ids": sorted(set(implied_xmlids)),
        "counts": {name: counts[name] for name in sorted(counts)},
        "installed_modules": {
            name: installed_modules[name] for name in sorted(installed_modules)
        },
    }


def fetch_state(ref):
    """Read the fingerprint state for one authenticated reference database."""
    admin = ref.execute("res.users", "read", [[ref.uid], ["groups_id"]])
    admin_groups = ref.group_xmlids(admin[0]["groups_id"] if admin else [])

    group_id = ref.group_res_id(*GROUP_USER_XMLID)
    implied = []
    if group_id is not None:
        rows = ref.execute("res.groups", "read", [[group_id], ["implied_ids"]])
        implied = rows[0]["implied_ids"] if rows else []
    implied_xmlids = ref.group_xmlids(implied)

    counts = {label: ref.optional_count(model, domain)
              for label, model, domain in COUNTED_MODELS}
    return build_state(admin_groups, implied_xmlids, counts, ref.installed_modules())


def fingerprint(url, databases, timeout=30.0):
    """Compute the fingerprint for every database on the reference."""
    states = {}
    for database in databases:
        ref = Reference(url, database, timeout=timeout)
        ref.authenticate()
        states[database] = fetch_state(ref)
    return {"version": 1, "databases": states}


def _list_diff(label, expected, actual):
    expected, actual = set(expected), set(actual)
    lines = []
    for item in sorted(actual - expected):
        lines.append("%s: reference now has %s (not recorded)" % (label, item))
    for item in sorted(expected - actual):
        lines.append("%s: recorded %s is gone from the reference" % (label, item))
    return lines


def _dict_diff(label, expected, actual):
    lines = []
    for key in sorted(set(actual) - set(expected)):
        lines.append("%s.%s: reference now has %r (not recorded)" % (label, key, actual[key]))
    for key in sorted(set(expected) - set(actual)):
        lines.append("%s.%s: recorded %r is gone from the reference" % (label, key, expected[key]))
    for key in sorted(set(expected) & set(actual)):
        if expected[key] != actual[key]:
            lines.append("%s.%s: expected %r, reference now %r"
                         % (label, key, expected[key], actual[key]))
    return lines


def diff_fingerprints(expected, actual):
    """Return precise human-readable differences; empty list when identical."""
    expected_dbs = expected.get("databases", {})
    actual_dbs = actual.get("databases", {})
    lines = []
    for db in sorted(set(expected_dbs) | set(actual_dbs)):
        if db not in actual_dbs:
            lines.append("%s: database no longer present on the reference" % db)
            continue
        if db not in expected_dbs:
            lines.append("%s: database present on the reference but not recorded" % db)
            continue
        want, got = expected_dbs[db], actual_dbs[db]
        lines += _list_diff("%s admin_groups" % db,
                            want.get("admin_groups", []), got.get("admin_groups", []))
        lines += _list_diff("%s base_group_user_implied_ids" % db,
                            want.get("base_group_user_implied_ids", []),
                            got.get("base_group_user_implied_ids", []))
        lines += _dict_diff("%s counts" % db,
                            want.get("counts", {}), got.get("counts", {}))
        lines += _dict_diff("%s installed_modules" % db,
                            want.get("installed_modules", {}),
                            got.get("installed_modules", {}))
    return lines


def load_file(path):
    try:
        with open(path, encoding="utf-8") as handle:
            return json.load(handle)
    except FileNotFoundError:
        return None


def save_file(path, data):
    directory = os.path.dirname(os.path.abspath(path))
    os.makedirs(directory, exist_ok=True)
    tmp = path + ".tmp"
    with open(tmp, "w", encoding="utf-8") as handle:
        json.dump(data, handle, indent=2, sort_keys=True)
        handle.write("\n")
    os.replace(tmp, path)


def _fingerprint_document(states):
    return {
        "comment": (
            "Expected state of the pinned Odoo 18 reference (REF-001). Probes may "
            "create and delete ZQ7 records on the reference but must never change "
            "its settings, groups, companies, currencies, pricelists or installed "
            "modules, and must not leave differential-test residue: the counts of "
            "the tables godo's differentials write (stock_picking, stock_move, "
            "stock_move_line, stock_valuation_layer, stock_quant, account_move, "
            "sale_order, res_partner, product_product, product_template) are pinned "
            "EXACTLY, not as a delta, so a leak fails the check with a message "
            "naming the table and both counts until the residue is purged "
            "(scripts/purge-reference-test-residue.sh) and the baseline "
            "re-recorded. Update deliberately with "
            "`scripts/odoo-reference.sh fingerprint --update`."
        ),
        "version": 1,
        "databases": states,
    }


def run_check(url, databases, path, timeout=30.0, out=sys.stdout):
    expected = load_file(path)
    if expected is None:
        out.write("missing reference fingerprint %s; record it with "
                  "`scripts/odoo-reference.sh fingerprint --update`\n" % path)
        return 1
    actual = fingerprint(url, databases, timeout=timeout)
    differences = diff_fingerprints(expected, actual)
    if not differences:
        out.write("reference fingerprint matches %s (%d database(s))\n"
                  % (path, len(databases)))
        return 0
    out.write("reference fingerprint differs from %s:\n" % path)
    for line in differences:
        out.write("  %s\n" % line)
    out.write("run `scripts/odoo-reference.sh fingerprint --update` to record a "
              "deliberate change\n")
    return 1


def run_update(url, databases, path, timeout=30.0, out=sys.stdout):
    actual = fingerprint(url, databases, timeout=timeout)
    save_file(path, _fingerprint_document(actual["databases"]))
    out.write("recorded reference fingerprint for %s to %s\n"
              % (", ".join(databases), path))
    return 0


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="command", required=True)
    for name in ("check", "update"):
        p = sub.add_parser(name)
        p.add_argument("--url", default=DEFAULT_URL)
        p.add_argument("--databases", nargs="*", default=list(DEFAULT_DATABASES))
        p.add_argument("--file", default=DEFAULT_FILE)
        p.add_argument("--timeout", type=float, default=30.0)
    args = parser.parse_args(argv)
    try:
        if args.command == "check":
            return run_check(args.url, args.databases, args.file, args.timeout)
        return run_update(args.url, args.databases, args.file, args.timeout)
    except ReferenceError as exc:
        print("reference fingerprint could not be read: %s" % exc, file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main())
