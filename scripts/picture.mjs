// Takes the picture for the README, from a running scripts/dev.sh with made-up patients. Another address can follow the command.
import { chromium } from '@playwright/test'
const browser = await chromium.launch({ channel: 'chrome' })
for (const [name, width, height, language] of [['clinic', 1100, 760, 'en'], ['clinic-phone-ar', 390, 760, 'ar']]) {
  const page = await browser.newPage({ viewport: { width, height }, locale: language })
  await page.goto(process.argv[2] ?? 'http://127.0.0.1:8091')
  await page.locator('main .button.main').click()
  await page.locator('main tbody tr').first().waitFor()
  await page.screenshot({ path: `docs/${name}.png` })
}
await browser.close()
