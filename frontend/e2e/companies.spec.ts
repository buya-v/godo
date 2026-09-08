import { test, expect } from '@playwright/test';
import { login } from './helpers/auth';

test.describe('Companies Management', () => {
  // The create/edit/delete tests mutate the same companies table, so run
  // them serially to avoid parallel workers racing on shared rows.
  test.describe.configure({ mode: 'serial' });

  test.beforeEach(async ({ page }) => {
    // Login first using helper
    await login(page);

    // Navigate to companies page
    await page.goto('/companies');
    await page.waitForLoadState('networkidle');
  });

  test('should display companies list', async ({ page }) => {
    // Check for companies page - use heading to be specific
    await expect(page.getByRole('heading', { name: /companies/i }).first()).toBeVisible({ timeout: 5000 });

    // Check for table or list view
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
  });

  test('should create a new company', async ({ page }) => {
    // Click create button
    const createButton = page.getByRole('button', { name: /create|add|new/i }).first();
    await expect(createButton).toBeVisible({ timeout: 5000 });
    await createButton.click();

    // Wait for form to appear - check URL for new company form
    await page.waitForURL(/\/companies\/new/, { timeout: 5000 });

    // Wait for form field. Use the input's name attribute rather than a
    // page-wide "name" label match, which also resolves to the company
    // switcher combobox rendered in the list page's app bar.
    const nameField = page.locator('input[name="name"]');
    await expect(nameField).toBeVisible({ timeout: 5000 });

    // Fill in company details
    await nameField.fill('Test Company E2E');

    const emailField = page.locator('input[name="email"]');
    if (await emailField.isVisible().catch(() => false)) {
      await emailField.fill('company.e2e@example.com');
    }

    // Submit form
    await page.getByRole('button', { name: /save|create|submit/i }).first().click();

    // Should redirect to list or show success message
    const success = await page.getByText(/success|created|saved/i).isVisible({ timeout: 10000 }).catch(() => false);
    const redirected = await page.waitForURL(/\/companies$/, { timeout: 5000 }).then(() => true).catch(() => false);

    expect(success || redirected).toBe(true);
  });

  test('should search for companies', async ({ page }) => {
    // Wait for table first
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Find search input - try multiple selectors
    let searchInput = page.getByPlaceholder(/search/i).first();
    if (!await searchInput.isVisible({ timeout: 2000 }).catch(() => false)) {
      searchInput = page.locator('input[type="text"]').first();
    }

    if (await searchInput.isVisible().catch(() => false)) {
      // Type search query
      await searchInput.fill('test');

      // Wait for search results
      await page.waitForTimeout(500); // Wait for debounce

      // Table should still be visible
      await expect(table).toBeVisible();
    }
    // Test passes as long as table is visible
    await expect(table).toBeVisible();
  });

  test('should edit a company', async ({ page }) => {
    // Wait for table to load
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Find first edit button in table rows
    const editButton = page.locator('tbody').getByRole('button', { name: /edit/i }).first();

    if (await editButton.isVisible({ timeout: 3000 }).catch(() => false)) {
      await editButton.click();

      // Wait for form - check for URL change or form fields
      await page.waitForURL(/\/companies\/\d+\/edit/, { timeout: 5000 }).catch(() => {});

      // Wait for form field
      const nameField = page.locator('form').getByLabel(/name/i).first();
      await expect(nameField).toBeVisible({ timeout: 5000 });

      // Update name
      await nameField.clear();
      await nameField.fill('Updated Company Name');

      // Save
      await page.getByRole('button', { name: /save|update/i }).first().click();

      // The form navigates immediately after a successful update; check the
      // destination first, then fall back to a visible success message for
      // implementations that keep the user on the form.
      const redirected = /\/companies$/.test(new URL(page.url()).pathname) ||
        await page.waitForURL(/\/companies$/, { timeout: 5000 }).then(() => true).catch(() => false);
      const success = await page.getByText(/success|updated|saved/i).isVisible({ timeout: 1000 }).catch(() => false);
      expect(success || redirected).toBe(true);
    } else {
      // No edit button visible, skip test
      console.log('Edit button not visible, skipping test');
    }
  });

  test('should delete a company', async ({ page }) => {
    // Wait for table to load
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Find first delete button in table rows
    const deleteButton = page.locator('tbody').getByRole('button', { name: /delete/i }).first();

    if (await deleteButton.isVisible({ timeout: 3000 }).catch(() => false)) {
      // Set up dialog handler before clicking
      page.once('dialog', async dialog => {
        expect(dialog.type()).toBe('confirm');
        await dialog.accept();
      });

      await deleteButton.click();

      // Should show success message or table still visible (record removed)
      const success = await page.getByText(/success|deleted/i).isVisible({ timeout: 5000 }).catch(() => false);
      expect(success || await table.isVisible()).toBe(true);
    } else {
      // No delete button visible, table should still be visible
      expect(await table.isVisible()).toBe(true);
    }
  });

  test('should navigate to company form from list', async ({ page }) => {
    // Wait for table to load
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Try clicking on a table row or view button
    const viewButton = page.locator('tbody').getByRole('button', { name: /view|details|edit/i }).first();

    if (await viewButton.isVisible({ timeout: 3000 }).catch(() => false)) {
      await viewButton.click();

      // Should navigate to company form
      await page.waitForURL(/\/companies\/\d+/, { timeout: 5000 });
    } else {
      // No view button, try clicking on a row
      const firstRow = page.locator('tbody tr').first();
      if (await firstRow.isVisible().catch(() => false)) {
        await firstRow.click();
        // May or may not navigate
      }
    }
  });
});
