import { expect, test, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { accessible, login, save } from './help'

// Milestone 1: what a new user must be able to do without help.

const box = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })

test('register someone, find them, record a visit, finish it, and see it with the patient', async ({ page }) => {
  await login(page)
  await page.getByRole('link', { name: 'New patient' }).click()
  await box(page, 'Given name').fill('Journey')
  await box(page, 'Family name').fill('Traveller')
  await page.getByRole('button', { name: 'Save' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toContainText('Journey Traveller')

  await page.getByRole('link', { name: 'Patients' }).first().click()
  await page.getByLabel('Find a patient').fill('trav')
  await page.getByRole('link', { name: 'Journey Traveller' }).click()
  await page.getByRole('button', { name: 'Start a visit' }).click()
  await box(page, 'Temperature').fill('37.0')
  await box(page, 'Diagnosis').focus() // a row saves itself when you leave it
  await expect(page.getByRole('row', { name: 'Temperature' })).toContainText('Saved')
  await box(page, 'Diagnosis').fill('Common cold')
  await page.getByRole('button', { name: 'Finish visit' }).click()
  await page.getByRole('button', { name: 'Finish now' }).click()
  await expect(page.getByRole('row', { name: 'Temperature' })).toContainText('37.0 °C')

  await page.getByRole('link', { name: 'Patient', exact: true }).click()
  await expect(page.getByRole('table', { name: 'Visits' }).locator('tbody tr')).toHaveText(/Finished.*Common cold/)
  // The names of tabs stay in the browser's history, so they never name a patient.
  expect(await page.title()).not.toContain('Traveller')
})

test('Back and Log out ask before they lose what was typed', async ({ page }) => {
  await login(page)
  await page.getByRole('link', { name: 'New patient' }).click()
  await box(page, 'Given name').fill('Typed')
  const asked: string[] = []
  const answer = (yes: boolean) => page.once('dialog', (d) => { asked.push(d.message()); return yes ? d.accept() : d.dismiss() })

  answer(false)
  await page.goBack()
  await expect.poll(() => asked.length).toBe(1)
  await expect(page).toHaveURL(/\/patients\/new$/)
  await expect(box(page, 'Given name')).toHaveValue('Typed')

  answer(false)
  await page.getByRole('button', { name: 'Log out' }).click()
  await expect(box(page, 'Given name')).toHaveValue('Typed')

  answer(true)
  await page.goBack()
  await expect(page.getByRole('heading', { name: 'Patients' })).toBeVisible()
  expect(asked).toHaveLength(3)
})

test('Back asks also after skipping to the content, over several steps and when pressed twice', async ({ page }) => {
  await login(page)
  await page.getByRole('link', { name: 'Settings' }).click()
  await page.getByRole('link', { name: 'Patients' }).first().click()
  await page.getByRole('link', { name: 'New patient' }).click()
  const skip = page.getByRole('link', { name: 'Skip to the content' })
  await skip.focus()
  await page.keyboard.press('Enter')
  await expect(page.locator('#content')).toBeFocused()
  await expect(page).toHaveURL(/\/patients\/new$/)
  await box(page, 'Given name').fill('Typed')
  let asked = 0
  page.on('dialog', (d) => { asked += 1; void d.dismiss() })
  for (const back of ['history.go(-2)', 'history.back(); history.back()', "location.hash = 'content'; setTimeout(() => history.go(-3), 100)"]) {
    const before = asked
    await page.evaluate(back)
    await expect.poll(() => asked).toBeGreaterThan(before)
    await expect(page).toHaveURL(/\/patients\/new(#content)?$/)
    await expect(box(page, 'Given name')).toHaveValue('Typed')
  }
})

test('unsaved visit text is gone after logging out on another page', async ({ page }) => {
  await login(page)
  await page.getByLabel('Find a patient').fill('Traveller')
  await page.getByRole('link', { name: 'Journey Traveller' }).click()
  await page.getByRole('button', { name: 'Start a visit' }).click()
  await expect(page).toHaveURL(/\/visits\//)
  const visit = new URL(page.url()).pathname
  await page.route('**/parts/**', (r) => r.abort())
  await box(page, 'Note').fill('Private words')
  await page.keyboard.press('Tab')
  await expect(page.getByRole('alert')).toBeVisible()
  await page.getByRole('link', { name: 'Settings' }).click()
  page.once('dialog', (d) => d.accept())
  await page.getByRole('button', { name: 'Log out' }).click()
  await page.getByRole('button', { name: 'Start practising' }).click()
  await page.evaluate((to) => { history.pushState({ place: 99 }, '', to); history.pushState({ place: 100 }, '', '/'); history.back() }, visit)
  await expect(page.getByRole('heading', { name: 'Visit', exact: true })).toBeVisible()
  await expect(box(page, 'Note')).toHaveValue('')
})

test('says so when logging out did not work, and tries that again', async ({ page }) => {
  await login(page)
  await page.route('**/api/session', (r) => (r.request().method() === 'DELETE' ? r.abort() : r.continue()))
  await page.getByRole('button', { name: 'Log out' }).click()
  await expect(page.getByText('You are still logged in.')).toBeVisible()
  await page.unroute('**/api/session')
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByRole('heading', { name: 'Log in' })).toBeVisible()
})

test('the desk checks in a booked patient, the nurse records an allergy, and the doctor prescribes and finishes', async ({ page }) => {
  test.setTimeout(60_000)
  const tag = randomUUID().slice(0, 6)
  const [patient] = await save([{ name: [{ text: `Whole Day ${tag}` }] }])
  const button = (name: string) => page.getByRole('button', { name, exact: true })
  const region = (name: string) => page.getByRole('region', { name, exact: true })
  const line = page.getByRole('row', { name: new RegExp(`Whole Day ${tag}`) })

  await login(page)
  await page.goto('/setup/staff/new')
  await box(page, 'Name').fill(`Dr Whole ${tag}`)
  await page.getByRole('checkbox', { name: 'Can be booked for appointments' }).check()
  await button('Save').click()
  await expect(page.getByRole('link', { name: new RegExp(`Dr Whole ${tag}`) })).toBeVisible()

  await login(page, 'staff')
  const { people } = await (await page.request.get('/api/staff')).json()
  const zone = Intl.DateTimeFormat().resolvedOptions().timeZone
  const { today } = await (await page.request.post('/api/appointments/search', { data: { day: '', staffId: '', zone } })).json()
  const staffId = people.find((s: { name: string }) => s.name === `Dr Whole ${tag}`).id
  expect((await page.request.put(`/api/appointments/${randomUUID()}`, { data: { patientId: patient, staffId, start: `${today}T12:00`, minutes: 15, reason: '', version: '', despite: [], zone } })).status()).toBe(200)
  await page.goto('/appointments')
  await button(`Check in Whole Day ${tag}`).click()
  await expect(line).toContainText(/Here for \d+ min/)

  await login(page, 'nurse')
  await page.goto(`/patients/${patient}`)
  await button('Add an allergy').click()
  await box(page, 'Allergic to').fill('Penicillin')
  await region('Allergies').getByRole('radio', { name: 'Dangerous', exact: true }).check()
  await region('Allergies').getByRole('radio', { name: 'Yes', exact: true }).check()
  await region('Allergies').getByRole('button', { name: 'Save', exact: true }).click()
  await expect(region('Allergies').getByRole('row', { name: /Penicillin/ })).toBeVisible()

  await login(page, 'doctor')
  await page.goto('/appointments')
  await line.getByRole('link', { name: 'Open the visit' }).click()
  await expect(region('Allergies')).toContainText('Penicillin')
  await button('Prescribe a medicine').click()
  await box(page, 'Medicine').fill('Penicillin V')
  await box(page, 'How much each time').fill('250 mg')
  await box(page, 'How often').fill('twice a day')
  await button('Prescribe').click()
  await box(page, 'Why is it right anyway?').fill('Tested: not allergic')
  await button('Prescribe anyway').click()
  await expect(region('Prescriptions').getByRole('row', { name: /Penicillin V/ })).toBeVisible()
  await accessible(page)
  await button('Finish visit').click()
  await button('Finish now').click()
  await expect(page.getByText('Finished', { exact: true })).toBeVisible()

  await page.goto('/appointments')
  await expect(line).toContainText('Visit finished')
  await page.goto(`/patients/${patient}`)
  await expect(region('Summary')).toContainText('Penicillin V')
  await accessible(page)
  if (process.env.PICTURES) {
    await page.screenshot({ path: `${process.env.PICTURES}/all-desktop.png`, fullPage: true })
    await page.setViewportSize({ width: 360, height: 740 })
    await page.goto('/settings')
    await page.getByRole('combobox', { name: 'Language' }).selectOption('ar')
    await page.goto(`/patients/${patient}`)
    await expect(page.getByText('Penicillin V').first()).toBeVisible()
    await page.waitForTimeout(500)
    await page.screenshot({ path: `${process.env.PICTURES}/all-phone.png`, fullPage: true })
  }
})
