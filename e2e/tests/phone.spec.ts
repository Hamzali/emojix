import { expect, type Locator, type Page } from '@playwright/test';
import {
  chatInput,
  findTeller,
  gathered,
  guess,
  guessInput,
  hostGame,
  joinByLink,
  messages,
  openEmojis,
  phone,
  pickWord,
  say,
  smallPhone,
  startButton,
  startGame,
  test,
  wordOptions,
} from './helpers';

async function expectFits(page: Page): Promise<void> {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow, 'page scrolls sideways').toBeLessThanOrEqual(0);
}

async function expectReachable(...controls: Locator[]): Promise<void> {
  for (const control of controls) {
    await control.scrollIntoViewIfNeeded();
    await expect(control).toBeInViewport({ ratio: 0.95 });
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
  await expect(host.getByRole('img', { name: 'QR code' })).toBeInViewport({ ratio: 1 });
  await expect(startButton(host)).toBeInViewport({ ratio: 1 });
});

test('a whole turn is playable on a phone', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: smallPhone }));
  const [guesser] = guessers;
  await expectFits(teller);
  await expectReachable(...(await wordOptions(teller).all()));
  await expectFits(guesser);

  await pickWord(teller, guessers);

  for (const page of [teller, guesser]) await expectFits(page);
  await expectReachable(teller.getByLabel('Word', { exact: true }));
  await expectReachable(guessInput(guesser), guesser.getByRole('button', { name: 'Guess' }));
});

test('a phone on its side keeps the controls on the screen', async ({ newPlayer }) => {
  const device = { ...phone, viewport: { width: 844, height: 390 } };
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3, { device }));
  const word = await pickWord(teller, guessers);
  for (let i = 1; i <= 6; i++) await guess(guessers[1], `nonsense ${i}`);
  await expect(messages(teller)).toContainText('nonsense 6');
  await expect(teller.getByRole('button', { name: 'Add an emoji' })).toBeInViewport({ ratio: 1 });

  await guess(guessers[0], word);
  await expect(guessers[0].getByText('You got it!')).toBeInViewport({ ratio: 1 });
  await expect(chatInput(guessers[0])).toBeInViewport({ ratio: 1 });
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

const withTheKeyboardOpen = 360;

test('the teller sees the guesses next to the picker', async ({ newPlayer }) => {
  const device = { ...phone, viewport: { width: 390, height: 664 } };
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device }));
  await pickWord(teller, guessers);
  await openEmojis(teller);
  const search = teller.getByRole('searchbox', { name: 'Search emojis' });
  await teller.locator('.picker').evaluate((el) => Promise.all(el.getAnimations().map((slide) => slide.finished)));
  const before = await search.boundingBox();

  await guess(guessers[0], 'nonsense');

  const line = messages(teller).getByText('nonsense');
  await expect(line).toBeInViewport({ ratio: 0.95 });
  expect(await search.boundingBox()).toEqual(before);
  await search.focus();
  await teller.setViewportSize({ width: 390, height: withTheKeyboardOpen });
  await expect(line).toBeInViewport({ ratio: 0.95 });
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
