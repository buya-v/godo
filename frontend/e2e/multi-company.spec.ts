import { test, expect, Page } from '@playwright/test';
import { execSync } from 'node:child_process';
import { login } from './helpers/auth';

/**
 * SEC-004 — Multi-company isolation at the browser level.
 *
 * Closes the last remaining SEC-004 gap from docs/compatibility/MATRIX.md: the
 * two-company (and cross-company) isolation scenario exercised through the
 * actual UI instead of only through REST.
 *
 * Each run seeds a fresh, uniquely named three-company world (CoA / CoB / CoC,
 * one partner per company, a restricted principal with explicit memberships in
 * {CoA, CoB} and CoA as its default company, and a superuser). Memberships
 * (res_users_company_rel) and res_users.company_id are read per request and
 * are never cached, so no backend restart is needed. Group id 43 ("Test User
 * Group") gives the restricted principal partner read access. Everything is
 * removed again in afterAll.
 *
 * The five assertions mirror the REST probes in probe_sec004.sh:
 *   a) the restricted user's default list shows only the CoA partner
 *   b) switching to CoB through the CompanySwitcher shows only the CoB partner
 *   c) opening a CoB partner by URL while in the CoA context resolves as not found
 *   d) an out-of-membership ?company_id=CoC falls back to the default company
 *      and leaks nothing from CoC
 *   e) the superuser still sees the partners from all three companies
 *
 * The company switcher and the seeded records are read-only for the principals
 * under test, so the suite can share one seed and run serially.
 */

const DB = 'docker exec -i godo-postgres psql -U godo -d godo';

function psqlRun(sql: string): void {
  execSync(`${DB} -v ON_ERROR_STOP=1 -q`, { input: sql, encoding: 'utf8' });
}

function psqlRows(sql: string): string[] {
  const out = execSync(`${DB} -t -A -v ON_ERROR_STOP=1`, { input: sql, encoding: 'utf8' });
  return out
    .split('\n')
    .map((line) => line.trim())
    .filter((line) => line.length > 0);
}

test.describe('Multi-company isolation (SEC-004)', () => {
  // The suite mutates the shared dev database (seed + cleanup) in its hooks,
  // so the tests must not be sharded across workers.
  test.describe.configure({ mode: 'serial' });

  const restrictedPassword = 'rp-pass';
  const superPassword = 'su-pass';

  let prefix = '';
  let coA = '';
  let coB = '';
  let coC = '';
  let partnerA = '';
  let partnerB = '';
  let partnerC = '';
  let restrictedLogin = '';
  let superLogin = '';
  let cB = 0;
  let cC = 0;
  let pB = 0;

  async function openPartners(page: Page, path = '/partners'): Promise<void> {
    await page.goto(path);
    await page.waitForLoadState('networkidle');
  }

  async function searchPartners(page: Page, term: string): Promise<void> {
    const box = page.getByPlaceholder(/Search partners by name, email, or phone/i);
    await expect(box).toBeVisible({ timeout: 15000 });
    await box.fill(term);
  }

  async function assertVisiblePartners(
    page: Page,
    present: string[],
    absent: string[],
    dataRowCount: number,
  ): Promise<void> {
    for (const name of present) {
      await expect(
        page.locator('table tbody tr').filter({ hasText: name }).first(),
      ).toBeVisible({ timeout: 15000 });
    }
    await expect(page.locator('table tbody tr')).toHaveCount(dataRowCount, { timeout: 15000 });
    for (const name of absent) {
      await expect(page.locator('table tbody tr').filter({ hasText: name })).toHaveCount(0);
    }
  }

  test.beforeAll(() => {
    const stamp = Date.now();
    prefix = `sec004${stamp}`;
    coA = `${prefix} CoA`;
    coB = `${prefix} CoB`;
    coC = `${prefix} CoC`;
    partnerA = `${prefix} Partner A`;
    partnerB = `${prefix} Partner B`;
    partnerC = `${prefix} Partner C`;
    restrictedLogin = `${prefix}r`;
    superLogin = `${prefix}s`;

    psqlRun(`
DO $do$
DECLARE
  cA int; cB int; cC int;
  pA int; pB int; pC int;
  uR int; uS int;
BEGIN
  INSERT INTO res_company (name) VALUES ('${coA}') RETURNING id INTO cA;
  INSERT INTO res_company (name) VALUES ('${coB}') RETURNING id INTO cB;
  INSERT INTO res_company (name) VALUES ('${coC}') RETURNING id INTO cC;
  INSERT INTO res_partner (name, email, is_company, active, company_id)
    VALUES ('${partnerA}', '${prefix}-pa@sec004.local', false, true, cA) RETURNING id INTO pA;
  INSERT INTO res_partner (name, email, is_company, active, company_id)
    VALUES ('${partnerB}', '${prefix}-pb@sec004.local', false, true, cB) RETURNING id INTO pB;
  INSERT INTO res_partner (name, email, is_company, active, company_id)
    VALUES ('${partnerC}', '${prefix}-pc@sec004.local', false, true, cC) RETURNING id INTO pC;
  INSERT INTO res_users (name, login, password, active, is_superuser, company_id)
    VALUES ('${prefix} Restricted', '${restrictedLogin}', '${restrictedPassword}', true, false, cA) RETURNING id INTO uR;
  INSERT INTO res_users (name, login, password, active, is_superuser, company_id)
    VALUES ('${prefix} Super', '${superLogin}', '${superPassword}', true, true, NULL) RETURNING id INTO uS;
  INSERT INTO res_users_company_rel (user_id, company_id) VALUES (uR, cA), (uR, cB);
  INSERT INTO res_groups_users_rel (gid, uid) SELECT 43, uR WHERE EXISTS (SELECT 1 FROM res_groups WHERE id = 43);
END $do$;
`);

    const ids = psqlRows(`
      SELECT (SELECT id FROM res_company WHERE name = '${coB}'),
             (SELECT id FROM res_company WHERE name = '${coC}'),
             (SELECT id FROM res_partner WHERE name = '${partnerB}');
    `);
    const parsed = ids[0].split('|').map((value) => Number(value.trim()));
    [cB, cC, pB] = parsed;
    expect(parsed.every((value) => Number.isInteger(value) && value > 0)).toBe(true);
  });

  test.afterAll(() => {
    try {
      psqlRun(`
        -- Raw SQL skips the ORM unlink that deletes a record's mail thread (MAIL-001f),
        -- so remove the followers and messages of these records first.
        DELETE FROM mail_followers WHERE (res_model = 'res.partner' AND res_id IN (SELECT id FROM res_partner WHERE name IN ('${partnerA}', '${partnerB}', '${partnerC}')));
        DELETE FROM mail_message WHERE (model = 'res.partner' AND res_id IN (SELECT id FROM res_partner WHERE name IN ('${partnerA}', '${partnerB}', '${partnerC}')));
        DELETE FROM res_partner WHERE name IN ('${partnerA}', '${partnerB}', '${partnerC}');
        DELETE FROM res_users WHERE login IN ('${restrictedLogin}', '${superLogin}');
        DELETE FROM res_company WHERE name IN ('${coA}', '${coB}', '${coC}');
      `);
    } catch (error) {
      console.error('SEC-004 cleanup failed:', error);
    }
  });

  test('(a) restricted default list shows only the default-company partner', async ({ page }) => {
    await login(page, restrictedLogin, restrictedPassword);
    await openPartners(page);

    // Default context: no company_id query parameter -> the user's own
    // res_users.company_id (CoA).
    expect(new URL(page.url()).searchParams.has('company_id')).toBe(false);

    // The Partners page mounts the CompanySwitcher in its app bar.
    await expect(page.locator('#company-switcher')).toBeVisible({ timeout: 15000 });

    await searchPartners(page, prefix);
    await assertVisiblePartners(page, [partnerA], [partnerB, partnerC], 1);
  });

  test('(b) switching to CoB through the CompanySwitcher scopes the list to CoB', async ({ page }) => {
    await login(page, restrictedLogin, restrictedPassword);
    await openPartners(page);

    // Switch companies through the UI, exactly as a user would.
    await expect(page.locator('#company-switcher')).toBeVisible({ timeout: 15000 });
    await page.locator('#company-switcher').click();
    const coBOption = page.getByRole('option', { name: coB });
    await expect(coBOption).toBeVisible({ timeout: 15000 });
    await coBOption.click();

    // The switcher rewrites the URL to ?company_id=CoB and reloads the page.
    await page.waitForURL((url) => url.searchParams.get('company_id') === String(cB), {
      timeout: 15000,
    });
    await page.waitForLoadState('networkidle');

    await searchPartners(page, prefix);
    await assertVisiblePartners(page, [partnerB], [partnerA, partnerC], 1);
  });

  test('(c) a CoB partner opened by URL in the CoA context resolves as not found', async ({ page }) => {
    // Capture the direct-read status codes for the CoB partner record.
    const readStatuses: number[] = [];
    page.on('response', (response) => {
      const req = response.request();
      if (req.method() === 'GET' && new URL(response.url()).pathname === `/api/v1/res.partner/${pB}`) {
        readStatuses.push(response.status());
      }
    });

    await login(page, restrictedLogin, restrictedPassword);

    // No company_id -> default CoA context. The CoB partner is out of scope,
    // so the direct GET must resolve as not found and the edit form must not
    // reveal the record.
    await openPartners(page, `/partners/${pB}/edit`);
    const nameField = page.locator('input[name="name"]');
    await expect(nameField).toBeVisible({ timeout: 15000 });
    // The read failure surfaces an inline error alert; only then is the read settled.
    await expect(page.locator('[role="alert"]').first()).toBeVisible({ timeout: 15000 });

    expect(readStatuses.length).toBeGreaterThan(0);
    expect(readStatuses.every((status) => status === 404)).toBe(true);
    await expect(nameField).not.toHaveValue(partnerB);

    // Positive control: scoped to CoB (a membership company), the very same
    // record loads fine, proving the 404 is context-driven isolation and not a
    // broken read path.
    await openPartners(page, `/partners/${pB}/edit?company_id=${cB}`);
    await expect(page.locator('input[name="name"]')).toHaveValue(partnerB, { timeout: 15000 });
  });

  test('(d) an out-of-membership company_id falls back to the default and leaks nothing', async ({ page }) => {
    await login(page, restrictedLogin, restrictedPassword);

    // Record the company_id the partners list request actually carries. If this
    // assertion ever fails, it separates a request-side regression (wrong query
    // parameter) from a fallback-side one (middleware/scoping).
    const listCompanyIds: Array<string | null> = [];
    page.on('request', (request) => {
      const url = new URL(request.url());
      if (url.pathname.endsWith('/res.partner/search_read')) {
        listCompanyIds.push(url.searchParams.get('company_id'));
      }
    });

    // Ask for CoC, which is NOT in the restricted principal's membership set.
    await openPartners(page, `/partners?company_id=${cC}`);
    expect(new URL(page.url()).searchParams.get('company_id')).toBe(String(cC));

    // The switcher must display the company the backend actually resolved to
    // (the default CoA), not an unrelated company from the global list. This is
    // asserted before any row count so a mismatch between switcher state and
    // list scope is reported as such.
    const switcher = page.locator('#company-switcher');
    await expect(switcher).toBeVisible({ timeout: 15000 });
    await expect(switcher).toContainText(coA, { timeout: 15000 });
    await expect(switcher).not.toContainText(coB);
    await expect(switcher).not.toContainText(coC);

    // Log which company_id the partners list request carried.
    console.log(`SEC-004 (d) partners list company_id values: ${JSON.stringify(listCompanyIds)}`);
    expect(listCompanyIds.length).toBeGreaterThan(0);
    expect(listCompanyIds.every((id) => id === String(cC))).toBe(true);

    await searchPartners(page, prefix);
    // The out-of-membership context must fall back to the default company: the
    // list resolves to the CoA partner and never surfaces the CoB or CoC partner.
    await assertVisiblePartners(page, [partnerA], [partnerB, partnerC], 1);
  });

  test('(e) the superuser still sees partners from all three companies', async ({ page }) => {
    await login(page, superLogin, superPassword);
    await openPartners(page);

    await searchPartners(page, prefix);
    await assertVisiblePartners(page, [partnerA, partnerB, partnerC], [], 3);
  });
});
