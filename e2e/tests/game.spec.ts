import { expect } from '@playwright/test';
import {
  chatInput,
  findTeller,
  guess,
  guessInput,
  hostGame,
  joinByLink,
  messages,
  pickWord,
  playerRows,
  say,
  shownWord,
  startGame,
  test,
  wordOptions,
} from './helpers';

test('a friend joins with the copied link and the game starts for both', async ({ newPlayer }) => {
  const host = await newPlayer({ permissions: ['clipboard-read', 'clipboard-write'] });
  await hostGame(host);
  await expect(playerRows(host)).toHaveCount(1);
  await expect(wordOptions(host)).toHaveCount(0);

  await host.getByRole('button', { name: 'Copy link' }).click();
  await expect(host.getByRole('button', { name: 'Copied' })).toBeVisible();
  const link = await host.evaluate(() => navigator.clipboard.readText());

  const friend = await newPlayer();
  await joinByLink(friend, link);

  await expect(playerRows(host)).toHaveCount(2);
  await expect(playerRows(friend)).toHaveCount(2);
  const { teller, guessers } = await findTeller([host, friend]);
  await expect(wordOptions(teller)).toHaveCount(3);
  await expect(wordOptions(guessers[0])).toHaveCount(0);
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

  await guess(guesser, 'definitely not it');

  await expect(guesser.locator('.guess-flash')).not.toBeEmpty();
  await expect(guessInput(guesser)).toHaveValue('');
  await expect(guessInput(guesser)).toBeVisible();
  await expect(messages(teller)).toContainText('definitely not it');
});

test('chat arrives live', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));
  await pickWord(teller, guessers);

  await say(guessers[0], 'hello there');

  await expect(chatInput(guessers[0])).toHaveValue('');
  for (const page of [teller, guessers[0]]) {
    await expect(messages(page).getByText('hello there')).toHaveCount(1);
  }
});

test('chat with commas arrives whole', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));
  await pickWord(teller, guessers);
  // After the setup, so a broken setup still fails the test.
  test.fail(true, 'live messages are split on commas; fixed in fix/realtime');

  await say(guessers[0], 'red, green, blue');

  await expect(messages(teller)).toContainText('red, green, blue');
});

test('the answer typed into chat is not shown to a player still guessing', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3));
  const word = await pickWord(teller, guessers);
  test.fail(true, 'live chat sends the exact answer unmasked; only reloaded history masks it');

  await say(guessers[0], word);
  await say(guessers[0], 'that was it');

  await expect(messages(guessers[1])).toContainText('that was it');
  await expect(messages(guessers[1])).not.toContainText(word, { timeout: 1 });
});

test('a right guess with a trailing space counts', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer, 3));
  const word = await pickWord(teller, guessers);
  test.fail(true, 'guesses are compared untrimmed; fixed in fix/storage-access');

  await guess(guessers[0], `${word} `);

  await expect.poll(() => shownWord(guessers[0])).toBe(word);
});

test('once the word is guessed the other player tells', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));
  const word = await pickWord(teller, guessers);

  await guess(guessers[0], word);

  await expect(wordOptions(guessers[0])).toHaveCount(3);
  await expect(wordOptions(teller)).toHaveCount(0);
  await expect(guessInput(guessers[0])).toBeHidden();
});

test('a teller who does not pick in time is skipped', async ({ newPlayer }) => {
  const { teller, guessers } = await findTeller(await startGame(newPlayer));

  await expect(wordOptions(guessers[0])).toHaveCount(3, { timeout: 15_000 });
  await expect(wordOptions(teller)).toHaveCount(0);
});

test('a player who closes the tab disappears for the others', async ({ newPlayer }) => {
  test.setTimeout(90_000); // the server gives a lost player 30s to come back
  const [host, friend, leaver] = await startGame(newPlayer, 3);

  await leaver.context().close();

  for (const page of [host, friend]) {
    await expect(playerRows(page)).toHaveCount(2, { timeout: 45_000 });
  }
});
