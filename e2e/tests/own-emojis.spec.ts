import { expect, type Page } from '@playwright/test';
import { findTeller, hints, openEmojis, phone, pickWord, sendHint, startGame, test } from './helpers';

const undrawn = (page: Page) =>
  page.evaluate(() => [...document.querySelectorAll<SVGUseElement>('.emoji use')].filter((use) => use.checkVisibility() && !use.getBBox().width).map((use) => use.href.baseVal));

test('the keyboard and the board show our own drawings', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: phone }));
  await teller.evaluate(() => localStorage.setItem('emojix-recent', JSON.stringify(['👋🏽', '🦁', '🇹🇷'])));
  await pickWord(teller, guessers);
  await openEmojis(teller);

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

test('everyday words find a drawing, and a short search stays short', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: phone }));
  await pickWord(teller, guessers);
  await openEmojis(teller);
  const search = teller.getByRole('searchbox', { name: 'Search emojis' });
  const keys = teller.getByRole('group', { name: 'Emojis' }).getByRole('button');
  for (const [word, name] of [['skeleton', 'skull'], ['storm', 'tornado'], ['thief', 'ninja'], ['mom', 'woman'], ['judge', 'balance scale'], ['road', 'motorway'], ['trash', 'wastebasket']]) {
    await search.fill(word);
    await expect(keys.and(teller.getByRole('button', { name, exact: true })), word).toBeVisible();
  }
  await search.fill('s');
  await expect(keys).toHaveCount(60);
});
