import { expect, test, type Page } from '@playwright/test'
import { accessible, engine, login, save } from './help'

// Nothing here changes the clinic's setup. That is in setup-dashboard.spec.ts.

const block = (page: Page, name: string) => page.getByRole('region', { name, exact: true })
const blocks = (page: Page) => page.getByRole('main').getByRole('region').evaluateAll((all) => all.map((one) => one.getAttribute('aria-label')))
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

/** Saves a visit as another program would. Late today it is the newest, whatever other tests do meanwhile. */
async function visit(patient: string, start: Date, status = 'in-progress') {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  const answer = await fetch(`${engine}/demo/fhir/Encounter`, {
    method: 'POST',
    headers: { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' },
    body: JSON.stringify({ resourceType: 'Encounter', status, class: { code: 'AMB' }, subject: { reference: `Patient/${patient}` }, period: { start: start.toISOString() } }),
  })
  expect(answer.status).toBe(201)
  return (await answer.json()).id as string
}
const at = (days: number, ...time: [number, number, number]) => {
  const day = new Date()
  day.setDate(day.getDate() + days)
  day.setHours(...time, 0)
  return day
}

test('a receptionist and a nurse see different pages, each with the visits of today', async ({ page, browser }) => {
  const name = `Dashboard Today${Date.now()}` // so that it can run again on the same engine
  const [today, yesterday] = await save([{ name: [{ text: name }], birthDate: '1990-04' }, { name: [{ text: 'Dashboard Yesterday' }] }])
  const id = await visit(today!, at(0, 23, 59, 58))
  await visit(yesterday!, at(-1, 23, 59, 59)) // still open, but it did not start today

  await login(page, 'staff')
  await expect(block(page, 'Visits today').getByRole('row', { name })).toContainText(/April 1990.*Not finished/)
  expect(await blocks(page)).toEqual(['Appointments today', 'Visits today'])
  await expect(block(page, 'Visits today')).not.toContainText('Dashboard Yesterday')
  await accessible(page)

  const nurse = await browser.newPage()
  await login(nurse, 'nurse')
  await expect(block(nurse, 'Unfinished visits').getByRole('row', { name })).toBeVisible()
  expect(await blocks(nurse)).toEqual(['Unfinished visits', 'Visits today'])
  await block(nurse, 'Unfinished visits').getByRole('link', { name }).click()
  await expect(nurse).toHaveURL(new RegExp(`/visits/${id}$`))
})

test('one block that fails leaves the others working, and can be tried again', async ({ page }) => {
  let broken = true
  await page.route('**/api/dashboard/unfinished', (route) => (broken ? route.fulfill({ status: 502, json: { code: 'engine_unreachable' } }) : route.continue()))
  await login(page, 'nurse')
  await expect(block(page, 'Unfinished visits').getByRole('alert')).toContainText('can’t be reached right now')
  await expect(block(page, 'Visits today').getByText(/^As of/)).toBeVisible()
  await expect(page.getByRole('table', { name: 'Patients found' })).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(1)
  await accessible(page)
  broken = false
  await button(page, 'Try again').click()
  await expect(block(page, 'Unfinished visits').getByText(/^As of/)).toBeVisible()
  await expect(page.getByRole('alert')).toHaveCount(0)
})

test('a slow block doesn’t hold up the others, and ends by itself', async ({ page }) => {
  await page.clock.install()
  await page.route('**/api/dashboard/unfinished', () => {}) // never answers
  await login(page, 'nurse')
  await expect(block(page, 'Visits today').getByText(/^As of/)).toBeVisible()
  await expect(block(page, 'Unfinished visits').getByText('Loading…')).toBeVisible()
  await page.clock.fastForward(13_000)
  await expect(block(page, 'Unfinished visits').getByRole('alert')).toBeVisible()
})

test('blocks that are still loading don’t all announce it', async ({ page }) => {
  let go = () => {}
  const held = new Promise<void>((done) => { go = done })
  await page.route('**/assets/DataBlock*.js', async (route) => { await held; await route.continue() })
  await login(page, 'nurse')
  await expect(page.getByText('Loading…')).toHaveCount(2)
  await expect(page.getByRole('status').filter({ hasText: 'Loading…' })).toHaveCount(0)
  go()
  await expect(block(page, 'Visits today').getByText(/^As of/)).toBeVisible()
})

test('a list that is cut off says so', async ({ page }) => {
  const lines = Array.from({ length: 10 }, (_, i) => ({ id: `v${i}`, patient: { id: `p${i}`, name: `Cut Off ${i}` }, started: '2026-03-02T08:00:00Z', finished: false }))
  let total: number | undefined = 37
  await page.route('**/api/dashboard/unfinished', (route) => route.fulfill({ json: { lines, more: true, total } }))
  await login(page, 'nurse')
  await expect(block(page, 'Unfinished visits')).toContainText('10 of 37 are shown')
  total = undefined
  await page.reload()
  await expect(block(page, 'Unfinished visits')).toContainText('Only 10 are shown. There are more.')
})

test('the day is the one where the browser is, and counts come from the engine', async ({ browser }) => {
  const context = await browser.newContext({ timezoneId: 'Asia/Kathmandu' })
  const page = await context.newPage()
  const [asked] = await Promise.all([page.waitForRequest('**/api/dashboard/numbers'), login(page, 'doctor')])
  const { from, to } = asked.postDataJSON()
  expect([from, to].join()).toMatch(/^\d{4}-\d\d-\d\dT00:00:00\+05:45,\d{4}-\d\d-\d\dT00:00:00\+05:45$/)
  expect(Date.parse(to) - Date.parse(from)).toBe(24 * 60 * 60_000)
  await expect(block(page, 'Numbers for today')).toContainText(/Visits started today\s*\d+/)
  await expect(block(page, 'Numbers for today')).toContainText(/Patients added or changed today\s*[1-9]/)
  await context.close()
})

test('a person arranges their own page with the keyboard, and only this browser remembers it', async ({ page, browser }) => {
  await login(page, 'nurse')
  await button(page, 'Arrange this page').focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('checkbox', { name: 'Show Find a patient' })).toBeDisabled()
  await expect(page.getByRole('checkbox', { name: 'Show Notice from the clinic' })).toBeDisabled() // the clinic requires it
  await button(page, 'Move Visits today up').focus()
  await page.keyboard.press('Enter')
  await expect(button(page, 'Move Visits today up')).toBeFocused()
  await page.keyboard.press('Enter')
  await page.keyboard.press('Enter')
  await expect(button(page, 'Move Visits today down')).toBeFocused() // it is first now
  await page.getByRole('checkbox', { name: 'Show Unfinished visits' }).focus()
  await page.keyboard.press('Space')
  await expect(page.getByRole('checkbox', { name: 'Show Unfinished visits' })).toBeFocused()
  await accessible(page)
  await page.reload()
  await expect(block(page, 'Visits today')).toBeVisible()
  expect(await blocks(page)).toEqual(['Visits today'])
  expect(await page.evaluate(() => Object.entries(localStorage))).toEqual([['openfmr.dashboard.nurse', 'today notice find -unfinished']])

  const other = await browser.newPage()
  await login(other, 'nurse')
  await expect(block(other, 'Unfinished visits')).toBeVisible()

  await button(page, 'Arrange this page').click()
  await button(page, 'As the clinic has it').click()
  await expect(block(page, 'Unfinished visits')).toBeVisible()
  expect(await page.evaluate(() => localStorage.length)).toBe(0)
})

test('someone without permission sees nothing of the visits, and is told so', async ({ page }) => {
  await login(page, 'nobody')
  await expect(block(page, 'Visits today')).toContainText('You are not allowed to see this.')
  await expect(page.getByRole('row')).toHaveCount(0)
  for (const [name, data] of Object.entries({ unfinished: {}, recent: {}, today: { from: at(0, 0, 0, 0), to: at(1, 0, 0, 0) }, numbers: { from: at(0, 0, 0, 0), to: at(1, 0, 0, 0) } })) {
    const answer = await page.request.post(`/api/dashboard/${name}`, { data })
    expect([name, answer.status(), await answer.json()]).toEqual([name, 403, { code: 'not_allowed' }])
  }
})

test('on a phone, from right to left', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 })
  await login(page, 'nurse')
  await page.getByLabel('Language').selectOption('ar')
  await button(page, 'ترتيب هذه الصفحة').click()
  await expect(page.getByRole('table', { name: 'الأقسام' })).toBeVisible()
  await expect(block(page, 'زيارات اليوم').getByText(/^حتى/)).toBeVisible()
  await accessible(page)
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
})
