import { test, expect } from '@playwright/test';
import { execSync } from 'node:child_process';
import { login } from './helpers/auth';

/**
 * TECH-005b — workflow transitions in the UI.
 *
 * The backend already serves the workflow machine (router_workflow.go):
 *   POST /api/v1/workflow/:model/:id/transitions  -> transitions available from
 *                                                    the record's current state
 *   POST /api/v1/workflow/:model/:id/execute      -> run one, atomically
 *   GET  /api/v1/workflow/:model/:id/history      -> the audit trail
 *
 * This browser leg covers the criterion "E2E through a configured transition".
 * beforeAll seeds a res.partner with a three-state ir_workflow over the raw
 * tables (like action-stack.spec.ts, via psql): contact -> invoice through an
 * update_fields action, then invoice -> delivery through a send_email action
 * whose body carries the ZQ7 prefix. The test opens the partner form, clicks
 * the first transition and sees the form's state field change, then clicks the
 * second and confirms the send_email action posted exactly one message. The
 * button list refreshes between the two clicks, so the second button only
 * appears if the record and transition list reloaded.
 *
 * Every created row is ZQ7-prefixed and removed in afterAll, messages and
 * followers before the partner, workflow children before the workflow.
 */

const psql = (sql: string): void => {
  execSync('docker exec -i godo-postgres psql -U godo -d godo -v ON_ERROR_STOP=1 -q', {
    input: sql,
    encoding: 'utf8',
  });
};

// -tA returns bare, unaligned values so a single RETURNING column can be read
// back as a number.
const psqlQuery = (sql: string): string =>
  execSync('docker exec -i godo-postgres psql -U godo -d godo -v ON_ERROR_STOP=1 -tA -q', {
    input: sql,
    encoding: 'utf8',
  }).trim();

let prefix = '';
let partnerId = 0;
let workflowId = 0;
let mailBody = '';

test.describe('workflow transitions', () => {
  test.describe.configure({ mode: 'serial' });

  test.beforeAll(() => {
    prefix = `ZQ7WF${Date.now().toString(36)}w${process.env.TEST_WORKER_INDEX ?? '0'}${Math.random()
      .toString(36)
      .slice(2, 6)}`;
    mailBody = `${prefix} workflow notification body`;

    partnerId = Number(
      psqlQuery(
        `INSERT INTO res_partner (name, type) VALUES ('${prefix} Partner', 'contact') RETURNING id;`,
      ),
    );
    workflowId = Number(
      psqlQuery(
        `INSERT INTO ir_workflow (name, model, state_field, active) VALUES ('${prefix} Workflow', 'res.partner', 'type', true) RETURNING id;`,
      ),
    );
    const contactStateId = Number(
      psqlQuery(
        `INSERT INTO ir_workflow_state (workflow_id, name, label, sequence, is_start, is_terminal) VALUES (${workflowId}, 'contact', 'Contact', 10, true, false) RETURNING id;`,
      ),
    );
    const invoiceStateId = Number(
      psqlQuery(
        `INSERT INTO ir_workflow_state (workflow_id, name, label, sequence, is_start, is_terminal) VALUES (${workflowId}, 'invoice', 'Invoice Address', 20, false, false) RETURNING id;`,
      ),
    );
    const deliveryStateId = Number(
      psqlQuery(
        `INSERT INTO ir_workflow_state (workflow_id, name, label, sequence, is_start, is_terminal) VALUES (${workflowId}, 'delivery', 'Delivery Address', 30, false, true) RETURNING id;`,
      ),
    );

    psql(`
      INSERT INTO ir_workflow_transition (workflow_id, name, from_state_id, to_state_id, action_type, action_data, sequence, active)
      VALUES (${workflowId}, 'Make Invoice', ${contactStateId}, ${invoiceStateId}, 'update_fields', '{"type": "invoice"}', 10, true);
      INSERT INTO ir_workflow_transition (workflow_id, name, from_state_id, to_state_id, action_type, action_data, sequence, active)
      VALUES (${workflowId}, 'Send Note', ${invoiceStateId}, ${deliveryStateId}, 'send_email', '{"body": "${mailBody}"}', 10, true);
    `);
  });

  test.afterAll(() => {
    // Delete by what was actually created, so a failure halfway through
    // beforeAll still leaves no ZQ7 row behind.
    if (partnerId) {
      psql(`
        DELETE FROM mail_message WHERE model = 'res.partner' AND res_id = ${partnerId};
        DELETE FROM mail_followers WHERE res_model = 'res.partner' AND res_id = ${partnerId};
        DELETE FROM ir_workflow_history WHERE model = 'res.partner' AND record_id = ${partnerId};
      `);
    }
    if (workflowId) {
      psql(`
        DELETE FROM ir_workflow_transition WHERE workflow_id = ${workflowId};
        DELETE FROM ir_workflow_state WHERE workflow_id = ${workflowId};
        DELETE FROM ir_workflow WHERE id = ${workflowId};
      `);
    }
    if (partnerId) {
      psql(`DELETE FROM res_partner WHERE id = ${partnerId};`);
    }
  });

  test('runs an update_fields transition then a send_email transition from the new state', async ({
    page,
  }) => {
    await login(page);
    await page.goto(`/res/partner/${partnerId}/edit`);
    // A saved record's form keeps the chatter's live bus stream open, so the network
    // never goes idle there; wait for the page load and then for the element below.
    await page.waitForLoadState('load');

    const typeField = page.locator('input[name="type"]');
    await expect(typeField).toHaveValue('contact', { timeout: 15000 });

    // First transition: update_fields writes type=invoice on the running record
    // and the page reloads it, so the form shows the new state.
    const firstButton = page
      .getByTestId('workflow-transition-button')
      .filter({ hasText: 'Make Invoice' });
    await expect(firstButton).toBeVisible({ timeout: 15000 });
    await firstButton.click();
    await expect(typeField).toHaveValue('invoice', { timeout: 15000 });

    // The transition list reloaded too: only the transition leaving 'invoice'
    // is left, which is the observable effect of reloading the record.
    await expect(page.getByTestId('workflow-transition-button')).toHaveCount(1, { timeout: 15000 });
    const secondButton = page
      .getByTestId('workflow-transition-button')
      .filter({ hasText: 'Send Note' });
    await expect(secondButton).toBeVisible({ timeout: 15000 });
    await secondButton.click();

    // The send_email action posts exactly one message with the configured body.
    await expect
      .poll(
        () =>
          Number(
            psqlQuery(
              `SELECT COUNT(*) FROM mail_message WHERE model = 'res.partner' AND res_id = ${partnerId} AND body LIKE '%${mailBody}%';`,
            ),
          ),
        { timeout: 15000 },
      )
      .toBe(1);

    // 'delivery' is terminal, so the control renders nothing once the state
    // reaches it.
    await expect(page.getByTestId('workflow-transition-button')).toHaveCount(0, { timeout: 15000 });
  });
});
