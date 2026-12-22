import { expect, type Page } from '@playwright/test';
import {
  findTeller,
  gathered,
  guess,
  hostGame,
  joinByLink,
  openGameOptions,
  pickWord,
  smallPhone,
  startButton,
  startGame,
  test,
  wordOptions,
} from './helpers';

test('a new visitor on a small phone can start a game without scrolling', async ({ newPlayer }) => {
  const page = await newPlayer(smallPhone);
  await page.goto('/');

  const overflow = await page.evaluate(() => document.documentElement.scrollWidth - document.documentElement.clientWidth);
  expect(overflow, 'page scrolls sideways').toBeLessThanOrEqual(0);
  for (const control of [
    page.locator('summary').getByText('Family mix'),
    page.getByRole('button', { name: 'New game' }),
  ]) {
    await expect(control).toBeInViewport({ ratio: 1 });
  }
});

test('a huge paste is refused without losing it', async ({ newPlayer }) => {
  const page = await newPlayer(smallPhone);
  await page.goto('/');
  await openGameOptions(page);
  const list = page.getByLabel('Words', { exact: true });
  await list.selectOption('Your own words');
  const huge = 'แมว '.repeat(6000);
  await page.getByLabel('Your own words').fill(huge);
  await openGameOptions(page);
  await page.getByRole('button', { name: 'New game' }).click();

  await expect(page.getByLabel('Your own words')).toBeFocused();
  expect(await page.getByLabel('Your own words').evaluate((e: HTMLTextAreaElement) => e.validationMessage)).toContain('more than 200 words');
  await expect(page.getByLabel('Your own words')).toHaveValue(huge);

  await list.selectOption('Family mix');
  await page.getByRole('button', { name: 'New game' }).click();
  await expect(page).toHaveURL(/\/game\/(?!new)[^/]+$/);
});

test('a family plays with its own words, after fixing the list', async ({ newPlayer }) => {
  const words = ['Işık', 'Çay bardağı', "Grandma's soup", 'Ёлка', '猫', 'قطة', 'Zoë', 'Straße', 'Our cat', 'नमस्ते'];
  const host = await newPlayer(smallPhone);
  await host.goto('/');
  await openGameOptions(host);
  await expect(host.getByLabel('Your own words')).toBeHidden();
  await host.getByLabel('Words', { exact: true }).selectOption('Your own words');
  await host.getByLabel('Your own words').fill(words.slice(1).join('\n'));
  await host.getByRole('button', { name: 'New game' }).click();

  await expect(host.getByRole('alert')).toHaveText('That makes 9 different words. Add at least 1 more.');
  await expect(host.getByRole('alert')).toBeInViewport();
  await expect(host.getByLabel('Your own words')).toHaveValue(words.slice(1).join('\n'));
  await host.getByLabel('Your own words').fill(words.join(', '));
  await host.getByRole('button', { name: 'New game' }).click();
  await expect(host).toHaveURL(/\/game\/(?!new)[^/]+$/);

  const friend = await newPlayer(smallPhone);
  await friend.goto('/');
  await openGameOptions(friend);
  await expect(friend.getByLabel('Words', { exact: true }).getByRole('option').first()).toHaveText('Family mix');
  await expect(friend.getByLabel('Your own words')).toHaveValue('');
  await joinByLink(friend, host.url());
  await startButton(host).click();
  const { teller, guessers } = await findTeller([host, friend]);
  expect(words).toEqual(expect.arrayContaining(await wordOptions(teller).allInnerTexts()));
  const word = await pickWord(teller, guessers);
  await guess(guessers[0], word.toLowerCase());
  await expect(guessers[0].getByRole('heading', { name: word, exact: true })).toBeVisible();
});

test('a Turkish game can be played without Turkish keys, and shows the word as it is written', async ({ newPlayer }) => {
  const host = await newPlayer();
  await host.goto('/');
  await openGameOptions(host);
  await host.getByLabel('Words', { exact: true }).selectOption('Türkçe');
  await host.getByRole('button', { name: 'New game' }).click();
  const friends = [await newPlayer(), await newPlayer()];
  for (const friend of friends) await joinByLink(friend, host.url());
  await expect(gathered(host)).toHaveCount(3);
  await startButton(host).click();

  const { teller, guessers } = await findTeller([host, ...friends]);
  const word = await pickWord(teller, guessers);
  const [one, two] = guessers;
  const typed = word.toLocaleLowerCase('tr').replace(/ı/g, 'i').normalize('NFD').replace(/\p{M}/gu, '');
  await guess(one, typed);
  const letters = one.getByLabel('Word', { exact: true }).locator('.letter:not(.is-space)');
  await expect.poll(async () => (await letters.allInnerTexts()).join('')).toBe(word.replace(/\s/g, ''));
  await guess(two, typed);
  await expect(two.getByRole('heading', { level: 1 })).toHaveText(word, { useInnerText: true });
});

test('everybody is another mascot, chosen by keyboard', async ({ newPlayer }) => {
  const host = await newPlayer(smallPhone);
  await hostGame(host);
  const friend = await newPlayer(smallPhone);
  await joinByLink(friend, host.url());
  await expect(gathered(host)).toHaveCount(2);
  const mascotOf = (row: number) => gathered(host).nth(row).locator('.avatar').getAttribute('data-mascot');
  const [hosts, friends] = [await mascotOf(0), await mascotOf(1)];
  expect(friends).not.toBe(hosts);

  await friend.getByRole('button', { name: 'Edit me' }).click();
  const editor = friend.getByRole('dialog');
  const mascots = editor.getByRole('radio');
  await expect(mascots).toHaveCount(12);
  const taken = editor.locator(`input[value="${hosts}"]`);
  await editor.locator('input[name="avatar"]:checked').focus();
  for (let i = 0; i < 12 && !(await taken.isChecked()); i++) await friend.keyboard.press('ArrowRight');
  await friend.keyboard.press('Enter');
  await expect(editor.getByRole('alert')).toHaveText(/already has that mascot/);
  await expect(editor.getByRole('alert')).toBeInViewport({ ratio: 1 });

  await expect(editor.locator(`input[value="${friends}"]`)).toBeChecked();
  await editor.locator('input[name="avatar"]:checked').focus();
  await friend.keyboard.press('ArrowRight');
  if (await taken.isChecked()) await friend.keyboard.press('ArrowRight');
  const chosen = await editor.locator('input[name="avatar"]:checked').getAttribute('value');
  await friend.keyboard.press('Enter');
  await expect(editor).toBeHidden();
  await expect(gathered(host).locator(`.avatar[data-mascot="${chosen}"]`)).toBeVisible();
});

test('who loses a mascot promised during the turn is told, with the new name kept', async ({ newPlayer }) => {
  const everyone = await startGame(newPlayer, 3, { device: smallPhone });
  const { teller, guessers: players } = await findTeller(everyone);
  const word = await pickWord(teller, players);
  const mascots = (page: Page, rows: string) => page.locator(`${rows} .avatar`).evaluateAll((all) => all.map((el) => (el as HTMLElement).dataset.mascot!));
  const own = (await Promise.all(players.map((p) => mascots(p, '.player.is-me')))).flat();
  const taken = await mascots(teller, '.player');
  const wanted = ['jole', 'limon', 'boncuk', 'tost'].find((id) => !taken.includes(id))!;
  for (const [i, page] of players.entries()) {
    await page.getByRole('button', { name: 'Edit me' }).click();
    const editor = page.getByRole('dialog');
    await editor.locator(`input[value="${wanted}"]`).focus();
    await page.keyboard.press('Space');
    await editor.getByLabel('Nickname').fill(`Player ${i}`);
    await editor.getByRole('button', { name: 'Save' }).click();
    await expect(editor.getByText('saved by itself')).toBeVisible();
    await editor.getByRole('button', { name: 'Close' }).click();
    await expect(editor).toBeHidden();
  }
  for (const page of players) await guess(page, word);

  const refused = async () => {
    const shown = await Promise.all(players.map((p) => p.getByRole('dialog').getByRole('alert').isVisible()));
    return shown.filter(Boolean).length;
  };
  await expect.poll(refused).toBe(1);
  const loser = (await players[0].getByRole('dialog').isVisible()) ? 0 : 1;
  const editor = players[loser].getByRole('dialog');
  await expect(editor.getByRole('alert')).toHaveText(/already has that mascot/);
  await expect(editor.getByLabel('Nickname')).toHaveValue(`Player ${loser}`);
  await expect(editor.locator(`input[value="${own[loser]}"]`)).toBeChecked();
});
