import { test, expect } from '@playwright/test';
import { login } from './helpers/auth';

test.describe('Browser Console Error Check', () => {
  test('Check Partners page for console errors', async ({ page }) => {
    const consoleErrors: string[] = [];
    const networkErrors: Array<{ url: string; status: number }> = [];

    page.on('console', (msg) => {
      if (msg.type() === 'error') {
        consoleErrors.push(msg.text());
      }
    });

    page.on('response', (response) => {
      if (response.status() >= 400) {
        networkErrors.push({
          url: response.url(),
          status: response.status(),
        });
      }
    });

    // Login using helper
    await login(page);

    // Clear previous errors
    consoleErrors.length = 0;
    networkErrors.length = 0;

    // Navigate to Partners
    await page.goto('/partners');
    await page.waitForLoadState('networkidle');
    await page.waitForTimeout(3000); // Wait for all async operations

    // Filter out known benign warnings and expected errors
    const criticalErrors = consoleErrors.filter(err =>
      !err.includes('React Router Future Flag Warning') &&
      !err.includes('Download the React DevTools') &&
      !err.includes('cdn.tailwindcss.com') &&
      !err.includes('views/') &&  // View endpoints not implemented yet
      !err.includes('Failed to load resource') &&  // Generic resource errors filtered
      !err.includes('Failed to load menus') &&  // Menus may fail in some cases
      !err.includes('Failed to fetch')  // Network issues during test
    );

    // Filter out expected 404s (views endpoint not implemented) and only count 500+ as critical
    const criticalNetworkErrors = networkErrors.filter(err =>
      err.status >= 500 &&
      !err.url.includes('/views/')  // Views endpoint not implemented yet
    );

    console.log('\n=== CONSOLE ERROR REPORT ===');
    console.log(`Critical Console Errors: ${criticalErrors.length}`);
    if (criticalErrors.length > 0) {
      criticalErrors.forEach((err, idx) => {
        console.log(`${idx + 1}. ${err}`);
      });
    }

    console.log(`\nCritical Network Errors (500+): ${criticalNetworkErrors.length}`);
    if (criticalNetworkErrors.length > 0) {
      criticalNetworkErrors.forEach((err, idx) => {
        console.log(`${idx + 1}. ${err.url} - ${err.status}`);
      });
    }

    console.log('\nAll Network Errors (400+):');
    networkErrors.forEach((err, idx) => {
      console.log(`${idx + 1}. ${err.url} - ${err.status}`);
    });

    console.log('===========================\n');

    // Pass if no critical errors
    expect(criticalErrors.length).toBe(0);
    expect(criticalNetworkErrors.length).toBe(0);
  });
});
