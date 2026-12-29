import { Page, useText } from '@openfmr/kit'
import { useState } from 'react'
import { detailsOf } from './details'
import type { Draft } from './draft'
import { shown, type FieldSetup } from './fields'
import { PatientForm } from './PatientForm'

export function NewPatient({ setup }: { setup: FieldSetup[] }) {
  const { t } = useText()
  // The id is made once for each form, so that saving again can't make a second patient.
  const [start] = useState((): Draft => {
    const nothing = detailsOf(shown(setup))
    return { id: crypto.randomUUID(), before: nothing, typed: nothing, sent: [] }
  })
  return (
    <Page title={t('patients.new')} tab={t('patients.new')} back={{ href: '/', label: t('patients.title') }}>
      <PatientForm setup={setup} start={start} />
    </Page>
  )
}
