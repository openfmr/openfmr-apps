import { expect, test, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { accessible, engine, login, save } from './help'

// These change the hours for everybody, so they run alone, and the usual ones are back at the end.
test.describe.configure({ mode: 'serial' })

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
async function record(method: string, address: string, body?: object) {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  return fetch(`${engine}/demo/fhir/${address}`, { method, body: body && JSON.stringify(body), headers: { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' } })
}
const staff = randomUUID()
const who = `Dr Hours ${staff.slice(0, 6)}`
const clean = async () => { for (const id of ['clinic-appointments', 'clinic-appointments-draft']) await record('DELETE', `Basic/${id}`) }
test.beforeAll(async () => {
  await clean()
  const person = { resourceType: 'Practitioner', id: staff, name: [{ text: who }], extension: [{ url: 'https://openfmr.com/fhir/clinic-bookable', valueBoolean: true }] }
  expect((await record('PUT', `Practitioner/${staff}`, person)).ok).toBe(true)
})
test.afterAll(async () => {
  await clean()
  // A deleted one counts as damaged, so the usual one is saved instead.
  const setup = { minutes: 15, week: Array.from({ length: 7 }, () => [{ from: '08:00', to: '17:00' }]) }
  expect((await record('PUT', 'Basic/clinic-appointments', { resourceType: 'Basic', id: 'clinic-appointments', code: { text: 'appointments' }, extension: [{ url: 'https://openfmr.com/fhir/clinic-setup', valueString: JSON.stringify(setup) }] })).ok).toBe(true)
})
const free = async (page: Page, day: string) => (await (await page.request.post('/api/appointments/free', { data: { day, staffId: staff, minutes: 0, except: '', zone: 'UTC' } })).json())

test('an administrator sets the time zone, the hours and closed days, also for one person', async ({ page }) => {
  test.setTimeout(60_000)
  await login(page)
  await page.goto('/setup')
  // What comes first is said until it is done.
  const first = page.getByRole('region', { name: 'Before you can book patients' })
  await expect(first.getByRole('listitem').filter({ hasText: 'Say who can be booked' })).toContainText('Done')
  await expect(first.getByRole('listitem').filter({ hasText: 'Choose the time zone' })).not.toContainText('Done')
  await accessible(page)
  await page.getByRole('main').getByRole('link', { name: 'Appointment times and opening hours' }).click()
  await page.getByRole('combobox', { name: 'Time zone' }).selectOption('Europe/Berlin')
  await page.getByRole('textbox', { name: 'Minutes for an appointment' }).fill('30')
  await page.getByLabel('Monday to, 1').fill('09:00')
  await button(page, 'Add hours for Monday').click()
  await expect(page.getByLabel('Monday from, 2')).toBeFocused()
  await page.getByLabel('Monday from, 2').fill('08:30')
  await expect(page.getByText('Each time must end after it starts')).toBeVisible()
  await page.getByLabel('Monday from, 2').fill('14:00')
  await page.getByLabel('Monday to, 2').fill('15:00')
  await button(page, 'Use the hours of Monday for every day').click()
  await button(page, 'Remove hours 1 of Tuesday').click()
  await button(page, 'Add closed days').click()
  await page.getByLabel('First day').fill('2031-03-10')
  await page.getByLabel('Last day, if there are several').fill('2031-03-11')
  await page.getByRole('textbox', { name: 'What for' }).fill('Spring break')
  await page.evaluate(() => scrollTo(0, 0)) // else the toolbar covers a part of a button
  await accessible(page)
  await page.getByRole('combobox', { name: 'For', exact: true }).selectOption({ label: who })
  await button(page, 'Add closed days').click()
  await page.getByLabel('First day').fill('2031-03-12')
  await page.evaluate(() => scrollTo(0, 0))
  await accessible(page)
  await button(page, 'Switch on').click()
  await button(page, 'Switch on now').click()
  await expect(page.getByText('Screens that are open now change when they are opened again.')).toBeVisible()
  await page.getByRole('navigation', { name: 'Main menu' }).getByRole('link', { name: 'Clinic setup' }).click()
  await expect(page.getByRole('link', { name: 'Appointment times and opening hours' })).toBeVisible()
  await expect(first).toHaveCount(0)

  expect((await free(page, '2031-03-03')).times).toEqual(['08:00', '08:30', '14:00', '14:30'].map((t) => `2031-03-03T${t}:00+01:00`)) // a Monday
  expect((await free(page, '2031-03-04')).times).toHaveLength(2)
  expect(await free(page, '2031-03-11')).toMatchObject({ times: [], closed: { name: 'Spring break' } })
  expect((await free(page, '2031-03-12')).times).toEqual([])
  expect((await free(page, '2031-03-13')).times).toHaveLength(4)
})

test('a computer in another time zone shows the times of the clinic, and says so', async ({ browser }) => {
  const [id] = await save([{ name: [{ text: `Faraway ${staff.slice(0, 6)}` }] }])
  const page = await (await browser.newContext({ timezoneId: 'America/New_York' })).newPage()
  await login(page, 'staff')
  await page.goto(`/appointments/new/${id}`)
  await page.getByRole('combobox', { name: 'With' }).selectOption({ label: who })
  await page.getByLabel('Day', { exact: true }).fill('2031-03-03')
  await page.getByRole('radio', { name: '14:30' }).check()
  await expect(page.getByText('All times are those of the clinic (Europe/Berlin).')).toBeVisible()
  await button(page, 'Book an appointment').click()
  const row = page.getByRole('row', { name: new RegExp(`Faraway ${staff.slice(0, 6)}`) })
  await expect(row).toContainText('14:30')
  const day = await (await page.request.post('/api/appointments/search', { data: { day: '2031-03-03', staffId: staff, zone: 'America/New_York' } })).json()
  expect(day.appointments[0].start).toBe('2031-03-03T14:30:00+01:00')
  const here = await (await browser.newContext({ timezoneId: 'Europe/Berlin' })).newPage()
  await login(here, 'staff')
  await here.goto(`/appointments/${day.appointments[0].id}`)
  await expect(here.getByText(/14:30/).first()).toBeVisible()
  await expect(here.getByText('All times are those of the clinic')).toHaveCount(0)
})

test('on days when the clocks change, a time can be left out or come twice', async ({ page }) => {
  const [id] = await save([{ name: [{ text: `Clock ${staff.slice(0, 6)}` }] }])
  await login(page, 'staff')
  await page.goto(`/appointments/new/${id}`)
  await page.getByRole('combobox', { name: 'With' }).selectOption({ label: who })
  const type = async (day: string) => {
    await page.getByLabel('Day', { exact: true }).fill(day)
    await page.getByRole('radio', { name: 'Another time' }).check()
    await page.getByLabel('Time', { exact: true }).fill('02:30')
    await button(page, 'Book an appointment').click()
  }
  await type('2031-03-30')
  await expect(page.getByText('this time is left out')).toBeVisible()
  await type('2031-10-26')
  await expect(page.getByRole('radiogroup', { name: /this time comes twice/ })).toBeVisible()
  await accessible(page)
  await page.getByRole('radio', { name: 'The second one' }).check()
  await button(page, 'Book an appointment').click()
  await expect(page.getByRole('row', { name: new RegExp(`Clock ${staff.slice(0, 6)}`) })).toContainText('02:30')
  const { appointments } = await (await page.request.post('/api/appointments/search', { data: { day: '2031-10-26', staffId: staff, zone: 'UTC' } })).json()
  expect(appointments[0].start).toBe('2031-10-26T02:30:00+01:00')
})

test('someone without the right can’t change the hours, and the screen fits a phone from right to left', async ({ page }) => {
  await login(page, 'staff')
  const { draft } = await (await page.request.get('/api/setup/appointments')).json()
  expect((await page.request.put('/api/setup/appointments/draft', { data: { setup: { minutes: 20, week: [[], [], [], [], [], [], []] }, version: draft.version ?? '' } })).status()).toBe(403)
  await page.setViewportSize({ width: 360, height: 740 })
  await page.context().clearCookies()
  await login(page)
  await page.getByRole('combobox', { name: 'Language' }).selectOption('ar')
  await page.goto('/setup/appointments')
  await expect(page.getByRole('table', { name: 'ساعات العمل في الأسبوع' })).toBeVisible()
  await accessible(page)
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
})
