import { match } from '@openfmr/kit'
import type { ReactNode } from 'react'
import { EditPatient } from './EditPatient'
import type { FieldSetup } from './fields'
import { NewPatient } from './NewPatient'
import { Patient } from './Patient'
import { Patients } from './Patients'

/** Without fields, `otherwise` takes the place of the screens that need them. */
export function patientScreen(path: string, fields: FieldSetup[] | undefined, otherwise: ReactNode) {
  if (path === '/') return <Patients />
  if (!fields) return path.startsWith('/patients/') ? otherwise : null
  if (path === '/patients/new') return <NewPatient setup={fields} />
  const edit = match('/patients/:id/edit', path)
  if (edit) return <EditPatient id={edit.id!} setup={fields} />
  const one = match('/patients/:id', path)
  if (one) return <Patient id={one.id!} setup={fields} />
  return null
}
