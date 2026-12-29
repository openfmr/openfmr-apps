import { expect, test } from '@playwright/test'
import { accessible, compose, engine, login, save } from './help'

// This file comes first, because the engine is empty only then. Its tests run in order.
test.describe.configure({ mode: 'serial' })

test('log in and see an empty patient list, without the token reaching the browser', async ({ page, context }) => {
  const seen: string[] = []
  page.on('response', async (r) => {
    if (r.url().includes('/api/')) seen.push(JSON.stringify(await r.allHeaders()) + (await r.text().catch(() => '')))
  })
  await page.goto('/')
  await expect(page.getByText('Use made-up people only')).toBeVisible()
  await accessible(page)
  await login(page)
  await expect(page.getByText('No patients yet')).toBeVisible()
  await accessible(page)

  const cookies = await context.cookies()
  expect(cookies).toHaveLength(1)
  expect(cookies[0]).toMatchObject({ httpOnly: true, sameSite: 'Lax' })
  expect(seen.length).toBeGreaterThan(2)
  expect(seen.join() + cookies[0]!.value).not.toContain('eyJ') // how every such token begins
})

test('find patients by name in several scripts, page by page', async ({ page }) => {
  await save([
    ...Array.from({ length: 23 }, (_, i) => ({ name: [{ family: 'Example', given: [`Number${i}`] }] })),
    { name: [{ family: 'राई', given: ['आशा'] }], birthDate: '1990-04', gender: 'female' },
    { name: [{ text: '王秀英', family: '王', given: ['秀英'] }] },
    { name: [{ text: '<img src=x onerror=alert(1)>' }] },
  ])
  const addresses: string[] = []
  page.on('request', (r) => addresses.push(decodeURIComponent(r.url())))
  await login(page)
  const people = page.getByRole('table', { name: 'Patients found' }).locator('tbody tr')
  await expect(people).toHaveCount(20)
  await page.getByRole('button', { name: 'Show more' }).click()
  await expect(people).toHaveCount(26)
  await expect(page.getByRole('button', { name: 'Show more' })).toBeHidden()

  const search = page.getByLabel('Find a patient')
  await search.fill('आशा राई')
  await expect(people).toHaveCount(1)
  await expect(people).toHaveText(/April 1990\s*Female/)
  await search.fill('王')
  await expect(people).toContainText(['王秀英'])
  await search.fill('nobody, example')
  await expect(page.getByText('Nobody found with this name')).toBeVisible()
  expect(addresses.join()).not.toMatch(/आशा|王|nobody/)
})

test('works in a right-to-left language on a phone, and remembers it', async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 })
  await login(page)
  await page.getByLabel('Language').selectOption('ar')
  await expect(page.locator('html')).toHaveAttribute('dir', 'rtl')
  await page.reload()
  await expect(page.getByRole('heading', { name: 'المرضى' })).toBeVisible()
  await expect(page.locator('tbody tr').first()).toBeVisible()
  // A name in another script starts at the same edge as the rest of the page.
  const name = (await page.getByText('Number22').boundingBox())!
  expect(name.x + name.width).toBeGreaterThan(290)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320)
  await accessible(page)
})

test('someone without permission is told so, and sees no patients', async ({ page }) => {
  await login(page, 'nobody')
  await expect(page.getByRole('alert')).toContainText('You are not allowed to do this')
  await expect(page.locator('tbody tr')).toHaveCount(0)
  await login(page, 'reader')
  await expect(page.locator('tbody tr').first()).toBeVisible()
})

test('every address shows its own screen', async ({ page }) => {
  await login(page)
  for (const [path, heading] of [['/patients/new', 'New patient'], ['/patients/p1', 'Patient'], ['/patients/p1/edit', 'Change details'], ['/visits/v1', 'Visit'], ['/patients/a%20b', 'This page does not exist'], ['/settings', 'Settings'], ['/other', 'This page does not exist']]) {
    await page.goto(path!)
    await expect(page.getByRole('heading', { name: heading, level: 1, exact: true })).toBeFocused()
    await accessible(page)
  }
  await page.getByRole('link', { name: 'Go to patients' }).click()
  await expect(page.getByRole('heading', { name: 'Patients' })).toBeFocused()
})

test('a person can choose dark colours and spacing, in every language', async ({ page }) => {
  await login(page)
  await page.getByRole('link', { name: 'Settings' }).click()
  const paper = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor)
  const before = await paper()
  await page.getByRole('radio', { name: 'Dark' }).check()
  await page.getByRole('radio', { name: 'Compact' }).check()
  expect(await paper()).not.toBe(before)
  await accessible(page)
  await page.reload()
  await expect(page.getByRole('radio', { name: 'Dark' })).toBeChecked()
  await page.getByRole('radio', { name: 'As the clinic has it' }).first().check()
  expect(await paper()).toBe(before)
})

test('what someone typed is still there after their login ended', async ({ page, context }) => {
  await login(page)
  await page.getByLabel('Find a patient').fill('Number7')
  await expect(page.locator('tbody tr')).toHaveCount(1)
  await context.clearCookies()
  await page.getByLabel('Find a patient').fill('Number8')
  await expect(page.getByText('You were logged out')).toBeVisible()
  await expect(page.getByLabel('Find a patient')).toBeHidden()
  await page.getByRole('button', { name: 'Start practising' }).click()
  await expect(page.getByLabel('Find a patient')).toHaveValue('Number8')
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.locator('tbody tr')).toHaveCount(1)
})

test('log out', async ({ page }) => {
  await login(page)
  await page.getByRole('button', { name: 'Log out' }).click()
  await expect(page.getByRole('heading', { name: 'Log in' })).toBeVisible()
  expect((await page.request.post('/api/patients/search', { data: {} })).status()).toBe(401)
})

test('explains when the engine is down, and works again afterwards @stops-engine', async ({ page }) => {
  test.setTimeout(120_000)
  await login(page)
  try {
    compose('stop', 'engine')
    await page.getByLabel('Find a patient').fill('exam')
    await expect(page.getByRole('alert')).toContainText('can’t be reached right now', { timeout: 20_000 })
    await accessible(page)
  } finally {
    compose('start', 'engine')
  }
  await expect.poll(() => fetch(`${engine}/readyz`).then((r) => r.ok, () => false), { timeout: 60_000 }).toBe(true)
  // The practice login makes a new key each time the engine starts, so old sessions end.
  await page.getByRole('button', { name: 'Try again' }).click()
  await expect(page.getByText('You were logged out')).toBeVisible()
  await page.getByRole('button', { name: 'Start practising' }).click()
  await page.getByLabel('Find a patient').fill('Number7')
  await expect(page.locator('tbody tr')).toHaveCount(1)
})
