import { expect, test, type Page } from '@playwright/test'
import { accessible, engine, login } from './help'

// These change the form for everybody, so they run after the other files, one by one.
test.describe.configure({ mode: 'serial' })

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const open = async (page: Page) => {
  await page.getByRole('link', { name: 'Clinic setup' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Patient form' }).click()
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
  await expect(desk.getByRole('link', { name: 'Clinic setup' })).toHaveCount(0)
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
  const other = await (await browser.newContext()).newPage()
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
  // Looking at theirs loses nothing.
  await button(other, 'Look at theirs').click()
  await expect(other.getByRole('checkbox', { name: 'Require Gender' })).toBeChecked()
  await expect(other.getByRole('checkbox', { name: 'Require Gender' })).toBeDisabled()
  await accessible(other)
  await button(other, 'Look at mine').click()
  await expect(other.getByRole('checkbox', { name: 'Require Address' })).toBeChecked()
  await button(other, 'Go on with mine').click()
  await expect(other.getByRole('checkbox', { name: 'Require Address' })).toBeChecked()
  await button(other, 'Undo changes').click()
  await expect(other.getByRole('checkbox', { name: 'Require Gender' })).toBeChecked() // the colleague's
  await button(other, 'Discard draft').click()
  await expect(other.getByRole('checkbox', { name: 'Require Gender' })).not.toBeChecked()
})

test('someone without the right can’t change it, also not without the screen', async ({ page }) => {
  await login(page, 'staff')
  const now = async () => (await page.request.get('/api/setup/patient-form')).json()
  const { draft } = await now()
  expect(draft.version).toBeTruthy()
  // With the right version, so that only the missing right is left to refuse it.
  const answer = await page.request.put('/api/setup/patient-form/draft', { data: { setup: { fields: [{ id: 'givenName' }] }, version: draft.version } })
  expect(answer.status()).toBe(403)
  expect(await now()).toEqual(expect.objectContaining({ draft }))
})

test('someone without the right can’t switch a draft on', async ({ page, browser }) => {
  await login(page)
  const read = async () => (await page.request.get('/api/setup/patient-form')).json()
  const before = await read()
  const kept = await page.request.put('/api/setup/patient-form/draft', { data: { setup: { fields: [{ id: 'givenName' }] }, version: before.draft.version ?? '' } })
  expect(kept.status()).toBe(200)
  const { draft, current } = await read()
  const desk = await browser.newPage()
  await login(desk, 'staff')
  const answer = await desk.request.post('/api/setup/patient-form/use', { data: { draft: draft.version, current: current.version ?? '' } })
  expect(answer.status()).toBe(403)
  expect((await read()).current).toEqual(current)
  expect((await page.request.put('/api/setup/patient-form/draft', { data: { setup: null, version: draft.version } })).status()).toBe(200)
})

test('what is changed while a draft is being saved stays', async ({ page }) => {
  await login(page)
  await open(page)
  let answer = () => {}
  const held = new Promise<void>((done) => (answer = done))
  await page.route('**/api/setup/patient-form/draft', async (route) => {
    await held
    await route.continue()
  })
  await page.getByRole('checkbox', { name: 'Require Phone' }).check()
  await button(page, 'Save draft').click()
  await page.getByRole('checkbox', { name: 'Require Address' }).check()
  answer()
  await expect(page.getByText('Only administrators see it')).toBeVisible()
  await expect(page.getByRole('checkbox', { name: 'Require Address' })).toBeChecked()
  await expect(page.getByText('Not saved', { exact: true })).toBeVisible()
  await button(page, 'Undo changes').click()
  await expect(page.getByRole('checkbox', { name: 'Require Phone' })).toBeChecked()
  await button(page, 'Discard draft').click()
  await expect(page.getByText('In use', { exact: true }).first()).toBeVisible()
})

test('after a colleague switched something on, theirs is what is in use, not my own draft', async ({ page, browser }) => {
  const other = await browser.newPage()
  await login(page)
  await open(page)
  await page.getByRole('checkbox', { name: 'Require Gender' }).check()
  await button(page, 'Save draft').click()
  await expect(page.getByText('Draft', { exact: true })).toBeVisible()
  await login(other)
  await open(other)
  await switchOn(page)
  await other.getByRole('checkbox', { name: 'Require Gender' }).uncheck()
  await other.getByRole('checkbox', { name: 'Require Address' }).check()
  await button(other, 'Switch on').click()
  await button(other, 'Switch on now').click()
  await expect(other.getByRole('alert')).toBeFocused()
  await button(other, 'Look at theirs').click()
  await expect(other.getByRole('checkbox', { name: 'Require Gender' })).toBeChecked()
  await expect(other.getByRole('checkbox', { name: 'Require Address' })).not.toBeChecked()
  await button(other, 'Use theirs and drop mine').click()
  await expect(other.getByRole('checkbox', { name: 'Require Gender' })).toBeChecked()
  // Mine is dropped for good, also the draft of it that the server had.
  await expect(other.getByText('In use', { exact: true }).first()).toBeVisible()
  await other.reload()
  await expect(other.getByRole('checkbox', { name: 'Require Gender' })).toBeChecked()
  await expect(other.getByRole('checkbox', { name: 'Require Address' })).not.toBeChecked()
  await expect(other.getByRole('checkbox', { name: 'Require Gender' })).toBeEnabled()
  await usual(other)
})

test('what is changed while a draft is being discarded stays', async ({ page }) => {
  await login(page)
  await open(page)
  await page.getByRole('checkbox', { name: 'Require Phone' }).check()
  await button(page, 'Save draft').click()
  await expect(page.getByText('Only administrators see it')).toBeVisible()
  let answer = () => {}
  const held = new Promise<void>((done) => (answer = done))
  await page.route('**/api/setup/patient-form/draft', async (route) => {
    await held
    await route.continue()
  })
  await button(page, 'Discard draft').click()
  await page.getByRole('checkbox', { name: 'Require Address' }).check()
  answer()
  await expect(page.getByText('The draft is gone.')).toBeVisible()
  await expect(page.getByRole('checkbox', { name: 'Require Address' })).toBeChecked()
  await button(page, 'Undo changes').click()
  await expect(page.getByRole('checkbox', { name: 'Require Address' })).not.toBeChecked()
})

test('shows a colleague’s newer draft, also if they switched on another one before', async ({ page, browser }) => {
  const other = await (await browser.newContext()).newPage()
  for (const p of [page, other]) {
    await login(p)
    await open(p)
  }
  await other.getByRole('checkbox', { name: 'Require Gender' }).check()
  await switchOn(other)
  await other.getByRole('checkbox', { name: 'Require Address' }).check()
  await button(other, 'Save draft').click()
  await expect(other.getByText('Only administrators see it')).toBeVisible()
  await page.getByRole('checkbox', { name: 'Require Phone' }).check()
  await button(page, 'Save draft').click()
  await expect(page.getByRole('alert')).toContainText('They also switched on another version')
  await button(page, 'Look at theirs').click()
  await expect(page.getByRole('checkbox', { name: 'Require Address' })).toBeChecked()
  await button(page, 'Use theirs and drop mine').click()
  await expect(page.getByText('Draft', { exact: true })).toBeVisible() // the colleague's, untouched
  await expect(page.getByRole('checkbox', { name: 'Require Address' })).toBeChecked()
  await usual(page)
})

test('a part that did not load can be tried again, and has the focus once it is there', async ({ page }) => {
  await login(page)
  let fails = true
  await page.route('**/assets/EditSetup-*.js', (route) => (fails ? route.abort() : route.continue()))
  await page.getByRole('link', { name: 'Clinic setup' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Patient form' }).click()
  await expect(page.getByRole('alert')).toContainText('could not be loaded')
  fails = false
  await button(page, 'Try again').click()
  await expect(page.getByRole('heading', { level: 1, name: 'Patient form' })).toBeFocused()
  await expect(page.getByRole('checkbox', { name: 'Show Phone' })).toBeVisible()
})

test('a setup that can’t be read just now stops only the form that needs it', async ({ page }) => {
  await login(page)
  let down = true
  await page.route('**/api/setup', (route) => (down ? route.fulfill({ json: { 'patient-form': { problem: 'unreachable' } } }) : route.continue()))
  await page.reload()
  await page.getByRole('link', { name: 'New patient' }).click()
  await expect(page.getByRole('alert')).toContainText('can’t be reached right now')
  await page.getByRole('link', { name: 'My settings' }).or(page.getByRole('link', { name: 'Settings' })).first().click()
  await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
  await page.goBack()
  down = false
  await button(page, 'Try again').click()
  await expect(page.getByRole('textbox', { name: 'Given name' })).toBeVisible()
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
