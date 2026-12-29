import { later, match } from '@openfmr/kit'
import type { ReactNode } from 'react'
import { useSetup } from '../setup/InUse'
import { patientFields, patientForm, type PatientFormSetup } from '../setup/patientForm'
import type { Form } from './details'
import { Patient } from './Patient'
import { Patients } from './Patients'

// The form is the largest part, and nobody needs it to find a patient.
const NewPatient = later<FormProps>(() => import('./NewPatient'))
const EditPatient = later<{ id: string } & FormProps>(() => import('./EditPatient'))

export function patientScreen(path: string) {
  if (path === '/') return <Patients />
  if (path === '/patients/new') return <WithForm>{(form) => <NewPatient {...form} />}</WithForm>
  const edit = match('/patients/:id/edit', path)
  if (edit) return <WithForm>{(form) => <EditPatient id={edit.id!} {...form} />}</WithForm>
  const one = match('/patients/:id', path)
  if (one) return <Patient id={one.id!} />
  return null
}

export type FormProps = {
  form: Form
  /** Fetches the form again, after the clinic changed it. */
  renew: () => Promise<void>
}

/** What the clinic requires must be known before anybody types, so the form waits for the setup of now. */
function WithForm({ children }: { children: (form: FormProps) => ReactNode }) {
  const { setup, version, unreachable, renew } = useSetup<PatientFormSetup>(patientForm, { now: true })
  return unreachable ?? children({ form: { fields: patientFields(setup), version }, renew })
}
