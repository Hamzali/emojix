import { defineConfig, devices } from '@playwright/test';

const port = process.env.E2E_PORT ?? '9104';
const baseURL = `http://127.0.0.1:${port}`;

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
    actionTimeout: 10_000,
    trace: 'retain-on-failure', // video is off by default
  },
  webServer: {
    // Turn is long enough to act in; pick is short enough to wait for its timeout.
    command: `./serve.sh ${port} -turn 20s -pick 8s -gap 1s`,
    url: `${baseURL}/static/style/base.css`,
    reuseExistingServer: false, // never test a stale build
    timeout: 120_000,
  },
});
