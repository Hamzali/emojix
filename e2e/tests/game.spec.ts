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
  await expect(messages(other)).not.toContainText(word, { ignoreCase: true });
  await expect(guessInput(other)).toBeVisible();
});

test('a wrong guess gets feedback, clears the box and is shown to the others', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));
  const [guesser] = guessers;
  await pickWord(teller, guessers);

  await guess(guesser, 'nonsense'); // one word: longer than the answer is refused

  await expect(guesser.locator('.guess-form .guess-flash')).not.toBeEmpty();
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

  await say(guessers[0], 'red, green, blue');

  await expect(chatInput(guessers[0])).toHaveValue('');
  for (const page of [teller, guessers[0]]) {
    await expect(messages(page).getByText('red, green, blue')).toHaveCount(1);
  }
});

test('the answer typed into chat is not shown to a player still guessing', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3));
  const word = await pickWord(teller, guessers);

  await say(guessers[0], `psst, ${word}`);
  await expect(chatInput(guessers[0])).toHaveValue('');
  await say(guessers[0], 'that was it');

  await expect(messages(guessers[1])).toContainText('that was it');
  await expect(messages(guessers[1])).not.toContainText(word);
});

test('a right guess with a trailing space counts', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3));
  const word = await pickWord(teller, guessers);

  await guess(guessers[0], `${word} `);

  await expect.poll(() => shownWord(guessers[0])).toBe(word);
});

test('quick guesses and chat lines all arrive in order while answers are slow', async ({ newPlayer }) => {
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
  await say(fast, 'first line');
  await say(fast, 'second line');
  await chatInput(fast).fill('still typing');
  answer();

  for (const page of [fast, teller, other]) {
    const lines = messages(page).getByRole('paragraph');
    await expect(lines.filter({ hasText: /nonsense|got it/ })).toHaveText([/nonsense/, /got it/]);
    await expect(lines.filter({ hasText: /(first|second) line/ })).toHaveText([/first line/, /second line/]);
  }
  await expect(guessInput(fast)).toBeHidden();
  await expect(chatInput(fast)).toHaveValue('still typing');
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
  await guessInput(typist).fill('half a gue');
  // Within a turn, only a page that missed something is redrawn.
  wire.cut();
  await guess(other, word);
  await expect(playerRows(teller).filter({ hasText: '✓' })).toHaveCount(1);
  wire.restore();

  await expect(playerRows(typist).filter({ hasText: '✓' })).toHaveCount(1);
  await expect(guessInput(typist)).toHaveValue('half a gue');
  await expect(chatInput(typist)).toHaveValue('half a mess');
  wire.close();
});

test('a short connection loss keeps typed text and delivers missed chat once', async ({ newPlayer, baseURL }) => {
  const [host, other] = await startGame(newPlayer);
  const wire = await openWire(new URL(baseURL!));
  const unlucky = await newPlayer();
  await joinByLink(unlucky, wire.url + new URL(host.url()).pathname);
  const { teller } = await findTeller([host]); // the first to join tells first
  await pickWord(teller, [other, unlucky]);
  await say(other, 'before');
  await expect(messages(unlucky)).toContainText('before');
  await guessInput(unlucky).fill('half a gue');
  await chatInput(unlucky).fill('half a mess');

  wire.cut();
  await say(other, 'while you were away');
  await expect(messages(teller)).toContainText('while you were away');
  await expect(messages(unlucky)).not.toContainText('while you were away');
  wire.restore();

  for (const line of ['while you were away', 'before']) {
    await expect(messages(unlucky).getByText(line)).toHaveCount(1);
  }
  await expect(guessInput(unlucky)).toHaveValue('half a gue');
  await expect(chatInput(unlucky)).toHaveValue('half a mess');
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
