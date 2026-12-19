import { devices, expect, type Locator, type Page } from '@playwright/test';
import { chatInput, findTeller, guessInput, pickWord, startGame, test, wordOptions } from './helpers';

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
  await expectReachable(chatInput(guesser), guesser.getByRole('button', { name: 'Send', exact: true }));
});

test('the guessing page does not scroll sideways on a small phone', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: smallPhone }));
  await pickWord(teller, guessers);
  test.fail(true, 'the guess form does not shrink below about 385px');

  await expectFits(guessers[0]);
});
