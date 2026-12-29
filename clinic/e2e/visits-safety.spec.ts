import { expect, test, type Page } from '@playwright/test'
import { accessible, engine, login, save } from './help'

// What could put wrong data in a visit, or show recorded data wrongly.

type Saved = { id: string; [key: string]: any }

async function fhir(method: string, path: string, body?: object): Promise<any> {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  const answer = await fetch(`${engine}/demo/fhir/${path}`, { method, headers: { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' }, body: body && JSON.stringify(body) })
  expect(answer.status).toBeLessThan(300)
  return answer.json()
}
const records = async (kind: string, visit: string): Promise<Saved[]> =>
  ((await fhir('GET', `${kind}?encounter=${visit}&_count=100`)).entry ?? []).map((e: { resource: Saved }) => e.resource)

/** A visit made through the server, with its patient. */
async function begin(page: Page) {
  const [patient] = await save([{ name: [{ text: 'Safety Sample' }] }])
  await login(page)
  const visit = crypto.randomUUID()
  expect((await page.request.put(`/api/visits/${visit}`, { data: { patientId: patient } })).status()).toBe(200)
  return { patient: patient!, visit }
}
async function open(page: Page, visit: string) {
  await page.goto(`/visits/${visit}`)
  await expect(field(page, 'Pulse')).toBeVisible()
}
const field = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })
const line = (page: Page, name: string) => page.locator('tr').filter({ has: page.getByRole('rowheader', { name }) })
async function type(page: Page, name: string, value: string) {
  await field(page, name).fill(value)
  await field(page, name).blur()
}
const quantity = (value: number, code: string, more = {}) => ({ value, code, unit: code, system: 'http://unitsofmeasure.org', ...more })
const measured = (code: string, patient: string, visit: string, value: object) => ({
  resourceType: 'Observation', status: 'final', code: { coding: [{ system: 'http://loinc.org', code }] },
  subject: { reference: `Patient/${patient}` }, encounter: { reference: `Encounter/${visit}` }, effectiveDateTime: '2026-12-01T00:00:00Z', ...value,
})

test('values of other programs keep their own unit, and a diagnosis that was ruled out is not shown', async ({ page }) => {
  const { patient, visit } = await begin(page)
  const add = (code: string, value: object) => fhir('POST', 'Observation', measured(code, patient, visit, value))
  await add('29463-7', { valueQuantity: quantity(3500, 'g') })
  await add('8302-2', { valueQuantity: quantity(1.75, 'm') })
  await add('2708-6', { valueQuantity: quantity(70, '%', { comparator: '<' }) })
  await add('8310-5', { valueQuantity: { value: 98.6, unit: 'F' } })
  await add('8867-4', { valueQuantity: { value: 80 } })
  const pressure = (upper: object, lower: object) => ({ component: [['8480-6', upper], ['8462-4', lower]].map(([code, valueQuantity]) => ({ code: { coding: [{ system: 'http://loinc.org', code }] }, valueQuantity })) })
  await add('85354-9', pressure(quantity(16, 'kPa'), quantity(11, 'kPa')))
  await fhir('POST', 'Condition', {
    resourceType: 'Condition', code: { text: 'Tuberculosis' }, subject: { reference: `Patient/${patient}` }, encounter: { reference: `Encounter/${visit}` },
    verificationStatus: { coding: [{ system: 'http://terminology.hl7.org/CodeSystem/condition-ver-status', code: 'refuted' }] },
  })

  const shown = async () => {
    for (const [name, value] of [['Weight', '3500 g'], ['Height', '1.75 m'], ['Oxygen', '<70 %'], ['Temperature', '98.6 F'], ['Pulse', '80 (no unit recorded)'], ['Blood pressure', '16 / 11 kPa']]) {
      await expect(line(page, name!).first().getByRole('cell').first()).toHaveText(value!)
    }
  }
  await open(page, visit)
  await shown()
  await expect(field(page, 'Diagnosis')).toHaveValue('')
  await accessible(page)
  // There is still a place for a value of one's own, and it does not touch the other.
  await type(page, 'Weight', '3.6')
  await expect(line(page, 'Weight').last()).toContainText('Saved')
  expect((await records('Observation', visit)).filter((o) => o.code.coding[0].code === '29463-7').map((o) => `${o.valueQuantity.value} ${o.valueQuantity.code}`).sort()).toEqual(['3.6 kg', '3500 g'])
  await page.getByRole('button', { name: 'Finish visit' }).click()
  await page.getByRole('button', { name: 'Finish now' }).click()
  await expect(page.getByText('Finished', { exact: true })).toBeVisible()
  await shown()
  await page.goto(`/patients/${patient}`)
  await expect(page.getByRole('table', { name: 'Visits' })).toContainText('Finished')
  await expect(page.getByText('Tuberculosis')).toHaveCount(0)
})

test('a slow start of a visit never pulls the user away from the next patient', async ({ page }) => {
  const [a, b] = await save([{ name: [{ given: ['Safety'], family: 'First' }] }, { name: [{ given: ['Safety'], family: 'Second' }] }])
  await login(page)
  await page.goto(`/patients/${b}`)
  await page.goto('/')
  await page.getByLabel('Find a patient').fill('Safety First')
  await page.getByRole('link', { name: 'Safety First' }).click()
  let arrived = () => {}
  const answered = new Promise<void>((done) => (arrived = done))
  let release = () => {}
  const held = new Promise<void>((done) => (release = done))
  await page.route('**/api/visits/*', async (route) => {
    const response = await route.fetch()
    await held
    await route.fulfill({ response })
    arrived()
  })
  await page.getByRole('button', { name: 'Start a visit' }).click()
  await page.getByRole('link', { name: 'Patients' }).first().click()
  await page.getByLabel('Find a patient').fill('Safety Second')
  await page.getByRole('link', { name: 'Safety Second' }).click()
  await expect(page).toHaveURL(`/patients/${b}`)
  release()
  await answered
  await page.waitForTimeout(300) // nothing must happen now
  await expect(page).toHaveURL(`/patients/${b}`)
  await page.goto(`/patients/${a}`)
  await expect(page.getByText('Not finished')).toBeVisible()
})

test('a space inside a number is not ignored', async ({ page }) => {
  const { visit } = await begin(page)
  await open(page, visit)
  await type(page, 'Weight', '6 5')
  await expect(page.getByRole('alert')).toContainText('Type a number')
  await type(page, 'Pulse', ' 65 ')
  await expect(line(page, 'Pulse')).toContainText('Saved')
  expect((await records('Observation', visit)).map((o) => o.valueQuantity.value)).toEqual([65])
})

test('text that comes back a little different is saved once', async ({ page }) => {
  const { visit } = await begin(page)
  await open(page, visit)
  let saves = 0
  page.on('request', (r) => void (r.method() === 'PUT' && saves++))
  await type(page, 'Diagnosis', 'Flu\u0085')
  await expect(page.getByText('Saved', { exact: true })).toHaveCount(1)
  await field(page, 'Note').evaluate((box: HTMLTextAreaElement) => {
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype, 'value')!.set!.call(box, 'Half \ud83d')
    box.dispatchEvent(new Event('input', { bubbles: true }))
    box.focus()
    box.blur()
  })
  await expect(page.getByText('Saved', { exact: true })).toHaveCount(2)
  await page.waitForTimeout(500) // time for a save too many
  expect(saves).toBe(2)
})

test('two tabs: what the other one recorded is shown before finishing', async ({ page, context }) => {
  const { visit } = await begin(page)
  await open(page, visit)
  const other = await context.newPage()
  await open(other, visit)
  await type(other, 'Temperature', '37.0')
  await expect(line(other, 'Temperature')).toContainText('Saved')
  await type(page, 'Temperature', '39.0')
  await expect(line(page, 'Temperature')).toContainText('Saved')

  await page.getByRole('button', { name: 'Finish visit' }).click()
  await expect(page.getByText('Someone else added, changed or removed: Temperature.')).toBeVisible()
  await expect(line(page, 'Temperature')).toHaveCount(2)
  await expect(line(page, 'Temperature').first()).toContainText(/\d\d:\d\d/) // the times tell them apart
  await accessible(page)
  // Something new between the question and the answer is shown first too.
  await type(other, 'Pulse', '80')
  await expect(line(other, 'Pulse')).toContainText('Saved')
  await page.getByRole('button', { name: 'Finish now' }).click()
  await expect(page.getByText('Someone else added, changed or removed: Pulse.')).toBeVisible()
  await expect(page.getByText('Not finished')).toBeVisible()
  await page.getByRole('button', { name: 'Finish now' }).click()
  await expect(page.getByText('Finished', { exact: true })).toBeVisible()
  await expect(page.getByRole('table', { name: 'Vital signs' }).locator('tbody tr')).toHaveCount(3)
})

test('the value of a colleague is shown with its unit', async ({ page, context }) => {
  const { visit } = await begin(page)
  await open(page, visit)
  await type(page, 'Weight', '80')
  await expect(line(page, 'Weight')).toContainText('Saved')
  const other = await context.newPage()
  await open(other, visit)
  await other.getByLabel('Unit: Weight').selectOption('[lb_av]')
  await type(other, 'Weight', '176')
  await expect(line(other, 'Weight').getByText('Saved', { exact: true })).toBeVisible()
  await type(page, 'Weight', '81')
  await expect(page.getByRole('alert')).toContainText(/176\W+lb/)
  await page.getByRole('button', { name: 'Use theirs' }).click()
  await expect(field(page, 'Weight')).toHaveValue('176')
  await expect(page.getByLabel('Unit: Weight')).toHaveValue('[lb_av]')
  await expect(field(page, 'Weight')).toBeFocused()
})

test('the focus is never lost, and a screen reader hears what was saved', async ({ page }) => {
  const { visit } = await begin(page)
  await open(page, visit)
  await field(page, 'Pulse').fill('250')
  await field(page, 'Pulse').press('Enter')
  await page.getByRole('button', { name: 'Yes, save it' }).press('Enter')
  await expect(field(page, 'Pulse')).toBeFocused()
  await expect(page.getByRole('status').filter({ hasText: 'Pulse: Saved' })).toHaveCount(1)
  await field(page, 'Pulse').fill('')
  await field(page, 'Pulse').press('Enter')
  await page.getByRole('button', { name: 'Put back' }).press('Enter')
  await expect(field(page, 'Pulse')).toBeFocused()
  await expect(field(page, 'Pulse')).toHaveValue('250')
  await page.getByRole('button', { name: 'Finish visit' }).press('Enter')
  await expect(page.getByRole('button', { name: 'Go back' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('button', { name: 'Finish visit' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('button', { name: 'Go back' })).toBeFocused()
  await page.keyboard.press('Shift+Tab')
  await page.keyboard.press('Enter')
  await expect(page.getByText('Finished', { exact: true })).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Visit', exact: true, level: 1 })).toBeFocused()
})

test('an entry that was withdrawn elsewhere disappears, and a change to it is only saved as new', async ({ page }) => {
  const { visit } = await begin(page)
  await open(page, visit)
  await type(page, 'Temperature', '37.0')
  await type(page, 'Pulse', '80')
  await expect(page.getByText('Saved', { exact: true })).toHaveCount(2)
  for (const o of await records('Observation', visit)) await fhir('PUT', `Observation/${o.id}`, { ...o, status: 'entered-in-error' })
  await type(page, 'Pulse', '81')
  await expect(page.getByText('Someone else removed this entry')).toBeVisible()
  await expect(field(page, 'Temperature')).toHaveValue('')
  await page.getByRole('button', { name: 'Finish visit' }).click()
  await expect(page.getByText('Not saved: Pulse.')).toBeVisible()
  await page.getByRole('button', { name: 'Save mine as new' }).click()
  await expect(line(page, 'Pulse')).toContainText('Saved')
  expect((await records('Observation', visit)).map((o) => [o.status, o.valueQuantity.value]).sort()).toEqual([['entered-in-error', 37], ['entered-in-error', 80], ['final', 81]])
})

test('a visit with an unknown state is not called finished', async ({ page }) => {
  const [patient] = await save([{ name: [{ text: 'Safety Unclear' }] }])
  await login(page)
  const { id } = await fhir('POST', 'Encounter', {
    resourceType: 'Encounter', status: 'unknown', class: { system: 'http://terminology.hl7.org/CodeSystem/v3-ActCode', code: 'AMB' },
    subject: { reference: `Patient/${patient}` }, period: { start: '2026-03-02' },
  })
  await page.goto(`/patients/${patient}`)
  await expect(page.getByRole('table', { name: 'Visits' }).locator('tbody tr')).toHaveText(/2 March 2026\s*Not known/)
  await page.goto(`/visits/${id}`)
  await expect(page.getByText('Not known')).toBeVisible()
  await expect(page.getByRole('textbox')).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Finish visit' })).toHaveCount(0)
})

test('trying again after a failed look for news still asks before finishing', async ({ page }) => {
  const { visit } = await begin(page)
  await open(page, visit)
  await page.route(`**/api/visits/${visit}`, (r) => r.abort())
  await page.getByRole('button', { name: 'Finish visit' }).click()
  await expect(page.getByRole('alert')).toBeVisible()
  await page.unrouteAll()
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByRole('button', { name: 'Finish now' })).toBeVisible()
  expect((await fhir('GET', `Encounter/${visit}`)).status).toBe('in-progress')
})

test('typing goes on while a save is under way', async ({ page }) => {
  const { visit } = await begin(page)
  await open(page, visit)
  for (const [name, first, middle, last, kind, saved] of [['Weight', '6', '.', '5', 'Observation', 6.5], ['Diagnosis', 'Dry', ' ', 'cough', 'Condition', 'Dry cough']] as const) {
    let release = () => {}
    const held = new Promise<void>((done) => { release = done })
    await page.route('**/parts/*', async (r) => { await held; await r.continue() })
    const answered = page.waitForResponse('**/parts/*')
    await field(page, name).fill(first)
    await field(page, name).press('Enter')
    await page.keyboard.type(middle)
    release()
    await answered
    await expect(field(page, name)).toHaveValue(first + middle)
    await page.keyboard.type(last)
    await field(page, name).blur()
    await expect.poll(async () => (await records(kind, visit)).map((r) => r.valueQuantity?.value ?? r.code.text)).toEqual([saved])
    await page.unrouteAll()
  }
})
