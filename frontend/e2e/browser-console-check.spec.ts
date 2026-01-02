import { test, expect, chromium } from '@playwright/test';

test.describe('Browser Console Error Check', () => {
  test('Check Partners page for console errors', async () => {
    const browser = await chromium.launch({ headless: false });
    const context = await browser.newContext();
    const page = await context.newPage();
    
    const consoleErrors: string[] = [];
    const networkErrors: Array<{ url: string; status: number }> = [];
    
    page.on('console', (msg) => {
      if (msg.type() === 'error') {
        consoleErrors.push(msg.text());
      }
    });
    
    page.on('response', (response) => {
      if (response.status() >= 400) {
        networkErrors.push({
          url: response.url(),
          status: response.status(),
        });
      }
    });
    
    try {
      // Login
      await page.goto('http://localhost:4000/login');
      await page.waitForTimeout(2000);
      await page.fill('input[name="login"]', 'admin');
      await page.fill('input[name="password"]', 'admin');
      await page.click('button[type="submit"]');
      await page.waitForURL('**/home', { timeout: 15000 });
      await page.waitForTimeout(2000);
      
      // Clear previous errors
      consoleErrors.length = 0;
      networkErrors.length = 0;
      
      // Navigate to Partners
      await page.click('text=Partners');
      await page.waitForURL('**/partners', { timeout: 15000 });
      await page.waitForLoadState('networkidle');
      await page.waitForTimeout(5000); // Wait for all async operations
      
      // Filter out known benign warnings
      const criticalErrors = consoleErrors.filter(err => 
        !err.includes('React Router Future Flag Warning') &&
        !err.includes('Download the React DevTools') &&
        !err.includes('cdn.tailwindcss.com')
      );
      
      const criticalNetworkErrors = networkErrors.filter(err => err.status >= 500);
      
      console.log('\n=== CONSOLE ERROR REPORT ===');
      console.log(`Critical Console Errors: ${criticalErrors.length}`);
      if (criticalErrors.length > 0) {
        criticalErrors.forEach((err, idx) => {
          console.log(`${idx + 1}. ${err}`);
        });
      }
      
      console.log(`\nCritical Network Errors (500+): ${criticalNetworkErrors.length}`);
      if (criticalNetworkErrors.length > 0) {
        criticalNetworkErrors.forEach((err, idx) => {
          console.log(`${idx + 1}. ${err.url} - ${err.status}`);
        });
      }
      
      console.log('\nAll Network Errors (400+):');
      networkErrors.forEach((err, idx) => {
        console.log(`${idx + 1}. ${err.url} - ${err.status}`);
      });
      
      console.log('===========================\n');
      
    } finally {
      await browser.close();
    }
  });
});

