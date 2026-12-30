import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'

test.describe.configure({ mode: 'serial' })

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const row = (page: Page, text: string) => page.getByRole('row').filter({ hasText: text })
const people = { contributor: 'Cora, who contributes', second: 'Sol, who contributes too', admin: 'Ada, who looks after the marketplace' }

async function login(page: Page, who: keyof typeof people, path = '/') {
  await page.goto('/login')
  await button(page, people[who]).click()
  await expect(button(page, 'Log out')).toBeVisible()
  await page.goto(path)
}
async function accessible(page: Page) {
  await page.evaluate(() => scrollTo(0, 0))
  const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']).analyze()
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target)}`)).toEqual([])
}
const file = (kind: string, setup: object) => ({ name: 'setup.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify({ openfmr: 'setup', kind, setup })) })
const fits = (page: Page) => page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)
const tested = { timeout: 30_000 } // a test runs when it is its turn
async function register(page: Page, name: string, email: string) {
  await page.getByLabel('Your name, or your company’s').fill(name)
  await page.getByLabel('Email address').fill(email)
  await page.getByRole('checkbox').check()
  await button(page, 'Become a contributor').click()
}
async function accept(page: Page, name: string) {
  await page.goto('/admin')
  await page.getByRole('link', { name }).click()
  await button(page, 'Accept').click()
  await expect(page.getByRole('heading', { name: 'Administration' })).toBeVisible()
}

test('a theme is tested with the versions it claims, reviewed, and only then live', async ({ page, browser }) => {
  await page.goto('/contribute')
  await button(page, people.contributor).click() // the login comes first, and the same page after it
  await expect(page.getByText('you get 75 % of every sale')).toBeVisible()
  await button(page, 'Become a contributor').click()
  await expect(page.getByText('This is needed.')).toBeVisible()
  await accessible(page)
  await register(page, 'Cora Looks', 'cora@example.org')

  await button(page, 'Send in something new').click()
  await page.getByLabel('File').setInputFiles({ name: 'x.json', mimeType: 'application/json', buffer: Buffer.from('{"a":1}') })
  await expect(page.getByText('A clinic could not use this file.')).toBeVisible()
  await page.getByLabel('Name', { exact: true }).fill('Night shift')
  await page.getByLabel('In one sentence').fill('A dark look for the night.')

  // The oldest version knows no text size, so the claim is wrong. The test finds out, and nobody reviews it.
  await page.getByLabel('File').setInputFiles(file('theme', { mode: 'dark', textSize: 115 }))
  await page.getByLabel('Works from OpenFMR version').selectOption('0.0.8')
  await button(page, 'Send in for review').click()
  await expect(page.getByText('Say what is new, with 3 to 1000 characters.')).toBeVisible()
  await page.getByLabel('What is new in this version').fill('The first version.')
  await accessible(page)
  await button(page, 'Send in for review').click()
  await expect(page.getByText('It was sent in. Now it is tested')).toBeVisible()
  await expect(row(page, 'Night shift')).toContainText('Did not pass the test', tested) // without a press
  await expect(row(page, 'Night shift')).toContainText('OpenFMR 0.0.8: does not work: textSize')
  await accessible(page)

  await button(page, 'New version').click()
  await page.getByLabel('File').setInputFiles(file('theme', { mode: 'dark', textSize: 115 }))
  await page.getByLabel('Version', { exact: true }).fill('1.0.1')
  await page.getByLabel('Works from OpenFMR version').selectOption('0.0.9')
  await page.getByLabel('What is new in this version').fill('The first version, for the right clinics.')
  await button(page, 'Send in for review').click()
  await expect(row(page, 'Night shift')).toContainText('Waits for review', tested)

  const visitor = await (await browser.newContext()).newPage()
  await visitor.goto('/')
  await expect(visitor.getByRole('heading', { name: 'Marketplace' })).toBeVisible()
  await expect(visitor.getByText('Night shift')).toHaveCount(0)

  const admin = await (await browser.newContext()).newPage()
  await login(admin, 'admin', '/admin')
  await admin.getByRole('link', { name: 'Night shift' }).click()
  await expect(admin.getByRole('cell', { name: 'dark' })).toBeVisible()
  await expect(admin.getByText('OpenFMR 0.0.9: works')).toBeVisible()
  await button(admin, 'Don’t accept').click()
  await expect(admin.getByText('Write a reason.')).toBeVisible()
  await accessible(admin)
  await button(admin, 'Accept').click()
  await expect(admin.getByText('Nothing waits.')).toBeVisible()

  await visitor.reload()
  await visitor.getByRole('link', { name: 'Night shift' }).click()
  await expect(visitor.getByText('OpenFMR 0.0.9 to 0.1.0')).toBeVisible()
  await visitor.getByLabel('Address of your clinic’s OpenFMR').fill('nowhere')
  await button(visitor, 'Go to my clinic').click()
  await expect(visitor.getByText('Write an address that begins with https')).toBeVisible()
  await accessible(visitor)
})

test('a new version needs a higher build and says what is new', async ({ page, browser }) => {
  await login(page, 'contributor', '/contribute')
  await button(page, 'New version').click()
  await page.getByLabel('File').setInputFiles(file('theme', { mode: 'dark' }))
  await page.getByLabel('Version', { exact: true }).fill('1.1')
  await page.getByLabel('Build number').fill('1')
  await page.getByLabel('What is new in this version').fill('Works in the oldest version too.')
  await page.getByLabel('Works from OpenFMR version').selectOption('0.0.8')
  await button(page, 'Send in for review').click()
  await expect(page.getByText('Write a whole number that is higher than every build before.')).toBeVisible()
  await page.getByLabel('Build number').fill('7')
  await button(page, 'Send in for review').click()
  await expect(row(page, 'Night shift')).toContainText('Waits for review', tested)
  const admin = await (await browser.newContext()).newPage()
  await login(admin, 'admin')
  await accept(admin, 'Night shift')
  await page.goto('/')
  await page.getByRole('link', { name: 'Night shift' }).click()
  await expect(page.getByText('1.1 (build 7)')).toBeVisible()
  await expect(page.getByText('Works in the oldest version too.')).toBeVisible()
})

test('a clinic pays with eSewa, and everybody sees their part of the money', async ({ page, browser, request }) => {
  await login(page, 'second', '/contribute')
  await register(page, 'Sol Flows', 'sol@example.org')
  await button(page, 'Send in something new').click()
  await page.getByLabel('File').setInputFiles(file('workflow', { types: [{ id: 'visit', steps: [{ id: 'all', parts: ['vitals', 'notes'] }] }] }))
  await page.getByLabel('Name', { exact: true }).fill('One quick step')
  await page.getByLabel('In one sentence').fill('Everything on one page.')
  await page.getByLabel('What is new in this version').fill('The first version.')
  await page.getByLabel('Price in NPR').fill('500')
  await expect(page.getByText(/You get NPR\s375\.00 of every sale/)).toBeVisible()
  await button(page, 'Send in for review').click()
  await expect(row(page, 'One quick step')).toContainText('Waits for review', tested)
  const admin = await (await browser.newContext()).newPage()
  await login(admin, 'admin')
  await accept(admin, 'One quick step')

  // As the app of a clinic asks. Its own test is with the clinic app.
  const headers = { Authorization: `Clinic ${'marketclinic'.repeat(3)}` }
  const { items } = await (await request.get('/api/market/items')).json()
  const item = items.find((i: { name: string }) => i.name === 'One quick step').id
  const back = new URL('/', page.url()).href // so that this test needs no clinic
  const { address } = await (await request.post('/api/market/clinic/order', { headers, data: { item, openfmr: '0.1.0', price: 50000, back } })).json()

  const buyer = await (await browser.newContext()).newPage()
  await buyer.goto(address)
  await expect(button(buyer, 'eSewa')).toBeVisible()
  await expect(button(buyer, 'ConnectIPS')).toBeVisible()
  await expect(button(buyer, 'Visa or Mastercard')).toBeVisible()
  await accessible(buyer)
  await button(buyer, 'ConnectIPS').click()
  await button(buyer, 'Leave without a result').click()
  await expect(buyer.getByText('We have no result of your payment yet.')).toBeVisible()
  await button(buyer, 'eSewa').click()
  await expect(buyer.getByRole('heading', { name: 'Practice payment with eSewa' })).toBeVisible()
  await button(buyer, 'Cancel').click()
  await expect(buyer.getByRole('heading', { name: 'Pay', exact: true })).toBeVisible()
  await buyer.setViewportSize({ width: 360, height: 740 })
  expect(await fits(buyer)).toBe(true)
  await button(buyer, 'eSewa').click()
  await button(buyer, 'Pay').click()
  await expect(buyer).toHaveURL(back) // the clinic
  const mine = await (await request.post('/api/market/clinic/items', { headers, data: { kind: 'workflow', openfmr: '0.1.0' } })).json()
  expect(mine.items.find((i: { id: string }) => i.id === item)).toMatchObject({ bought: true, ready: true })

  await page.reload()
  await expect(row(page, 'One quick step')).toContainText('375.00')
  await admin.goto('/admin')
  await expect(admin.getByText('Marketplace keeps (25 %)').locator('..')).toContainText('125.00')
  await expect(row(admin, 'eSewa, Payment number')).toContainText('not installed yet')
  await accessible(admin)
  await row(admin, 'sol@example.org').getByRole('button', { name: 'Write down a payout' }).click()
  await admin.getByLabel('Which bank transfer').fill('Transfer 17')
  await button(admin, 'Write down a payout').last().click()
  await expect(row(admin, 'wrote down a payout')).toContainText('375.00 NPR: Transfer 17')
  await page.reload()
  await expect(page.getByText('Paid to you').locator('..')).toContainText('375.00')
})

test('who contributes gets no administration, and a phone shows everything', async ({ page }) => {
  await login(page, 'contributor')
  await expect(page.getByRole('link', { name: 'Administration' })).toHaveCount(0)
  await page.goto('/admin')
  await expect(page.getByText('You are not allowed to do this.')).toBeVisible()
  await page.setViewportSize({ width: 360, height: 740 })
  for (const path of ['/', '/contribute']) {
    await page.goto(path)
    await expect(page.getByRole('heading', { level: 1 })).toBeVisible()
    await expect(page.getByText('Loading…')).toHaveCount(0)
    expect(await fits(page), path).toBe(true)
    await accessible(page)
  }
  await page.goto('/')
  expect((await page.getByRole('link', { name: 'Night shift' }).boundingBox())!.height, 'a name fits on one line').toBeLessThan(40)
  await page.getByLabel('Price').selectOption('Only free')
  await expect(page.getByRole('link', { name: 'Night shift' })).toBeVisible()
  await expect(page.getByRole('link', { name: 'One quick step' })).toHaveCount(0)
})
