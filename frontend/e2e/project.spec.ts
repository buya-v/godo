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

// Installing the Project module is idempotent; this makes the smoke flow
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

// project.task.project_id is required, so seed a unique project the create flow
// can reliably select from the many2one autocomplete.
async function createProject(token: string, name: string): Promise<void> {
  const response = await fetch(`${API_BASE}/api/v1/project.project`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Authorization: `Bearer ${token}`,
    },
    body: JSON.stringify({ name }),
  });
  if (!response.ok) {
    throw new Error(`create project: ${response.status} ${await response.text()}`);
  }
}

let projectName = '';

test.describe('Project', () => {
  // The beforeAll hook installs the Project module and seeds a project, then
  // the create task flow mutates project.task; run serially so the list smoke
  // checks do not race the install/seed or each other under parallel load.
  test.describe.configure({ mode: 'serial' });

  test.beforeAll(async () => {
    const token = await authenticate();
    await installModule(token, 'project');
    projectName = `Project E2E ${Date.now()}`;
    await createProject(token, projectName);
  });

  test('should display the projects list', async ({ page }) => {
    await login(page);
    await page.goto('/project/project');
    await page.waitForLoadState('networkidle');

    // The generic model view renders the model display name ("Project") as the
    // heading.
    await expect(
      page.getByRole('heading', { name: /^project$/i }).first(),
    ).toBeVisible({ timeout: 5000 });
    await expect(page.locator('table').first()).toBeVisible({ timeout: 5000 });
  });

  test('should display the tasks list', async ({ page }) => {
    await login(page);
    await page.goto('/project/task');
    await page.waitForLoadState('networkidle');

    // The generic model view renders the model display name ("Task") as the
    // heading.
    await expect(
      page.getByRole('heading', { name: /^task$/i }).first(),
    ).toBeVisible({ timeout: 5000 });
    await expect(page.locator('table').first()).toBeVisible({ timeout: 5000 });
  });

  test('should create a new task', async ({ page }) => {
    await login(page);
    await page.goto('/project/task');
    await page.waitForLoadState('networkidle');

    await page.getByRole('button', { name: /new/i }).first().click();
    await page.waitForURL(/\/project\/task\/new/);

    // project.task's `name` field is labelled "Task Title".
    const nameField = page.getByLabel(/task title/i).first();
    await expect(nameField).toBeVisible({ timeout: 5000 });

    const taskName = `Test Task E2E ${Date.now()}`;
    await nameField.fill(taskName);

    // project.task's `project_id` is a required many2one labelled "Project".
    // It renders as an MUI Autocomplete whose visible textbox carries
    // role="combobox" and exposes the "Project" label as its accessible name.
    const projectField = page.getByRole('combobox', { name: /project/i });
    await expect(projectField).toBeVisible({ timeout: 5000 });
    await projectField.evaluate((el) => el.scrollIntoView({ block: 'center' }));
    await projectField.click();
    await projectField.fill(projectName);
    await page.getByRole('option', { name: projectName }).click();

    await page.getByRole('button', { name: /^save$/i }).click();

    // Successful save returns to the list view, which now shows the new task.
    await page.waitForURL(/\/project\/task$/);
    await expect(page.getByText(taskName)).toBeVisible({ timeout: 5000 });
  });
});
