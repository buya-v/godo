import { test, expect, type Page } from '@playwright/test';
import { execSync } from 'node:child_process';
import { login } from './helpers/auth';

/**
 * VIEW-003 — calendar, graph and pivot arches opened through the browser.
 *
 * The pinned Odoo 18 reference defines calendar, graph and pivot arches for
 * sale.order and crm.lead, and godo's window actions now advertise those modes
 * (modules/sales/data/actions.xml, modules/crm/data/views.xml). This suite
 * opens each new view on the two models and pins the parts the arch controls:
 *
 *   - the calendar is driven by the arch's `date_start`: the search_read it
 *     issues filters on the model's own date field (sale.order -> date_order,
 *     crm.lead -> date_deadline), not a guessed "date" column, and the month
 *     grid renders;
 *   - the graph view opens and renders its chart controls;
 *   - the pivot view opens and renders its (currently field-selection) body.
 *
 * GraphView and PivotView do not yet read the arch fields (a recorded
 * limitation of the frontend), so this suite can only pin that they open; the
 * arch field sets are pinned against the reference by
 * internal/compatdiff/view_arch_*_differential_test.go.
 *
 * The suite seeds uniquely-named sale.order and crm.lead rows through the REST
 * API (admin/admin) and removes every row it created in afterAll via psql. One
 * DB is shared with the other specs, so the tests run serially in a single
 * worker and every assertion is scoped to this worker's unique prefix.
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

async function createRecord(
  token: string,
  model: string,
  data: Record<string, unknown>,
): Promise<void> {
  const res = await fetch(`${API_BASE}/api/v1/${model}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
    body: JSON.stringify(data),
  });
  if (!res.ok) {
    throw new Error(`create ${model} failed: ${res.status} ${await res.text()}`);
  }
}

const todayIso = (): string => {
  const now = new Date();
  return [
    now.getFullYear(),
    String(now.getMonth() + 1).padStart(2, '0'),
    String(now.getDate()).padStart(2, '0'),
  ].join('-');
};

/** True when a search_read request's domain filters on the given date field. */
const searchReadOn = (req: import('@playwright/test').Request, urlPart: string, dateField: string): boolean => {
  if (req.method() !== 'POST' || !req.url().includes(urlPart)) {
    return false;
  }
  try {
    const body = JSON.parse(req.postData() || '{}') as { domain?: unknown };
    return JSON.stringify(body.domain ?? []).includes(dateField);
  } catch {
    return false;
  }
};

const toggleView = (page: Page, iconTestId: string) =>
  page.locator(`button:has([data-testid="${iconTestId}"])`).first();

test.describe.configure({ mode: 'serial', timeout: 60_000 });

test.describe('VIEW-003 calendar, graph and pivot views', () => {
  let prefix = '';
  let saleOrder = '';
  let crmLead = '';

  test.beforeAll(async () => {
    const token = await apiLogin();
    prefix = `V3${Date.now().toString(36)}${Math.random().toString(36).slice(2, 7)}`;
    const today = todayIso();

    saleOrder = `${prefix} Sale Order`;
    await createRecord(token, 'sale.order', {
      name: saleOrder,
      date_order: `${today} 09:00:00`,
    });

    crmLead = `${prefix} Lead`;
    await createRecord(token, 'crm.lead', { name: crmLead, date_deadline: today });
  });

  test.afterAll(async () => {
    if (!prefix) {
      return;
    }
    psql(`
      DELETE FROM sale_order WHERE name LIKE '${prefix}%';
      DELETE FROM crm_lead WHERE name LIKE '${prefix}%';
    `);
  });

  test('sale.order calendar renders and filters on the arch date field', async ({ page }) => {
    await login(page);
    await page.goto('/sale/order');
    await page.waitForLoadState('networkidle');

    // Arm the wait before the click so the calendar's own load cannot be missed.
    const calendarLoad = page.waitForRequest(
      (req) => searchReadOn(req, '/sale.order/search_read', 'date_order'),
      { timeout: 15000 },
    );
    await toggleView(page, 'CalendarMonthIcon').click();
    const request = await calendarLoad;

    // The arch's date_start (date_order) drove the search domain; the view
    // did not fall back to a guessed "date" field.
    const body = JSON.parse(request.postData() || '{}') as { domain?: unknown[] };
    expect(JSON.stringify(body.domain ?? [])).toContain('date_order');

    // The month grid rendered (weekday headers plus day cells).
    await expect(page.getByText('Sun', { exact: true })).toBeVisible({ timeout: 15000 });
    await expect(page.getByText('Mon', { exact: true })).toBeVisible();
    await expect(page.getByText('Sat', { exact: true })).toBeVisible();
  });

  test('sale.order graph view opens', async ({ page }) => {
    await login(page);
    await page.goto('/sale/order');
    await page.waitForLoadState('networkidle');

    await toggleView(page, 'BarChartIcon').click();
    await expect(page.getByRole('heading', { name: 'Graph View' })).toBeVisible({ timeout: 15000 });
    await expect(page.getByText('Chart Type').first()).toBeVisible();
    // The seeded order makes the graph body reachable (not the error state).
    await expect(page.getByText('Total Records')).toBeVisible({ timeout: 15000 });
  });

  test('sale.order pivot view opens', async ({ page }) => {
    await login(page);
    await page.goto('/sale/order');
    await page.waitForLoadState('networkidle');

    await toggleView(page, 'TableChartIcon').click();
    await expect(
      page.getByText('Select row fields, column fields, and measures to generate pivot table'),
    ).toBeVisible({ timeout: 15000 });
  });

  test('crm.lead calendar renders and filters on the arch date field', async ({ page }) => {
    await login(page);
    await page.goto('/crm/lead');
    await page.waitForLoadState('networkidle');

    const calendarLoad = page.waitForRequest(
      (req) => searchReadOn(req, '/crm.lead/search_read', 'date_deadline'),
      { timeout: 15000 },
    );
    await toggleView(page, 'CalendarMonthIcon').click();
    const request = await calendarLoad;

    const body = JSON.parse(request.postData() || '{}') as { domain?: unknown[] };
    expect(JSON.stringify(body.domain ?? [])).toContain('date_deadline');

    await expect(page.getByText('Sun', { exact: true })).toBeVisible({ timeout: 15000 });
    await expect(page.getByText('Sat', { exact: true })).toBeVisible();
  });

  test('crm.lead graph view opens', async ({ page }) => {
    await login(page);
    await page.goto('/crm/lead');
    await page.waitForLoadState('networkidle');

    await toggleView(page, 'BarChartIcon').click();
    await expect(page.getByRole('heading', { name: 'Graph View' })).toBeVisible({ timeout: 15000 });
    await expect(page.getByText('Total Records')).toBeVisible({ timeout: 15000 });
  });

  test('crm.lead pivot view opens', async ({ page }) => {
    await login(page);
    await page.goto('/crm/lead');
    await page.waitForLoadState('networkidle');

    await toggleView(page, 'TableChartIcon').click();
    await expect(
      page.getByText('Select row fields, column fields, and measures to generate pivot table'),
    ).toBeVisible({ timeout: 15000 });
  });
});
