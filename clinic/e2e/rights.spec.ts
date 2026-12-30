import { expect, test, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { accessible, engine, login, save } from './help'

// What each role sees. The table is in docs/tasks/S3-0.md, and rights.go has a test for each cell.

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const panel = (page: Page, name: string) => page.locator('section').filter({ has: page.getByRole('heading', { name, exact: true }) })

async function put(record: { resourceType: string; id: string; [key: string]: unknown }) {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  const answer = await fetch(`${engine}/demo/fhir/${record.resourceType}/${record.id}`, {
    method: 'PUT', headers: { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' }, body: JSON.stringify(record),
  })
  expect(answer.ok).toBe(true)
}

test('reception starts a visit and does not see what is recorded in it', async ({ page, browser }) => {
  const [id] = await save([{ name: [{ text: 'Rightful Example' }] }])
  await login(page, 'staff')
  await page.goto(`/patients/${id}`)
  await expect(panel(page, 'Allergies')).toContainText('Ask the patient')
  await button(page, 'Start a visit').click()
  await expect(page.getByText('You are not allowed to see this.').first()).toBeVisible()
  await expect(panel(page, 'Allergies')).toContainText('Ask the patient')
  await expect(button(page, 'Finish visit')).toHaveCount(0)
  await expect(page.getByRole('main').getByRole('textbox')).toHaveCount(0)
  await accessible(page)

  const doctor = await (await browser.newContext()).newPage()
  await login(doctor, 'doctor')
  await doctor.goto(page.url())
  await doctor.getByRole('textbox', { name: 'Note' }).fill('Only for the doctor')
  await doctor.getByRole('textbox', { name: 'Note' }).blur()
  await expect(doctor.getByText('Saved', { exact: true }).first()).toBeVisible()

  await page.reload()
  await expect(page.getByText('You are not allowed to see this.').first()).toBeVisible()
  await expect(page.getByText('Only for the doctor')).toHaveCount(0)
  const visit = new URL(page.url()).pathname.split('/').pop()
  const seen = await (await page.request.get(`/api/visits/${visit}`)).json()
  expect(seen).toMatchObject({ parts: [], refused: ['vitals', 'notes', 'diagnoses', 'prescriptions', 'answers'] })
  expect((await page.request.post(`/api/visits/${visit}/finish`, { data: { version: seen.version } })).status()).toBe(403)
  expect((await page.request.get(`/api/visits/${visit}/answers`)).status()).toBe(403)
  const { workflow } = seen
  expect((await page.request.post(`/api/visits/${visit}/skip`, { data: { step: workflow?.steps[0].id ?? 'vitals', reason: 'Not seen', version: seen.version } })).status()).toBe(403)
  await page.goto(`/patients/${id}`)
  await expect(page.getByRole('table', { name: 'Visits' }).getByRole('columnheader')).toHaveText(['Started', 'State'])
})

test('checking in twice for one appointment gives one visit', async ({ page }) => {
  const [id, other] = await save([{ name: [{ text: 'Arrival Example' }] }, { name: [{ text: 'Another Arrival' }] }])
  const appointment = randomUUID()
  await put({ resourceType: 'Appointment', id: appointment, status: 'booked', start: '2026-12-29T09:00:00Z', end: '2026-12-29T09:15:00Z',
    participant: [{ actor: { reference: `Patient/${id}` }, status: 'accepted' }] })
  await login(page, 'staff')
  const start = (patientId = id) => page.request.put(`/api/visits/${randomUUID()}`, { data: { patientId, appointmentId: appointment } })
  expect((await start(other)).status()).toBe(404)
  const answers = await Promise.all([start(), start(), start()])
  expect(answers.map((a) => a.status())).toEqual([200, 200, 200])
  const visits = await Promise.all([...answers, await start()].map(async (a) => (await a.json()).id))
  expect(new Set(visits).size).toBe(1)
  expect((await (await page.request.post(`/api/patients/${id}/visits`, { data: {} })).json()).visits).toHaveLength(1)
})

test('the places for what comes next open, for whoever may use them', async ({ page }) => {
  await login(page)
  const menu = page.getByRole('navigation', { name: 'Main menu' })
  await menu.getByRole('link', { name: 'Appointments' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Appointments' })).toBeFocused()
  await accessible(page)
  await menu.getByRole('link', { name: 'Clinic setup' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Who works here' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Who works here' })).toBeFocused()
  await accessible(page)
  await login(page, 'staff')
  await expect(menu.getByRole('link', { name: 'Appointments' })).toBeVisible()
  await expect(menu.getByRole('link', { name: 'Clinic setup' })).toHaveCount(0)
})

test('a login is found among the people who work here', async ({ page }) => {
  await put({ resourceType: 'Practitioner', id: 'rights-example', name: [{ text: 'Reader Example' }], identifier: [{ system: 'urn:openfmr:practice', value: 'reader' }] })
  await put({ resourceType: 'Practitioner', id: 'rights-left', active: false, name: [{ text: 'Left Example' }] })
  await login(page, 'reader')
  await expect(page.getByText('Reader Example')).toBeVisible()
  const session = await (await page.request.get('/api/session')).json()
  expect(session).toMatchObject({ practitioner: 'rights-example', userName: 'Reader Example', roles: ['reader'] })
  const names = (await (await page.request.get('/api/staff')).json()).people.map((p: { name: string }) => p.name)
  expect(names).toContain('Reader Example')
  expect(names).not.toContain('Left Example')
  await login(page, 'nobody')
  expect((await page.request.get('/api/staff')).status()).toBe(403)
  await expect(page.getByRole('navigation', { name: 'Main menu' }).getByRole('link', { name: 'Appointments' })).toHaveCount(0)
})
