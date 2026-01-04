import { test, expect, Page } from '@playwright/test';
import { login, filterBenignWarnings } from './helpers/auth';

test.describe('Console Error Detection', () => {
  let page: Page;
  const consoleErrors: string[] = [];
  const networkErrors: { url: string; status: number }[] = [];

  test.beforeEach(async ({ browser }) => {
    page = await browser.newPage();
    consoleErrors.length = 0;
    networkErrors.length = 0;

    // Capture console errors
    page.on('console', (msg) => {
      const type = msg.type();
      const text = msg.text();
      if (type === 'error') {
        consoleErrors.push(`[Console ${type}] ${text}`);
        console.error(`[Console ERROR] ${text}`);
      }
    });

    // Capture network errors
    page.on('response', (response) => {
      const status = response.status();
      if (status >= 400) {
        networkErrors.push({
          url: response.url(),
          status: status,
        });
        console.error(`[Network Error] ${response.url()} - Status: ${status}`);
      }
    });
  });

  test.afterEach(async () => {
    // Print all errors for debugging
    if (consoleErrors.length > 0 || networkErrors.length > 0) {
      console.log('\n=== ERRORS DETECTED ===');
      if (consoleErrors.length > 0) {
        console.log('Console Errors:');
        consoleErrors.forEach(err => console.log(`  ${err}`));
      }
      if (networkErrors.length > 0) {
        console.log('Network Errors:');
        networkErrors.forEach(err => console.log(`  ${err.url} - ${err.status}`));
      }
      console.log('========================\n');
    }
    await page.close();
  });

  test('Login page should have no console errors', async () => {
    await page.goto('/login');
    await page.waitForLoadState('networkidle');

    // Wait a bit for any async errors
    await page.waitForTimeout(2000);

    // Filter out known benign warnings
    const criticalErrors = filterBenignWarnings(consoleErrors);

    expect(criticalErrors.length).toBe(0);

    // Check for critical network errors (500, not 404s which might be expected)
    const criticalNetworkErrors = networkErrors.filter(err => err.status >= 500);
    expect(criticalNetworkErrors.length).toBe(0);
  });

  test('Partners page should have no console errors after login', async () => {
    // Login first
    await login(page);

    // Clear errors from login page
    consoleErrors.length = 0;
    networkErrors.length = 0;

    // Check if Partners menu is visible (it might not be if module not loaded)
    const partnersLink = page.locator('text=Partners').first();
    const isPartnersVisible = await partnersLink.isVisible({ timeout: 5000 }).catch(() => false);

    if (!isPartnersVisible) {
      // Navigate directly to partners page if menu not visible
      await page.goto('/partners');
    } else {
      // Navigate via menu
      await partnersLink.click();
    }

    await page.waitForLoadState('networkidle');

    // Wait for any async operations
    await page.waitForTimeout(3000);

    // Filter out known benign warnings
    const criticalErrors = filterBenignWarnings(consoleErrors);

    expect(criticalErrors.length).toBe(0);

    // Check for critical network errors (500, not 404s)
    const criticalNetworkErrors = networkErrors.filter(err => err.status >= 500);
    expect(criticalNetworkErrors.length).toBe(0);
  });

  test('Home page should have no console errors after login', async () => {
    // Login first
    await login(page);

    // Clear errors from login page
    consoleErrors.length = 0;
    networkErrors.length = 0;

    // Wait for page to fully load
    await page.waitForLoadState('networkidle');
    await page.waitForTimeout(2000);

    // Filter out known benign warnings
    const criticalErrors = filterBenignWarnings(consoleErrors);

    expect(criticalErrors.length).toBe(0);

    // Check for critical network errors (500)
    const criticalNetworkErrors = networkErrors.filter(err => err.status >= 500);
    expect(criticalNetworkErrors.length).toBe(0);
  });

  test('Settings submenu should have no console errors', async () => {
    // Login first
    await login(page);

    // Clear errors from login page
    consoleErrors.length = 0;
    networkErrors.length = 0;

    // Click on Settings menu to expand it
    const settingsMenu = page.locator('text=Settings').first();
    if (await settingsMenu.isVisible({ timeout: 5000 })) {
      await settingsMenu.click();
      await page.waitForTimeout(1000);

      // Try to click on Users submenu
      const usersLink = page.locator('text=Users').first();
      if (await usersLink.isVisible({ timeout: 3000 })) {
        await usersLink.click();
        await page.waitForLoadState('networkidle');
        await page.waitForTimeout(2000);
      }
    }

    // Filter out known benign warnings
    const criticalErrors = filterBenignWarnings(consoleErrors);

    expect(criticalErrors.length).toBe(0);

    // Check for critical network errors (500)
    const criticalNetworkErrors = networkErrors.filter(err => err.status >= 500);
    expect(criticalNetworkErrors.length).toBe(0);
  });
});
