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

test('each phone is offered only the way to install that it has', async ({ newPlayer }) => {
  const player = await newPlayer();
  await player.goto('/');
  const button = player.getByRole('button', { name: 'Install the app' });
  const hint = player.getByText('Add to Home Screen');
  await expect(button).toBeHidden();
  await expect(hint).toBeHidden();
  await player.evaluate(() => {
    const offer = Object.assign(new Event('beforeinstallprompt'), { prompt: () => (document.title = 'asked') });
    dispatchEvent(offer);
  });
  await button.click();
  await expect(player).toHaveTitle('asked');

  const iPhone = await newPlayer();
  await iPhone.addInitScript(() => Object.defineProperty(navigator, 'standalone', { value: false }));
  await iPhone.goto('/');
  await expect(iPhone.getByText('Add to Home Screen')).toBeVisible();
  await expect(iPhone.getByRole('button', { name: 'Install the app' })).toBeHidden();
});
