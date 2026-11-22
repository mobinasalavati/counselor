import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';

const target = process.env.VITE_PROXY_TARGET ?? 'http://localhost:8080';

export default defineConfig({
  plugins: [react()],
  server: {
    host: true,
    port: 5173,
    watch: { usePolling: true },
    proxy: {
      '/api/v1': { target, changeOrigin: true },
      // The backend-owned student endpoints only; GET /s/<token> (the PIN page) falls through to the
      // SPA fallback, as in nginx.
      '^/s/[^/]+/verify-pin$': { target, changeOrigin: true },
      '^/s/logout$': { target, changeOrigin: true },
    },
  },
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./src/setupTests.ts'],
    css: false,
    unstubGlobals: true,
  },
});
