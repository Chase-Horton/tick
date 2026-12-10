// Renders tk's logo to the PNGs the Windows build needs. Run from desktop/frontend:
//   node scripts/icons.mjs && (cd .. && go run ./tools/ico build/tray.ico ...)
import { chromium } from '@playwright/test';
import { mkdirSync } from 'node:fs';

const logo = (running) => `
<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" width="100%" height="100%">
  <defs><linearGradient id="g" x1="0" y1="0" x2="1" y2="1">
    <stop offset="0" stop-color="#fab387"/><stop offset="0.55" stop-color="#f38ba8"/><stop offset="1" stop-color="#cba6f7"/>
  </linearGradient></defs>
  <rect x="1" y="1" width="30" height="30" rx="9" fill="url(#g)"/>
  <path d="M9.5 16.5l4.2 4.2 8.8-9.4" fill="none" stroke="#fff" stroke-width="3.2" stroke-linecap="round" stroke-linejoin="round"/>
  ${running ? '<circle cx="25" cy="25" r="6.5" fill="#fe640b" stroke="#fff" stroke-width="2"/>' : ''}
</svg>`;

mkdirSync('../build/icons', { recursive: true });
const b = await chromium.launch();
for (const [name, running, sizes] of [['tray', false, [16, 24, 32, 48, 256]], ['tray-running', true, [16, 24, 32, 48, 256]], ['app', false, [1024]]]) {
  for (const s of sizes) {
    const p = await b.newPage({ viewport: { width: s, height: s } });
    await p.setContent(`<html><body style="margin:0;background:transparent">${logo(running)}</body></html>`);
    await p.screenshot({ path: `../build/icons/${name}-${s}.png`, omitBackground: true });
    await p.close();
  }
}
await b.close();
