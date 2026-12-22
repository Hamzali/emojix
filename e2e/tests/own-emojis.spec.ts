import { expect, type Page } from '@playwright/test';
import { findTeller, hints, phone, pickWord, sendHint, startGame, test } from './helpers';

const undrawn = (page: Page) =>
  page.evaluate(() => [...document.querySelectorAll<SVGUseElement>('.emoji use')].filter((use) => use.checkVisibility() && !use.getBBox().width).map((use) => use.href.baseVal));

test('the keyboard and the board show our own drawings', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: phone }));
  await teller.evaluate(() => localStorage.setItem('emojix-recent', JSON.stringify(['👋🏽', '🦁', '🇹🇷'])));
  await pickWord(teller, guessers);

  const tabs = teller.getByRole('group', { name: 'Emoji categories' }).getByRole('button');
  const keys = teller.getByRole('group', { name: 'Emojis' }).getByRole('button');
  await expect(tabs.first()).toBeVisible();
  for (const tab of (await tabs.all()).reverse()) {
    await tab.click();
    await expect(keys.first().locator('use')).toBeVisible();
    await expect.poll(() => undrawn(teller)).toEqual([]);
  }
  await expect(keys).toHaveCount(1);
  await expect(keys).toHaveAccessibleName('lion');

  await sendHint(teller, 'pizza');
  for (const page of [teller, ...guessers]) {
    await expect(hints(page)).toHaveText(['🍕']);
    await expect(hints(page).locator('use')).toBeVisible();
    expect(await undrawn(page)).toEqual([]);
  }
});
