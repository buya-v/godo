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

// Installing the CRM module is idempotent; this makes the smoke flow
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

test.describe('CRM Leads', () => {
  test.beforeAll(async () => {
    const token = await authenticate();
    await installModule(token, 'crm');
  });

  test('should display the leads list', async ({ page }) => {
    await login(page);
    await page.goto('/crm/lead');
    await page.waitForLoadState('networkidle');

    // The generic model view renders the model display name as the heading.
    await expect(
      page.getByRole('heading', { name: /leads|opportunities/i }).first(),
    ).toBeVisible({ timeout: 5000 });
    await expect(page.locator('table').first()).toBeVisible({ timeout: 5000 });
  });

  test('should create a new lead', async ({ page }) => {
    await login(page);
    await page.goto('/crm/lead');
    await page.waitForLoadState('networkidle');

    await page.getByRole('button', { name: /new/i }).first().click();
    await page.waitForURL(/\/crm\/lead\/new/);

    // crm.lead's `name` field is labelled "Opportunity".
    const nameField = page.getByLabel(/opportunity/i).first();
    await expect(nameField).toBeVisible({ timeout: 5000 });

    const leadName = `Test Lead E2E ${Date.now()}`;
    await nameField.fill(leadName);

    await page.getByRole('button', { name: /^save$/i }).click();

    // Successful save returns to the list view, which now shows the new lead.
    await page.waitForURL(/\/crm\/lead$/);
    await expect(page.getByText(leadName)).toBeVisible({ timeout: 5000 });
  });
});
