import { Page, useText } from '@openfmr/kit'
import { useState } from 'react'
import { detailsOf } from './details'
import { keptFor, type Draft } from './draft'
import { shown, type FieldSetup } from './fields'
import { PatientForm } from './PatientForm'

export function NewPatient({ setup }: { setup: FieldSetup[] }) {
  const { t } = useText()
  // The id is made once for each form, so that saving again can't make a second patient.
  const [[start, resumed]] = useState((): [Draft, boolean] => {
    const kept = keptFor('new')
    const nothing = detailsOf(shown(setup))
    return [kept ?? { id: crypto.randomUUID(), before: nothing, typed: nothing, sent: [] }, !!kept]
  })
  return (
    <Page title={t('patients.new')} back={{ href: '/', label: t('patients.title') }}>
      <PatientForm setup={setup} place="new" start={start} resumed={resumed} />
    </Page>
  )
}
