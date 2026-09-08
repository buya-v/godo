import '@testing-library/jest-dom';
import { expect, afterEach, vi } from 'vitest';
import { cleanup } from '@testing-library/react';

// Prevent component initialization (i18n, navigation, favorites) from
// reaching the real network in unit tests. Individual tests may override this
// with vi.stubGlobal('fetch', ...).
if (typeof globalThis.fetch === 'undefined' || !vi.isMockFunction(globalThis.fetch)) {
  vi.stubGlobal('fetch', vi.fn().mockResolvedValue({
    ok: false,
    status: 404,
    statusText: 'Not Found',
    headers: { get: () => 'application/json' },
    json: async () => ({ error: 'test fetch not configured' }),
  }));
}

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
  // Keep module-mock implementations intact across tests; reset call history only.
  vi.clearAllMocks();
  vi.clearAllTimers();
});
