import { chromium, FullConfig } from '@playwright/test';

const API_BASE = 'http://localhost:8081';

interface AuthResponse {
  token: string;
  user_id: number;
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

async function createRecord(token: string, model: string, data: Record<string, unknown>): Promise<number> {
  const response = await fetch(`${API_BASE}/api/v1/${model}`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'Authorization': `Bearer ${token}`,
    },
    body: JSON.stringify(data),
  });

  if (!response.ok) {
    const text = await response.text();
    console.log(`Failed to create ${model}: ${response.status} - ${text}`);
    return 0;
  }

  const result = await response.json();
  return result.id || 0;
}

async function searchRecords(token: string, model: string, domain: unknown[]): Promise<unknown[]> {
  const response = await fetch(`${API_BASE}/api/v1/${model}/search_read`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      'Authorization': `Bearer ${token}`,
    },
    body: JSON.stringify({ domain, fields: ['id', 'name', 'email'] }),
  });

  if (!response.ok) {
    return [];
  }

  const result = await response.json();
  return result.records || [];
}

async function seedPartners(token: string): Promise<void> {
  console.log('Seeding partners...');

  // Check if partners already exist
  const existing = await searchRecords(token, 'res.partner', []);
  const existingEmails = new Set(existing.map((record: any) => record.email).filter(Boolean));

  const partners = [
    { name: 'Acme Corporation', email: 'contact@acme.com', phone: '+1-555-0100', is_company: true },
    { name: 'TechStart Inc', email: 'info@techstart.com', phone: '+1-555-0101', is_company: true },
    { name: 'Global Services Ltd', email: 'hello@globalservices.com', phone: '+1-555-0102', is_company: true },
    { name: 'John Smith', email: 'john.smith@example.com', phone: '+1-555-0200', is_company: false },
    { name: 'Jane Doe', email: 'jane.doe@example.com', phone: '+1-555-0201', is_company: false },
    { name: 'Bob Wilson', email: 'bob.wilson@example.com', phone: '+1-555-0202', is_company: false },
    { name: 'Alice Johnson', email: 'alice.johnson@example.com', phone: '+1-555-0203', is_company: false },
    { name: 'Test Partner', email: 'test@example.com', phone: '+1-555-0300', is_company: false },
  ];

  for (const partner of partners) {
    if (existingEmails.has(partner.email)) {
      continue;
    }
    const id = await createRecord(token, 'res.partner', partner);
    if (id) {
      console.log(`  Created partner: ${partner.name} (ID: ${id})`);
    }
  }
}

async function seedCompanies(token: string): Promise<void> {
  console.log('Seeding companies...');

  // Check if companies already exist
  const existing = await searchRecords(token, 'res.company', []);
  const existingEmails = new Set(existing.map((record: any) => record.email).filter(Boolean));

  const companies = [
    { name: 'Main Company', email: 'main@company.com', phone: '+1-555-1000' },
    { name: 'Branch Office', email: 'branch@company.com', phone: '+1-555-1001' },
    { name: 'Test Company', email: 'test@company.com', phone: '+1-555-1002' },
  ];

  for (const company of companies) {
    if (existingEmails.has(company.email)) {
      continue;
    }
    const id = await createRecord(token, 'res.company', company);
    if (id) {
      console.log(`  Created company: ${company.name} (ID: ${id})`);
    }
  }
}

async function seedGroups(token: string): Promise<void> {
  console.log('Seeding groups...');

  // Check if groups already exist
  const existing = await searchRecords(token, 'res.groups', []);
  const existingNames = new Set(existing.map((record: any) => record.name).filter(Boolean));

  const groups = [
    { name: 'Administrators', category_id: null },
    { name: 'Users', category_id: null },
    { name: 'Read Only', category_id: null },
  ];

  for (const group of groups) {
    if (existingNames.has(group.name)) {
      continue;
    }
    const id = await createRecord(token, 'res.groups', group);
    if (id) {
      console.log(`  Created group: ${group.name} (ID: ${id})`);
    }
  }
}

async function globalSetup(config: FullConfig): Promise<void> {
  console.log('\n========================================');
  console.log('E2E Test Global Setup - Seeding Data');
  console.log('========================================\n');

  try {
    // Get auth token
    console.log('Authenticating...');
    const token = await getAuthToken();
    console.log('Authentication successful\n');

    // Seed test data
    await seedPartners(token);
    await seedCompanies(token);
    await seedGroups(token);

    console.log('\n========================================');
    console.log('Global Setup Complete');
    console.log('========================================\n');
  } catch (error) {
    console.error('Global setup failed:', error);
    // Don't fail the tests if seeding fails - tests might still pass with existing data
  }
}

export default globalSetup;
