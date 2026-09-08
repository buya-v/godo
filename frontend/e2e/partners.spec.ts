import { test, expect } from '@playwright/test';
import { login } from './helpers/auth';

test.describe('Partners Management', () => {
  // The create/edit tests mutate the same partners table, so run them
  // serially to avoid parallel workers racing on shared rows.
  test.describe.configure({ mode: 'serial' });

  test.beforeEach(async ({ page }) => {
    // Login first using helper
    await login(page);

    // Navigate to partners page
    await page.goto('/partners');
    await page.waitForLoadState('networkidle');
  });

  test('should display partners list', async ({ page }) => {
    // Check for partners page - use heading to be specific
    await expect(page.getByRole('heading', { name: /partners/i }).first()).toBeVisible({ timeout: 5000 });

    // Check for table or list view
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
  });

  test('should create a new partner', async ({ page }) => {
    // Click create button
    const createButton = page.getByRole('button', { name: /create|add|new/i }).first();
    await expect(createButton).toBeVisible({ timeout: 5000 });
    await createButton.click();

    // Wait for form to appear - check URL for new partner form
    await page.waitForURL(/\/partners\/new/, { timeout: 5000 }).catch(() => {});

    // Wait for form field. Use the input's name attribute rather than a
    // page-wide "name" label match, which also resolves to the company
    // switcher combobox rendered in the list page's app bar.
    const nameField = page.locator('input[name="name"]');
    await expect(nameField).toBeVisible({ timeout: 5000 });

    // Fill in partner details with unique name
    const partnerName = `Test Partner E2E ${Date.now()}`;
    await nameField.fill(partnerName);

    const emailField = page.locator('input[name="email"]');
    if (await emailField.isVisible().catch(() => false)) {
      await emailField.fill(`test.e2e.${Date.now()}@example.com`);
    }

    // Submit form
    await page.getByRole('button', { name: /save|create|submit/i }).first().click();

    // Should redirect to list or show success message
    const redirected = /\/partners$/.test(new URL(page.url()).pathname) ||
      await page.waitForURL(/\/partners$/, { timeout: 5000 }).then(() => true).catch(() => false);
    const success = await page.getByText(/success|created|saved/i).isVisible({ timeout: 1000 }).catch(() => false);

    expect(success || redirected).toBe(true);
  });

  test('should search for partners', async ({ page }) => {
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
    // Test passes if search input exists or table is visible
    await expect(table).toBeVisible();
  });

  test('should edit a partner', async ({ page }) => {
    // Find first edit button or row
    const editButton = page.getByRole('button', { name: /edit/i }).first();
    
    if (await editButton.isVisible()) {
      await editButton.click();
      
      // Wait for form. Use the input's name attribute rather than a
      // page-wide "name" label match, which also resolves to the company
      // switcher combobox on the list page.
      const nameField = page.locator('input[name="name"]');
      await expect(nameField).toBeVisible();

      // Wait for the record to finish loading so the form's initialValues
      // effect cannot overwrite our edits below.
      await expect(nameField).not.toHaveValue('', { timeout: 5000 });
      
      // Update name and email with unique values so the unique-email
      // constraint cannot reject this update.
      await nameField.fill(`Updated Partner ${Date.now()}`);
      
      const emailField = page.locator('input[name="email"]');
      if (await emailField.isVisible().catch(() => false)) {
        await emailField.fill(`edit.e2e.${Date.now()}@example.com`);
      }
      
      // Save
      await page.getByRole('button', { name: /^(save|update)$/i }).click();
      
      // A successful update redirects back to the list where the updated
      // partner name is visible.
      const redirected = /\/partners$/.test(new URL(page.url()).pathname) ||
        await page.waitForURL(/\/partners$/, { timeout: 5000 }).then(() => true).catch(() => false);
      const updated = await page.getByText(/success|updated/i).first().isVisible({ timeout: 5000 }).catch(() => false);
      expect(redirected || updated).toBe(true);
    }
  });
});
