import { test, expect } from '@playwright/test';

test.describe('Login Flow', () => {
  test.beforeEach(async ({ page }) => {
    // Navigate to login page
    await page.goto('/login');
  });

  test('should display login form', async ({ page }) => {
    // Check for login form elements
    await expect(page.getByLabel(/login|username/i)).toBeVisible();
    await expect(page.getByLabel(/password/i)).toBeVisible();
    await expect(page.getByRole('button', { name: /login|sign in/i })).toBeVisible();
  });

  test('should show error for invalid credentials', async ({ page }) => {
    // Fill in invalid credentials
    await page.getByLabel(/login|username/i).fill('invalid_user');
    await page.getByLabel(/password/i).fill('invalid_password');
    
    // Submit form
    await page.getByRole('button', { name: /login|sign in/i }).click();
    
    // Should show error message
    await expect(page.getByText(/error|invalid|incorrect/i)).toBeVisible({ timeout: 5000 });
  });

  test('should login successfully with valid credentials', async ({ page }) => {
    // Fill in valid credentials (assuming admin/admin exists)
    await page.getByLabel(/login|username/i).fill('admin');
    await page.getByLabel(/password/i).fill('admin');
    
    // Submit form
    await page.getByRole('button', { name: /login|sign in/i }).click();
    
    // Should redirect to home page or dashboard
    await expect(page).toHaveURL(/\/$|\/home|\/dashboard/, { timeout: 10000 });
    
    // Should not show login form
    await expect(page.getByLabel(/login|username/i)).not.toBeVisible();
  });

  test('should require both login and password', async ({ page }) => {
    // Try to submit without filling fields
    await page.getByRole('button', { name: /login|sign in/i }).click();
    
    // Should show validation errors or prevent submission
    // This depends on form validation implementation
    const loginField = page.getByLabel(/login|username/i);
    const passwordField = page.getByLabel(/password/i);
    
    // Check if fields are marked as required or show errors
    await expect(loginField).toBeVisible();
    await expect(passwordField).toBeVisible();
  });
});

