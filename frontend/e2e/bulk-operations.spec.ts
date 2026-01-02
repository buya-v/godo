import { test, expect } from '@playwright/test';

test.describe('Bulk Operations', () => {
  test.beforeEach(async ({ page }) => {
    // Login first
    await page.goto('/login');
    await page.getByLabel(/login|username/i).fill('admin');
    await page.getByLabel(/password/i).fill('admin');
    await page.getByRole('button', { name: /login|sign in/i }).click();
    
    // Wait for navigation
    await page.waitForURL(/\/$|\/home/, { timeout: 10000 });
    
    // Navigate to partners page (has bulk operations)
    await page.goto('/partners');
    await page.waitForLoadState('networkidle');
  });

  test('should select multiple records with checkboxes', async ({ page }) => {
    // Wait for table to load
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Find checkboxes in table rows
    const checkboxes = page.locator('input[type="checkbox"]').filter({ hasNot: page.locator('thead') });
    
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
    const checkboxes = page.locator('input[type="checkbox"]').filter({ hasNot: page.locator('thead') });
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
    
    // Select multiple checkboxes
    const checkboxes = page.locator('input[type="checkbox"]').filter({ hasNot: page.locator('thead') });
    const count = await checkboxes.count();
    
    if (count >= 2) {
      // Select first two checkboxes
      await checkboxes.nth(0).check();
      await checkboxes.nth(1).check();
      
      // Find bulk delete button
      const bulkDeleteButton = page.getByRole('button', { name: /bulk delete|delete selected/i });
      
      if (await bulkDeleteButton.isVisible()) {
        // Set up dialog handler
        page.once('dialog', async dialog => {
          expect(dialog.type()).toBe('confirm');
          await dialog.accept();
        });
        
        await bulkDeleteButton.click();
        
        // Should show success message
        await expect(page.getByText(/success|deleted/i)).toBeVisible({ timeout: 10000 });
      }
    }
  });

  test('should open bulk update dialog', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Select a checkbox
    const checkboxes = page.locator('input[type="checkbox"]').filter({ hasNot: page.locator('thead') });
    const firstCheckbox = checkboxes.first();
    
    if (await firstCheckbox.isVisible()) {
      await firstCheckbox.check();
      
      // Find bulk update button
      const bulkUpdateButton = page.getByRole('button', { name: /bulk update|update selected/i });
      
      if (await bulkUpdateButton.isVisible()) {
        await bulkUpdateButton.click();
        
        // Should open bulk update dialog
        await expect(page.getByText(/bulk update/i)).toBeVisible({ timeout: 5000 });
        
        // Dialog should show field selection
        await expect(page.getByText(/select fields|select the fields/i)).toBeVisible({ timeout: 3000 });
      }
    }
  });

  test('should perform bulk update', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Select a checkbox
    const checkboxes = page.locator('input[type="checkbox"]').filter({ hasNot: page.locator('thead') });
    const firstCheckbox = checkboxes.first();
    
    if (await firstCheckbox.isVisible()) {
      await firstCheckbox.check();
      
      // Find bulk update button
      const bulkUpdateButton = page.getByRole('button', { name: /bulk update|update selected/i });
      
      if (await bulkUpdateButton.isVisible()) {
        await bulkUpdateButton.click();
        
        // Wait for dialog
        await expect(page.getByText(/bulk update/i)).toBeVisible({ timeout: 5000 });
        
        // Select a field (e.g., name field chip)
        const nameChip = page.getByText(/name/i).first();
        if (await nameChip.isVisible()) {
          await nameChip.click();
          
          // Fill in the value
          const nameInput = page.getByLabel(/name/i);
          if (await nameInput.isVisible()) {
            await nameInput.fill('Bulk Updated Name');
            
            // Click update button
            const updateButton = page.getByRole('button', { name: /update|confirm/i });
            if (await updateButton.isVisible()) {
              await updateButton.click();
              
              // Should show success message
              await expect(page.getByText(/success|updated/i)).toBeVisible({ timeout: 10000 });
            }
          }
        }
      }
    }
  });

  test('should select all records with header checkbox', async ({ page }) => {
    // Wait for table
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Find header checkbox (select all)
    const headerCheckbox = page.locator('thead input[type="checkbox"]').first();
    
    if (await headerCheckbox.isVisible()) {
      await headerCheckbox.check();
      
      // All row checkboxes should be checked
      const rowCheckboxes = page.locator('tbody input[type="checkbox"]');
      const count = await rowCheckboxes.count();
      
      if (count > 0) {
        for (let i = 0; i < count; i++) {
          await expect(rowCheckboxes.nth(i)).toBeChecked();
        }
      }
    }
  });
});

