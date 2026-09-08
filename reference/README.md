# Compatibility references

Reference application source and databases are not committed to godo.

For Odoo differential testing:

1. Check out the official `odoo/odoo` repository at branch `18.0`.
2. Pin the checkout to the exact commit selected for the compatibility release.
3. Set `ODOO_REFERENCE_DIR` to that checkout.
4. Run `scripts/pin-odoo-reference.sh`.
5. Commit the generated `reference/odoo-18.commit`.

Differential certification must reject a missing pin or a checkout whose `HEAD` differs from the recorded commit.
