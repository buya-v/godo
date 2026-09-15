import { test, expect } from '@playwright/test';
import { execSync } from 'node:child_process';
import { login } from './helpers/auth';

/**
 * MAIL-001i — the chatter, exercised through the browser.
 *
 * The frontend had no message UI at all before this slice. This suite opens a
 * seeded res.partner's form, posts a message through the composer, checks the
 * message is listed with its author, reloads and checks it is still there, and
 * removes every row it created in afterAll via psql (same pattern as
 * action-stack.spec.ts).
 */

const API_BASE = 'http://localhost:8081';
const psql = (sql: string): void => {
  execSync('docker exec -i godo-postgres psql -U godo -d godo -v ON_ERROR_STOP=1 -q', {
    input: sql,
    encoding: 'utf8',
  });
};

async function apiLogin(): Promise<string> {
  const res = await fetch(`${API_BASE}/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ login: 'admin', password: 'admin' }),
  });
  if (!res.ok) {
    throw new Error(`auth login failed: ${res.status} ${await res.text()}`);
  }
  const body = (await res.json()) as { token: string };
  return body.token;
}

async function createRecord(token: string, model: string, data: Record<string, unknown>): Promise<number> {
  const res = await fetch(`${API_BASE}/api/v1/${model}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', Authorization: `Bearer ${token}` },
    body: JSON.stringify(data),
  });
  const body = (await res.json().catch(() => ({}))) as { id?: number };
  if (!res.ok || !body.id) {
    throw new Error(`create ${model} failed: ${res.status} ${JSON.stringify(body)}`);
  }
  return body.id;
}

test.describe.configure({ timeout: 60_000 });

test.describe('MAIL-001i chatter', () => {
  let prefix = '';
  let partnerId = 0;

  test.beforeAll(async () => {
    const token = await apiLogin();
    // Browser projects run in parallel workers that can start in the same
    // millisecond; a time-only prefix then collides, so a search finds another
    // worker's record and its afterAll deletes ours. Add the worker index and a
    // random tail so every worker seeds its own names.
    prefix = `ZQ7CHAT${Date.now().toString(36)}w${process.env.TEST_WORKER_INDEX ?? '0'}${Math.random().toString(36).slice(2, 6)}`;
    partnerId = await createRecord(token, 'res.partner', {
      name: `${prefix} Partner`,
      email: `${prefix}@e2e.local`,
      is_company: false,
      active: true,
    });
  });

  test.afterAll(async () => {
    if (!partnerId) {
      return;
    }
    // Raw SQL skips the ORM unlink that would delete the thread, so remove the
    // partner's messages and followers before the partner itself.
    psql(`
      DELETE FROM mail_message WHERE model = 'res.partner' AND res_id = ${partnerId};
      DELETE FROM mail_followers WHERE res_model = 'res.partner' AND res_id = ${partnerId};
      DELETE FROM res_partner WHERE id = ${partnerId};
    `);
  });

  test('posts a message and it survives a reload', async ({ page }) => {
    await login(page);
    await page.goto(`/res/partner/${partnerId}/edit`);
    // A saved record's form keeps the chatter's live bus stream open, so the network
    // never goes idle there; wait for the page load and then for the element below.
    await page.waitForLoadState('load');

    const composer = page.getByTestId('chatter-composer-input');
    await expect(composer).toBeVisible({ timeout: 15000 });

    const body = `ZQ7 hello ${prefix}`;
    await composer.fill(body);
    await page.getByTestId('chatter-post-button').click();

    const posted = page.getByTestId('chatter-message').filter({ hasText: body });
    await expect(posted.first()).toBeVisible({ timeout: 15000 });
    await expect(posted.first()).toContainText('Administrator');

    await page.reload();
    const afterReload = page.getByTestId('chatter-message').filter({ hasText: body });
    await expect(afterReload.first()).toBeVisible({ timeout: 15000 });
    await expect(afterReload.first()).toContainText('Administrator');
  });
});
