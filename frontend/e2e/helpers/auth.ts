import { Page } from '@playwright/test';

/**
 * Login helper for E2E tests
 * Handles login and waits for navigation to complete
 */
export async function login(page: Page, username = 'admin', password = 'admin'): Promise<void> {
  // The login form submits through a controlled React form, so under heavy
  // parallel load the submit click can occasionally be swallowed before its
  // handlers are attached, leaving the page on /login. Start the URL wait
  // before the click (so a fast navigation is never missed) and retry the
  // form a couple of times to absorb that transient race.
  const attempts = 3;
  for (let attempt = 0; attempt < attempts; attempt++) {
    try {
      await page.goto('/login');
      await page.waitForLoadState('networkidle');

      // Fill login form - use name selectors which are more reliable
      await page.fill('input[name="login"]', username);
      await page.fill('input[name="password"]', password);

      // Wait for the authenticated route.  Different suites intentionally
      // land on different modules, so keying this to a short allow-list is
      // brittle; the invariant is simply that the login route has been
      // replaced.
      await Promise.all([
        page.waitForURL(url => !url.pathname.endsWith('/login'), { timeout: 15000 }),
        page.click('button[type="submit"]'),
      ]);

      // Wait for the page to stabilize
      await page.waitForLoadState('networkidle');
      return;
    } catch (error) {
      if (attempt === attempts - 1) {
        throw error;
      }
    }
  }
}

/**
 * Navigate to a page using the sidebar menu
 * Handles dynamic menu URLs (action-based routing)
 */
export async function navigateToMenu(page: Page, menuText: string): Promise<void> {
  // Click on the menu item
  const menuItem = page.locator(`text="${menuText}"`).first();

  // Wait for menu to be visible and clickable
  await menuItem.waitFor({ state: 'visible', timeout: 10000 });
  await menuItem.click();

  // Wait for navigation to complete
  await page.waitForLoadState('networkidle');
}

/**
 * Wait for table to load with data
 */
export async function waitForTableData(page: Page, timeout = 10000): Promise<void> {
  // Wait for table to be visible
  const table = page.locator('table').first();
  await table.waitFor({ state: 'visible', timeout });

  // Wait for at least one data row (not just header)
  await page.waitForSelector('table tbody tr', { timeout });
}

/**
 * Get URL patterns for common pages
 * These handle both static routes (/partners) and dynamic action routes (/res/partner)
 */
export const urlPatterns = {
  home: /\/$|\/home/,
  partners: /\/partners|\/res\/partner/,
  products: /\/products|\/product/,
  companies: /\/companies|\/res\.company/,
  users: /\/users|\/res\/users/,
  groups: /\/groups|\/res\/groups/,
  apps: /\/apps/,
  settings: /\/settings/,
};

/**
 * Filter out known benign console warnings and expected errors
 */
export function filterBenignWarnings(errors: string[]): string[] {
  return errors.filter(err =>
    !err.includes('React Router Future Flag Warning') &&
    !err.includes('Download the React DevTools') &&
    !err.includes('Vite') && // Vite HMR messages
    !err.includes('WebSocket') && // WebSocket connection messages in dev
    !err.includes('Failed to load resource') && // 404s for missing endpoints are expected during dev
    !err.includes('Failed to load menus') && // Menu loading can fail if not authenticated
    !err.includes('views/') && // View API endpoints not fully implemented yet
    !err.includes('product_product') // Expected if product module not installed
  );
}
