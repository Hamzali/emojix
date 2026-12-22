import { spawn } from 'node:child_process';
import { chromium } from '@playwright/test';
import { launch } from 'chrome-launcher';
import lighthouse, { desktopConfig } from 'lighthouse';

const port = process.env.E2E_PORT ?? '9104';
const site = `http://127.0.0.1:${port}`;
const LEAST = { performance: 95, accessibility: 100, 'best-practices': 100, seo: 100, 'agentic-browsing': 100 };
const PRIVATE_ROOM = { ...LEAST, performance: 90, seo: 0 };

const server = spawn('./serve.sh', [port], { cwd: import.meta.dirname, detached: true, stdio: 'ignore' });
const isUp = () => fetch(`${site}/healthz`).then(({ ok }) => ok, () => false);
let chrome;
try {
  for (let tries = 0; !(await isUp()); tries++) {
    if (tries > 240) throw new Error('the server did not start');
    await new Promise((resolve) => setTimeout(resolve, 500));
  }

  const browser = await chromium.launch();
  const host = await browser.newPage();
  await host.goto(site);
  await host.getByRole('button', { name: 'New game' }).click();
  await host.waitForURL(/\/game\//);
  const room = host.url();
  await browser.close();

  chrome = await launch({ chromePath: chromium.executablePath(), chromeFlags: ['--headless=new'] });
  for (const [name, url, least] of [['home', `${site}/`, LEAST], ['room', room, PRIVATE_ROOM]]) {
    for (const [device, config] of [['phone', undefined], ['desktop', desktopConfig]]) {
      const { lhr } = await lighthouse(url, { port: chrome.port, logLevel: 'error' }, config);
      const low = [];
      const scores = Object.values(lhr.categories).map(({ id, score }) => {
        const points = Math.round(score * 100);
        if (points < (least[id] ?? 0)) low.push(id);
        return `${id} ${points}`;
      });
      console.log(low.length ? 'LOW ' : 'ok  ', name.padEnd(5), device.padEnd(8), scores.join('  '));
      for (const id of low) {
        for (const { id: audit, weight } of lhr.categories[id].auditRefs) {
          const { score, title, displayValue = '' } = lhr.audits[audit];
          if (weight && score !== null && score < 0.9) console.log(`       ${title} ${displayValue}`);
        }
        process.exitCode = 1;
      }
    }
  }
} finally {
  chrome?.kill();
  process.kill(-server.pid);
}
