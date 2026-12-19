import { expect, test as base, type BrowserContext, type BrowserContextOptions, type Locator, type Page } from '@playwright/test';

// The word buttons only the teller sees. Matched by form target, not copy.
export const wordOptions = (page: Page): Locator => page.locator('form[action$="/pick"] button');
export const guessInput = (page: Page): Locator => page.getByLabel('Your guess');
export const chatInput = (page: Page): Locator => page.getByRole('textbox', { name: 'Message' });
export const messages = (page: Page): Locator => page.locator('#messages');
// The player's own entry is the <strong> one.
export const playerRows = (page: Page): Locator => page.locator('.players').getByRole('listitem');

// Resolves once the page's live-update stream is connected. Start waiting
// before the action that (re)opens it: every stage change reconnects it.
const live = (page: Page) => page.waitForResponse((r) => r.url().endsWith('/sse'), { timeout: 10_000 });

type NewPlayer = (options?: BrowserContextOptions) => Promise<Page>;

// One context per player: separate cookies mean separate users. They are closed
// after the test; otherwise its game would keep running behind the next one.
export const test = base.extend<{ newPlayer: NewPlayer }>({
  newPlayer: async ({ browser }, use) => {
    const contexts: BrowserContext[] = [];
    await use(async (options) => {
      const context = await browser.newContext(options);
      contexts.push(context);
      return context.newPage();
    });
    await Promise.all(contexts.map((c) => c.close()));
  },
});

export async function hostGame(page: Page): Promise<void> {
  await page.goto('/');
  const connected = live(page);
  await page.getByRole('button', { name: 'New game' }).click();
  await expect(page).toHaveURL(/\/game\/[^/]+$/);
  await connected;
}

export async function joinByLink(page: Page, url: string): Promise<void> {
  const connected = live(page);
  await page.goto(url);
  await expect(page).toHaveURL(url);
  await connected;
}

export async function startGame(newPlayer: NewPlayer, players = 2, options: BrowserContextOptions = {}): Promise<Page[]> {
  const host = await newPlayer(options);
  await hostGame(host);
  const pages = [host];
  while (pages.length < players) {
    const friend = await newPlayer(options);
    await joinByLink(friend, host.url());
    pages.push(friend);
  }
  for (const page of pages) await expect(playerRows(page)).toHaveCount(players);
  return pages;
}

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
  const option = wordOptions(teller).first();
  const word = (await option.locator('.word-option-text').innerText()).trim();
  const connected = Promise.all([teller, ...guessers].map(live));
  await option.click();
  await connected;
  for (const g of guessers) await expect(guessInput(g)).toBeVisible();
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

// The letters shown on the board, "" while the word is still hidden.
export async function shownWord(page: Page): Promise<string> {
  const letters = await page
    .getByLabel('Word', { exact: true })
    .locator('.letter')
    .evaluateAll((els) => els.map((e) => (e.classList.contains('is-space') ? ' ' : e.textContent)));
  return letters.join('');
}
