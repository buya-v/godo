import { test, expect } from '@playwright/test';
import { execSync } from 'node:child_process';
import { login } from './helpers/auth';

/**
 * MAIL-002e — the chatter's followers section, exercised through the browser.
 *
 * Opens a seeded res.partner's form, checks the Followers heading and its
 * count, clicks the Follow/Unfollow control (message_subscribe /
 * message_unsubscribe) and checks the follower list, the count and the
 * button's label follow the state both ways. Every row created here is removed
 * in afterAll via psql (same pattern as chatter-activity.spec.ts).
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

test.describe.configure({ timeout: 90_000 });

test.describe('MAIL-002e chatter followers', () => {
  let prefix = '';
  let partnerId = 0;

  test.beforeAll(async () => {
    const token = await apiLogin();
    // Parallel workers can start in the same millisecond, so include the worker
    // index and a random tail to keep each worker's record distinct.
    prefix = `ZQ7FOL${Date.now().toString(36)}w${process.env.TEST_WORKER_INDEX ?? '0'}${Math.random().toString(36).slice(2, 6)}`;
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
    // Raw SQL skips the ORM unlink, so remove the thread and any notification
    // it produced before the partner itself.
    psql(`
      DELETE FROM mail_message WHERE model = 'res.partner' AND res_id = ${partnerId};
      DELETE FROM mail_followers WHERE res_model = 'res.partner' AND res_id = ${partnerId};
      DELETE FROM bus_bus
       WHERE channel = 'res.partner,${partnerId}'
          OR (message->>'model' = 'res.partner' AND message->>'res_id' = '${partnerId}');
      DELETE FROM res_partner WHERE id = ${partnerId};
    `);
  });

  test('shows the followers and follows and unfollows from the chatter', async ({ page }) => {
    await login(page);
    await page.goto(`/res/partner/${partnerId}/edit`);
    // A saved record's form keeps the chatter's live bus stream open, so the
    // network never goes idle; wait for the page load and then the element.
    await page.waitForLoadState('load');

    const followButton = page.getByTestId('chatter-follow-button');
    await expect(followButton).toBeVisible({ timeout: 15000 });

    // Creating the record made its creator -- the signed-in admin -- follow it,
    // so the chatter starts following, lists that follower, and offers Unfollow.
    const followersSection = followButton.locator('xpath=../..');
    const heading = followersSection.getByText(/^Followers( \(\d+\))?$/);
    await expect(heading).toHaveText('Followers (1)', { timeout: 15000 });
    await expect(followersSection.getByText('Administrator', { exact: true })).toBeVisible();
    await expect(followButton).toHaveText('Unfollow');

    // Unfollow: message_unsubscribe removes the row, the count goes and the
    // button flips to Follow.
    await followButton.click();
    await expect(heading).toHaveText('Followers', { timeout: 15000 });
    await expect(followersSection.getByText('Administrator', { exact: true })).toHaveCount(0);
    await expect(followersSection.getByText('No followers', { exact: true })).toBeVisible();
    await expect(followButton).toHaveText('Follow');

    // Follow again: message_subscribe lists admin once more and the count
    // returns.
    await followButton.click();
    await expect(heading).toHaveText('Followers (1)', { timeout: 15000 });
    await expect(followersSection.getByText('Administrator', { exact: true })).toBeVisible();
    await expect(followButton).toHaveText('Unfollow');
  });
});
