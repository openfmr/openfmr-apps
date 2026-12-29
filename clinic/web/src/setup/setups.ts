import { call } from '@openfmr/kit'
import { fields as usualFields, type FieldSetup } from '../patients/fields'

// What a clinic set up, as the server keeps it. It says only what differs from the usual, so
// that a newer version of the app can still work with it.

export type PatientFormSetup = { fields: { id: string; hidden?: boolean; required?: boolean }[] }

/** Without `setup`, the usual one counts. */
export type Saved<S> = { setup?: S; version?: string; saved?: string; problem?: 'broken' | 'not_allowed' }
export type InUse = { 'patient-form': Saved<PatientFormSetup> }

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

export const loadSetups = (signal?: AbortSignal) => call<InUse>('GET', '/api/setup', undefined, signal)
