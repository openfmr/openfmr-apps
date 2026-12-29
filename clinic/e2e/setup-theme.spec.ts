import { expect, test, type Page } from '@playwright/test'
import { spawn } from 'node:child_process'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:http'
import type { AddressInfo } from 'node:net'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { accessible, engine, enginePort, login } from './help'

// These change the look for everybody, so they run alone, and the usual look is back at the end.
test.describe.configure({ mode: 'serial' })

const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const name = (page: Page) => page.getByRole('textbox', { name: 'Name of the clinic' })
const accent = (page: Page) => page.getByRole('textbox', { name: /^Main buttons and links, as a value/ })
const variable = (page: Page, v: string) => page.evaluate((v) => getComputedStyle(document.documentElement).getPropertyValue(v).trim(), v)
const preview = (page: Page) => page.locator('.look-preview')
const logoHeight = (page: Page) => preview(page).locator('canvas').evaluate((c: HTMLCanvasElement) => c.height)

async function open(page: Page) {
  await page.getByRole('link', { name: 'Clinic setup' }).click()
  await page.getByRole('main').getByRole('link', { name: 'Name, logo and colours' }).click()
  await expect(name(page)).toBeVisible()
}
async function switchOn(page: Page) {
  await button(page, 'Switch on').click()
  await button(page, 'Switch on now').click()
  await expect(page.getByText('Screens that are open now change when they are opened again.')).toBeVisible()
}
async function record(method: string, id: string, body?: object) {
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  return fetch(`${engine}/demo/fhir/Basic/${id}`, { method, body: body && JSON.stringify(body), headers: { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' } })
}
const holding = (setup: string) => ({ resourceType: 'Basic', id: 'clinic-theme', code: { text: 'theme' }, extension: [{ url: 'https://openfmr.com/fhir/clinic-setup', valueString: setup }] })
// Only in the engine of the tests: the usual look, whatever a test before left.
const putBack = async ({ browser }: { browser: import('@playwright/test').Browser }) => {
  await record('DELETE', 'clinic-theme-draft')
  expect((await record('PUT', 'clinic-theme', holding('{}'))).ok).toBe(true)
  const page = await browser.newPage()
  await login(page) // so that the server reads it
  await expect(page.getByRole('banner')).toContainText('OpenFMR Clinic')
  await page.close()
}
test.beforeAll(putBack)
test.afterAll(putBack)

/** A picture that the browser itself made. */
const picture = async (page: Page, width: number, height: number, type = 'image/png') =>
  Buffer.from(await page.evaluate(({ width, height, type }) => {
    const canvas = Object.assign(document.createElement('canvas'), { width, height })
    const c = canvas.getContext('2d')!
    c.fillStyle = '#7a1fa2'
    c.fillRect(0, 0, width, height)
    return canvas.toDataURL(type).split(',')[1]!
  }, { width, height, type }), 'base64')

test('an administrator changes name, logo and colours, and everybody sees them without a restart', async ({ page, browser }) => {
  const refused: string[] = []
  page.on('console', (m) => m.type() === 'error' && refused.push(m.text())) // such as what the page rules forbid
  await login(page)
  await open(page)
  await accessible(page)
  await name(page).fill('Riverside Example')
  await page.getByLabel('Logo', { exact: true }).setInputFiles({ name: 'photo.jpg', mimeType: 'image/jpeg', buffer: await picture(page, 3000, 2000, 'image/jpeg') })
  await expect(page.getByText('The logo is in the preview.')).toBeVisible()
  await accent(page).fill('#7A1FA2')
  await expect(preview(page)).toContainText('Riverside Example')
  await expect.poll(() => logoHeight(page)).toBe(160) // drawn anew, and smaller
  expect(await preview(page).evaluate((e) => getComputedStyle(e).getPropertyValue('--accent'))).toBe('#7a1fa2')
  expect(await variable(page, '--accent')).toBe('#0b5c66') // only the preview changed
  await accessible(page)
  await button(page, 'Save draft').click()
  await expect(page.getByText('Only administrators see it')).toBeVisible()

  // Nobody sees a draft, also not before a login.
  const desk = await (await browser.newContext()).newPage()
  await desk.goto('/')
  await expect(desk.getByRole('heading', { name: 'Log in' })).toBeVisible()
  await expect(desk.getByRole('banner')).not.toContainText('Riverside')

  await switchOn(page)
  await expect(page.getByRole('banner')).toContainText('Riverside Example')
  await expect.poll(() => variable(page, '--accent')).toBe('#7a1fa2')

  // Now the login screen has it, but nothing else is open to the public.
  await desk.goto('/')
  await expect(desk.getByRole('banner')).toContainText('Riverside Example')
  await expect.poll(() => desk.locator('.brand img').evaluate((i: HTMLImageElement) => i.naturalHeight)).toBe(160)
  expect(await variable(desk, '--accent')).toBe('#7a1fa2')
  await expect(desk).toHaveTitle('Log in – Riverside Example')
  await accessible(desk)
  expect((await desk.request.get('/api/setup/theme')).status()).toBe(401)
  expect((await desk.request.get('/api/setup')).status()).toBe(401)
  expect((await desk.request.post('/api/look/check', { data: {} })).status()).toBe(401)

  await login(desk, 'staff')
  await expect(desk.getByRole('banner')).toContainText('Riverside Example')
  expect(refused).toEqual([])
})

test('a colour that is hard to read is explained and refused, and a near one is suggested', async ({ page }) => {
  await login(page)
  await open(page)
  await accent(page).fill('#ffee00')
  await expect(page.getByText('Some colours are hard to read')).toBeVisible()
  await expect(page.getByText('Light: “Main buttons and links” is hard to see on “Background”.')).toBeVisible()
  await button(page, 'Save draft').click()
  await expect(page.getByRole('alert')).toContainText('Something needs to be corrected')
  await page.getByRole('button', { name: /^Use #\w{6} for “Main buttons and links” \(Light\)$/ }).press('Enter')
  await expect(page.getByText('All colours can be read.')).toBeVisible()
  await expect(page.locator(':focus')).toContainText('All colours can be read.')
  await expect(accent(page)).toHaveValue(/^#[4-9]\w[4-9]\w00$/) // still a yellow
  await accent(page).fill('red')
  await expect(page.getByText('Write a value such as #0b5c66.')).toBeVisible()
  await button(page, 'Use the usual colour for Main buttons and links').click()
  await expect(accent(page)).toBeFocused()
  await expect(accent(page)).toHaveValue('#0b5c66')
  await button(page, 'Undo changes').click()
})

test('only pictures are taken as a logo, and it can be removed again', async ({ page }) => {
  await login(page)
  await open(page)
  await button(page, 'Usual look').click()
  const file = page.getByLabel('Logo', { exact: true })
  for (const [mimeType, text] of [['image/svg+xml', '<svg xmlns="http://www.w3.org/2000/svg"/>'], ['image/png', '<script>alert(1)</script>']]) {
    await file.setInputFiles({ name: 'logo.png', mimeType: mimeType!, buffer: Buffer.from(text!) })
    await expect(page.getByText('This picture can’t be used.')).toBeVisible()
  }
  await file.setInputFiles({ name: 'logo.png', mimeType: 'image/png', buffer: await picture(page, 90, 30) })
  await expect(page.getByText('The logo is in the preview.')).toBeVisible()
  await expect(page.getByText('This picture can’t be used.')).toHaveCount(0)
  await button(page, 'Use the usual logo').click()
  await expect(file).toBeFocused()
  await expect(preview(page).locator('canvas')).toHaveCount(0)
  await button(page, 'Undo changes').click()
  // Without the screen, the server looks at the content as well.
  const { draft } = await (await page.request.get('/api/setup/theme')).json()
  const svg = await page.request.put('/api/setup/theme/draft', { data: { setup: { logo: Buffer.from('<svg/>').toString('base64') }, version: draft.version ?? '' } })
  expect(svg.status()).toBe(422)
  expect(await svg.json()).toEqual({ code: 'invalid', fields: [{ name: 'logo', code: 'invalid' }] })
})

test('goes back to the usual look, and to an earlier one with its logo', async ({ page }) => {
  await login(page)
  await open(page)
  await button(page, 'Usual look').click()
  await switchOn(page)
  await expect(page.getByRole('banner')).toContainText('OpenFMR Clinic')
  await expect.poll(() => variable(page, '--accent')).toBe('#0b5c66')
  await page.getByRole('row', { name: /Riverside Example · Logo · Colours: 1/ }).first().getByRole('button').click()
  await expect(name(page)).toHaveValue('Riverside Example')
  await expect.poll(() => logoHeight(page)).toBe(160)
  await button(page, 'Undo changes').click()
  for (const start of ['Dark', 'Larger and roomier']) {
    await button(page, start).click()
    await expect(button(page, 'Switch on')).toBeVisible()
    await expect(page.getByText('All colours can be read.')).toBeVisible()
  }
  await button(page, 'Undo changes').click()
})

test('the screen stays readable with a font that has only signs', async ({ page }) => {
  await login(page)
  await open(page)
  await page.getByRole('textbox', { name: 'Font', exact: true }).fill('Webdings')
  await expect.poll(() => preview(page).evaluate((e) => getComputedStyle(e).fontFamily)).toContain('Webdings')
  await switchOn(page)
  await page.reload()
  await expect(name(page)).toBeVisible()
  expect(await variable(page, '--font')).toBe('system-ui, sans-serif')
  // Also the way there: the list of setups.
  await page.getByRole('link', { name: 'Clinic setup' }).click()
  await expect(page.getByRole('heading', { level: 1, name: 'Clinic setup' })).toBeVisible()
  expect(await variable(page, '--font')).toBe('system-ui, sans-serif')
  await page.getByRole('link', { name: 'Patients' }).click()
  await expect.poll(() => variable(page, '--font')).toContain('Webdings')
  await open(page)
  await button(page, 'Usual look').click()
  await switchOn(page)
  await page.getByRole('link', { name: 'Patients' }).click()
  await expect.poll(() => page.evaluate(() => getComputedStyle(document.body).fontFamily)).toBe('system-ui, sans-serif')
})

test('a broken look never stops the clinic, and an administrator can repair it', async ({ page }) => {
  // Saved by another program: a dark text on a dark page.
  expect((await record('PUT', 'clinic-theme', holding('{"name":"Broken","light":{"page":"#000000"}}'))).ok).toBe(true)
  await login(page)
  await expect(page.getByText('own look is damaged')).toBeVisible()
  await expect(page.getByRole('banner')).toContainText('OpenFMR Clinic')
  expect(await variable(page, '--page')).toBe('#eef0f1')
  await open(page)
  await switchOn(page) // the usual one, which this screen shows
  await expect(page.getByText('own look is damaged')).toHaveCount(0)
})

test('someone without the right can’t change the look, but sees it', async ({ page }) => {
  await login(page)
  const read = async () => (await page.request.get('/api/setup/theme')).json()
  const before = await read()
  const kept = await page.request.put('/api/setup/theme/draft', { data: { setup: { name: 'Not yet' }, version: before.draft.version ?? '' } })
  expect(kept.status()).toBe(200)
  const { draft, current } = await read()
  for (const as of ['staff', 'reader'] as const) {
    await login(page, as)
    await expect(page.getByRole('link', { name: 'Clinic setup' })).toHaveCount(0)
    // With the right versions, so that only the missing right is left to refuse it.
    expect((await page.request.put('/api/setup/theme/draft', { data: { setup: { name: 'Mine' }, version: draft.version } })).status()).toBe(403)
    expect((await page.request.post('/api/setup/theme/use', { data: { draft: draft.version, current: current.version ?? '' } })).status()).toBe(403)
  }
  // Who may read nothing gets the look of everybody, and no complaint about it.
  expect((await page.request.post('/api/login/practice', { data: { as: 'nobody' } })).status()).toBe(204)
  await page.goto('/')
  await expect(page.getByText('own patient form')).toBeVisible()
  await expect(page.getByText('own look')).toHaveCount(0)
  await page.context().clearCookies()
  await login(page)
  expect(await read()).toEqual({ draft, current })
  expect((await page.request.put('/api/setup/theme/draft', { data: { setup: null, version: draft.version } })).status()).toBe(200)
})

test('after a conflict, the first administrator’s own window has the look of the other one', async ({ page, browser }) => {
  const other = await (await browser.newContext()).newPage()
  for (const p of [page, other]) {
    await login(p)
    await open(p)
  }
  await name(other).fill('Theirs Example')
  await switchOn(other)
  await name(page).fill('Mine Example')
  await button(page, 'Switch on').click()
  await button(page, 'Switch on now').click()
  await button(page, 'Use theirs and drop mine').click()
  await expect(name(page)).toHaveValue('Theirs Example')
  await expect(page.getByRole('banner')).toContainText('Theirs Example')
  await button(page, 'Usual look').click()
  await switchOn(page)
})

test('after a restart the login screen has the look, without asking the engine or keeping a token', async ({ page }) => {
  const folder = await mkdtemp(join(tmpdir(), 'openfmr-look-'))
  const cache = join(folder, 'look.json')
  let asked = 0
  const silent = createServer((_, answer) => {
    asked++
    answer.writeHead(500).end()
  })
  await new Promise<void>((ready) => silent.listen(0, '127.0.0.1', ready))
  const watched = `http://127.0.0.1:${(silent.address() as AddressInfo).port}`
  const listen = `127.0.0.1:${enginePort + 2}`
  const start = async (at: string) => {
    const app = spawn(join(import.meta.dirname, '../../bin/clinic'), { stdio: 'ignore', env: { ...process.env, CLINIC_LISTEN: listen, CLINIC_PUBLIC_URL: `http://${listen}`, CLINIC_FHIR_URL: `${at}/demo/fhir`, CLINIC_PRACTICE_TOKEN_URL: `${at}/dev/token`, CLINIC_LOOK_CACHE: cache } })
    const ended = new Promise((done) => app.once('exit', done))
    await expect.poll(() => fetch(`http://${listen}/livez`).then((r) => r.status, () => 0)).toBe(204)
    return async () => {
      app.kill()
      await ended
    }
  }
  let stop = await start(engine)
  try {
    await page.goto(`http://${listen}/`)
    await button(page, 'Start practising').click()
    await open(page)
    await button(page, 'Usual look').click()
    await name(page).fill('Kept Example')
    await switchOn(page)
    await stop()
    expect(await readFile(cache, 'utf8')).toBe('{"name":"Kept Example"}')

    stop = await start(watched)
    await page.context().clearCookies()
    await page.goto(`http://${listen}/`)
    await expect(page.getByRole('heading', { name: 'Log in' })).toBeVisible()
    await expect(page.getByRole('banner')).toContainText('Kept Example')
    expect(asked).toBe(0)
    await stop()

    await writeFile(cache, '{oops')
    stop = await start(watched)
    await page.reload()
    await expect(page.getByRole('banner')).toContainText('OpenFMR Clinic')
  } finally {
    await stop()
    silent.close()
    await rm(folder, { recursive: true })
  }
})

test('on a phone, from right to left, and with the keyboard', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 740 })
  await login(page)
  await open(page)
  await page.getByRole('combobox', { name: 'Language' }).selectOption('ar')
  await expect(page.getByRole('heading', { level: 1, name: 'الاسم والشعار والألوان' })).toBeVisible()
  await expect(page.getByRole('textbox', { name: 'اسم العيادة' })).toBeVisible()
  await accessible(page)
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
  // With the largest that a clinic can choose, which this screen itself has once it is switched on.
  const usual = page.getByRole('button', { name: 'المظهر المعتاد', exact: true })
  await page.getByRole('radio', { name: 'واسع', exact: true }).check()
  await page.getByRole('spinbutton', { name: 'حجم النص بالنسبة المئوية' }).fill('150')
  await page.getByRole('spinbutton', { name: 'استدارة الزوايا' }).fill('24')
  const switchNow = async () => {
    await page.getByRole('button', { name: 'تفعيل', exact: true }).click()
    await page.getByRole('button', { name: 'التفعيل الآن', exact: true }).click()
    await expect(page.getByText('الشاشات المفتوحة الآن تتغير')).toBeVisible()
  }
  await switchNow()
  // The list of earlier versions has a button once there are two.
  await page.getByRole('spinbutton', { name: 'استدارة الزوايا' }).fill('23')
  await switchNow()
  for (const language of ['ar', 'en']) {
    await page.getByRole('combobox').first().selectOption(language)
    await page.getByRole('textbox', { name: /#0b5c66/ }).first().fill('#7a1fa2') // with the button for the usual one
    await expect.poll(() => variable(page, '--text-size')).toBe('150%')
    await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0)
    // Fonts differ between computers, so a table must also fit where it is.
    await expect.poll(() => page.locator('.panel-body > .table').evaluateAll((all) => all.filter((t) => t.scrollWidth > t.parentElement!.clientWidth).length)).toBe(0)
  }
  await page.getByRole('combobox').first().selectOption('ar')
  await usual.click()
  await switchNow()
  // The preview can be seen, but the keyboard never gets lost in it.
  await page.getByRole('heading', { level: 1 }).focus()
  await page.keyboard.press('Tab')
  await expect(page.getByRole('textbox', { name: 'اسم العيادة' })).toBeFocused()
})
