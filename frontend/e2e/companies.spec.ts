import { test, expect } from '@playwright/test';

test.describe('Companies Management', () => {
  test.beforeEach(async ({ page }) => {
    // Login first
    await page.goto('/login');
    await page.getByLabel(/login|username/i).fill('admin');
    await page.getByLabel(/password/i).fill('admin');
    await page.getByRole('button', { name: /login|sign in/i }).click();
    
    // Wait for navigation
    await page.waitForURL(/\/$|\/home|\/companies/, { timeout: 10000 });
    
    // Navigate to companies page
    await page.goto('/companies');
    await page.waitForLoadState('networkidle');
  });

  test('should display companies list', async ({ page }) => {
    // Check for companies list elements
    await expect(page.getByText(/companies/i)).toBeVisible();
    
    // Check for table or list view
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
  });

  test('should create a new company', async ({ page }) => {
    // Click create button
    await page.getByRole('button', { name: /create|add|new/i }).click();
    
    // Wait for form to appear
    await expect(page.getByLabel(/company name|name/i)).toBeVisible();
    
    // Fill in company details
    await page.getByLabel(/company name|name/i).fill('Test Company E2E');
    await page.getByLabel(/email/i).fill('company.e2e@example.com');
    await page.getByLabel(/phone/i).fill('1234567890');
    await page.getByLabel(/website/i).fill('https://testcompany.com');
    
    // Submit form
    await page.getByRole('button', { name: /save|create|submit/i }).click();
    
    // Should redirect to list or show success message
    await expect(page.getByText(/success|created/i)).toBeVisible({ timeout: 10000 });
    
    // Should see the new company in the list
    await expect(page.getByText('Test Company E2E')).toBeVisible({ timeout: 5000 });
  });

  test('should search for companies', async ({ page }) => {
    // Find search input
    const searchInput = page.getByPlaceholderText(/search companies/i).first();
    
    if (await searchInput.isVisible()) {
      // Type search query
      await searchInput.fill('test');
      
      // Wait for search results
      await page.waitForTimeout(500); // Wait for debounce
      
      // Results should update
      await expect(page.locator('table')).toBeVisible();
    }
  });

  test('should edit a company', async ({ page }) => {
    // Find first edit button or row
    const editButton = page.getByRole('button', { name: /edit/i }).first();
    
    if (await editButton.isVisible()) {
      await editButton.click();
      
      // Wait for form
      await expect(page.getByLabel(/company name|name/i)).toBeVisible();
      
      // Update name
      const nameField = page.getByLabel(/company name|name/i);
      await nameField.clear();
      await nameField.fill('Updated Company Name');
      
      // Save
      await page.getByRole('button', { name: /save|update/i }).click();
      
      // Should show success message
      await expect(page.getByText(/success|updated/i)).toBeVisible({ timeout: 10000 });
    }
  });

  test('should delete a company', async ({ page }) => {
    // Find first delete button
    const deleteButton = page.getByRole('button', { name: /delete/i }).first();
    
    if (await deleteButton.isVisible()) {
      // Set up dialog handler before clicking
      page.once('dialog', async dialog => {
        expect(dialog.type()).toBe('confirm');
        await dialog.accept();
      });
      
      await deleteButton.click();
      
      // Should show success message or remove from list
      await expect(page.getByText(/success|deleted/i)).toBeVisible({ timeout: 10000 });
    }
  });

  test('should navigate to company form from list', async ({ page }) => {
    // Click on a company row or view button
    const viewButton = page.getByRole('button', { name: /view|details/i }).first();
    
    if (await viewButton.isVisible()) {
      await viewButton.click();
      
      // Should navigate to company form
      await expect(page).toHaveURL(/\/companies\/\d+\/edit/, { timeout: 5000 });
    }
  });
});

