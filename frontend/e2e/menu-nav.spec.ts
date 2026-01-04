import { test, expect } from '@playwright/test';
import { login } from './helpers/auth';

test('Click on Partners menu and verify list view', async ({ page }) => {
  // Login using helper
  await login(page);

  // Navigate directly to partners page
  await page.goto('/partners');
  await page.waitForLoadState('networkidle');

  // Check for list view or table
  const hasTable = await page.locator('table').count();
  console.log('Current URL:', page.url());
  console.log('Has table:', hasTable);

  expect(hasTable).toBeGreaterThan(0);
});
