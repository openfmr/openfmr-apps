import AxeBuilder from '@axe-core/playwright'
import { expect, test, type Page } from '@playwright/test'
import { execFileSync } from 'node:child_process'

// These run in order on one engine, which is empty at first.
test.describe.configure({ mode: 'serial' })

const engine = 'http://127.0.0.1:8092'

async function login(page: Page) {
  await page.goto('/')
  await page.getByRole('button', { name: 'Start practising' }).click()
  await expect(page.getByRole('heading', { name: 'Patients' })).toBeFocused()
}

async function save(patients: object[]) {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  for (const patient of patients) {
    const answer = await fetch(`${engine}/demo/fhir/Patient`, {
      method: 'POST',
      headers: { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' },
      body: JSON.stringify({ resourceType: 'Patient', ...patient }),
    })
    expect(answer.status).toBe(201)
  }
}

async function accessible(page: Page) {
  const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']).analyze()
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target)}`)).toEqual([])
}

const compose = (...args: string[]) => execFileSync('docker', ['compose', '-f', 'compose.test.yaml', ...args], { cwd: `${import.meta.dirname}/../..`, stdio: 'ignore' })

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
  const people = page.getByRole('list', { name: 'Patients found' }).getByRole('listitem')
  await expect(people).toHaveCount(20)
  await page.getByRole('button', { name: 'Show more' }).click()
  await expect(people).toHaveCount(26)
  await expect(page.getByRole('button', { name: 'Show more' })).toBeHidden()

  const search = page.getByLabel('Find a patient')
  await search.fill('आशा राई')
  await expect(people).toHaveCount(1)
  await expect(people).toContainText('Born April 1990 · Female')
  await search.fill('王')
  await expect(people).toHaveText(['王秀英'])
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
  await expect(page.getByRole('listitem').first()).toBeVisible()
  // A name in another script starts at the same edge as the rest of the page.
  const name = (await page.getByText('Number22').boundingBox())!
  expect(name.x + name.width).toBeGreaterThan(290)
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(320)
  await accessible(page)
})

test('log out', async ({ page }) => {
  await login(page)
  await page.getByRole('button', { name: 'Log out' }).click()
  await expect(page.getByRole('heading', { name: 'Welcome' })).toBeVisible()
  expect((await page.request.post('/api/patients/search', { data: {} })).status()).toBe(401)
})

test('explains when the engine is down, and works again afterwards', async ({ page }) => {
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
  await expect(page.getByRole('listitem')).toHaveCount(1)
})
