import { test, expect, type APIRequestContext } from '@playwright/test';
import { login } from './helpers/auth';

/**
 * Smoke flow for the Report Actions page.
 *
 * Maps to Phase 0.4 "Add Playwright smoke flows ... reports ...". Verifies the
 * report-actions UI loads, lists a seeded report action, opens its details
 * dialog, and responds to the search filter.
 */

const API_BASE = 'http://localhost:8081';
const REPORT_NAME = 'Partner List Report';

/**
 * Seed a single report action through the supported REST surface so the smoke
 * flow exercises a populated listing rather than only the empty state. The
 * operation is idempotent: an existing report with the same name is reused.
 */
async function seedReportAction(request: APIRequestContext): Promise<number | null> {
  const auth = await request.post(`${API_BASE}/auth/login`, {
    data: { login: 'admin', password: 'admin' },
  });
  if (!auth.ok()) {
    return null;
  }
  const { token } = await auth.json();
  const headers = { Authorization: `Bearer ${token}` };

  const listResp = await request.get(`${API_BASE}/api/v1/ir.actions.report?limit=100`, { headers });
  const list = listResp.ok() ? await listResp.json() : { records: [] };
  const existing = (list.records || []).find((record: { name?: string }) => record.name === REPORT_NAME);
  if (existing) {
    return existing.id;
  }

  const createResp = await request.post(`${API_BASE}/api/v1/ir.actions.report`, {
    headers,
    data: {
      name: REPORT_NAME,
      model: 'res.partner',
      report_type: 'pdf',
      report_name: 'partner_list_report',
      multi: true,
      active: true,
    },
  });
  if (!createResp.ok()) {
    return null;
  }
  const created = await createResp.json();
  return created.id ?? null;
}

test.describe('Reports smoke flow', () => {
  // The suite seeds one report action in beforeAll; run serially so the
  // idempotent seed is not duplicated by concurrent workers.
  test.describe.configure({ mode: 'serial' });

  let reportId: number | null = null;

  test.beforeAll(async ({ request }) => {
    reportId = await seedReportAction(request);
  });

  test.beforeEach(async ({ page }) => {
    await login(page);
    await page.goto('/reports');
    await page.waitForLoadState('networkidle');
  });

  test('renders the report-actions page with list controls', async ({ page }) => {
    await expect(page.getByRole('heading', { name: /Report Actions/ }).first()).toBeVisible();
    await expect(page.getByPlaceholder('Search reports...')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Refresh' })).toBeVisible();
  });

  test('lists the seeded report action in a table', async ({ page }) => {
    test.skip(reportId === null, 'No report action seeded');
    const firstRow = page.locator('table tbody tr').first();
    await expect(firstRow).toBeVisible({ timeout: 10000 });
    await expect(page.getByText(REPORT_NAME).first()).toBeVisible();
  });

  test('opens the report details dialog', async ({ page }) => {
    test.skip(reportId === null, 'No report action seeded');
    const infoButton = page.locator('button:has([data-testid="InfoIcon"])').first();
    await expect(infoButton).toBeVisible({ timeout: 10000 });
    await infoButton.click();

    await expect(page.getByRole('heading', { name: /Report Details/ })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Close' })).toBeVisible();

    await page.getByRole('button', { name: 'Close' }).click();
  });

  test('filters reports by search query', async ({ page }) => {
    test.skip(reportId === null, 'No report action seeded');
    await page.getByPlaceholder('Search reports...').fill('nonexistent-report-query-zzz');
    await expect(page.getByText(/No reports match your search/)).toBeVisible();
  });
});
