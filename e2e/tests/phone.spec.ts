import { devices, expect, type Locator, type Page } from '@playwright/test';
import { chatInput, findTeller, guessInput, pickWord, startGame, test, wordOptions } from './helpers';

async function expectUsable(page: Page, ...controls: Locator[]): Promise<void> {
  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow, 'page scrolls sideways').toBeLessThanOrEqual(0);
  for (const control of controls) await expect(control).toBeInViewport({ ratio: 1 });
}

test('a whole turn is playable on a phone', async ({ newPlayer }) => {
  const { defaultBrowserType, ...phone } = devices['Pixel 7'];
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, phone));
  const [guesser] = guessers;
  await expectUsable(teller, ...(await wordOptions(teller).all()));
  await expectUsable(guesser);

  await pickWord(teller, guessers);

  await expectUsable(teller, teller.getByLabel('Word', { exact: true }));
  await expectUsable(
    guesser,
    guessInput(guesser),
    guesser.getByRole('button', { name: 'Guess' }),
  );
  // Chat sits below the fold; scrolling must bring all of it up.
  await chatInput(guesser).scrollIntoViewIfNeeded();
  await expectUsable(guesser, chatInput(guesser), guesser.getByRole('button', { name: 'Send', exact: true }));
});
