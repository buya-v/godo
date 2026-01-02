import { test, expect, Page } from '@playwright/test';

test.describe('Products Page Console Errors', () => {
  let page: Page;
  const allConsoleMessages: Array<{ type: string; text: string; location?: string }> = [];
  const networkErrors: Array<{ url: string; status: number; method: string }> = [];
  const pageErrors: string[] = [];

  test.beforeEach(async ({ browser }) => {
    page = await browser.newPage();
    allConsoleMessages.length = 0;
    networkErrors.length = 0;
    pageErrors.length = 0;

    // Capture ALL console messages
    page.on('console', (msg) => {
      const type = msg.type();
      const text = msg.text();
      const location = msg.location();
      allConsoleMessages.push({
        type,
        text,
        location: location?.url || undefined,
      });
    });

    // Capture page errors (uncaught exceptions)
    page.on('pageerror', (error) => {
      pageErrors.push(error.message);
    });

    // Capture network errors
    page.on('response', (response) => {
      const status = response.status();
      if (status >= 400) {
        networkErrors.push({
          url: response.url(),
          status: status,
          method: response.request().method(),
        });
      }
    });
  });

  test.afterEach(async () => {
    // Print ALL errors for debugging
    console.log('\n========================================');
    console.log('=== PRODUCTS PAGE ERROR REPORT ===');
    console.log('========================================\n');

    // Page errors (most critical)
    if (pageErrors.length > 0) {
      console.log(`❌ [${pageErrors.length}] PAGE ERRORS (Uncaught Exceptions):`);
      pageErrors.forEach((err, idx) => {
        console.log(`  ${idx + 1}. ${err}`);
      });
      console.log('');
    }

    // Console errors
    const consoleErrors = allConsoleMessages.filter(m => m.type === 'error');
    if (consoleErrors.length > 0) {
      console.log(`❌ [${consoleErrors.length}] CONSOLE ERRORS:`);
      consoleErrors.forEach((err, idx) => {
        console.log(`  ${idx + 1}. ${err.text}`);
        if (err.location) {
          console.log(`     → ${err.location}`);
        }
      });
      console.log('');
    }

    // Console warnings
    const consoleWarnings = allConsoleMessages.filter(m => m.type === 'warning');
    if (consoleWarnings.length > 0) {
      console.log(`⚠️  [${consoleWarnings.length}] CONSOLE WARNINGS:`);
      consoleWarnings.slice(0, 20).forEach((warn, idx) => {
        console.log(`  ${idx + 1}. ${warn.text}`);
      });
      if (consoleWarnings.length > 20) {
        console.log(`  ... and ${consoleWarnings.length - 20} more warnings`);
      }
      console.log('');
    }

    // Network errors
    if (networkErrors.length > 0) {
      console.log(`🌐 [${networkErrors.length}] NETWORK ERRORS (400+):`);
      networkErrors.forEach((err, idx) => {
        console.log(`  ${idx + 1}. ${err.method} ${err.url}`);
        console.log(`     Status: ${err.status}`);
      });
      console.log('');
    }

    // Summary
    const criticalCount = pageErrors.length + consoleErrors.length;
    const networkErrorCount = networkErrors.filter(e => e.status >= 500).length;
    
    console.log('=== SUMMARY ===');
    console.log(`Critical Errors: ${criticalCount}`);
    console.log(`Network Errors (500+): ${networkErrorCount}`);
    console.log(`Total Warnings: ${consoleWarnings.length}`);
    console.log('========================================\n');

    await page.close();
  });

  test('Products page - capture ALL errors', async () => {
    // Login first
    await page.goto('http://localhost:4000/login', { waitUntil: 'networkidle', timeout: 30000 });
    await page.waitForTimeout(2000);
    
    await page.fill('input[name="login"]', 'admin');
    await page.fill('input[name="password"]', 'admin');
    await page.click('button[type="submit"]');
    await page.waitForURL('**/home', { timeout: 15000 });
    await page.waitForTimeout(2000);

    // Clear messages from login
    allConsoleMessages.length = 0;
    networkErrors.length = 0;
    pageErrors.length = 0;

    // Navigate to Products page
    console.log('Navigating to Products page...');
    await page.click('text=Products');
    await page.waitForURL('**/products', { timeout: 15000 });
    
    // Wait for page to fully load and all async operations
    await page.waitForLoadState('networkidle', { timeout: 30000 });
    await page.waitForTimeout(5000); // Wait for all async operations to complete

    // Try to interact with the page to trigger any lazy-loaded errors
    try {
      const newButton = page.locator('text=New').first();
      if (await newButton.isVisible({ timeout: 5000 })) {
        // Page loaded, check for any visible errors
        const errorElements = await page.locator('[role="alert"], .error, .MuiAlert-root').count();
        if (errorElements > 0) {
          console.log(`Found ${errorElements} error elements on page`);
        }
      }
    } catch (e) {
      // Ignore - page might not have loaded fully
    }

    // Don't fail the test - just report all errors
    // This allows us to see what errors exist
  });
});

