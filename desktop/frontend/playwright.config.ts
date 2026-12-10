import { defineConfig } from '@playwright/test';

// The dev server's clock is pinned so screenshots and projections are stable.
const NOW = '2026-12-09T11:20';
export const API = 'http://127.0.0.1:7979';

export default defineConfig({
  testDir: 'e2e',
  workers: 1,
  fullyParallel: false,
  timeout: 60_000,
  reporter: [['list']],
  use: { baseURL: 'http://localhost:5199', viewport: { width: 1440, height: 900 } },
  webServer: [
    { command: `cd .. && go run ./devserver -addr 127.0.0.1:7979 -now ${NOW}`, url: `${API}/__log`, reuseExistingServer: true, timeout: 120_000 },
    { command: `TK_SERVE_URL=${API} npx vite --port 5199`, url: 'http://localhost:5199', reuseExistingServer: true, timeout: 60_000 },
  ],
});
