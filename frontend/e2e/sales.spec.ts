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

// Installing the Sales module is idempotent; this makes the smoke flow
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

// sale.order.partner_id is required, so seed a unique customer the create flow
// can reliably select from the many2one autocomplete.
async function createPartner(token: string, name: string): Promise<void> {
  const response = await fetch(`${API_BASE}/api/v1/res.partner`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ name, is_company: true }),
  });
  if (!response.ok) {
    throw new Error(`create partner: ${response.status} ${await response.text()}`);
  }
}

let partnerName = '';

test.describe('Sales Orders', () => {
  test.beforeAll(async () => {
    const token = await authenticate();
    await installModule(token, 'sales');
    partnerName = `Sales Customer E2E ${Date.now()}`;
    await createPartner(token, partnerName);
  });

  test('should display the sales orders list', async ({ page }) => {
    await login(page);
    await page.goto('/sale/order');
    await page.waitForLoadState('networkidle');

    // The generic model view renders the model display name ("Sales Order")
    // as the heading.
    await expect(
      page.getByRole('heading', { name: /sales order/i }).first(),
    ).toBeVisible({ timeout: 5000 });
    await expect(page.locator('table').first()).toBeVisible({ timeout: 5000 });
  });

  test('should create a new sale order', async ({ page }) => {
    await login(page);
    await page.goto('/sale/order');
    await page.waitForLoadState('networkidle');

    await page.getByRole('button', { name: /new/i }).first().click();
    await page.waitForURL(/\/sale\/order\/new/);

    // sale.order's `name` field is labelled "Order Reference".
    const nameField = page.getByLabel(/order reference/i).first();
    await expect(nameField).toBeVisible({ timeout: 5000 });

    const orderName = `Test Sale Order E2E ${Date.now()}`;
    await nameField.fill(orderName);

    // sale.order's `partner_id` is a required many2one labelled "Customer".
    // It renders as an MUI Autocomplete whose visible textbox carries
    // role="combobox" and exposes the "Customer" label as its accessible name.
    // Select on role + accessible name so the locator resolves to the visible
    // input (rather than a hidden native input) and is not intercepted by the
    // sticky header.
    const customerField = page.getByRole('combobox', { name: /customer/i });
    await expect(customerField).toBeVisible({ timeout: 5000 });
    // The form renders a sticky header; scroll the autocomplete into the
    // vertical center so the click is not intercepted by it.
    await customerField.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    await customerField.click();
    await customerField.fill(partnerName);
    await page.getByRole('option', { name: partnerName }).click();

    await page.getByRole('button', { name: /^save$/i }).click();

    // Successful save returns to the list view, which now shows the new order.
    await page.waitForURL(/\/sale\/order$/);
    await expect(page.getByText(orderName)).toBeVisible({ timeout: 5000 });
  });
});
