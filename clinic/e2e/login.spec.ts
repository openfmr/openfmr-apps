import { expect, test, type Browser, type Page } from '@playwright/test'
import { createHash, randomUUID } from 'node:crypto'
import { accessible, engine, enginePort, save } from './help'

// At a real Keycloak, with the four people of login/realm.json. They all use one engine, so each
// test begins with nobody linked to a login.

const issuer = `http://127.0.0.1:${enginePort + 3}/realms/clinic`
const people = ['reception', 'nurse', 'doctor', 'administrator'] as const
type Who = (typeof people)[number]

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const field = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })

async function typePassword(page: Page, who: Who) {
  await page.getByLabel('Username or email').fill(who)
  await page.getByRole('textbox', { name: 'Password' }).fill(`${who}-practice`)
  await page.getByRole('button', { name: 'Sign In' }).click()
}
async function login(page: Page, who: Who) {
  await page.goto('/')
  await page.getByRole('link', { name: 'Log in', exact: true }).click()
  await typePassword(page, who)
  await expect(page.getByRole('heading', { name: 'Patients' })).toBeVisible()
}
const someone = async (browser: Browser) => (await browser.newContext()).newPage()

/** Asks the engine itself, as its own developer or with somebody's token. */
async function ask(method: string, path: string, body?: object, token?: string) {
  token ??= (await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()).access_token
  return fetch(`${engine}/demo/fhir/${path}`, { method, headers: { Authorization: `Bearer ${token}`, 'Content-Type': 'application/fhir+json' }, body: body && JSON.stringify(body) })
}
test.beforeEach(async () => {
  const { entry = [] } = await (await ask('GET', 'Practitioner?_count=100')).json()
  for (const { resource } of entry) if (resource.identifier) await ask('PUT', `Practitioner/${resource.id}`, { ...resource, identifier: undefined })
})

test('each of the four logs in, and the engine gives each exactly the rights of the table', async ({ browser }) => {
  test.setTimeout(90_000)
  // look = rs, save = crus, in the order of `people`. The table is in docs/tasks/S3-0.md.
  const table: Record<string, string[]> = {
    Patient: ['save', 'save', 'save', 'save'], Appointment: ['save', 'save', 'save', 'save'], Schedule: ['save', 'save', 'save', 'save'], Encounter: ['save', 'save', 'save', 'save'],
    Observation: ['', 'save', 'save', 'look'], ClinicalImpression: ['', 'save', 'save', 'look'], Condition: ['', 'save', 'save', 'look'], QuestionnaireResponse: ['', 'save', 'save', 'look'],
    AllergyIntolerance: ['look', 'save', 'save', 'look'], MedicationRequest: ['', 'look', 'save', 'look'],
    Practitioner: ['look', 'look', 'look', 'save'], Questionnaire: ['look', 'look', 'look', 'save'], PlanDefinition: ['look', 'look', 'look', 'save'], Basic: ['look', 'look', 'look', 'save'],
    AuditEvent: ['', '', '', ''],
  }
  for (const [i, who] of people.entries()) {
    const page = await someone(browser)
    // Like the app does it, but the code is caught on its way back, so that the test gets the token.
    const back = `http://127.0.0.1:${enginePort + 4}/api/login/callback`
    const caught = page.waitForRequest((r) => r.url().startsWith(back))
    await page.route(`${back}**`, (route) => route.fulfill({ body: 'caught' }))
    const verifier = 'v'.repeat(50)
    await page.goto(`${issuer}/protocol/openid-connect/auth?${new URLSearchParams({ client_id: 'openfmr-clinic', response_type: 'code', scope: 'openid', state: 's', redirect_uri: back,
      code_challenge_method: 'S256', code_challenge: createHash('sha256').update(verifier).digest('base64url') })}`)
    await typePassword(page, who)
    const code = new URL((await caught).url()).searchParams.get('code')!
    const tokens = await (await fetch(`${issuer}/protocol/openid-connect/token`, { method: 'POST', body: new URLSearchParams({ grant_type: 'authorization_code', code, redirect_uri: back, client_id: 'openfmr-clinic', client_secret: 'for-trying-out-only', code_verifier: verifier }) })).json()
    const token: string = tokens.access_token
    const got = Object.fromEntries(await Promise.all(Object.keys(table).map(async (type) => {
      const refused = async (method: string, path: string, body?: object) => (await ask(method, path, body, token)).status === 403
      const looks = !(await refused('GET', `${type}?_count=1`)) && !(await refused('GET', `${type}/none`))
      // The body is never complete, so nothing is saved. Only a refusal for lack of rights counts.
      const saves = !(await refused('PUT', `${type}/${randomUUID()}`, { resourceType: 'Wrong' })) && !(await refused('POST', type, { resourceType: 'Wrong' }))
      expect(await refused('DELETE', `${type}/none`), `${who} deletes ${type}`).toBe(true)
      return [type, saves ? 'save' : looks ? 'look' : '']
    })))
    expect(got, who).toEqual(Object.fromEntries(Object.entries(table).map(([type, may]) => [type, may[i]])))
    // Changed on the way, or meant for the app and not for the engine: no use.
    const [head, body, signature] = token.split('.')
    const claims = JSON.parse(Buffer.from(body!, 'base64url').toString())
    const forged = `${head}.${Buffer.from(JSON.stringify({ ...claims, scope: 'system/*.cruds' })).toString('base64url')}.${signature}`
    expect((await ask('GET', 'Patient?_count=1', undefined, forged)).status).toBe(401)
    expect((await ask('GET', 'Patient?_count=1', undefined, tokens.id_token)).status).toBe(401)
    await page.context().close()
  }
})

test('an administrator links a login to a person, and what they do has their name', async ({ browser }) => {
  const name = `Noor ${randomUUID().slice(0, 8)}`
  test.setTimeout(90_000)
  const nurse = await someone(browser)
  await login(nurse, 'nurse')
  await accessible(nurse)
  const notice = nurse.getByText('does not belong to anybody who works here')
  const code = /[0-9a-f-]{36}/.exec((await notice.textContent())!)![0]

  const admin = await someone(browser)
  await login(admin, 'administrator')
  await admin.getByRole('link', { name: 'Clinic setup' }).click()
  await admin.getByRole('main').getByRole('link', { name: 'Who works here' }).click()
  await admin.getByRole('link', { name: 'Add a person' }).click()
  await field(admin, 'Name').fill(name)
  await field(admin, 'Login code').fill(code)
  await button(admin, 'Save').click()
  await expect(admin.getByRole('row', { name: new RegExp(name) })).toBeVisible()

  await button(nurse, 'Log out').click()
  await expect(nurse.getByRole('link', { name: 'Log in', exact: true })).toBeVisible() // now the login server knows it too
  await login(nurse, 'nurse')
  await expect(nurse.getByText(name)).toBeVisible()
  await expect(notice).toHaveCount(0)
  // A skipped step names the person.
  const [id] = await save([{ name: [{ text: 'Login Example' }] }])
  const visit = await (await nurse.request.put(`/api/visits/${randomUUID()}`, { data: { patientId: id } })).json()
  const skipped = await (await nurse.request.post(`/api/visits/${visit.id}/skip`, { data: { step: 'notes', reason: 'Nothing to note', version: visit.version } })).json()
  expect(skipped.skipped).toMatchObject([{ by: name, role: 'nurse' }])
  // So do a note, a diagnosis and an allergy.
  for (const kind of ['note', 'diagnosis']) {
    const saved = await nurse.request.put(`/api/visits/${visit.id}/parts/${randomUUID()}`, { data: { kind, text: 'Tired' } })
    expect(await saved.json()).toMatchObject({ kind, by: name })
  }
  const allergies = await nurse.request.put(`/api/patients/${id}/allergies/${randomUUID()}`, { data: { to: 'Nuts' } })
  expect(await allergies.json()).toMatchObject({ state: 'recorded', allergies: [{ to: 'Nuts', by: name }] })
  await nurse.goto(`/visits/${visit.id}`)
  await expect(nurse.getByText(name).last()).toBeVisible()
})

test('after a login ran out, the same person goes on and another one sees nothing of it', async ({ browser }) => {
  test.setTimeout(90_000)
  const [id] = await save([{ name: [{ text: 'Waiting Example' }] }])
  const page = await someone(browser)
  await login(page, 'doctor')
  const again = async (who: Who) => {
    const opened = page.waitForEvent('popup')
    await page.getByRole('link', { name: 'Log in', exact: true }).click()
    const tab = await opened
    const restart = tab.locator('#reset-login') // the button of Keycloak for another person
    await expect(tab.getByRole('textbox', { name: 'Password' })).toBeVisible() // it never lets anybody in without one
    if (await restart.isVisible()) await restart.click()
    await typePassword(tab, who)
    await expect(tab.getByRole('heading', { name: 'You are logged in' })).toBeVisible()
    await accessible(tab)
    await tab.close()
  }
  await page.goto(`/patients/${id}/edit`)
  await field(page, 'Phone').fill('0123')
  await page.context().clearCookies({ name: 'openfmr_session' })
  await button(page, 'Save').click()
  await expect(page.getByText('You were logged out')).toBeVisible()
  await expect(field(page, 'Phone')).toBeHidden()
  await accessible(page)
  await again('doctor')
  await expect(field(page, 'Phone')).toHaveValue('0123')
  await page.context().clearCookies({ name: 'openfmr_session' })
  await button(page, 'Save').click()
  await expect(page.getByText('You were logged out')).toBeVisible()
  await again('nurse')
  await expect(field(page, 'Phone')).toHaveValue('')
})

test('logging out also ends the login at the login server, and a login that fails says so', async ({ page }) => {
  await login(page, 'reception')
  await expect(page.getByRole('link', { name: 'Clinic setup' })).toHaveCount(0)
  await button(page, 'Log out').click()
  await expect(page.getByRole('link', { name: 'Log in', exact: true })).toBeVisible()
  // Keycloak has forgotten this browser: it asks for the name too.
  await page.getByRole('link', { name: 'Log in', exact: true }).click()
  await expect(page.getByLabel('Username or email')).toBeVisible()
  await page.goto('/api/login/callback?code=made-up&state=made-up')
  await expect(page.getByRole('alert')).toContainText('The login did not work')
  await accessible(page)
  expect(await page.evaluate(() => JSON.stringify({ ...localStorage, ...sessionStorage }))).not.toMatch(/eyJ|reception/)
})
