import { test, expect } from '@playwright/test';
import { execSync } from 'node:child_process';
import { login } from './helpers/auth';

/**
 * MAIL-002c — the chatter's activities section, exercised through the browser.
 *
 * Opens a seeded res.partner's form, schedules a To-Do activity with a ZQ7
 * summary, checks it is listed, completes it with a feedback text, and checks
 * the activity is gone while action_feedback's completion message shows in the
 * messages list. Every row created here is removed in afterAll via psql (same
 * pattern as chatter.spec.ts).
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

test.describe('MAIL-002c chatter activities', () => {
  let prefix = '';
  let partnerId = 0;

  test.beforeAll(async () => {
    const token = await apiLogin();
    // Parallel workers can start in the same millisecond, so include the worker
    // index and a random tail to keep each worker's record distinct.
    prefix = `ZQ7ACT${Date.now().toString(36)}w${process.env.TEST_WORKER_INDEX ?? '0'}${Math.random().toString(36).slice(2, 6)}`;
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
    // Raw SQL skips the ORM unlink, so remove the activity, the thread and the
    // notifications it produced before the partner itself.
    psql(`
      DELETE FROM mail_activity WHERE res_model = 'res.partner' AND res_id = ${partnerId};
      DELETE FROM mail_message WHERE model = 'res.partner' AND res_id = ${partnerId};
      DELETE FROM mail_followers WHERE res_model = 'res.partner' AND res_id = ${partnerId};
      DELETE FROM bus_bus
       WHERE channel = 'res.partner,${partnerId}'
          OR (message->>'model' = 'res.partner' AND message->>'res_id' = '${partnerId}');
      DELETE FROM res_partner WHERE id = ${partnerId};
    `);
  });

  test('schedules an activity in the chatter and completes it', async ({ page }) => {
    await login(page);
    await page.goto(`/res/partner/${partnerId}/edit`);
    // A saved record's form keeps the chatter's live bus stream open, so the
    // network never goes idle; wait for the page load and then the element.
    await page.waitForLoadState('load');

    const scheduleButton = page.getByTestId('chatter-schedule-button');
    await expect(scheduleButton).toBeVisible({ timeout: 15000 });

    const summary = `ZQ7 activity ${prefix}`;
    const feedback = `ZQ7 feedback ${prefix}`;

    // Schedule a To-Do activity with a ZQ7 summary.
    await page.getByTestId('chatter-schedule-type').selectOption({ label: 'To-Do' });
    await page.getByTestId('chatter-schedule-summary').fill(summary);
    await page.getByTestId('chatter-schedule-deadline').fill('2030-01-15');
    await scheduleButton.click();

    // The new activity is listed with its type.
    const activity = page.getByTestId('chatter-activity').filter({ hasText: summary });
    await expect(activity.first()).toBeVisible({ timeout: 15000 });
    await expect(activity.first()).toContainText('To-Do');

    // Complete it with a feedback text.
    await activity.first().getByTestId('chatter-activity-feedback').fill(feedback);
    await activity.first().getByTestId('chatter-activity-done').click();

    // The activity is gone and the completion message action_feedback posted is
    // in the messages.
    await expect(page.getByTestId('chatter-activity').filter({ hasText: summary })).toHaveCount(0, {
      timeout: 15000,
    });
    await expect(
      page.getByTestId('chatter-message').filter({ hasText: feedback }).first(),
    ).toBeVisible({ timeout: 15000 });
  });
});
