import { devices, expect, type Page } from '@playwright/test';
import { pace } from '../playwright.config';
import { findTeller, guess, guessInput, hints, hostGame, joinByLink, pickWord, rename, sendHint, standings, startButton, startGame, test, wordOptions } from './helpers';

const { defaultBrowserType, ...phone } = devices['Pixel 7'];
const smallPhone = { ...phone, viewport: { width: 360, height: 640 } };

// Counts the tunes and buzzes of a page from now on, over reloads too. A tune is
// told by its first note, and only counts if the browser lets it be heard.
async function listen(page: Page): Promise<() => Promise<string[]>> {
  const heard: string[] = [];
  await page.exposeFunction('heard', (what: string) => void heard.push(what));
  const spy = () => {
    const names: Record<number, string> = { 523: 'turn or won', 659: 'got', 440: 'hurry' };
    let last = 0;
    const start = OscillatorNode.prototype.start;
    OscillatorNode.prototype.start = function (when) {
      if (this.context.state === 'running' && Date.now() - last > 100) (window as any).heard(names[this.frequency.value]);
      last = Date.now();
      return start.call(this, when);
    };
    navigator.vibrate = () => ((window as any).heard('buzz'), true);
  };
  await page.addInitScript(spy);
  await page.evaluate(spy);
  return async () => {
    await page.waitForTimeout(300);
    return heard.splice(0).sort();
  };
}

async function listeningGame(newPlayer: Parameters<typeof startGame>[0], players: number, rounds?: number) {
  const pages: Page[] = [await newPlayer()];
  const ears = new Map<Page, () => Promise<string[]>>();
  await hostGame(pages[0], rounds);
  while (pages.length < players) {
    pages.push(await newPlayer());
    await joinByLink(pages.at(-1)!, pages[0].url());
  }
  for (const page of pages) {
    ears.set(page, await listen(page));
    await page.getByRole('heading', { name: 'players here' }).click(); // sound needs a first touch
  }
  await startButton(pages[0]).click();
  return { pages, heard: (page: Page) => ears.get(page)!() };
}

test('the end of a turn shows the word, its emojis and who got it', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: smallPhone }));
  const [guesser] = guessers;
  const word = await pickWord(teller, guessers);
  await sendHint(teller, 'pizza');
  await guess(guesser, word);

  for (const page of [teller, guesser]) {
    const recap = page.locator('#recap');
    await expect(recap.getByRole('heading', { name: word })).toBeInViewport({ ratio: 1 });
    await expect(recap.getByText('🍕')).toBeInViewport({ ratio: 1 });
    await expect(recap.getByText('first +3')).toBeInViewport({ ratio: 1 });
  }
  await expect(guesser.getByText("You're next!")).toBeVisible();
});

test('your turn fills the screen of the next teller and changes the page title', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: smallPhone }));
  await expect(teller).toHaveTitle(/Your turn/);
  await expect(teller.getByRole('heading', { name: 'Your turn!' })).toBeInViewport({ ratio: 1 });
  await expect(wordOptions(teller).last()).toBeInViewport({ ratio: 0.95 });
  await expect(teller.getByRole('button', { name: 'Skip my turn' })).toBeInViewport({ ratio: 0.95 });
  await expect(guessers[0]).toHaveTitle('Emojix');

  await guess(guessers[0], await pickWord(teller, guessers));

  await expect(guessers[0]).toHaveTitle(/Your turn/); // without a reload
  await expect(teller).toHaveTitle('Emojix');
});

test('each phone sounds once, and only for its own player', async ({ newPlayer }) => {
  const { pages, heard } = await listeningGame(newPlayer, 3);
  const { teller, guessers } = await findTeller(pages);
  const [solver, other] = guessers;
  expect(await heard(teller)).toEqual(['buzz', 'turn or won']);
  await teller.reload();
  await expect(wordOptions(teller)).toHaveCount(3);

  // A phone with a wrong clock still knows when the last seconds begin.
  await other.evaluate(() => {
    const now = Date.now;
    Date.now = () => now() - 3_600_000;
  });
  const word = await pickWord(teller, guessers);
  await guess(solver, word);
  await expect(solver.getByText('You got it!')).toBeVisible();
  await expect(solver.locator('.confetti')).toHaveCount(1);
  expect(await heard(solver)).toEqual(['buzz', 'got']);
  await solver.reload();
  await expect(solver.getByText('You got it!')).toBeVisible();
  await expect(solver.locator('.confetti')).toHaveCount(0);

  await expect.poll(() => heard(other), { timeout: pace.turn * 1000 }).toEqual(['hurry']);
  expect(await heard(solver)).toEqual([]);
  expect((await heard(teller)).filter((what) => what !== 'hurry')).toEqual([]);
});

test('mute is remembered', async ({ newPlayer }) => {
  const { pages, heard } = await listeningGame(newPlayer, 2);
  const { teller, guessers } = await findTeller(pages);
  const [guesser] = guessers;
  const sounds = guesser.getByRole('button', { name: 'Sounds' });
  await expect(sounds).toHaveAttribute('aria-pressed', 'true');
  await sounds.click();
  await expect(sounds).toHaveAttribute('aria-pressed', 'false');
  const word = await pickWord(teller, guessers);
  await guesser.reload();
  await expect(sounds).toHaveAttribute('aria-pressed', 'false');

  await guess(guesser, word);

  await expect(guesser.locator('#recap')).toBeVisible();
  expect(await heard(guesser)).toEqual(['buzz']); // vibration is not a sound
});

test('a game without sound support plays on, and celebrates without motion', async ({ newPlayer }) => {
  const pages = await startGame(newPlayer, 2, { device: { reducedMotion: 'reduce' } });
  for (const page of pages) await page.addInitScript(() => Object.assign(window, { AudioContext: undefined }));
  const errors: Error[] = [];
  for (const page of pages) {
    page.on('pageerror', (e) => errors.push(e));
    await page.reload();
  }
  const { teller, guessers } = await findTeller(pages);
  await guess(guessers[0], await pickWord(teller, guessers));

  await expect(guessers[0].locator('.confetti')).toHaveCount(1);
  const moving = () => document.getAnimations().filter((a) => a instanceof CSSAnimation).length;
  expect(await guessers[0].evaluate(moving)).toBe(0);
  await expect(guessInput(guessers[0])).toHaveCount(0);
  expect(errors).toEqual([]);
});

test('the final screen shows every word with its emojis', async ({ newPlayer }) => {
  const players = await startGame(newPlayer, 2, { rounds: 1, device: smallPhone });
  const words: string[] = [];
  for (let turn = 0; turn < 2; turn++) {
    const { teller, guessers } = await findTeller(players);
    words.push(await pickWord(teller, guessers));
    await sendHint(teller, turn ? 'rocket' : 'pizza');
    await guess(guessers[0], words[turn]);
    await expect(teller.locator('#recap')).toBeVisible();
  }
  for (const page of players) {
    await expect(standings(page)).toHaveCount(2);
    const turns = page.locator('.gallery > li');
    await expect(turns).toHaveText([new RegExp(`🍕.*${words[0]}`, 's'), new RegExp(`🚀.*${words[1]}`, 's')]);
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
    await expect(page.getByRole('button', { name: 'Play again' })).toBeInViewport({ ratio: 0.95 });
  }
});

test('after a pick the search is empty, and its results stay until something is typed', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: smallPhone }));
  await pickWord(teller, guessers);
  const search = teller.getByRole('searchbox', { name: 'Search emojis' });
  const grid = teller.getByRole('group', { name: 'Emojis' });

  await sendHint(teller, 'robot');
  await expect(search).toHaveValue('');
  await expect(search).toBeFocused(); // the keyboard stays open
  await guess(guessers[0], 'nothing like it'); // a message, and the page redraws on a reconnect
  await teller.evaluate(() => (window as any).htmx.trigger('.redraw', 'retry'));
  await teller.waitForTimeout(500);
  await grid.getByRole('button', { name: 'robot', exact: true }).click(); // the same one again
  await expect(hints(teller)).toHaveText(['🤖', '🤖']);

  await search.press('Enter'); // nothing typed, nothing sent
  await search.pressSequentially('pizza');
  await search.press('Enter');
  await expect(hints(teller)).toHaveText(['🤖', '🤖', '🍕']);
  await expect(search).toHaveValue('');
  await teller.getByRole('button', { name: 'Smileys & Emotion' }).click();
  await expect(grid.getByRole('button', { name: 'grinning face', exact: true })).toBeVisible();
});

for (const width of [360, 390]) {
  test(`"Your turn!" keeps clear of the card's edges at ${width} px`, async ({ newPlayer }) => {
    const { teller } = await findTeller(await startGame(newPlayer, 2, { device: { ...phone, viewport: { width, height: 780 } } }));
    await expect(teller.locator('.chat')).toBeHidden(); // an empty box would only be noise
    const [text, card] = await teller.evaluate(() => {
      const range = document.createRange();
      range.selectNodeContents(document.querySelector('.my-turn')!);
      document.querySelectorAll('.my-turn').forEach((el) => ((el as HTMLElement).style.animation = 'none'));
      return [range.getBoundingClientRect().width, document.querySelector('.stage')!.clientWidth];
    });
    expect(text * 1.06).toBeLessThan(card - 16); // at its widest, mid-wiggle
  });
}

test('a note about a chat line does not look like an error', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2));
  await pickWord(teller, guessers);
  await sendHint(teller, 'pizza');
  await guess(guessers[0], 'this is clearly much longer than any answer could be');
  const note = guessers[0].getByText('Posted as chat');
  await expect(note).toBeVisible();
  const colour = await note.evaluate((el) => [getComputedStyle(el).color, getComputedStyle(document.body).color]);
  expect(colour[0]).toBe(colour[1]);
});

test('the widest names stay inside their cards on every screen of a small phone', async ({ newPlayer }, info) => {
  test.slow();
  // Elements that stick out of their card. A cut-off name counts by its box, not its text.
  const check = async (screen: string, page: Page) => {
    await page.screenshot({ path: info.outputPath(`${screen}.png`), fullPage: true });
    const out = await page.evaluate(() =>
      [...document.querySelectorAll<HTMLElement>('.stage, .rail, .chat')].flatMap((card) => {
        const { left, right } = card.getBoundingClientRect();
        return [...card.querySelectorAll<HTMLElement>('*')]
          .filter((el) => el.checkVisibility() && !el.closest('.confetti, .sr-only, .my-turn') && !el.matches('bdi'))
          .filter((el) => el.getBoundingClientRect().right > right + 1 || el.getBoundingClientRect().left < left - 1)
          .map((el) => `${el.tagName}.${el.className}`);
      }),
    );
    expect.soft(out, screen).toEqual([]);
    expect.soft(await page.evaluate(() => document.documentElement.scrollWidth), screen).toBeLessThanOrEqual(360);
  };

  const pages = [await newPlayer(smallPhone), await newPlayer(smallPhone)];
  await hostGame(pages[0], 1);
  await joinByLink(pages[1], pages[0].url());
  await rename(pages[0], 'W'.repeat(20));
  await rename(pages[1], 'M'.repeat(20));
  await expect(pages[0].getByText('M'.repeat(20)).first()).toBeVisible();
  await check('waiting-room', pages[0]);
  await startButton(pages[0]).click();

  for (const turn of [1, 2]) {
    const { teller, guessers } = await findTeller(pages);
    await check(`choosing-${turn}`, guessers[0]);
    const word = await pickWord(teller, guessers);
    await check(`no-hint-${turn}`, guessers[0]);
    for (let i = 0; i < turn; i++) await sendHint(teller, 'pizza'); // different, so there is an award
    await guess(guessers[0], 'nonsense');
    const line = await teller.locator('.messages').boundingBox();
    const text = await teller.getByText('nonsense').boundingBox();
    expect.soft(text!.x + text!.width, 'the guess next to the name').toBeLessThanOrEqual(line!.x + line!.width);
    await check(`telling-${turn}`, teller);
    await guess(guessers[0], word);
    await expect(teller.locator('#recap .recap-first')).toBeVisible();
    await check(`recap-${turn}`, teller);
  }
  await expect(pages[0].locator('#final .gallery')).toBeVisible();
  await expect(pages[0].locator('#final .award')).not.toHaveCount(0);
  await check('final', pages[0]);
});
