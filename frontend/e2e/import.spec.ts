import { test, expect } from '@playwright/test';
import { login, waitForTableData } from './helpers/auth';

test.describe('CSV import', () => {
  test.beforeEach(async ({ page }) => {
    await login(page);
  });

  test('imports records from a CSV file', async ({ page }) => {
    await page.goto('/res/partner');
    await waitForTableData(page);

    // Open the import dialog from the list toolbar.
    await page.locator('button:has([data-testid="UploadIcon"])').click();
    const dialog = page.locator('[role="dialog"]');
    await expect(dialog).toBeVisible({ timeout: 5000 });

    const suffix = Date.now();
    const name = `Imported Partner ${suffix}`;
    const email = `imported-${suffix}@example.com`;

    await page.locator('input[type="file"]').setInputFiles({
      name: 'partners.csv',
      mimeType: 'text/csv',
      buffer: Buffer.from(`name,email,is_company\n${name},${email},false\n`),
    });

    await page.getByRole('button', { name: 'Import', exact: true }).click();

    await expect(page.getByText('Successfully imported 1 record')).toBeVisible({ timeout: 10000 });
  });

  test('rejects non-CSV files before upload', async ({ page }) => {
    await page.goto('/res/partner');
    await waitForTableData(page);

    await page.locator('button:has([data-testid="UploadIcon"])').click();
    const dialog = page.locator('[role="dialog"]');
    await expect(dialog).toBeVisible({ timeout: 5000 });

    await page.locator('input[type="file"]').setInputFiles({
      name: 'partners.txt',
      mimeType: 'text/plain',
      buffer: Buffer.from('name,email,is_company\n'),
    });

    await expect(page.getByText('Please select a CSV file')).toBeVisible({ timeout: 5000 });
  });
});
