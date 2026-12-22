import { defineConfig, devices } from '@playwright/test';

const port = process.env.E2E_PORT ?? '9104';
if (!/^\d+$/.test(port)) throw new Error(`E2E_PORT must be a number, got '${port}'`);
const baseURL = `http://127.0.0.1:${port}`;

export const pace = process.env.GALLERY ? { turn: 60, pick: 20, gap: 4, rejoin: 8 } : { turn: 12, pick: 6, gap: 1, rejoin: 8 };

export default defineConfig({
  testDir: './tests',
  fullyParallel: true,
  workers: 1,
  timeout: 60_000,
  expect: { timeout: 8_000 },
  reporter: [['list'], ['html', { open: 'never' }]],
  use: {
    ...devices['Desktop Chrome'],
    baseURL,
    launchOptions: { args: ['--host-resolver-rules=MAP emojix.local 127.0.0.1'] },
    actionTimeout: 10_000,
    serviceWorkers: 'block',
    trace: 'retain-on-failure',
  },
  webServer: {
    command: `./serve.sh ${port} -turn ${pace.turn}s -pick ${pace.pick}s -gap ${pace.gap}s -rejoin ${pace.rejoin}s -rounds 1`,
    url: `${baseURL}/static/style/base.css`,
    reuseExistingServer: false,
    timeout: 120_000,
  },
});
