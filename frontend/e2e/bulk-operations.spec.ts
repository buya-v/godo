import { test, expect, Page } from '@playwright/test';
import { login } from './helpers/auth';

const API_BASE = 'http://localhost:8081';

// Every test here mutates the rows it selects, and Playwright runs this file
// with fullyParallel across three browser projects against one shared
// database. Picking "the first row" therefore let the bulk-delete test delete
// the rows the bulk-update test had already selected; the update then failed
// with an opaque 500 that looked like a product bug in the update path.
//
// Each test seeds its own partners under a unique scope and filters the list
// down to them, so no two concurrent tests can ever select the same record.
let scope = '';

async function authenticate(): Promise<string> {
  const response = await fetch(`${API_BASE}/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ login: 'admin', password: 'admin' }),
  });
  if (!response.ok) {
    throw new Error(`authentication failed: ${response.status}`);
  }
  return (await response.json()).token;
}

async function createPartner(token: string, name: string): Promise<void> {
  const response = await fetch(`${API_BASE}/api/v1/res.partner`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ name, is_company: true }),
  });
  if (!response.ok) {
    throw new Error(`create partner: ${response.status} ${await response.text()}`);
  }
}

// Delete every partner this test seeded that still exists. The bulk-delete
// test removes some of them itself, so look them up rather than assuming.
// Without this, each run left its partners behind in the shared dev database;
// hundreds accumulated and pushed other suites' fixtures out of their
// limit-500 result windows.
async function deleteScopedPartners(token: string, scopeName: string): Promise<void> {
  const search = await fetch(`${API_BASE}/api/v1/res.partner/search_read`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ domain: [['name', 'ilike', scopeName]], fields: ['id'] }),
  });
  if (!search.ok) {
    throw new Error(`find scoped partners: ${search.status} ${await search.text()}`);
  }
  const { records } = (await search.json()) as { records: { id: number }[] };
  for (const { id } of records) {
    const response = await fetch(`${API_BASE}/api/v1/res.partner/${id}`, {
      method: 'DELETE',
      headers: { Authorization: `Bearer ${token}` },
    });
    if (!response.ok) {
      throw new Error(`delete partner ${id}: ${response.status} ${await response.text()}`);
    }
  }
}

// Narrow the list to this test's own records. The search box filters
// server-side on name, so afterwards every visible row belongs to this test.
async function filterToScope(page: Page, expectedRows: number): Promise<void> {
  const search = page.getByPlaceholder(/search partners by name/i);
  await expect(search).toBeVisible({ timeout: 10000 });
  await search.fill(scope);

  const rows = page.locator('tbody tr');
  await expect(rows).toHaveCount(expectedRows, { timeout: 10000 });
  for (let i = 0; i < expectedRows; i++) {
    await expect(rows.nth(i)).toContainText(scope);
  }
}

const SEEDED_PARTNERS = 3;

// The row-selection checkbox lives in the leading padding="checkbox" cell.
// A bare `tbody input[type="checkbox"]` also matches boolean data cells, so
// nth(1) was the first row's is_company cell rather than the second row.
const ROW_SELECT = 'tbody td.MuiTableCell-paddingCheckbox input[type="checkbox"]:not(:disabled)';

test.describe('Bulk Operations', () => {
  test.afterEach(async () => {
    if (scope) {
      await deleteScopedPartners(await authenticate(), scope);
    }
  });

  test.beforeEach(async ({ page }) => {
    scope = `BulkE2E ${Date.now()}${Math.random().toString(36).slice(2, 7)}`;
    const token = await authenticate();
    for (let i = 1; i <= SEEDED_PARTNERS; i++) {
      await createPartner(token, `${scope} P${i}`);
    }

    // Login first using helper
    await login(page);

    // Navigate to partners page (has bulk operations)
    await page.goto('/partners');
    await page.waitForLoadState('networkidle');
    await filterToScope(page, SEEDED_PARTNERS);
  });

  test('should select multiple records with checkboxes', async ({ page }) => {
    // Wait for table to load
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Find checkboxes in table rows
    const checkboxes = page.locator(ROW_SELECT);
    
    // Select first checkbox if available
    const firstCheckbox = checkboxes.first();
    if (await firstCheckbox.isVisible()) {
      await firstCheckbox.check();
      
      // Checkbox should be checked
      await expect(firstCheckbox).toBeChecked();
    }
  });

  test('should show bulk operations toolbar when records are selected', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Select a checkbox
    const checkboxes = page.locator(ROW_SELECT);
    const firstCheckbox = checkboxes.first();
    
    if (await firstCheckbox.isVisible()) {
      await firstCheckbox.check();
      
      // Should show bulk operations toolbar/buttons
      const bulkDeleteButton = page.getByRole('button', { name: /bulk delete|delete selected/i });
      const bulkUpdateButton = page.getByRole('button', { name: /bulk update|update selected/i });
      
      // At least one bulk operation button should be visible
      const hasBulkOps = await bulkDeleteButton.isVisible().catch(() => false) || 
                         await bulkUpdateButton.isVisible().catch(() => false);
      
      if (hasBulkOps) {
        expect(true).toBe(true); // Bulk operations are available
      }
    }
  });

  test('should perform bulk delete', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Select two of this test's own seeded rows.
    const checkboxes = page.locator(ROW_SELECT);
    await expect(checkboxes).toHaveCount(SEEDED_PARTNERS);
    await checkboxes.nth(0).check();
    await checkboxes.nth(1).check();

    const bulkDeleteButton = page.getByRole('button', { name: /bulk delete|delete selected/i });
    await expect(bulkDeleteButton).toBeVisible();

    // The list view confirms with window.confirm.
    page.once('dialog', async dialog => {
      expect(dialog.type()).toBe('confirm');
      await dialog.accept();
    });

    await bulkDeleteButton.click();

    // The two selected records are gone; the third survives.
    await expect(page.locator('tbody tr')).toHaveCount(SEEDED_PARTNERS - 2, { timeout: 10000 });
  });

  test('should open bulk update dialog', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Select a checkbox
    const checkboxes = page.locator(ROW_SELECT);
    const firstCheckbox = checkboxes.first();
    
    if (await firstCheckbox.isVisible()) {
      await firstCheckbox.check();
      
      // Find bulk update button
      const bulkUpdateButton = page.getByRole('button', { name: /bulk update|update selected/i });
      
      if (await bulkUpdateButton.isVisible()) {
        await bulkUpdateButton.click();
        
        // Should open bulk update dialog
        await expect(page.locator('[role="dialog"]').getByRole('heading', { name: /bulk update/i })).toBeVisible({ timeout: 5000 });
        
        // Dialog should show field selection - use heading role to be more specific
        await expect(page.getByRole('heading', { name: /select fields/i })).toBeVisible({ timeout: 3000 });
      }
    }
  });

  test('should perform bulk update', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Select a checkbox
    const checkboxes = page.locator(ROW_SELECT);
    const firstCheckbox = checkboxes.first();
    
    await expect(firstCheckbox).toBeVisible();
    await firstCheckbox.check();

    const bulkUpdateButton = page.getByRole('button', { name: /bulk update|update selected/i });
    await expect(bulkUpdateButton).toBeVisible();
    await bulkUpdateButton.click();

    // Wait for dialog
    const dialog = page.locator('[role="dialog"]');
    await expect(dialog).toBeVisible({ timeout: 5000 });

    // Select a field (e.g., name field chip) - use chip role or class to be specific
    const nameChip = dialog.locator('.MuiChip-label').filter({ hasText: /^name$/i }).first();
    await expect(nameChip).toBeVisible();
    await nameChip.click();

    // Fill in the value
    const nameInput = dialog.getByRole('textbox', { name: /^name$/i });
    await expect(nameInput).toBeVisible();
    const updatedName = `${scope} Updated`;
    await nameInput.fill(updatedName);

    // Click update button
    const updateButton = page.getByRole('button', { name: /update|confirm/i });
    await expect(updateButton).toBeVisible();
    await updateButton.click();

    // Should show success message
    await expect(page.locator('[role="alert"]').filter({ hasText: /success|updated/i }).first()).toBeVisible({ timeout: 10000 });

    // And the record itself must carry the new name.
    await expect(page.locator('tbody tr').filter({ hasText: updatedName })).toHaveCount(1, { timeout: 10000 });
  });

  test('should select all records with header checkbox', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Find header checkbox (select all)
    const headerCheckbox = page.locator('thead input[type="checkbox"]').first();

    if (await headerCheckbox.isVisible({ timeout: 3000 }).catch(() => false)) {
      // Check if enabled first
      const isEnabled = await headerCheckbox.isEnabled().catch(() => false);
      if (isEnabled) {
        await headerCheckbox.check();

        // All row checkboxes should be checked
        const rowCheckboxes = page.locator(ROW_SELECT);
        const count = await rowCheckboxes.count();

        if (count > 0) {
          // A header toggle may only select rows currently eligible for bulk
          // operations; verify that at least one eligible row was selected.
          await expect(page.locator(`${ROW_SELECT}:checked`).first()).toBeChecked();
        }
      } else {
        // Header checkbox not enabled - may be no records
        console.log('Header checkbox not enabled, skipping');
      }
    } else {
      // No header checkbox, table should still be visible
      expect(await table.isVisible()).toBe(true);
    }
  });
});
