import { devices, expect, type Page } from '@playwright/test';
import { chatInput, findTeller, guess, guessInput, hints, hostGame, joinByLink, longWords, openGameOptions, pickWord, rename, sendHint, startButton, startGame, test, wordOptions } from './helpers';

const { defaultBrowserType, ...phone } = devices['Pixel 7'];
const smallPhone = { ...phone, viewport: { width: 360, height: 640 } };

const bar = (page: Page) => page.getByRole('group', { name: 'React to the story' });
const flying = (page: Page) => page.locator('.reactions .reaction');

// Counts the reactions that a page is sent, over redraws.
async function countReactions(page: Page): Promise<() => Promise<number>> {
  await page.evaluate(() => {
    (window as any).reactionsSeen = 0;
    document.body.addEventListener('htmx:load', (e) => {
      if ((e.target as HTMLElement).matches('.reaction')) (window as any).reactionsSeen++;
    });
  });
  return () => page.evaluate(() => (window as any).reactionsSeen);
}

test('reactions fly on the screens of those who know the word, then for all', async ({ newPlayer }, info) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3, { device: smallPhone }));
  const [solver, guesser] = guessers;
  const word = await pickWord(teller, guessers);
  await sendHint(teller, 'pizza');
  await expect(bar(guesser)).toHaveCount(0);
  await expect(bar(teller)).toHaveCount(0);
  const seenByGuesser = await countReactions(guesser);
  await guess(solver, word);
  for (const button of await bar(solver).getByRole('button').all()) {
    await expect(button).toBeInViewport({ ratio: 1 });
    expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44);
  }

  const layout = () => teller.evaluate(() => [...document.querySelectorAll('.hint-board, .picker, .word-display')].map((e) => JSON.stringify(e.getBoundingClientRect())));
  const before = await layout();
  await bar(solver).getByRole('button', { name: 'Funny' }).click();
  for (const page of [teller, solver]) await expect(flying(page)).toContainText('😂');
  expect(await layout()).toEqual(before);
  await teller.waitForTimeout(600);
  await teller.screenshot({ path: info.outputPath('teller.png') });
  await solver.screenshot({ path: info.outputPath('solver.png') });
  for (const page of [teller, solver]) await expect(flying(page)).toHaveCount(0); // gone by themselves
  expect(await seenByGuesser()).toBe(0);

  await guess(guesser, word);
  await expect(bar(guesser)).toBeVisible();
  await bar(guesser).getByRole('button', { name: 'Love it' }).click();
  for (const page of [teller, solver, guesser]) await expect(flying(page)).toContainText('❤️');
});

test('many reactions stay few on the screen, and none moves with reduced motion', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 2, { device: { ...smallPhone, reducedMotion: 'reduce' } }));
  await guess(guessers[0], await pickWord(teller, guessers));
  await bar(teller).getByRole('button', { name: 'Party' }).click();
  await expect(flying(guessers[0])).toBeVisible();
  expect(await flying(guessers[0]).evaluate((el) => [el.getAnimations().length, getComputedStyle(el).opacity])).toEqual([0, '1']);

  const most = await teller.evaluate(async () => {
    const htmx = (window as any).htmx;
    let max = 0;
    for (let i = 0; i < 40; i++) {
      htmx.swap('.reactions', '<span class="reaction">🥳</span>', { swapStyle: 'beforeend' });
      await new Promise((done) => setTimeout(done, 30));
      max = Math.max(max, document.querySelectorAll('.reaction').length);
    }
    return max;
  });
  expect(most).toBeLessThanOrEqual(12);
});

test('the recap of a full room, with totals and reactions, fits on one small phone', async ({ newPlayer }, info) => {
  test.slow();
  const pages = [await newPlayer(smallPhone)];
  await hostGame(pages[0], 1, longWords);
  while (pages.length < 4) {
    pages.push(await newPlayer(smallPhone));
    await joinByLink(pages.at(-1)!, pages[0].url());
  }
  await rename(pages[1], 'W'.repeat(20));
  await startButton(pages[0]).click();
  const { teller, guessers } = await findTeller(pages);
  const word = await pickWord(teller, guessers);
  for (const hint of ['pizza', 'rocket', 'robot']) await sendHint(teller, hint);
  for (const page of guessers) await guess(page, word);

  // The next turn comes soon here: keep the recap for as long as it is looked at.
  for (const page of [teller, guessers[0]]) await page.locator('.is-between > .redraw').evaluate((el) => el.remove());
  await bar(teller).getByRole('button', { name: 'Well told' }).click();
  await expect(flying(guessers[0])).toContainText('👏');
  await guessers[0].waitForTimeout(500);
  await guessers[0].screenshot({ path: info.outputPath('recap.png') });
  for (const page of [teller, guessers[0]]) {
    const recap = page.locator('#recap');
    await expect(recap.getByRole('list', { name: 'Points' }).getByRole('listitem')).toHaveCount(4);
    await expect(recap.getByText('first +3')).toHaveCount(1);
    await expect(recap.getByText('+5 for each right guess')).toHaveCount(1);
    await expect(recap.getByRole('heading', { name: word })).toBeInViewport({ ratio: 1 });
    await expect(recap.getByRole('list', { name: 'Points' })).toBeInViewport({ ratio: 1 });
    await expect(recap.locator('.next-up')).toBeInViewport({ ratio: 1 });
    await expect(bar(page)).toBeInViewport({ ratio: 1 });
  }

  // The same with every seat taken.
  await teller.evaluate(() => {
    const list = document.querySelector('.recap-players')!;
    while (list.children.length < 10) list.append(list.children[1].cloneNode(true));
    list.classList.add('is-long');
  });
  await teller.screenshot({ path: info.outputPath('recap-full-room.png') });
  await expect(teller.locator('.next-up')).toBeInViewport({ ratio: 1 });
  await expect(bar(teller)).toBeInViewport({ ratio: 1 });
});

test('the story that others reacted to wins an award', async ({ newPlayer }, info) => {
  const players = await startGame(newPlayer, 2, { rounds: 1, device: smallPhone });
  let loved = '';
  for (const story of ['pizza', 'rocket']) {
    const { teller, guessers } = await findTeller(players);
    const word = await pickWord(teller, guessers);
    await sendHint(teller, story);
    await guess(guessers[0], word);
    const fan = story === 'pizza' ? guessers[0] : teller; // a teller's own does not count
    await bar(fan).getByRole('button', { name: 'Funny' }).click();
    if (story === 'pizza') loved = word;
  }
  for (const page of players) {
    const award = page.locator('.award').filter({ hasText: 'Most loved story' });
    await expect(award).toContainText(`“${loved}” 🍕`);
  }
  await players[0].screenshot({ path: info.outputPath('final.png'), fullPage: true });

  // The longest names we give are not broken in the title.
  const title = players[0].locator('.final-title');
  for (const text of ['🐧\u00a0DancingNarwhal and 🐼\u00a0SnappyHedgehog tie!', '🐧\u00a0DancingNarwhal wins!']) {
    const lines = await title.evaluate((el, text) => {
      el.textContent = text;
      return [...text.matchAll(/[A-Z]\w+/g)].map((name) => {
        const range = document.createRange();
        range.setStart(el.firstChild!, name.index);
        range.setEnd(el.firstChild!, name.index + name[0].length);
        return range.getClientRects().length;
      });
    }, text);
    expect(lines.every((n) => n === 1), text).toBe(true);
    await title.screenshot({ path: info.outputPath(`title-${lines.length}.png`) });
  }
});

test('the recap stays for the others while the next teller picks', async ({ newPlayer }, info) => {
  const players = [await newPlayer(smallPhone)];
  await hostGame(players[0]);
  while (players.length < 3) {
    players.push(await newPlayer(smallPhone));
    await joinByLink(players.at(-1)!, players[0].url());
  }
  await rename(players[0], 'Grandma'); // who comes first tells first
  await startButton(players[0]).click();
  const { teller, guessers } = await findTeller(players);
  await expect(guessers[0].getByText('Waiting for')).toBeVisible(); // nothing to look back on yet
  const word = await pickWord(teller, guessers);
  await sendHint(teller, 'pizza');
  await guess(guessers[0], word);
  await expect(bar(guessers[0])).toBeVisible();
  await expect(guessers[0].getByText("Did you like Grandma's story?")).toBeInViewport({ ratio: 1 });
  await guessers[0].screenshot({ path: info.outputPath('solver.png') });
  await guess(guessers[1], word);

  const next = await findTeller(players);
  const reader = guessers.find((p) => p !== next.teller)!;
  expect(next.guessers).toContain(teller); // the other one who reads on
  await expect(next.teller.locator('#recap')).toHaveCount(0);
  for (const again of [false, true]) {
    if (again) await reader.reload();
    await expect(reader.getByRole('heading', { name: word })).toBeInViewport({ ratio: 1 });
    await expect(reader.locator('.picking')).toContainText(/is picking a word…\s*0:0\d/);
    await expect(reader.locator('.picking')).toBeInViewport({ ratio: 1 });
    await expect(bar(reader)).toBeInViewport({ ratio: 1 });
  }
  await expect(reader.getByText("Did you like Grandma's story?")).toBeVisible();
  await expect(teller.getByText('Did you like')).toHaveCount(0);
  await expect(teller.locator('.picking')).toBeVisible();

  // Over the picture, not over names and points.
  await bar(reader).getByRole('button', { name: 'Funny' }).click();
  for (const page of [reader, teller]) await expect(flying(page)).toContainText('😂');
  await reader.waitForTimeout(500);
  await reader.screenshot({ path: info.outputPath('picking.png') });
  const [lowest, list] = await reader.evaluate(() => [
    document.querySelector('#recap .reactions')!.getBoundingClientRect().bottom,
    document.querySelector('.recap-players')!.getBoundingClientRect().top,
  ]);
  expect(lowest).toBeLessThanOrEqual(list);
  await expect(flying(next.teller)).toHaveCount(0);

  const options = (await wordOptions(next.teller).allInnerTexts()).map((w) => w.trim());
  // Without the profile dialog, whose avatars have names like "Cowboy" and "Ghost".
  const [source, dialog] = (await (await reader.request.get(reader.url())).text()).split('<dialog');
  expect(dialog).toContain('profile-dialog');
  for (const option of options) expect(source).not.toMatch(new RegExp(`\\b${option}\\b`));
  await pickWord(next.teller, next.guessers);
  for (const page of next.guessers) await expect(page.locator('#recap')).toHaveCount(0);
});

test('the countdown goes on when names are redrawn while the next teller picks', async ({ newPlayer }) => {
  const players = await startGame(newPlayer, 2);
  const { teller, guessers } = await findTeller(players);
  await guess(guessers[0], await pickWord(teller, guessers));
  const line = teller.locator('.picking');
  await expect(line).toBeVisible();
  const redrawn = teller.waitForResponse((r) => r.request().headers()['hx-trigger'] === 'recap');
  await teller.evaluate(() => {
    for (const el of document.querySelectorAll('#recap, .picking-name')) (window as any).htmx.trigger(el, 'sse:profile');
  });
  await redrawn;
  await teller.waitForTimeout(200);
  const time = () => line.locator('.turn-timer-text').textContent();
  const before = await time();
  await expect.poll(time).not.toBe(before);
});

const laptops = [{ width: 1280, height: 720 }, { width: 1366, height: 650 }];

test('on a laptop the reactions are in view without scrolling, also in a room of 8', async ({ newPlayer }, info) => {
  test.slow();
  const players = await startGame(newPlayer, 8, { words: longWords, device: { viewport: laptops[0] } });
  const { teller, guessers } = await findTeller(players);
  const word = await pickWord(teller, guessers);
  for (const hint of ['pizza', 'rocket', 'robot', 'crab']) await sendHint(teller, hint);
  const [reader] = guessers;
  // Nothing may scroll for it, so no click of Playwright, which would scroll.
  const check = async (screen: string, page = reader) => {
    for (const size of laptops) {
      await page.setViewportSize(size);
      const name = `${screen}-${size.width}x${size.height}`;
      await page.screenshot({ path: info.outputPath(`${name}.png`) });
      for (const button of await bar(page).getByRole('button').all()) {
        const box = (await button.boundingBox())!;
        const hit = await button.evaluate((el) => {
          const { left, right, top, bottom } = el.getBoundingClientRect();
          const points = [[left + 4, top + 4], [right - 4, bottom - 4]];
          return points.every(([x, y]) => el.contains(document.elementFromPoint(x, y)));
        });
        expect.soft(hit && box.y >= 0 && box.y + box.height <= size.height, name).toBe(true);
      }
      const cut = await page.locator('.stage').evaluate((el) => el.scrollHeight - el.clientHeight);
      expect.soft(cut, `${name}: part of the stage is cut off`).toBeLessThanOrEqual(1);
      await expect.soft(chatInput(page), name).toBeInViewport({ ratio: 1 });
    }
  };

  await guess(reader, word);
  await expect(reader.getByText('You got it!')).toBeVisible();
  await check('solved');
  const funny = (await bar(reader).getByRole('button', { name: 'Funny' }).boundingBox())!;
  await reader.mouse.click(funny.x + funny.width / 2, funny.y + funny.height / 2);
  await expect(flying(reader)).toContainText('😂');

  for (const page of guessers.slice(1)) await guess(page, word);
  await expect(reader.locator('.is-between')).toBeVisible();
  await reader.locator('.is-between > .redraw').evaluate((el) => el.remove()); // look at it for longer
  await expect(reader.locator('.recap-player')).toHaveCount(8);
  await check('recap');

  // The next one picks, and the room is full.
  await expect(teller.locator('.picking')).toBeVisible();
  await teller.evaluate(() => {
    document.querySelector('.is-between > .redraw')!.remove();
    const list = document.querySelector('.recap-players')!;
    while (list.children.length < 10) list.append(list.children[1].cloneNode(true));
  });
  await check('picking', teller);
});

for (const count of [3, 8]) {
  test(`a word of five words is in view as a whole with ${count} players`, async ({ newPlayer }, info) => {
    test.slow();
    const names = ['Charlie', 'Matilda', 'Barbara', 'Caitlin', 'Dominic', 'Francis', 'Gabriel', 'Jessica', 'Melissa', 'Natalie'];
    const host = await newPlayer({ viewport: laptops[0] });
    await host.goto('/');
    await openGameOptions(host);
    await host.getByLabel('Words', { exact: true }).selectOption('Your own words');
    await host.getByLabel('Your own words').fill(names.map((n) => `${n} and the Chocolate Factory`).join('\n'));
    await host.getByRole('button', { name: 'New game' }).click();
    await expect(host).toHaveURL(/\/game\/(?!new)[^/]+$/);
    const players = [host];
    while (players.length < count) {
      const friend = await newPlayer({ viewport: laptops[0] });
      await joinByLink(friend, host.url());
      players.push(friend);
    }
    await startButton(host).click();
    const { teller, guessers } = await findTeller(players);
    const [reader] = guessers;
    await pickWord(teller, guessers);
    // The end of the turn must not redraw what is looked at.
    for (const page of [reader, teller]) await page.locator('.root > .redraw').evaluate((el) => el.remove());

    const check = async (board: string) => {
      for (const size of [...laptops, smallPhone.viewport]) {
        await reader.setViewportSize(size);
        const name = `${board}-${size.width}x${size.height}`;
        await reader.screenshot({ path: info.outputPath(`${name}.png`) });
        const parts = ['.word .letter', '.word-meta', '.hint-board', '.turn-timer-row', '#say-input', '.say-form button'];
        const hidden = await reader.evaluate((parts) => {
          const seen = (el: Element) => {
            const { left, right, top, bottom } = el.getBoundingClientRect();
            const x = (left + right) / 2;
            const ends = [top + 1, bottom - 1].map((y) => document.elementFromPoint(x, y));
            return left >= 0 && right <= innerWidth && ends.every((hit) => el.contains(hit));
          };
          return parts.filter((part) => {
            const all = [...document.querySelectorAll(part)];
            return !all.length || !all.every(seen);
          });
        }, parts);
        expect.soft(hidden, name).toEqual([]);
        await expect.soft(reader.getByText('29 letters · 5 words'), name).toBeInViewport({ ratio: 1, timeout: 500 });
        await expect.soft(guessInput(reader), name).toBeInViewport({ ratio: 1, timeout: 500 });
      }
    };
    for (const emoji of ['🍫', '🏭', '🎩']) await teller.request.post(teller.url() + '/hint', { form: { emoji } });
    for (const page of guessers) await guess(page, 'Willy Wonka');
    await expect(hints(reader)).toHaveCount(3);
    await check('three');
    for (const emoji of ['🍬', '👦', '🎫', '🍭', '👴', '🛏️', '🥤', '🐿️', '🍇', '🌰', '🧒', '🏠', '🥚', '📺', '🍬', '🧪', '🛗']) await teller.request.post(teller.url() + '/hint', { form: { emoji } });
    await expect(hints(reader)).toHaveCount(20);
    await check('full');

    for (const size of laptops) {
      await teller.setViewportSize(size);
      await teller.screenshot({ path: info.outputPath(`teller-${size.width}x${size.height}.png`) });
      const rows = await teller.locator('.picker-grid').evaluate((el) => el.clientHeight / el.querySelector('button')!.offsetHeight);
      expect.soft(rows, `rows of emojis at ${size.width}x${size.height}`).toBeGreaterThan(3);
    }
  });
}
