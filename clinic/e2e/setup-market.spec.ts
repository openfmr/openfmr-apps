import { expect, test, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { accessible, engine, enginePort, login } from './help'

// These change the look for everybody, so they run after the other files, one by one.
test.describe.configure({ mode: 'serial' })

const market = `http://127.0.0.1:${enginePort + 5}`
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const row = (page: Page, text: string) => page.getByRole('row').filter({ hasText: text })
const background = (page: Page) => page.evaluate(() => getComputedStyle(document.body).backgroundColor)

/** Does something at the marketplace, as somebody there. */
async function as(who: string) {
  const { headers } = await fetch(`${market}/api/login/practice`, { method: 'POST', body: JSON.stringify({ as: who }) })
  const Cookie = headers.get('set-cookie')!.split(';')[0]!
  return async (method: string, path: string, body?: object) => {
    const answer = await fetch(market + path, { method, headers: { Cookie }, body: body && JSON.stringify(body) })
    expect(answer.status, path).toBe(200)
    return answer.json()
  }
}
const run = Date.now().toString(36)
const free = `Clinic dark ${run}`
const paid = `Clinic large ${run}`
const old = `Clinic old ${run}`

/** Sends something in and has it approved. The marketplace's own tests may use the other people at the same time. */
async function offer(name: string, price: number, setup: object, build = 1, to = '0.1.0') {
  const admin = await as('admin')
  const find = async () => (await admin('GET', '/api/market/mine')).items.find((i: { versions: { name: string }[] }) => i.versions[0]!.name === name)?.id
  const id = await find()
  await admin('POST', `/api/market/mine${id ? `/${id}` : ''}`, { kind: 'theme', name, summary: 'Only for this test.', about: '', notes: `News of build ${build}.`, price, setup, label: `${build}.0`, build, from: '0.0.9', to })
  const found = await find()
  // The marketplace tests it first, by itself.
  await expect.poll(async () => (await admin('GET', '/api/market/mine')).items.find((i: { id: string }) => i.id === found)?.versions[0].state, { timeout: 30_000 }).toBe('waiting')
  await admin('POST', `/api/market/admin/versions/${found}/${build}`, { approve: true, why: '' })
  return found as string
}
async function forget() {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  for (const id of ['clinic-theme', 'clinic-theme-draft']) await fetch(`${engine}/demo/fhir/Basic/${id}`, { method: 'DELETE', headers: { Authorization: `Bearer ${access_token}` } })
}
let paidId = ''
test.beforeAll(async () => {
  await forget()
  await (await as('admin'))('PUT', '/api/market/me', { name: `Maker ${run}`, about: '', contact: 'maker@example.org', agreed: true })
  await offer(free, 0, { mode: 'dark' })
  paidId = await offer(paid, 50000, { textSize: 115 })
  await offer(old, 0, { corner: 0 }, 1, '0.0.9')
})
test.afterAll(async ({ browser }) => {
  await forget()
  const page = await browser.newPage()
  await login(page) // the app sees that the usual look counts again
  await page.close()
})
async function open(page: Page) {
  await login(page)
  await page.getByRole('link', { name: 'Clinic setup' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Name, logo and colours' }).click()
}

test('something free installs and works at once, and the clinic keeps its name', async ({ page }) => {
  await open(page)
  const before = await background(page)
  await expect(row(page, old)).toContainText('Works with OpenFMR 0.0.9 to 0.0.9, not with yours.')
  await expect(row(page, old).getByRole('button')).toHaveCount(0)
  await page.getByLabel('Name of the clinic').fill('Market Clinic')
  await expect(button(page, `Install ${free}`)).toBeDisabled() // or what is typed would be lost
  await button(page, 'Switch on').click()
  await button(page, 'Switch on now').click()
  await expect(page.getByText('Screens that are open now change')).toBeVisible()
  await button(page, `Install ${free}`).click()
  await expect(page.getByText(`“${free}” 1.0 is installed, and works for everybody now.`)).toBeVisible()
  await expect(row(page, free)).toContainText('Installed: version 1.0')
  await expect(page.getByLabel('Name of the clinic')).toHaveValue('Market Clinic')
  await expect.poll(() => background(page)).not.toBe(before)
  await accessible(page)

  // The file holds the look, but not the clinic's name.
  const [saved] = await Promise.all([page.waitForEvent('download'), button(page, 'Save as a file').click()])
  expect(JSON.parse(readFileSync(await saved.path(), 'utf8'))).toEqual({ openfmr: 'setup', kind: 'theme', setup: { mode: 'dark' } })
})

test('who pays comes back, and it is installed by itself', async ({ page }) => {
  await login(page)
  await page.goto(`/setup/theme?install=${paidId}`) // as the marketplace's own page sends them
  await expect(row(page, paid)).toContainText('You chose this')
  await button(page, `Buy and install ${paid}`).click()
  await expect(page.getByRole('heading', { name: 'Pay', exact: true })).toBeVisible()
  expect(page.url()).toContain(market)
  await button(page, 'ConnectIPS').click()
  await button(page, 'Pay').click()
  await expect(page.getByText(`“${paid}” 1.0 is installed, and works for everybody now.`)).toBeVisible()
  await expect(row(page, paid)).toContainText('Bought')
  await expect(page.getByLabel('Name of the clinic')).toHaveValue('Market Clinic')
  await accessible(page)
})

test('whoever bought it stays with their version or updates', async ({ page }) => {
  await offer(paid, 60000, { textSize: 110 }, 2)
  await open(page)
  await expect(row(page, paid)).toContainText('Installed: version 1.0')
  await expect(row(page, paid)).toContainText('News of build 2.')
  await button(page, `Install ${free} again`).click()
  await expect(row(page, free)).toContainText('Installed: version 1.0')
  await button(page, `Install ${paid} again`).click()
  await expect(page.getByText(`“${paid}” 1.0 is installed`)).toBeVisible()
  await button(page, `Update ${paid}`).click()
  await expect(page.getByText(`“${paid}” 2.0 is installed`)).toBeVisible()
  await expect(row(page, paid)).toContainText('Installed: version 2.0')
})

test('a file changes only the draft, and one with something wrong changes nothing', async ({ page }) => {
  await login(page)
  await page.goto('/setup/theme')
  const choose = (content: object) => page.getByLabel('Open a file').setInputFiles({ name: 'other.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(content)) })
  await choose({ openfmr: 'setup', kind: 'workflow', setup: { types: [] } })
  await expect(page.getByText('This file is for another part of the setup.')).toBeVisible()
  await choose({ hello: 1 })
  await expect(page.getByText('This is not a file with a setup.')).toBeVisible()
  await choose({ openfmr: 'setup', kind: 'theme', setup: { light: { text: '#ffffff' } } })
  await expect(page.getByText('This app can’t use it. Nothing was changed.')).toBeVisible()
  await expect(button(page, 'Switch on')).toHaveCount(0)
  await choose({ openfmr: 'setup', kind: 'theme', setup: { mode: 'light' } })
  await expect(page.getByText('“other.json” is on this screen now. Nothing changed for the clinic yet.')).toBeVisible()
  await expect(button(page, 'Switch on')).toBeVisible()
})

test('who may not change the setup gets nothing from the marketplace', async ({ page }) => {
  await login(page, 'nurse')
  expect((await page.request.get('/api/market/theme')).status()).toBe(403)
  for (const what of ['buy', 'install']) expect((await page.request.post(`/api/market/theme/${what}`, { data: { id: 'x' } })).status()).toBe(403)
})
