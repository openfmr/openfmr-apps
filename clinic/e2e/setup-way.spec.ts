import { expect, test, type Page } from '@playwright/test'
import { accessible, engine, login, save } from './help'

// Whether a person finds the way through the setup. These change it for everybody, so they run
// after the other files, one by one, and put the usual one back.
test.describe.configure({ mode: 'serial' })

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const main = (page: Page) => page.getByRole('main')
const menu = (page: Page) => page.getByRole('navigation', { name: 'Main menu' })
const row = (page: Page, name: string) => main(page).getByRole('row').filter({ has: page.getByRole('link', { name, exact: true }) })
const top = (page: Page) => page.evaluate(() => scrollY)
async function switchOn(page: Page) {
  await button(page, 'Switch on').click()
  await button(page, 'Switch on now').click()
  await expect(page.getByText('Screens that are open now change when they are opened again.')).toBeVisible()
}

// Only in the engine of the tests: as if the clinic never had a setup, also when these run again.
async function reset() {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  for (const record of ['Basic/clinic-dashboard', 'PlanDefinition/clinic-workflow']) {
    for (const id of [record, `${record}-draft`]) await fetch(`${engine}/demo/fhir/${id}`, { method: 'DELETE', headers: { Authorization: `Bearer ${access_token}` } })
  }
}
test.beforeAll(reset)

test('the list says what each part is for, and which draft still waits', async ({ page }) => {
  await login(page)
  await menu(page).getByRole('link', { name: 'Clinic setup' }).click()
  await expect(row(page, 'Start page')).toContainText('What each person sees first')
  await row(page, 'Start page').getByRole('link').click()
  await page.getByRole('checkbox', { name: 'Show Shortcuts' }).check()
  await expect(page.getByText('The clinic doesn’t work with this yet.')).toBeVisible()
  await button(page, 'Save draft').click()
  await expect(page.getByText('Only administrators see it')).toBeVisible()
  await expect(page.getByText('The clinic doesn’t work with this yet.')).toBeVisible()

  await menu(page).getByRole('link', { name: 'Clinic setup' }).click()
  await expect(row(page, 'Start page')).toContainText('A draft is not switched on yet')
  await expect(row(page, 'Steps of a visit')).not.toContainText('A draft')
  await accessible(page)

  await row(page, 'Start page').getByRole('link').click()
  await button(page, 'Discard draft').click()
  await expect(page.getByText('The draft is gone.')).toBeVisible()
  await expect(page.getByText('The clinic doesn’t work with this yet.')).toHaveCount(0)
  const read = page.waitForResponse('**/api/setup/dashboard')
  await menu(page).getByRole('link', { name: 'Clinic setup' }).click()
  await read
  await expect(row(page, 'Start page')).not.toContainText('A draft')

  await page.route('**/api/setup/theme', (route) => route.abort())
  await page.reload()
  await expect(row(page, 'Name, logo and colours')).toContainText('Can’t say whether there is a draft')
})

test('an administrator gets from their start page to a block that is missing, and it appears there', async ({ page }) => {
  await login(page)
  await button(page, 'Arrange this page').click()
  await expect(page.getByRole('checkbox', { name: 'Show Unfinished visits' })).toHaveCount(0)
  await page.getByRole('link', { name: 'Set up the start page' }).click()
  await expect(page.getByText('You are: Administrator.')).toBeVisible()
  await expect(page.getByRole('radio', { name: 'Administrator' })).toBeChecked()
  await page.getByRole('checkbox', { name: 'Show Unfinished visits' }).check()
  await switchOn(page)
  await expect(page.getByText('The start page changed for: Administrator.')).toBeVisible()
  await expect(page.getByText('Your own is still the same')).toHaveCount(0)

  // For somebody else, it says that one's own stays.
  await page.getByRole('radio', { name: 'Reception' }).check()
  await page.getByRole('checkbox', { name: 'Show Shortcuts' }).check()
  await switchOn(page)
  await expect(page.getByText('The start page changed for: Reception. Your own is still the same, because you are: Administrator.')).toBeVisible()
  await accessible(page)
  await menu(page).getByRole('link', { name: 'Patients' }).click()
  await expect(page.getByRole('region', { name: 'Unfinished visits' })).toBeVisible()
})

test('someone who can’t change the setup is not sent there', async ({ page }) => {
  await login(page, 'nurse')
  await button(page, 'Arrange this page').click()
  await expect(page.getByRole('checkbox', { name: 'Show Find a patient' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'Set up the start page' })).toHaveCount(0)
})

test('a new step is named and required in one place, and the buttons stay in sight', async ({ page }) => {
  await login(page)
  await page.goto('/setup/workflow')
  await button(page, 'Add a step').click()
  const name = page.getByRole('textbox', { name: 'Name (English)' })
  await expect(name).toBeFocused()
  await expect(name).toHaveValue('New step')
  await expect(page.getByRole('region', { name: 'New step', exact: true })).toBeVisible()
  await page.keyboard.type('Next appointment')
  await expect(name).toHaveValue('Next appointment')
  await expect(page.getByRole('textbox', { name: 'Name (العربية)' })).toHaveValue('')
  await page.getByRole('checkbox', { name: 'Required: the visit can’t be finished without it' }).check()
  await expect(page.getByRole('checkbox', { name: 'Require Next appointment' })).toBeChecked()

  await page.evaluate(() => scrollTo(0, document.body.scrollHeight))
  expect(await top(page)).toBeGreaterThan(100)
  await expect(button(page, 'Switch on')).toBeInViewport()
  await accessible(page)
  await switchOn(page)
  await expect(page.getByText('Screens that are open now change')).toBeInViewport()

  const [patient] = await save([{ name: [{ text: 'Wayfinding Example' }] }])
  await page.goto(`/patients/${patient}`)
  await page.getByRole('button', { name: 'Start a visit' }).click()
  await expect(page.getByRole('region', { name: 'Next appointment', exact: true })).toBeVisible()
  await page.evaluate(() => scrollTo(0, document.body.scrollHeight))
  expect(await top(page)).toBeGreaterThan(100)
  await expect(button(page, 'Finish visit')).toBeInViewport()
  await button(page, 'Finish visit').click()
  await expect(page.getByText('Still needed: Next appointment.')).toBeInViewport()
})

test('the focus never ends up below the buttons, and on a low window they don’t stay', async ({ page }) => {
  await login(page)
  await page.goto('/setup/workflow')
  await button(page, 'Add a step').click()
  await page.evaluate(() => scrollTo(0, document.body.scrollHeight))
  for (let i = 0; i < 25; i++) {
    await page.keyboard.press('Shift+Tab')
    expect(await page.evaluate(() => {
      const bar = document.querySelector('.toolbar')!
      const on = document.activeElement!
      return bar.contains(on) || !bar.parentElement!.contains(on) || on.getBoundingClientRect().bottom > bar.getBoundingClientRect().bottom
    })).toBe(true)
  }
  await page.setViewportSize({ width: 320, height: 256 })
  await page.evaluate(() => scrollTo(0, document.body.scrollHeight))
  await expect(button(page, 'Switch on')).not.toBeInViewport()
})

test('the list, the start page and the steps on a phone, from right to left', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 })
  await login(page)
  await page.getByLabel('Language').selectOption('ar')
  for (const [path, words] of [['/setup', 'ما يراه كل شخص أولًا'], ['/setup/dashboard', 'أنت: المدير'], ['/setup/workflow', 'إضافة خطوة']] as const) {
    await page.goto(path)
    await expect(page.getByText(words)).toBeVisible()
    if (path === '/setup/workflow') {
      await button(page, 'إضافة خطوة').click()
      await expect(page.getByRole('textbox', { name: 'الاسم (العربية)' })).toHaveValue('خطوة جديدة')
      await expect(page.getByRole('textbox', { name: 'الاسم (العربية)' })).toBeFocused()
    }
    await accessible(page)
    expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
  }
})

test.afterAll(reset)
