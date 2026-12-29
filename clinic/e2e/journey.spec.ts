import { expect, test, type Page } from '@playwright/test'
import { login } from './help'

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
