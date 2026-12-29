import { expect, test, type Browser, type Page } from '@playwright/test'
import { accessible, engine, login, save } from './help'

// These change the forms for everybody, so they run after the other files, one by one. Each
// puts the usual ones back.

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const field = (page: Page, name: string | RegExp) => page.getByRole('textbox', typeof name === 'string' ? { name, exact: true } : { name })
const heading = (page: Page, name: string) => page.getByRole('heading', { level: 1, name, exact: true })
const fact = (page: Page, name: string) => page.locator('dl.facts > div').filter({ has: page.getByText(name, { exact: true }) }).locator('dd')

async function open(page: Page, form: 'Patient form' | 'Visit form') {
  await page.getByRole('link', { name: 'Clinic setup' }).click()
  await page.getByRole('main').getByRole('link', { name: form }).click()
  await expect(heading(page, form)).toBeFocused()
  await expect(button(page, 'Add field')).toBeVisible()
}
async function switchOn(page: Page) {
  await button(page, 'Switch on').click()
  await button(page, 'Switch on now').click()
  await expect(page.getByText('Screens that are open now change when they are opened again.')).toBeVisible()
}

/** Asks the engine itself. */
async function ask(path: string, init: RequestInit = {}) {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  return fetch(`${engine}/demo/fhir/${path}`, { ...init, headers: { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' } })
}
const found = async (path: string): Promise<any[]> => ((await (await ask(path)).json()).entry ?? []).map((e: any) => e.resource)

/** Switches a setup on without the screen. */
async function use(page: Page, name: string, setup: object) {
  const address = `/api/setup/${name}`
  const { draft, current } = await (await page.request.get(address)).json()
  const kept = await page.request.put(`${address}/draft`, { data: { setup, version: draft.version ?? '' } })
  expect(kept.status()).toBe(200)
  expect((await page.request.post(`${address}/use`, { data: { draft: (await kept.json()).version, current: current.version ?? '' } })).ok()).toBe(true)
}
const usualFields = ['givenName', 'familyName', 'birthDate', 'gender', 'phone', 'address'].map((id) => ({ id }))
const villageId = 'aaaaaaaa-0000-4000-8000-000000000001'
const village = { id: villageId, kind: 'text', label: { en: 'Village' } }

const vitals = ['temperature', 'pulse', 'breathing', 'oxygen', 'bloodPressure', 'weight', 'height'].map((id) => ({ id }))
async function usual({ browser }: { browser: Browser }) {
  const page = await (await browser.newContext()).newPage()
  await login(page)
  await use(page, 'patient-form', { fields: usualFields })
  await use(page, 'visit-form', { vitals, fields: [] })
  await page.context().close()
}
test.beforeAll(usual)
test.afterEach(usual)

test('an administrator adds a required choice, a receptionist fills it in, and the answer outlives the field', async ({ page, browser }) => {
  await login(page)
  await open(page, 'Patient form')
  await page.getByRole('combobox', { name: 'Kind of the new field' }).selectOption('Choice')
  await button(page, 'Add field').click()
  await expect(field(page, 'Question (English)')).toBeFocused()
  await page.keyboard.type('How did you hear of us?')
  await field(page, 'Question (العربية)').fill('كيف عرفت بنا؟')
  await field(page, 'Choice 1 (English)').fill('From a friend')
  await expect(page.getByText('Not finished')).toBeVisible()
  // The server refuses what isn't finished, and nothing is lost.
  await button(page, 'Save draft').click()
  await expect(page.getByRole('alert')).toContainText('needs to be corrected')
  await field(page, 'Choice 2 (English)').fill('Radio')
  await button(page, 'Add choice').click()
  await expect(field(page, 'Choice 3 (English)')).toBeFocused()
  await page.keyboard.type('Poster')
  await expect(page.getByText('Not finished')).toHaveCount(0)
  await button(page, 'Move choice 3 up').click()
  await expect(button(page, 'Move choice 2 up')).toBeFocused()
  await expect(field(page, 'Choice 2 (English)')).toHaveValue('Poster')
  await accessible(page)
  await button(page, 'Done').click()
  await expect(button(page, 'Change How did you hear of us?')).toBeFocused()
  await page.getByRole('checkbox', { name: 'Require How did you hear of us?' }).check()
  await expect(page.getByRole('radiogroup', { name: /How did you hear of us/ }).getByRole('radio')).toHaveCount(3) // in the preview
  await switchOn(page)

  const desk = await (await browser.newContext()).newPage()
  await login(desk, 'staff')
  await desk.getByRole('link', { name: 'New patient' }).click()
  await field(desk, 'Given name').fill('Orlin')
  await button(desk, 'Save').click()
  const choice = desk.getByRole('radiogroup', { name: /How did you hear of us/ })
  await expect(choice.getByRole('radio').first()).toBeFocused()
  await expect(choice).toHaveAttribute('aria-invalid', 'true')
  await accessible(desk)
  await choice.getByRole('radio', { name: 'Poster' }).check()
  await button(desk, 'Save').click()
  await expect(heading(desk, 'Orlin')).toBeVisible()
  await expect(fact(desk, 'How did you hear of us?')).toHaveText('Poster')

  // The engine has it with its question, and the version of the form.
  const patient = new URL(desk.url()).pathname.split('/').pop()!
  const [answers, ...more] = await found(`QuestionnaireResponse?patient=${patient}`)
  expect(more).toEqual([])
  const form = await (await ask('Questionnaire/clinic-patient-form')).json()
  expect(answers.questionnaire).toBe(`https://openfmr.com/fhir/clinic-patient-form|${form.version}`)
  expect(answers.item[0]).toMatchObject({ linkId: form.item[0].linkId, text: 'How did you hear of us?', answer: [{ valueCoding: { display: 'Poster' } }] })

  // The field goes, the answer stays.
  await button(page, 'Change How did you hear of us?').click()
  await button(page, 'Remove field').click()
  await expect(page.getByRole('combobox', { name: 'Kind of the new field' })).toBeFocused()
  await switchOn(page)
  await desk.reload()
  await expect(fact(desk, 'How did you hear of us?')).toHaveText('Poster')
  await desk.getByRole('link', { name: 'Change details' }).click()
  await expect(field(desk, 'Given name')).toHaveValue('Orlin')
  await expect(desk.getByRole('radiogroup', { name: /How did you hear/ })).toHaveCount(0)
  await field(desk, 'Given name').fill('Orlin Two')
  await button(desk, 'Save').click()
  await expect(heading(desk, 'Orlin Two')).toBeVisible()
  await expect(fact(desk, 'How did you hear of us?')).toHaveText('Poster')
})

test('fields of the app get the clinic’s own name in each language', async ({ page }) => {
  await login(page)
  await open(page, 'Patient form')
  await button(page, 'Change Phone').click()
  await field(page, 'Name (English)').fill('Mobile')
  await button(page, 'Done').click()
  await expect(button(page, 'Change Mobile')).toBeFocused()
  await switchOn(page)
  await page.getByRole('link', { name: 'Patients' }).first().click()
  await page.getByRole('link', { name: 'New patient' }).click()
  await expect(field(page, 'Mobile')).toBeVisible()
  await expect(field(page, 'Phone')).toHaveCount(0)
})

test('if only the answers can’t be saved, it says so, and saving again makes no second patient', async ({ page }) => {
  await login(page)
  await use(page, 'patient-form', { fields: [...usualFields, village] })
  await page.goto('/patients/new')
  await field(page, 'Given name').fill('Pavika')
  await field(page, 'Village').fill('Hill')
  // The patient is really saved. The answers are kept from the server, as if the engine failed in between.
  let failed = false
  await page.route('**/api/patients/*', async (route) => {
    if (failed || route.request().method() !== 'PUT') return route.continue()
    failed = true
    const saved = await (await route.fetch({ postData: { ...route.request().postDataJSON(), answers: {} } })).json()
    await route.fulfill({ json: { ...saved, answersProblem: 'engine_unreachable' } })
  })
  await button(page, 'Save').click()
  await expect(page.getByText(/The patient is saved.*Village/)).toBeVisible()
  await expect(field(page, 'Village')).toHaveValue('Hill')
  await accessible(page)
  await button(page, 'Save').click()
  await expect(heading(page, 'Pavika')).toBeVisible()
  await expect(fact(page, 'Village')).toHaveText('Hill')
  const id = new URL(page.url()).pathname.split('/').pop()
  expect((await found('Patient?name=Pavika')).map((p) => p.id)).toEqual([id])
  expect(await found(`QuestionnaireResponse?patient=${id}`)).toHaveLength(1)
})

test('two people answer at the same time: other answers both stay, the same one is asked about', async ({ page, browser }) => {
  await login(page)
  const other = { id: 'aaaaaaaa-0000-4000-8000-000000000002', kind: 'number', label: { en: 'Children' } }
  await use(page, 'patient-form', { fields: [...usualFields, village, other] })
  const [id] = await save([{ name: [{ text: 'Quendo' }] }])
  const colleague = await (await browser.newContext()).newPage()
  await login(colleague, 'staff')
  for (const p of [page, colleague]) {
    await p.goto(`/patients/${id}/edit`)
    await expect(field(p, 'Village')).toBeVisible()
  }
  await field(page, 'Village').fill('Hill')
  await button(page, 'Save').click()
  await expect(fact(page, 'Village')).toHaveText('Hill')
  await field(colleague, 'Children').fill('٣')
  await button(colleague, 'Save').click()
  await expect(fact(colleague, 'Children')).toHaveText('3')
  await expect(fact(colleague, 'Village')).toHaveText('Hill')

  await page.goto(`/patients/${id}/edit`)
  await colleague.goto(`/patients/${id}/edit`)
  await field(page, 'Village').fill('Lake')
  await field(colleague, 'Village').fill('Sea')
  await button(page, 'Save').click()
  await expect(fact(page, 'Village')).toHaveText('Lake')
  await button(colleague, 'Save').click()
  await expect(colleague.getByRole('alert').first()).toBeFocused()
  await expect(colleague.getByRole('row', { name: /Village/ })).toContainText('Lake')
  await expect(field(colleague, 'Village')).toHaveValue('Sea')
  await button(colleague, 'Save').click()
  await expect(fact(colleague, 'Village')).toHaveText('Sea')
})

test('if the clinic changes the form while somebody types, the new one appears and nothing is lost', async ({ page, browser }) => {
  await login(page)
  const desk = await (await browser.newContext()).newPage()
  await login(desk, 'staff')
  await desk.getByRole('link', { name: 'New patient' }).click()
  await field(desk, 'Given name').fill('Rosmel')
  await use(page, 'patient-form', { fields: [...usualFields, { ...village, required: true }] })
  await button(desk, 'Save').click()
  await expect(desk.getByText(/changed this form/)).toBeVisible()
  await expect(field(desk, 'Given name')).toHaveValue('Rosmel')
  await field(desk, /Village/).fill('Hill')
  await button(desk, 'Save').click()
  await expect(heading(desk, 'Rosmel')).toBeVisible()
  await expect(fact(desk, 'Village')).toHaveText('Hill')
})

test('a clinic chooses the vital signs and asks its own question in a visit', async ({ page, browser }) => {
  await login(page)
  await open(page, 'Visit form')
  await page.getByRole('checkbox', { name: 'Show Height' }).uncheck()
  await page.getByRole('checkbox', { name: 'Require Weight' }).check()
  await page.getByRole('combobox', { name: 'Unit of Weight' }).selectOption('[lb_av]')
  await button(page, 'Move Weight up').focus()
  for (let i = 0; i < 5; i++) await page.keyboard.press('Enter')
  await expect(button(page, 'Move Weight down')).toBeFocused()
  await page.getByRole('combobox', { name: 'Kind of the new field' }).selectOption('Yes or no')
  await button(page, 'Add field').click()
  await page.keyboard.type('Came alone?')
  await page.getByRole('checkbox', { name: 'Require Came alone?' }).check()
  await accessible(page)
  await switchOn(page)

  const [id] = await save([{ name: [{ text: 'Sunniva' }] }])
  const nurse = await (await browser.newContext()).newPage()
  await login(nurse, 'nurse')
  await nurse.goto(`/patients/${id}`)
  await button(nurse, 'Start a visit').click()
  const vitals = nurse.getByRole('table', { name: 'Vital signs' })
  await expect(vitals.getByRole('row').nth(1)).toContainText('Weight')
  await expect(vitals.getByRole('combobox', { name: /Weight/ })).toHaveValue('[lb_av]')
  await expect(vitals.getByRole('textbox', { name: 'Height' })).toHaveCount(0)
  await button(nurse, 'Finish visit').click()
  await expect(nurse.getByRole('alert')).toContainText('Weight and Came alone?')
  await vitals.getByRole('textbox', { name: 'Weight' }).fill('150')
  await vitals.getByRole('textbox', { name: 'Weight' }).blur()
  const question = nurse.getByRole('radiogroup', { name: /Came alone/ })
  await question.getByRole('radio', { name: 'No' }).check()
  await expect(nurse.locator('.form').getByText('Saved', { exact: true })).toBeVisible()
  await accessible(nurse)
  await button(nurse, 'Finish visit').click()
  await button(nurse, 'Finish now').click()
  await expect(nurse.getByText('Finished', { exact: true })).toBeVisible()
  await expect(fact(nurse, 'Came alone?')).toHaveText('No')
  await expect(question).toHaveCount(0)

  // The answer belongs to the visit and to the patient, and outlives the field.
  const visit = new URL(nurse.url()).pathname.split('/').pop()
  const [answers] = await found(`QuestionnaireResponse?patient=${id}`)
  expect(answers).toMatchObject({ encounter: { reference: `Encounter/${visit}` }, item: [{ answer: [{ valueBoolean: false }] }] })
  await use(page, 'visit-form', { vitals: [], fields: [] })
  await nurse.reload()
  await expect(fact(nurse, 'Came alone?')).toHaveText('No')
})

test('an answer in a visit waits when it can’t be saved', async ({ page }) => {
  await login(page)
  await use(page, 'visit-form', { vitals: [], fields: [village] })
  const [id] = await save([{ name: [{ text: 'Tamsoor' }] }])
  await page.goto(`/patients/${id}`)
  await button(page, 'Start a visit').click()
  await expect(field(page, 'Village')).toBeVisible()
  await page.route('**/api/visits/*/answers', (route) => (route.request().method() === 'PUT' ? route.abort() : route.continue()))
  await field(page, 'Village').fill('Hill')
  await field(page, 'Village').blur()
  await expect(page.getByText('There is no connection.')).toBeVisible()
  // It waits also while another page is open.
  await page.getByRole('link', { name: 'Tamsoor' }).click()
  await expect(page.getByText('Not saved', { exact: true })).toBeVisible()
  await page.goBack()
  await expect(field(page, 'Village')).toHaveValue('Hill')
  await page.unroute('**/api/visits/*/answers')
  await button(page, 'Finish visit').click()
  await expect(button(page, 'Finish now')).toBeVisible()
  await expect(page.locator('.form').getByText('Saved', { exact: true })).toBeVisible()
})

test('someone without the right can’t change the visit form, and one who only reads can’t answer', async ({ page }) => {
  await login(page)
  await use(page, 'visit-form', { vitals: [], fields: [village] })
  const [id] = await save([{ name: [{ text: 'Umbrel' }] }])
  await page.goto(`/patients/${id}`)
  await button(page, 'Start a visit').click()
  await expect(field(page, 'Village')).toBeVisible()
  const visit = new URL(page.url()).pathname.split('/').pop()
  await login(page, 'staff')
  const { draft } = await (await page.request.get('/api/setup/visit-form')).json()
  expect((await page.request.put('/api/setup/visit-form/draft', { data: { setup: { vitals: [], fields: [] }, version: draft.version ?? '' } })).status()).toBe(403)
  await login(page, 'reader')
  const now = await (await page.request.get('/api/setup')).json()
  const answer = await page.request.put(`/api/visits/${visit}/answers`, { data: { form: now['visit-form'].version, read: {}, answers: { [villageId]: 'Hill' }, tried: [] } })
  expect(answer.status()).toBe(403)
  expect(await found(`QuestionnaireResponse?patient=${id}`)).toEqual([])
  await login(page, 'nobody')
  expect((await page.request.get(`/api/visits/${visit}/answers`)).status()).toBe(403)
})

test('the editor works on a phone and from right to left', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 })
  await login(page)
  await use(page, 'patient-form', { fields: [...usualFields, { id: villageId, kind: 'choice', label: { en: 'Village', ar: 'القرية' }, options: [1, 2].map((n) => ({ id: `aaaaaaaa-0000-4000-8000-00000000001${n}`, label: { en: `Hill ${n}` } })) }] })
  await page.goto('/setup/patient-form')
  await page.getByRole('combobox', { name: 'Language' }).selectOption('ar')
  await button(page, 'تغيير القرية').click()
  await accessible(page)
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true)
})
