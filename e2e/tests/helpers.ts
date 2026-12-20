import net, { type AddressInfo } from 'node:net';
import { expect, test as base, type BrowserContext, type BrowserContextOptions, type Locator, type Page } from '@playwright/test';

// The word buttons only the teller sees. Matched by form target, not copy.
export const wordOptions = (page: Page): Locator => page.locator('form[action$="/pick"] button');
// One box: it is labelled for guesses while there is something to guess.
export const guessInput = (page: Page): Locator => page.getByLabel('Your guess');
export const chatInput = (page: Page): Locator => page.getByRole('textbox', { name: 'Message' });
// The newest line comes first.
export const messages = (page: Page): Locator => page.locator('#messages');
// The player's own entry is the <strong> one.
export const playerRows = (page: Page): Locator => page.locator('.players').getByRole('listitem');

// Who is in the waiting room, and the button that ends it.
export const gathered = (page: Page): Locator => page.locator('#gathered').getByRole('listitem');
export const startButton = (page: Page): Locator => page.getByRole('button', { name: 'Start game' });

type NewPlayer = (options?: BrowserContextOptions) => Promise<Page>;

// One context per player: separate cookies mean separate users. They are closed
// after the test; otherwise its game would keep running behind the next one.
export const test = base.extend<{ newPlayer: NewPlayer }>({
  newPlayer: async ({ browser }, use) => {
    const contexts: BrowserContext[] = [];
    await use(async (options) => {
      const context = await browser.newContext(options);
      // Only web fonts come from elsewhere. The game must work without them.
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

// For tests that need a word of some length: three random ones can all be short.
export const longWords = [
  'Strawberry', 'Lighthouse', 'Helicopter', 'Crocodiles', 'Watermelon', 'Skateboard',
  'Basketball', 'Toothbrush', 'Rollercoaster', 'Grandmother', 'Hairdresser', 'Firefighter',
];

export async function hostGame(page: Page, rounds?: number, words?: string[]): Promise<void> {
  await page.goto('/');
  if (rounds || words) await openGameOptions(page);
  if (rounds) await page.getByLabel('Rounds').selectOption(String(rounds));
  if (words) {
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
  { rounds, device, words }: { rounds?: number; device?: BrowserContextOptions; words?: string[] } = {},
): Promise<Page[]> {
  const host = await newPlayer(device);
  await hostGame(host, rounds, words);
  const pages = [host];
  while (pages.length < players) {
    const friend = await newPlayer(device);
    await joinByLink(friend, host.url());
    pages.push(friend);
  }
  for (const page of pages) await expect(gathered(page)).toHaveCount(players);
  await startButton(host).click();
  // Hidden on the teller's phone, so not playerRows.
  for (const page of pages) await expect(page.locator('.players .player')).toHaveCount(players);
  return pages;
}

// The ranking on the final screen, best player first.
export const standings = (page: Page): Locator => page.locator('.standings').getByRole('listitem');

// Whoever is being offered words right now, and everybody else.
export async function findTeller(players: Page[]): Promise<{ teller: Page; guessers: Page[] }> {
  let teller: Page | undefined;
  await expect(async () => {
    const offered = await Promise.all(players.map((p) => wordOptions(p).count()));
    teller = players[offered.findIndex((n) => n > 0)];
    expect(teller, 'nobody is offered words').toBeDefined();
  }).toPass({ timeout: 15_000 });
  return { teller: teller!, guessers: players.filter((p) => p !== teller) };
}

// The teller picks the first word; returns it once every player can act.
export async function pickWord(teller: Page, guessers: Page[]): Promise<string> {
  const words = (await wordOptions(teller).locator('.word-option-text').allInnerTexts()).map((w) => w.trim());
  const word = words[0];
  await wordOptions(teller).first().click();
  await expect(teller.getByLabel('Word', { exact: true })).toBeVisible();
  for (const g of guessers) await expect(guessInput(g)).toBeVisible();
  // Without any emoji the turn would end early.
  for (const path of ['/hint', '/hint/clear']) {
    expect((await teller.request.post(teller.url() + path, { form: { emoji: '🍕' } })).ok()).toBe(true);
  }
  return word;
}

export async function guess(page: Page, text: string): Promise<void> {
  await guessInput(page).fill(text);
  await page.getByRole('button', { name: 'Guess' }).click();
}

export async function say(page: Page, text: string): Promise<void> {
  await chatInput(page).fill(text);
  await page.getByRole('button', { name: 'Send', exact: true }).click();
}

// The teller adds an emoji to the board by searching the picker for its name.
export async function sendHint(teller: Page, name: string): Promise<void> {
  await teller.getByRole('searchbox', { name: 'Search emojis' }).fill(name);
  await teller.getByRole('group', { name: 'Emojis' }).getByRole('button', { name, exact: true }).click();
}

export const hints = (page: Page): Locator => page.getByRole('status', { name: 'Emoji hints' }).getByRole('listitem');

// Returns once the form has answered: saved, or waiting for the end of the turn.
export async function rename(page: Page, name: string): Promise<void> {
  await page.getByRole('button', { name: 'Edit me' }).click();
  const editor = page.getByRole('dialog');
  await editor.getByLabel('Nickname').fill(name);
  const answered = page.waitForResponse((r) => r.url().endsWith('/profile'));
  await editor.getByRole('button', { name: 'Save' }).click();
  await answered;
}

// The letters shown on the board, "" while the word is still hidden.
export async function shownWord(page: Page): Promise<string> {
  const letters = await page
    .getByLabel('Word', { exact: true })
    .locator('.letter')
    .evaluateAll((els) => els.map((e) => (e.classList.contains('is-space') ? ' ' : e.textContent)));
  return letters.join('');
}

// A relay to the server that can be cut: Playwright's setOffline leaves an
// already open event stream connected.
export async function openWire(target: URL) {
  const sockets = new Set<net.Socket>();
  const streams = new Set<net.Socket>(); // clients that asked for live updates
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
    client.on('data', (sent) => void (sent.includes('/sse?') && streams.add(client)));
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
    // Live updates stop arriving and neither side is told, as when a phone sleeps.
    silence: () => {
      for (const client of streams) {
        client.pause();
        client.write = () => true;
      }
      streams.clear();
    },
    close: () => {
      cut();
      relay.close();
    },
  };
}

// As if the player switched to another app, or came back to the game.
export async function setVisible(page: Page, visible: boolean): Promise<void> {
  await page.evaluate((visible) => {
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => (visible ? 'visible' : 'hidden') });
    Object.defineProperty(document, 'hidden', { configurable: true, get: () => !visible });
    document.dispatchEvent(new Event('visibilitychange'));
  }, visible);
}
