import { expect, test, type Locator, type Page } from '@playwright/test'
import { accessible, compose, engine, login, save } from './help'

type Saved = { id: string; meta: { versionId: string }; [key: string]: any }

/** Asks the engine itself what it has. */
async function records(kind: string, visit: string): Promise<Saved[]> {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  const answer = await fetch(`${engine}/demo/fhir/${kind}?encounter=${visit}&_count=100`, { headers: { Authorization: `Bearer ${access_token}` } })
  expect(answer.status).toBe(200)
  return ((await answer.json()).entry ?? []).map((e: { resource: Saved }) => e.resource)
}

async function begin(page: Page, name = 'Bao Example') {
  const [patient] = await save([{ name: [{ text: name }], birthDate: '1984-05-06', gender: 'female' }])
  await login(page)
  await page.goto(`/patients/${patient}`)
  await page.getByRole('button', { name: 'Start a visit' }).click()
  await expect(page.getByRole('heading', { name: 'Visit', exact: true, level: 1 })).toBeFocused()
  await expect(field(page, 'Temperature')).toBeVisible()
  return { patient: patient!, visit: new URL(page.url()).pathname.split('/')[2]! }
}

const field = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })
/** The row of a vital sign, or the line above a note or diagnosis. */
const row = (page: Page, name: string): Locator => page.locator('tr, .visit-line').filter({ has: page.getByText(name, { exact: true }) }).first()

const saved = (page: Page, name: string) => expect(row(page, name).getByText('Saved', { exact: true })).toBeVisible()

/** Types something and leaves the field, which saves it. */
async function type(page: Page, name: string, value: string) {
  await field(page, name).fill(value)
  await field(page, name).blur()
}

/** Saves reach the server, but their answers don't come back. */
async function loseAnswers(page: Page, address: string) {
  await page.route(address, async (route) => {
    await route.fetch()
    await route.abort()
  })
}

test('a whole visit, from the start to the list of the patient', async ({ page }) => {
  const { patient, visit } = await begin(page)
  await expect(page.getByText('Not finished')).toBeVisible()
  await accessible(page)

  await type(page, 'Temperature', '37.0')
  await saved(page, 'Temperature')
  await field(page, 'Blood pressure, upper value').fill('120')
  await field(page, 'Blood pressure, upper value').press('Tab')
  await expect(page.getByText('Type both values.')).toBeHidden() // still in the same row
  await field(page, 'Blood pressure, lower value').fill('80')
  await field(page, 'Blood pressure, lower value').press('Enter')
  await type(page, 'Note', 'Cough for three days.\nNo fever at home.')
  await type(page, 'Diagnosis', 'Common cold')
  await page.getByRole('button', { name: 'Add a diagnosis' }).click()
  await expect(field(page, 'Diagnosis').last()).toBeFocused()
  await field(page, 'Diagnosis').last().fill('Mild dehydration')

  // The last one is saved by asking to finish.
  await page.getByRole('button', { name: 'Finish visit' }).click()
  await expect(page.getByText('It can’t be changed afterwards.')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Go back' })).toBeFocused()
  await accessible(page)
  await page.getByRole('button', { name: 'Finish now' }).click()
  await expect(page.getByText('Finished', { exact: true })).toBeVisible()
  await expect(page.getByRole('textbox')).toHaveCount(0)
  await expect(page.getByRole('row', { name: 'Temperature' })).toContainText('37.0 °C')
  await expect(page.getByRole('row', { name: 'Blood pressure' })).toContainText('120 / 80 mmHg')
  await expect(page.getByText('No fever at home.')).toBeVisible()
  await accessible(page)

  const observations = await records('Observation', visit)
  expect(observations).toHaveLength(2)
  const pressure = observations.find((o) => o.component)!
  expect(pressure.component.map((c: any) => [c.code.coding[0].code, c.valueQuantity.value, c.valueQuantity.code])).toEqual([['8480-6', 120, 'mm[Hg]'], ['8462-4', 80, 'mm[Hg]']])
  expect(observations.every((o) => o.category[0].coding[0].code === 'vital-signs')).toBe(true)
  expect((await records('Condition', visit)).map((c) => c.code.text).sort()).toEqual(['Common cold', 'Mild dehydration'])
  expect(await records('ClinicalImpression', visit)).toHaveLength(1)

  await page.reload()
  await expect(page.getByRole('row', { name: 'Temperature' })).toContainText('37.0 °C')
  await page.getByRole('link', { name: 'Patient', exact: true }).click()
  await expect(page).toHaveURL(`/patients/${patient}`)
  const line = page.getByRole('table', { name: 'Visits' }).locator('tbody tr')
  await expect(line).toContainText(['Common cold'])
  await expect(line).toContainText(['Finished'])
  await accessible(page)
})

test('impossible values are refused, unusual ones questioned, and digits of any script accepted', async ({ page }) => {
  const { visit } = await begin(page)
  await type(page, 'Temperature', '370')
  await expect(page.getByRole('alert')).toContainText('not possible')
  await expect(field(page, 'Temperature')).toHaveAttribute('aria-invalid', 'true')
  await accessible(page)
  await type(page, 'Temperature', '37 or so')
  await expect(page.getByRole('alert')).toContainText('Type a number')
  await page.getByRole('button', { name: 'Finish visit' }).click()
  await expect(page.getByText('Not saved: Temperature.')).toBeVisible()
  expect(await records('Observation', visit)).toHaveLength(0)

  await type(page, 'Temperature', '٣٧٫٠') // 37.0 in Arabic
  await saved(page, 'Temperature')
  await type(page, 'Weight', '70,50')
  await saved(page, 'Weight')

  await type(page, 'Pulse', '250')
  await expect(page.getByText(/250.*is unusual/)).toBeVisible()
  await expect(row(page, 'Pulse')).toContainText('Not saved')
  await page.getByRole('button', { name: 'Yes, save it' }).click()
  await saved(page, 'Pulse')

  await field(page, 'Blood pressure, upper value').fill('80')
  await type(page, 'Blood pressure, lower value', '120')
  await expect(page.getByText('The first value must be higher')).toBeVisible()
  await page.getByLabel('Unit: Height').selectOption('[in_i]')
  await type(page, 'Height', '५८') // 58 in Devanagari
  await saved(page, 'Height')

  // The number and the unit are exactly what was recorded. The text shows that zeros at the end stay.
  const raw = await page.request.get(`/api/visits/${visit}`).then((r) => r.json())
  expect(raw.parts.map((p: any) => [p.vital, p.value, p.unit]).sort()).toEqual([['height', '58', '[in_i]'], ['pulse', '250', '/min'], ['temperature', '37.0', 'Cel'], ['weight', '70.50', 'kg']])
  // The server refuses it too, whatever a screen sends.
  const refused = await page.request.put(`/api/visits/${visit}/parts/${crypto.randomUUID()}`, { data: { kind: 'vital', vital: 'temperature', value: '370', unit: 'Cel' } })
  expect(refused.status()).toBe(422)

  await page.reload()
  await expect(field(page, 'Temperature')).toHaveValue('37.0')
  await type(page, 'Temperature', '')
  await expect(page.getByText('can’t be removed')).toBeVisible()
  await page.getByRole('button', { name: 'Put back' }).click()
  await saved(page, 'Temperature')
})

test('when answers get lost, trying again saves nothing twice', async ({ page }) => {
  const [patient] = await save([{ name: [{ text: 'Chandra Example' }] }])
  await login(page)
  await page.goto(`/patients/${patient}`)
  await loseAnswers(page, '**/api/visits/*')
  await page.getByRole('button', { name: 'Start a visit' }).click()
  await expect(page.getByRole('alert')).toContainText('no connection')
  await page.unrouteAll()
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(field(page, 'Temperature')).toBeVisible()
  const visit = new URL(page.url()).pathname.split('/')[2]!
  await page.goto(`/patients/${patient}`)
  await expect(page.getByRole('table', { name: 'Visits' }).locator('tbody tr')).toHaveCount(1)
  await page.goto(`/visits/${visit}`)

  await loseAnswers(page, '**/parts/*')
  await type(page, 'Temperature', '38.5')
  await type(page, 'Diagnosis', 'Influenza')
  await expect(row(page, 'Temperature')).toContainText('Not saved')
  await expect(page.getByRole('button', { name: 'Try again' })).toHaveCount(2)
  await page.unrouteAll()
  await page.getByRole('button', { name: 'Try again' }).last().click()
  await type(page, 'Temperature', '38.6') // changed before knowing that 38.5 had arrived
  await saved(page, 'Temperature')
  const [temperature, ...more] = await records('Observation', visit)
  expect(more).toHaveLength(0)
  expect(temperature).toMatchObject({ meta: { versionId: '2' }, valueQuantity: { value: 38.6 } })
  expect(await records('Condition', visit)).toHaveLength(1)

  await loseAnswers(page, '**/finish')
  await page.getByRole('button', { name: 'Finish visit' }).click()
  await page.getByRole('button', { name: 'Finish now' }).click()
  await expect(page.getByRole('alert')).toContainText('no connection')
  await page.unrouteAll()
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByText('Finished', { exact: true })).toBeVisible()
})

test('what is typed waits while another page is open, but not after logging out', async ({ page }) => {
  await begin(page)
  await page.route('**/parts/*', (route) => route.abort())
  await type(page, 'Note', 'Not sent yet')
  await expect(page.getByRole('alert')).toContainText('no connection')
  await page.getByRole('link', { name: 'Patient', exact: true }).click()
  await expect(page.getByRole('table', { name: 'Visits' })).toContainText('Not saved')
  await page.getByRole('table', { name: 'Visits' }).getByRole('link').click()
  await expect(page.getByText('What you typed before is still here')).toBeVisible()
  await expect(field(page, 'Note')).toHaveValue('Not sent yet')
  await accessible(page)
  await page.unrouteAll()
  await page.getByRole('button', { name: 'Save now' }).click()
  await saved(page, 'Note')

  await page.route('**/parts/*', (route) => route.abort())
  await type(page, 'Diagnosis', 'Secret of this person')
  await expect(page.getByRole('alert')).toContainText('no connection')
  page.once('dialog', (d) => d.accept()) // it asks, because something is unsaved
  await page.getByRole('button', { name: 'Log out' }).click()
  await page.getByRole('button', { name: 'Start practising' }).click()
  await expect(field(page, 'Note')).toHaveValue('Not sent yet') // from the server
  await expect(field(page, 'Diagnosis')).toHaveValue('')
})

test('two people in the same visit', async ({ page, browser }) => {
  const { visit } = await begin(page)
  await type(page, 'Temperature', '38.0')
  await saved(page, 'Temperature')
  const other = await (await browser.newContext()).newPage()
  await login(other)
  await other.goto(`/visits/${visit}`)
  await type(other, 'Temperature', '38.4')
  await saved(other, 'Temperature')

  await type(page, 'Temperature', '39.0')
  await expect(page.getByText(/Someone else saved this meanwhile:.*38\.4/)).toBeVisible()
  await expect(field(page, 'Temperature')).toHaveValue('39.0')
  await accessible(page)
  await page.getByRole('button', { name: 'Use mine' }).click()
  await expect(page.getByText('Someone else saved this')).toBeHidden()
  await saved(page, 'Temperature')
  expect((await records('Observation', visit)).map((o) => o.valueQuantity.value)).toEqual([39])

  // The other one finishes while a note is being typed here.
  await field(page, 'Note').fill('Typed too late')
  await other.reload()
  await other.getByRole('button', { name: 'Finish visit' }).click()
  await other.getByRole('button', { name: 'Finish now' }).click()
  await expect(other.getByText('Finished', { exact: true })).toBeVisible()
  await field(page, 'Note').press('Tab')
  await expect(page.getByText('Someone else finished this visit')).toBeVisible()
  await expect(page.getByText('Typed too late')).toBeVisible()
  await accessible(page)
  expect(await records('ClinicalImpression', visit)).toHaveLength(0)
  await page.getByRole('button', { name: 'Discard' }).click()
  await expect(page.getByText('Typed too late')).toBeHidden()

  // No address of one visit reaches into another, and a finished one stays as it is.
  const [temperature] = await records('Observation', visit)
  const [dewi] = await save([{ name: [{ text: 'Dewi Example' }] }])
  const second = crypto.randomUUID()
  expect((await other.request.put(`/api/visits/${second}`, { data: { patientId: dewi } })).status()).toBe(200)
  const change = { kind: 'vital', vital: 'temperature', value: '41.0', unit: 'Cel', version: temperature!.meta.versionId }
  expect((await other.request.put(`/api/visits/${second}/parts/${temperature!.id}`, { data: change })).status()).toBe(404)
  expect((await other.request.put(`/api/visits/${visit}/parts/${temperature!.id}`, { data: change })).status()).toBe(409)
  expect((await records('Observation', visit))[0]!.valueQuantity.value).toBe(39)
  await other.context().close()
})

test('someone who may only look can’t save, and is told so', async ({ page }) => {
  const { patient, visit } = await begin(page)
  await login(page, 'reader')
  await page.goto(`/visits/${visit}`)
  await type(page, 'Temperature', '37.0')
  await expect(page.getByRole('alert')).toContainText('You are not allowed to do this')
  await expect(field(page, 'Temperature')).toHaveValue('37.0')
  expect(await records('Observation', visit)).toHaveLength(0)
  page.on('dialog', (d) => d.accept()) // the browser asks, because something is not saved
  await page.goto(`/patients/${patient}`)
  await page.getByRole('button', { name: 'Start a visit' }).click()
  await expect(page.getByRole('alert')).toContainText('You are not allowed to do this')
  await login(page, 'nobody')
  await page.goto(`/visits/${visit}`)
  await expect(page.getByRole('alert')).toContainText('You are not allowed to do this')
  await expect(page.getByRole('textbox')).toHaveCount(0)
})

test('on a phone, from right to left', async ({ page }) => {
  const { patient } = await begin(page, 'ليلى مثال')
  await page.setViewportSize({ width: 360, height: 740 })
  await page.getByLabel('Language').selectOption('ar')
  await field(page, 'درجة الحرارة').fill('٣٩٫٥')
  await field(page, 'النبض').fill('250')
  await field(page, 'النبض').press('Tab')
  await expect(page.getByText('غير معتادة')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  expect((await field(page, 'درجة الحرارة').boundingBox())!.width).toBeGreaterThan(60)
  await accessible(page)
  await page.getByRole('button', { name: 'نعم، احفظها' }).click()
  await expect(row(page, 'النبض').getByText('محفوظ', { exact: true })).toBeVisible()
  await page.getByRole('link', { name: 'المريض', exact: true }).click()
  await expect(page).toHaveURL(`/patients/${patient}`)
  await expect(page.getByText('غير منتهية')).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await accessible(page)
})

test('a long list of visits is never cut off in silence', async ({ page }) => {
  const [patient] = await save([{ name: [{ text: 'Often Here' }] }])
  await login(page)
  await Promise.all(Array.from({ length: 23 }, async () => {
    const started = await page.request.put(`/api/visits/${crypto.randomUUID()}`, { data: { patientId: patient } })
    expect(started.status()).toBe(200)
  }))
  await page.goto(`/patients/${patient}`)
  const lines = page.getByRole('table', { name: 'Visits' }).locator('tbody tr')
  await expect(lines).toHaveCount(20)
  await page.getByRole('button', { name: 'Show more' }).click()
  await expect(lines).toHaveCount(23)
  await expect(page.getByRole('button', { name: 'Show more' })).toBeHidden()
})

test('the engine stops halfway: nothing is lost, doubled or left in the browser @stops-engine', async ({ page }) => {
  test.setTimeout(150_000)
  const { visit } = await begin(page)
  await type(page, 'Temperature', '38.5')
  await saved(page, 'Temperature')
  try {
    compose('stop', 'engine')
    await type(page, 'Pulse', '92')
    await type(page, 'Note', 'Typed while nothing worked')
    await expect(page.getByRole('alert').first()).toContainText('can’t be reached', { timeout: 20_000 })
    await expect(row(page, 'Pulse')).toContainText('Not saved')
    await saved(page, 'Temperature')
    await page.getByRole('button', { name: 'Finish visit' }).click()
    await expect(page.getByText(/Not saved: Pulse and Note/)).toBeVisible({ timeout: 20_000 })
    await accessible(page)
    expect(await page.evaluate(() => JSON.stringify({ ...localStorage, ...sessionStorage }))).not.toMatch(/92|Typed/)
  } finally {
    compose('start', 'engine')
  }
  await expect.poll(() => fetch(`${engine}/readyz`).then((r) => r.ok, () => false), { timeout: 60_000 }).toBe(true)
  // The restarted practice login has a new key, so the old login ends. What was typed waits in memory.
  await page.getByRole('button', { name: 'Try again' }).first().click()
  await expect(page.getByText('You were logged out')).toBeVisible()
  await expect(page.getByText('Typed while')).toBeHidden()
  await page.getByRole('button', { name: 'Start practising' }).click()
  await expect(field(page, 'Pulse')).toHaveValue('92')
  await expect(row(page, 'Pulse')).toContainText('Not saved')
  await page.getByRole('button', { name: 'Finish visit' }).click() // saves the rest first
  await saved(page, 'Pulse')
  await saved(page, 'Note')
  await page.getByRole('button', { name: 'Finish now' }).click()
  await expect(page.getByText('Finished', { exact: true })).toBeVisible()
  expect((await records('Observation', visit)).map((o) => [o.valueQuantity.value, o.meta.versionId]).sort()).toEqual([[38.5, '1'], [92, '1']])
  expect((await records('ClinicalImpression', visit)).map((o) => [o.summary, o.meta.versionId])).toEqual([['Typed while nothing worked', '1']])
})
test('visits are listed by their start, also when more of them come', async ({ page }) => {
  const [patient] = await save([{ name: [{ text: 'Sorted Visits' }] }])
  await login(page)
  // As the engine sorts them: all that are open first.
  const pages = [
    { visits: [{ id: 'open', started: '2025-05-01T08:00:00Z', finished: false }, { id: 'new', started: '2026-03-02T01:00:00Z', finished: true }], cursor: 'next' },
    { visits: [{ id: 'east', started: '2026-03-02T05:00:00+05:45', finished: true }, { id: 'middle', started: '2025-09-01', finished: true }] },
  ]
  await page.route(`**/api/patients/${patient}/visits`, (r) => r.fulfill({ json: pages[r.request().postDataJSON().cursor ? 1 : 0] }))
  await page.goto(`/patients/${patient}`)
  const order = () => page.getByRole('table', { name: 'Visits' }).getByRole('link').evaluateAll((all) => all.map((a) => a.getAttribute('href')!.slice(8)))
  await expect.poll(order).toEqual(['new', 'open'])
  await page.getByRole('button', { name: 'Show more' }).click()
  await expect.poll(order).toEqual(['new', 'east', 'middle', 'open'])
})
