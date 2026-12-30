import { expect, test } from '@playwright/test'

// A clinic's own setup, without a browser: what is asked for, what is required and what is refused.
Object.assign(globalThis, { addEventListener: () => {}, location: { pathname: '/' }, history: { state: null, replaceState: () => {} } })
// The types stay out, because clinic/e2e/tsconfig.json can't read the kit's .tsx files yet.
type Row = { id: string; kind: string; step: string; vital?: string; saved?: object; typed: { unit: string } }
type Draft = { rows: Row[]; missing: (string | { step: object; part?: string })[]; visit?: { finished: boolean }; load(): Promise<void>; finish(): Promise<void>; stateOf(row: Row): string; type(row: Row, change: object): void }
const draftFile = '../web/src/visits/draft'
const { Draft, contentOf } = (await import(draftFile)) as { Draft: new (id: string, setup: object) => Draft; contentOf(row: Row, setup: object): object }
const { defaultSetup, stepsOf } = await import('../web/src/visits/setup')

const setup = {
  steps: [{ id: 'findings', names: { en: 'Findings' }, parts: ['diagnoses'], required: true }, { id: 'vitals', parts: ['vitals'] }] as typeof defaultSetup.steps,
  vitals: [
    { ...defaultSetup.vitals.find((v) => v.id === 'weight')!, required: true, defaultUnit: '[lb_av]', label: 'Body mass' },
    { ...defaultSetup.vitals.find((v) => v.id === 'pulse')!, hidden: true, required: true },
  ],
}

// The other files run in the same process and need the real one.
const realFetch = globalThis.fetch
test.afterEach(() => void (globalThis.fetch = realFetch))

function visit(parts: object[], more: object = {}) {
  const answer = { id: 'v', version: '1', patient: { id: 'p', name: '' }, started: '2026-03-02T05:00:00Z', finished: false, parts, ...more }
  globalThis.fetch = async () => new Response(JSON.stringify(answer), { status: 200 })
  return new Draft('v', setup)
}

test('a setup chooses the steps, their order and what is required', async () => {
  expect(stepsOf(setup.steps).map((s) => [s.parts, !!s.hidden])).toEqual([[['diagnoses'], false], [['vitals'], false], [['notes'], true], [['prescriptions'], true]])
  const draft = visit([])
  await draft.load()
  expect(draft.rows.map((r) => [r.kind, r.vital, r.typed.unit])).toEqual([['vital', 'weight', '[lb_av]'], ['diagnosis', undefined, '']])
  expect(draft.missing).toEqual([{ step: setup.steps[0] }, 'Body mass'])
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

test('a step begins after the one before it, and something recorded never disappears', async () => {
  const steps = [
    { id: 'nurse', parts: ['vitals'], required: true },
    { id: 'doctor', parts: ['notes', 'diagnoses'], required: true, after: ['nurse'] },
  ]
  const draft = visit([{ id: 'n', version: '1', kind: 'note', text: 'Written elsewhere' }], { workflow: { id: 'visit', steps } })
  await draft.load()
  // The vital signs wait for nobody. In the doctor's step is only what is there already.
  expect(draft.rows.map((r) => [r.kind, !!r.saved])).toEqual([['vital', false], ['note', true]])
  expect(draft.missing).toEqual([{ step: steps[0] }, 'Body mass', { step: steps[1], part: 'diagnoses' }])

  // Skipped, with its vital signs that the clinic requires: then the next step begins, and nothing of it is missing.
  const skipped = visit([], { workflow: { id: 'visit', steps }, skipped: [{ step: 'nurse', parts: ['vitals'], reason: 'No time', at: '2026-03-02T05:00:00Z' }] })
  await skipped.load()
  expect(skipped.rows.map((r) => r.kind)).toEqual(['vital', 'note', 'diagnosis'])
  expect(skipped.missing).toEqual([{ step: steps[1] }])
})

test('each step with notes has its own, and one without a known step belongs to the first that people see', async () => {
  const steps = [
    { id: 'old', parts: ['notes'], hidden: true },
    { id: 'nurse', names: { en: 'Nurse' }, parts: ['notes'], required: true },
    { id: 'doctor', names: { en: 'Doctor' }, parts: ['notes'], required: true },
  ]
  const note = (id: string, step?: string) => ({ id, version: '1', kind: 'note', text: id, step })
  const draft = visit([note('a', 'doctor'), note('b'), note('c', 'gone')], { workflow: { id: 'visit', steps } })
  await draft.load()
  expect(draft.rows.filter((r) => r.kind === 'note').map((r) => [r.id, r.step])).toEqual([['a', 'doctor'], ['b', 'nurse'], ['c', 'nurse']])
  expect(draft.missing).toEqual([])
  const half = visit([note('a', 'doctor')], { workflow: { id: 'visit', steps } })
  await half.load()
  expect(half.missing).toEqual([{ step: steps[1] }])
})
