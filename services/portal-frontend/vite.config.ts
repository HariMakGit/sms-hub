import { defineConfig } from 'vite';
import react from '@vitejs/plugin-react';

// Dev proxy: routes /api/* and /v2/* to the relevant backend service running on localhost.
// In production the nginx container handles the same routing.
export default defineConfig({
  plugins: [react()],
  server: {
    port: 5173,
    proxy: {
      // Auth service
      '/api/auth':            'http://localhost:8089',
      '/api/users':           'http://localhost:8089',
      '/api/api-keys':        'http://localhost:8089',
      // Billing service
      '/api/rate-cards':      'http://localhost:8088',
      '/api/balances':        'http://localhost:8088',
      '/api/billing-records': 'http://localhost:8088',
      // Config service
      '/api/carriers':        'http://localhost:8087',
      '/api/routes':          'http://localhost:8087',
      '/api/tenants':         'http://localhost:8087',
      // Analytics service (billing profile: docker compose --profile billing up -d)
      '/api/analytics':       'http://localhost:8096',
      // HTTP gateway — message send
      '/v2':                  'http://localhost:8090',
      // CDR generator — message status
      '/api/cdrs':            'http://localhost:8086',
    },
  },
});
