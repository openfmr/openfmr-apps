import { expect, test } from '@playwright/test'

// A clinic's own setup, without a browser: what is asked for, what is required and what is refused.
Object.assign(globalThis, { addEventListener: () => {}, location: { pathname: '/' }, history: { state: null, replaceState: () => {} } })
// The types stay out, because clinic/e2e/tsconfig.json can't read the kit's .tsx files yet.
type Row = { id: string; kind: string; vital?: string; saved?: object; typed: { unit: string } }
type Draft = { rows: Row[]; missing: string[]; visit?: { finished: boolean }; load(): Promise<void>; finish(): Promise<void>; stateOf(row: Row): string; type(row: Row, change: object): void }
const draftFile = '../web/src/visits/draft'
const { Draft, contentOf } = (await import(draftFile)) as { Draft: new (id: string, setup: object) => Draft; contentOf(row: Row, setup: object): object }
const { defaultSetup, stepsOf } = await import('../web/src/visits/setup')

const setup = {
  steps: [{ id: 'diagnoses', label: 'Findings', hidden: false, required: true }, { id: 'vitals', hidden: false, required: false }] as typeof defaultSetup.steps,
  vitals: [
    { ...defaultSetup.vitals.find((v) => v.id === 'weight')!, required: true, defaultUnit: '[lb_av]', label: 'Body mass' },
    { ...defaultSetup.vitals.find((v) => v.id === 'pulse')!, hidden: true, required: true },
  ],
}

// The other files run in the same process and need the real one.
const realFetch = globalThis.fetch
test.afterEach(() => void (globalThis.fetch = realFetch))

function visit(parts: object[]) {
  const answer = { id: 'v', version: '1', patient: { id: 'p', name: '' }, started: '2026-03-02T05:00:00Z', finished: false, parts }
  globalThis.fetch = async () => new Response(JSON.stringify(answer), { status: 200 })
  return new Draft('v', setup)
}

test('a setup chooses the steps, their order and what is required', async () => {
  expect(stepsOf(setup).map((s) => [s.id, s.hidden])).toEqual([['diagnoses', false], ['vitals', false], ['notes', true]])
  const draft = visit([])
  await draft.load()
  expect(draft.rows.map((r) => [r.kind, r.vital, r.typed.unit])).toEqual([['vital', 'weight', '[lb_av]'], ['diagnosis', undefined, '']])
  expect(draft.missing).toEqual(['Findings', 'Body mass'])
  await draft.finish()
  expect(draft.visit!.finished).toBe(false)
})

test('what is recorded is always shown, also when the setup hides or leaves it out', async () => {
  const draft = visit([
    { id: 'a', version: '1', kind: 'vital', vital: 'pulse', value: '80', unit: '/min' },
    { id: 'b', version: '1', kind: 'vital', vital: 'temperature', value: '98.6', unit: '[degF]' },
    { id: 'c', version: '1', kind: 'note', text: 'Cough' },
  ])
  await draft.load()
  expect(draft.rows.filter((r) => r.saved).map((r) => r.id).sort()).toEqual(['a', 'b', 'c'])
  expect(draft.rows.every((r) => ['saved', 'empty'].includes(draft.stateOf(r)))).toBe(true)
  const temperature = draft.rows.find((r) => r.id === 'b')!
  draft.type(temperature, { value: '986' })
  expect(contentOf(temperature, setup)).toEqual({ mistake: 'visits.impossible' })
})
