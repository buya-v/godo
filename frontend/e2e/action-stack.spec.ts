import { test, expect } from '@playwright/test';
import { execSync } from 'node:child_process';
import { login } from './helpers/auth';

/**
 * ACT-002 — client actions / action stack, exercised through the browser.
 *
 * The suite drives the action stack a user actually operates, all against
 * the res.partner model family:
 *   1. deep-linking to the generic list route (/res/partner) stays on the list
 *      view with its toolbar and data rows (a menu navigation opens kanban
 *      instead, see test 7; ACT-002);
 *   2. opening a record from that list pushes an edit form onto the stack
 *      and the URL reflects the pushed view (/res/partner/<id>/edit) while
 *      the list view is no longer rendered;
 *   3. deep-linking straight to a record URL renders the form directly
 *      without first landing on (or routing through) the list view;
 *   4. a dialog/modal action (advanced search) opens over the list and
 *      dismissing it returns to the same underlying list without losing it;
 *   5. browser Back returns to the list with its previous state intact —
 *      not merely that the URL changed: the search query that isolated a
 *      single record must still be applied and the filtered row set must
 *      still be what the user left;
 *   6. the chosen view type survives a full-page navigation and Back: switch
 *      to kanban, open a record, go Back and the kanban board is still shown
 *      (ACT-002 persists the view type in the URL and list state);
 *   7. a model action opened from the sidebar menu opens the first toggle-able
 *      mode its view_mode names — res.partner's action is kanban,list,form, so
 *      the board renders, matching the reference.
 *
 * The suite seeds uniquely-named res.partner records over the REST API
 * (admin/admin), mutates nothing shared, and removes every row it created
 * in afterAll via psql (same pattern as permissions.spec.ts / view-arch.spec.ts).
 * Tests are intentionally not serial so one honest failure (for example the
 * restore assertion in the last test) does not suppress the other results.
 */

const API_BASE = 'http://localhost:8081';
const psql = (sql: string): void => {
  execSync('docker exec -i godo-postgres psql -U godo -d godo -v ON_ERROR_STOP=1 -q', {
    input: sql,
    encoding: 'utf8',
  });
};

const todayIso = (): string => {
  const now = new Date();
  return [
    now.getFullYear(),
    String(now.getMonth() + 1).padStart(2, '0'),
    String(now.getDate()).padStart(2, '0'),
  ].join('-');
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

test.describe.configure({ timeout: 60_000 });

test.describe('ACT-002 navigation/dialog/restore action stack', () => {
  let prefix = '';
  let partnerList = '';
  let partnerRestore = '';
  let partnerListId = 0;
  let partnerRestoreId = 0;
  let saleOrder = '';
  let saleOrderId = 0;

  const modelListSearch = (page: import('@playwright/test').Page) =>
    page.locator('input[placeholder="Search... (/)"]');

  test.beforeAll(async () => {
    const token = await apiLogin();
    // Browser projects run in parallel workers that can start in the same
    // millisecond; a time-only prefix then collides, so a search finds another
    // worker's record and its afterAll deletes ours. Add the worker index and a
    // random tail so every worker seeds its own names.
    prefix = `ASTK${Date.now().toString(36)}w${process.env.TEST_WORKER_INDEX ?? '0'}${Math.random().toString(36).slice(2, 6)}`;
    partnerList = `${prefix} Alpha Record`;
    partnerRestore = `${prefix} Beta Restore Record`;
    partnerListId = await createRecord(token, 'res.partner', {
      name: partnerList,
      email: `${prefix}-alpha@e2e.local`,
      is_company: false,
      active: true,
    });
    partnerRestoreId = await createRecord(token, 'res.partner', {
      name: partnerRestore,
      email: `${prefix}-beta@e2e.local`,
      is_company: false,
      active: true,
    });
    // A sale.order whose window action offers kanban; used by the
    // view-type persistence test below.
    saleOrder = `${prefix} Sale Order`;
    saleOrderId = await createRecord(token, 'sale.order', {
      name: saleOrder,
      date_order: `${todayIso()} 09:00:00`,
    });
  });

  test.afterAll(async () => {
    if (!prefix) {
      return;
    }
    psql(`
      -- Raw SQL skips the ORM unlink that deletes a record's mail thread (MAIL-001f),
      -- so remove the followers and messages of these records first.
      DELETE FROM mail_followers WHERE (res_model = 'res.partner' AND res_id IN (SELECT id FROM res_partner WHERE name LIKE '${prefix} %')) OR (res_model = 'sale.order' AND res_id IN (SELECT id FROM sale_order WHERE name LIKE '${prefix}%'));
      DELETE FROM mail_message WHERE (model = 'res.partner' AND res_id IN (SELECT id FROM res_partner WHERE name LIKE '${prefix} %')) OR (model = 'sale.order' AND res_id IN (SELECT id FROM sale_order WHERE name LIKE '${prefix}%'));
      DELETE FROM res_partner WHERE name LIKE '${prefix} %';
      DELETE FROM sale_order WHERE name LIKE '${prefix}%';
    `);
  });

  test('deep link to the model list route renders the list view', async ({ page }) => {
    await login(page);

    // A plain deep link carries no action state, so it stays on the list view.
    // A menu navigation to the same route opens kanban instead (see the sidebar
    // test below); the reference behaves the same way.
    await page.goto('/res/partner');
    await page.waitForLoadState('networkidle');

    // The expected list view renders: title, toolbar search box, data rows.
    await expect(page.locator('h1').first()).toHaveText('Partners', { timeout: 15000 });
    await expect(modelListSearch(page)).toHaveCount(1);
    await expect(page.locator('table thead').first()).toContainText('Actions');

    const dataRows = page.locator('table tbody tr');
    await expect(dataRows.first()).toBeVisible({ timeout: 15000 });
    // The record this suite seeded is brand-new, so it must sit on the first
    // page of the list (ordered by id desc) and be reachable from here.
    await expect(dataRows.filter({ hasText: partnerList }).first()).toBeVisible();
  });

  test('opening a record from the list pushes the edit form onto the stack', async ({ page }) => {
    await login(page);
    await page.goto('/res/partner');
    await page.waitForLoadState('networkidle');

    const dataRows = page.locator('table tbody tr');
    await expect(dataRows.filter({ hasText: partnerList }).first()).toBeVisible({ timeout: 15000 });
    const listRow = dataRows.filter({ hasText: partnerList }).first();

    // The list view is on screen before the push.
    await expect(modelListSearch(page)).toHaveCount(1);

    await listRow.locator('button svg[data-testid="EditIcon"]').click();

    // The form view is pushed and the URL reflects it.
    await page.waitForURL(
      (url) => url.pathname === `/res/partner/${partnerListId}/edit`,
      { timeout: 15000 }
    );
    const nameField = page.locator('input[name="name"]');
    await expect(nameField).toHaveValue(partnerList, { timeout: 15000 });
    await expect(page.locator('h1').first()).toContainText('Edit');

    // The list view is no longer rendered beneath the form.
    await expect(modelListSearch(page)).toHaveCount(0);
    await expect(page.getByRole('button', { name: /^New$/ })).toHaveCount(0);
  });

  test('deep-linking straight to a record URL renders the form directly', async ({ page }) => {
    await login(page);
    await page.goto(`/res/partner/${partnerListId}/edit`);
    // A saved record's form keeps the chatter's live bus stream open, so the network
    // never goes idle there; wait for the page load and then for the element below.
    await page.waitForLoadState('load');

    // The deep link stays put (no redirect through a list route) ...
    await expect(page).toHaveURL(new RegExp(`/res/partner/${partnerListId}/edit$`));
    // ... and the form for that record is what renders, not a list first.
    await expect(page.locator('h1').first()).toContainText('Edit', { timeout: 15000 });
    await expect(page.locator('input[name="name"]')).toHaveValue(partnerList, { timeout: 15000 });
    await expect(modelListSearch(page)).toHaveCount(0);
  });

  test('a dialog opens over the list and dismissing it leaves the list intact', async ({ page }) => {
    await login(page);
    await page.goto('/res/partner');
    await page.waitForLoadState('networkidle');

    const dataRows = page.locator('table tbody tr');
    await expect(dataRows.first()).toBeVisible({ timeout: 15000 });
    await expect(dataRows.filter({ hasText: partnerList }).first()).toBeVisible();

    const baselineRows = await dataRows.count();

    // Open the advanced-search modal action from the list toolbar.
    await page.locator('button svg[data-testid="FilterListIcon"]').click();
    const dialog = page.getByRole('dialog');
    await expect(dialog).toBeVisible({ timeout: 15000 });
    await expect(dialog).toContainText('Advanced Search');
    await expect(dialog.getByRole('button', { name: 'Cancel' })).toBeVisible();

    // Dismiss (Escape) — the underlying list view must survive untouched.
    await page.keyboard.press('Escape');
    await expect(dialog).toHaveCount(0);
    await expect(dataRows).toHaveCount(baselineRows);
    await expect(dataRows.filter({ hasText: partnerList }).first()).toBeVisible();
    await expect(page).toHaveURL(/\/res\/partner$/);
  });

  test('browser Back restores the list and its previous filtered state', async ({ page }) => {
    // The Partners list persists its search/filter/page state in
    // sessionStorage on unmount and reads it back on mount
    // (useListStatePersistence), so browser Back restores the filtered list
    // rather than resetting to the default full page.
    await login(page);
    await page.goto('/partners');
    await page.waitForLoadState('networkidle');

    // Establish a distinctive previous list state: a search that isolates
    // exactly the one record we are about to open.
    const searchBox = page.getByPlaceholder('Search partners by name, email, or phone...');
    await expect(searchBox).toBeVisible({ timeout: 15000 });
    await searchBox.fill(partnerRestore);

    const dataRows = page.locator('table tbody tr');
    await expect(dataRows).toHaveCount(1, { timeout: 15000 });
    await expect(dataRows.first()).toContainText(partnerRestore);

    // Push the edit form for that record.
    await dataRows
      .filter({ hasText: partnerRestore })
      .first()
      .locator('button svg[data-testid="EditIcon"]')
      .click();
    await page.waitForURL(
      (url) => url.pathname === `/partners/${partnerRestoreId}/edit`,
      { timeout: 15000 }
    );
    await expect(page.locator('input[name="name"]')).toHaveValue(partnerRestore, { timeout: 15000 });

    // Browser Back: the list must come back with the search that isolated the
    // record still applied — the URL alone is not "restored state".
    await page.goBack({ waitUntil: 'domcontentloaded' });
    await page.waitForURL((url) => url.pathname === '/partners', { timeout: 15000 });
    await expect(dataRows.first()).toBeVisible({ timeout: 15000 });

    await expect(searchBox).toHaveValue(partnerRestore);
    await expect(dataRows).toHaveCount(1);
    await expect(dataRows.first()).toContainText(partnerRestore);
  });

  test('the chosen view type survives opening a record and going Back', async ({ page }) => {
    // ACT-002 regression: ModelView used to hold the view type only in
    // component state, so opening a record and returning (a full-page load)
    // remounted it and dropped the user back onto the list. The view type is
    // now carried in the URL (?view=kanban) and in the persisted list state.
    await login(page);
    await page.goto('/sale/order');
    await page.waitForLoadState('networkidle');

    const kanbanToggle = page
      .getByTestId('ViewKanbanIcon')
      .locator('xpath=ancestor::button[1]');
    await expect(kanbanToggle).toBeVisible({ timeout: 15000 });
    await kanbanToggle.click();

    // The kanban board renders and the URL records the choice ...
    await page.waitForURL(
      (url) => url.pathname === '/sale/order' && url.searchParams.get('view') === 'kanban',
      { timeout: 15000 }
    );
    await expect(kanbanToggle).toHaveAttribute('aria-pressed', 'true', { timeout: 15000 });
    const card = page.locator('.MuiCard-root', { hasText: saleOrder }).first();
    await expect(card).toBeVisible({ timeout: 15000 });

    // ... then open a record from the board (full-page navigation) ...
    await card.getByRole('button').first().click();
    await page.getByRole('menuitem', { name: 'View' }).click();
    await page.waitForURL(
      (url) => url.pathname === `/sale/order/${saleOrderId}/edit`,
      { timeout: 15000 }
    );

    // ... and Browser Back must restore the kanban board, not the list view.
    await page.goBack({ waitUntil: 'domcontentloaded' });
    await page.waitForURL(
      (url) => url.pathname === '/sale/order' && url.searchParams.get('view') === 'kanban',
      { timeout: 15000 }
    );
    await expect(page.getByTestId('ViewKanbanIcon')).toBeVisible({ timeout: 15000 });
    await expect(kanbanToggle).toHaveAttribute('aria-pressed', 'true', { timeout: 15000 });
    await expect(card).toBeVisible({ timeout: 15000 });
    // The list table is not rendered underneath the restored board.
    await expect(page.locator('table thead')).toHaveCount(0);
  });

  test('a sidebar menu action opens its first view mode (kanban)', async ({ page }) => {
    // res.partner's window action advertises view_mode kanban,list,form
    // (VIEW-003), so the reference opens the board when the menu action is
    // invoked rather than a list. godo's sidebar entry for the reference's
    // Contacts app is labelled "Partners".
    await login(page);
    await page.waitForLoadState('networkidle');

    const drawer = page.locator('.MuiDrawer-paper').first();
    await drawer.getByText('Partners', { exact: true }).first().click();
    await page.waitForURL((url) => url.pathname === '/res/partner', { timeout: 15000 });

    // The board renders, and kanban is the pressed toggle (the list is not).
    await expect(page.getByRole('heading', { name: 'Kanban Board' })).toBeVisible({ timeout: 15000 });
    const kanbanToggle = page.getByTestId('ViewKanbanIcon').locator('xpath=ancestor::button[1]');
    const listToggle = page.getByTestId('ViewListIcon').locator('xpath=ancestor::button[1]');
    await expect(kanbanToggle).toHaveAttribute('aria-pressed', 'true', { timeout: 15000 });
    await expect(listToggle).toHaveAttribute('aria-pressed', 'false');
    // The list table is not rendered underneath the board.
    await expect(page.locator('table thead')).toHaveCount(0);

    // The record this suite seeded is on the board.
    await expect(page.locator('.MuiCard-root', { hasText: partnerList }).first()).toBeVisible({ timeout: 15000 });
  });
});
