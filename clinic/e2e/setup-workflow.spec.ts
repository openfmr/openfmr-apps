import { expect, test, type Browser, type Page } from '@playwright/test'
import { accessible, engine, login, save } from './help'

// These change the steps of a visit for everybody, so they run after the other files, one by one.
test.describe.configure({ mode: 'serial' })

const usual = { types: [{ id: 'visit', steps: ['vitals', 'notes', 'diagnoses', 'prescriptions'].map((part) => ({ id: part, parts: [part] })) }] }
const usualForm = { vitals: ['temperature', 'pulse', 'breathing', 'oxygen', 'weight', 'height', 'bloodPressure'].map((id) => ({ id })), fields: [] }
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
/** Switches a setup on, as an administrator would. */
async function use(browser: Browser, setup: object, name = 'workflow') {
  const context = await browser.newContext()
  const { request } = context
  expect((await request.post('/api/login/practice')).status()).toBe(204)
  const { current, draft } = await (await request.get(`/api/setup/${name}`)).json()
  const kept = await request.put(`/api/setup/${name}/draft`, { data: { setup, version: draft.version ?? '' } })
  expect(kept.status()).toBe(200)
  expect((await request.post(`/api/setup/${name}/use`, { data: { draft: (await kept.json()).version, current: current.version ?? '' } })).status()).toBe(200)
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
async function typeIn(page: Page, of: string, name: string, value: string) {
  const box = step(page, of).getByRole('textbox', { name, exact: true })
  await box.fill(value)
  await box.blur()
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
  await expect(page.getByRole('heading', { name: 'Start from a ready-made one' })).toBeVisible()
  await button(page, 'Nurse, then doctor').click()
  await accessible(page)
  // Only with the keyboard: a step of one's own, with a name in both languages.
  await button(page, 'Add a step').press('Enter')
  await expect(field(page, 'Name (English)')).toBeFocused()
  await page.keyboard.type('Decision')
  await page.keyboard.press('Tab')
  await page.keyboard.type('القرار')
  const parts = page.getByRole('group', { name: 'What is recorded in it' })
  await expect(parts.getByRole('checkbox', { name: 'Notes' })).toBeDisabled() // the last one stays
  await expect(parts.getByRole('checkbox', { name: 'Vital signs' })).toBeDisabled() // another step has them
  await parts.getByRole('checkbox', { name: 'Diagnoses' }).press('Space')
  await parts.getByRole('checkbox', { name: 'Notes' }).press('Space')
  await page.getByLabel('Who normally does it').selectOption('Doctor')
  await page.getByRole('group', { name: 'What must be done first' }).getByRole('checkbox', { name: 'Examination' }).press('Space')
  await page.getByRole('checkbox', { name: 'Require Decision' }).press('Space')
  await expect(page.getByRole('row', { name: '4. Decision' })).toContainText('It begins when this is done or skipped with a reason: \u2068Examination\u2069.')
  await accessible(page)
  await button(page, 'Switch on').click()
  await button(page, 'Switch on now').click()
  await expect(page.getByText('Screens that are open now change')).toBeVisible()

  const nurse = await person(browser, 'nurse')
  const { visit } = await begin(nurse)
  await expect(step(nurse, 'Vital signs')).toContainText('Who: Nurse')
  await expect(step(nurse, 'Vital signs')).toContainText('Needed')
  await expect(step(nurse, 'Examination')).toContainText('This comes after: Vital signs.')
  await expect(field(nurse, 'Note')).toHaveCount(1) // only the nurse's own
  await accessible(nurse)
  await typeIn(nurse, 'Nurse’s note', 'Note', 'Looks tired')
  await type(nurse, 'Temperature', '37.0')
  await expect(step(nurse, 'Vital signs')).toContainText('Done')
  await expect(field(nurse, 'Note')).toHaveCount(2)

  const doctor = await person(browser, 'doctor')
  await doctor.goto(`/visits/${visit}`)
  await expect(step(doctor, 'Nurse’s note').getByRole('textbox', { name: 'Note' })).toHaveValue('Looks tired')
  await expect(step(doctor, 'Examination').getByRole('textbox', { name: 'Note' })).toHaveValue('')
  await expect(step(doctor, 'Decision')).toContainText('This comes after: Examination.')
  await typeIn(doctor, 'Examination', 'Note', 'Cough')
  await typeIn(doctor, 'Examination', 'Diagnosis', 'Maybe a cold')
  await expect(step(doctor, 'Decision').getByRole('textbox', { name: 'Diagnosis' })).toBeVisible()
  await button(doctor, 'Finish visit').click()
  await expect(doctor.getByText('Still needed: Decision.')).toBeVisible()
  await typeIn(doctor, 'Decision', 'Diagnosis', 'Common cold')
  // A correction stays in the step of what it corrects.
  await typeIn(doctor, 'Nurse’s note', 'Note', 'Looks very tired')
  await finish(doctor)
  await doctor.reload()
  for (const [name, own, others] of [['Nurse’s note', 'Looks very tired', 'Cough'], ['Examination', 'Maybe a cold', 'Common cold'], ['Decision', 'Common cold', 'Maybe a cold']] as const) {
    await expect(step(doctor, name)).toContainText(own)
    await expect(step(doctor, name)).not.toContainText(others)
  }
  await accessible(doctor)
  expect((await fhir('GET', 'PlanDefinition/clinic-workflow')).action[0].action.map((a: any) => a.title)).toEqual(['vitals', 'Nurse’s note', 'Examination', 'Decision'])
})

test('the editor forgets nothing when a step is hidden or moved and comes back, and says when nobody could tell two steps apart', async ({ page }) => {
  await login(page)
  await page.goto('/setup/workflow')
  await button(page, 'Nurse, then doctor').click()
  const last = page.getByRole('row', { name: '3. Examination' })
  const waits = 'It begins when this is done or skipped with a reason: \u2068Vital signs\u2069.'
  await expect(last).toContainText(waits)
  const shown = page.getByRole('checkbox', { name: 'Show Vital signs' })
  await shown.uncheck()
  await expect(page.getByText('Can’t be recorded in this kind of visit: Vital signs.')).toBeVisible()
  await expect(page.getByRole('row', { name: '2. Examination' })).not.toContainText('It begins when')
  await shown.check()
  await expect(page.getByRole('checkbox', { name: 'Require Vital signs' })).toBeChecked()
  await expect(last).toContainText(waits)
  for (const way of ['up', 'up', 'down', 'down']) await button(page, `Move Examination ${way}`).click()
  await expect(last).toContainText(waits)

  await button(page, 'Add a step').click()
  await field(page, 'Name (English)').fill('examination')
  await expect(page.getByText('Give the steps different names in every language')).toBeVisible()
  await accessible(page)
  await button(page, 'Save draft').click()
  await expect(page.getByRole('alert')).toContainText('Something needs to be corrected')
  await field(page, 'Name (English)').fill('Farewell')
  await expect(page.getByText('Give the steps different names in every language')).toBeHidden()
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

  // A reason that is typed and not saved is not lost by finishing.
  await button(page, 'Skip Vital signs').click()
  await field(page, 'Why is this step skipped?').fill('Not yet decided')
  await button(page, 'Finish visit').click()
  await expect(page.getByRole('alert').filter({ hasText: 'reason for skipping Vital signs' })).toBeVisible()
  await expect(field(page, 'Why is this step skipped?')).toHaveValue('Not yet decided')
  await button(page, 'Go back').click()

  // The answer gets lost, and trying again records it once.
  await page.route('**/skip', async (route) => { await route.fetch(); await route.abort() })
  await skip(page, 'Vital signs', 'The patient did not want it')
  await expect(page.getByRole('alert').filter({ hasText: 'no connection' })).toBeVisible()
  await page.unrouteAll()
  await button(page, 'Skip this step').click()
  await expect(step(page, 'Vital signs')).toContainText('Skipped because: The patient did not want it')
  await expect(step(page, 'Vital signs')).toContainText('Doctor')
  await expect(page.getByText('Someone else added, changed or removed')).toHaveCount(0) // it was no colleague
  await type(page, 'Note', 'Talked only')
  await expect(step(page, 'Examination').getByText('Saved', { exact: true })).toBeVisible()
  await finish(page)
  await page.reload()
  await expect(step(page, 'Vital signs')).toContainText('Skipped because: The patient did not want it')
  await accessible(page)
  const record = await fhir('GET', `Encounter/${visit}`)
  const skipped = record.extension.filter((e: any) => e.url.endsWith('clinic-skipped-step'))
  expect(skipped).toHaveLength(1)
  expect(Object.fromEntries(skipped[0].extension.map((e: any) => [e.url, e.valueString ?? e.valueCode]))).toMatchObject({ step: 'nurse', reason: 'The patient did not want it', role: 'doctor', part: 'vitals' })
  expect(record.status).toBe('finished')
})

test('a step also waits for the vital signs that the clinic requires, and the visit for its own questions', async ({ page, browser }) => {
  const vital = (id: string, required = false) => ({ id, ...(required && { required }) })
  const question = { id: '3d2f6c1e-9a47-4a0b-8f35-52c1d0e7a964', kind: 'yesNo', label: { en: 'Came alone?', ar: 'هل جاء وحده؟' }, required: true }
  await use(browser, nurseThenDoctor)
  await use(browser, { vitals: [vital('temperature'), vital('pulse', true)], fields: [question] }, 'visit-form')
  await login(page, 'doctor')
  const { visit } = await begin(page)
  await type(page, 'Temperature', '37.0')
  await expect(step(page, 'Vital signs').getByText('Saved', { exact: true })).toBeVisible()
  await expect(step(page, 'Examination')).toContainText('This comes after: Vital signs.')
  await type(page, 'Pulse', '80')
  await expect(step(page, 'Vital signs')).toContainText('Done')
  await type(page, 'Note', 'Fine')
  await button(page, 'Finish visit').click()
  await expect(page.getByText('Still needed: Came alone?.')).toBeVisible()
  const { version } = await (await page.request.get(`/api/visits/${visit}`)).json()
  const refused = await page.request.post(`/api/visits/${visit}/finish`, { data: { version } })
  expect(refused.status()).toBe(422)
  expect((await refused.json()).fields).toEqual([{ name: question.id, code: 'invalid' }])
  await page.getByRole('radio', { name: 'Yes' }).check()
  await button(page, 'Finish visit').click()
  await expect(button(page, 'Finish now')).toBeVisible()

  // Now the clinic requires more. The server refuses, and the open screen asks for it.
  await use(browser, { vitals: [vital('temperature'), vital('pulse', true), vital('weight', true)], fields: [] }, 'visit-form')
  await button(page, 'Finish now').click()
  await expect(page.getByText('Still needed: Weight.')).toBeVisible()
  await accessible(page)
  await type(page, 'Weight', '70')
  await finish(page)
  await expect(page.getByText('Came alone?')).toBeVisible()

  // Without any vital sign, their step is not there and keeps nobody waiting.
  await use(browser, { vitals: [], fields: [] }, 'visit-form')
  await begin(page)
  await expect(field(page, 'Note')).toBeVisible()
  await expect(step(page, 'Vital signs')).toHaveCount(0)
  await finish(page)
  await use(browser, usualForm, 'visit-form')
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
  record.extension.find((e: any) => e.url.endsWith('clinic-visit-workflow')).extension.find((e: any) => e.url === 'copy').valueString = '{}'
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

  const desk = await person(browser, 'nurse')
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
