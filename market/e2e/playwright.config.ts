import { defineConfig, devices } from '@playwright/test'

const port = Number(process.env.OPENFMR_TEST_PORT ?? 8092)
const address = `http://127.0.0.1:${port + 5}`

// One marketplace for all, so the files use names of their own.
export default defineConfig({
  expect: { timeout: 15_000 }, // computers with other work are slow at times
  testDir: '.',
  outputDir: '../../test-results/market',
  workers: 2,
  projects: [
    { name: 'market', testMatch: 'market.spec.ts' },
    // Another marketplace, with a real login server and emails to an imitation of a mail server.
    { name: 'signup', testMatch: 'signup.spec.ts', use: { baseURL: `http://127.0.0.1:${port + 7}` } },
  ],
  timeout: 60_000, // a whole journey with several people
  forbidOnly: true,
  reporter: 'list',
  use: { ...devices['Desktop Chrome'], channel: 'chrome', baseURL: address, locale: 'en-GB', screenshot: 'only-on-failure' },
})
