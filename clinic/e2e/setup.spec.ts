import { expect, test, type Page } from '@playwright/test'
import { accessible, engine, login } from './help'

// These change the form for everybody, so they run after the other files, one by one.
test.describe.configure({ mode: 'serial' })

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const open = async (page: Page) => {
  await page.getByRole('link', { name: 'Patient form' }).click()
  await expect(page.getByRole('table', { name: 'Fields' }).or(page.getByRole('checkbox', { name: 'Show Phone' }))).toBeVisible()
}
const labels = (page: Page) => page.locator('.form .field > label, .form .field legend').allTextContents()
// Only in the engine of the tests: as if the clinic never had a setup, also when these run again.
test.beforeAll(async () => {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  for (const id of ['clinic-patient-form', 'clinic-patient-form-draft']) {
    await fetch(`${engine}/demo/fhir/Questionnaire/${id}`, { method: 'DELETE', headers: { Authorization: `Bearer ${access_token}` } })
  }
})
async function record(change: (record: any) => object) {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  const address = `${engine}/demo/fhir/Questionnaire/clinic-patient-form`
  const headers = { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' }
  const now = await (await fetch(address, { headers })).json()
  expect((await fetch(address, { method: 'PUT', headers, body: JSON.stringify(change(now)) })).status).toBe(200)
}
async function switchOn(page: Page) {
  await button(page, 'Switch on').click()
  await button(page, 'Switch on now').click()
  await expect(page.getByText('Screens that are open now change when they are opened again.')).toBeVisible()
}
async function usual(page: Page) {
  await button(page, 'Usual form').click()
  await switchOn(page)
}

test('an administrator changes the patient form, tries it, and a receptionist then works with it', async ({ page, browser }) => {
  await login(page)
  await open(page)
  await accessible(page)
  await page.getByRole('checkbox', { name: 'Show Gender' }).uncheck()
  await page.getByRole('checkbox', { name: 'Require Phone' }).check()
  await button(page, 'Move Phone up').focus()
  for (let i = 0; i < 4; i++) await page.keyboard.press('Enter')
  await expect(button(page, 'Move Phone down')).toBeFocused() // it is first now
  await expect.poll(async () => (await labels(page))[0]).toContain('Phone')
  await button(page, 'Save draft').click()
  await expect(page.getByText('Draft', { exact: true })).toBeVisible()

  // Nobody works with a draft.
  const desk = await browser.newPage()
  await login(desk, 'staff')
  await expect(desk.getByRole('link', { name: 'Patient form' })).toHaveCount(0)
  await desk.getByRole('link', { name: 'New patient' }).click()
  expect(await labels(desk)).toContain('Gender')

  await switchOn(page)

  await desk.reload()
  await expect(desk.getByRole('textbox', { name: /Phone/ })).toBeVisible()
  const now = await labels(desk)
  expect(now[0]).toContain('Phone')
  expect(now).not.toContain('Gender')
  await desk.getByRole('textbox', { name: 'Given name' }).fill('Setup')
  await button(desk, 'Save').click()
  await expect(desk.getByRole('textbox', { name: /Phone/ })).toBeFocused() // it is required
  await desk.getByRole('textbox', { name: /Phone/ }).fill('+00 555 030')
  await button(desk, 'Save').click()
  await expect(desk.getByRole('heading', { level: 1 })).toContainText('Setup')
})

test('goes back to an earlier form', async ({ page }) => {
  await login(page)
  await open(page)
  await usual(page)
  await expect(page.getByRole('checkbox', { name: 'Show Gender' })).toBeChecked()
  await page.getByRole('button', { name: /^Open the version of/ }).first().click()
  await expect(page.getByRole('checkbox', { name: 'Show Gender' })).not.toBeChecked()
  await button(page, 'Undo changes').click()
  await expect(page.getByRole('checkbox', { name: 'Show Gender' })).toBeChecked()
})

test('two administrators at once: the second sees it, and nothing is lost', async ({ page, browser }) => {
  const other = await browser.newPage()
  for (const p of [page, other]) {
    await login(p)
    await open(p)
  }
  await page.getByRole('checkbox', { name: 'Require Gender' }).check()
  await button(page, 'Save draft').click()
  await expect(page.getByText('Draft', { exact: true })).toBeVisible()
  await other.getByRole('checkbox', { name: 'Require Address' }).check()
  await button(other, 'Switch on').click()
  await button(other, 'Switch on now').click()
  await expect(other.getByRole('alert')).toContainText('Someone else changed this meanwhile')
  await button(other, 'Go on with mine').click()
  await expect(other.getByRole('checkbox', { name: 'Require Address' })).toBeChecked()
  await button(other, 'Undo changes').click()
  await expect(other.getByRole('checkbox', { name: 'Require Gender' })).toBeChecked() // the colleague's
  await button(other, 'Discard draft').click()
  await expect(other.getByRole('checkbox', { name: 'Require Gender' })).not.toBeChecked()
})

test('someone without the right can’t change it, also not without the screen', async ({ page }) => {
  await login(page, 'staff')
  const answer = await page.request.put('/api/setup/patient-form/draft', { data: { setup: { fields: [{ id: 'givenName' }] }, version: '1' } })
  expect(answer.status()).toBeGreaterThanOrEqual(403)
  const { draft } = await (await page.request.get('/api/setup/patient-form')).json()
  expect(draft.setup).toBeUndefined()
})

test('a broken setup never stops the clinic, and an administrator can repair it', async ({ page }) => {
  await record((r) => ({ ...r, extension: [{ url: 'https://openfmr.com/fhir/clinic-setup', valueString: '{oops' }] }))
  await login(page)
  await expect(page.getByText('own patient form is damaged')).toBeVisible()
  await page.getByRole('link', { name: 'New patient' }).click()
  await expect(page.getByRole('textbox', { name: 'Given name' })).toBeVisible()
  await open(page)
  await page.getByRole('checkbox', { name: 'Require Phone' }).check()
  await switchOn(page)
  await expect(page.getByText('own patient form is damaged')).toHaveCount(0)
  await usual(page)
})

test('on a phone, from right to left', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 })
  await login(page)
  await open(page)
  await page.getByRole('combobox', { name: 'Language' }).selectOption('ar')
  await expect(page.getByRole('heading', { level: 1, name: 'نموذج المريض' })).toBeVisible()
  await accessible(page)
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
})
