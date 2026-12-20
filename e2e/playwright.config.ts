import { defineConfig, devices } from '@playwright/test';

const port = process.env.E2E_PORT ?? '9104';
if (!/^\d+$/.test(port)) throw new Error(`E2E_PORT must be a number, got '${port}'`);
const baseURL = `http://127.0.0.1:${port}`;

// Seconds. Turn is long enough to act in, all are short enough to wait out.
// Rejoin must outlast the connection loss test.
export const pace = process.env.GALLERY ? { turn: 60, pick: 20, gap: 4, rejoin: 8 } : { turn: 12, pick: 6, gap: 1, rejoin: 8 };

export default defineConfig({
  testDir: './tests',
  fullyParallel: true,
  workers: 1, // each test already drives up to 3 players; --workers=N on an idle machine
  timeout: 60_000,
  expect: { timeout: 8_000 },
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    ...devices['Desktop Chrome'],
    baseURL,
    // A plain http address, as on a home network. 127.0.0.1 counts as secure.
    launchOptions: { args: ['--host-resolver-rules=MAP emojix.local 127.0.0.1'] },
    actionTimeout: 10_000,
    trace: 'retain-on-failure', // video is off by default
  },
  webServer: {
    command: `./serve.sh ${port} -turn ${pace.turn}s -pick ${pace.pick}s -gap ${pace.gap}s -rejoin ${pace.rejoin}s`,
    url: `${baseURL}/static/style/base.css`,
    reuseExistingServer: false, // never test a stale build
    timeout: 120_000,
  },
});
