import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// Dev proxy: routes /api/* to the relevant backend service running on localhost.
// In production the nginx container handles the same routing.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      '/api/auth':           'http://localhost:8089',
      '/api/users':          'http://localhost:8089',
      '/api/api-keys':       'http://localhost:8089',
      '/api/rate-cards':     'http://localhost:8088',
      '/api/balances':       'http://localhost:8088',
      '/api/billing-records':'http://localhost:8088',
      '/api/carriers':       'http://localhost:8087',
      '/api/routes':         'http://localhost:8087',
      '/api/tenants':        'http://localhost:8087',
    },
  },
});
