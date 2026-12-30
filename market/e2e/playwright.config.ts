import { defineConfig, devices } from '@playwright/test'

const address = `http://127.0.0.1:${Number(process.env.OPENFMR_TEST_PORT ?? 8092) + 5}`

// One marketplace for all, so the files use names of their own.
export default defineConfig({
  expect: { timeout: 15_000 }, // computers with other work are slow at times
  testDir: '.',
  outputDir: '../../test-results/market',
  workers: 1,
  timeout: 60_000, // a whole journey with several people
  forbidOnly: true,
  reporter: 'list',
  use: { ...devices['Desktop Chrome'], channel: 'chrome', baseURL: address, locale: 'en-GB', screenshot: 'only-on-failure' },
})
