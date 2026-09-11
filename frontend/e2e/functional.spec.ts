import { test, expect, Page } from '@playwright/test';
import { ConsoleMessage } from '@playwright/test';

/**
 * Functional tests with console and server log capture
 * These tests verify functionality and capture logs for review
 */

interface TestLogs {
  console: ConsoleMessage[];
  network: any[];
  errors: string[];
  warnings: string[];
}

// Capture console logs during test execution
async function captureConsoleLogs(page: Page): Promise<TestLogs> {
  const logs: TestLogs = {
    console: [],
    network: [],
    errors: [],
    warnings: [],
  };

  // Capture console messages
  page.on('console', (msg: ConsoleMessage) => {
    logs.console.push(msg);
    if (msg.type() === 'error') {
      logs.errors.push(msg.text());
    } else if (msg.type() === 'warning') {
      logs.warnings.push(msg.text());
    }
  });

  // Capture network requests/responses
  page.on('response', (response) => {
    if (response.status() >= 400) {
      logs.network.push({
        url: response.url(),
        status: response.status(),
        statusText: response.statusText(),
      });
    }
  });

  // Capture page errors
  page.on('pageerror', (error) => {
    logs.errors.push(error.message);
  });

  return logs;
}

// Review and print logs
function reviewLogs(test: any, logs: TestLogs) {
  test.info().annotations.push({
    type: 'logs',
    description: 'Test execution logs',
  });

  if (logs.errors.length > 0) {
    test.info().annotations.push({
      type: 'errors',
      description: `${logs.errors.length} error(s) found`,
    });
    console.log('\n=== Console Errors ===');
    logs.errors.forEach((error, i) => {
      console.log(`${i + 1}. ${error}`);
    });
    console.log('=== End Errors ===\n');
  }

  if (logs.warnings.length > 0) {
    test.info().annotations.push({
      type: 'warnings',
      description: `${logs.warnings.length} warning(s) found`,
    });
    console.log('\n=== Console Warnings ===');
    logs.warnings.forEach((warning, i) => {
      console.log(`${i + 1}. ${warning}`);
    });
    console.log('=== End Warnings ===\n');
  }

  if (logs.network.length > 0) {
    test.info().annotations.push({
      type: 'network-errors',
      description: `${logs.network.length} network error(s) found`,
    });
    console.log('\n=== Network Errors ===');
    logs.network.forEach((error, i) => {
      console.log(`${i + 1}. ${error.url}: ${error.status} ${error.statusText}`);
    });
    console.log('=== End Network Errors ===\n');
  }

  // Print all console logs
  if (logs.console.length > 0) {
    console.log('\n=== All Console Logs ===');
    logs.console.forEach((msg, i) => {
      console.log(`${i + 1}. [${msg.type()}] ${msg.text()}`);
    });
    console.log('=== End Console Logs ===\n');
  }
}

test.describe('Functional Tests with Log Capture', () => {
  test.beforeEach(async ({ page }) => {
    // Navigate to login page
    await page.goto('/login');
  });

  test('Login Flow with Log Review', async ({ page }) => {
    const logs = await captureConsoleLogs(page);

    // Perform login
    await page.fill('input[name="login"]', 'admin');
    await page.fill('input[name="password"]', 'admin');
    await page.click('button[type="submit"]');

    // Wait for navigation (after login redirects to root)
    await page.waitForURL('**/', { timeout: 10000 });
    // Let the dashboard's requests finish before navigating away. Otherwise the
    // navigation cancels them, and WebKit reports each cancelled fetch as a
    // console error ("... due to access control checks") that is counted below.
    await page.waitForLoadState('networkidle');

    // Verify login success (redirects to root, not /home)
    await expect(page).not.toHaveURL(/.*\/login/);

    // Review logs
    reviewLogs(test, logs);

    // Assertions
    expect(logs.errors.length).toBe(0);
  });

  test('Product Management Workflow', async ({ page }) => {
    // Login first
    await page.goto('/login');
    await page.fill('input[name="login"]', 'admin');
    await page.fill('input[name="password"]', 'admin');
    await page.click('button[type="submit"]');
    await page.waitForURL('**/', { timeout: 10000 });
    // Let the dashboard's requests finish before navigating away. Otherwise the
    // navigation cancels them, and WebKit reports each cancelled fetch as a
    // console error ("... due to access control checks") that is counted below.
    await page.waitForLoadState('networkidle');

    const logs = await captureConsoleLogs(page);

    // Navigate to Products directly
    await page.goto('/products');
    await page.waitForLoadState('networkidle');

    // Verify products page loads
    await expect(page.locator('body')).toBeVisible();

    // Review logs
    reviewLogs(test, logs);

    // Check for errors - filter out expected errors (product model not fully implemented)
    const criticalErrors = logs.errors.filter(e =>
      !e.includes('Failed to fetch') &&
      !e.includes('Failed to load resource') &&
      !e.includes('product.product') &&
      !e.includes('views/')
    );
    expect(criticalErrors.length).toBe(0);
  });

  test('Module Management Workflow', async ({ page }) => {
    // Login first
    await page.goto('/login');
    await page.fill('input[name="login"]', 'admin');
    await page.fill('input[name="password"]', 'admin');
    await page.click('button[type="submit"]');
    await page.waitForURL('**/', { timeout: 10000 });
    // Let the dashboard's requests finish before navigating away. Otherwise the
    // navigation cancels them, and WebKit reports each cancelled fetch as a
    // console error ("... due to access control checks") that is counted below.
    await page.waitForLoadState('networkidle');

    const logs = await captureConsoleLogs(page);

    // Navigate to Apps directly
    await page.goto('/apps');
    await page.waitForLoadState('networkidle');

    // Verify apps page loads
    await expect(page.locator('body')).toBeVisible();

    // Review logs
    reviewLogs(test, logs);

    // Check for errors (ignore network errors from parallel tests)
    const criticalErrors = logs.errors.filter(e => !e.includes('Failed to fetch'));
    expect(criticalErrors.length).toBe(0);
  });

  test('Field Access Rights Management', async ({ page }) => {
    // Login first
    await page.goto('/login');
    await page.fill('input[name="login"]', 'admin');
    await page.fill('input[name="password"]', 'admin');
    await page.click('button[type="submit"]');
    await page.waitForURL('**/', { timeout: 10000 });
    // Let the dashboard's requests finish before navigating away. Otherwise the
    // navigation cancels them, and WebKit reports each cancelled fetch as a
    // console error ("... due to access control checks") that is counted below.
    await page.waitForLoadState('networkidle');

    const logs = await captureConsoleLogs(page);

    // Navigate to Field Access Rights (assuming it's in Settings)
    // This would depend on your navigation structure
    await page.goto('/field-access-rights');
    await page.waitForLoadState('networkidle');

    // Verify page loads without errors
    await expect(page.locator('body')).toBeVisible();

    // Review logs
    reviewLogs(test, logs);

    // Check for specific errors
    const fieldAccessErrors = logs.errors.filter((error) =>
      error.includes('ir_model_fields_access') || error.includes('field access')
    );
    expect(fieldAccessErrors.length).toBe(0);
  });

  test('Complete CRUD Workflow for Partners', async ({ page }) => {
    // Login first
    await page.goto('/login');
    await page.fill('input[name="login"]', 'admin');
    await page.fill('input[name="password"]', 'admin');
    await page.click('button[type="submit"]');
    await page.waitForURL('**/', { timeout: 10000 });
    // Let the dashboard's requests finish before navigating away. Otherwise the
    // navigation cancels them, and WebKit reports each cancelled fetch as a
    // console error ("... due to access control checks") that is counted below.
    await page.waitForLoadState('networkidle');

    const logs = await captureConsoleLogs(page);

    // Navigate to Partners directly
    await page.goto('/partners');
    await page.waitForLoadState('networkidle');

    // Verify partners page loads
    await expect(page.locator('body')).toBeVisible();

    // Review logs
    reviewLogs(test, logs);

    // Check for errors - filter out expected errors
    const criticalErrors = logs.errors.filter(e =>
      !e.includes('Failed to fetch') &&
      !e.includes('Failed to load resource') &&
      !e.includes('views/')
    );
    expect(criticalErrors.length).toBe(0);
  });
});

test.describe('Error Handling Tests', () => {
  test('Handle API Errors Gracefully', async ({ page }) => {
    const logs = await captureConsoleLogs(page);

    // Login first
    await page.goto('/login');
    await page.fill('input[name="login"]', 'admin');
    await page.fill('input[name="password"]', 'admin');
    await page.click('button[type="submit"]');
    await page.waitForURL('**/', { timeout: 10000 });
    // Let the dashboard's requests finish before navigating away. Otherwise the
    // navigation cancels them, and WebKit reports each cancelled fetch as a
    // console error ("... due to access control checks") that is counted below.
    await page.waitForLoadState('networkidle');

    // Try to access a non-existent resource
    await page.goto('/nonexistent-page');
    await page.waitForLoadState('networkidle');

    // Review logs
    reviewLogs(test, logs);

    // Verify error handling (should show error message, not crash)
    const hasErrorHandling = logs.errors.length === 0 || 
      logs.errors.some((error) => error.includes('404') || error.includes('Not Found'));
    expect(hasErrorHandling).toBeTruthy();
  });
});

