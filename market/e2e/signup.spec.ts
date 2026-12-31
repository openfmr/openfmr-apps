import { createHmac } from 'node:crypto'
import { expect, test, type Page } from '@playwright/test'

// With the login server of the real marketplace. The emails go to an imitation of a mail server.
test.describe.configure({ mode: 'serial' })

const mails = `http://127.0.0.1:${Number(process.env.OPENFMR_TEST_PORT ?? 8092) + 9}`
const button = (page: Page, name: string) => page.getByRole('button', { name, exact: true })
const slow = { timeout: 30_000 }
const me = `noor-${Date.now().toString(36)}@example.org`, first = 'a-made-up-password', second = 'another-made-up-one'

type Mail = { subject: string; text: string }
async function mail(to: string, subject: RegExp): Promise<Mail> {
  let found: Mail | undefined
  await expect.poll(async () => (found = ((await (await fetch(`${mails}/?to=${to}`)).json()) as Mail[]).findLast((m) => subject.test(m.subject))), slow).toBeTruthy()
  return found!
}
const link = (m: Mail) => /https?:\/\/\S+action-token\S+?(?=["\s<>]|$)/.exec(m.text)![0].replaceAll('&amp;', '&')
const toLogin = async (page: Page, path = '/contribute') => {
  await page.goto(path)
  await page.locator('.login a').click()
  await expect(page.locator('#kc-login')).toBeVisible(slow)
}
const enter = async (page: Page, name: string, password: string) => {
  await page.locator('#username').fill(name)
  await page.locator('#password').fill(password)
  await page.locator('#kc-login').click()
}
const choose = async (page: Page, password: string) => {
  await page.locator('#password-new').fill(password)
  await page.locator('#password-confirm').fill(password)
  await page.getByRole('button', { name: 'Submit' }).click()
}
/** The six numbers that an app on a phone shows. */
function numbers(secret: string) {
  const bits = [...secret.replace(/\s/g, '')].map((c) => 'ABCDEFGHIJKLMNOPQRSTUVWXYZ234567'.indexOf(c).toString(2).padStart(5, '0')).join('')
  const time = Buffer.alloc(8)
  time.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000)))
  const mac = createHmac('sha1', Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)))).update(time).digest()
  return String((mac.readUInt32BE(mac[19]! & 15) & 0x7fffffff) % 1_000_000).padStart(6, '0')
}

test('somebody makes an account, confirms the address, and only then contributes', async ({ page }) => {
  await toLogin(page)
  await page.getByRole('link', { name: 'Register' }).click()
  await page.locator('#email').fill(me)
  await page.locator('#firstName').fill('Noor')
  await page.locator('#lastName').fill('New')
  await page.getByRole('button', { name: 'Register' }).click()
  await expect(page.getByText(/verify your email/i).first()).toBeVisible(slow)
  // Without the link in the email nobody is logged in.
  expect((await (await page.request.get('/api/session')).json()).loggedIn).toBe(false)

  // Only then comes the password, so nobody can choose one for the address of somebody else.
  await page.goto(link(await mail(me, /verify/i)))
  await choose(page, 'short')
  await expect(page.getByText(/minimum length 12/)).toBeVisible()
  await choose(page, first)
  await expect(button(page, 'Become a contributor')).toBeVisible(slow)
  const address = page.getByLabel('Email address')
  await expect(address).toHaveValue(me)
  await expect(address).not.toBeEditable()
  await page.getByLabel('Your name, or your company’s').fill('Noor New')
  await page.getByRole('checkbox').check()
  await button(page, 'Become a contributor').click()

  await button(page, 'Send in something new').click()
  await page.getByLabel('File').setInputFiles({ name: 'a.json', mimeType: 'application/json', buffer: Buffer.from(JSON.stringify({ openfmr: 'setup', kind: 'theme', setup: { textSize: 115 } })) })
  await page.getByLabel('Name', { exact: true }).fill('Noor’s first')
  await page.getByLabel('In one sentence').fill('Larger text.')
  await page.getByLabel('What is new in this version').fill('The first version.')
  await button(page, 'Send in for review').click()
  expect((await mail(me, /passed the test/)).text).toContain('Now somebody reviews it.')

  // Whoever isn't the administrator gets nothing from the administration.
  expect((await page.request.get('/api/market/admin')).status()).toBe(403)
  await button(page, 'Log out').click()
  await expect(page.locator('.login a').or(page.getByRole('link', { name: 'Log in' })).first()).toBeVisible(slow)
})

test('a forgotten password is replaced with a link in an email', async ({ page }) => {
  await toLogin(page)
  await enter(page, me, 'not-the-right-one')
  await expect(page.getByText('Invalid username or password.')).toBeVisible()
  await page.getByRole('link', { name: 'Forgot Password?' }).click()
  await page.locator('#username').fill(me)
  await page.getByRole('button', { name: 'Submit' }).click()
  await page.goto(link(await mail(me, /reset/i)))
  await choose(page, second)
  await expect(page.getByText('Noor’s first')).toBeVisible(slow)
})

test('the administrator needs a phone besides the password', async ({ page }) => {
  await toLogin(page, '/admin')
  await enter(page, 'administrator@example.org', 'for-trying-out-only')
  await page.getByRole('link', { name: 'Unable to scan?' }).click(slow)
  const secret = await page.locator('#kc-totp-secret-key').innerText()
  await page.locator('#totp').fill(numbers(secret))
  await page.locator('#saveTOTPBtn').click()
  await expect(page.getByRole('heading', { name: 'Administration' })).toBeVisible(slow)
  await expect(page.getByRole('link', { name: 'Noor’s first' })).toBeVisible()
  await expect(page.getByText(me)).toBeVisible() // to reach them about money

  await page.context().clearCookies()
  await toLogin(page, '/admin')
  await enter(page, 'administrator@example.org', 'for-trying-out-only')
  await expect(page.getByText(/one-time code/i).first()).toBeVisible(slow)
  expect((await page.request.get('/api/market/admin')).status()).toBe(401)
})
