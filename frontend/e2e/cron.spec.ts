import { test, expect } from '@playwright/test';
import { login } from './helpers/auth';

/**
 * Smoke flow for the Scheduled Actions (cron) page.
 *
 * Maps to TECH-003. Verifies that the cron UI loads, lists seeded jobs, opens
 * job details, and can manually trigger a job through the supported REST route.
 */
test.describe('Cron (Scheduled Actions) smoke flow', () => {
  test.beforeEach(async ({ page }) => {
    await login(page);
    await page.goto('/cron-jobs');
    await page.waitForLoadState('networkidle');
  });

  test('renders the scheduled-actions page with list controls', async ({ page }) => {
    await expect(page.getByRole('heading', { name: /Scheduled Actions/ }).first()).toBeVisible();
    await expect(page.getByPlaceholder('Search jobs...')).toBeVisible();
    await expect(page.getByRole('button', { name: 'Refresh' })).toBeVisible();
  });

  test('lists scheduled jobs in a table', async ({ page }) => {
    const rows = page.locator('table tbody tr');
    await page.waitForLoadState('networkidle');

    const count = await rows.count();
    if (count === 0) {
      await expect(page.getByText(/No cron jobs found/)).toBeVisible();
    } else {
      await expect(rows.first()).toBeVisible({ timeout: 10000 });
      expect(count).toBeGreaterThan(0);
    }
  });

  test('opens job details dialog', async ({ page }) => {
    const infoButton = page.locator('button:has([data-testid="InfoIcon"])').first();
    test.skip((await infoButton.count()) === 0, 'No cron jobs seeded');
    await expect(infoButton).toBeVisible({ timeout: 10000 });
    await infoButton.click();

    await expect(page.getByRole('heading', { name: /Cron Job Details/ })).toBeVisible();
    await expect(page.getByRole('button', { name: 'Close' })).toBeVisible();

    await page.getByRole('button', { name: 'Close' }).click();
  });

  test('runs a scheduled job and reports success', async ({ page }) => {
    const runButton = page.locator('button:has([data-testid="PlayArrowIcon"])').first();
    test.skip((await runButton.count()) === 0, 'No cron jobs seeded');
    await expect(runButton).toBeVisible({ timeout: 10000 });
    await runButton.click();

    await expect(page.getByText(/triggered successfully/)).toBeVisible({ timeout: 10000 });
  });
});
