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

// Installing the Inventory module is idempotent; this makes the smoke flow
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

test.describe('Inventory', () => {
  test.beforeAll(async () => {
    const token = await authenticate();
    await installModule(token, 'inventory');
  });

  test('should display the on-hand inventory list', async ({ page }) => {
    await login(page);
    await page.goto('/stock/quant');
    await page.waitForLoadState('networkidle');

    // The generic model view renders the model display name ("Stock Quant")
    // as the heading.
    await expect(
      page.getByRole('heading', { name: /stock quant/i }).first(),
    ).toBeVisible({ timeout: 5000 });
    await expect(page.locator('table').first()).toBeVisible({ timeout: 5000 });
  });

  test('should create a new warehouse', async ({ page }) => {
    await login(page);
    await page.goto('/stock/warehouse');
    await page.waitForLoadState('networkidle');

    await page.getByRole('button', { name: /new/i }).first().click();
    await page.waitForURL(/\/stock\/warehouse\/new/);

    // stock.warehouse's `name` field is labelled "Warehouse Name" and its
    // `code` field is labelled "Short Name"; both are required.
    const nameField = page.getByLabel(/warehouse name/i).first();
    await expect(nameField).toBeVisible({ timeout: 5000 });

    const warehouseName = `Test Warehouse E2E ${Date.now()}`;
    await nameField.fill(warehouseName);

    const codeField = page.getByLabel(/short name/i).first();
    await expect(codeField).toBeVisible({ timeout: 5000 });
    await codeField.fill('E2E');

    await page.getByRole('button', { name: /^save$/i }).click();

    // Successful save returns to the list view, which now shows the warehouse.
    await page.waitForURL(/\/stock\/warehouse$/);
    await expect(page.getByText(warehouseName)).toBeVisible({ timeout: 5000 });
  });

  test('should open Transfers from the Inventory operations menu', async ({ page }) => {
    await login(page);

    // The sidebar renders each nesting level as a MUI Collapse with
    // unmountOnExit, so a child is only in the DOM once its parent is
    // expanded. MUI marks a collapsed node with an ExpandMoreIcon, so clicking
    // every such button repeatedly expands the whole tree without depending on
    // menu names (which repeat across module roots).
    const drawer = page.locator('.MuiDrawer-root').first();
    await expect(drawer).toBeVisible({ timeout: 5000 });
    for (let pass = 0; pass < 20; pass += 1) {
      const collapsed = drawer.locator(
        'div[role="button"]:has(svg[data-testid="ExpandMoreIcon"])',
      );
      const count = await collapsed.count();
      if (count === 0) break;
      for (let i = count - 1; i >= 0; i -= 1) {
        await collapsed.nth(i).click();
      }
    }

    // The Transfers entry lives under Inventory > Operations and executes the
    // stock.action_picking_tree_all window action, which routes to the
    // stock.picking list at /stock/picking.
    const transfers = drawer
      .getByRole('button', { name: 'Transfers', exact: true })
      .first();
    await expect(transfers).toBeVisible({ timeout: 5000 });
    await transfers.click();

    await page.waitForURL(/\/stock\/picking$/, { timeout: 5000 });
    // The generic model view renders the model display name ("Transfer").
    await expect(
      page.getByRole('heading', { name: /^transfer$/i }).first(),
    ).toBeVisible({ timeout: 5000 });
    await expect(page.locator('table').first()).toBeVisible({ timeout: 5000 });
  });
});
