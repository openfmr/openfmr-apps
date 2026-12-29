import { defineConfig, devices } from '@playwright/test'

const enginePort = Number(process.env.OPENFMR_TEST_PORT ?? 8092)
const address = `http://127.0.0.1:${enginePort + 1}`

export default defineConfig({
  testDir: '.',
  outputDir: '../../test-results',
  workers: 1, // the tests share one engine
  forbidOnly: true,
  reporter: 'list',
  use: { ...devices['Desktop Chrome'], channel: 'chrome', baseURL: address, locale: 'en-GB', screenshot: 'only-on-failure' },
})
