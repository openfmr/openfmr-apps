import { expect, test, type Page } from '@playwright/test'
import { randomUUID } from 'node:crypto'
import { accessible, login } from './help'

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const field = (page: Page, name: string) => page.getByRole('textbox', { name, exact: true })
const row = (page: Page, name: string) => page.getByRole('row', { name: new RegExp(name) })

test('an administrator adds and changes somebody, and switches off who left', async ({ page }) => {
  await login(page)
  await page.goto('/setup/staff/new')
  await button(page, 'Save').click()
  await expect(page.getByText('Type a name.')).toBeVisible()
  await expect(field(page, 'Name')).toBeFocused()
  await accessible(page)
  await page.keyboard.type('Staffan Example')
  await field(page, 'What they do').fill('Midwife')
  await field(page, 'Login code').fill('staffan-login')
  await page.getByRole('checkbox', { name: 'Can be booked' }).check()
  await button(page, 'Save').click()
  await expect(row(page, 'Staffan Example').getByRole('cell')).toHaveText(['Midwife', 'Yes', 'Yes'])
  await accessible(page)

  // Nobody else gets the same login.
  await page.getByRole('link', { name: 'Add a person' }).click()
  await field(page, 'Name').fill('Staffan Second')
  await field(page, 'Login code').fill('staffan-login')
  await button(page, 'Save').click()
  await expect(page.getByRole('alert')).toContainText('has this login already')
  await field(page, 'Login code').fill('')
  await button(page, 'Save').click()
  await expect(row(page, 'Staffan Second')).toContainText('No')

  await page.getByRole('link', { name: 'Staffan Example' }).click()
  await page.getByRole('checkbox', { name: 'No longer works here' }).check()
  await expect(page.getByText('end their login at the login server')).toBeVisible()
  await button(page, 'Save').click()
  await expect(row(page, 'Staffan Example')).toContainText('No longer works here')
  const { people } = await (await page.request.get('/api/staff')).json()
  const names = people.map((p: { name: string }) => p.name)
  expect(names).toContain('Staffan Second')
  expect(names).not.toContain('Staffan Example')
})

test('two administrators change the same person: the second is told', async ({ page, browser }) => {
  await login(page)
  const id = randomUUID()
  const person = { version: '', name: 'Stafford Example', work: '', bookable: false, left: false, login: '' }
  expect((await page.request.put(`/api/staff/${id}`, { data: person })).status()).toBe(200)
  const other = await (await browser.newContext()).newPage()
  await login(other)
  for (const p of [page, other]) await p.goto(`/setup/staff/${id}`)
  await field(page, 'What they do').fill('Nurse')
  await field(other, 'What they do').fill('Doctor')
  await button(page, 'Save').click()
  await expect(row(page, 'Stafford Example')).toContainText('Nurse')
  await button(other, 'Save').click()
  await expect(other.getByRole('alert')).toContainText('Someone else changed this')
  await button(other, 'Try again').click()
  await expect(field(other, 'What they do')).toHaveValue('Nurse')
})

test('whoever may not change it sees no logins and saves nothing, and it works on a phone from right to left', async ({ page }) => {
  await login(page, 'doctor')
  expect((await page.request.get('/api/staff/all')).status()).toBe(403)
  expect((await page.request.put(`/api/staff/${randomUUID()}`, { data: { version: '', name: 'X', work: '', bookable: false, left: false, login: '' } })).status()).toBe(403)
  await page.goto('/setup/staff')
  await expect(page.getByRole('alert')).toContainText('You are not allowed')
  await page.setViewportSize({ width: 360, height: 740 })
  await page.context().clearCookies()
  await login(page)
  await page.getByRole('combobox', { name: 'Language' }).selectOption('ar')
  for (const place of ['/setup/staff', '/setup/staff/new']) {
    await page.goto(place)
    await expect(page.getByRole('main').getByRole('heading', { level: 1 })).toBeVisible()
    await accessible(page)
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), place).toBe(true)
  }
})
