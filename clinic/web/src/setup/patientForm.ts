import { later } from '@openfmr/kit'
import { ownField, type FieldSetup, type SetupField } from '../forms/fields'
import { fields as usualFields } from '../patients/fields'
import type { Kind } from './setups'

export type PatientFormSetup = { fields: SetupField[] }

const usual: PatientFormSetup = { fields: usualFields.map((f) => ({ id: f.id, ...(f.required && { required: true }) })) }

/** The clinic's order, words and choices on the fields that the app knows, and its own fields. */
export function patientFields(setup: PatientFormSetup = usual): FieldSetup[] {
  const known = setup.fields.flatMap((f) => {
    if (f.kind) return [ownField(f)]
    const usual = usualFields.find((u) => u.id === f.id)
    return usual ? [{ ...usual, label: f.label ?? usual.label, hidden: f.hidden, required: f.required }] : []
  })
  // A field that is newer than the clinic's setup waits, hidden, until somebody switches it on.
  const others = usualFields.filter((f) => !known.some((k) => k.id === f.id)).map((f) => ({ ...f, hidden: true, required: false }))
  return [...known, ...others]
}

export const patientForm: Kind<PatientFormSetup> = {
  name: 'patient-form',
  recordType: 'Questionnaire',
  title: 'setup.patientForm',
  usual,
  shared: { own: [] },
  starts: [
    { label: 'setup.start.usual', setup: usual },
    { label: 'setup.start.short', setup: { fields: [{ id: 'givenName' }, { id: 'familyName' }, { id: 'phone' }, { id: 'birthDate', hidden: true }, { id: 'gender', hidden: true }, { id: 'address', hidden: true }] } },
  ],
  Editor: later(() => import('./PatientFormSetup')),
  summary: (setup, t) => t('setup.fieldCount', { count: setup.fields.filter((f) => !f.hidden).length }),
}
