import { test, expect } from '@playwright/test';
import { execSync } from 'node:child_process';
import { login } from './helpers/auth';

/**
 * BUS-001b — the frontend reads the bus: the chatter updates live.
 *
 * One logged-in browser context (so both pages share the admin token and its
 * bus channel) opens the same res.partner form twice. A message posted in the
 * first page must appear in the second without the second ever being
 * navigated or reloaded. Every row created here is removed in afterAll.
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

test.describe('BUS-001b live chatter', () => {
  let prefix = '';
  let partnerId = 0;

  test.beforeAll(async () => {
    const token = await apiLogin();
    // Parallel workers can start in the same millisecond, so include the worker
    // index and a random tail to keep each worker's record distinct.
    prefix = `ZQ7LIVE${Date.now().toString(36)}w${process.env.TEST_WORKER_INDEX ?? '0'}${Math.random().toString(36).slice(2, 6)}`;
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
    // Raw SQL skips the ORM unlink, so remove the thread and the notifications
    // it produced before the partner itself. A notification posted by admin
    // lives on admin's channel but references this partner, so match both.
    psql(`
      DELETE FROM mail_message WHERE model = 'res.partner' AND res_id = ${partnerId};
      DELETE FROM mail_followers WHERE res_model = 'res.partner' AND res_id = ${partnerId};
      DELETE FROM bus_bus
       WHERE channel = 'res.partner,${partnerId}'
          OR (message->>'model' = 'res.partner' AND message->>'res_id' = '${partnerId}');
      DELETE FROM res_partner WHERE id = ${partnerId};
    `);
  });

  test('a message posted in one page appears in another without a reload', async ({ browser }) => {
    const context = await browser.newContext();
    try {
      // Page one: sign in and open the chatter, opening the shared bus stream.
      const sender = await context.newPage();
      await login(sender);
      await sender.goto(`/res/partner/${partnerId}/edit`);
      const composer = sender.getByTestId('chatter-composer-input');
      await expect(composer).toBeVisible({ timeout: 15000 });

      // Page two: same context, so the same token and bus channel.
      const viewer = await context.newPage();
      await viewer.goto(`/res/partner/${partnerId}/edit`);
      await expect(viewer.getByTestId('chatter-composer-input')).toBeVisible({ timeout: 15000 });

      const body = `ZQ7 live ${prefix}`;
      await composer.fill(body);
      await sender.getByTestId('chatter-post-button').click();

      // The sender reloads after its own post.
      await expect(
        sender.getByTestId('chatter-message').filter({ hasText: body }).first(),
      ).toBeVisible({ timeout: 15000 });

      // The viewer is never reloaded by the test: its chatter reloads itself
      // when the bus notification arrives.
      await expect(
        viewer.getByTestId('chatter-message').filter({ hasText: body }).first(),
      ).toBeVisible({ timeout: 20000 });
    } finally {
      await context.close();
    }
  });
});
