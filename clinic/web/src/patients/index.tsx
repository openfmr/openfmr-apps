import { match } from '@openfmr/kit'
import { EditPatient } from './EditPatient'
import { NewPatient } from './NewPatient'
import { Patient } from './Patient'
import { Patients } from './Patients'

export function patientScreen(path: string) {
  if (path === '/') return <Patients />
  if (path === '/patients/new') return <NewPatient />
  const edit = match('/patients/:id/edit', path)
  if (edit) return <EditPatient id={edit.id!} />
  const one = match('/patients/:id', path)
  if (one) return <Patient id={one.id!} />
  return null
}
