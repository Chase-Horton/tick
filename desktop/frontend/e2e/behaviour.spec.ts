import { test, expect } from '@playwright/test';
import { API, TODAY, center, drag, expectWrite, open, reset, writes } from './helpers';

test.beforeEach(async () => {
  await reset();
});

test('dragging a card to tomorrow sends the planned update', async ({ page }) => {
  await open(page, '?view=board');
  const from = await center(page, '.card:has-text("Fix token refresh race")');
  const to = await center(page, '[data-day="2026-12-10"]');
  await drag(page, from, { x: to.x, y: to.y + 120 });
  await expectWrite({ method: 'PATCH', path: '/tasks/a200' }, { planned: '2026-12-10' });
  await expectWrite({ method: 'PUT', path: '/days/2026-12-10/order' });
  await expect(page.locator('[data-day="2026-12-10"]').getByText('Fix token refresh race')).toBeVisible();
});

test('dragging a backlog row onto Today plans it at the drop point', async ({ page }) => {
  await open(page);
  await page.keyboard.press('Shift+B');
  const from = await center(page, '.mini:has-text("Upgrade Go 1.25")');
  const to = await center(page, '.row:has-text("Review analytics plan")');
  await drag(page, from, { x: to.x, y: to.y - 10 });
  await expectWrite({ method: 'PATCH', path: '/tasks/a202' }, { planned: TODAY });
  await expectWrite({ method: 'PUT', path: `/days/${TODAY}/order` });
  const order = (await writes()).find((w) => w.path === `/days/${TODAY}/order`)!.body as string[];
  expect(order.indexOf('a202')).toBe(order.indexOf('b121') - 1);
});

test('dragging within today reorders the day', async ({ page }) => {
  await open(page);
  const from = await center(page, '.row:has-text("Book dentist")');
  const to = await center(page, '.row:has-text("Fix token refresh race")');
  await drag(page, from, { x: from.x, y: to.y - 12 });
  await expectWrite({ method: 'PUT', path: `/days/${TODAY}/order` }, ['b111', 'c300', 'a200', 'b121', 'b102', 'b112', 'b120']);
});

test('alt-dragging a card onto another makes it a subtask', async ({ page }) => {
  await open(page, '?view=board');
  const from = await center(page, '.card:has-text("Book dentist")');
  const to = await center(page, '.card:has-text("Review analytics plan")');
  await drag(page, from, to, { alt: true });
  await expectWrite({ method: 'POST', path: '/tasks/c300/move' }, { parent: 'b121' });
});

test('completing a task', async ({ page }) => {
  await open(page);
  await page.locator('.row:has-text("Review analytics plan") .circle').click();
  await expectWrite({ method: 'POST', path: '/tasks/b121/done' });
  await expect(page.locator('section.group').last().getByText('Review analytics plan')).toBeVisible();
});

test('completing a parent with open subtasks asks first', async ({ page }) => {
  await open(page, '?view=projects');
  await page.locator('[data-key="b103"] .tt').click();
  await page.locator('[role="tree"]').press('x');
  await expect(page.getByRole('dialog', { name: /Complete 2 open subtasks/ })).toBeVisible();
  await page.getByRole('button', { name: 'Complete all' }).click();
  await expectWrite({ method: 'POST', path: '/tasks/b103/done' }, { cascade: true });
});

test('starting and stopping the timer', async ({ page }) => {
  await open(page);
  const row = page.locator('.row:has-text("Book dentist")');
  await row.hover();
  await row.getByRole('button', { name: 'Start' }).click();
  await expectWrite({ method: 'POST', path: '/timer/start' }, { task: 'c300' });
  await expect(page.getByText('up next:')).toBeVisible(); // starting opens Focus
  await page.getByRole('button', { name: 'Stop' }).click();
  await expectWrite({ method: 'POST', path: '/timer/stop' });
  await expect(page.getByRole('button', { name: 'Start', exact: true })).toBeVisible();
});

test('starting an unordered group asks which subtask', async ({ page }) => {
  await open(page, '?view=projects');
  await page.locator('[data-key="b103"] .tt').click();
  await page.locator('[role="tree"]').press('s');
  await page.getByRole('option', { name: 'Token refresh' }).click();
  await expectWrite({ method: 'POST', path: '/timer/start' }, { task: 'b105' });
});

test('blocking with a reason', async ({ page }) => {
  await open(page);
  await page.locator('.row:has-text("Book dentist") .name').click();
  await page.keyboard.press('b');
  await page.locator('[data-dialog-input]').fill('waiting on the clinic');
  await page.keyboard.press('Enter');
  await expectWrite({ method: 'POST', path: '/tasks/c300/block' }, { reason: 'waiting on the clinic' });
  await expect(page.locator('.row:has-text("Book dentist")').getByText(/blocked 0d · waiting on the clinic/)).toBeVisible();
});

test('editing markdown saves, and a file changed on disk shows the conflict bar', async ({ page }) => {
  await open(page);
  await page.getByText('Wireframes').first().dblclick();
  const ed = page.locator('[data-editor]');
  await ed.click();
  await page.keyboard.press('Control+End');
  await page.keyboard.type('- [ ] Mobile\n');
  await expect(page.getByText(/saved \d+:\d\d/)).toBeVisible({ timeout: 4000 });
  const save = (await writes()).find((w) => w.path === '/tasks/b111/file')!;
  expect((save.body as { text: string }).text).toContain('- [ ] Mobile');

  // Someone edits the file in nvim, then we type again.
  await fetch(`${API}/__touch/b111`, { method: 'POST' });
  await page.keyboard.type('- [ ] Tablet');
  await page.keyboard.press('Control+s');
  await expect(page.getByRole('alert').filter({ hasText: 'changed on disk' })).toBeVisible();
  await page.getByRole('button', { name: 'Overwrite' }).click();
  await expect(page.getByRole('alert').filter({ hasText: 'changed on disk' })).toBeHidden();
  const saves = (await writes()).filter((w) => w.path === '/tasks/b111/file');
  expect(saves.length).toBe(3);
  expect((saves[2].body as { text: string }).text).toContain('- [ ] Tablet');
});

test('the conflict bar can reload the disk version', async ({ page }) => {
  await open(page);
  await page.getByText('Wireframes').first().dblclick();
  await page.locator('[data-editor]').click();
  await fetch(`${API}/__touch/b111`, { method: 'POST' });
  await page.keyboard.type('x');
  await page.keyboard.press('Control+s');
  await page.getByRole('button', { name: 'Reload' }).click();
  await expect(page.locator('[data-editor]')).toHaveValue(/Edited in nvim\./);
});

test('changing the heading renames the task', async ({ page }) => {
  await open(page);
  await page.getByText('Book dentist').first().dblclick();
  const ed = page.locator('[data-editor]');
  await ed.click();
  await page.keyboard.press('Control+Home');
  await page.keyboard.press('End');
  await page.keyboard.type(' and optician');
  await page.keyboard.press('Control+s');
  await expect(page.locator('.row').getByText('Book dentist and optician')).toBeVisible();
});

test('typing in the add row creates a task with directives', async ({ page }) => {
  await open(page);
  await page.keyboard.press('a');
  await page.keyboard.type('Call the bank !h ~30m #money');
  await page.keyboard.press('Enter');
  await expectWrite({ method: 'POST', path: '/tasks' }, { text: 'Call the bank !h ~30m #money', planned: TODAY });
  await expect(page.locator('.row:has-text("Call the bank")').getByText('!h')).toBeVisible();
});

test('a note mention shows a title chip and saves back as the id', async ({ page }) => {
  await open(page, '?view=notes');
  const ed = page.locator('[data-editor]');
  await expect(page.locator('.mention').first()).toHaveText(/API endpoints/);
  await ed.click();
  await page.keyboard.press('Control+End');
  await page.keyboard.type('See ^');
  await page.locator('.picker input').fill('Renew');
  await page.getByRole('button', { name: /Renew passport/ }).click();
  await expectWrite({ method: 'PUT', path: '/notes/n001/file' });
  const save = (await writes()).filter((w) => w.path === '/notes/n001/file').pop()!;
  expect((save.body as { text: string }).text).toMatch(/See \^c301/);
  expect(await ed.inputValue()).not.toContain('c301');
});

test('projects tree: add, rename, indent, reorder', async ({ page }) => {
  await open(page, '?view=projects');
  const tree = page.locator('[role="tree"]');
  await page.locator('[data-key="b121"] .tt').click();
  await tree.press('o');
  await page.keyboard.type('Draft press kit');
  await page.keyboard.press('Enter');
  await expectWrite({ method: 'POST', path: '/tasks' }, { text: 'Draft press kit', project: 'p1', position: 4 });
  await expect(page.locator('.row').getByText('Draft press kit')).toBeVisible();
  await tree.press('c');
  await page.keyboard.press('Control+a');
  await page.keyboard.type('Draft the press kit');
  await page.keyboard.press('Enter');
  await expect(page.locator('.row').getByText('Draft the press kit')).toBeVisible();
  await tree.press('>');
  await expectWrite({ method: 'POST', path: '/tasks/t501/move' }, { parent: 'b121', position: 0 });
  await page.locator('[data-key="b104"] .tt').click();
  await tree.press('J');
  await expectWrite({ method: 'POST', path: '/tasks/b104/move' }, { parent: 'b103', position: 1 });
});

test('the Azure Boards chip opens the card without opening the task', async ({ page }) => {
  await page.addInitScript(() => {
    const w = window as unknown as { opened: string[] };
    w.opened = [];
    window.open = ((url: string) => { w.opened.push(url); return null; }) as typeof window.open;
  });
  const url = 'https://dev.azure.com/acme/Shop/_workitems/edit/4301';
  const opened = () => page.evaluate(() => (window as unknown as { opened: string[] }).opened);
  await open(page);
  const chip = page.locator('.row:has-text("Fix token refresh race") .az');
  await expect(chip).toHaveText('#4301');
  await expect(page.locator('.row:has-text("Book dentist") .az')).toHaveCount(0);
  await chip.click();
  expect(await opened()).toEqual([url]);
  await expect(page.getByRole('dialog', { name: 'Task detail' })).toHaveCount(0);

  await open(page, '?view=board');
  await page.locator('.card:has-text("Fix token refresh race") .az').click();
  expect(await opened()).toEqual([url]);

  await open(page);
  await page.getByText('Fix token refresh race').first().dblclick();
  const sheet = page.getByRole('dialog', { name: 'Task detail' });
  await sheet.getByRole('button', { name: '#4301' }).click();
  expect(await opened()).toEqual([url]);
});
