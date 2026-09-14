import { test, expect, type Page } from '@playwright/test';
import { login } from './helpers/auth';

/**
 * VIEW-003 -- the stock.picking calendar and the project.task graph and pivot
 * views opened through the browser. The inventory and project window actions
 * now advertise these modes (modules/inventory/data/actions.xml,
 * modules/project/data/actions.xml). The calendar is driven by its arch's
 * date_start (scheduled_date); GraphView and PivotView do not read their arch
 * fields yet, so those tests pin only that the views open. The kanban view is
 * not covered here: godo's KanbanView does not read the arch, and its toggle
 * already existed for every model. Read-only: no records are created.
 */

const toggleView = (page: Page, icon: string) =>
  page.getByTestId(icon).locator('xpath=ancestor::button[1]');

test.describe.configure({ mode: 'serial', timeout: 60_000 });

test.describe('VIEW-003 stock.picking and project.task views', () => {
  test('stock.picking calendar renders on its scheduled_date', async ({ page }) => {
    await login(page);
    await page.goto('/stock/picking');
    await page.waitForLoadState('networkidle');
    const calendarLoad = page.waitForRequest(
      (req) => req.url().includes('/stock.picking/search_read') && (req.postData() || '').includes('scheduled_date'),
      { timeout: 15000 },
    );
    await toggleView(page, 'CalendarMonthIcon').click();
    await calendarLoad;
    await expect(page.getByText('Sun', { exact: true })).toBeVisible({ timeout: 15000 });
    await expect(page.getByText('Sat', { exact: true })).toBeVisible();
  });

  test('project.task graph view opens', async ({ page }) => {
    await login(page);
    await page.goto('/project/task');
    await page.waitForLoadState('networkidle');
    await toggleView(page, 'BarChartIcon').click();
    await expect(page.getByRole('heading', { name: 'Graph View' })).toBeVisible({ timeout: 15000 });
  });

  test('project.task pivot view opens', async ({ page }) => {
    await login(page);
    await page.goto('/project/task');
    await page.waitForLoadState('networkidle');
    await toggleView(page, 'TableChartIcon').click();
    await expect(
      page.getByText('Select row fields, column fields, and measures to generate pivot table'),
    ).toBeVisible({ timeout: 15000 });
  });
});
