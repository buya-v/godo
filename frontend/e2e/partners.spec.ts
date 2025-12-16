import { test, expect } from '@playwright/test';

test.describe('Partners Management', () => {
  test.beforeEach(async ({ page }) => {
    // Login first
    await page.goto('/login');
    await page.getByLabel(/login|username/i).fill('admin');
    await page.getByLabel(/password/i).fill('admin');
    await page.getByRole('button', { name: /login|sign in/i }).click();
    
    // Wait for navigation
    await page.waitForURL(/\/$|\/home|\/partners/, { timeout: 10000 });
    
    // Navigate to partners page
    await page.goto('/partners');
    await page.waitForLoadState('networkidle');
  });

  test('should display partners list', async ({ page }) => {
    // Check for partners list elements
    await expect(page.getByText(/partners/i)).toBeVisible();
    
    // Check for table or list view
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
  });

  test('should create a new partner', async ({ page }) => {
    // Click create button
    await page.getByRole('button', { name: /create|add|new/i }).click();
    
    // Wait for form to appear
    await expect(page.getByLabel(/name/i)).toBeVisible();
    
    // Fill in partner details
    await page.getByLabel(/name/i).fill('Test Partner E2E');
    await page.getByLabel(/email/i).fill('test.e2e@example.com');
    await page.getByLabel(/phone/i).fill('1234567890');
    
    // Submit form
    await page.getByRole('button', { name: /save|create|submit/i }).click();
    
    // Should redirect to list or show success message
    await expect(page.getByText(/success|created/i)).toBeVisible({ timeout: 10000 });
    
    // Should see the new partner in the list
    await expect(page.getByText('Test Partner E2E')).toBeVisible({ timeout: 5000 });
  });

  test('should search for partners', async ({ page }) => {
    // Find search input
    const searchInput = page.getByPlaceholderText(/search/i).first();
    
    if (await searchInput.isVisible()) {
      // Type search query
      await searchInput.fill('test');
      
      // Wait for search results
      await page.waitForTimeout(500); // Wait for debounce
      
      // Results should update
      await expect(page.locator('table')).toBeVisible();
    }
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

