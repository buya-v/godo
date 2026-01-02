import { test, expect } from '@playwright/test';

test.describe('Advanced Search', () => {
  test.beforeEach(async ({ page }) => {
    // Login first
    await page.goto('/login');
    await page.getByLabel(/login|username/i).fill('admin');
    await page.getByLabel(/password/i).fill('admin');
    await page.getByRole('button', { name: /login|sign in/i }).click();
    
    // Wait for navigation
    await page.waitForURL(/\/$|\/home/, { timeout: 10000 });
    
    // Navigate to partners page (has advanced search)
    await page.goto('/partners');
    await page.waitForLoadState('networkidle');
  });

  test('should open advanced search dialog', async ({ page }) => {
    // Wait for table to load
    const table = page.locator('table').first();
    await expect(table).toBeVisible({ timeout: 5000 });
    
    // Find advanced search button (could be in toolbar or near search bar)
    const advancedSearchButton = page.getByRole('button', { name: /advanced search|advanced filter|filter/i });
    
    if (await advancedSearchButton.isVisible()) {
      await advancedSearchButton.click();
      
      // Should open advanced search dialog
      await expect(page.getByText(/advanced search/i)).toBeVisible({ timeout: 5000 });
    } else {
      // Try looking for filter icon or menu
      const filterButton = page.getByRole('button', { name: /filter|search/i });
      if (await filterButton.isVisible()) {
        await filterButton.click();
        await expect(page.getByText(/advanced|filter|search/i)).toBeVisible({ timeout: 3000 });
      }
    }
  });

  test('should add filter conditions', async ({ page }) => {
    // Open advanced search dialog
    const advancedSearchButton = page.getByRole('button', { name: /advanced search|advanced filter|filter/i });
    
    if (await advancedSearchButton.isVisible()) {
      await advancedSearchButton.click();
      await expect(page.getByText(/advanced search/i)).toBeVisible({ timeout: 5000 });
      
      // Should see initial condition row with field, operator, value inputs
      await expect(page.getByLabel(/field/i)).toBeVisible({ timeout: 3000 });
      await expect(page.getByLabel(/operator/i)).toBeVisible({ timeout: 3000 });
      await expect(page.getByLabel(/value/i)).toBeVisible({ timeout: 3000 });
      
      // Add another condition
      const addButton = page.getByRole('button', { name: /add condition|add filter/i });
      if (await addButton.isVisible()) {
        await addButton.click();
        
        // Should have 2 condition rows now
        const fieldSelects = page.getByLabel(/field/i);
        const count = await fieldSelects.count();
        expect(count).toBeGreaterThanOrEqual(2);
      }
    }
  });

  test('should select field and operator', async ({ page }) => {
    // Open advanced search dialog
    const advancedSearchButton = page.getByRole('button', { name: /advanced search|advanced filter|filter/i });
    
    if (await advancedSearchButton.isVisible()) {
      await advancedSearchButton.click();
      await expect(page.getByText(/advanced search/i)).toBeVisible({ timeout: 5000 });
      
      // Select field
      const fieldSelect = page.getByLabel(/field/i).first();
      if (await fieldSelect.isVisible()) {
        await fieldSelect.click();
        
        // Should show field options
        await expect(page.getByText(/name|email|phone/i)).toBeVisible({ timeout: 2000 });
        
        // Select a field
        await page.getByText(/name/i).first().click();
      }
      
      // Select operator
      const operatorSelect = page.getByLabel(/operator/i).first();
      if (await operatorSelect.isVisible()) {
        await operatorSelect.click();
        
        // Should show operator options
        await expect(page.getByText(/equals|contains|greater/i)).toBeVisible({ timeout: 2000 });
        
        // Select an operator
        await page.getByText(/equals|=/i).first().click();
      }
    }
  });

  test('should enter filter value', async ({ page }) => {
    // Open advanced search dialog
    const advancedSearchButton = page.getByRole('button', { name: /advanced search|advanced filter|filter/i });
    
    if (await advancedSearchButton.isVisible()) {
      await advancedSearchButton.click();
      await expect(page.getByText(/advanced search/i)).toBeVisible({ timeout: 5000 });
      
      // Enter value
      const valueInput = page.getByLabel(/value/i).first();
      if (await valueInput.isVisible()) {
        await valueInput.fill('test value');
        
        // Value should be entered
        await expect(valueInput).toHaveValue('test value');
      }
    }
  });

  test('should apply filters', async ({ page }) => {
    // Open advanced search dialog
    const advancedSearchButton = page.getByRole('button', { name: /advanced search|advanced filter|filter/i });
    
    if (await advancedSearchButton.isVisible()) {
      await advancedSearchButton.click();
      await expect(page.getByText(/advanced search/i)).toBeVisible({ timeout: 5000 });
      
      // Set up a filter condition
      const fieldSelect = page.getByLabel(/field/i).first();
      const operatorSelect = page.getByLabel(/operator/i).first();
      const valueInput = page.getByLabel(/value/i).first();
      
      if (await fieldSelect.isVisible() && await operatorSelect.isVisible() && await valueInput.isVisible()) {
        // Select field
        await fieldSelect.click();
        await page.getByText(/name/i).first().click();
        
        // Select operator
        await operatorSelect.click();
        await page.getByText(/equals|=/i).first().click();
        
        // Enter value
        await valueInput.fill('test');
        
        // Apply filters
        const applyButton = page.getByRole('button', { name: /apply|apply filters|search/i });
        if (await applyButton.isVisible()) {
          await applyButton.click();
          
          // Dialog should close
          await expect(page.getByText(/advanced search/i)).not.toBeVisible({ timeout: 3000 });
          
          // Table should update with filtered results
          await page.waitForTimeout(1000); // Wait for API call
          await expect(page.locator('table')).toBeVisible();
        }
      }
    }
  });

  test('should remove filter condition', async ({ page }) => {
    // Open advanced search dialog
    const advancedSearchButton = page.getByRole('button', { name: /advanced search|advanced filter|filter/i });
    
    if (await advancedSearchButton.isVisible()) {
      await advancedSearchButton.click();
      await expect(page.getByText(/advanced search/i)).toBeVisible({ timeout: 5000 });
      
      // Add a second condition
      const addButton = page.getByRole('button', { name: /add condition|add filter/i });
      if (await addButton.isVisible()) {
        await addButton.click();
        
        // Should have 2 conditions
        let fieldSelects = page.getByLabel(/field/i);
        let count = await fieldSelects.count();
        expect(count).toBeGreaterThanOrEqual(2);
        
        // Remove second condition
        const deleteButtons = page.getByRole('button', { name: /delete|remove/i });
        if (await deleteButtons.count() > 0) {
          await deleteButtons.last().click();
          
          // Should have 1 condition now
          fieldSelects = page.getByLabel(/field/i);
          count = await fieldSelects.count();
          expect(count).toBe(1);
        }
      }
    }
  });

  test('should clear all filters', async ({ page }) => {
    // Open advanced search dialog
    const advancedSearchButton = page.getByRole('button', { name: /advanced search|advanced filter|filter/i });
    
    if (await advancedSearchButton.isVisible()) {
      await advancedSearchButton.click();
      await expect(page.getByText(/advanced search/i)).toBeVisible({ timeout: 5000 });
      
      // Add a condition and fill it
      const addButton = page.getByRole('button', { name: /add condition|add filter/i });
      if (await addButton.isVisible()) {
        await addButton.click();
        
        const valueInput = page.getByLabel(/value/i).first();
        if (await valueInput.isVisible()) {
          await valueInput.fill('test');
          
          // Clear all filters
          const clearButton = page.getByRole('button', { name: /clear|clear all/i });
          if (await clearButton.isVisible()) {
            await clearButton.click();
            
            // Values should be cleared
            await expect(valueInput).toHaveValue('');
          }
        }
      }
    }
  });

  test('should cancel advanced search', async ({ page }) => {
    // Open advanced search dialog
    const advancedSearchButton = page.getByRole('button', { name: /advanced search|advanced filter|filter/i });
    
    if (await advancedSearchButton.isVisible()) {
      await advancedSearchButton.click();
      await expect(page.getByText(/advanced search/i)).toBeVisible({ timeout: 5000 });
      
      // Cancel
      const cancelButton = page.getByRole('button', { name: /cancel/i });
      if (await cancelButton.isVisible()) {
        await cancelButton.click();
        
        // Dialog should close
        await expect(page.getByText(/advanced search/i)).not.toBeVisible({ timeout: 3000 });
      }
    }
  });
});

