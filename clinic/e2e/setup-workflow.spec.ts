import { expect, test, type Browser, type Page } from '@playwright/test'
import { accessible, engine, login, save } from './help'

// These change the steps of a visit for everybody, so they run after the other files, one by one.
test.describe.configure({ mode: 'serial' })

const usual = { types: [{ id: 'visit', steps: ['vitals', 'notes', 'diagnoses'].map((part) => ({ id: part, parts: [part] })) }] }
const nurseThenDoctor = { types: [{ id: 'visit', steps: [
  { id: 'nurse', parts: ['vitals'], role: 'nurse', required: true },
  { id: 'doctor', names: { en: 'Examination', ar: 'الفحص' }, parts: ['notes', 'diagnoses'], role: 'doctor', after: ['nurse'] },
] }] }
const oneStep = { types: [{ id: 'visit', steps: [{ id: 'all', names: { en: 'Everything' }, parts: ['vitals', 'notes', 'diagnoses'] }] }] }

async function fhir(method: string, path: string, body?: object): Promise<any> {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  const answer = await fetch(`${engine}/demo/fhir/${path}`, { method, headers: { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' }, body: body && JSON.stringify(body) })
  return answer.json().catch(() => undefined)
}
/** Switches a workflow on, as an administrator would. */
async function use(browser: Browser, setup: object) {
  const context = await browser.newContext()
  const { request } = context
  expect((await request.post('/api/login/practice')).status()).toBe(204)
  const { current, draft } = await (await request.get('/api/setup/workflow')).json()
  const kept = await request.put('/api/setup/workflow/draft', { data: { setup, version: draft.version ?? '' } })
  expect(kept.status()).toBe(200)
  expect((await request.post('/api/setup/workflow/use', { data: { draft: (await kept.json()).version, current: current.version ?? '' } })).status()).toBe(200)
  await context.close()
}
test.beforeAll(async () => {
  for (const id of ['clinic-workflow', 'clinic-workflow-draft']) await fhir('DELETE', `PlanDefinition/${id}`)
})
test.afterAll(({ browser }) => use(browser, usual))

type Role = Parameters<typeof login>[1]
async function person(browser: Browser, as?: Role) {
  const page = await (await browser.newContext()).newPage()
  await login(page, as)
  return page
}
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const field = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })
const step = (page: Page, name: string) => page.getByRole('region', { name, exact: true })
async function type(page: Page, name: string, value: string) {
  await field(page, name).fill(value)
  await field(page, name).blur()
}
async function begin(page: Page) {
  const [patient] = await save([{ name: [{ text: 'Workflow Sample' }] }])
  await page.goto(`/patients/${patient}`)
  await button(page, 'Start a visit').click()
  await expect(page.getByRole('heading', { name: 'Visit', exact: true, level: 1 })).toBeFocused()
  return { patient: patient!, visit: new URL(page.url()).pathname.split('/')[2]! }
}
async function finish(page: Page) {
  await button(page, 'Finish visit').click()
  await button(page, 'Finish now').click()
  await expect(page.getByText('Finished', { exact: true })).toBeVisible()
}
async function skip(page: Page, name: string, reason: string) {
  await button(page, `Skip ${name}`).click()
  await expect(field(page, 'Why is this step skipped?')).toBeFocused()
  await field(page, 'Why is this step skipped?').fill(reason)
  await button(page, 'Skip this step').click()
}

test('an administrator sets up "nurse, then doctor" on screen, and a nurse and a doctor work with it', async ({ page, browser }) => {
  await login(page)
  await page.getByRole('link', { name: 'Clinic setup' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Steps of a visit' }).click()
  await button(page, 'Nurse, then doctor').click()
  await accessible(page)
  // Only with the keyboard: a step of one's own, with a name in both languages.
  await button(page, 'Add a step').press('Enter')
  await expect(field(page, 'Name (English)')).toBeFocused()
  await page.keyboard.type('Decision')
  await page.keyboard.press('Tab')
  await page.keyboard.type('القرار')
  await expect(page.getByText('Choose what is recorded in: \u2068Decision\u2069.')).toBeVisible()
  const parts = page.getByRole('group', { name: 'What is recorded in it' })
  await parts.getByRole('checkbox', { name: 'Diagnoses' }).press('Space')
  await expect(page.getByText('Choose what is recorded in')).toBeHidden()
  await page.getByLabel('Who normally does it').selectOption('Doctor')
  await page.getByRole('group', { name: 'What must be done first' }).getByRole('checkbox', { name: 'Notes' }).press('Space')
  await page.getByRole('checkbox', { name: 'Require Decision' }).press('Space')
  await expect(page.getByRole('row', { name: '3. Decision' })).toContainText('It begins when this is done or skipped with a reason: \u2068Notes\u2069.')
  await accessible(page)
  await button(page, 'Switch on').click()
  await button(page, 'Switch on now').click()
  await expect(page.getByText('Screens that are open now change')).toBeVisible()

  const nurse = await person(browser, 'nurse')
  const { visit } = await begin(nurse)
  await expect(step(nurse, 'Vital signs')).toContainText('Who: Nurse')
  await expect(step(nurse, 'Vital signs')).toContainText('Needed')
  await expect(step(nurse, 'Notes')).toContainText('This comes after: Vital signs.')
  await expect(field(nurse, 'Note')).toHaveCount(0)
  await accessible(nurse)
  await type(nurse, 'Temperature', '37.0')
  await expect(step(nurse, 'Vital signs')).toContainText('Done')
  await expect(field(nurse, 'Note')).toBeVisible()

  const doctor = await person(browser, 'doctor')
  await doctor.goto(`/visits/${visit}`)
  await expect(step(doctor, 'Decision')).toContainText('This comes after: Notes.')
  await type(doctor, 'Note', 'Cough')
  await expect(field(doctor, 'Diagnosis')).toBeVisible()
  await button(doctor, 'Finish visit').click()
  await expect(doctor.getByText('Still needed: Decision.')).toBeVisible()
  await type(doctor, 'Diagnosis', 'Common cold')
  await expect(step(doctor, 'Decision')).toContainText('Done')
  await finish(doctor)
  await expect(step(doctor, 'Decision')).toContainText('Common cold')
  await accessible(doctor)
  expect((await fhir('GET', 'PlanDefinition/clinic-workflow')).action[0].action.map((a: any) => a.title)).toHaveLength(3)
})

test('one step for everything, and a visit that is running keeps the steps it started with', async ({ page, browser }) => {
  await use(browser, nurseThenDoctor)
  await login(page, 'nurse')
  const { visit } = await begin(page)
  await expect(step(page, 'Examination')).toContainText('This comes after: Vital signs.')

  await use(browser, oneStep)
  await page.reload()
  await expect(step(page, 'Examination')).toContainText('This comes after: Vital signs.')
  await expect(step(page, 'Everything')).toHaveCount(0)
  await type(page, 'Pulse', '80')
  await type(page, 'Note', 'Fine')
  await finish(page)
  await page.reload()
  await expect(step(page, 'Examination')).toContainText('Fine')

  const second = await begin(page)
  expect(second.visit).not.toBe(visit)
  const all = step(page, 'Everything')
  await expect(all.getByRole('textbox', { name: 'Pulse' })).toBeVisible()
  await expect(all.getByRole('textbox', { name: 'Note' })).toBeVisible()
  await accessible(page)
  await type(page, 'Diagnosis', 'Healthy')
  await expect(all.getByText('Saved', { exact: true })).toBeVisible()
  await finish(page)
  await expect(all).toContainText('Healthy')
  await accessible(page)
})

test('a required step can be skipped only with a reason, which stays', async ({ page, browser }) => {
  await use(browser, nurseThenDoctor)
  await login(page, 'doctor')
  const { visit } = await begin(page)
  await button(page, 'Finish visit').click()
  await expect(page.getByText('Still needed: Vital signs.')).toBeVisible()

  // The server refuses too, whatever a screen sends.
  const now = await (await page.request.get(`/api/visits/${visit}`)).json()
  const post = async (what: string, data: object) => (await page.request.post(`/api/visits/${visit}/${what}`, { data: { version: now.version, ...data } })).status()
  expect(await post('finish', {})).toBe(422)
  expect(await post('skip', { step: 'nurse', reason: ' ' })).toBe(422)
  expect((await page.request.put(`/api/visits/${visit}/parts/${crypto.randomUUID()}`, { data: { kind: 'note', text: 'Too early' } })).status()).toBe(422)

  await button(page, 'Skip Vital signs').click()
  await button(page, 'Skip this step').click()
  await expect(page.getByText('Write a reason.')).toBeVisible()
  await accessible(page)
  await button(page, 'Go back').click()
  await expect(button(page, 'Skip Vital signs')).toBeFocused()

  // The answer gets lost, and trying again records it once.
  await page.route('**/skip', async (route) => { await route.fetch(); await route.abort() })
  await skip(page, 'Vital signs', 'The patient did not want it')
  await expect(page.getByRole('alert').filter({ hasText: 'no connection' })).toBeVisible()
  await page.unrouteAll()
  await button(page, 'Skip this step').click()
  await expect(step(page, 'Vital signs')).toContainText('Skipped because: The patient did not want it')
  await expect(step(page, 'Vital signs')).toContainText('Doctor')
  await type(page, 'Note', 'Talked only')
  await expect(step(page, 'Examination').getByText('Saved', { exact: true })).toBeVisible()
  await finish(page)
  await page.reload()
  await expect(step(page, 'Vital signs')).toContainText('Skipped because: The patient did not want it')
  await accessible(page)
  const record = await fhir('GET', `Encounter/${visit}`)
  const skipped = record.extension.filter((e: any) => e.url.endsWith('clinic-skipped-step'))
  expect(skipped).toHaveLength(1)
  expect(Object.fromEntries(skipped[0].extension.map((e: any) => [e.url, e.valueString]))).toMatchObject({ step: 'nurse', reason: 'The patient did not want it', role: 'doctor', part: 'vitals' })
  expect(record.status).toBe('finished')
})

test('two colleagues in one visit: neither overwrites the other, and both see what happened', async ({ browser }) => {
  await use(browser, nurseThenDoctor)
  const nurse = await person(browser, 'nurse')
  const doctor = await person(browser, 'doctor')
  const { visit } = await begin(nurse)
  await doctor.goto(`/visits/${visit}`)
  await expect(step(doctor, 'Examination')).toContainText('This comes after')
  await type(nurse, 'Temperature', '38.5')
  await expect(step(nurse, 'Vital signs')).toContainText('Done')

  // The doctor wants to skip what the nurse has just done: nothing is skipped, and it says so.
  await skip(doctor, 'Vital signs', 'No time')
  await expect(field(doctor, 'Temperature')).toHaveValue('38.5')
  await expect(step(doctor, 'Vital signs')).toContainText('Done')
  await expect(doctor.getByText('Someone else added, changed or removed: Temperature.')).toBeVisible()
  await expect(field(doctor, 'Note')).toBeVisible()
  expect((await (await doctor.request.get(`/api/visits/${visit}`)).json()).skipped).toEqual([])

  // Both skip the same step at the same moment: the first reason stays, and the second person sees it.
  const next = await begin(nurse)
  await doctor.goto(`/visits/${next.visit}`)
  await expect(button(doctor, 'Skip Vital signs')).toBeVisible()
  let arrived = false
  await doctor.route('**/skip', async (route) => {
    if (!arrived) await skip(nurse, 'Vital signs', 'The nurse was first')
    arrived = true
    await expect(step(nurse, 'Vital signs')).toContainText('The nurse was first')
    await route.continue()
  })
  await skip(doctor, 'Vital signs', 'The doctor was second')
  await expect(doctor.getByRole('alert').filter({ hasText: 'Someone else changed this' })).toBeVisible()
  await expect(field(doctor, 'Why is this step skipped?')).toHaveValue('The doctor was second')
  await button(doctor, 'Skip this step').click()
  await expect(step(doctor, 'Vital signs')).toContainText('The nurse was first')
  await expect(doctor.getByText('The doctor was second')).toHaveCount(0)

  // Someone who asks to finish is first shown what a colleague skipped.
  const third = await begin(nurse)
  await type(nurse, 'Pulse', '70')
  await expect(step(nurse, 'Vital signs')).toContainText('Done')
  await button(nurse, 'Finish visit').click()
  const { version } = await (await doctor.request.get(`/api/visits/${third.visit}`)).json()
  expect((await doctor.request.post(`/api/visits/${third.visit}/skip`, { data: { step: 'doctor', reason: 'Sent home', version } })).status()).toBe(200)
  await button(nurse, 'Finish now').click()
  await expect(nurse.getByText('Someone else added, changed or removed: Examination.')).toBeVisible()
  await expect(step(nurse, 'Examination')).toContainText('Sent home')
  await button(nurse, 'Finish now').click()
  await expect(nurse.getByText('Finished', { exact: true })).toBeVisible()
  await expect(step(nurse, 'Examination')).toContainText('Sent home')
})

test('a visit whose own steps can’t be read says so, shows everything recorded, and can be finished', async ({ page, browser }) => {
  await use(browser, nurseThenDoctor)
  await login(page, 'doctor')
  const { visit } = await begin(page)
  await skip(page, 'Vital signs', 'No thermometer')
  await expect(field(page, 'Note')).toBeVisible()
  await type(page, 'Note', 'Still here')
  await expect(step(page, 'Examination').getByText('Saved', { exact: true })).toBeVisible()
  const record = await fhir('GET', `Encounter/${visit}`)
  record.extension.find((e: any) => e.url.endsWith('clinic-visit-workflow')).extension.find((e: any) => e.url === 'version').valueString = '99999'
  await fhir('PUT', `Encounter/${visit}`, record)
  await page.reload()
  await expect(page.getByText('can’t be read, so the usual ones are shown')).toBeVisible()
  await expect(step(page, 'Skipped steps')).toContainText('No thermometer')
  await expect(field(page, 'Note')).toHaveValue('Still here')
  await accessible(page)
  await finish(page)
  await expect(step(page, 'Skipped steps')).toContainText('No thermometer')
  await expect(step(page, 'Notes')).toContainText('Still here')
})

test('someone without permission can neither change the steps nor skip one', async ({ page, browser }) => {
  await use(browser, nurseThenDoctor)
  await login(page, 'nurse')
  const { visit } = await begin(page)
  await expect(page.getByRole('link', { name: 'Clinic setup' })).toHaveCount(0)
  const draft = await page.request.put('/api/setup/workflow/draft', { data: { setup: oneStep, version: '' } })
  expect([403, 409]).toContain(draft.status())
  const { draft: kept } = await (await page.request.get('/api/setup/workflow')).json()
  expect((await page.request.put('/api/setup/workflow/draft', { data: { setup: oneStep, version: kept.version } })).status()).toBe(403)

  await login(page, 'reader')
  await page.goto(`/visits/${visit}`)
  await skip(page, 'Vital signs', 'I only look')
  await expect(page.getByRole('alert')).toContainText('You are not allowed to do this')
  await expect(field(page, 'Why is this step skipped?')).toHaveValue('I only look')
  expect((await fhir('GET', `Encounter/${visit}`)).extension).toHaveLength(1)
  page.on('dialog', (d) => d.accept()) // it asks, because the reason is not saved
  await login(page, 'nobody')
  await page.goto(`/visits/${visit}`)
  await expect(page.getByRole('alert')).toContainText('You are not allowed to do this')
  await expect(page.getByText('Vital signs')).toHaveCount(0)
})

test('kinds of visit are chosen at the start, on a phone from right to left', async ({ page, browser }) => {
  await login(page)
  await page.goto('/setup/workflow')
  await button(page, 'First visit and follow-up').click()
  // A second one of the same kind without a name would not be told apart, so it is refused.
  await button(page, 'Add a kind of visit').click()
  await expect(page.getByText('Every kind of visit that is shown needs a name')).toBeVisible()
  await button(page, 'Save draft').click()
  await expect(page.getByRole('alert')).toContainText('Something needs to be corrected')
  await button(page, 'Remove New kind of visit').click()
  await button(page, 'Switch on').click()
  await button(page, 'Switch on now').click()
  await expect(page.getByText('Screens that are open now change')).toBeVisible()

  const desk = await person(browser, 'staff')
  const [patient] = await save([{ name: [{ text: 'ليلى مثال' }] }])
  await desk.setViewportSize({ width: 360, height: 740 })
  await desk.getByLabel('Language').selectOption('ar')
  await desk.goto(`/patients/${patient}`)
  await desk.getByLabel('نوع الزيارة').selectOption('متابعة')
  await accessible(desk)
  expect(await desk.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await button(desk, 'ابدأ زيارة').click()
  await expect(desk.getByText('متابعة')).toBeVisible()
  await expect(field(desk, 'ملاحظة')).toBeVisible()
  await accessible(desk)
  expect(await desk.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)

  // A kind that was taken out meanwhile is not started, and the choice becomes the new one.
  await desk.goto(`/patients/${patient}`)
  await expect(desk.getByLabel('نوع الزيارة')).toBeVisible()
  await use(browser, oneStep)
  await button(desk, 'ابدأ زيارة').click()
  await expect(desk.getByRole('alert')).toBeVisible()
  await expect(desk.getByLabel('نوع الزيارة')).toBeHidden()
  await button(desk, 'ابدأ زيارة').click()
  await expect(step(desk, 'Everything')).toBeVisible() // it has only an English name
})
