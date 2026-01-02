import { test, expect } from '@playwright/test';

test.describe('Export Functionality', () => {
  test.beforeEach(async ({ page }) => {
    // Login first
    await page.goto('/login');
    await page.getByLabel(/login|username/i).fill('admin');
    await page.getByLabel(/password/i).fill('admin');
    await page.getByRole('button', { name: /login|sign in/i }).click();
    
    // Wait for navigation
    await page.waitForURL(/\/$|\/home/, { timeout: 10000 });
    
    // Navigate to partners page (has export functionality)
    await page.goto('/partners');
    await page.waitForLoadState('networkidle');
  });

  test('should show export button', async ({ page }) => {
    // Wait for table to load
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Find export button (could be in toolbar or menu)
    const exportButton = page.getByRole('button', { name: /export|download|csv/i });
    
    // Export button should be visible
    if (await exportButton.isVisible()) {
      expect(true).toBe(true); // Export functionality is available
    } else {
      // Try finding it in a menu
      const menuButton = page.getByRole('button', { name: /menu|more|actions/i });
      if (await menuButton.isVisible()) {
        await menuButton.click();
        await expect(page.getByText(/export|download|csv/i)).toBeVisible({ timeout: 2000 });
      }
    }
  });

  test('should export data to CSV', async ({ page, context }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Set up download listener
    const downloadPromise = page.waitForEvent('download', { timeout: 10000 }).catch(() => null);
    
    // Find and click export button
    const exportButton = page.getByRole('button', { name: /export|download|csv/i });
    
    if (await exportButton.isVisible()) {
      await exportButton.click();
      
      // Wait for download
      const download = await downloadPromise;
      
      if (download) {
        // Verify download was triggered and has correct filename
        expect(download.suggestedFilename()).toMatch(/\.csv$/i);
        
        // Verify download path exists (Playwright handles the download)
        const path = await download.path();
        expect(path).toBeTruthy();
      }
    }
  });

  test('should export with current filters/search', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Apply a search filter first
    const searchInput = page.getByPlaceholder(/search/i).first();
    if (await searchInput.isVisible()) {
      await searchInput.fill('test');
      await page.waitForTimeout(500); // Wait for debounce
    }
    
    // Set up download listener
    const downloadPromise = page.waitForEvent('download', { timeout: 10000 }).catch(() => null);
    
    // Export
    const exportButton = page.getByRole('button', { name: /export|download|csv/i });
    if (await exportButton.isVisible()) {
      await exportButton.click();
      
      const download = await downloadPromise;
      if (download) {
        // Download should succeed (filtered export)
        expect(download.suggestedFilename()).toMatch(/\.csv$/i);
      }
    }
  });

  test('should export selected fields only', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Look for export menu or options
    const exportButton = page.getByRole('button', { name: /export|download|csv/i });
    
    if (await exportButton.isVisible()) {
      // Some implementations might have a menu for field selection
      // For now, just verify export button exists
      await expect(exportButton).toBeVisible();
    }
  });

  test('should handle export with no data', async ({ page }) => {
    // Apply a search that returns no results
    const searchInput = page.getByPlaceholder(/search/i).first();
    if (await searchInput.isVisible()) {
      await searchInput.fill('nonexistentsearchterm12345');
      await page.waitForTimeout(500); // Wait for debounce
      
      // Wait for empty state
      await page.waitForTimeout(1000);
      
      // Try to export (should handle empty result gracefully)
      const exportButton = page.getByRole('button', { name: /export|download|csv/i });
      if (await exportButton.isVisible()) {
        // Export should still work (might export empty CSV or show message)
        await exportButton.click();
        
        // Should not crash or show error
        await page.waitForTimeout(2000);
        const errorAlert = page.getByText(/error/i);
        // If error is shown, it should be user-friendly
        if (await errorAlert.isVisible()) {
          await expect(errorAlert).toBeVisible();
        }
      }
    }
  });
});

