import { afterEach, beforeAll } from 'vitest';
import { cleanup, render } from '@testing-library/react';
import '@testing-library/jest-dom/extend-expect';

// Global setup before all tests
beforeAll(() => {
  // Reset mocks and timers
  jest.resetAllMocks();
  jest.useRealTimers();
});

// Global cleanup after each test
afterEach(() => {
  // Clean up the DOM
  cleanup();
  // Reset mocks and timers
  jest.resetAllMocks();
  jest.useRealTimers();
});