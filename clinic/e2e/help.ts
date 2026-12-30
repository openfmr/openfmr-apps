import AxeBuilder from '@axe-core/playwright'
import { expect, type Page } from '@playwright/test'
import { execFileSync } from 'node:child_process'

export const enginePort = Number(process.env.OPENFMR_TEST_PORT ?? 8092)
export const engine = `http://127.0.0.1:${enginePort}`

/** Logs in with every right, or as "staff", "nurse" or "doctor", who can't change the setup, "reader", who can't save, or "nobody", who can't look either. */
export async function login(page: Page, as?: 'staff' | 'nurse' | 'doctor' | 'reader' | 'nobody') {
  if (as) {
    expect((await page.request.post('/api/login/practice', { data: { as } })).status()).toBe(204)
    await page.goto('/')
  } else {
    await page.goto('/')
    await page.getByRole('button', { name: 'Start practising' }).click()
  }
  await expect(page.getByRole('heading', { name: 'Patients' })).toBeFocused()
}

/** Saves patients straight to the engine, and returns their ids. */
export async function save(patients: object[]): Promise<string[]> {
  const ids: string[] = []
  const { access_token } = await (await fetch(`${engine}/dev/token`, { method: 'POST' })).json()
  for (const patient of patients) {
    const answer = await fetch(`${engine}/demo/fhir/Patient`, {
      method: 'POST',
      headers: { Authorization: `Bearer ${access_token}`, 'Content-Type': 'application/fhir+json' },
      body: JSON.stringify({ resourceType: 'Patient', ...patient }),
    })
    expect(answer.status).toBe(201)
    ids.push((await answer.json()).id)
  }
  return ids
}

/** Fails if axe finds a problem with WCAG 2.2 AA. It can't find all of them. */
export async function accessible(page: Page) {
  // From the top: a bar that stays while scrolling may half cover a button, and axe calls that too small.
  await page.evaluate(() => scrollTo(0, 0))
  const { violations } = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa', 'wcag22aa']).analyze()
  expect(violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target)}`)).toEqual([])
}

/** Runs docker compose on the test engine, for example to stop it. Always start it again. */
export const compose = (...args: string[]) =>
  execFileSync('docker', ['compose', '-f', 'compose.test.yaml', ...args], { cwd: `${import.meta.dirname}/../..`, stdio: 'ignore' })
