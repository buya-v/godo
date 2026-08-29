import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';
import path from 'path';

export default defineConfig({
  plugins: [react()],
  test: {
    globals: true,
    environment: 'jsdom',
    setupFiles: ['./src/test/setup.ts'],
    coverage: {
      provider: 'v8',
      reporter: ['text', 'json', 'html'],
      exclude: [
        'node_modules/',
        'src/test/',
        '**/*.d.ts',
        '**/*.config.*',
        '**/mockData',
        'frontend/e2e/**',
        'frontend/**/*.spec.ts',
        'frontend/**/*.spec.js',
        'frontend/**/*.e2e.ts',
        'frontend/**/*.e2e.js',
        'frontend/**/*.spec.tsx',
        'frontend/**/*.spec.jsx',
        'frontend/e2e/**/*.spec.ts',
        'frontend/e2e/**/*.spec.js',
        'frontend/e2e/**/*.spec.tsx',
        'frontend/e2e/**/*.spec.jsx',
      ],
    },
  },
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
});

