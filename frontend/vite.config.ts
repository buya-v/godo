import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import path from 'path'

// Determine proxy target - use Docker service name if in Docker, otherwise localhost
// In Docker, backend is accessible via service name 'backend' on port 8080
// When running locally, use localhost:8081 (mapped port)
const getProxyTarget = () => {
  // Check if we're in Docker (backend service name will resolve)
  // For Docker: use http://backend:8080
  // For local: use http://localhost:8081
  return process.env.VITE_PROXY_TARGET || 'http://backend:8080'
}

// https://vitejs.dev/config/
export default defineConfig({
  plugins: [react()],
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
  server: {
    port: 4000,
    proxy: {
      '/api': {
        target: getProxyTarget(),
        changeOrigin: true,
      },
      '/auth': {
        target: getProxyTarget(),
        changeOrigin: true,
      },
      '/jsonrpc': {
        target: getProxyTarget(),
        changeOrigin: true,
      },
      '/health': {
        target: getProxyTarget(),
        changeOrigin: true,
      },
    },
  },
  build: {
    outDir: 'dist',
    sourcemap: true,
    rollupOptions: {
      output: {
        manualChunks: (id) => {
          // Core React - loaded on every page
          if (id.includes('node_modules/react-dom')) return 'vendor-react';
          if (id.includes('node_modules/react/')) return 'vendor-react';
          if (id.includes('node_modules/react-router')) return 'vendor-react';
          if (id.includes('node_modules/scheduler')) return 'vendor-react';

          // Redux state management
          if (id.includes('node_modules/@reduxjs/toolkit')) return 'vendor-redux';
          if (id.includes('node_modules/react-redux')) return 'vendor-redux';
          if (id.includes('node_modules/redux')) return 'vendor-redux';
          if (id.includes('node_modules/immer')) return 'vendor-redux';
          if (id.includes('node_modules/reselect')) return 'vendor-redux';

          // MUI icons - separate chunk (large, tree-shakeable)
          if (id.includes('node_modules/@mui/icons-material')) return 'vendor-mui-icons';

          // Material UI core
          if (id.includes('node_modules/@mui/material')) return 'vendor-mui';
          if (id.includes('node_modules/@mui/system')) return 'vendor-mui';
          if (id.includes('node_modules/@mui/utils')) return 'vendor-mui';
          if (id.includes('node_modules/@mui/base')) return 'vendor-mui';
          if (id.includes('node_modules/@mui/private-theming')) return 'vendor-mui';

          // Emotion (MUI styling)
          if (id.includes('node_modules/@emotion')) return 'vendor-emotion';

          // Charts library - only needed for GraphView
          if (id.includes('node_modules/recharts')) return 'vendor-charts';
          if (id.includes('node_modules/d3-')) return 'vendor-charts';
          if (id.includes('node_modules/victory-vendor')) return 'vendor-charts';

          // Drag and drop - used by KanbanView
          if (id.includes('node_modules/@dnd-kit')) return 'vendor-dnd';

          // Virtual scrolling - used by ListView
          if (id.includes('node_modules/react-window')) return 'vendor-virtual';
          if (id.includes('node_modules/memoize-one')) return 'vendor-virtual';

          // Date utilities - used by CalendarView, GanttView
          if (id.includes('node_modules/date-fns')) return 'vendor-date';

          // HTTP client
          if (id.includes('node_modules/axios')) return 'vendor-http';

          // Lodash utilities
          if (id.includes('node_modules/lodash')) return 'vendor-lodash';
        },
      },
    },
  },
})

