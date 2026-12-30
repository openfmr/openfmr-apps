import { expect, test, type Page } from '@playwright/test'
import { accessible, compose, engine, login, save } from './help'

const summary = (page: Page) => page.getByRole('region', { name: 'Summary', exact: true })
const table = (page: Page, name: string) => summary(page).getByRole('table', { name })
const box = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })

/** Saves records of a patient straight to the engine, as another program would, and returns their ids. */
async function record(patient: string, records: object[]): Promise<string[]> {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  const ids: string[] = []
  for (const one of records as { resourceType: string }[]) {
    const answer = await fetch(`${engine}/demo/fhir/${one.resourceType}`, {
      method: 'POST',
      headers: { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' },
      body: JSON.stringify({ subject: { reference: `Patient/${patient}` }, ...one }),
    })
    expect(answer.status).toBe(201)
    ids.push((await answer.json()).id)
  }
  return ids
}

const visit = (start: string, status = 'finished') => ({ resourceType: 'Encounter', status, class: { code: 'AMB' }, period: { start, end: start } })
const measured = (code: string, value: number, unit: string, at: string, encounter?: string, more = {}) => ({
  resourceType: 'Observation', status: 'final', code: { coding: [{ system: 'http://loinc.org', code }] }, effectiveDateTime: at,
  valueQuantity: { value, unit, system: 'http://unitsofmeasure.org', code: unit }, ...(encounter && { encounter: { reference: `Encounter/${encounter}` } }), ...more,
})
const state = (name: string, code: string) => ({ coding: [{ system: `http://terminology.hl7.org/CodeSystem/${name}`, code }] })

test('what two visits recorded is with the patient, and leads to each of them', async ({ page }) => {
  const [patient] = await save([{ name: [{ text: 'Summary Twice' }] }])
  await login(page, 'nurse')
  await page.goto(`/patients/${patient}`)
  await expect(summary(page).getByText('Nothing recorded')).toHaveCount(3)
  await expect(summary(page)).toContainText('Nobody has recorded whether this patient has allergies.')
  await expect(summary(page)).toContainText('No medicine is prescribed here now.')
  await accessible(page)

  const visits: string[] = []
  for (const [temperature, note] of [['38.5', 'Coughs at night.'], ['37.0', 'Sleeps well again.']]) {
    await page.getByRole('button', { name: 'Start a visit' }).click()
    await expect(page).toHaveURL(/\/visits\//)
    visits.push(new URL(page.url()).pathname)
    await box(page, 'Temperature').fill(temperature!)
    await box(page, 'Note').fill(note!)
    await box(page, 'Diagnosis').fill('Common cold')
    await page.getByRole('button', { name: 'Finish visit' }).click()
    await page.getByRole('button', { name: 'Finish now' }).click()
    await expect(page.getByText('Finished', { exact: true })).toBeVisible()
    await page.getByRole('link', { name: 'Patient', exact: true }).click()
    await expect(summary(page)).toContainText(note!)
  }
  await expect(table(page, 'Last vital signs').getByRole('row', { name: /Temperature/ })).toHaveText(/37\.0 °C.*38\.5 °C/)
  await expect(table(page, 'Diagnoses').locator('tbody tr')).toHaveText([/Common cold.*Recorded 2 times/])
  await expect(summary(page)).toHaveText(/Sleeps well again\..*Coughs at night\./s)
  await accessible(page)
  const row = table(page, 'Last vital signs').getByRole('row', { name: /Temperature/ })
  await expect(row.getByRole('link').first()).toHaveAttribute('href', visits[1]!)
  await row.getByRole('link').last().click()
  await expect(page).toHaveURL(visits[0]!)
  await expect(page.getByRole('row', { name: 'Temperature' })).toContainText('38.5 °C')
})

test('records of other programs: what counts shows as it was recorded, and mistakes don’t', async ({ page }) => {
  const [patient] = await save([{ name: [{ text: 'Summary Elsewhere' }] }])
  const [good, mistake, planned] = await record(patient!, [visit('2026-02-01T08:00:00Z'), visit('2026-02-02T08:00:00Z', 'entered-in-error'), visit('2026-02-03T08:00:00Z', 'planned')])
  await record(patient!, [
    measured('29463-7', 3500, 'g', '2020-01-01'), // long ago, without a visit, in a unit that the app doesn't have
    // More than a page of the engine, all newer.
    ...Array.from({ length: 24 }, (_, i) => measured('8867-4', 70 + i, '/min', `2026-01-${String(i + 1).padStart(2, '0')}T08:00:00Z`, good)),
    measured('8310-5', 36.6, 'Cel', '2026-02-01T08:00:00Z', good),
    measured('8310-5', 41, 'Cel', '2026-02-02T08:00:00Z', mistake),
    measured('8310-5', 42, 'Cel', '2026-02-04T08:00:00Z', good, { status: 'entered-in-error' }),
    measured('8310-5', 39, 'Cel', '2026-02-03T08:00:00Z', planned),
    { resourceType: 'Condition', code: { text: 'Asthma' }, recordedDate: '2026-02-03', clinicalStatus: state('condition-clinical', 'resolved') },
    { resourceType: 'Condition', code: { text: 'Anaemia' }, recordedDate: '2026-02-02', clinicalStatus: state('condition-clinical', 'active'), verificationStatus: state('condition-ver-status', 'provisional') },
    { resourceType: 'Condition', code: { text: 'Malaria' }, recordedDate: '2026-02-04', verificationStatus: state('condition-ver-status', 'refuted') },
    { resourceType: 'ClinicalImpression', status: 'completed', summary: 'A long note. '.repeat(60), date: '2026-02-01', encounter: { reference: `Encounter/${good}` } },
  ])
  await login(page)
  await page.goto(`/patients/${patient}`)
  const vitals = table(page, 'Last vital signs')
  await expect(vitals.getByRole('row', { name: /Weight/ })).toContainText('3500 g')
  await expect(vitals.getByRole('row', { name: /Weight/ }).getByRole('link')).toHaveCount(0)
  await expect(vitals.getByRole('row', { name: /Pulse/ })).toHaveText(/93.*92/)
  await expect(vitals.getByRole('row', { name: /Temperature/ })).toHaveText(/39 °C.*36\.6 °C/)
  await expect(vitals.getByRole('row', { name: /Temperature/ }).getByRole('link')).toHaveCount(1) // a planned visit has no screen
  await expect(vitals.locator('tbody th')).toHaveText(['Temperature', 'Pulse', 'Weight'])
  await expect(table(page, 'Diagnoses').locator('tbody tr')).toHaveText([/Asthma.*In the past/, /Anaemia.*Not certain/])
  await expect(summary(page)).toContainText('This is only the beginning.')
  await summary(page).getByRole('link', { name: 'Read all of it' }).click()
  await expect(page).toHaveURL(`/visits/${good}`)
})

test('records of other programs in other valid forms are neither missed nor ranked wrongly', async ({ page }) => {
  const [patient, other] = await save([{ name: [{ text: 'Summary Forms' }] }, { name: [{ text: 'Summary Stranger' }] }])
  const [mistake] = await record(patient!, [visit('2026-02-02T08:00:00Z', 'entered-in-error')])
  const [strange] = await record(other!, [visit('2026-02-02T08:00:00Z')])
  const undated = { effectiveDateTime: undefined }
  const long = `${engine}/demo/fhir`
  await record(patient!, [
    // More than a page of the engine, all older than the one that it can't sort.
    ...Array.from({ length: 21 }, (_, i) => measured('8310-5', 36, 'Cel', `2020-01-${String(i + 1).padStart(2, '0')}`)),
    measured('8310-5', 40.1, 'Cel', '', undefined, { ...undated, issued: '2026-01-01T08:00:00Z' }),
    measured('8310-5', 41.5, 'Cel', '2026-02-02', undefined, { encounter: { reference: `${long}/Encounter/${mistake}` } }),
    measured('8867-4', 71, '/min', '2026-01-02', undefined, { subject: { reference: `${long}/Patient/${patient}` } }),
    measured('8867-4', 99, '/min', '', undefined, undated),
    measured('29463-7', 70, 'kg', '2026-01-01', strange),
    // Another program that never writes when a measurement ended, and the newest of them first.
    ...Array.from({ length: 25 }, (_, i) => measured('9279-1', 45 - i, '/min', '', undefined, { ...undated, effectivePeriod: { start: `2026-01-${String(25 - i).padStart(2, '0')}` } })),
    { resourceType: 'Condition', code: { text: 'Asthma' }, recordedDate: '2025-01-01', clinicalStatus: state('condition-clinical', 'active') },
    { resourceType: 'Condition', code: { text: 'Asthma' }, recordedDate: '2026-01-01', clinicalStatus: state('condition-clinical', 'resolved') },
    { resourceType: 'Condition', code: { coding: [{ system: 'http://snomed.info/sct', code: '195967001' }] } },
    { resourceType: 'ClinicalImpression', status: 'completed', summary: `${'A long note. '.repeat(60)}The end.`, date: '2026-02-01' },
  ])
  await login(page)
  await page.goto(`/patients/${patient}`)
  const vitals = table(page, 'Last vital signs')
  await expect(vitals.getByRole('row', { name: /Temperature/ })).toHaveText(/40\.1 °C.*36 °C/)
  await expect(vitals.getByRole('row', { name: /Pulse/ })).toContainText('71 per minute')
  await expect(vitals.getByRole('row', { name: /Pulse/ })).toContainText('There are more values, without a date.')
  await expect(vitals.getByRole('row', { name: /Pulse/ })).not.toContainText('99')
  await expect(vitals.getByRole('row', { name: /Breaths/ })).toHaveText(/45 per minute.*44 per minute/)
  await expect(vitals.getByRole('row', { name: /Weight/ })).toContainText('70 kg')
  await expect(vitals.getByRole('link')).toHaveCount(0) // the visit of somebody else is none of this patient's
  await expect(table(page, 'Diagnoses').locator('tbody tr')).toHaveText([/Asthma.*In the past/])
  await expect(summary(page)).toContainText('Something else is recorded here that this app can’t show.')
  await expect(summary(page)).toContainText('The end.')
  await expect(summary(page)).not.toContainText('This is only the beginning.')
})

test('someone who may not see a part is told so, and a part never looks empty when it failed', async ({ page }) => {
  const [patient] = await save([{ name: [{ text: 'Summary Refused' }] }])
  await login(page, 'reader') // may look, not save
  await page.goto(`/patients/${patient}`)
  await expect(summary(page).getByText('Nothing recorded')).toHaveCount(3)

  await page.route('**/summary', (r) => r.fulfill({ json: { vitals: [], diagnoses: [], notes: [], refused: ['notes', 'diagnoses'] } }))
  await page.reload()
  await expect(summary(page).getByText('You are not allowed to see this.')).toHaveCount(2)
  await expect(summary(page).getByText('Nothing recorded')).toHaveCount(1)
  await page.unroute('**/summary')

  await page.route('**/summary', (r) => r.fulfill({ json: { vitals: [], diagnoses: [], notes: [], partial: ['vitals'], unread: ['notes'] } }))
  await page.reload()
  await expect(summary(page)).toContainText('Newer ones may be missing here.')
  await expect(summary(page).getByText('Nothing recorded')).toHaveCount(1) // only the diagnoses
  await page.unroute('**/summary')

  await page.request.post('/api/login/practice', { data: { as: 'nobody' } })
  const answer = await page.request.get(`/api/patients/${patient}/summary`)
  expect(await answer.json()).toEqual({ vitals: [], diagnoses: [], notes: [], refused: ['diagnoses', 'notes', 'vitals'] })
})

test('on a phone, from right to left, and with the keyboard', async ({ page }) => {
  const [patient] = await save([{ name: [{ text: 'Summary Phone' }] }])
  const [one] = await record(patient!, [visit('2026-02-01T08:00:00Z')])
  await record(patient!, [
    ...[120, 135].map((upper, i) => ({ resourceType: 'Observation', status: 'final', effectiveDateTime: `2026-02-0${i + 1}T08:00:00Z`, encounter: { reference: `Encounter/${one}` },
      code: { coding: [{ system: 'http://loinc.org', code: '85354-9' }] },
      component: [['8480-6', upper], ['8462-4', 80]].map(([code, value]) => ({ code: { coding: [{ system: 'http://loinc.org', code }] }, valueQuantity: { value, unit: 'mmHg', system: 'http://unitsofmeasure.org', code: 'mm[Hg]' } })) })),
    { resourceType: 'Condition', code: { text: 'ارتفاع ضغط الدم' }, recordedDate: '2026-02-01', encounter: { reference: `Encounter/${one}` } },
  ])
  await page.setViewportSize({ width: 360, height: 740 })
  await login(page)
  await page.goto(`/patients/${patient}`)
  await page.getByRole('combobox', { name: 'Language' }).selectOption('ar')
  const part = page.getByRole('region', { name: 'الملخص' })
  await expect(part.getByRole('row', { name: /ضغط الدم/ }).first()).toContainText('135 / 80')
  await accessible(page)
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
  expect(await part.locator('.table').evaluateAll((all) => all.filter((t) => t.scrollWidth > t.parentElement!.clientWidth).length)).toBe(0)
  await part.getByRole('link').first().focus()
  await page.keyboard.press('Enter')
  await expect(page).toHaveURL(`/visits/${one}`)
})

test('while the engine is away the summary says so, and can be tried again @stops-engine', async ({ page }) => {
  test.setTimeout(120_000)
  const [patient] = await save([{ name: [{ text: 'Summary Away' }] }])
  await login(page)
  await page.goto(`/patients/${patient}`)
  await expect(summary(page).getByText('Nothing recorded')).toHaveCount(3)
  await page.route(`**/api/patients/${patient}`, async (r) => r.fulfill({ json: { id: patient, name: 'Summary Away', version: '1', read: {}, answers: [] } }))
  try {
    compose('stop', 'engine')
    await page.reload()
    // The medicines, and the rest.
    const away = 'The patient records can’t be reached right now'
    await expect(summary(page).getByRole('alert')).toContainText([away, away], { timeout: 20_000 })
    await expect(summary(page)).toContainText('The allergies can’t be read right now.')
    await expect(page.getByRole('region', { name: 'Allergies', exact: true }).getByRole('alert')).toContainText('That doesn’t mean that there are none.')
    await expect(page.getByText(/No known allergies|Nobody has recorded|No medicine is prescribed/)).toHaveCount(0)
    await expect(summary(page).getByText('Nothing recorded')).toHaveCount(0)
  } finally {
    compose('start', 'engine')
  }
  await expect.poll(() => fetch(`${engine}/readyz`).then((r) => r.ok, () => false), { timeout: 60_000 }).toBe(true)
  // The practice login makes a new key each time the engine starts, so old sessions end.
  const again = summary(page).getByRole('button', { name: 'Try again' })
  await again.first().click()
  await page.getByRole('button', { name: 'Start practising' }).click()
  await again.last().click()
  await expect(again).toHaveCount(1)
  await again.click()
  await page.getByRole('region', { name: 'Allergies', exact: true }).getByRole('button', { name: 'Try again' }).click()
  await expect(summary(page).getByText('Nothing recorded')).toHaveCount(3)
  await expect(summary(page)).toContainText('No medicine is prescribed here now.')
  await expect(summary(page)).toContainText('Nobody has recorded whether this patient has allergies.')
})
