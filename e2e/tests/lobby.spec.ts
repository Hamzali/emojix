import { devices, expect } from '@playwright/test';
import { findTeller, gathered, guess, joinByLink, openGameOptions, pickWord, startButton, test, wordOptions } from './helpers';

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

test('a huge paste is refused without losing it', async ({ newPlayer }) => {
  const page = await newPlayer(tinyPhone);
  await page.goto('/');
  await openGameOptions(page);
  const list = page.getByLabel('Words', { exact: true });
  await list.selectOption('Your own words');
  const huge = 'แมว '.repeat(6000);
  await page.getByLabel('Your own words').fill(huge);
  await openGameOptions(page); // closes them: the message must still come up
  await page.getByRole('button', { name: 'New game' }).click();

  await expect(page.getByLabel('Your own words')).toBeFocused();
  expect(await page.getByLabel('Your own words').evaluate((e: HTMLTextAreaElement) => e.validationMessage)).toContain('more than 200 words');
  await expect(page.getByLabel('Your own words')).toHaveValue(huge);

  await list.selectOption('Family mix'); // the text is not in the way of another list
  await page.getByRole('button', { name: 'New game' }).click();
  await expect(page).toHaveURL(/\/game\/(?!new)[^/]+$/);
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
  await startButton(host).click();
  const { teller, guessers } = await findTeller([host, friend]);
  expect(words).toEqual(expect.arrayContaining(await wordOptions(teller).allInnerTexts()));
  const word = await pickWord(teller, guessers);
  await guess(guessers[0], word.toLowerCase());
  await expect(guessers[0].getByRole('heading', { name: word, exact: true })).toBeVisible();
});

test('a Turkish game can be played without Turkish keys, and shows the word as it is written', async ({ newPlayer }) => {
  const host = await newPlayer();
  await host.goto('/');
  await openGameOptions(host);
  await host.getByLabel('Words', { exact: true }).selectOption('Türkçe');
  await host.getByRole('button', { name: 'New game' }).click();
  const friends = [await newPlayer(), await newPlayer()];
  for (const friend of friends) await joinByLink(friend, host.url());
  await expect(gathered(host)).toHaveCount(3);
  await startButton(host).click();

  const { teller, guessers } = await findTeller([host, ...friends]);
  const word = await pickWord(teller, guessers);
  const [one, two] = guessers;
  const typed = word.toLocaleLowerCase('tr').replace(/ı/g, 'i').normalize('NFD').replace(/\p{M}/gu, '');
  await guess(one, typed);
  // innerText is what players see. In capitals an i would turn into I, another letter in Turkish.
  const letters = one.getByLabel('Word', { exact: true }).locator('.letter:not(.is-space)');
  await expect.poll(async () => (await letters.allInnerTexts()).join('')).toBe(word.replace(/\s/g, ''));
  await guess(two, typed);
  await expect(two.getByRole('heading', { level: 1 })).toHaveText(word, { useInnerText: true });
});
