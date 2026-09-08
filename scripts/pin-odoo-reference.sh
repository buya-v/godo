#!/usr/bin/env bash
set -euo pipefail

reference_dir="${ODOO_REFERENCE_DIR:-}"
pin_file="reference/odoo-18.commit"

if [[ -z "$reference_dir" ]]; then
  echo "ODOO_REFERENCE_DIR must point to an official Odoo 18 checkout" >&2
  exit 2
fi

if [[ ! -d "$reference_dir/.git" ]]; then
  echo "not a Git checkout: $reference_dir" >&2
  exit 2
fi

remote_url="$(git -C "$reference_dir" remote get-url origin)"
case "$remote_url" in
  https://github.com/odoo/odoo.git|https://github.com/odoo/odoo|git@github.com:odoo/odoo.git)
    ;;
  *)
    echo "reference origin is not the official odoo/odoo repository: $remote_url" >&2
    exit 2
    ;;
esac

branch="$(git -C "$reference_dir" branch --show-current)"
if [[ "$branch" != "18.0" ]]; then
  echo "reference checkout must be on branch 18.0, got: $branch" >&2
  exit 2
fi

commit="$(git -C "$reference_dir" rev-parse HEAD)"
if [[ ! "$commit" =~ ^[0-9a-f]{40}$ ]]; then
  echo "could not resolve a full reference commit" >&2
  exit 2
fi

printf '%s\n' "$commit" > "$pin_file"
echo "pinned Odoo 18 reference: $commit"
