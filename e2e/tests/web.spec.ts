import { expect } from '@playwright/test';
import { gathered, hostGame, test } from './helpers';

test('without internet the game says so and comes back by itself', async ({ newPlayer }) => {
  const player = await newPlayer({ serviceWorkers: 'allow' });
  await hostGame(player);
  const game = player.url();
  await player.evaluate(() => navigator.serviceWorker.ready);
  await expect.poll(() => player.evaluate(() => !!navigator.serviceWorker.controller)).toBe(true);

  await player.context().setOffline(true);
  await player.reload();
  await expect(player.getByRole('heading', { name: "Can't reach the game" })).toBeVisible();
  await expect(player.locator('.scene > g').first()).toBeAttached();

  await player.context().setOffline(false);
  await expect(gathered(player)).toHaveCount(1);
  expect(player.url()).toBe(game);
});

test('the browser finds nothing that stops it from installing the app', async ({ newPlayer }) => {
  const player = await newPlayer({ serviceWorkers: 'allow' });
  await player.goto('/');
  const browser = await player.context().newCDPSession(player);
  const { errors } = await browser.send('Page.getAppManifest');
  expect(errors).toEqual([]);
  const { installabilityErrors } = await browser.send('Page.getInstallabilityErrors');
  expect(installabilityErrors.filter(({ errorId }) => errorId !== 'in-incognito')).toEqual([]);
});
