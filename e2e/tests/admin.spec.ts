import { expect } from '@playwright/test';
import { openGameOptions, phone, test } from './helpers';

test('the admin adds a list on a phone, hides a word, and players get the list', async ({ newPlayer }) => {
  const admin = await newPlayer(phone);
  await admin.goto('/admin');
  await admin.getByLabel('Admin password').fill('wrong');
  await admin.getByRole('button', { name: 'Log in' }).click();
  await expect(admin.getByRole('alert')).toHaveText('Wrong password.');
  await admin.getByLabel('Admin password').fill('e2e admin password');
  await admin.getByRole('button', { name: 'Log in' }).click();

  const title = `Cousins ${Date.now()}`;
  await admin.getByPlaceholder('New list name').fill(title);
  await admin.getByRole('button', { name: 'Add list' }).click();
  await admin.getByLabel('Add words').fill(['Ali', 'Banu', 'Cem', 'Defne', 'Ece', 'Fatma', 'Gül', 'Hale', 'Ilgın', 'Jale', 'Kaan'].join('\n'));
  await admin.getByRole('button', { name: 'Add words' }).click();
  await expect(admin.getByText('11 words · hidden from players')).toBeVisible();
  await admin.getByRole('button', { name: 'Show to players' }).click();
  await admin.getByRole('button', { name: 'Hide Kaan' }).click();
  await expect(admin.getByText('10 words · offered to players')).toBeVisible();
  await expect(admin.getByRole('button', { name: 'Show Kaan' })).toBeVisible();

  const overflow = await admin.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow, 'page scrolls sideways').toBeLessThanOrEqual(0);

  const player = await newPlayer();
  await player.goto('/');
  await openGameOptions(player);
  await player.getByLabel('Words', { exact: true }).selectOption(title);
  await player.getByRole('button', { name: 'New game' }).click();
  await expect(player).toHaveURL(/\/game\/[^/]+$/);
});
