#!/usr/bin/env bash
set -euo pipefail

reference_dir="${ODOO_REFERENCE_DIR:-}"
pin_file="reference/odoo-18.commit"

if [[ ! -s "$pin_file" ]]; then
  echo "missing Odoo reference pin: $pin_file" >&2
  exit 1
fi

if [[ -z "$reference_dir" || ! -d "$reference_dir/.git" ]]; then
  echo "ODOO_REFERENCE_DIR must point to the pinned Odoo checkout" >&2
  exit 1
fi

expected="$(tr -d '[:space:]' < "$pin_file")"
actual="$(git -C "$reference_dir" rev-parse HEAD)"

if [[ "$actual" != "$expected" ]]; then
  echo "Odoo reference mismatch: expected $expected, got $actual" >&2
  exit 1
fi

echo "verified Odoo reference: $actual"
