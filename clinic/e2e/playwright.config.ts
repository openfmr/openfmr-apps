import { defineConfig, devices } from '@playwright/test'

const enginePort = Number(process.env.OPENFMR_TEST_PORT ?? 8092)
const address = `http://127.0.0.1:${enginePort + 1}`

export default defineConfig({
  testDir: '.',
  outputDir: '../../test-results',
  workers: 1, // the tests share one engine
  forbidOnly: !!process.env.CI,
  reporter: 'list',
  use: { ...devices['Desktop Chrome'], channel: 'chrome', baseURL: address, locale: 'en-GB', screenshot: 'only-on-failure' },
  webServer: {
    command: '../../bin/clinic',
    url: `${address}/livez`,
    env: {
      CLINIC_LISTEN: `127.0.0.1:${enginePort + 1}`,
      CLINIC_PUBLIC_URL: address,
      CLINIC_FHIR_URL: `http://127.0.0.1:${enginePort}/demo/fhir`,
      CLINIC_PRACTICE_TOKEN_URL: `http://127.0.0.1:${enginePort}/dev/token`,
    },
  },
})
