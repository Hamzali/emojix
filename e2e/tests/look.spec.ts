import { expect, type Page } from '@playwright/test';
import {
  findTeller,
  gathered,
  guess,
  guessInput,
  hints,
  hostGame,
  joinByLink,
  messages,
  openEmojis,
  phone,
  pickWord,
  sendHint,
  smallPhone,
  startGame,
  test,
  withMotion,
  wordOptions,
} from './helpers';

const drawing = (page: Page, selector: string) => page.locator(selector).evaluate((el) => el.innerHTML);
const movesWithin = async (page: Page, selector: string): Promise<boolean> => {
  const before = await drawing(page, selector);
  await page.waitForTimeout(400);
  return before !== (await drawing(page, selector));
};

test('the emojis come up when the teller needs them and make room for the guesses again', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: smallPhone }));
  await pickWord(teller, guessers);
  const keys = teller.getByRole('group', { name: 'Emojis', exact: true });
  await expect(keys).toBeHidden();
  await guess(guessers[0], 'nonsense');
  const line = messages(teller).getByText('nonsense');
  await expect(line).toBeInViewport({ ratio: 1 });

  await openEmojis(teller);
  await expect(keys.getByRole('button').first()).toBeInViewport({ ratio: 1 });
  await expect(line).toBeInViewport({ ratio: 1 });
  await expect(teller.getByRole('searchbox')).not.toBeFocused();

  await teller.keyboard.press('Escape');
  await expect(keys).toBeHidden();
  await expect(teller.getByRole('button', { name: 'Add an emoji' })).toBeFocused();
  await openEmojis(teller);
  await line.tap();
  await expect(keys).toBeHidden();
});

test('the teller follows many guesses under a full board', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: smallPhone }));
  await pickWord(teller, guessers);
  for (let i = 0; i < 20; i++) await teller.request.post(`${teller.url()}/hint`, { form: { emoji: '🍕' } });
  await expect(hints(guessers[0])).toHaveCount(20);
  await teller.reload();
  await expect(hints(teller)).toHaveCount(20);
  for (const hint of await hints(teller).all()) await expect(hint).toBeInViewport({ ratio: 1 });

  const say = async (text: string) => {
    await guess(guessers[0], text);
    await expect(messages(teller)).toContainText(text);
  };
  for (let i = 1; i <= 8; i++) await say(`wrong ${i}`);
  await expect(messages(teller).getByText('wrong 8')).toBeInViewport({ ratio: 1 });
  expect(await messages(teller).evaluate((list) => {
    const { top, bottom } = list.getBoundingClientRect();
    return [...list.querySelectorAll('.msg')].filter((line) => {
      const box = line.getBoundingClientRect();
      return box.top >= top && box.bottom <= bottom + 1;
    }).length;
  })).toBeGreaterThanOrEqual(5);

  await messages(teller).evaluate((list) => (list.scrollTop = 0));
  await say('wrong 9');
  await expect(messages(teller).getByText('wrong 1', { exact: false }).first()).toBeInViewport();
  await teller.getByRole('button', { name: '1 new' }).tap();
  await expect(messages(teller).getByText('wrong 9')).toBeInViewport({ ratio: 1 });
  await expect(teller.locator('.unread')).toBeHidden();
});

test('a burst of guesses is followed to the last one', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 4, { device: smallPhone }));
  await pickWord(teller, guessers);
  for (let round = 1; round <= 5; round++) await Promise.all(guessers.map((guesser, i) => guess(guesser, `burst ${round} ${i}`)));
  await expect(messages(teller).locator('.msg')).toHaveCount(15);
  await expect(teller.locator('.unread')).toBeHidden();
  await expect(messages(teller).locator('.msg').last()).toBeInViewport({ ratio: 1 });
});

test('everyone in the waiting room stands there as their mascot, and can hold still', async ({ newPlayer }) => {
  const host = await newPlayer({ ...phone, ...withMotion });
  await hostGame(host);
  const seats = host.locator('.seat-name');
  await expect(seats).toHaveCount(1);
  const friend = await newPlayer({ ...phone, ...withMotion });
  await joinByLink(friend, host.url());
  await expect(gathered(host)).toHaveCount(2);
  await expect(seats).toHaveCount(2);

  const scene = 'svg[data-scene=lobby]';
  expect(await movesWithin(host, scene)).toBe(true);
  await host.getByRole('button', { name: 'Menu' }).tap();
  await host.getByRole('button', { name: 'Motion on' }).tap();
  await expect.poll(() => movesWithin(host, scene)).toBe(false);
  await host.reload();
  await expect(seats).toHaveCount(2);
  await expect.poll(() => movesWithin(host, scene)).toBe(false);

  await friend.close();
  await expect(seats).toHaveCount(1, { timeout: 15_000 });
});

test('the water sinks with the time and carries the teller', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: { ...phone, ...withMotion } }));
  await pickWord(teller, guessers);
  await sendHint(teller, 'pizza');
  const surface = () => guessers[0].locator('.water-near').evaluate((path) => path.getBoundingClientRect().top + 20);
  const mascot = () => guessers[0].locator('.water g g').first().evaluate((el) => el.getBoundingClientRect().top);
  const [level, floating] = [await surface(), await mascot()];
  await expect.poll(surface).toBeGreaterThan(level + 60);
  await expect.poll(mascot).toBeGreaterThan(floating + 40);
});

test('the phone keyboard takes the menu away only while it is open', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: phone }));
  await pickWord(teller, guessers);
  const [guesser] = guessers;
  const menu = guesser.getByRole('button', { name: 'Menu' });
  await expect(guessInput(guesser)).toBeFocused();
  await expect(menu).toBeVisible();

  const { width, height } = guesser.viewportSize()!;
  await guesser.setViewportSize({ width, height: 360 });
  await expect(menu).toBeHidden();
  await expect(guessInput(guesser)).toBeInViewport({ ratio: 1 });
  await guesser.setViewportSize({ width, height });
  await expect(menu).toBeVisible();
});

test('emojis arrive on the board in different ways', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: { ...phone, ...withMotion } }));
  await pickWord(teller, guessers);
  const arrivals = new Set<string>();
  for (let i = 1; i <= 4; i++) {
    await teller.request.post(`${teller.url()}/hint`, { form: { emoji: '🍕' } });
    await expect(hints(guessers[0])).toHaveCount(i);
    arrivals.add(await hints(guessers[0]).last().evaluate((el) => getComputedStyle(el).animationName));
  }
  expect(arrivals.size).toBe(4);
});

test('a word with a letter we do not draw stays readable', async ({ newPlayer }) => {
  const words = ['Œuvre', 'Čokoláda', 'Ёлка', '猫', 'قطة', 'नमस्ते', 'Straße', 'Smörgås', 'Ñandú', 'Þór'];
  const { teller } = await findTeller(await startGame(newPlayer, 2, { device: phone, words }));
  for (const option of await wordOptions(teller).all()) {
    const word = (await option.innerText()).trim();
    expect(words).toContain(word);
    await expect(option.getByText(word)).toBeInViewport({ ratio: 1 });
    expect((await option.getByText(word).boundingBox())!.width).toBeGreaterThan(20);
  }
});
