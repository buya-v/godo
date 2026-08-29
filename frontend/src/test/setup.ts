import '@testing-library/jest-dom/extend-expect';
import { expect, afterEach, beforeEach } from 'vitest';
import { cleanup } from '@testing-library/react';

// Mock localStorage for tests
const localStorageMock = {
  getItem: (key: string) => null,
  setItem: (key: string, value: string) => {},
  removeItem: (key: string) => {},
  clear: () => {},
  length: 0,
  key: (index: number) => null,
};

// Only set if not already defined (jsdom should have it but might not work)
if (typeof globalThis.localStorage === 'undefined') {
  Object.defineProperty(globalThis, 'localStorage', {
    value: localStorageMock,
    writable: true,
  });
}

// Cleanup after each test
afterEach(() => {
  cleanup();
});

// Global setup for all tests
beforeEach(() => {
  // Add any global setup code here
});
import { expect, afterEach, beforeEach } from 'vitest';
import { cleanup } from '@testing-library/react';

// Mock localStorage for tests
const localStorageMock = {
  getItem: (key: string) => null,
  setItem: (key: string, value: string) => {},
  removeItem: (key: string) => {},
  clear: () => {},
  length: 0,
  key: (index: number) => null,
};

// Only set if not already defined (jsdom should have it but might not work)
if (typeof globalThis.localStorage === 'undefined') {
  Object.defineProperty(globalThis, 'localStorage', {
    value: localStorageMock,
    writable: true,
  });
}

// Cleanup after each test
afterEach(() => {
  cleanup();
});

