import { test, expect, Page } from '@playwright/test';

test.describe('Capture All Console Errors', () => {
  let page: Page;
  const allErrors: Array<{ type: string; text: string; url?: string }> = [];
  const networkErrors: Array<{ url: string; status: number; statusText: string }> = [];

  test.beforeEach(async ({ browser }) => {
    page = await browser.newPage();
    allErrors.length = 0;
    networkErrors.length = 0;

    // Capture ALL console messages
    page.on('console', (msg) => {
      const type = msg.type();
      const text = msg.text();
      const location = msg.location();
      
      allErrors.push({
        type,
        text,
        url: location?.url || undefined,
      });
    });

    // Capture page errors
    page.on('pageerror', (error) => {
      allErrors.push({
        type: 'pageerror',
        text: error.message,
        url: error.stack?.split('\n')[1] || undefined,
      });
    });

    // Capture network errors
    page.on('response', (response) => {
      const status = response.status();
      if (status >= 400) {
        networkErrors.push({
          url: response.url(),
          status: status,
          statusText: response.statusText(),
        });
      }
    });
  });

  test.afterEach(async () => {
    // Print all errors
    console.log('\n=== ALL ERRORS DETECTED ===');
    
    // Group by type
    const errors = allErrors.filter(e => e.type === 'error');
    const warnings = allErrors.filter(e => e.type === 'warning');
    const pageErrors = allErrors.filter(e => e.type === 'pageerror');
    
    if (errors.length > 0) {
      console.log(`\n[${errors.length}] Console Errors:`);
      errors.forEach((err, idx) => {
        console.log(`  ${idx + 1}. ${err.text}`);
        if (err.url) console.log(`     URL: ${err.url}`);
      });
    }
    
    if (pageErrors.length > 0) {
      console.log(`\n[${pageErrors.length}] Page Errors:`);
      pageErrors.forEach((err, idx) => {
        console.log(`  ${idx + 1}. ${err.text}`);
        if (err.url) console.log(`     URL: ${err.url}`);
      });
    }
    
    if (warnings.length > 0) {
      console.log(`\n[${warnings.length}] Warnings (non-critical):`);
      warnings.slice(0, 10).forEach((warn, idx) => {
        console.log(`  ${idx + 1}. ${warn.text}`);
      });
      if (warnings.length > 10) {
        console.log(`  ... and ${warnings.length - 10} more warnings`);
      }
    }
    
    if (networkErrors.length > 0) {
      console.log(`\n[${networkErrors.length}] Network Errors:`);
      networkErrors.forEach((err, idx) => {
        console.log(`  ${idx + 1}. ${err.url} - ${err.status} ${err.statusText}`);
      });
    }
    
    console.log('========================\n');
    
    await page.close();
  });

  test('Login page - capture all errors', async () => {
    await page.goto('/login', { waitUntil: 'networkidle' });
    await page.waitForTimeout(3000); // Wait for all async operations
    
    // Filter out known benign messages
    const criticalErrors = allErrors.filter(err => 
      err.type === 'error' && 
      !err.text.includes('React Router Future Flag Warning') &&
      !err.text.includes('Download the React DevTools')
    );
    
    console.log(`\nCritical errors found: ${criticalErrors.length}`);
    
    // Don't fail the test, just report
    if (criticalErrors.length > 0 || networkErrors.filter(e => e.status >= 500).length > 0) {
      console.log('❌ ERRORS FOUND - see details above');
    } else {
      console.log('✅ No critical errors');
    }
  });

  test('Partners page - capture all errors after login', async () => {
    // Login first
    await page.goto('/login', { waitUntil: 'networkidle' });
    await page.fill('input[name="login"]', 'admin');
    await page.fill('input[name="password"]', 'admin');
    await page.click('button[type="submit"]');
    // Wait for redirect after login - app uses / as home, not /home
    await page.waitForURL(/\/$|\/home|\/partners|\/companies/, { timeout: 15000 });

    // Clear errors from login
    allErrors.length = 0;
    networkErrors.length = 0;

    // Navigate to Partners - use direct navigation instead of clicking
    await page.goto('/partners');
    await page.waitForLoadState('networkidle');
    await page.waitForTimeout(3000);

    // Filter critical errors - also filter out resource load errors and views endpoint
    const criticalErrors = allErrors.filter(err =>
      err.type === 'error' &&
      !err.text.includes('React Router Future Flag Warning') &&
      !err.text.includes('Download the React DevTools') &&
      !err.text.includes('Failed to load resource') &&
      !err.text.includes('views/')
    );

    // Filter network errors - exclude views endpoint 404s
    const criticalNetworkErrors = networkErrors.filter(e =>
      e.status >= 500 &&
      !e.url.includes('/views/')
    );

    console.log(`\nCritical errors found: ${criticalErrors.length}`);

    if (criticalErrors.length > 0 || criticalNetworkErrors.length > 0) {
      console.log('❌ ERRORS FOUND - see details above');
    } else {
      console.log('✅ No critical errors');
    }
  });

  test('Home page - capture all errors after login', async () => {
    // Login first
    await page.goto('/login', { waitUntil: 'networkidle' });
    await page.fill('input[name="login"]', 'admin');
    await page.fill('input[name="password"]', 'admin');
    await page.click('button[type="submit"]');
    // Wait for redirect after login - app uses / as home, not /home
    await page.waitForURL(/\/$|\/home|\/partners|\/companies/, { timeout: 15000 });

    // Clear errors from login
    allErrors.length = 0;
    networkErrors.length = 0;

    // Wait for page to fully load
    await page.waitForLoadState('networkidle');
    await page.waitForTimeout(3000);
    
    // Filter critical errors
    const criticalErrors = allErrors.filter(err => 
      err.type === 'error' && 
      !err.text.includes('React Router Future Flag Warning') &&
      !err.text.includes('Download the React DevTools')
    );
    
    console.log(`\nCritical errors found: ${criticalErrors.length}`);
    
    if (criticalErrors.length > 0 || networkErrors.filter(e => e.status >= 500).length > 0) {
      console.log('❌ ERRORS FOUND - see details above');
    } else {
      console.log('✅ No critical errors');
    }
  });
});

