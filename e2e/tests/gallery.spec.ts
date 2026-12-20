import { mkdirSync, readdirSync, rmSync, writeFileSync } from 'node:fs';
import { resolve } from 'node:path';
import { devices, type Page } from '@playwright/test';
import { findTeller, guess, hostGame, joinByLink, pickWord, sendHint, startGame, test, wordOptions } from './helpers';

// Not a test: photographs every screen for a person to look at.
//   GALLERY=1 npx playwright test gallery    then look at e2e/.tmp/gallery/sheet-*.png
test.skip(!process.env.GALLERY, 'only with GALLERY=1');

const dir = '.tmp/gallery';
const { defaultBrowserType, ...android } = devices['Pixel 7'];
const sizes = {
  phone: { ...android, viewport: { width: 390, height: 780 } },
  small: { ...android, viewport: { width: 360, height: 640 } },
  desktop: { viewport: { width: 1280, height: 800 } },
};

test.beforeAll(() => {
  rmSync(dir, { recursive: true, force: true });
  mkdirSync(dir, { recursive: true });
});

// One sheet per screen size, to see a whole game at a glance.
test.afterAll(async ({ browser }) => {
  const page = await browser.newPage({ viewport: { width: 1500, height: 800 } });
  for (const size of Object.keys(sizes)) {
    const shots = readdirSync(dir).filter((f) => f.startsWith(`${size}-`)).sort();
    if (!shots.length) continue;
    const figures = shots.map((f) => `<figure><figcaption>${f.slice(0, -4)}</figcaption><img src="${f}"></figure>`);
    writeFileSync(
      `${dir}/${size}.html`,
      `<!doctype html><meta charset="utf-8"><title>Emojix: ${size}</title>
<style>body{display:grid;grid-template-columns:repeat(${size === 'desktop' ? 2 : 5},1fr);gap:16px;font:14px sans-serif;background:#aaa}figure{margin:0}img{width:100%}</style>
${figures.join('\n')}`,
    );
    await page.goto(`file://${resolve(dir, size)}.html`);
    await page.screenshot({ path: `${dir}/sheet-${size}.png`, fullPage: true });
  }
  await page.close();
});

for (const [size, device] of Object.entries(sizes)) {
  test(`screens: ${size}`, async ({ newPlayer }) => {
    let n = 0;
    const shot = (page: Page, name: string) =>
      page.screenshot({ path: `${dir}/${size}-${String(++n).padStart(2, '0')}-${name}.png` });

    const lobby = await newPlayer(device);
    await lobby.goto('/');
    await shot(lobby, 'lobby');
    await hostGame(lobby);
    await shot(lobby, 'alone');
    const friend = await newPlayer(device);
    await joinByLink(friend, lobby.url());
    await shot(friend, 'joined');

    const { teller, guessers } = await findTeller(await startGame(newPlayer, 3, { rounds: 1, device }));
    const [a, b] = guessers;
    await shot(teller, 'teller-picks');
    await shot(a, 'guesser-waits');
    const word = await pickWord(teller, guessers);
    await shot(a, 'guesser-no-hint');
    await sendHint(teller, 'fire');
    await sendHint(teller, 'robot');
    await shot(teller, 'teller-tells');
    await guess(a, 'something else');
    await guess(b, 'no idea!');
    await shot(b, 'guesser-guesses');
    await guess(a, word);
    await a.getByText(/You got it/).waitFor();
    await shot(a, 'guesser-solved');
    await guess(b, word);
    await b.getByText('The word was').waitFor();
    await shot(b, 'turn-over');

    for (let turn = 0; turn < 2; turn++) {
      const next = await findTeller([teller, a, b]);
      const answer = await pickWord(next.teller, next.guessers);
      await sendHint(next.teller, 'fire');
      for (const g of next.guessers) await guess(g, answer);
      await next.teller.getByText('The word was').waitFor();
    }
    await a.locator('.standings').waitFor();
    await shot(a, 'final');
  });
}
