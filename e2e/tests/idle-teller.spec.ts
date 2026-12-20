import { devices, expect } from '@playwright/test';
import { pace } from '../playwright.config';
import {
  chatInput,
  findTeller,
  gathered,
  guess,
  hostGame,
  joinByLink,
  messages,
  pickWord,
  say,
  sendHint,
  shownWord,
  startGame,
  test,
  wordOptions,
} from './helpers';

const { defaultBrowserType, ...phone } = devices['Pixel 7'];
const smallPhone = { ...phone, viewport: { width: 360, height: 740 } };

test('a teller who sends nothing is warned, then the turn ends early and everyone reads why', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));
  const [guesser] = guessers;
  await wordOptions(teller).first().click();

  await expect(teller.getByText('No emoji yet!')).toBeVisible();
  await expect(guesser.getByText('No emoji yet!')).toHaveCount(0);
  await expect(teller.getByText('You sent no emoji in time')).toBeVisible({ timeout: (pace.turn / 2) * 1000 });
  await expect(guesser.getByText('sent no emoji in time')).toBeVisible();
  await expect(wordOptions(guesser)).toHaveCount(3);
});

test('the first emoji takes the warning and the skip button away', async ({ newPlayer }) => {
  const { teller } = await findTeller(await startGame(newPlayer));
  await wordOptions(teller).first().click();
  await expect(teller.getByText('No emoji yet!')).toBeVisible();

  await sendHint(teller, 'pizza');
  await expect(teller.getByRole('button', { name: 'Skip my turn' })).toHaveCount(0);
  await expect(teller.getByText('No emoji yet!')).toHaveCount(0);
});

test('a teller can skip instead of picking', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: smallPhone }));
  const skip = teller.getByRole('button', { name: 'Skip my turn' });
  await expect(skip).toBeInViewport({ ratio: 1 });
  await skip.tap();

  await expect(teller.getByText('You skipped this turn')).toBeVisible();
  await expect(guessers[0].getByText('skipped this turn')).toBeVisible();
  await expect(wordOptions(guessers[0])).toHaveCount(3);
});

test('a tap on a word that just appeared does nothing, a key press does', async ({ newPlayer }) => {
  const { teller } = await findTeller(await startGame(newPlayer));
  const pick = async (how: 'tap' | 'key') => {
    // Redrawn as after Start, with the tap landing at once.
    await teller.addInitScript((how) => {
      document.addEventListener('DOMContentLoaded', () => {
        const word = document.querySelector<HTMLElement>('.word-option');
        if (!word) return;
        const { x, y, width, height } = word.getBoundingClientRect();
        const hit = document.elementFromPoint(x + width / 2, y + height / 2);
        (window as any).hitWord = !!hit?.closest('.word-option');
        if (how === 'key') word.focus();
      });
    }, how);
    await teller.reload();
  };
  await pick('tap');
  expect(await teller.evaluate(() => (window as any).hitWord)).toBe(false);
  await expect
    .poll(() => teller.locator('.word-option').first().evaluate((e) => getComputedStyle(e).pointerEvents))
    .toBe('auto');

  await pick('key');
  await teller.keyboard.press('Enter');
  await expect(teller.getByLabel('Word', { exact: true })).toBeVisible();
});

test('who scanned the code first reads that they are in', async ({ newPlayer, baseURL }) => {
  const atHome = { ...smallPhone, baseURL: baseURL!.replace('127.0.0.1', 'emojix.local') };
  const host = await newPlayer(atHome);
  await hostGame(host);
  const friend = await newPlayer(atHome);
  await joinByLink(friend, host.url());

  await expect(friend.getByText("You're in!")).toBeInViewport({ ratio: 1 });
  await expect(gathered(friend).filter({ hasText: '(you)' })).toBeInViewport({ ratio: 1 });
  await expect(host.getByText("You're in!")).toHaveCount(0);
  const top = async (text: string) => (await friend.getByText(text).boundingBox())!.y;
  expect(await top("You're in!")).toBeLessThan(await top('Others can scan this to join'));
});

for (const [name, hours] of [['ahead', 1], ['behind', -1]] as const) {
  test(`a phone whose clock is ${name} shows the right time left`, async ({ newPlayer }) => {
    const { teller } = await findTeller(await startGame(newPlayer));
    await teller.addInitScript((ms) => {
      const now = Date.now;
      Date.now = () => now() + ms;
    }, hours * 3_600_000);
    await teller.reload();
    const left = teller.getByRole('progressbar');
    const seconds = async () => Number(await left.getAttribute('aria-valuenow'));
    await expect.poll(seconds).toBeLessThanOrEqual(pace.pick);
    expect(await seconds()).toBeGreaterThan(0);

    await wordOptions(teller).first().click();
    await expect(teller.getByText('Tap an emoji to start')).toBeVisible();
    await teller.waitForTimeout(600); // the warning is checked four times a second
    await expect(teller.getByText('No emoji yet!')).toBeHidden();
    await expect(teller.getByText('No emoji yet!')).toBeVisible();
    await expect(teller.locator('.idle-left')).toHaveText(/^[12]$/);
  });
}

test('a lost redraw after the right guess is made up for', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3));
  const [lucky] = guessers;
  const word = await pickWord(teller, guessers);
  await lucky.route(lucky.url(), (route) => route.abort(), { times: 1 }); // the live updates stay connected
  await guess(lucky, word);
  await expect(messages(teller)).toContainText('got it');

  await expect(chatInput(lucky)).toBeVisible({ timeout: 4_000 }); // well before the turn ends
  await say(lucky, 'that was easy');
  await expect(messages(guessers[1])).toContainText('that was easy');
});

test('the warning and the skip button go away once somebody knows the word', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3));
  await wordOptions(teller).first().click();
  await expect(teller.getByText('Tap an emoji to start')).toBeVisible(); // the word choice has a skip button too
  await expect(teller.getByRole('button', { name: 'Skip my turn' })).toBeVisible();
  await guess(guessers[0], await shownWord(teller));
  await expect(teller.getByRole('button', { name: 'Skip my turn' })).toHaveCount(0);
  await expect(teller.getByText('Tap an emoji to start')).toBeVisible();
});

test('redraws lost one after the other are made up for with one request at a time', async ({ newPlayer }) => {
  const { guessers } = await findTeller(await startGame(newPlayer));
  const [page] = guessers;
  let asked = 0;
  await page.route(page.url(), (route) => {
    asked++;
    return route.abort();
  });
  await page.evaluate(async () => {
    for (let i = 0; i < 5; i++) {
      (window as any).htmx.trigger('.redraw', 'retry');
      await new Promise((done) => setTimeout(done, 100));
    }
  });
  asked = 0;
  await page.waitForTimeout(3_500);
  expect(asked).toBeGreaterThanOrEqual(2);
  expect(asked).toBeLessThanOrEqual(4); // five endless retries would be about 15
});

test('the picker opens on the recent emojis only once there are some to choose from', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: smallPhone }));
  await pickWord(teller, guessers);
  const openTab = teller.getByRole('group', { name: 'Emoji categories' }).locator('[aria-pressed="true"]');
  for (const [used, tab] of [
    [1, 'Smileys & Emotion'],
    [18, 'Recent'], // two rows
  ] as const) {
    await teller.evaluate(async (n) => {
      const { groups } = await (await fetch('/emoji.json')).json();
      localStorage.setItem('emojix-recent', JSON.stringify(groups[3].emoji.slice(0, n).map((e: string[]) => e[0])));
    }, used);
    await teller.reload();
    await expect(openTab).toHaveAccessibleName(tab);
  }
});
