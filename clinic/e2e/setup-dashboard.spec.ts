import { expect, test, type Page } from '@playwright/test'
import { accessible, engine, login, save } from './help'

// These change the start page for everybody, so they run after the other files, one by one.
test.describe.configure({ mode: 'serial' })

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const block = (page: Page, name: string) => page.getByRole('region', { name, exact: true })
const record = `${engine}/demo/fhir/Basic/clinic-dashboard`
async function headers() {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  return { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' }
}
async function open(page: Page) {
  await page.getByRole('link', { name: 'Clinic setup' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Start page' }).click()
  await expect(page.getByRole('table', { name: 'Blocks' })).toBeVisible()
}
async function switchOn(page: Page) {
  await button(page, 'Switch on').click()
  await button(page, 'Switch on now').click()
  await expect(page.getByText('Screens that are open now change when they are opened again.')).toBeVisible()
}

// Only in the engine of the tests: as if the clinic never had a setup, also when these run again.
test.beforeAll(async () => {
  for (const address of [record, `${record}-draft`]) await fetch(address, { method: 'DELETE', headers: await headers() })
})

test('an administrator arranges the page of the nurses, and only theirs changes', async ({ page, browser }) => {
  await save([{ name: [{ text: 'Dashboard Setup Sample' }] }]) // somebody who changed recently
  await login(page)
  await open(page)
  await page.getByRole('radio', { name: 'Nurse' }).check()
  await expect(page.getByRole('checkbox', { name: 'Show Find a patient' })).toBeDisabled()
  await page.getByRole('checkbox', { name: 'Show Visits today' }).uncheck()
  await page.getByRole('checkbox', { name: 'Show Recently changed' }).check()
  await page.getByRole('checkbox', { name: 'Nobody can hide Recently changed' }).check()
  await button(page, 'Move Recently changed up').focus()
  for (let i = 0; i < 3; i++) await page.keyboard.press('Enter')
  await expect(button(page, 'Move Recently changed down')).toBeFocused() // it is first now
  await page.getByRole('textbox', { name: 'Text for everybody' }).fill('Closed on Friday.\n<b>Bring your badge</b>')
  await expect(block(page, 'Try it').getByRole('region', { name: 'Notice from the clinic' })).toContainText('<b>Bring your badge</b>')
  await accessible(page)

  // Nobody works with a draft.
  await button(page, 'Save draft').click()
  await expect(page.getByText('Only administrators see it')).toBeVisible()
  const nurse = await browser.newPage()
  await login(nurse, 'nurse')
  await expect(block(nurse, 'Visits today')).toBeVisible()
  await expect(block(nurse, 'Notice from the clinic')).toHaveCount(0)

  await switchOn(page)
  await nurse.reload()
  await expect(block(nurse, 'Recently changed').getByRole('row').nth(1)).toBeVisible()
  await expect(block(nurse, 'Notice from the clinic')).toContainText('Closed on Friday.')
  await expect(block(nurse, 'Visits today')).toHaveCount(0)
  await button(nurse, 'Arrange this page').click()
  await expect(nurse.getByRole('checkbox', { name: 'Show Recently changed' })).toBeDisabled()
  await expect(nurse.getByRole('checkbox', { name: 'Show Unfinished visits' })).toBeEnabled()

  const desk = await browser.newPage()
  await login(desk, 'staff')
  await expect(block(desk, 'Visits today')).toBeVisible()
  await expect(block(desk, 'Recently changed')).toHaveCount(0)
})

test('what a person hid stays hidden, but not once the clinic requires it', async ({ page, browser }) => {
  const nurse = await browser.newPage()
  await login(nurse, 'nurse')
  await button(nurse, 'Arrange this page').click()
  await nurse.getByRole('checkbox', { name: 'Show Unfinished visits' }).uncheck()
  await nurse.reload()
  await expect(block(nurse, 'Recently changed')).toBeVisible()
  await expect(block(nurse, 'Unfinished visits')).toHaveCount(0)

  await login(page)
  await open(page)
  await page.getByRole('radio', { name: 'Nurse' }).check()
  await page.getByRole('checkbox', { name: 'Nobody can hide Unfinished visits' }).check()
  await page.getByRole('checkbox', { name: 'Show Shortcuts' }).check()
  await switchOn(page)
  await nurse.reload()
  await expect(block(nurse, 'Unfinished visits')).toBeVisible()
  // Only the places that a nurse may use.
  await expect(block(nurse, 'Shortcuts').getByRole('link')).toHaveText(['New patient', 'Settings'])
})

test('someone without the right can’t change it, also not without the screen', async ({ page }) => {
  await login(page, 'staff')
  const now = async () => (await page.request.get('/api/setup/dashboard')).json()
  const before = await now()
  expect(before.draft.version).toBeTruthy()
  const setup = { roles: { staff: [{ id: 'find' }] } }
  expect((await page.request.put('/api/setup/dashboard/draft', { data: { setup, version: before.draft.version } })).status()).toBe(403)
  expect(await now()).toEqual(before)
})

test('refuses a page on which nobody could be found', async ({ page }) => {
  await login(page)
  const { draft } = await (await page.request.get('/api/setup/dashboard')).json()
  const answer = await page.request.put('/api/setup/dashboard/draft', { data: { setup: { roles: { staff: [{ id: 'today' }] } }, version: draft.version } })
  expect([answer.status(), await answer.json()]).toEqual([422, { code: 'invalid', fields: [{ name: 'find', code: 'invalid' }] }])
})

test('a damaged setup, or one that can’t be read, still lets people find patients', async ({ page, context }) => {
  const now = await (await fetch(record, { headers: await headers() })).json()
  const damaged = { ...now, extension: [{ url: 'https://openfmr.com/fhir/clinic-setup', valueString: '{"roles":{"nurse":[]}}' }] }
  expect((await fetch(record, { method: 'PUT', headers: await headers(), body: JSON.stringify(damaged) })).status).toBe(200)
  await login(page, 'nurse')
  await expect(page.getByText('own start page is damaged')).toBeVisible()
  await expect(block(page, 'Visits today')).toBeVisible() // the usual one

  await page.route('**/api/setup', (route) => route.fulfill({ json: { dashboard: { problem: 'unreachable' } } }))
  await page.reload()
  await expect(page.getByRole('alert')).toContainText('can’t be reached right now')
  await expect(page.getByRole('table', { name: 'Patients found' })).toBeVisible()
  await page.unroute('**/api/setup')

  await context.clearCookies()
  await login(page)
  await open(page)
  await page.getByRole('checkbox', { name: 'Show Shortcuts' }).check()
  await switchOn(page)
  await expect(page.getByText('own start page is damaged')).toHaveCount(0)
  await button(page, 'Usual start page').click() // for whatever runs after this file
  await switchOn(page)
})

test('the setup on a phone, from right to left', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 })
  await login(page)
  await open(page)
  await page.getByLabel('Language').selectOption('ar')
  await expect(page.getByRole('heading', { level: 1, name: 'صفحة البداية' })).toBeVisible()
  await accessible(page)
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
})
