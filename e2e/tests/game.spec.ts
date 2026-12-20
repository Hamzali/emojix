import { expect } from '@playwright/test';
import { pace } from '../playwright.config';
import {
  chatInput,
  findTeller,
  gathered,
  guess,
  guessInput,
  hints,
  hostGame,
  joinByLink,
  messages,
  openWire,
  pickWord,
  playerRows,
  rename,
  say,
  sendHint,
  shownWord,
  standings,
  startButton,
  startGame,
  test,
  wordOptions,
  longWords,
} from './helpers';

test('a friend joins with the copied link and either of them starts the game', async ({ newPlayer }) => {
  const host = await newPlayer({ permissions: ['clipboard-read', 'clipboard-write'] });
  await hostGame(host);
  await expect(gathered(host)).toHaveCount(1);
  await expect(startButton(host)).toBeDisabled();
  await expect(host.getByText('at least one more player')).toBeVisible();

  await host.getByRole('button', { name: 'Copy link' }).click();
  await expect(host.getByRole('button', { name: 'Copied' })).toBeVisible();
  const link = await host.evaluate(() => navigator.clipboard.readText());

  const friend = await newPlayer();
  await joinByLink(friend, link);

  for (const page of [host, friend]) await expect(gathered(page)).toHaveCount(2);
  await rename(friend, 'Grandma');
  await expect(gathered(host).filter({ hasText: 'Grandma' })).toHaveCount(1);
  await host.getByRole('button', { name: 'Copy link' }).click(); // still works after the list was redrawn
  await expect(host.getByRole('button', { name: 'Copied' })).toBeVisible();

  await expect(wordOptions(host)).toHaveCount(0); // nothing starts by itself
  await startButton(friend).dblclick();
  const { teller, guessers } = await findTeller([host, friend]);
  await expect(wordOptions(teller)).toHaveCount(3);
  await expect(wordOptions(guessers[0])).toHaveCount(0);
});

test('the link can be copied over plain http', async ({ newPlayer, baseURL }) => {
  const host = await newPlayer({ baseURL: baseURL!.replace('127.0.0.1', 'emojix.local') });
  await hostGame(host);
  expect(await host.evaluate(() => isSecureContext)).toBe(false);
  const link = host.url();

  await host.getByRole('button', { name: 'Copy link' }).click();
  await expect(host.getByRole('button', { name: 'Copied' })).toBeVisible();

  await host.goto('/');
  await host.getByLabel('Game link or code').focus();
  await host.keyboard.press('ControlOrMeta+V');
  await expect(host.getByLabel('Game link or code')).toHaveValue(link);
});

test('the waiting room has a code to scan, unless only this computer could open it', async ({ newPlayer, baseURL }) => {
  const local = await newPlayer();
  await hostGame(local);
  await expect(local.getByText('network address')).toBeVisible();
  await expect(local.getByRole('img', { name: 'QR code' })).toHaveCount(0);

  const network = await newPlayer({ baseURL: baseURL!.replace('127.0.0.1', 'emojix.local') });
  await hostGame(network);
  await expect(network.getByRole('img', { name: 'QR code' })).toBeVisible();
  await expect(network.getByRole('link', { name: network.url() })).toBeVisible();
});

test('everyone who joins at once shows up in the waiting room', async ({ newPlayer }) => {
  const host = await newPlayer();
  await hostGame(host);
  await host.route(host.url(), async (route) => {
    const response = await route.fetch();
    await new Promise((done) => setTimeout(done, 1_000)); // the others join before this answer is shown
    await route.fulfill({ response });
  });

  for (let i = 0; i < 4; i++) {
    const friend = await newPlayer();
    await friend.request.get(host.url());
  }

  await expect(gathered(host)).toHaveCount(5);
});

test('a right guess shows up for everyone without a reload', async ({ newPlayer }) => {
  // Three players, so one right guess does not end the turn.
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3));
  const [solver, other] = guessers;
  const word = await pickWord(teller, guessers);
  expect(await shownWord(teller)).toBe(word);
  expect(await shownWord(solver)).not.toBe(word);

  await guess(solver, word.toUpperCase());

  await expect.poll(() => shownWord(solver)).toBe(word);
  await expect(guessInput(solver)).toBeHidden();
  for (const page of [solver, teller, other]) {
    await expect(playerRows(page).filter({ hasText: '✓' })).toHaveCount(1);
  }
  // The guesser still playing must not learn the word from the announcement.
  await expect(messages(other).getByRole('paragraph')).toHaveCount(1);
  // As a word of its own: a player may be called BubblySquirrel.
  await expect(messages(other)).not.toContainText(new RegExp(`\\b${word}\\b`, 'i'));
  await expect(guessInput(other)).toBeVisible();
});

test('a wrong guess gets feedback, clears the box and is shown to the others', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));
  const [guesser] = guessers;
  await pickWord(teller, guessers);

  await guess(guesser, 'nonsense');

  await expect(guesser.getByText('Nope')).toBeVisible();
  await expect(guessInput(guesser)).toHaveValue('');
  await expect(guessInput(guesser)).toBeVisible();
  await expect(messages(teller)).toContainText('nonsense');
});

test('the hint builds up live for the guesser', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));
  const [guesser] = guessers;
  await pickWord(teller, guessers);
  await expect(hints(guesser)).toHaveCount(0);
  await expect(chatInput(teller)).toHaveCount(0); // emojis are the teller's only voice

  await sendHint(teller, 'pizza');
  await expect(hints(guesser)).toHaveText(['🍕']);
  await sendHint(teller, 'rocket');

  for (const page of [teller, guesser]) await expect(hints(page)).toHaveText(['🍕', '🚀']);
});

test('chat arrives live, commas included', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));
  await pickWord(teller, guessers);

  // Too many words for any answer, so it is chat.
  await guess(guessers[0], 'red, green, blue, or maybe something else?');

  await expect(guessInput(guessers[0])).toHaveValue('');
  await expect(guessers[0].getByText('Posted as chat')).toBeVisible();
  for (const page of [teller, guessers[0]]) {
    await expect(messages(page).getByText('red, green, blue')).toHaveCount(1);
  }
});

test('a chat line with the answer is not shown to a player still guessing', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3));
  const word = await pickWord(teller, guessers);

  await guess(guessers[0], `psst, I think it is ${word}`);
  await guess(guessers[0], 'well maybe that was it, who knows');

  await expect(messages(guessers[1])).toContainText('that was it');
  await expect(messages(guessers[1])).not.toContainText(word);
});

test('a right guess with a trailing space counts', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3));
  const word = await pickWord(teller, guessers);

  await guess(guessers[0], `${word} `);

  await expect.poll(() => shownWord(guessers[0])).toBe(word);
});

test('a near miss is cheered on without helping the others', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3, { words: longWords }));
  const [guesser, other] = guessers;
  const word = await pickWord(teller, guessers);
  const nearly = word.slice(0, 2) + word.slice(1); // "Sllippers"; "Slipper" would be right

  await guess(guesser, nearly);
  await expect(guesser.getByText('So close!')).toBeVisible();
  await expect(messages(teller)).toContainText(nearly);
  await guess(guesser, 'nonsense');

  await expect(messages(other)).toContainText('nonsense');
  await expect(messages(other)).not.toContainText(nearly);
  await expect(guessInput(guesser)).toBeVisible(); // it did not count as right
});

test('the answer asked as a question is not brushed off', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3));
  const [guesser, other] = guessers;
  const word = await pickWord(teller, guessers);

  await guess(guesser, `is it ${word}?`);
  await expect(guesser.getByText('Type only the answer')).toBeVisible();
  await expect(messages(teller)).toContainText(word);
  await guess(guesser, word);

  await expect(messages(other)).toContainText('got it!');
  await expect(messages(other)).not.toContainText(word);
});

test('letters appear as time runs out, the same for everyone and after a reload', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3, { words: longWords }));
  const [one, two] = guessers;
  const word = await pickWord(teller, guessers);
  expect((await shownWord(one)).trim()).toBe('');
  await guessInput(one).fill('half a');

  await expect.poll(() => shownWord(one), { timeout: pace.turn * 1000 }).toMatch(/\S/);
  const letters = (await shownWord(one)).replace(/\s/g, '');
  expect(letters.length).toBeLessThanOrEqual(word.length / 3);
  expect(word).toContain(letters[0]);
  const seen = await shownWord(one);
  await expect.poll(() => shownWord(two)).toBe(seen);
  await expect(guessInput(one)).toHaveValue('half a');
  await two.reload();
  expect(await shownWord(two)).toBe(seen);
});

test('quick lines all arrive in order while answers are slow', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3));
  const [fast, other] = guessers;
  const word = await pickWord(teller, guessers);
  let answer = () => {};
  const typed = new Promise<void>((resolve) => (answer = resolve));
  await fast.route(/\/(guess|message)$/, async (route) => {
    const response = await route.fetch();
    await typed;
    await route.fulfill({ response });
  });

  await guess(fast, 'nonsense');
  await guess(fast, word);
  await guess(fast, word); // a double tap
  // What comes after the right guess is chat.
  await guess(fast, 'yay');
  await guess(fast, 'that was a nice one');
  await guessInput(fast).fill('still typing');
  answer();

  for (const page of [fast, teller, other]) {
    await expect(messages(page).getByRole('paragraph')).toHaveText([/that was a nice one/, /yay/, /got it/, /nonsense/]);
  }
  await expect(guessInput(fast)).toBeHidden();
  await expect(chatInput(fast)).toHaveValue('still typing');
  await say(fast, 'and chatting on');
  await expect(messages(other)).toContainText('and chatting on');
});

// A line and the board that a pick brings can overtake each other in any way.
for (const late of ['board', 'line'] as const) {
  test(`your own line stays when the ${late} comes late`, async ({ newPlayer }) => {
    const { teller, guessers } = await findTeller(await startGame(newPlayer, 3));
    const [slow, other] = guessers;
    let release = () => {};
    const released = new Promise<void>((resolve) => (release = resolve));
    let held = () => {};
    const holding = new Promise<void>((resolve) => (held = resolve));
    await slow.route(late === 'board' ? /\/game\/[^/]+$/ : /\/message$/, async (route) => {
      const response = late === 'board' ? await route.fetch() : undefined;
      held();
      await released;
      await route.fulfill({ response: response ?? (await route.fetch()) });
    });

    if (late === 'line') await say(slow, 'wait for me');
    const picked = pickWord(teller, late === 'line' ? guessers : [other]);
    await holding;
    if (late === 'board') {
      await say(slow, 'wait for me');
      await expect(messages(other)).toContainText('wait for me');
    }
    await picked;
    release();

    await expect(guessInput(slow)).toBeVisible();
    await expect(messages(other)).toContainText('wait for me');
    await guess(slow, 'nonsense');
    await expect(messages(slow).getByRole('paragraph')).toHaveText([/nonsense/, /wait for me/]);
  });
}

test('sending a line again after a lost answer does not double it', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));
  const [guesser] = guessers;
  await pickWord(teller, guessers);
  let lost = false;
  await guesser.route(/\/guess$/, async (route) => {
    if (lost) return route.continue();
    lost = true;
    await route.fetch(); // the server has it
    await route.abort();
  });

  await guess(guesser, 'nonsense');
  await expect(guesser.getByText("Can't reach the server")).toBeVisible();
  await expect(guessInput(guesser)).toHaveValue('nonsense');
  await guesser.getByRole('button', { name: 'Guess' }).click();
  await expect(guesser.getByText('Nope')).toBeVisible();
  await guess(guesser, 'nonsense'); // meant as a second one

  for (const page of [teller, guesser]) {
    await expect(messages(page).getByRole('paragraph')).toHaveText([/nonsense/, /nonsense/]);
  }
});

test('a half typed guess ends with its turn, half typed chat does not', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 4));
  const [solver, guesser, chatter] = guessers;
  const word = await pickWord(teller, guessers);

  await guessInput(guesser).fill('skyf');
  await guessInput(chatter).fill('wait, what on earth is that supposed to');
  await guess(solver, word);

  for (const page of [guesser, chatter]) await expect(chatInput(page)).toBeVisible({ timeout: (pace.turn + 3) * 1000 });
  await expect(chatInput(guesser)).toHaveValue('');
  await expect(chatInput(chatter)).toHaveValue('wait, what on earth is that supposed to');
});

test('typed text survives redraws, and a rename between turns shows live', async ({ newPlayer, baseURL }) => {
  const [host, other] = await startGame(newPlayer);
  const wire = await openWire(new URL(baseURL!));
  const typist = await newPlayer();
  await joinByLink(typist, wire.url + new URL(host.url()).pathname);
  const { teller } = await findTeller([host]); // the first to join tells first
  await chatInput(typist).fill('half a mess');

  await rename(other, 'Ada Lovelace');
  for (const page of [teller, typist]) {
    // Sooner than the pick timeout, which would redraw the names anyway.
    await expect(playerRows(page).filter({ hasText: 'Ada Lovelace' })).toHaveCount(1, { timeout: 3_000 });
  }

  const word = await pickWord(teller, [other, typist]); // redraws everyone
  await expect(guessInput(typist)).toHaveValue('half a mess');
  await guessInput(typist).fill('half');
  // Within a turn, only a page that missed something is redrawn.
  wire.cut();
  await guess(other, word);
  await expect(playerRows(teller).filter({ hasText: '✓' })).toHaveCount(1);
  wire.restore();

  await expect(playerRows(typist).filter({ hasText: '✓' })).toHaveCount(1);
  await expect(guessInput(typist)).toHaveValue('half');
  wire.close();
});

for (const back of ['at once', 'after a proxy answered 502']) {
  test(`a page that reconnects ${back} shows what changed back meanwhile`, async ({ newPlayer, baseURL }) => {
    const host = await newPlayer(); // in the waiting room nothing else redraws the page
    await hostGame(host);
    await rename(host, 'Ada');
    const wire = await openWire(new URL(baseURL!));
    const unlucky = await newPlayer();
    await joinByLink(unlucky, wire.url + new URL(host.url()).pathname);
    await expect(gathered(unlucky).filter({ hasText: 'Ada' })).toHaveCount(1);
    await rename(host, 'Grace');
    await expect(gathered(unlucky).filter({ hasText: 'Grace' })).toHaveCount(1);

    wire.cut();
    await rename(host, 'Ada');
    if (back !== 'at once') {
      // Caddy while the game restarts. The browser gives up on the stream then.
      await unlucky.route('**/game/**', (route) => route.fulfill({ status: 502 }));
      await unlucky.waitForResponse((r) => r.url().includes('/sse') && r.status() === 502);
      await unlucky.waitForResponse((r) => !r.url().includes('/sse') && r.status() === 502);
      await unlucky.unroute('**/game/**');
    }
    wire.restore();

    await expect(gathered(unlucky).filter({ hasText: 'Ada' })).toHaveCount(1);
    wire.close();
  });
}

test('a short connection loss keeps typed text and delivers missed chat once', async ({ newPlayer, baseURL }) => {
  const [host, other] = await startGame(newPlayer);
  const wire = await openWire(new URL(baseURL!));
  const unlucky = await newPlayer();
  await joinByLink(unlucky, wire.url + new URL(host.url()).pathname);
  const { teller } = await findTeller([host]); // the first to join tells first
  await pickWord(teller, [other, unlucky]);
  await guess(other, 'before');
  await expect(messages(unlucky)).toContainText('before');
  await guessInput(unlucky).fill('half');

  wire.cut();
  await guess(other, 'meanwhile');
  await expect(messages(teller)).toContainText('meanwhile');
  await expect(messages(unlucky)).not.toContainText('meanwhile');
  wire.restore();

  for (const line of ['meanwhile', 'before']) {
    await expect(messages(unlucky).getByText(line)).toHaveCount(1);
  }
  await expect(guessInput(unlucky)).toHaveValue('half');
  wire.close();
});

test('a name saved during a turn shows up when the turn ends', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));
  const [guesser] = guessers;
  const word = await pickWord(teller, guessers);

  await rename(teller, 'Ada Lovelace');
  const editor = teller.getByRole('dialog');
  await expect(editor.getByRole('status')).toBeVisible();
  await editor.getByRole('button', { name: 'Close' }).click();
  await expect(playerRows(guesser).filter({ hasText: 'Ada Lovelace' })).toHaveCount(0);

  await guess(guesser, word);

  for (const page of [teller, guesser]) {
    await expect(playerRows(page).filter({ hasText: 'Ada Lovelace' })).toHaveCount(1);
  }
});

test('once the word is guessed the other player tells', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));
  const word = await pickWord(teller, guessers);

  await guess(guessers[0], word);

  await expect(wordOptions(guessers[0])).toHaveCount(3);
  await expect(wordOptions(teller)).toHaveCount(0);
  await expect(guessInput(guessers[0])).toBeHidden();
});

test('a game ends with a ranking and both players land in the rematch', async ({ newPlayer }) => {
  const players = await startGame(newPlayer, 2, { rounds: 1 });
  const { teller: loser, guessers } = await findTeller(players);
  const [winner] = guessers;
  const word = await pickWord(loser, guessers);
  await guess(winner, word);
  // Nobody guesses in the winner's own turn, so the scores can't end level.
  await expect(wordOptions(winner)).toHaveCount(3);

  for (const page of players) {
    await expect(standings(page)).toHaveCount(2, { timeout: (pace.pick + pace.turn + pace.gap + 8) * 1000 });
    await expect(standings(page).first()).toContainText('🏆');
    await expect(standings(page).last()).not.toContainText('🏆');
  }
  await expect(standings(winner).first()).toContainText('(you)');
  await expect(standings(loser).last()).toContainText('(you)');

  const finished = winner.url();
  await loser.getByRole('button', { name: 'Play again' }).click();

  // One click is enough: the other final screen follows by itself.
  await expect(winner).not.toHaveURL(finished);
  for (const page of players) await expect(playerRows(page)).toHaveCount(2);
  expect(winner.url()).toBe(loser.url());
  await findTeller(players);
});

test('an undecided teller gets a word, and an idle game moves on at the pace the server was started with', async ({ newPlayer }) => {
  const { teller: first, guessers } = await findTeller(await startGame(newPlayer));
  const [second] = guessers;
  const slack = 3; // well below the default pace (80s turn, 20s pick, 5s gap)

  // The first teller never picks: one is picked for them and they can tell it.
  await expect(guessInput(second)).toBeVisible({ timeout: (pace.pick + slack) * 1000 });
  await expect(first.getByText('We picked this word for you')).toBeVisible();
  await expect.poll(() => shownWord(first)).not.toBe('');
  await sendHint(first, 'pizza');
  await expect(hints(second)).toHaveText(['🍕']);

  // Nobody guesses it.
  await expect(wordOptions(second)).toHaveCount(3, { timeout: (pace.turn + pace.gap + slack) * 1000 });
  await expect(wordOptions(first)).toHaveCount(0);
});

test('a player who closes the tab disappears for the others', async ({ newPlayer }) => {
  const [host, friend, leaver] = await startGame(newPlayer, 3);

  await leaver.context().close();

  for (const page of [host, friend]) {
    await expect(playerRows(page)).toHaveCount(2, { timeout: (pace.rejoin + 5) * 1000 });
  }
});
