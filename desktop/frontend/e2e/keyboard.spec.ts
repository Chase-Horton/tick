import { test, expect, type Page } from '@playwright/test';
import { TODAY, expectWrite, open, reset } from './helpers';

// The keyboard table from DESIGN.md, one case per row that has an action in the app.
const select = (title: string) => async (p: Page) => {
  await p.locator(`.row:has-text("${title}") .name`).first().click();
  await p.mouse.move(700, 880); // keep the pointer off any menu that opens
};

type Case = { name: string; setup?: (p: Page) => Promise<void>; keys: string[]; check: (p: Page) => Promise<void> };

const cases: Case[] = [
  { name: 'T today', setup: async (p) => p.keyboard.press('h'), keys: ['t'], check: async (p) => expect(p.getByRole('heading', { name: 'Wednesday' })).toBeVisible() },
  { name: 'H board', keys: ['h'], check: async (p) => expect(p.getByText('Thursday')).toBeVisible() },
  { name: 'L projects', keys: ['l'], check: async (p) => expect(p.locator('[role="tree"]')).toBeVisible() },
  { name: 'R time', keys: ['r'], check: async (p) => expect(p.getByText('By project')).toBeVisible() },
  { name: 'N notes', keys: ['n'], check: async (p) => expect(p.getByText('Launch checklist').first()).toBeVisible() },
  { name: 'F focus', setup: select('Fix token refresh race'), keys: ['f'], check: async (p) => expect(p.getByRole('heading', { name: 'Fix token refresh race' })).toBeVisible() },
  { name: 'P plan', keys: ['p'], check: async (p) => expect(p.getByText('Step 1 of 4')).toBeVisible() },
  { name: 'O shutdown', keys: ['o'], check: async (p) => expect(p.getByText('Today in review')).toBeVisible() },
  { name: 'j and k select', keys: ['j', 'j', 'k'], check: async (p) => expect(p.locator('.row.selected')).toContainText('Wireframes') },
  { name: 'Down selects', keys: ['ArrowDown', 'ArrowDown'], check: async (p) => expect(p.locator('.row.selected')).toContainText('Fix token refresh race') },
  { name: 'Shift+Down last, Shift+Up first', keys: ['Shift+ArrowDown'], check: async (p) => expect(p.locator('.row.selected')).toContainText('Rate limiter') },
  { name: 'G last', keys: ['Shift+G'], check: async (p) => expect(p.locator('.row.selected')).toContainText('Rate limiter') },
  { name: 'gg first', keys: ['j', 'j', 'j', 'g', 'g'], check: async (p) => expect(p.locator('.row.selected')).toContainText('Wireframes') },
  { name: 'Left and Right move between Board columns', setup: async (p) => { await p.keyboard.press('h'); await p.locator('.card:has-text("Book dentist")').click(); await p.mouse.move(700, 880); }, keys: ['ArrowRight'], check: async (p) => expect(p.locator('.card.selected')).toContainText('Login') },
  { name: 'Left from today reaches yesterday', setup: async (p) => { await p.keyboard.press('h'); await p.locator('.card:has-text("Book dentist")').click(); await p.mouse.move(700, 880); }, keys: ['ArrowLeft'], check: async (p) => expect(p.locator('.card.selected')).toContainText('Cache warmup') },
  { name: 'Shift+Right next day', keys: ['Shift+ArrowRight'], check: async (p) => expect(p.getByRole('heading', { name: 'Thursday' })).toBeVisible() },
  { name: 'Shift+Space back to today', keys: ['Shift+ArrowRight', 'Shift+ArrowRight', 'Shift+ '], check: async (p) => expect(p.getByRole('heading', { name: 'Wednesday' })).toBeVisible() },
  { name: 'A add task', keys: ['a'], check: async (p) => expect(p.locator('[data-add-task]')).toBeFocused() },
  { name: 'Enter opens detail', setup: select('Book dentist'), keys: ['Enter'], check: async (p) => expect(p.getByRole('dialog', { name: 'Task detail' })).toBeVisible() },
  { name: 'C completes', setup: select('Book dentist'), keys: ['c'], check: async () => expectWrite({ method: 'POST', path: '/tasks/c300/done' }) },
  { name: 'x completes', setup: select('Book dentist'), keys: ['x'], check: async () => expectWrite({ method: 'POST', path: '/tasks/c300/done' }) },
  { name: 'Space stops the running timer', keys: [' '], check: async () => expectWrite({ method: 'POST', path: '/timer/stop' }) },
  { name: 's starts the selected task', setup: select('Book dentist'), keys: ['s'], check: async () => expectWrite({ method: 'POST', path: '/timer/start' }, { task: 'c300' }) },
  { name: 'V adds a subtask', setup: select('Book dentist'), keys: ['v', ...'Call clinic'.split(''), 'Enter'], check: async () => expectWrite({ method: 'POST', path: '/tasks' }, { text: 'Call clinic', parent: 'c300' }) },
  { name: 'W sets the estimate', setup: select('Book dentist'), keys: ['w', 'Control+a', '4', '5', 'm', 'Enter'], check: async () => expectWrite({ method: 'PATCH', path: '/tasks/c300' }, { estimate: 45 }) },
  { name: '! sets priority', setup: select('Book dentist'), keys: ['!', 'Enter'], check: async () => expectWrite({ method: 'PATCH', path: '/tasks/c300' }, { priority: 'h' }) },
  { name: '@ sets the planned date', setup: select('Book dentist'), keys: ['@', 'Control+a', ...'tomorrow'.split(''), 'Enter'], check: async () => expectWrite({ method: 'PATCH', path: '/tasks/c300' }, { planned: 'tomorrow' }) },
  { name: '# sets tags', setup: select('Book dentist'), keys: ['#', 'Control+a', ...'health'.split(''), 'Enter'], check: async () => expectWrite({ method: 'PATCH', path: '/tasks/c300' }, { tags: ['health'] }) },
  { name: 'Q moves project', setup: select('Book dentist'), keys: ['q', 'Enter'], check: async () => expectWrite({ method: 'POST', path: '/tasks/c300/move' }, { project: 'p1', parent: null }) },
  { name: 'm moves project', setup: select('Book dentist'), keys: ['m', 'ArrowDown', 'Enter'], check: async () => expectWrite({ method: 'POST', path: '/tasks/c300/move' }, { project: 'p2', parent: null }) },
  { name: 'b blocks', setup: select('Book dentist'), keys: ['b', ...'clinic'.split(''), 'Enter'], check: async () => expectWrite({ method: 'POST', path: '/tasks/c300/block' }, { reason: 'clinic' }) },
  { name: 'b unblocks', setup: select('API endpoints'), keys: ['b'], check: async () => expectWrite({ method: 'POST', path: '/tasks/b102/unblock' }) },
  { name: 'S plans for today', setup: async (p) => { await p.keyboard.press('Shift+B'); await p.locator('.mini:has-text("Upgrade Go 1.25") .name').click(); }, keys: ['Shift+S'], check: async () => expectWrite({ method: 'PATCH', path: '/tasks/a202' }, { planned: TODAY }) },
  { name: 'D pushes to the next workday', setup: select('Book dentist'), keys: ['d'], check: async () => expectWrite({ method: 'PATCH', path: '/tasks/c300' }, { planned: '2026-12-10' }) },
  { name: 'Z moves to the backlog', setup: select('Book dentist'), keys: ['z'], check: async () => expectWrite({ method: 'PATCH', path: '/tasks/c300' }, { planned: null }) },
  { name: 'Ctrl+Up moves up', setup: select('Book dentist'), keys: ['Control+ArrowUp'], check: async () => expectWrite({ method: 'PUT', path: `/days/${TODAY}/order` }, ['b111', 'a200', 'b121', 'b102', 'c300', 'b112', 'b120']) },
  { name: 'J moves down', setup: select('Fix token refresh race'), keys: ['Shift+J'], check: async () => expectWrite({ method: 'PUT', path: `/days/${TODAY}/order` }, ['b111', 'b121', 'a200', 'b102', 'b112', 'c300', 'b120']) },
  { name: 'e opens in nvim', setup: select('Book dentist'), keys: ['e'], check: async () => expectWrite({ method: 'POST', path: '/tasks/c300/edit' }) },
  { name: 'E opens the running file', keys: ['Shift+E'], check: async () => expectWrite({ method: 'POST', path: '/tasks/b111/edit' }) },
  { name: 'dd deletes', setup: select('Book dentist'), keys: ['d', 'd'], check: async () => expectWrite({ method: 'DELETE', path: '/tasks/c300' }) },
  { name: 'Ctrl+Backspace deletes', setup: select('Book dentist'), keys: ['Control+Backspace'], check: async () => expectWrite({ method: 'DELETE', path: '/tasks/c300' }) },
  { name: 'u undoes', setup: select('Book dentist'), keys: ['z', 'u'], check: async () => expectWrite({ method: 'POST', path: '/undo' }) },
  { name: 'Ctrl+Z undoes', setup: select('Book dentist'), keys: ['z', 'Control+z'], check: async () => expectWrite({ method: 'POST', path: '/undo' }) },
  { name: '= toggles sequence', setup: async (p) => { await p.keyboard.press('l'); await p.locator('[data-key="b103"] .tt').click(); }, keys: ['='], check: async () => expectWrite({ method: 'PATCH', path: '/tasks/b103' }, { sequential: true }) },
  { name: 'Shift+F filter', keys: ['Shift+F'], check: async (p) => expect(p.getByRole('dialog', { name: 'Filter' })).toBeVisible() },
  { name: '/ search', keys: ['/'], check: async (p) => expect(p.locator('[data-search]')).toBeFocused() },
  { name: 'Ctrl+F search', keys: ['Control+f'], check: async (p) => expect(p.locator('[data-search]')).toBeVisible() },
  { name: 'Ctrl+K palette', keys: ['Control+k'], check: async (p) => expect(p.getByRole('dialog', { name: 'Command palette' })).toBeVisible() },
  { name: 'Shift+C timeline', keys: ['Shift+B', 'Shift+C'], check: async (p) => expect(p.locator('.tl .head')).toBeVisible() },
  { name: 'Shift+B backlog panel', keys: ['Shift+B'], check: async (p) => expect(p.locator('.panel').getByText('Backlog')).toBeVisible() },
  { name: 'Shift+P projects panel', keys: ['Shift+P'], check: async (p) => expect(p.locator('.panel .pp')).toBeVisible() },
  { name: 'Shift+L theme', keys: ['Shift+L'], check: async (p) => expect(p.locator('html')).toHaveAttribute('data-theme', 'dark') },
  { name: '? shortcut list', keys: ['?'], check: async (p) => expect(p.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeVisible() },
  { name: '< hides the nav', keys: ['<'], check: async (p) => expect(p.locator('nav.nav')).toBeHidden() },
  { name: '> hides the right panel', keys: ['>'], check: async (p) => expect(p.locator('aside.panel')).toBeHidden() },
  { name: 'Esc closes the sheet', setup: select('Book dentist'), keys: ['Enter', 'Escape'], check: async (p) => expect(p.getByRole('dialog', { name: 'Task detail' })).toBeHidden() },
  { name: 'Esc leaves focus', setup: select('Book dentist'), keys: ['f', 'Escape'], check: async (p) => expect(p.getByRole('heading', { name: 'Wednesday' })).toBeVisible() },
  { name: 'Up and Down move focus through today', setup: select('Wireframes'), keys: ['f', 'ArrowDown'], check: async (p) => expect(p.getByRole('heading', { name: 'Fix token refresh race' })).toBeVisible() },
  { name: 'Ctrl+Shift+A quick add', keys: ['Control+Shift+A'], check: async (p) => expect(p.getByRole('form', { name: 'Quick add' })).toBeVisible() },
  { name: 'Ctrl+Shift+Enter expands the sheet', setup: select('Book dentist'), keys: ['Enter', 'Control+Shift+Enter'], check: async (p) => expect(p.locator('.sheet.wide')).toBeVisible() },
  { name: 'Projects: a adds a child', setup: async (p) => { await p.keyboard.press('l'); await p.locator('[data-key="b121"] .tt').click(); }, keys: ['a', ...'Pick metrics'.split(''), 'Enter'], check: async () => expectWrite({ method: 'POST', path: '/tasks' }, { text: 'Pick metrics', parent: 'b121' }) },
  { name: 'Projects: < outdents', setup: async (p) => { await p.keyboard.press('l'); await p.locator('[data-key="b104"] .tt').click(); }, keys: ['<'], check: async () => expectWrite({ method: 'POST', path: '/tasks/b104/move' }, { parent: 'b100', position: 3 }) },
];

for (const c of cases) {
  test(`key: ${c.name}`, async ({ page }) => {
    await reset();
    await open(page);
    await c.setup?.(page);
    for (const k of c.keys) {
      await page.keyboard.press(k);
      await page.waitForTimeout(k === 'd' || k === 'g' ? 60 : 30);
    }
    await c.check(page);
  });
}
