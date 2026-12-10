import { test, expect, type Page } from '@playwright/test';
import { allIds, expectNoIds, open, reset } from './helpers';

const OUT = '../screenshots';

// Each screen: how to reach it from Today. All of them are checked for visible ids.
const screens: [string, (p: Page) => Promise<void>][] = [
  ['01-today', async () => {}],
  ['02-board', async (p) => { await p.keyboard.press('h'); await expect(p.getByText('Thursday')).toBeVisible(); }],
  ['03-task-detail', async (p) => { await p.getByText('API endpoints').first().dblclick(); await expect(p.getByRole('dialog', { name: 'Task detail' })).toBeVisible(); await p.waitForTimeout(400); }],
  ['04-projects', async (p) => { await p.keyboard.press('l'); await expect(p.locator('[role="tree"]').getByText('Backend', { exact: true })).toBeVisible(); }],
  ['05-focus', async (p) => { await p.getByText('Wireframes').first().click(); await p.keyboard.press('f'); await expect(p.getByText('up next:')).toBeVisible(); }],
  ['06-time', async (p) => { await p.keyboard.press('r'); await expect(p.getByText('By project')).toBeVisible(); await p.waitForTimeout(700); }],
  ['07-notes', async (p) => { await p.keyboard.press('n'); await expect(p.getByText('Launch checklist').first()).toBeVisible(); await p.waitForTimeout(300); }],
  ['08-plan-1-yesterday', async (p) => { await p.keyboard.press('p'); await expect(p.getByText('Step 1 of 4')).toBeVisible(); }],
  ['09-plan-2-add', async (p) => { await p.keyboard.press('p'); await p.getByRole('button', { name: 'Next' }).click(); await expect(p.getByText('Step 2 of 4')).toBeVisible(); await p.waitForTimeout(300); }],
  ['10-plan-3-fit', async (p) => { await p.keyboard.press('p'); await p.getByRole('button', { name: 'Next' }).click(); await p.getByRole('button', { name: 'Next' }).click(); await expect(p.getByText('Does it fit?')).toBeVisible(); }],
  ['11-plan-4-order', async (p) => { await p.keyboard.press('p'); for (let i = 0; i < 3; i++) await p.getByRole('button', { name: 'Next' }).click(); await expect(p.getByRole('button', { name: 'Start day' })).toBeVisible(); }],
  ['12-shutdown', async (p) => { await p.keyboard.press('o'); await expect(p.getByText('Today in review')).toBeVisible(); await p.waitForTimeout(500); }],
  ['13-backlog', async (p) => { await p.getByRole('button', { name: 'Backlog' }).first().click(); await expect(p.getByText('No due date')).toBeVisible(); }],
  ['14-backlog-panel', async (p) => { await p.keyboard.press('Shift+B'); await expect(p.getByText('Due this week')).toBeVisible(); }],
  ['15-projects-panel', async (p) => { await p.keyboard.press('Shift+P'); await p.locator('.pp .proj').first().click(); await p.waitForTimeout(300); }],
  ['16-search', async (p) => { await p.keyboard.press('/'); await p.locator('[data-search]').fill('token'); await expect(p.locator('.results').getByText('Fix token refresh race')).toBeVisible(); }],
  ['17-palette', async (p) => { await p.keyboard.press('Control+k'); await p.keyboard.type('go'); await p.waitForTimeout(200); }],
  ['18-shortcuts', async (p) => { await p.keyboard.press('?'); await expect(p.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeVisible(); }],
  ['19-closing', async (p) => { await p.keyboard.press('o'); await p.getByRole('button', { name: 'Done for today' }).click(); await expect(p.getByText("That's a wrap.")).toBeVisible(); await p.waitForTimeout(700); }],
  ['20-offline', async (p) => {
    await p.route('**/api/stream', (r) => r.abort());
    await p.evaluate(() => 0);
    await p.reload();
    await expect(p.getByRole('alert').filter({ hasText: 'offline' })).toBeVisible({ timeout: 10000 });
  }],
];

// The narrow layout: icon-only nav and an overlay right panel.
test('21-narrow light', async ({ page }) => {
  await reset();
  await page.setViewportSize({ width: 1024, height: 700 });
  await page.goto('/?theme=light');
  await expect(page.getByRole('heading', { name: 'Wednesday' })).toBeVisible();
  await page.waitForTimeout(400);
  await page.screenshot({ path: `${OUT}/21-narrow-light.png` });
});

for (const theme of ['light', 'dark'] as const) {
  for (const [name, go] of screens) {
    test(`${name} ${theme}`, async ({ page }) => {
      await reset();
      const ids = await allIds();
      await open(page, `?theme=${theme}`);
      await go(page);
      await page.mouse.move(1, 899);
      // Let enter transitions finish so dialogs are not caught half faded.
      await page.waitForFunction(() => document.getAnimations().every((a) => a.playState !== 'running' || a.effect?.getComputedTiming().iterations === Infinity));
      await page.waitForTimeout(250);
      await page.screenshot({ path: `${OUT}/${name}-${theme}.png` });
      await expectNoIds(page, ids, `${name} ${theme}`);
    });
  }
}
