import { expect, test, type Page } from '@playwright/test'
import { readFileSync } from 'node:fs'
import { accessible, engine, enginePort, login } from './help'

// These change the look for everybody, so they run after the other files, one by one.
test.describe.configure({ mode: 'serial' })

const market = `http://127.0.0.1:${enginePort + 5}`
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

/** Does something at the marketplace, as somebody there. */
async function as(who: string) {
  const { headers } = await fetch(`${market}/api/login/practice`, { method: 'POST', body: JSON.stringify({ as: who }) })
  const Cookie = headers.get('set-cookie')!.split(';')[0]!
  return async (method: string, path: string, body?: object) => {
    const answer = await fetch(market + path, { method, headers: { Cookie }, body: body && JSON.stringify(body) })
    expect(answer.status, `${path}`).toBe(200)
    return answer.json()
  }
}
const background = (page: Page) => page.evaluate(() => getComputedStyle(document.body).backgroundColor)
const run = Date.now().toString(36)
const free = `Clinic dark ${run}`
const paid = `Clinic large ${run}`
let code = ''

async function forget() {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  for (const id of ['clinic-theme', 'clinic-theme-draft']) await fetch(`${engine}/demo/fhir/Basic/${id}`, { method: 'DELETE', headers: { Authorization: `Bearer ${access_token}` } })
}
test.beforeAll(async () => {
  await forget()
  const [admin, buyer] = [await as('admin'), await as('buyer')]
  // The marketplace's own tests may register the others at the same time.
  await admin('PUT', '/api/market/me', { name: `Maker ${run}`, about: '', contact: 'maker@example.org', agreed: true })
  const made = async (name: string, price: number, setup: object) => {
    await admin('POST', '/api/market/mine', { kind: 'theme', name, summary: 'Only for this test.', about: '', notes: '', price, setup })
    const { items } = await admin('GET', '/api/market/mine')
    const { id } = items.find((i: { versions: { name: string }[] }) => i.versions[0]!.name === name)
    await admin('POST', `/api/market/admin/versions/${id}/1`, { approve: true, why: '' })
    return id as string
  }
  await made(free, 0, { mode: 'dark' })
  const id = await made(paid, 50000, { textSize: 115 })
  const { address } = await buyer('POST', `/api/market/items/${id}/buy`, { method: 'card', price: 50000 })
  await fetch(`${address}/pay`, { method: 'POST', redirect: 'manual' })
  await fetch(`${market}/pay/return?source_reference=${(await buyer('GET', '/api/market/purchases')).purchases[0].id}`, { redirect: 'manual' })
  code = (await buyer('GET', '/api/market/purchases')).purchases[0].code
})
test.afterAll(async ({ browser }) => {
  await forget()
  const page = await browser.newPage()
  await login(page) // the app sees that the usual look counts again
  await page.close()
})

test('an administrator uses a free theme and a bought one, and the clinic keeps its name', async ({ page }) => {
  await login(page)
  await page.getByRole('link', { name: 'Clinic setup' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Name, logo and colours' }).click()
  await page.getByLabel('Name of the clinic').fill('Market Clinic')
  const before = await background(page)
  await button(page, `Use ${free}`).click()
  await expect(page.getByText(`“${free}” is on this screen now.`)).toBeVisible()
  await expect(page.getByLabel('Name of the clinic')).toHaveValue('Market Clinic')
  expect(await background(page)).toBe(before) // nothing changed yet
  await accessible(page)

  // The file holds the look, but not the clinic's name.
  const [saved] = await Promise.all([page.waitForEvent('download'), button(page, 'Save as a file').click()])
  expect(JSON.parse(readFileSync(await saved.path(), 'utf8'))).toEqual({ openfmr: 'setup', kind: 'theme', setup: { mode: 'dark' } })

  await button(page, `Use ${paid}`).click()
  await page.getByLabel('Code of your purchase').fill('wrong')
  await button(page, 'Use').click()
  await expect(page.getByText('This code doesn’t fit.')).toBeVisible()
  await accessible(page)
  await page.getByLabel('Code of your purchase').fill(code)
  await button(page, 'Use').click()
  await expect(page.getByText(`“${paid}” is on this screen now.`)).toBeVisible()

  await page.getByLabel('Open a file').setInputFiles(await saved.path().then((path) => ({ name: 'mine.json', mimeType: 'application/json', buffer: readFileSync(path) })))
  await expect(page.getByText('“mine.json” is on this screen now.')).toBeVisible()
  await button(page, 'Switch on').click()
  await button(page, 'Switch on now').click()
  await expect(page.getByText('Screens that are open now change')).toBeVisible()
  await expect(page.getByText('Market Clinic').first()).toBeVisible()
  await expect.poll(() => background(page)).not.toBe(before)
})

test('a file for something else or with something wrong changes nothing', async ({ page }) => {
  await login(page)
  await page.goto('/setup/theme')
  const open = (content: object) => page.getByLabel('Open a file').setInputFiles({ name: 'other.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify(content)) })
  await open({ openfmr: 'setup', kind: 'workflow', setup: { types: [] } })
  await expect(page.getByText('This file is for another part of the setup.')).toBeVisible()
  await open({ hello: 1 })
  await expect(page.getByText('This is not a file with a setup.')).toBeVisible()
  await open({ openfmr: 'setup', kind: 'theme', setup: { light: { text: '#ffffff' } } })
  await expect(page.getByText('This app can’t use it. Nothing was changed.')).toBeVisible()
  await expect(button(page, 'Switch on')).toHaveCount(0)
})

test('who may not change the setup gets nothing from the marketplace', async ({ page }) => {
  await login(page, 'nurse')
  expect((await page.request.get('/api/market/theme')).status()).toBe(403)
  expect((await page.request.post('/api/market/theme/take', { data: { id: 'x', code: '' } })).status()).toBe(403)
})
