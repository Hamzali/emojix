import { devices, expect } from '@playwright/test';
import { pace } from '../playwright.config';
import { findTeller, joinByLink, openGameOptions, pickWord, startButton, test } from './helpers';

const { defaultBrowserType, ...phone } = devices['Pixel 7'];
const smallPhone = { ...phone, viewport: { width: 360, height: 640 } };

test('a family picks the relaxed pace and gets more time', async ({ newPlayer }) => {
  const host = await newPlayer(smallPhone);
  await host.goto('/');
  await expect(host.getByText('Family mix · 2 rounds · Normal pace')).toBeInViewport({ ratio: 1 });
  await openGameOptions(host);
  await host.getByLabel('Time', { exact: true }).selectOption('Relaxed pace');
  await expect(host.getByText('2 rounds · Relaxed pace')).toBeVisible();
  await host.getByRole('button', { name: 'New game' }).click();
  await expect(host.getByText('2 rounds · Relaxed pace')).toBeVisible();

  const friend = await newPlayer(smallPhone);
  await joinByLink(friend, host.url());
  await expect(friend.getByText('2 rounds · Relaxed pace')).toBeVisible();
  await startButton(host).click();
  const { teller, guessers } = await findTeller([host, friend]);
  const timer = teller.getByRole('progressbar');
  await expect(timer).toHaveAttribute('aria-valuemax', String(pace.pick * 1.5));
  await pickWord(teller, guessers);
  for (const page of [teller, guessers[0]]) {
    await expect(page.getByRole('progressbar')).toHaveAttribute('aria-valuemax', String(pace.turn * 1.5));
  }
});
