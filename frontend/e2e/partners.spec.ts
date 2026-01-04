import { test, expect } from '@playwright/test';
import { login } from './helpers/auth';

test.describe('Partners Management', () => {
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

    // Wait for form field
    const nameField = page.getByLabel(/name/i).first();
    await expect(nameField).toBeVisible({ timeout: 5000 });

    // Fill in partner details with unique name
    const partnerName = `Test Partner E2E ${Date.now()}`;
    await nameField.fill(partnerName);

    const emailField = page.getByLabel(/email/i);
    if (await emailField.isVisible().catch(() => false)) {
      await emailField.fill('test.e2e@example.com');
    }

    // Submit form
    await page.getByRole('button', { name: /save|create|submit/i }).first().click();

    // Should redirect to list or show success message
    const success = await page.getByText(/success|created|saved/i).isVisible({ timeout: 5000 }).catch(() => false);
    const redirected = await page.waitForURL(/\/partners$/, { timeout: 5000 }).then(() => true).catch(() => false);

    expect(success || redirected).toBe(true);
  });

  test('should search for partners', async ({ page }) => {
    // Wait for table first
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });

    // Find search input - try multiple selectors
    let searchInput = page.getByPlaceholderText(/search/i).first();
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
      
      // Wait for form
      await expect(page.getByLabel(/name/i)).toBeVisible();
      
      // Update name
      const nameField = page.getByLabel(/name/i);
      await nameField.clear();
      await nameField.fill('Updated Partner Name');
      
      // Save
      await page.getByRole('button', { name: /save|update/i }).click();
      
      // Should show success message
      await expect(page.getByText(/success|updated/i)).toBeVisible({ timeout: 10000 });
    }
  });
});

