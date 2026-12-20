import { devices, expect } from '@playwright/test';
import { pace } from '../playwright.config';
import { findTeller, gathered, hostGame, joinByLink, sendHint, startGame, test, wordOptions } from './helpers';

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
