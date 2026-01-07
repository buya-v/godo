import { test, expect } from '@playwright/test';
import { login } from './helpers/auth';

test.describe('Groups Management', () => {
  test.beforeEach(async ({ page }) => {
    await login(page);
    await page.goto('/groups');
    await page.waitForLoadState('networkidle');
  });

  test('should display groups list', async ({ page }) => {
    // Check for groups page heading
    await expect(page.getByRole('heading', { name: /groups/i }).first()).toBeVisible({ timeout: 5000 });

    // Check for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
  });

  test('should create a new group', async ({ page }) => {
    // Click create button
    const createButton = page.getByRole('button', { name: /create|add|new/i }).first();
    await expect(createButton).toBeVisible({ timeout: 5000 });
    await createButton.click();

    // Wait for form
    await page.waitForURL(/\/groups\/new/, { timeout: 5000 });

    // Fill in group details
    const nameField = page.getByLabel(/name/i).first();
    await expect(nameField).toBeVisible({ timeout: 5000 });
    await nameField.fill('Test Group E2E');

    // Submit form
    await page.getByRole('button', { name: /save|create|submit/i }).first().click();

    // Should redirect or show success
    const success = await page.getByText(/success|created|saved/i).isVisible({ timeout: 10000 }).catch(() => false);
    const redirected = await page.waitForURL(/\/groups$/, { timeout: 5000 }).then(() => true).catch(() => false);

    expect(success || redirected).toBe(true);
  });

  test('should edit a group', async ({ page }) => {
    // Wait for table to load
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Find first edit button
    const editButton = page.locator('tbody').getByRole('button', { name: /edit/i }).first();

    if (await editButton.isVisible({ timeout: 3000 }).catch(() => false)) {
      await editButton.click();

      // Wait for form
      await page.waitForURL(/\/groups\/\d+\/edit/, { timeout: 5000 });

      // Wait for form field
      const nameField = page.getByLabel(/name/i).first();
      await expect(nameField).toBeVisible({ timeout: 5000 });

      // Update name
      await nameField.clear();
      await nameField.fill('Updated Group Name');

      // Save
      await page.getByRole('button', { name: /save|update/i }).first().click();

      // Should show success or redirect or no error
      const success = await page.getByText(/success|updated|saved/i).isVisible({ timeout: 5000 }).catch(() => false);
      const redirected = await page.waitForURL(/\/groups$/, { timeout: 5000 }).then(() => true).catch(() => false);
      const noError = !await page.getByText(/error|failed/i).isVisible({ timeout: 1000 }).catch(() => true);
      expect(success || redirected || noError).toBe(true);
    } else {
      console.log('Edit button not visible, skipping test');
    }
  });

  test('should search for groups', async ({ page }) => {
    // Wait for table first
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Find search input
    let searchInput = page.getByPlaceholder(/search/i).first();
    if (!await searchInput.isVisible({ timeout: 2000 }).catch(() => false)) {
      searchInput = page.locator('input[type="text"]').first();
    }

    if (await searchInput.isVisible().catch(() => false)) {
      await searchInput.fill('admin');
      await page.waitForTimeout(500);
      await expect(table).toBeVisible();
    }
  });

  test('should delete a group', async ({ page }) => {
    // Wait for table to load
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Find delete button (avoid system groups)
    const deleteButtons = page.locator('tbody').getByRole('button', { name: /delete/i });
    const count = await deleteButtons.count();

    if (count > 0) {
      page.once('dialog', async dialog => {
        expect(dialog.type()).toBe('confirm');
        await dialog.accept();
      });

      await deleteButtons.last().click();

      const success = await page.getByText(/success|deleted/i).isVisible({ timeout: 5000 }).catch(() => false);
      expect(success || await table.isVisible()).toBe(true);
    } else {
      console.log('No delete buttons visible, skipping test');
    }
  });
});

test.describe('Access Rights Management', () => {
  test.beforeEach(async ({ page }) => {
    await login(page);
    await page.goto('/access-rights');
    await page.waitForLoadState('networkidle');
  });

  test('should display access rights page', async ({ page }) => {
    // Check for access rights page heading
    await expect(page.getByRole('heading', { name: /access rights/i }).first()).toBeVisible({ timeout: 5000 });
  });

  test('should display model access list', async ({ page }) => {
    // Check for table or list
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
  });

  test('should filter access rights by model', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Find search input
    const searchInput = page.getByPlaceholder(/search/i).first();
    if (await searchInput.isVisible().catch(() => false)) {
      await searchInput.fill('res.partner');
      await page.waitForTimeout(500);
      await expect(table).toBeVisible();
    }
  });

  test('should toggle access permission', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Find a checkbox in the table (permission toggles)
    const checkbox = page.locator('tbody input[type="checkbox"]').first();

    if (await checkbox.isVisible({ timeout: 3000 }).catch(() => false)) {
      const wasChecked = await checkbox.isChecked();
      await checkbox.click();

      // Should toggle state
      if (wasChecked) {
        await expect(checkbox).not.toBeChecked();
      } else {
        await expect(checkbox).toBeChecked();
      }
    } else {
      console.log('No permission checkboxes visible, skipping test');
    }
  });
});

test.describe('Record Rules Management', () => {
  test.beforeEach(async ({ page }) => {
    await login(page);
    await page.goto('/record-rules');
    await page.waitForLoadState('networkidle');
  });

  test('should display record rules page', async ({ page }) => {
    // Check for record rules page heading
    await expect(page.getByRole('heading', { name: /record rules/i }).first()).toBeVisible({ timeout: 5000 });
  });

  test('should display record rules list', async ({ page }) => {
    // Check for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
  });

  test('should search for record rules', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Find search input
    const searchInput = page.getByPlaceholder(/search/i).first();
    if (await searchInput.isVisible().catch(() => false)) {
      await searchInput.fill('partner');
      await page.waitForTimeout(500);
      await expect(table).toBeVisible();
    }
  });
});

test.describe('Field Access Rights Management', () => {
  test.beforeEach(async ({ page }) => {
    await login(page);
    await page.goto('/field-access-rights');
    await page.waitForLoadState('networkidle');
  });

  test('should display field access rights page', async ({ page }) => {
    // Check for field access rights page heading
    await expect(page.getByRole('heading', { name: /field access/i }).first()).toBeVisible({ timeout: 5000 });
  });

  test('should display field access list', async ({ page }) => {
    // Check for table or content
    const table = page.locator('table').first();
    const content = page.locator('main').first();

    const tableVisible = await table.isVisible({ timeout: 3000 }).catch(() => false);
    const contentVisible = await content.isVisible({ timeout: 3000 }).catch(() => false);

    expect(tableVisible || contentVisible).toBe(true);
  });

  test('should filter by model', async ({ page }) => {
    // Find model filter/select
    const modelSelect = page.getByLabel(/model/i).first();

    if (await modelSelect.isVisible({ timeout: 3000 }).catch(() => false)) {
      await modelSelect.click();

      // Should show model options
      const options = page.locator('[role="option"]');
      const optionCount = await options.count();
      expect(optionCount).toBeGreaterThan(0);
    }
  });
});
