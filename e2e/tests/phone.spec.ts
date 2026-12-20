import { devices, expect, type Locator, type Page } from '@playwright/test';
import {
  findTeller,
  gathered,
  guess,
  guessInput,
  hostGame,
  joinByLink,
  messages,
  pickWord,
  say,
  startButton,
  startGame,
  test,
  wordOptions,
} from './helpers';

const { defaultBrowserType, ...phone } = devices['Pixel 7'];
const smallPhone = { ...phone, viewport: { width: 360, height: 740 } };

async function expectFits(page: Page): Promise<void> {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow, 'page scrolls sideways').toBeLessThanOrEqual(0);
}

async function expectReachable(...controls: Locator[]): Promise<void> {
  for (const control of controls) {
    await control.scrollIntoViewIfNeeded(); // long words push things below the fold
    await expect(control).toBeInViewport({ ratio: 0.95 }); // scrolling rounds to whole pixels
  }
}

test('the waiting room fits a small phone', async ({ newPlayer, baseURL }) => {
  const atHome = { ...smallPhone, baseURL: baseURL!.replace('127.0.0.1', 'emojix.local') };
  const host = await newPlayer(atHome);
  await hostGame(host);
  const friend = await newPlayer(atHome);
  await joinByLink(friend, host.url());
  await expect(gathered(host)).toHaveCount(2);

  await expectFits(host);
  // Both without scrolling: one is held out to the others, the other ends the wait.
  await expect(host.getByRole('img', { name: 'QR code' })).toBeInViewport({ ratio: 1 });
  await expect(startButton(host)).toBeInViewport({ ratio: 1 });
});

test('a whole turn is playable on a phone', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: phone }));
  const [guesser] = guessers;
  await expectFits(teller);
  await expectReachable(...(await wordOptions(teller).all()));
  await expectFits(guesser);

  await pickWord(teller, guessers);

  await expectFits(teller);
  await expectReachable(teller.getByLabel('Word', { exact: true }));
  await expectReachable(guessInput(guesser), guesser.getByRole('button', { name: 'Guess' }));
});

test('the teller starts without lines from before the turn', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: phone }));
  await say(guessers[0], 'hurry up');
  await expect(messages(teller)).toContainText('hurry up');

  await pickWord(teller, guessers);
  await expect(messages(teller)).not.toContainText('hurry up');
  await guess(guessers[0], 'nonsense');

  await expect(messages(teller).getByRole('paragraph')).toHaveText([/nonsense/]);
});

test('the teller sees the guesses next to the picker', async ({ newPlayer }) => {
  // What is left of a common phone between the browser's bars.
  const device = { ...phone, viewport: { width: 390, height: 664 } };
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device }));
  await pickWord(teller, guessers);
  const search = teller.getByRole('searchbox', { name: 'Search emojis' });
  const before = await search.boundingBox();

  await guess(guessers[0], 'nonsense');

  const line = messages(teller).getByText('nonsense');
  await expect(line).toBeInViewport({ ratio: 0.95 });
  expect(await search.boundingBox()).toEqual(before); // nothing moves under a tapping finger
  await search.focus(); // the keyboard would cover the lower half
  await expect(line).toBeInViewport({ ratio: 0.95 });
  expect((await line.boundingBox())!.y).toBeLessThan(664 / 2);
  await expect(teller.getByRole('group', { name: 'Emojis' }).getByRole('button').first()).toBeInViewport({ ratio: 0.95 });
});

test('the box keeps the focus after a guess, so the keyboard stays open', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: phone }));
  const [guesser] = guessers;
  await pickWord(teller, guessers);
  await guesser.evaluate(() => {
    document.addEventListener('focusout', () => (document.body.dataset.blurred = 'yes'));
  });

  await guessInput(guesser).tap();
  await guesser.keyboard.type('first');
  await guesser.getByRole('button', { name: 'Guess' }).tap();
  await guesser.keyboard.type('second');
  await guesser.keyboard.press('Enter');
  await guesser.keyboard.type('third');

  await expect(messages(teller)).toContainText('second');
  await expect(guessInput(guesser)).toBeFocused();
  await expect(guessInput(guesser)).toHaveValue('third');
  expect(await guesser.evaluate(() => document.body.dataset.blurred)).toBeUndefined();
});

test('the guessing page does not scroll sideways on a small phone', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: smallPhone }));
  await pickWord(teller, guessers);

  await expectFits(guessers[0]);
});
