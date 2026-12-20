import { expect, type Page } from '@playwright/test';
import {
  findTeller,
  guess,
  guessInput,
  hostGame,
  joinByLink,
  messages,
  openWire,
  pickWord,
  setVisible,
  standings,
  startButton,
  startGame,
  test,
} from './helpers';

// Chrome waits 3 s before it connects again by itself.
const atOnce = { timeout: 1_500 };

for (const how of ['dropped', 'silently dead'] as const) {
  test(`coming back to a ${how} connection shows what was missed at once`, async ({ newPlayer, baseURL }) => {
    const [host, other] = await startGame(newPlayer);
    const wire = await openWire(new URL(baseURL!));
    const sleeper = await newPlayer();
    await joinByLink(sleeper, wire.url + new URL(host.url()).pathname);
    const { teller } = await findTeller([host]);
    await pickWord(teller, [other, sleeper]);
    await guessInput(sleeper).fill('half');

    await setVisible(sleeper, false);
    if (how === 'dropped') wire.cut();
    else wire.silence();
    await guess(other, 'meanwhile');
    await expect(messages(teller)).toContainText('meanwhile');
    if (how === 'dropped') wire.restore();
    else await sleeper.waitForTimeout(5_500);
    await expect(messages(sleeper)).not.toContainText('meanwhile');
    await setVisible(sleeper, true);

    await expect(messages(sleeper).getByText('meanwhile')).toHaveCount(1, atOnce);
    await expect(guessInput(sleeper)).toHaveValue('half');
    await guess(other, 'and live again');
    await expect(messages(sleeper).getByText('and live again')).toHaveCount(1);
    wire.close();
  });
}

test('a short look at another app redraws nothing', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));
  await pickWord(teller, guessers);
  const [page] = guessers;
  await page.locator('.root').evaluate((e) => ((e as any).same = true));
  await setVisible(page, false);
  await page.waitForTimeout(1_000);
  await setVisible(page, true);
  await page.waitForTimeout(1_000);
  expect(await page.locator('.root').evaluate((e) => (e as any).same)).toBe(true);
});

// Stands in for the browser's wake lock and counts the locks that are held.
async function fakeWakeLock(page: Page): Promise<() => Promise<number>> {
  await page.addInitScript(() => {
    const held = new Set<object>();
    (window as any).heldLocks = () => held.size;
    const request = async () => {
      if (document.visibilityState !== 'visible') throw new DOMException('hidden', 'NotAllowedError');
      const lock = {
        released: false,
        release: async () => {
          lock.released = true;
          held.delete(lock);
        },
      };
      held.add(lock);
      // Browsers take the lock away from a page that is not seen.
      document.addEventListener('visibilitychange', () => document.visibilityState === 'hidden' && lock.release());
      return lock;
    };
    Object.defineProperty(navigator, 'wakeLock', { value: { request } });
  });
  return () => page.evaluate(() => (window as any).heldLocks());
}

test('the screen stays on from the first turn to the final screen', async ({ newPlayer }) => {
  const host = await newPlayer();
  const locks = await fakeWakeLock(host);
  await hostGame(host, 1);
  const friend = await newPlayer();
  await joinByLink(friend, host.url());
  await expect(startButton(host)).toBeEnabled();
  expect(await locks()).toBe(0); // nobody plays yet

  await startButton(host).click();
  await expect.poll(locks).toBe(1);
  await setVisible(host, false);
  await expect.poll(locks).toBe(0);
  await setVisible(host, true);
  await expect.poll(locks).toBe(1);

  for (let turn = 0; turn < 2; turn++) {
    const { teller, guessers } = await findTeller([host, friend]);
    const word = await pickWord(teller, guessers);
    expect(await locks()).toBe(1); // redraws ask for no second one
    await guess(guessers[0], word);
  }
  await expect(standings(host)).toHaveCount(2);
  await expect.poll(locks).toBe(0);
});

test('without a wake lock, as over plain http, the game just plays', async ({ newPlayer, baseURL }) => {
  const atHome = { baseURL: baseURL!.replace('127.0.0.1', 'emojix.local') };
  const host = await newPlayer(atHome);
  const errors: Error[] = [];
  host.on('pageerror', (e) => errors.push(e));
  await hostGame(host);
  expect(await host.evaluate(() => 'wakeLock' in navigator)).toBe(false);
  const friend = await newPlayer(atHome);
  await joinByLink(friend, host.url());
  await startButton(host).click();
  const { teller, guessers } = await findTeller([host, friend]);
  await pickWord(teller, guessers);
  await setVisible(host, false);
  await setVisible(host, true);
  expect(errors).toEqual([]);
});
