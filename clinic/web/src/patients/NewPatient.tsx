import { Page, useText } from '@openfmr/kit'
import { useState } from 'react'
import { detailsOf, type Draft } from './details'
import type { FormProps } from './index'
import { PatientForm } from './PatientForm'

export default function NewPatient(props: FormProps) {
  const { t } = useText()
  // The id is made once for each form, so that saving again can't make a second patient.
  const [start] = useState((): Draft => {
    const nothing = detailsOf(props.form.fields)
    return { id: crypto.randomUUID(), answers: [], before: nothing, typed: nothing, tried: [] }
  })
  return (
    <Page title={t('patients.new')} tab={t('patients.new')} back={{ href: '/', label: t('patients.title') }}>
      <PatientForm {...props} start={start} />
    </Page>
  )
}
