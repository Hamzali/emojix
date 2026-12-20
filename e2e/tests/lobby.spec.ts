import { devices, expect } from '@playwright/test';
import { findTeller, guess, joinByLink, openGameOptions, pickWord, shownWord, test, wordOptions } from './helpers';

const { defaultBrowserType, ...phone } = devices['Pixel 7'];
const tinyPhone = { ...phone, viewport: { width: 360, height: 640 } };

test('a new visitor on a small phone can start or join a game without scrolling', async ({ newPlayer }) => {
  const page = await newPlayer(tinyPhone);
  await page.goto('/');

  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow, 'page scrolls sideways').toBeLessThanOrEqual(0);
  for (const control of [
    page.getByText('Family mix · 2 rounds'),
    page.getByRole('button', { name: 'New game' }),
    page.getByLabel('Game link or code'),
    page.getByRole('button', { name: 'Join game' }),
  ]) {
    await expect(control).toBeInViewport({ ratio: 1 });
  }
});

test('a family plays with its own words, after fixing the list', async ({ newPlayer }) => {
  const words = ['Işık', 'Çay bardağı', "Grandma's soup", 'Ёлка', '猫', 'قطة', 'Zoë', 'Straße', 'Our cat', 'नमस्ते'];
  const host = await newPlayer(tinyPhone);
  await host.goto('/');
  await openGameOptions(host);
  await expect(host.getByLabel('Your own words')).toBeHidden();
  await host.getByLabel('Words', { exact: true }).selectOption('Your own words');
  await host.getByLabel('Your own words').fill(words.slice(1).join('\n'));
  await host.getByRole('button', { name: 'New game' }).click();

  await expect(host.getByRole('alert')).toHaveText('That makes 9 different words. Add at least 1 more.');
  await expect(host.getByRole('alert')).toBeInViewport();
  await expect(host.getByLabel('Your own words')).toHaveValue(words.slice(1).join('\n'));
  await host.getByLabel('Your own words').fill(words.join(', '));
  await host.getByRole('button', { name: 'New game' }).click();
  await expect(host).toHaveURL(/\/game\/(?!new)[^/]+$/);

  const friend = await newPlayer(tinyPhone);
  await friend.goto('/');
  await openGameOptions(friend);
  await expect(friend.getByLabel('Words', { exact: true }).getByRole('option').first()).toHaveText('Family mix');
  await expect(friend.getByLabel('Your own words')).toHaveValue('');
  await joinByLink(friend, host.url());
  const { teller, guessers } = await findTeller([host, friend]);
  expect(words).toEqual(expect.arrayContaining(await wordOptions(teller).allInnerTexts()));
  const word = await pickWord(teller, guessers);
  await guess(guessers[0], word.toLowerCase());
  await expect.poll(() => shownWord(guessers[0])).toBe(word);
});
