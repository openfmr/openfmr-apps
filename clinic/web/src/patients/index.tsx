import { match } from '@openfmr/kit'
import { EditPatient } from './EditPatient'
import type { FieldSetup } from './fields'
import { NewPatient } from './NewPatient'
import { Patient } from './Patient'
import { Patients } from './Patients'

export function patientScreen(path: string, fields: FieldSetup[]) {
  if (path === '/') return <Patients />
  if (path === '/patients/new') return <NewPatient setup={fields} />
  const edit = match('/patients/:id/edit', path)
  if (edit) return <EditPatient id={edit.id!} setup={fields} />
  const one = match('/patients/:id', path)
  if (one) return <Patient id={one.id!} setup={fields} />
  return null
}
