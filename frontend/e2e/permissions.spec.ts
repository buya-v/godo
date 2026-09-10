import { test, expect, APIRequestContext } from '@playwright/test';
import { execSync } from 'node:child_process';

/**
 * E2E-PERMISSIONS-001 — Permission enforcement (model ACLs, record rules,
 * field-level access) exercised through the godo REST API using the seeded
 * `test`/`test` (limited) and `admin`/`admin` (superuser) principals.
 *
 * The record rule and field-access rule are seeded directly into Postgres and
 * take effect after the backend reloads security state on restart. The backend
 * is restarted in beforeAll and restored in afterAll.
 */

const API_BASE = 'http://localhost:8081';
const DEDICATED_PARTNER = 'E2E Permission Partner';
const CONTROL_PARTNER = 'Acme Corporation';

const RECORD_RULE_NAME = 'E2E Permission Partner Scope';
const FIELD_ACCESS_FIELD = 'email';

function bearer(token: string): { Authorization: string } {
  return { Authorization: `Bearer ${token}` };
}

async function login(request: APIRequestContext, username: string, password: string): Promise<string> {
  const res = await request.post(`${API_BASE}/auth/login`, {
    data: { login: username, password },
  });
  if (!res.ok()) {
    throw new Error(`Login failed for ${username}: ${res.status()} ${await res.text()}`);
  }
  const body = await res.json();
  return body.token as string;
}

async function searchRead(
  request: APIRequestContext,
  token: string,
  model: string,
  domain: unknown[],
  fields: string[],
) {
  return request.post(`${API_BASE}/api/v1/${model}/search_read`, {
    headers: bearer(token),
    data: { domain, fields },
  });
}

async function ensurePartner(request: APIRequestContext, token: string, name: string): Promise<void> {
  const search = await searchRead(request, token, 'res.partner', [['name', '=', name]], ['id', 'name']);
  expect(search.ok()).toBeTruthy();
  const body = await search.json();
  if (Array.isArray(body.records) && body.records.length > 0) {
    return;
  }

  // The name is fixed (the record rule keys on it), but the email must be
  // unique per run: a prior run may have renamed/deleted the same-named
  // partner while leaving a unique email constraint behind.
  const email = `${name.replace(/[^a-zA-Z0-9]+/g, '-').toLowerCase() || 'partner'}-${Date.now()}@e2e.local`;
  const create = await request.post(`${API_BASE}/api/v1/res.partner`, {
    headers: bearer(token),
    data: { name, email, is_company: false },
  });
  expect(create.ok(), `create partner ${name} failed: ${await create.text()}`).toBeTruthy();
}

function psql(sql: string): void {
  execSync('docker exec -i godo-postgres psql -U godo -d godo -v ON_ERROR_STOP=1 -q', {
    input: sql,
    encoding: 'utf8',
  });
}

function testUserGroupSubquery(): string {
  return `(SELECT rel.gid FROM res_groups_users_rel rel WHERE rel.uid = (SELECT id FROM res_users WHERE login = 'test') LIMIT 1)`;
}

function seedPermissionRules(): void {
  psql(`
    DELETE FROM ir_rule WHERE name = '${RECORD_RULE_NAME}';

    INSERT INTO ir_rule (name, model_id, domain_force, groups, active, global)
    SELECT
      '${RECORD_RULE_NAME}',
      im.id,
      $$[["name","=","${DEDICATED_PARTNER}"]]$$,
      ARRAY[]::integer[],
      true,
      true
    FROM ir_model im
    WHERE im.model = 'res.partner';

    DELETE FROM ir_model_fields_access
    WHERE model_id = (SELECT id FROM ir_model WHERE model = 'res.partner' LIMIT 1)
      AND field_name = '${FIELD_ACCESS_FIELD}'
      AND group_id = ${testUserGroupSubquery()};

    INSERT INTO ir_model_fields_access
      (model_id, field_name, group_id, perm_read, perm_write, perm_create, active, create_date, write_date)
    SELECT
      im.id,
      '${FIELD_ACCESS_FIELD}',
      ${testUserGroupSubquery()},
      false, false, false, true, NOW(), NOW()
    FROM ir_model im
    WHERE im.model = 'res.partner';
  `);
}

function cleanupPermissionRules(): void {
  psql(`
    DELETE FROM ir_rule WHERE name = '${RECORD_RULE_NAME}';
    DELETE FROM ir_model_fields_access
    WHERE model_id = (SELECT id FROM ir_model WHERE model = 'res.partner' LIMIT 1)
      AND field_name = '${FIELD_ACCESS_FIELD}'
      AND group_id = ${testUserGroupSubquery()};
  `);
}

async function waitForHealth(request: APIRequestContext, timeoutMs = 60000): Promise<void> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    try {
      const res = await request.get(`${API_BASE}/health`);
      if (res.ok()) {
        return;
      }
    } catch {
      // backend still starting
    }
    await new Promise((resolve) => setTimeout(resolve, 1000));
  }
  throw new Error('Backend did not become healthy after restart');
}

test.describe.configure({ mode: 'serial' });

test.describe('Permission enforcement (E2E-PERMISSIONS-001)', () => {
  let adminToken: string;
  let testToken: string;

  test.beforeAll(async ({ request }) => {
    adminToken = await login(request, 'admin', 'admin');

    // Ensure a partner that will be scoped by the record rule and a control
    // partner that the limited user must never see.
    await ensurePartner(request, adminToken, DEDICATED_PARTNER);
    await ensurePartner(request, adminToken, CONTROL_PARTNER);

    // Seed record-rule + field-access rules, then restart the backend so the
    // security service reloads them from the database.
    seedPermissionRules();
    execSync('docker restart godo-backend', { encoding: 'utf8' });
    await waitForHealth(request);

    adminToken = await login(request, 'admin', 'admin');
    testToken = await login(request, 'test', 'test');
  });

  test.afterAll(async ({ request }) => {
    try {
      cleanupPermissionRules();
      execSync('docker restart godo-backend', { encoding: 'utf8' });
      await waitForHealth(request);
    } catch (error) {
      console.error('E2E-PERMISSIONS-001 cleanup failed:', error);
    }
  });

  test('test user can read res.partner (allowed model access)', async ({ request }) => {
    const res = await searchRead(request, testToken, 'res.partner', [], ['name']);
    expect(res.status()).toBe(200);

    const body = await res.json();
    expect(Array.isArray(body.records)).toBe(true);
  });

  test('test user is denied create access on res.partner', async ({ request }) => {
    const res = await request.post(`${API_BASE}/api/v1/res.partner`, {
      headers: bearer(testToken),
      data: { name: 'Denied Partner E2E', email: 'denied@e2e.local', is_company: false },
    });

    expect(res.status()).toBe(403);
    const body = await res.json();
    expect(body.code).toBe('ACCESS_DENIED');
  });

  test('record rule scopes test user to the dedicated partner only', async ({ request }) => {
    const res = await searchRead(request, testToken, 'res.partner', [], ['name']);
    expect(res.status()).toBe(200);

    const body = await res.json();
    const names: string[] = (body.records as Array<{ name?: string }>).map((record) => record.name ?? '');

    expect(names).toContain(DEDICATED_PARTNER);
    expect(names).not.toContain(CONTROL_PARTNER);
    expect(names.every((name) => name === DEDICATED_PARTNER)).toBe(true);
  });

  test('field-level access hides email from test user but not admin', async ({ request }) => {
    const testRes = await searchRead(request, testToken, 'res.partner', [['name', '=', DEDICATED_PARTNER]], [
      'name',
      'email',
    ]);
    expect(testRes.status()).toBe(200);
    const testRecords = (await testRes.json()).records as Array<Record<string, unknown>>;
    expect(testRecords.length).toBeGreaterThanOrEqual(1);
    for (const record of testRecords) {
      expect(record).toHaveProperty('name');
      expect(record).not.toHaveProperty('email');
    }

    const adminRes = await searchRead(request, adminToken, 'res.partner', [['name', '=', DEDICATED_PARTNER]], [
      'name',
      'email',
    ]);
    expect(adminRes.status()).toBe(200);
    const adminRecords = (await adminRes.json()).records as Array<Record<string, unknown>>;
    expect(adminRecords.length).toBeGreaterThanOrEqual(1);
    expect(adminRecords[0]).toHaveProperty('email');
  });

  test('admin superuser bypasses record rule and sees the control partner', async ({ request }) => {
    const res = await searchRead(request, adminToken, 'res.partner', [], ['name']);
    expect(res.status()).toBe(200);

    const body = await res.json();
    const names: string[] = (body.records as Array<{ name?: string }>).map((record) => record.name ?? '');

    expect(names).toContain(DEDICATED_PARTNER);
    expect(names).toContain(CONTROL_PARTNER);
  });
});
