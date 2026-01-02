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
  },
})

