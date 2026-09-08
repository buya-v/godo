import { test, expect } from '@playwright/test';
import { login } from './helpers/auth';

const API_BASE = 'http://localhost:8081';

async function authenticate(): Promise<string> {
  const response = await fetch(`${API_BASE}/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ login: 'admin', password: 'admin' }),
  });
  if (!response.ok) {
    throw new Error(`authentication failed: ${response.status}`);
  }
  const data = await response.json();
  return data.token;
}

// Installing the Accounting module is idempotent; this makes the smoke flow
// self-contained on a fresh database and a no-op when already installed.
async function installModule(token: string, name: string): Promise<void> {
  const response = await fetch(`${API_BASE}/api/v1/modules/${name}/install`, {
    method: 'POST',
    headers: { Authorization: `Bearer ${token}` },
  });
  if (!response.ok) {
    throw new Error(`install ${name}: ${response.status} ${await response.text()}`);
  }
}

test.describe('Accounting', () => {
  test.beforeAll(async () => {
    const token = await authenticate();
    await installModule(token, 'accounting');
  });

  test('should display the chart of accounts list', async ({ page }) => {
    await login(page);
    await page.goto('/account/account');
    await page.waitForLoadState('networkidle');

    // The generic model view renders the model display name ("Account")
    // as the heading.
    await expect(
      page.getByRole('heading', { name: /^account$/i }).first(),
    ).toBeVisible({ timeout: 5000 });
    await expect(page.locator('table').first()).toBeVisible({ timeout: 5000 });
  });

  test('should create a new account', async ({ page }) => {
    await login(page);
    await page.goto('/account/account');
    await page.waitForLoadState('networkidle');

    await page.getByRole('button', { name: /new/i }).first().click();
    await page.waitForURL(/\/account\/account\/new/);

    // account.account's `code` and `name` fields are both required; they are
    // labelled "Code" and "Account Name" respectively.
    const codeField = page.getByLabel(/^code$/i).first();
    await expect(codeField).toBeVisible({ timeout: 5000 });

    const code = `E2E${Date.now().toString().slice(-6)}`;
    await codeField.fill(code);

    const nameField = page.getByLabel(/account name/i).first();
    await expect(nameField).toBeVisible({ timeout: 5000 });
    const accountName = `Test Account E2E ${Date.now()}`;
    await nameField.fill(accountName);

    await page.getByRole('button', { name: /^save$/i }).click();

    // Successful save returns to the list view, which now shows the new account.
    await page.waitForURL(/\/account\/account$/);
    await expect(page.getByText(accountName)).toBeVisible({ timeout: 5000 });
  });
});
