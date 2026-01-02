import { test, expect, Page } from '@playwright/test';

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
    const criticalErrors = consoleErrors.filter(err => 
      !err.includes('React Router Future Flag Warning') &&
      !err.includes('Download the React DevTools')
    );
    
    expect(criticalErrors.length).toBe(0);
    
    // Check for critical network errors (500, not 404s which might be expected)
    const criticalNetworkErrors = networkErrors.filter(err => err.status >= 500);
    expect(criticalNetworkErrors.length).toBe(0);
  });

  test('Partners page should have no console errors after login', async () => {
    // Login first
    await page.goto('/login');
    await page.fill('input[name="login"]', 'admin');
    await page.fill('input[name="password"]', 'admin');
    await page.click('button[type="submit"]');
    await page.waitForURL('**/home');
    
    // Clear errors from login page
    consoleErrors.length = 0;
    networkErrors.length = 0;
    
    // Navigate to Partners
    await page.click('text=Partners');
    await page.waitForURL('**/partners');
    await page.waitForLoadState('networkidle');
    
    // Wait for any async operations
    await page.waitForTimeout(3000);
    
    // Filter out known benign warnings
    const criticalErrors = consoleErrors.filter(err => 
      !err.includes('React Router Future Flag Warning') &&
      !err.includes('Download the React DevTools')
    );
    
    expect(criticalErrors.length).toBe(0);
    
    // Check for critical network errors (500, not 404s)
    const criticalNetworkErrors = networkErrors.filter(err => err.status >= 500);
    expect(criticalNetworkErrors.length).toBe(0);
  });

  test('Products page should handle missing module gracefully', async () => {
    // Login first
    await page.goto('/login');
    await page.fill('input[name="login"]', 'admin');
    await page.fill('input[name="password"]', 'admin');
    await page.click('button[type="submit"]');
    await page.waitForURL('**/home');
    
    // Clear errors from login page
    consoleErrors.length = 0;
    networkErrors.length = 0;
    
    // Navigate to Products
    await page.click('text=Products');
    await page.waitForURL('**/products');
    await page.waitForLoadState('networkidle');
    
    // Wait for any async operations
    await page.waitForTimeout(3000);
    
    // Filter out known benign warnings and expected product table errors
    const criticalErrors = consoleErrors.filter(err => 
      !err.includes('React Router Future Flag Warning') &&
      !err.includes('Download the React DevTools') &&
      !err.includes('product_product') // Expected if module not installed
    );
    
    expect(criticalErrors.length).toBe(0);
  });

  test('Home page should have no console errors after login', async () => {
    // Login first
    await page.goto('/login');
    await page.fill('input[name="login"]', 'admin');
    await page.fill('input[name="password"]', 'admin');
    await page.click('button[type="submit"]');
    await page.waitForURL('**/home');
    
    // Clear errors from login page
    consoleErrors.length = 0;
    networkErrors.length = 0;
    
    // Wait for page to fully load
    await page.waitForLoadState('networkidle');
    await page.waitForTimeout(2000);
    
    // Filter out known benign warnings
    const criticalErrors = consoleErrors.filter(err => 
      !err.includes('React Router Future Flag Warning') &&
      !err.includes('Download the React DevTools')
    );
    
    expect(criticalErrors.length).toBe(0);
    
    // Check for critical network errors (500)
    const criticalNetworkErrors = networkErrors.filter(err => err.status >= 500);
    expect(criticalNetworkErrors.length).toBe(0);
  });
});

