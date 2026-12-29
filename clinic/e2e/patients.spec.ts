import { expect, test, type Page } from '@playwright/test'
import { accessible, engine, login, save } from './help'

// Each test uses names of its own, because all of them share one engine.

async function ask(path: string, init: RequestInit = {}) {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  const answer = await fetch(`${engine}/demo/fhir/${path}`, { ...init, headers: { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json', ...init.headers } })
  expect(answer.ok).toBe(true)
  return answer.json()
}
const recordsNamed = async (name: string) =>
  ((await ask('Patient/_search', { method: 'POST', body: new URLSearchParams({ name }), headers: { 'Content-Type': 'application/x-www-form-urlencoded' } })).entry ?? []).map((e: { resource: object }) => e.resource)

const given = (page: Page) => page.getByLabel('Given name')
const family = (page: Page) => page.getByLabel('Family name')
const saveButton = (page: Page) => page.getByRole('button', { name: 'Save', exact: true })
const heading = (page: Page, name: string) => expect(page.getByRole('heading', { level: 1, name, exact: true })).toBeVisible()

async function newPatient(page: Page) {
  await page.getByRole('link', { name: 'New patient' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'New patient' })).toBeFocused()
}

test('register somebody, find them again and correct a mistake', async ({ page }) => {
  const addresses: string[] = []
  page.on('request', (r) => addresses.push(decodeURIComponent(r.url())))
  await login(page)
  await newPatient(page)
  await given(page).fill('  Nadia  Zoe ')
  await family(page).fill('Lindqvist')
  await page.getByLabel('Year').fill('1990')
  await page.getByLabel('Month').selectOption({ index: 4 })
  await page.getByLabel('Day', { exact: true }).fill('5')
  await page.getByRole('radio', { name: 'Female' }).check()
  await page.getByLabel('Phone').fill('+00 555 010, ask for Sam')
  await page.getByLabel('Address').fill('Blue house\nbehind the market')
  await accessible(page)
  await saveButton(page).click()
  await heading(page, 'Nadia Zoe Lindqvist')
  await expect(page).toHaveTitle('Patient – OpenFMR Clinic') // browsers remember it, so no name
  for (const text of ['5 April 1990', 'Female', '+00 555 010, ask for Sam', 'behind the market']) await expect(page.getByRole('main').getByText(text).first()).toBeVisible()
  await expect(page.getByRole('heading', { name: 'Visits' })).toBeVisible()
  await accessible(page)

  await page.goto('/')
  await page.getByLabel('Find a patient').fill('lindq')
  await page.getByRole('link', { name: 'Nadia Zoe Lindqvist' }).click()
  await page.getByRole('link', { name: 'Change details' }).click()
  await family(page).fill('Lindgren')
  await accessible(page)
  await saveButton(page).click()
  await heading(page, 'Nadia Zoe Lindgren')
  expect(await recordsNamed('Lindgren')).toHaveLength(1)
  // Random ids may contain 555 by chance.
  expect(addresses.join().replace(/[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}/g, 'id')).not.toMatch(/Nadia|Lind|555|market/)
  expect(await page.evaluate(() => JSON.stringify([{ ...localStorage }, { ...sessionStorage }]))).not.toMatch(/Nadia|Lind/)
})

test('one name in any script and part of a birth date are enough', async ({ page }) => {
  await login(page)
  await newPatient(page)
  await saveButton(page).click()
  await expect(given(page)).toBeFocused()
  await expect(page.getByText('Fill in at least one of the two names.')).toBeVisible()
  await accessible(page)
  await given(page).fill('सरस्वती')
  await page.getByLabel('Month').selectOption({ index: 4 })
  await saveButton(page).click()
  await expect(page.getByText('Add the year, or clear the month and day.')).toBeVisible()
  await page.getByLabel('Year').fill('२०५०') // a year of another calendar would be in the future
  await expect(page.getByLabel('Year')).toHaveValue('2050')
  await saveButton(page).click()
  await expect(page.getByText('This date is not possible')).toBeVisible()
  await page.getByLabel('Year').fill('१९९०')
  await saveButton(page).click()
  await heading(page, 'सरस्वती')
  await expect(page.getByText('April 1990').first()).toBeVisible()
  expect(await recordsNamed('सरस्वती')).toMatchObject([{ birthDate: '1990-04', name: [{ given: ['सरस्वती'] }] }])

  await page.goto('/patients/new')
  await family(page).fill('أبوظبي')
  await page.getByLabel('Year').fill('1971')
  await family(page).press('Enter')
  await heading(page, 'أبوظبي')
  expect(await recordsNamed('أبوظبي')).toMatchObject([{ birthDate: '1971' }])
})

test('saving twice, or again after a lost answer, makes one patient', async ({ page }) => {
  await login(page)
  await newPatient(page)
  await family(page).fill('Doubleclick')
  await saveButton(page).dblclick()
  await heading(page, 'Doubleclick')
  expect(await recordsNamed('Doubleclick')).toHaveLength(1)

  await page.goto('/patients/new')
  await family(page).fill('Lostanswer')
  let lost = 0
  await page.route('**/api/patients/*-*', async (route) => {
    if (route.request().method() !== 'PUT' || lost++) return route.fallback()
    await route.fetch() // it is saved
    await route.abort() // but nobody hears of it
  })
  await saveButton(page).click()
  await expect(page.getByText('the patient will not be registered twice')).toBeVisible()
  // A correction made in between must be saved too.
  await family(page).fill('Lostanswerson')
  await saveButton(page).click()
  await heading(page, 'Lostanswerson')
  expect(await recordsNamed('Lostanswer')).toMatchObject([{ name: [{ family: 'Lostanswerson' }] }])
})

test('shows who may be the same person, and never stops anybody from saving', async ({ page }) => {
  await save([
    { name: [{ family: 'Twicefield', given: ['Omar'] }], birthDate: '1984', gender: 'male' },
    { name: [{ family: 'Twicefieldson', given: ['Omar'] }] },
  ])
  await login(page)
  await newPatient(page)
  await given(page).fill('omar')
  await family(page).fill('Twicefield')
  // Saving faster than the search shows them first. A double click is no answer to that.
  await saveButton(page).dblclick()
  const alike = page.getByRole('table', { name: 'Possibly the same person' })
  await expect(alike.getByRole('link')).toHaveCount(1)
  await expect(alike).toContainText('1984')
  // A birth date that is only half typed does not hide them.
  await page.getByLabel('Day', { exact: true }).fill('5')
  await page.waitForResponse('**/api/patients/duplicates')
  await expect(alike.getByRole('link')).toHaveCount(1)
  await page.getByLabel('Day', { exact: true }).fill('')
  await accessible(page)
  const [other] = await Promise.all([page.waitForEvent('popup'), alike.getByRole('link').click()])
  await heading(other, 'Omar Twicefield')
  await other.close()
  await expect(family(page)).toHaveValue('Twicefield')
  await page.waitForTimeout(800)
  await page.getByRole('button', { name: 'Save as a new patient' }).click()
  await heading(page, 'omar Twicefield')

  // When the search for them fails, the form says so, and saving still works.
  await page.goto('/patients/new')
  await page.route('**/api/patients/duplicates', (route) => route.fulfill({ status: 502, json: { code: 'engine_unreachable' } }))
  await given(page).fill('Omar')
  await family(page).fill('Twicefield')
  await expect(page.getByText('Could not check whether this person is already registered.')).toBeVisible()
  await saveButton(page).click()
  await heading(page, 'Omar Twicefield')
})

test('two people editing: the second sees what changed, and loses nothing', async ({ page, browser, baseURL }) => {
  const [id] = await save([{
    identifier: [{ system: 'http://example.org/card', value: 'K-7' }],
    extension: [{ url: 'http://example.org/unknown', valueDecimal: 1.5 }],
    name: [{ use: 'old', family: 'Formerly' }, { use: 'official', family: 'Pairwise', given: ['Ines'], prefix: ['Dr'] }],
    telecom: [{ system: 'email', value: 'ines@example.org' }, { system: 'phone', use: 'work', value: '100' }, { system: 'phone', value: '200' }],
    contact: [{ name: { text: 'A friend' } }],
  }])
  const other = await (await browser.newContext({ baseURL, locale: 'en-GB' })).newPage()
  for (const p of [page, other]) {
    await login(p)
    await p.goto(`/patients/${id}/edit`)
    await expect(p.getByLabel('Phone')).toHaveValue('100')
  }
  await other.getByLabel('Phone').fill('111')
  await other.getByLabel('Year').fill('1980')
  await saveButton(other).click()
  await heading(other, 'Ines Pairwise')
  await other.context().close()

  await page.getByLabel('Phone').fill('122')
  await given(page).fill('Inés')
  await saveButton(page).click()
  await expect(page.getByRole('alert')).toContainText('someone else changed this patient')
  await expect(page.getByRole('row', { name: /^Phone/ })).toContainText(/111.*122/)
  await expect(page.getByRole('row', { name: /^Birth date/ })).toContainText('1980')
  await expect(page.getByLabel('Phone')).toHaveValue('122')
  await expect(page.getByLabel('Year')).toHaveValue('1980')
  await accessible(page)
  await page.getByRole('button', { name: 'Use saved (Phone)' }).press('Enter')
  await expect(page.getByRole('button', { name: 'Use saved (Given name)' })).toBeFocused()
  await expect(page.getByLabel('Phone')).toHaveValue('111')
  await page.getByLabel('Phone').fill('133')
  await saveButton(page).click()
  await heading(page, 'Inés Pairwise')

  expect(await ask(`Patient/${id}`)).toMatchObject({
    birthDate: '1980',
    identifier: [{ system: 'http://example.org/card', value: 'K-7' }],
    extension: [{ url: 'http://example.org/unknown', valueDecimal: 1.5 }],
    name: [{ use: 'old', family: 'Formerly' }, { use: 'official', family: 'Pairwise', given: ['Inés'], prefix: ['Dr'] }],
    telecom: [{ system: 'email', value: 'ines@example.org' }, { system: 'phone', use: 'work', value: '133' }, { system: 'phone', value: '200' }],
    contact: [{ name: { text: 'A friend' } }],
  })
})

test('a field that is not sent stays as it is, and an empty one is removed', async ({ page }) => {
  const [id] = await save([{ name: [{ family: 'Hiddenfield' }], gender: 'other', birthDate: '1970' }])
  await login(page)
  const put = (data: object) => page.request.put(`/api/patients/${id}`, { data })
  const { version } = await (await page.request.get(`/api/patients/${id}`)).json()
  expect((await put({ version, birthDate: '', read: { birthDate: '1970' } })).status()).toBe(200)
  const now = await ask(`Patient/${id}`)
  expect(now.gender).toBe('other')
  expect(now).not.toHaveProperty('birthDate')
  const refused = await put({ version: now.meta.versionId, familyName: '', read: { familyName: 'Hiddenfield' } })
  expect([refused.status(), await refused.json()]).toEqual([422, { code: 'invalid', fields: [{ name: 'givenName', code: 'invalid' }] }])
})

test('someone who may only look is told so, and keeps what they typed', async ({ page }) => {
  await login(page, 'reader')
  await newPatient(page)
  await family(page).fill('Readeronly')
  await saveButton(page).click()
  await expect(page.getByRole('alert')).toContainText('You are not allowed to do this')
  await expect(family(page)).toHaveValue('Readeronly')
  await accessible(page)
  expect(await recordsNamed('Readeronly')).toHaveLength(0)
})

test('what was typed survives the end of the login, and leaving asks first', async ({ page, context }) => {
  await login(page)
  await newPatient(page)
  // The form looks for the same person when typing pauses. Later, that would end the login before Save does.
  const looked = page.waitForResponse('**/api/patients/duplicates')
  await family(page).fill('Loggedout')
  await looked
  page.once('dialog', (d) => d.dismiss())
  await page.getByRole('link', { name: 'Cancel' }).click()
  await expect(family(page)).toHaveValue('Loggedout')

  await context.clearCookies()
  await saveButton(page).click()
  await expect(page.getByText('You were logged out')).toBeVisible()
  await page.getByRole('button', { name: 'Start practising' }).click()
  await expect(family(page)).toHaveValue('Loggedout')
  await saveButton(page).click()
  await heading(page, 'Loggedout')
  expect(await recordsNamed('Loggedout')).toHaveLength(1)
  // The same while changing a patient: the version that was read is still known.
  await page.getByRole('link', { name: 'Change details' }).click()
  await page.getByLabel('Phone').fill('404')
  await context.clearCookies()
  await saveButton(page).click()
  await page.getByRole('button', { name: 'Start practising' }).click()
  await expect(page.getByLabel('Phone')).toHaveValue('404')
  await expect(page.getByRole('alert')).toContainText('Your login had ended')
  await saveButton(page).click()
  await expect(page.getByText('404')).toBeVisible()
  // The next patient starts with an empty form.
  await page.getByRole('link', { name: 'Patients' }).first().click()
  await newPatient(page)
  await expect(family(page)).toHaveValue('')
})

test('registers on a phone, right to left, with the keyboard only', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 })
  await login(page)
  await page.getByLabel('Language').selectOption('ar')
  await page.goto('/patients/new')
  await page.getByLabel('الاسم الشخصي').focus()
  await page.keyboard.type('ليلى')
  await page.keyboard.press('Tab')
  await page.keyboard.type('الهاتفي')
  await page.keyboard.press('Tab')
  await page.keyboard.type('١٩٨٨')
  await expect(page.getByLabel('السنة')).toHaveValue('1988')
  await accessible(page)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
  await page.keyboard.press('Enter')
  await heading(page, 'ليلى الهاتفي')
  await accessible(page)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360)
})

test('the list never offers people from an older search', async ({ page }) => {
  await save([...Array.from({ length: 21 }, (_, i) => ({ name: [{ family: 'Oldsearch', given: [`N${i}`] }] })), { name: [{ family: 'Newsearch' }] }])
  await login(page)
  const search = page.getByLabel('Find a patient')
  const status = page.getByRole('main').getByRole('status')
  await search.fill('Oldsearch')
  await expect(status).toHaveText('Showing the first 20')

  // "Show more" gets stuck, and fails only after somebody has searched for another name.
  const held: (() => void)[] = []
  await page.route('**/api/patients/search', async (route) => {
    const { cursor, text } = route.request().postDataJSON()
    if (!cursor && text !== 'Newsearch') return route.fallback()
    await new Promise<void>((go) => held.push(go))
    await (cursor ? route.abort() : route.fallback()).catch(() => {})
  })
  await page.getByRole('button', { name: 'Show more' }).click()
  await expect.poll(() => held.length).toBe(1)
  await search.fill('Newsearch')
  await expect(status).toHaveText('Searching…')
  const table = page.getByRole('table', { name: 'Patients found' })
  await expect(table).toContainText('Oldsearch')
  await expect(table.getByRole('link')).toHaveCount(0)
  await accessible(page)
  await expect.poll(() => held.length).toBe(2)
  held[1]!()
  await expect(status).toHaveText('Number found: 1')
  held[0]!()
  await page.waitForTimeout(200)
  await expect(page.getByRole('alert')).toHaveCount(0)
  await expect(table.getByRole('link')).toHaveText(['Newsearch'])

  await page.unrouteAll()
  const statusOf = async (text: string) => (await page.request.post('/api/patients/search', { data: { text } })).status()
  expect(await statusOf('a '.repeat(40))).toBe(400)
  expect(await statusOf('Newsearch\u0000')).toBe(200)
})

test('a failing "Show more" keeps the people who are already shown', async ({ page }) => {
  await save(Array.from({ length: 21 }, (_, i) => ({ name: [{ family: 'Moresearch', given: [`N${i}`] }] })))
  await login(page)
  const answer = page.waitForResponse((r) => r.request().postData()?.includes('Moresearch') ?? false)
  await page.getByLabel('Find a patient').fill('Moresearch')
  await answer
  await page.route('**/api/patients/search', (route) => route.abort(), { times: 1 })
  await page.getByRole('button', { name: 'Show more' }).press('Enter')
  await expect(page.getByRole('alert')).toContainText('There is no connection')
  await expect(page.locator('tbody tr')).toHaveCount(20)
  await expect(page.getByRole('button', { name: 'Try again' })).toBeFocused()
  await page.keyboard.press('Enter')
  await expect(page.locator('tbody tr')).toHaveCount(21)
  await expect(page.locator('tbody tr').last().getByRole('link')).toBeFocused()
})

/** The next save arrives, but its answer does not. */
async function loseAnswer(page: Page) {
  let lost = 0
  await page.route('**/api/patients/*-*', async (route) => {
    if (route.request().method() !== 'PUT' || lost++) return route.fallback()
    await route.fetch()
    await route.abort()
  })
  await saveButton(page).click()
  await expect(page.getByRole('alert')).toContainText('There is no connection')
}

test('after a lost answer, what was cleared while registering is not saved', async ({ page }) => {
  await login(page)
  await newPatient(page)
  await family(page).fill('Lostandcleared')
  await page.getByLabel('Phone').fill('100')
  await page.getByRole('radio', { name: 'Other' }).check()
  await loseAnswer(page)
  await page.getByLabel('Phone').fill('')
  await page.getByRole('radio', { name: 'Not recorded' }).check()
  await saveButton(page).click()
  await heading(page, 'Lostandcleared')
  const [saved, ...others] = await recordsNamed('Lostandcleared')
  expect(others).toHaveLength(0)
  expect(saved).not.toHaveProperty('telecom')
  expect(saved).not.toHaveProperty('gender')
})

test('after a lost answer, going back to the old value brings it back', async ({ page }) => {
  const [id] = await save([{ name: [{ family: 'Lostandback' }], telecom: [{ system: 'phone', value: '100' }] }])
  await login(page)
  await page.goto(`/patients/${id}/edit`)
  await page.getByLabel('Phone').fill('999')
  await loseAnswer(page)
  await page.getByLabel('Phone').fill('100')
  await saveButton(page).click()
  await heading(page, 'Lostandback')
  expect((await ask(`Patient/${id}`)).telecom).toEqual([{ system: 'phone', value: '100' }])
})

test('after a lost answer, clearing a phone again does not touch the next one', async ({ page }) => {
  const [id] = await save([{ name: [{ family: 'Lostphone' }], telecom: [{ system: 'phone', value: '100' }, { system: 'phone', value: '200' }] }])
  await login(page)
  await page.goto(`/patients/${id}/edit`)
  await page.getByLabel('Phone').fill('')
  await loseAnswer(page)
  await saveButton(page).click()
  await heading(page, 'Lostphone')
  expect((await ask(`Patient/${id}`)).telecom).toEqual([{ system: 'phone', value: '200' }])
})

test('a gender can be taken back, and invisible names are refused', async ({ page }) => {
  await login(page)
  await newPatient(page)
  await given(page).fill('\u200b\u3164')
  await saveButton(page).click()
  await expect(page.getByText('Fill in at least one of the two names.')).toBeVisible()
  await given(page).fill('Takenback')
  await page.getByLabel('Year').fill('𞥑𞥙𞥙𞥐')
  await expect(page.getByLabel('Year')).toHaveValue('1990')
  await expect(page.getByRole('radio', { name: 'Not recorded' })).toHaveCount(0)
  await page.getByRole('radio', { name: 'Female' }).check()
  await accessible(page)
  await saveButton(page).click()
  await page.getByRole('link', { name: 'Change details' }).click()
  await page.getByRole('radio', { name: 'Not recorded' }).check()
  await saveButton(page).click()
  await heading(page, 'Takenback')
  expect((await recordsNamed('Takenback'))[0]).not.toHaveProperty('gender')
})

test('while saving, the form says so and takes no more typing', async ({ page }) => {
  await login(page)
  await newPatient(page)
  await family(page).fill('Slowsave')
  let go = () => {}
  const held = new Promise<void>((resolve) => (go = resolve))
  await page.route('**/api/patients/*-*', async (route) => {
    await held
    await route.fallback()
  })
  await saveButton(page).click()
  await expect(page.getByText('Saving…')).toBeVisible()
  await expect(page.getByLabel('Phone')).toHaveAttribute('readonly')
  await accessible(page)
  go()
  await heading(page, 'Slowsave')
})

test('an old patient with a common name and the same birth year is found among the duplicates', async ({ page }) => {
  await save([
    { name: [{ family: 'Crowded', given: ['Ana'] }], birthDate: '1970-01-01' },
    ...Array.from({ length: 101 }, () => ({ name: [{ family: 'Crowded', given: ['Ana'] }], birthDate: '1950' })),
  ])
  await login(page)
  for (const birthDate of ['1970', '1970-01-01']) {
    const { patients } = await (await page.request.post('/api/patients/duplicates', { data: { givenName: 'Ana', familyName: 'Crowded', birthDate } })).json()
    expect(patients.map((p: { birthDate: string }) => p.birthDate)).toEqual(['1970-01-01'])
  }
})

test('says if a patient is inactive or has died', async ({ page }) => {
  await save([{ name: [{ family: 'Statesshown' }], active: false, deceasedDateTime: '2020' }])
  await login(page)
  await page.getByLabel('Find a patient').fill('Statesshown')
  await expect(page.getByRole('row', { name: 'Statesshown' })).toContainText(/Deceased.*Inactive/)
  await accessible(page)
  await page.getByRole('link', { name: 'Statesshown' }).click()
  await heading(page, 'Statesshown')
  for (const state of ['Deceased', 'Inactive']) await expect(page.getByText(state)).toBeVisible()
})

test('the focus stays on the screen when loading a patient again', async ({ page }) => {
  const [id] = await save([{ name: [{ family: 'Loadagain' }] }])
  await login(page)
  await page.route(`**/api/patients/${id}`, (route) => route.abort(), { times: 2 })
  await page.goto(`/patients/${id}/edit`)
  const again = page.getByRole('button', { name: 'Try again' })
  for (let i = 0; i < 2; i++) {
    await expect(again).toBeVisible()
    await again.press('Enter')
  }
  await expect(family(page)).toHaveValue('Loadagain')
  await expect(page.getByRole('heading', { level: 1 })).toBeFocused()
})

// Two people at one entry. TestEveryMeeting in decide_test.go goes through all combinations; these
// are the ones that once lost or overwrote something.
const phones = (...values: string[]) => values.map((value) => ({ system: 'phone', value }))
const values = async (id: string, key: 'telecom' | 'address') => ((await ask(`Patient/${id}`))[key] ?? []).map((one: { value?: string; text?: string }) => one.value ?? one.text).sort()

async function edit(page: Page, patient: object) {
  const [id] = await save([patient])
  await login(page)
  await page.goto(`/patients/${id}/edit`)
  await expect(family(page)).toBeVisible()
  return id!
}

/** Somebody else changes the record meanwhile. */
async function meanwhile(id: string, change: (record: any) => void) {
  const record = await ask(`Patient/${id}`)
  change(record)
  await ask(`Patient/${id}`, { method: 'PUT', body: JSON.stringify(record) })
}

const compared = (page: Page) => expect(page.getByRole('alert')).toContainText('someone else changed this patient')

test('after a lost answer, a new phone or address replaces only the cleared one', async ({ page }) => {
  const id = await edit(page, { name: [{ family: 'Clearedboth' }], telecom: phones('100', '200'), address: [{ text: 'Home' }, { text: 'Farm' }] })
  await page.getByLabel('Phone').fill('')
  await page.getByLabel('Address').fill('')
  await loseAnswer(page)
  await page.getByLabel('Phone').fill('300')
  await page.getByLabel('Address').fill('New home')
  await saveButton(page).click()
  await heading(page, 'Clearedboth')
  expect(await values(id, 'telecom')).toEqual(['200', '300'])
  expect(await values(id, 'address')).toEqual(['Farm', 'New home'])
})

test('a phone that two people clear takes no other one with it', async ({ page }) => {
  const id = await edit(page, { name: [{ family: 'Twoclear' }], telecom: phones('100', '200') })
  await meanwhile(id, (r) => r.telecom.shift())
  await page.getByLabel('Phone').fill('')
  await family(page).fill('Twoclearb')
  await saveButton(page).click()
  await compared(page)
  await saveButton(page).click()
  await heading(page, 'Twoclearb')
  expect(await values(id, 'telecom')).toEqual(['200'])
})

test('correcting a phone that someone else removed adds it, and says so first', async ({ page }) => {
  const id = await edit(page, { name: [{ family: 'Removedmeanwhile' }], telecom: phones('100', '200') })
  await meanwhile(id, (r) => r.telecom.shift())
  await page.getByLabel('Phone').fill('122')
  await saveButton(page).click()
  await compared(page)
  await expect(page.getByRole('row', { name: /^Phone/ })).toContainText(/Removed by someone else.*122/)
  await accessible(page)
  await saveButton(page).click()
  await heading(page, 'Removedmeanwhile')
  expect(await values(id, 'telecom')).toEqual(['122', '200'])
})

test('clearing a phone that someone else corrected asks first', async ({ page }) => {
  const id = await edit(page, { name: [{ family: 'Correctedmeanwhile' }], telecom: phones('100') })
  await meanwhile(id, (r) => { r.telecom[0].value = '111' })
  await page.getByLabel('Phone').fill('')
  await saveButton(page).click()
  await compared(page)
  await expect(page.getByRole('row', { name: /^Phone/ })).toContainText('111')
  expect(await values(id, 'telecom')).toEqual(['111'])
  await saveButton(page).click()
  await heading(page, 'Correctedmeanwhile')
  expect(await values(id, 'telecom')).toEqual([])
})

test('after a lost answer, what someone else recorded since is not overwritten', async ({ page }) => {
  const id = await edit(page, { name: [{ family: 'Bornmeanwhile' }], telecom: phones('100') })
  await page.getByLabel('Phone').fill('999')
  await loseAnswer(page)
  await meanwhile(id, (r) => { r.birthDate = '1970' })
  await page.getByLabel('Year').fill('1985')
  await saveButton(page).click()
  await compared(page)
  await expect(page.getByRole('row', { name: /^Birth date/ })).toContainText(/1970.*1985/)
  expect(await ask(`Patient/${id}`)).toMatchObject({ birthDate: '1970', telecom: phones('999') })
})

test('correcting a name leaves alone the one that someone else added', async ({ page }) => {
  const id = await edit(page, { name: [{ family: 'Secondname', given: ['Bo'] }] })
  await meanwhile(id, (r) => r.name.push({ use: 'official', family: 'Legalname', given: ['Robert'] }))
  await given(page).fill('Boo')
  await saveButton(page).click()
  await compared(page)
  await saveButton(page).click()
  await heading(page, 'Robert Legalname') // the official name comes first
  expect((await ask(`Patient/${id}`)).name).toEqual([{ family: 'Secondname', given: ['Boo'] }, { use: 'official', family: 'Legalname', given: ['Robert'] }])
})
