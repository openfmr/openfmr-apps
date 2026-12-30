import { defineConfig, devices } from '@playwright/test'

const enginePort = Number(process.env.OPENFMR_TEST_PORT ?? 8092)
const address = `http://127.0.0.1:${enginePort + 1}`

export default defineConfig({
  expect: { timeout: 15_000 }, // computers with other work are slow at times
  timeout: 90_000,
  testDir: '.',
  outputDir: '../../test-results',
  // All tests share one engine. First those that need it empty, then the other files side by
  // side, and last, alone, those that stop it. Mark these with @stops-engine.
  workers: 3,
  projects: [
    { name: 'empty', testMatch: '00-start.spec.ts', grepInvert: /@stops-engine/ },
    { name: 'files', testIgnore: ['00-start.spec.ts', '**/setup*.spec.ts', '**/login*.spec.ts'], grepInvert: /@stops-engine/, dependencies: ['empty'] },
    // At a real login server, with an app of its own.
    { name: 'login', testMatch: '**/login*.spec.ts', workers: 1, use: { baseURL: `http://127.0.0.1:${enginePort + 4}` }, dependencies: ['files'] },
    // They change what everybody works with, so they run one after the other. Each puts back the usual.
    { name: 'setup', testMatch: '**/setup*.spec.ts', grepInvert: /@stops-engine/, dependencies: ['files'], workers: 1 },
    { name: 'stops', grep: /@stops-engine/, dependencies: ['setup', 'login'], workers: 1 },
  ],
  forbidOnly: true,
  reporter: 'list',
  use: { ...devices['Desktop Chrome'], channel: 'chrome', baseURL: address, locale: 'en-GB', screenshot: 'only-on-failure' },
})
