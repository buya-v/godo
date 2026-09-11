import { test, expect } from '@playwright/test';
import { execSync } from 'node:child_process';
import { login } from './helpers/auth';

/**
 * VIEW-001 — List/form/search arch semantics exercised through the browser.
 *
 * Six assertions map to the arch-driven behaviors a compatibility pass has to
 * pin down:
 *   1. a list view renders its arch-declared columns, in arch order (and only
 *      those columns — an exact header match cannot pass by rendering a
 *      superset);
 *   2. the list search narrows the data rows and a clear restores them;
 *   3. a many2one field renders as an autocomplete whose options are loaded
 *      from the related model (res.partner) via the layout relation;
 *   4. an arch one2many child area is never faked as a raw id list: the new
 *      record form renders the declared child page empty and never leaks an
 *      existing parent's children, while the rows of a seeded sale.order
 *      surface in the UI as a structured, searchable child-model list;
 *   5. the account.move form renders its arch-declared fields;
 *   6. required-field modifiers from the arch are reflected in the rendered
 *      form labels (and only those labels are marked).
 *
 * The suite seeds uniquely-named res.partner and sale.order records over the
 * REST API (admin/admin), mutates nothing shared, and removes every row it
 * created in afterAll via psql. Like permissions.spec.ts, it shares one DB
 * seed, so the tests run serially in a single worker.
 */

const API_BASE = 'http://localhost:8081';
const psql = (sql: string): void => {
  execSync('docker exec -i godo-postgres psql -U godo -d godo -v ON_ERROR_STOP=1 -q', {
    input: sql,
    encoding: 'utf8',
  });
};

async function apiLogin(): Promise<string> {
  const res = await fetch(`${API_BASE}/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ login: 'admin', password: 'admin' }),
  });
  if (!res.ok) {
    throw new Error(`auth login failed: ${res.status} ${await res.text()}`);
  }
  const body = (await res.json()) as { token: string };
  return body.token;
}

async function createRecord(token: string, model: string, data: Record<string, unknown>): Promise<number> {
  const res = await fetch(`${API_BASE}/api/v1/${model}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
    body: JSON.stringify(data),
  });
  const body = (await res.json().catch(() => ({}))) as { id?: number };
  if (!res.ok || !body.id) {
    throw new Error(`create ${model} failed: ${res.status} ${JSON.stringify(body)}`);
  }
  return body.id;
}

test.describe.configure({ mode: 'serial', timeout: 60_000 });

test.describe('VIEW-001 view/form arch semantics', () => {
  let prefix = '';
  let orderA = '';
  let orderB = '';
  let lineName = '';
  let partnerDecoy = '';
  let partnerTarget = '';

  const listHeaders = (page: import('@playwright/test').Page) =>
    page.locator('table').first().locator('thead th');

  const normalizeLabel = (text: string): string => text.replace(/\s+/g, '');

  const listSearch = (page: import('@playwright/test').Page) =>
    page.locator('input[placeholder="Search... (/)"]');

  test.beforeAll(async () => {
    const token = await apiLogin();
    prefix = `VA${Date.now().toString(36)}`;

    partnerDecoy = `${prefix} Auto ${prefix} Decoy`;
    partnerTarget = `${prefix} Auto ${prefix} Target`;
    await createRecord(token, 'res.partner', {
      name: partnerDecoy,
      email: `${prefix}-decoy@e2e.local`,
      is_company: false,
    });
    await createRecord(token, 'res.partner', {
      name: partnerTarget,
      email: `${prefix}-target@e2e.local`,
      is_company: false,
    });

    orderA = `${prefix} Order A`;
    orderB = `${prefix} Order B`;
    const orderAId = await createRecord(token, 'sale.order', { name: orderA });
    await createRecord(token, 'sale.order', { name: orderB });

    // Seed one child line under orderA here so the child-model list assertion
    // below has a deterministic row instead of depending on leftover dev data.
    lineName = `${prefix} Line`;
    await createRecord(token, 'sale.order.line', {
      order_id: orderAId,
      name: lineName,
      product_uom_qty: 2,
      price_unit: 5,
      discount: 0,
      price_subtotal: 10,
      price_total: 10,
    });
  });

  test.afterAll(async () => {
    if (!prefix) {
      return;
    }
    psql(`
      DELETE FROM sale_order_line WHERE name LIKE '${prefix}%';
      DELETE FROM res_partner WHERE name LIKE '${prefix} %';
      DELETE FROM sale_order WHERE name LIKE '${prefix} %';
    `);
  });

  test('list view renders its arch-declared columns, in arch order', async ({ page }) => {
    await login(page);
    await page.goto('/sale/order');
    await page.waitForLoadState('networkidle');
    await expect(page.locator('table tbody tr').first()).toBeVisible({ timeout: 15000 });

    // sale.order list arch-declared columns, in arch order. The labels come
    // from the arch (Odoo render semantics), not from the field names.
    const headers = (await listHeaders(page).allTextContents()).map((t) => t.trim());
    expect(headers).toEqual([
      'Order Reference',
      'Customer',
      'Order Date',
      'Salesperson',
      'Total',
      'Status',
      'Actions',
    ]);
    // The generic toolbar carries exactly one model search box.
    await expect(listSearch(page)).toHaveCount(1);
  });

  test('search view filters the list and clearing restores the rows', async ({ page }) => {
    await login(page);
    await page.goto('/sale/order');
    await page.waitForLoadState('networkidle');

    const dataRows = page.locator('table tbody tr');
    const tableBody = page.locator('table tbody');
    await expect(tableBody.getByText(orderA).first()).toBeVisible({ timeout: 15000 });
    await expect(tableBody.getByText(orderB).first()).toBeVisible();

    const baseline = await dataRows.count();
    expect(baseline).toBeGreaterThanOrEqual(2);

    const searchBox = listSearch(page);
    await searchBox.fill(orderA);

    // Only the order whose name matches the query remains.
    await expect(dataRows).toHaveCount(1, { timeout: 15000 });
    const row = dataRows.first();
    await expect(row).toContainText(orderA);
    await expect(row).not.toContainText('No records found');
    await expect(tableBody.getByText(orderB)).toHaveCount(0);

    // Clearing the search restores the full row set.
    await searchBox.fill('');
    await expect(dataRows).toHaveCount(baseline, { timeout: 15000 });
    await expect(tableBody.getByText(orderA).first()).toBeVisible();
    await expect(tableBody.getByText(orderB).first()).toBeVisible();
  });

  test('many2one renders as an autocomplete loaded from the related model', async ({ page }) => {
    await login(page);
    await page.goto('/account/move/new');
    await page.waitForLoadState('networkidle');

    // partner_id is a layout many2one with relation res.partner. Typing a
    // partner name filters the option list down to the matching res.partner
    // record (seeded above) rather than a flat id list.
    const partner = page.getByRole('combobox', { name: 'Partner' });
    await expect(partner).toBeVisible({ timeout: 15000 });
    await partner.fill(partnerDecoy);

    const option = page.getByRole('option', { name: partnerDecoy, exact: true });
    await expect(option).toBeVisible({ timeout: 15000 });
    // Presence and absence: the decoy is the only matching option — the
    // similarly-named target partner must not leak in.
    await expect(page.locator('[role="option"]')).toHaveCount(1);
    await expect(page.locator('[role="option"]')).toHaveText([partnerDecoy]);

    await option.click();
    await expect(partner).toHaveValue(partnerDecoy);
    await expect(page.locator('[role="option"]')).toHaveCount(0);
  });

  test('one2many child area is never a raw id list (create form + child rows of a seeded order)', async ({ page }) => {
    // The sale.order form arch declares its one2many (order_lines) on a
    // notebook page. On the create form that editor starts empty for the
    // unsaved record and must not fabricate rows or leak an existing
    // parent's children as a raw id list.
    await login(page);
    await page.goto('/sale/order/new');
    await page.waitForLoadState('networkidle');
    await expect(page.locator('h1')).toHaveText('New Sales Order', { timeout: 15000 });
    await expect(page.getByRole('tab')).toHaveText(['Order Lines', 'Other Info']);
    await expect(page.locator('[role="tabpanel"]')).toHaveCount(2);
    await expect(page.locator('[role="tabpanel"] table tbody tr')).toHaveCount(0);
    await expect(page.getByText(lineName)).toHaveCount(0);
    await expect(page.getByText(partnerDecoy)).toHaveCount(0);

    // The seeded orderA has one child sale_order_line (lineName). Its child
    // rows surface in the UI through the child-model list as a structured,
    // searchable row set — not as a concatenated id list.
    await page.goto('/sale/order/line');
    await page.waitForLoadState('networkidle');
    const headers = (await listHeaders(page).allTextContents()).map((t) => t.trim());
    // Headers are the seeded sale.order.line list arch
    // (backend/modules/sales/data/views.xml) resolved against the model's field
    // metadata, in arch order. The previous derived-from-record-keys set
    // (Order Id / Product Id / Price Unit / ...) was the defect.
    expect(headers).toEqual([
      'Sequence',
      'Order Reference',
      'Product',
      'Description',
      'Quantity',
      'Unit Price',
      'Discount (%)',
      'Subtotal',
      'Total',
      'Actions',
    ]);

    const dataRows = page.locator('table tbody tr');
    const searchBox = listSearch(page);
    await searchBox.fill(lineName);
    await expect(dataRows).toHaveCount(1, { timeout: 15000 });
    const row = dataRows.first();
    await expect(row).toContainText(lineName);
    await expect(row).not.toContainText('No records found');
    await expect(row).toContainText('2'); // quantity of the seeded child line
  });

  test('account.move form renders its arch-declared fields', async ({ page }) => {
    await login(page);
    await page.goto('/account/move/new');
    await page.waitForLoadState('networkidle');
    await expect(page.locator('h1')).toHaveText('New Journal Entry', { timeout: 15000 });

    // The arch-declared one2many lives on a notebook page.
    await expect(page.getByRole('tab')).toHaveText(['Journal Items']);
    await expect(page.getByRole('tabpanel')).toHaveCount(1);

    // All arch-declared sheet fields render, in arch order. Labels of
    // required fields carry the rendered required marker (a doubled '*').
    const labels = (await page.locator('label').allTextContents()).map(normalizeLabel);
    expect(labels).toEqual([
      'Status',
      'Number**',
      'Date**',
      'Journal**',
      'Reference',
      'Partner',
      'Company',
      'Total',
    ]);
  });

  test('required-field modifiers from the arch are reflected in the rendered form', async ({ page }) => {
    await login(page);
    await page.goto('/account/move/new');
    await page.waitForLoadState('networkidle');

    const byLabel = new Map<string, string>();
    for (const el of await page.locator('label').all()) {
      const label = normalizeLabel((await el.textContent()) || '');
      const target = label.replace(/\*+$/, '');
      if (target) {
        byLabel.set(target, label);
      }
    }

    // Arch-declared required fields render the marker; presence and absence
    // both matter so a regression cannot pass by marking everything.
    for (const required of ['Number', 'Date', 'Journal']) {
      expect(byLabel.get(required)).toMatch(/\*\*$/);
    }
    for (const optional of ['Reference', 'Partner', 'Company', 'Total']) {
      expect(byLabel.get(optional)).not.toMatch(/\*\*$/);
    }
  });
});
