import { expect, test, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { accessible, engine, login, save } from './help'

// The clinic has no hours of its own here, so the usual ones count, in the time zone of the browser.
// Each test has a person of its own to book, because all files share one engine.

const button = (page: Page, name: string | RegExp) => page.getByRole('button', { name, exact: true })
const field = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })
const row = (page: Page, name: string) => page.getByRole('row', { name: new RegExp(name) })
const withWhom = (page: Page) => page.getByRole('combobox', { name: 'With' })
const time = (page: Page, name: string) => page.getByRole('radio', { name, exact: true })

async function put(record: { resourceType: string; id: string; [key: string]: unknown }) {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  const answer = await fetch(`${engine}/demo/fhir/${record.resourceType}/${record.id}`, {
    method: 'PUT', headers: { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' }, body: JSON.stringify(record),
  })
  expect(answer.ok).toBe(true)
}
async function colleague(name: string) {
  const id = randomUUID()
  await put({ resourceType: 'Practitioner', id, name: [{ text: name }], extension: [{ url: 'https://openfmr.com/fhir/clinic-bookable', valueBoolean: true }] })
  return id
}
const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
/** Straight to the server, as a screen would. */
const book = (page: Page, patientId: string, staffId: string, start: string, more = {}, id: string = randomUUID()) =>
  page.request.put(`/api/appointments/${id}`, { data: { patientId, staffId, start, minutes: 15, reason: '', version: '', despite: [], zone, ...more } })
const later = '2031-03-05'
/** New names each time, so that these can run again on the same engine. */
const tag = randomUUID().slice(0, 6)

test('reception books a patient, sees the day, changes, cancels and puts back', async ({ page }) => {
  test.setTimeout(60_000)
  const [first] = await save([{ name: [{ text: `Bookable Example ${tag}` }], birthDate: '1980-02-03' }])
  await colleague(`Dr Daybook ${tag}`)
  await login(page, 'staff')
  await page.getByRole('link', { name: 'Appointments', exact: true }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Appointments' })).toBeFocused()
  await page.getByRole('link', { name: 'Book an appointment' }).click()
  await button(page, 'Book an appointment').click()
  await expect(page.getByText('Choose a patient first.')).toBeVisible()
  await expect(page.getByRole('searchbox')).toBeFocused()
  await accessible(page)
  await page.getByRole('searchbox').fill('Bookable')
  await button(page, `Choose Bookable Example ${tag}`).click()
  await withWhom(page).selectOption({ label: `Dr Daybook ${tag}` })
  await page.getByLabel('Day', { exact: true }).fill(later)
  await expect(page.getByRole('radio')).toHaveCount(37) // 8 to 17, four in an hour, and another time
  await time(page, '10:15').check()
  await field(page, 'Reason').fill('Cough since Monday')
  await accessible(page)
  await button(page, 'Book an appointment').click()

  // The day of the appointment, not today.
  const table = page.getByRole('table', { name: 'Appointments' })
  await expect(row(page, `Bookable Example ${tag}`).getByRole('cell')).toContainText(['10:15', `Dr Daybook ${tag}`, 'Cough since Monday', 'Booked'])
  await expect(page.getByText('As of')).toBeVisible()
  await expect(button(page, `Check in Bookable Example ${tag}`)).toHaveCount(0) // not today
  await accessible(page)
  await button(page, 'Next day').click()
  await expect(page.getByRole('heading', { name: /6 March 2031/ })).toBeVisible()
  await expect(row(page, `Bookable Example ${tag}`)).toHaveCount(0)
  await button(page, 'Previous day').click()

  await table.getByRole('link', { name: `Bookable Example ${tag}` }).click()
  await expect(time(page, '10:15')).toBeChecked()
  await time(page, 'Another time').check()
  await page.getByLabel('Time', { exact: true }).fill('18:05')
  await expect(page.getByText('This is outside the opening hours.')).toBeVisible()
  await accessible(page)
  await button(page, 'Save the change').click()
  await expect(row(page, `Bookable Example ${tag}`)).toContainText('18:05')

  await table.getByRole('link', { name: `Bookable Example ${tag}` }).click()
  await button(page, 'Cancel the appointment').click()
  await button(page, 'Cancel it now').click()
  await expect(page.getByText('Type a reason.')).toBeVisible()
  await field(page, 'Why is it cancelled?').fill('Feels better')
  await button(page, 'Cancel it now').click()
  await expect(page.getByText('Cancelled: Feels better')).toBeVisible()
  await expect(button(page, 'Save the change')).toHaveCount(0)
  await button(page, 'Put back').click()
  await expect(button(page, 'Did not come')).toBeVisible()
  await button(page, 'Did not come').click()
  await expect(button(page, 'Put back')).toBeVisible()
  await button(page, 'Put back').click()
  await expect(button(page, 'Did not come')).toBeVisible()

  await page.goto(`/patients/${first}`)
  await expect(page.getByRole('table', { name: 'Next appointments' })).toContainText(`Dr Daybook ${tag}`)
})

test('a new patient is registered while booking, and nothing that was typed gets lost', async ({ page }) => {
  await colleague(`Dr Newcomer ${tag}`)
  await login(page, 'staff')
  await page.goto('/appointments/new')
  await withWhom(page).selectOption({ label: `Dr Newcomer ${tag}` })
  await page.getByLabel('Day', { exact: true }).fill(later)
  await time(page, '09:00').check()
  await field(page, 'Reason').fill('First time here')
  await button(page, 'New patient').click()
  await field(page, 'Given name').fill('Newly')
  await field(page, 'Family name').fill(`Booked-Example ${tag}`)
  await button(page, 'Save').click()
  await expect(page.getByText(`Newly Booked-Example ${tag}`)).toBeVisible()
  await expect(time(page, '09:00')).toBeChecked()
  await expect(field(page, 'Reason')).toHaveValue('First time here')
  await button(page, 'Book an appointment').click()
  await expect(row(page, `Newly Booked-Example ${tag}`)).toContainText('First time here')
})

test('two people book the same time: one gets it, and the other is told who has it and asked', async ({ page, browser }) => {
  test.setTimeout(60_000)
  const [mine, theirs] = await save([{ name: [{ text: `Second Comer ${tag}` }] }, { name: [{ text: `First Comer ${tag}` }] }])
  const staff = await colleague(`Dr Wanted ${tag}`)
  const other = await (await browser.newContext()).newPage()
  for (const [p, patient] of [[page, mine], [other, theirs]] as const) {
    await login(p, 'staff')
    await p.goto(`/appointments/new/${patient}`)
    await withWhom(p).selectOption({ label: `Dr Wanted ${tag}` })
    await p.getByLabel('Day', { exact: true }).fill(later)
    await time(p, '11:00').check()
  }
  await button(other, 'Book an appointment').click()
  await expect(row(other, `First Comer ${tag}`)).toBeVisible()
  await button(page, 'Book an appointment').click()
  const question = page.getByRole('alert')
  await expect(question).toContainText(`First Comer ${tag}`)
  await expect(question).toBeFocused()
  await accessible(page)
  await button(page, 'Choose another time').click()
  await expect(time(page, '11:00')).toHaveCount(0)
  await time(page, 'Another time').check()
  await page.getByLabel('Time', { exact: true }).fill('11:05')
  await button(page, 'Book an appointment').click()
  await expect(question).toContainText(`First Comer ${tag}`)
  await page.waitForTimeout(800) // a double click must not answer
  await button(page, 'Book it anyway').click()
  await expect(row(page, `Second Comer ${tag}`)).toContainText('11:05')

  // In the same moment, again and again.
  for (const hour of ['12', '13', '14']) {
    const answers = await Promise.all(Array.from({ length: 6 }, (_, i) => book(i % 2 ? page : other, mine!, staff, `${later}T${hour}:00`)))
    expect(answers.map((a) => a.status()).sort()).toEqual([200, 409, 409, 409, 409, 409])
  }
})

test('moving to somebody else asks too, and an old version is refused', async ({ page }) => {
  const [a, b] = await save([{ name: [{ text: 'Mover One' }] }, { name: [{ text: 'Mover Two' }] }])
  const [from, to] = [await colleague('Dr Mover-From'), await colleague('Dr Mover-To')]
  await login(page, 'staff')
  const id = randomUUID()
  const first = await (await book(page, a!, from, `${later}T09:00`, {}, id)).json()
  // Sending it again after a lost answer makes no second one.
  expect((await (await book(page, a!, from, `${later}T09:00`, {}, id)).json()).version).toBe(first.version)
  expect((await book(page, b!, to, `${later}T09:00`)).status()).toBe(200)
  const move = await book(page, a!, to, `${later}T09:10`, { version: first.version }, id)
  expect([move.status(), (await move.json()).code]).toEqual([409, 'time_taken'])
  expect((await book(page, a!, to, `${later}T09:15`, { version: first.version }, id)).status()).toBe(200)
  const old = await book(page, a!, to, `${later}T10:00`, { version: first.version }, id)
  expect((await old.json()).code).toBe('changed_by_someone_else')
})

test('checking in starts one visit, and the day shows who waits', async ({ page }) => {
  const [id] = await save([{ name: [{ text: `Arriving Today ${tag}` }] }])
  const staff = await colleague('Dr Today')
  await login(page, 'staff')
  const today = (await (await page.request.post('/api/appointments/search', { data: { day: '', staffId: '', zone } })).json()).today
  const booked = await (await book(page, id!, staff, `${today}T12:00`)).json()
  await page.goto('/')
  await expect(page.getByRole('table', { name: 'Appointments today' })).toContainText(`Arriving Today ${tag}`)
  await page.goto('/appointments')
  await button(page, `Check in Arriving Today ${tag}`).click()
  await expect(page.getByText(`Arriving Today ${tag} is checked in.`)).toBeVisible()
  await expect(row(page, `Arriving Today ${tag}`)).toContainText(/Here for \d+ min/)
  await accessible(page)
  const again = await page.request.put(`/api/visits/${randomUUID()}`, { data: { patientId: id, appointmentId: booked.id } })
  const { visits } = await (await page.request.post(`/api/patients/${id}/visits`, { data: {} })).json()
  expect(visits.map((v: { id: string }) => v.id)).toEqual([(await again.json()).id])
  // Nobody can cancel what has begun.
  const now = await (await page.request.get(`/api/appointments/${booked.id}`)).json()
  expect(now).toMatchObject({ state: 'arrived', visitId: visits[0].id })
  expect((await page.request.post(`/api/appointments/${booked.id}/state`, { data: { state: 'missed', reason: '', version: now.version, despite: [] } })).status()).toBe(409)
  await login(page, 'doctor')
  await page.goto('/appointments')
  await row(page, `Arriving Today ${tag}`).getByRole('link', { name: 'Open the visit' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Visit' })).toBeVisible()
})

test('who may only look changes nothing, and who may not look sees nothing', async ({ page }) => {
  const [id] = await save([{ name: [{ text: `Only Looked At ${tag}` }] }])
  const staff = await colleague('Dr Reader')
  await login(page, 'staff')
  const one = await (await book(page, id!, staff, `${later}T15:00`)).json()
  await login(page, 'reader')
  await page.goto('/appointments')
  await expect(page.getByRole('link', { name: 'Book an appointment' })).toHaveCount(0)
  await page.goto(`/appointments/${one.id}`)
  await expect(page.getByText(`Only Looked At ${tag}`)).toBeVisible()
  await expect(page.getByRole('main').getByRole('button')).toHaveCount(0)
  expect((await book(page, id!, staff, `${later}T16:00`)).status()).toBe(403)
  expect((await page.request.post(`/api/appointments/${one.id}/state`, { data: { state: 'missed', reason: '', version: one.version, despite: [] } })).status()).toBe(403)
  await login(page, 'nobody')
  expect((await page.request.post('/api/appointments/search', { data: { day: later, staffId: '', zone } })).status()).toBe(403)
  expect((await page.request.get(`/api/appointments/${one.id}`)).status()).toBe(403)
  expect((await page.request.get(`/api/patients/${id}/appointments`)).status()).toBe(403)
})

test('on a phone, from right to left', async ({ page }) => {
  const [id] = await save([{ name: [{ text: 'Phone Example' }] }])
  const staff = await colleague('Dr Phone')
  await page.setViewportSize({ width: 360, height: 740 })
  await login(page, 'staff')
  const one = await (await book(page, id!, staff, `${later}T16:30`)).json()
  await page.getByRole('combobox', { name: 'Language' }).selectOption('ar')
  for (const place of ['/appointments', `/appointments/new/${id}`, `/appointments/${one.id}`, `/patients/${id}`]) {
    await page.goto(place)
    await expect(page.getByRole('main').getByRole('heading', { level: 1 })).toBeVisible()
    if (place === '/appointments') await page.locator('input[type=date]').fill(later)
    await expect(page.getByText('جارٍ التحميل…')).toHaveCount(0)
    await accessible(page)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), place).toBe(true)
  }
})
