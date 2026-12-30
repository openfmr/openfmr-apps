import { Page, useText } from '@openfmr/kit'
import { useState } from 'react'
import { detailsOf, type Draft } from './details'
import type { FormProps } from './index'
import { PatientForm } from './PatientForm'

export default function NewPatient(props: FormProps) {
  const { t } = useText()
  return (
    <Page title={t('patients.new')} tab={t('patients.new')} back={{ href: '/', label: t('patients.title') }}>
      <Register {...props} />
    </Page>
  )
}

/** With `done` it is a part of another screen, which goes on with the new patient, or with none. */
export function Register(props: FormProps & { done?: (id?: string) => void }) {
  // The id is made once for each form, so that saving again can't make a second patient.
  const [start] = useState((): Draft => {
    const nothing = detailsOf(props.form.fields)
    return { id: crypto.randomUUID(), answers: [], before: nothing, typed: nothing, tried: [] }
  })
  return <PatientForm {...props} start={start} />
}
