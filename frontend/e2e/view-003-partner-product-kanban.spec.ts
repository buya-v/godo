import { test, expect, type Page } from '@playwright/test';
import { login } from './helpers/auth';

/**
 * VIEW-003 -- the res.partner and product.product kanban views opened through
 * the browser. The pinned Odoo 18 reference defines a kanban arch for both
 * models, and godo's Partners and Products window actions now advertise kanban
 * (modules/base/data/actions.xml, modules/product/data/actions.xml; the arches
 * themselves come from core migration 000052).
 *
 * The Partners and Products screens are dedicated React pages whose kanban
 * toggle already existed, and godo's KanbanView does not read the arch, so this
 * suite pins only that each view opens and renders its board. The arch field
 * sets are pinned against the reference by internal/compatdiff
 * (view_arch_differential_test.go for res.partner, and
 * view_arch_extended_differential_test.go for product.product). Read-only: no
 * records are created.
 */

const toggleView = (page: Page, icon: string) =>
  page.getByTestId(icon).locator('xpath=ancestor::button[1]');

test.describe.configure({ mode: 'serial', timeout: 60_000 });

test.describe('VIEW-003 res.partner and product.product kanban views', () => {
  test('res.partner kanban view opens', async ({ page }) => {
    await login(page);
    await page.goto('/partners');
    await page.waitForLoadState('networkidle');

    await toggleView(page, 'ViewKanbanIcon').click();
    await expect(page.getByRole('heading', { name: 'Kanban Board' })).toBeVisible({ timeout: 15000 });
  });

  test('product.product kanban view opens', async ({ page }) => {
    await login(page);
    await page.goto('/products');
    await page.waitForLoadState('networkidle');

    await toggleView(page, 'ViewKanbanIcon').click();
    await expect(page.getByRole('heading', { name: 'Kanban Board' })).toBeVisible({ timeout: 15000 });
  });
});
