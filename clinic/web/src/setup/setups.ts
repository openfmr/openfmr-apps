import { call } from '@openfmr/kit'
import type { ComponentType } from 'react'
import { fields as usualFields, type FieldSetup } from '../patients/fields'

// What a clinic set up, as the server keeps it. It says only what differs from the usual, so
// that a newer version of the app can still work with it.

export type PatientFormSetup = { fields: { id: string; hidden?: boolean; required?: boolean }[] }

/** Without `setup`, the usual one counts. */
export type Saved<S> = { setup?: S; version?: string; saved?: string; problem?: 'broken' | 'not_allowed' | 'unreachable' }

/** One thing that a clinic can set up. EditSetup does the rest: drafts, switching on, two people at once, earlier versions. */
export type Kind<S> = {
  /** Its name for the server, in a file of clinic/internal/setup. Its screen is at /setup/<name>. */
  name: string
  /** What it is saved as, which decides who may change it. */
  recordType: 'Questionnaire' | 'PlanDefinition' | 'Basic'
  /** Keys of texts. */
  title: string
  /** What counts while the clinic has none of its own. */
  usual: S
  /** To start from. They must fit any country. */
  starts: { label: string; setup: S }[]
  /** Changes the setup on the screen, and shows what will come of it. Use later() of the kit, because only administrators need it. */
  Editor: ComponentType<{ setup: S; onChange: (setup: S) => void }>
  /** A few words that tell earlier versions apart. */
  summary: (setup: S, t: (key: string, values?: Record<string, string | number>) => string) => string
}

/** By name. What is not in there, the server doesn't know. */
export type InUse = Record<string, Saved<unknown> | undefined>

export const usualPatientForm: PatientFormSetup = { fields: usualFields.map((f) => ({ id: f.id, ...(f.required && { required: true }) })) }

/** The clinic's order and choices on the fields that the app knows. */
export function patientFields(setup: PatientFormSetup = usualPatientForm): FieldSetup[] {
  const known = setup.fields.flatMap(({ id, hidden, required }) => {
    const usual = usualFields.find((f) => f.id === id)
    return usual ? [{ ...usual, hidden, required }] : []
  })
  // A field that is newer than the clinic's setup waits, hidden, until somebody switches it on.
  const others = usualFields.filter((f) => !known.some((k) => k.id === f.id)).map((f) => ({ ...f, hidden: true, required: false }))
  return [...known, ...others]
}

/** Whether two setups say the same, whatever the order of their parts is. */
export const sameSetup = (a: unknown, b: unknown) => JSON.stringify(a, sorted) === JSON.stringify(b, sorted)
const sorted = (_: string, value: unknown) =>
  value && typeof value === 'object' && !Array.isArray(value) ? Object.fromEntries(Object.entries(value).sort(([a], [b]) => (a < b ? -1 : 1))) : value

export const loadSetups = (signal?: AbortSignal) => call<InUse>('GET', '/api/setup', undefined, signal)
