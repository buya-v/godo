import { test, expect } from '@playwright/test';
import { execSync } from 'node:child_process';
import { login } from './helpers/auth';

/**
 * WEB-002 — Relational widgets / onchange behavior in the browser.
 *
 * Six assertions map to the server-style semantics a relational-widget pass
 * has to pin down:
 *   1. a many2one widget loads its options from the related model and commits
 *      a value to the stored record. A similarly-named DECOY record proves the
 *      option list is actually filtered (the decoy must not leak when the
 *      target's full name is typed), and the persisted sale.order row is
 *      re-read from Postgres to prove the committed many2one value landed.
 *   2. a create form populates server-style defaults (res.partner default_get
 *      now returns {"active": true, "is_company": false}) and the created row
 *      persists those defaults.
 *   3. editing a field dispatches a server onchange RPC. FormView sends the
 *      in-flight values, the edited field and a fields_spec over JSON-RPC and
 *      applies the returned value map; this test observes the dispatch, and
 *      FormView.test.tsx covers applying the answer with a mocked API.
 *   4. an arch-backed form (res.users, now declaring login + email) edits a
 *      field whose real server onchange returns a value, and that value lands
 *      in another visible input -- the apply half of the contract in a browser.
 *   5. discard/cancel on an edit form abandons the pending edit; the stored
 *      record is re-read from Postgres, not just trusted from the form.
 *   6. a one2many/x2many child area renders structured rows rather than a raw
 *      id list: the seeded order has exactly one sale_order_line and that child
 *      row surfaces as a structured, single searchable row.
 *
 * Like view-arch.spec.ts / permissions.spec.ts, the suite seeds uniquely-named
 * records over the REST API, mutates nothing shared, and removes every row it
 * created in afterAll via psql. Tests run serially in a single worker.
 */

const API_BASE = 'http://localhost:8081';

const psql = (sql: string): void => {
  execSync('docker exec -i godo-postgres psql -U godo -d godo -v ON_ERROR_STOP=1 -q', {
    input: sql,
    encoding: 'utf8',
  });
};

const psqlQuery = (sql: string): string => {
  return execSync('docker exec -i godo-postgres psql -U godo -d godo -tA -v ON_ERROR_STOP=1', {
    input: sql,
    encoding: 'utf8',
  }).trim();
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

const listSearch = (page: import('@playwright/test').Page) =>
  page.locator('input[placeholder="Search... (/)"]');

test.describe.configure({ mode: 'serial', timeout: 60_000 });

test.describe('WEB-002 relational widgets/onchange', () => {
  let prefix = '';
  let partnerTarget = '';
  let partnerDecoy = '';
  let orderName = '';
  let orderEditName = '';
  let orderEditId = -1;
  let lineName = '';

  test.beforeAll(async () => {
    const token = await apiLogin();
    // Browser projects run in parallel workers that can start in the same
    // millisecond; a time-only prefix then collides across workers. Add the
    // worker index and a random tail so every worker seeds its own names.
    prefix = `RW${Date.now().toString(36)}w${process.env.TEST_WORKER_INDEX ?? '0'}${Math.random().toString(36).slice(2, 6)}`;

    partnerDecoy = `${prefix} Client Decoy`;
    partnerTarget = `${prefix} Client Target`;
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

    // A stored sale.order used only by the discard test; it is re-read from
    // Postgres after Cancel to prove the abandoned edit never landed.
    orderEditName = `${prefix} Edit Me`;
    orderEditId = await createRecord(token, 'sale.order', { name: orderEditName });

    // One deterministic child line so the child-model list assertion below does
    // not depend on leftover dev data.
    lineName = `${prefix} Line`;
    await createRecord(token, 'sale.order.line', {
      order_id: orderEditId,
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
      -- Raw SQL skips the ORM unlink that deletes a record's mail thread (MAIL-001f),
      -- so remove the followers and messages of these records first.
      DELETE FROM mail_followers WHERE (res_model = 'res.partner' AND res_id IN (SELECT id FROM res_partner WHERE name LIKE '${prefix}%')) OR (res_model = 'sale.order' AND res_id IN (SELECT id FROM sale_order WHERE name LIKE '${prefix}%'));
      DELETE FROM mail_message WHERE (model = 'res.partner' AND res_id IN (SELECT id FROM res_partner WHERE name LIKE '${prefix}%')) OR (model = 'sale.order' AND res_id IN (SELECT id FROM sale_order WHERE name LIKE '${prefix}%'));
      DELETE FROM sale_order_line WHERE name LIKE '${prefix}%';
      DELETE FROM sale_order WHERE name LIKE '${prefix}%';
      DELETE FROM res_partner WHERE name LIKE '${prefix}%';
    `);
  });

  test('many2one loads related-model options, filters a decoy, and commits the value', async ({ page }) => {
    await login(page);
    await page.goto('/sale/order/new');
    await page.waitForLoadState('networkidle');
    await expect(page.locator('h1')).toHaveText('New Sales Order', { timeout: 15000 });

    orderName = `${prefix} Order One`;

    const nameField = page.getByLabel(/order reference/i).first();
    await expect(nameField).toBeVisible({ timeout: 5000 });
    await nameField.fill(orderName);

    // sale.order's partner_id many2one renders as an MUI autocomplete whose
    // accessible name is "Customer". Typing the target's full name filters the
    // related res.partner rows: the similarly-named decoy must not appear, and
    // exactly one option (the target) is offered, proving the widget queries
    // and filters rather than listing every res.partner row.
    const customer = page.getByRole('combobox', { name: /customer/i });
    await expect(customer).toBeVisible({ timeout: 5000 });
    await customer.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    await customer.click();
    await customer.fill(partnerTarget);

    const option = page.getByRole('option', { name: partnerTarget, exact: true });
    await expect(option).toBeVisible({ timeout: 15000 });
    await expect(page.locator('[role="option"]')).toHaveCount(1);
    await expect(page.getByRole('option', { name: partnerDecoy, exact: true })).toHaveCount(0);

    await option.click();
    await expect(customer).toHaveValue(partnerTarget);

    await page.getByRole('button', { name: /^save$/i }).click();
    await page.waitForURL(/\/sale\/order$/, { timeout: 15000 });
    await expect(page.getByText(orderName).first()).toBeVisible({ timeout: 5000 });

    // The committed many2one value landed in the stored record: re-read the
    // sale_order row (matched by our unique name) and confirm its partner_id
    // points at the res.partner record we selected.
    const stored = psqlQuery(
      `SELECT p.name FROM sale_order so JOIN res_partner p ON p.id = so.partner_id ` +
        `WHERE so.name = '${orderName}' ORDER BY so.id DESC LIMIT 1;`,
    );
    expect(stored).toBe(partnerTarget);
  });

  test('create form populates res.partner defaults and persists them', async ({ page }) => {
    await login(page);
    await page.goto('/partners/new');
    await page.waitForLoadState('networkidle');

    const nameField = page.locator('input[name="name"]');
    await expect(nameField).toBeVisible({ timeout: 15000 });

    // res.partner default_get returns {"active": true, "is_company": false};
    // the create form must render those server-style defaults (Is Company off,
    // Active on) and save them without any manual toggling.
    const isCompany = page.getByRole('checkbox', { name: /is company/i });
    const active = page.getByRole('checkbox', { name: /active/i });
    await expect(isCompany).toBeVisible();
    await expect(isCompany).not.toBeChecked();
    await expect(active).toBeVisible();
    await expect(active).toBeChecked();

    const partnerName = `${prefix} Defaults`;
    const email = `${prefix}-defaults@e2e.local`;
    await nameField.fill(partnerName);
    await page.locator('input[name="email"]').fill(email);

    await page.getByRole('button', { name: /^create$/i }).click();
    await page.waitForURL(/\/partners$/, { timeout: 15000 });

    // Re-open the stored record through the edit route and confirm the
    // defaults round-tripped: the name is present and the boolean switches
    // still show the server-style defaults (no manual toggling happened).
    const createdId = psqlQuery(
      `SELECT id FROM res_partner WHERE email = '${email}' ORDER BY id DESC LIMIT 1;`,
    );
    await page.goto(`/partners/${createdId}/edit`);
    await page.waitForLoadState('networkidle');
    await expect(page.locator('input[name="name"]')).toHaveValue(partnerName, { timeout: 15000 });
    await expect(page.getByRole('checkbox', { name: /is company/i })).not.toBeChecked();
    await expect(page.getByRole('checkbox', { name: /active/i })).toBeChecked();

    // Persisted booleans match the defaults shown on the form.
    const stored = psqlQuery(
      `SELECT active::text || ',' || is_company::text FROM res_partner ` +
        `WHERE email = '${email}' ORDER BY id DESC LIMIT 1;`,
    );
    expect(stored).toBe('true,false');
  });

  // Asserts the dispatch half of the onchange contract: a field edit sends an
  // onchange RPC. The returned value map landing in a form is covered at the
  // component level by FormView.test.tsx with a mocked API, and end-to-end by
  // the arch-backed res.users test below.
  test('editing a field dispatches a server onchange RPC', async ({ page }) => {
    await login(page);
    await page.goto('/sale/order/new');
    await page.waitForLoadState('networkidle');
    await expect(page.locator('h1')).toHaveText('New Sales Order', { timeout: 15000 });

    // A field edit must dispatch a server onchange over JSON-RPC so the
    // returned {value, domain, warning} envelope can be applied to the form.
    // Listen for the RPC before editing, then edit the many2one partner_id.
    const onchangeSeen = page
      .waitForRequest(
        (req) => {
          const body = req.postData() ?? '';
          return req.url().includes('/jsonrpc') && body.includes('onchange');
        },
        { timeout: 2500 },
      )
      .catch(() => null);

    const customer = page.getByRole('combobox', { name: /customer/i });
    await expect(customer).toBeVisible({ timeout: 5000 });
    await customer.click();
    await customer.fill(partnerTarget);
    await page.getByRole('option', { name: partnerTarget, exact: true }).click();

    // FormView dispatches onchange when a many2one pick commits (WEB-002), so
    // the request must be observed. This was pinned with test.fail() while the
    // wiring was missing; the marker turned red when it landed and was removed.
    expect(await onchangeSeen).not.toBeNull();
  });

  // The dispatch test above only observes the RPC. This one proves the other
  // half of the contract end-to-end: an arch-backed form edits a field whose
  // real server onchange returns a value that lands in another visible input.
  // res.users now carries a form arch (login + email); res.users' server
  // on_change_login fills email from an email-shaped login. Before the arch
  // existed the generic form rendered no fields for res.users, so no browser
  // path could show a server answer arriving.
  test('server onchange value lands in another field on an arch-backed form', async ({ page }) => {
    await login(page);
    await page.goto('/res/users/new');
    await page.waitForLoadState('networkidle');

    const loginField = page.locator('input[name="login"]');
    await expect(loginField).toBeVisible({ timeout: 15000 });

    // A free-text input dispatches on commit (blur), not per keystroke, so the
    // onchange is sent only after the field loses focus.
    const loginValue = `${prefix}-onchange@e2e.local`;
    await loginField.fill(loginValue);
    await loginField.blur();

    // The server's onchange answer must land in the email input.
    await expect(page.locator('input[name="email"]')).toHaveValue(loginValue, { timeout: 15000 });
  });

  test('discard/cancel abandons pending edits and leaves the stored record unchanged', async ({ page }) => {
    await login(page);
    await page.goto(`/sale/order/${orderEditId}/edit`);
    // A saved record's form keeps the chatter's live bus stream open, so the network
    // never goes idle there; wait for the page load and then for the element below.
    await page.waitForLoadState('load');

    const nameField = page.locator('input[name="name"]');
    await expect(nameField).toBeVisible({ timeout: 15000 });
    await expect(nameField).toHaveValue(orderEditName);

    // Edit the name to something that must never reach the database.
    await nameField.fill(`${orderEditName} EDITED`);

    await page.getByRole('button', { name: /^cancel$/i }).click();
    await page.waitForURL(/\/sale\/order$/, { timeout: 15000 });

    // Ground truth is the stored record, not what the form shows.
    const stored = psqlQuery(`SELECT name FROM sale_order WHERE id = ${orderEditId};`);
    expect(stored).toBe(orderEditName);
  });

  test('one2many/x2many child area renders structured rows, not a raw id list', async ({ page }) => {
    await login(page);
    await page.goto('/sale/order/line');
    await page.waitForLoadState('networkidle');

    // The child-model list renders structured columns (product, quantity,
    // prices) rather than surfacing parent children as a concatenated id list.
    const headers = (await page
      .locator('table')
      .first()
      .locator('thead th')
      .allTextContents()
    ).map((t) => t.trim());
    // Headers are the seeded sale.order.line list arch resolved against the
    // model's field metadata, in arch order; the derived-from-record-keys set
    // that used to appear here was the defect.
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

    // The seeded order has exactly one child sale_order_line: the filtered list
    // shows a single structured row, and it carries that line's quantity as its
    // own cell value.
    const dataRows = page.locator('table tbody tr');
    await listSearch(page).fill(lineName);
    await expect(dataRows).toHaveCount(1, { timeout: 15000 });
    const row = dataRows.first();
    await expect(row).toContainText(lineName);
    await expect(row).not.toContainText('No records found');
    await expect(row).toContainText('2'); // quantity of the seeded single child line
  });
});
