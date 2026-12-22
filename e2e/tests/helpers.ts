import net, { type AddressInfo } from 'node:net';
import { devices, expect, test as base, type BrowserContext, type BrowserContextOptions, type Locator, type Page } from '@playwright/test';

export const wordOptions = (page: Page): Locator => page.locator('form[action$="/pick"] button');
export const guessInput = (page: Page): Locator => page.getByLabel('Your guess');
export const chatInput = (page: Page): Locator => page.getByRole('textbox', { name: 'Message' });
export const messages = (page: Page): Locator => page.locator('#messages');
export const playerRows = (page: Page): Locator => page.locator('.players').getByRole('listitem');

export const gathered = (page: Page): Locator => page.locator('#gathered').getByRole('listitem');
export const startButton = (page: Page): Locator => page.getByRole('button', { name: 'Start game' });

const { defaultBrowserType, ...pixel } = devices['Pixel 7'];
export const phone = pixel;
export const withMotion = { reducedMotion: 'no-preference' } as const;
export const smallPhone = { ...phone, viewport: { width: 360, height: 640 } };

type NewPlayer = (options?: BrowserContextOptions) => Promise<Page>;

export const test = base.extend<{ newPlayer: NewPlayer }>({
  newPlayer: async ({ browser }, use) => {
    const contexts: BrowserContext[] = [];
    await use(async (options) => {
      const context = await browser.newContext({ reducedMotion: 'reduce', ...options });
      await context.route(/^https:/, (route) => route.abort());
      contexts.push(context);
      return context.newPage();
    });
    await Promise.all(contexts.map((c) => c.close()));
  },
});

export async function openGameOptions(page: Page): Promise<void> {
  await page.getByText('Change', { exact: true }).click();
}

export const longWords = [
  'Strawberry', 'Lighthouse', 'Helicopter', 'Crocodiles', 'Watermelon', 'Skateboard',
  'Basketball', 'Toothbrush', 'Rollercoaster', 'Grandmother', 'Hairdresser', 'Firefighter',
];

export async function hostGame(page: Page, words?: string[]): Promise<void> {
  await page.goto('/');
  if (words) {
    await openGameOptions(page);
    await page.getByLabel('Words', { exact: true }).selectOption('Your own words');
    await page.getByLabel('Your own words').fill(words.join('\n'));
  }
  await page.getByRole('button', { name: 'New game' }).click();
  await expect(page).toHaveURL(/\/game\/[^/]+$/);
}

export async function joinByLink(page: Page, url: string): Promise<void> {
  await page.goto(url);
  await expect(page).toHaveURL(url);
}

export async function startGame(
  newPlayer: NewPlayer,
  players = 2,
  { device, words }: { device?: BrowserContextOptions; words?: string[] } = {},
): Promise<Page[]> {
  const host = await newPlayer(device);
  await hostGame(host, words);
  const pages = [host];
  while (pages.length < players) {
    const friend = await newPlayer(device);
    await joinByLink(friend, host.url());
    pages.push(friend);
  }
  for (const page of pages) await expect(gathered(page)).toHaveCount(players);
  await startButton(host).click();
  for (const page of pages) await expect(page.locator('.players .player')).toHaveCount(players);
  return pages;
}

export const standings = (page: Page): Locator => page.locator('.standings').getByRole('listitem');

export async function findTeller(players: Page[]): Promise<{ teller: Page; guessers: Page[] }> {
  let teller: Page | undefined;
  await expect(async () => {
    const offered = await Promise.all(players.map((p) => wordOptions(p).count()));
    teller = players[offered.findIndex((n) => n > 0)];
    expect(teller, 'nobody is offered words').toBeDefined();
  }).toPass({ timeout: 15_000 });
  return { teller: teller!, guessers: players.filter((p) => p !== teller) };
}

export async function pickWord(teller: Page, guessers: Page[]): Promise<string> {
  const words = (await wordOptions(teller).locator('.word-option-text').allInnerTexts()).map((w) => w.trim());
  const word = words[0];
  await wordOptions(teller).first().click();
  await expect(teller.getByLabel('Word', { exact: true })).toBeVisible();
  for (const g of guessers) await expect(guessInput(g)).toBeVisible();
  await stopIdleCountdown(teller);
  return word;
}

async function stopIdleCountdown(teller: Page): Promise<void> {
  for (const path of ['/hint', '/hint/clear']) {
    expect((await teller.request.post(teller.url() + path, { form: { emoji: '🍕' } })).ok()).toBe(true);
  }
}

export async function stayOnThisScreen(page: Page): Promise<void> {
  await page.locator('.root > .redraw').evaluate((el) => el.remove());
}

export async function stayOnTheRecap(pages: Page[], endTurn: () => Promise<void>): Promise<void> {
  for (const page of pages) {
    await page.evaluate(() => {
      document.addEventListener('htmx:load', () => document.querySelector('.is-between > .redraw')?.remove());
      document.addEventListener('htmx:sseOpen', () => document.querySelector('.is-between')?.setAttribute('data-live', ''));
    });
  }
  await endTurn();
  await Promise.all(pages.map((page) => expect(page.locator('.is-between[data-live]')).toBeVisible()));
}

export async function guess(page: Page, text: string): Promise<void> {
  await guessInput(page).fill(text);
  await page.getByRole('button', { name: 'Guess' }).click();
}

export async function say(page: Page, text: string): Promise<void> {
  await chatInput(page).fill(text);
  await page.getByRole('button', { name: 'Send', exact: true }).click();
}

export async function openEmojis(teller: Page): Promise<void> {
  const add = teller.getByRole('button', { name: 'Add an emoji' });
  if (await add.isVisible()) await add.click();
}

export async function sendHint(teller: Page, name: string): Promise<void> {
  await openEmojis(teller);
  await teller.getByRole('searchbox', { name: 'Search emojis' }).fill(name);
  await teller.getByRole('group', { name: 'Emojis' }).getByRole('button', { name, exact: true }).click();
}

export const hints = (page: Page): Locator => page.getByRole('status', { name: 'Emoji hints' }).getByRole('listitem');

export async function openMenu(page: Page): Promise<void> {
  const menu = page.getByRole('button', { name: 'Menu' });
  if (await menu.isVisible()) await menu.click();
}

export async function rename(page: Page, name: string): Promise<void> {
  await openMenu(page);
  await page.getByRole('button', { name: 'Edit me' }).click();
  const editor = page.getByRole('dialog');
  await editor.getByLabel('Nickname').fill(name);
  const answered = page.waitForResponse((r) => r.url().endsWith('/profile'));
  await editor.getByRole('button', { name: 'Save' }).click();
  await answered;
}

export async function shownWord(page: Page): Promise<string> {
  const word = page.getByLabel('Word', { exact: true });
  const letters = await word
    .locator('.letter, .sr-only')
    .evaluateAll((els) => els.map((e) => (e.classList.contains('is-space') ? ' ' : e.textContent)));
  return letters.join('');
}

export async function openWire(target: URL) {
  const sockets = new Set<net.Socket>();
  const liveUpdateClients = new Set<net.Socket>();
  let up = true;
  const relay = net.createServer((client) => {
    if (!up) return client.destroy();
    const server = net.connect(Number(target.port), target.hostname);
    for (const s of [client, server]) {
      sockets.add(s);
      s.on('error', () => {});
      s.on('close', () => {
        sockets.delete(s);
        client.destroy();
        server.destroy();
      });
    }
    client.pipe(server).pipe(client);
    client.on('data', (sent) => void (sent.includes('/sse?') && liveUpdateClients.add(client)));
  });
  await new Promise<void>((ready) => relay.listen(0, '127.0.0.1', ready));
  const cut = () => {
    up = false;
    for (const s of sockets) s.destroy();
  };
  return {
    url: `http://127.0.0.1:${(relay.address() as AddressInfo).port}`,
    cut,
    restore: () => void (up = true),
    silence: () => {
      for (const client of liveUpdateClients) {
        client.pause();
        client.write = () => true;
      }
      liveUpdateClients.clear();
    },
    close: () => {
      cut();
      relay.close();
    },
  };
}

export async function setVisible(page: Page, visible: boolean): Promise<void> {
  await page.evaluate((visible) => {
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => (visible ? 'visible' : 'hidden') });
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => !visible });
    document.dispatchEvent(new Event('visibilitychange'));
  }, visible);
}
