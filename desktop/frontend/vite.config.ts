import { defineConfig } from 'vitest/config';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// In the browser the app calls /api, and this proxy forwards it to `tk serve`
// (or the dev server) with the bearer token, the same job the Wails shell does.
const target = process.env.TK_SERVE_URL ?? 'http://127.0.0.1:7878';
const token = process.env.TK_TOKEN ?? 'dev-token';

export default defineConfig({
  plugins: [svelte()],
  server: {
    port: Number(process.env.PORT ?? 5173),
    strictPort: true,
    proxy: {
      '/api': {
        target,
        rewrite: (p) => p.replace(/^\/api/, ''),
        headers: { Authorization: `Bearer ${token}` },
      },
    },
  },
  test: { environment: 'node', include: ['tests/**/*.test.ts'] },
});
