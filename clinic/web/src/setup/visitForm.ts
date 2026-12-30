import { later } from '@openfmr/kit'
import { ownField, type SetupField } from '../forms/fields'
import { usualVitals, type Vital } from '../visits/vitals'
import type { Kind } from './setups'

export type VitalSetup = { id: string; hidden?: boolean; required?: boolean; /** To start with. */ unit?: string }
export type VisitFormSetup = { vitals: VitalSetup[]; fields: SetupField[] }

const usual: VisitFormSetup = { vitals: usualVitals.map(({ id }) => ({ id })), fields: [] }
const few = ['temperature', 'pulse', 'bloodPressure']

/** The clinic's order and choices on the vital signs that the app knows. */
export function clinicVitals({ vitals }: VisitFormSetup = usual): Vital[] {
  const known = vitals.flatMap(({ id, hidden = false, required = false, unit }) => {
    const vital = usualVitals.find((v) => v.id === id)
    return vital ? [{ ...vital, hidden, required, defaultUnit: vital.units.some((u) => u.code === unit) ? unit! : vital.defaultUnit }] : []
  })
  // One that is newer than the clinic's setup waits, hidden, until somebody switches it on.
  return [...known, ...usualVitals.filter((v) => !known.some((k) => k.id === v.id)).map((v) => ({ ...v, hidden: true }))]
}

export const ownFields = ({ fields }: VisitFormSetup = usual) => fields.map(ownField)

export const visitForm: Kind<VisitFormSetup> = {
  name: 'visit-form',
  recordType: 'Questionnaire',
  title: 'setup.visitForm',
  usual,
  shared: { own: [] },
  starts: [
    { label: 'setup.start.usual', setup: usual },
    { label: 'setup.start.fewVitals', setup: { vitals: [...few.map((id) => ({ id })), ...usualVitals.filter((v) => !few.includes(v.id)).map(({ id }) => ({ id, hidden: true }))], fields: [] } },
  ],
  Editor: later(() => import('./VisitFormSetup')),
  summary: (setup, t) => t('setup.fieldCount', { count: [...setup.vitals, ...setup.fields].filter((f) => !f.hidden).length }),
}
