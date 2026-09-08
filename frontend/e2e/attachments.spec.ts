import { test, expect } from '@playwright/test';
import { login } from './helpers/auth';

const API_BASE = 'http://localhost:8081';

interface AuthResponse {
  token: string;
}

async function getAuthToken(): Promise<string> {
  const response = await fetch(`${API_BASE}/auth/login`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ login: 'admin', password: 'admin' }),
  });
  if (!response.ok) {
    throw new Error(`Failed to authenticate: ${response.status}`);
  }
  const data: AuthResponse = await response.json();
  return data.token;
}

async function createPartner(token: string, name: string): Promise<number> {
  const response = await fetch(`${API_BASE}/api/v1/res.partner`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'Authorization': `Bearer ${token}`,
    },
    body: JSON.stringify({ name, is_company: false }),
  });
  if (!response.ok) {
    throw new Error(`Failed to create partner: ${response.status}`);
  }
  const result = await response.json();
  return result.id;
}

test.describe('Attachment smoke flow', () => {
  test('uploads, lists, downloads, and deletes a record attachment', async ({ page }) => {
    const token = await getAuthToken();
    const suffix = Date.now();
    const partnerName = `Attachment Partner ${suffix}`;
    const partnerId = await createPartner(token, partnerName);

    await login(page);
    await page.goto(`/res/partner/${partnerId}/edit`);
    await expect(page.getByRole('heading', { name: 'Attachments' })).toBeVisible({ timeout: 10000 });

    // Upload a file via the attachment panel's hidden file input.
    await page.locator('input[data-testid="attachment-file-input"]').setInputFiles({
      name: 'note.txt',
      mimeType: 'text/plain',
      buffer: Buffer.from('attachment body'),
    });

    // The uploaded file should appear in the list.
    await expect(page.getByText('note.txt')).toBeVisible({ timeout: 10000 });

    // Download the attachment and verify the filename.
    const downloadPromise = page.waitForEvent('download', { timeout: 10000 });
    await page.getByLabel('Download note.txt').click();
    const download = await downloadPromise;
    expect(download.suggestedFilename()).toBe('note.txt');

    // Delete the attachment and confirm the empty state.
    await page.getByLabel('Delete note.txt').click();
    await expect(page.getByText('No attachments')).toBeVisible({ timeout: 10000 });
  });
});
